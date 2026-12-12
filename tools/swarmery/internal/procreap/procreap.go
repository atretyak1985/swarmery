// Package procreap tears down whatever a daemon-spawned session left running
// after it ended — including processes that escaped the run's process group.
//
// Why this exists: internal/procgroup kills a run's process GROUP, and that is
// the right tool for the common case. It cannot reach a descendant that moved to
// a group of its own (a job-control shell's `set -m; cmd &`, setsid, some test
// worker pools) and was then orphaned to init when its parent exited. Those
// processes keep running, holding memory and worktree files, with nothing left
// that points at them.
//
// Ownership is proven, never guessed (decision D-7). A process is ours only if
//
//   - its ENVIRONMENT holds exactly the entry SWARMERY_RUN_SESSION=<uuid> — the
//     tag every runcore spawn sets and every descendant inherits — or
//   - it was in the run's process tree (a ppid walk from the recorded claude pid)
//     in a snapshot taken while that pid was still alive.
//
// Never by name, cwd or command line: a worker's argv routinely names the main
// checkout (symlinked node_modules), and the operator's own tools look exactly
// like an agent's. Every candidate's start time is re-read right before it is
// signalled, so a pid recycled into an unrelated process is skipped.
//
// The package is CGO-free. It reads the process table through sysctl on darwin
// and /proc on linux; anything else reports errUnsupported and reaps nothing. A
// scan that fails, or a process whose environment cannot be read, always means
// "reap less", never "reap more".
package procreap

import (
	"errors"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Tag is the environment variable carrying a run's session uuid.
const Tag = "SWARMERY_RUN_SESSION"

// DefaultGrace is how long Reap waits between SIGTERM and SIGKILL.
const DefaultGrace = 3 * time.Second

// postKillWait bounds the wait for SIGKILLed processes to disappear, so a caller
// that returns and then deletes a worktree is not racing the kernel.
const postKillWait = time.Second

const pollInterval = 50 * time.Millisecond

var errUnsupported = errors.New("procreap: process table scan is not supported on this platform")

// Proc is one process as procreap identifies it. Start is an opaque per-process
// start-time stamp: a pid whose Start changed is a different process.
type Proc struct {
	PID   int
	PPID  int
	Start string
}

// entry is a process-table row: the identity plus whether it is a zombie (a
// zombie is already dead — it only waits for its parent to read its status — and
// is never signalled or counted as alive).
type entry struct {
	Proc
	zombie bool
	// comm is the kernel's accounting name. It changes at exec while the
	// start stamp (set at fork) does not, so it is part of the env cache key:
	// an environment read between a fork and its exec is never served for the
	// exec'd image.
	comm string
}

// Platform seams, assigned by the per-OS scan_*.go file.
var (
	listProcs = listProcsOS // the whole process table, keyed by pid
	envOf     = envOfOS     // one process's initial environment
)

// ValidUUID reports whether s is a canonical 8-4-4-4-12 hex uuid. Only those are
// tagged and reaped: a session uuid minted by runcore.NewUUID is 122 random bits,
// so its tag cannot collide with anything else on the machine, while a free-form
// id ("u", "test-1") could be shared by unrelated runs.
func ValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}

// Entry is the exact environment entry that marks a process as uuid's.
func Entry(uuid string) string { return Tag + "=" + uuid }

// WithTag returns env with any inherited Tag entry removed and, when uuid is a
// valid uuid, this run's entry appended. Stripping first matters: a daemon that
// was itself started from a tagged session must not hand its children someone
// else's tag. The input slice is not modified.
func WithTag(env []string, uuid string) []string {
	out := make([]string, 0, len(env)+1)
	prefix := Tag + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	if ValidUUID(uuid) {
		out = append(out, Entry(uuid))
	}
	return out
}

// Find lists the live processes whose environment carries exactly uuid's tag.
// It is read-only. An invalid or empty uuid finds nothing. The calling process
// and its parent are never returned.
func Find(uuid string) ([]Proc, error) {
	if !ValidUUID(uuid) {
		return nil, nil
	}
	table, err := listProcs()
	if err != nil {
		return nil, err
	}
	return findIn(table, uuid), nil
}

// FindMany is Find for many runs at once: ONE process-table read for all of
// them, and each process's environment read once per process lifetime rather
// than once per uuid per call — reads are cached by (pid, start, comm) and the
// cache drops every process that has left the table. The result maps each valid
// uuid that has live tagged processes to them; invalid ids are ignored. With no
// valid uuid there is no scan at all. An unreadable environment is never ours,
// exactly as in Find.
func FindMany(uuids []string) (map[string][]Proc, error) {
	want := make(map[string]string, len(uuids))
	for _, u := range uuids {
		if ValidUUID(u) {
			want[Entry(u)] = u
		}
	}
	if len(want) == 0 {
		return nil, nil
	}
	table, err := listProcs()
	if err != nil {
		return nil, err
	}
	out := map[string][]Proc{}
	envs.Lock()
	defer envs.Unlock()
	envs.prune(table)
	for pid, e := range table {
		if e.zombie || excluded(pid) {
			continue
		}
		for _, kv := range envs.tags(pid, e) {
			if u, ok := want[kv]; ok {
				out[u] = append(out[u], e.Proc)
				break
			}
		}
	}
	return out, nil
}

// envKey identifies one process image: a recycled pid (new start) or an exec
// (new comm) is a new key.
type envKey struct {
	pid         int
	start, comm string
}

// envSlot is one image's cached read: the Tag entries of its environment once
// read, or how many reads have failed.
type envSlot struct {
	tags   []string
	read   bool
	misses int
}

// maxEnvMisses is how many failed or empty reads make a process "unreadable"
// for good: another user's process, or an Apple platform binary whose
// environment kern.procargs2 hides. A single miss is never final, because a
// process caught in the instant around its exec may not have its environment
// in place yet.
const maxEnvMisses = 2

// envs is FindMany's environment cache, bounded by the process table.
var envs = &envCache{slots: map[envKey]*envSlot{}}

type envCache struct {
	sync.Mutex
	slots map[envKey]*envSlot
}

// prune drops every slot whose process image is no longer in table.
func (c *envCache) prune(table map[int]entry) {
	for k := range c.slots {
		if e, ok := table[k.pid]; !ok || e.Start != k.start || e.comm != k.comm {
			delete(c.slots, k)
		}
	}
}

// tags returns the Tag entries of e's environment, reading it at most once
// per process image (a miss is retried until maxEnvMisses).
func (c *envCache) tags(pid int, e entry) []string {
	k := envKey{pid: pid, start: e.Start, comm: e.comm}
	s := c.slots[k]
	if s == nil {
		s = &envSlot{}
		c.slots[k] = s
	}
	if s.read || s.misses >= maxEnvMisses {
		return s.tags
	}
	env, err := envOf(pid)
	if err != nil || len(env) == 0 {
		s.misses++
		return nil
	}
	prefix := Tag + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			s.tags = append(s.tags, kv)
		}
	}
	s.read = true
	return s.tags
}

func findIn(table map[int]entry, uuid string) []Proc {
	want := Entry(uuid)
	var out []Proc
	for pid, e := range table {
		if e.zombie || excluded(pid) {
			continue
		}
		env, err := envOf(pid)
		if err != nil {
			continue // vanished mid-scan, another user's process, or unreadable: not provably ours
		}
		for _, kv := range env {
			if kv == want {
				out = append(out, e.Proc)
				break
			}
		}
	}
	return out
}

// Descendants snapshots the live process tree under pid (pid itself excluded).
// Call it while pid is still alive: once it exits, its children are reparented
// and the tree can no longer be walked. The snapshot is what proves an untagged
// descendant (one that cleared its environment) was the run's.
func Descendants(pid int) ([]Proc, error) {
	if pid <= 1 {
		return nil, nil
	}
	table, err := listProcs()
	if err != nil {
		return nil, err
	}
	children := map[int][]int{}
	for p, e := range table {
		if !e.zombie {
			children[e.PPID] = append(children[e.PPID], p)
		}
	}
	var out []Proc
	seen := map[int]bool{pid: true}
	queue := []int{pid}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, c := range children[cur] {
			if seen[c] {
				continue
			}
			seen[c] = true
			if !excluded(c) {
				out = append(out, table[c].Proc)
			}
			queue = append(queue, c)
		}
	}
	return out, nil
}

// Reap terminates every process tagged with uuid: SIGTERM, up to grace for them
// to leave (grace <= 0 uses DefaultGrace), then SIGKILL. It returns how many
// processes it signalled. An empty or invalid uuid signals nothing.
func Reap(uuid string, grace time.Duration) (int, error) {
	return ReapSet(uuid, nil, grace)
}

// ReapSet is Reap plus a tree snapshot taken earlier by Descendants: the union of
// the uuid's tagged processes and the snapshot's still-identical survivors is
// terminated. A failed process-table scan reaps nothing and returns the error.
func ReapSet(uuid string, tree []Proc, grace time.Duration) (int, error) {
	if grace <= 0 {
		grace = DefaultGrace
	}
	if !ValidUUID(uuid) && len(tree) == 0 {
		return 0, nil
	}
	table, err := listProcs()
	if err != nil {
		return 0, err
	}

	targets := map[int]Proc{}
	if ValidUUID(uuid) {
		for _, p := range findIn(table, uuid) {
			targets[p.PID] = p
		}
	}
	for _, p := range tree {
		// The PID-reuse guard: a snapshot entry counts only while the same process
		// (same start stamp) still holds that pid.
		if cur, ok := table[p.PID]; ok && !cur.zombie && cur.Start == p.Start && !excluded(p.PID) {
			targets[p.PID] = cur.Proc
		}
	}
	if len(targets) == 0 {
		return 0, nil
	}

	var signalled []Proc
	for _, p := range targets {
		if syscall.Kill(p.PID, syscall.SIGTERM) == nil {
			signalled = append(signalled, p)
		}
	}

	survivors := waitGone(signalled, grace)
	for _, p := range survivors {
		_ = syscall.Kill(p.PID, syscall.SIGKILL)
	}
	if len(survivors) > 0 {
		waitGone(survivors, postKillWait)
	}
	return len(signalled), nil
}

// waitGone polls until none of procs is alive (same pid, same start, not a
// zombie) or d elapses, and returns the ones still alive. Only a process that is
// verified to be the SAME one is ever returned, so the caller's SIGKILL cannot
// land on a recycled pid.
func waitGone(procs []Proc, d time.Duration) []Proc {
	deadline := time.Now().Add(d)
	alive := procs
	for {
		table, err := listProcs()
		if err != nil {
			return nil // cannot verify identity, so nothing is safe to escalate on
		}
		var still []Proc
		for _, p := range alive {
			if cur, ok := table[p.PID]; ok && !cur.zombie && cur.Start == p.Start {
				still = append(still, p)
			}
		}
		alive = still
		if len(alive) == 0 || !time.Now().Before(deadline) {
			return alive
		}
		time.Sleep(pollInterval)
	}
}

// excluded protects the daemon itself, the process that started it, and init.
func excluded(pid int) bool {
	return pid <= 1 || pid == os.Getpid() || pid == os.Getppid()
}
