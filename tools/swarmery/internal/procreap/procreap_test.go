package procreap

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Every process these tests signal is one the test itself started (directly or
// as a descendant of a shell it started), and every uuid is freshly random, so a
// tag scan can only ever match this test's own processes.
//
// The long-lived subjects are THIS test binary re-executed in helper mode, not
// /bin/sleep: macOS hides the environment of Apple platform binaries from
// kern.procargs2 (and so from `ps -E`) even for the caller's own processes, while
// a third-party binary — a Go test binary, node — exposes it. The production case
// (node test workers) is the visible kind.

const helperEnv = "PROCREAP_TEST_HELPER"

func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "sleep":
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	case "ignoreterm":
		signal.Ignore(syscall.SIGTERM)
		time.Sleep(5 * time.Minute)
		os.Exit(0)
	case "escape":
		// Start this binary again in sleep mode in a NEW process group, print
		// its pid and exit without waiting: the child keeps the inherited
		// environment (and tag), leads its own group and is reparented away.
		exe, err := os.Executable()
		if err != nil {
			os.Exit(2)
		}
		child := exec.Command(exe)
		child.Env = append(os.Environ(), helperEnv+"=sleep") // exec keeps the last value of a duplicate key
		child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := child.Start(); err != nil {
			os.Exit(2)
		}
		fmt.Println(child.Process.Pid)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func newUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// helper returns the test binary path and an env that makes it run mode, with
// any inherited tag removed (the test binary may itself run inside a tagged
// session).
func helper(t *testing.T, mode string) (string, []string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe, append(WithTag(os.Environ(), ""), helperEnv+"="+mode)
}

func lookup(t *testing.T, pid int) (entry, bool) {
	t.Helper()
	table, err := listProcs()
	if err != nil {
		t.Fatalf("listProcs: %v", err)
	}
	e, ok := table[pid]
	return e, ok
}

func aliveAs(t *testing.T, p Proc) bool {
	t.Helper()
	e, ok := lookup(t, p.PID)
	return ok && !e.zombie && e.Start == p.Start
}

func procOf(t *testing.T, pid int) Proc {
	t.Helper()
	e, ok := lookup(t, pid)
	if !ok {
		t.Fatalf("pid %d not in the process table", pid)
	}
	return e.Proc
}

// killOwn is cleanup for a process the test started: only while it is still the
// same process.
func killOwn(t *testing.T, p Proc) {
	t.Helper()
	if aliveAs(t, p) {
		_ = syscall.Kill(p.PID, syscall.SIGKILL)
	}
}

// waitEnvVisible blocks until pid's environment can be read (a freshly exec'd
// process may not have it in place for the first instant).
func waitEnvVisible(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if env, err := envOf(pid); err == nil && len(env) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("pid %d environment never became readable", pid)
}

// startEscaped runs the helper in "escape" mode with env: it starts a sleeper
// in a NEW process group, prints its pid and exits, so the sleeper is
// reparented away from it — the escape procgroup.Drain cannot reach. It does
// not lean on `set -m`: dash (/bin/sh on Ubuntu) turns job control off without
// a tty, so the background job would stay in the shell's group.
func startEscaped(t *testing.T, env []string, exe string) Proc {
	t.Helper()
	cmd := exec.Command(exe)
	cmd.Env = append(env, helperEnv+"=escape") // overrides the env's own helper mode
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("escaped spawn: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("escaped spawn printed %q", out)
	}
	p := procOf(t, pid)
	t.Cleanup(func() { killOwn(t, p) })
	waitEnvVisible(t, pid)
	return p
}

// startHeld starts a long-lived process in its own group and registers cleanup
// that kills that group and reaps it.
func startHeld(t *testing.T, env []string, name string, args ...string) Proc {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", name, err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	waitEnvVisible(t, cmd.Process.Pid)
	return procOf(t, cmd.Process.Pid)
}

// (a) + Addendum: a tagged process that escaped into its own process group and
// whose parent exited (reparented away from it) is found by its tag and reaped.
func TestReap_KillsEscapedTaggedOrphan(t *testing.T) {
	uuid := newUUID(t)
	exe, env := helper(t, "sleep")
	child := startEscaped(t, WithTag(env, uuid), exe)

	pgid, err := syscall.Getpgid(child.PID)
	if err != nil {
		t.Fatalf("getpgid: %v", err)
	}
	if pgid != child.PID {
		t.Fatalf("child pgid=%d, want its own group %d — the escape this test needs did not happen", pgid, child.PID)
	}
	if child.PPID == os.Getpid() {
		t.Fatalf("child ppid=%d is the test; want it reparented after its shell exited", child.PPID)
	}

	found, err := Find(uuid)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(found) != 1 || found[0].PID != child.PID {
		t.Fatalf("Find(%s) = %+v, want exactly pid %d", uuid, found, child.PID)
	}

	n, err := Reap(uuid, time.Second)
	if err != nil {
		t.Fatalf("Reap: %v", err)
	}
	if n != 1 {
		t.Errorf("Reap signalled %d, want 1", n)
	}
	if aliveAs(t, child) {
		t.Errorf("tagged orphan %d survived Reap", child.PID)
	}
}

// (b) + Addendum: untagged processes, processes tagged with another session's
// uuid, and a process whose ARGV names the checkout paths and even the exact tag
// entry (but whose environment does not carry it) are never signalled.
func TestReap_SparesUntaggedOtherUUIDAndArgvLookalikes(t *testing.T) {
	uuid, other := newUUID(t), newUUID(t)
	wd, _ := os.Getwd()
	exe, env := helper(t, "sleep")

	untagged := startHeld(t, env, exe)
	otherTagged := startHeld(t, WithTag(env, other), exe)
	lookalike := startHeld(t, env, exe, Entry(uuid), "/Volumes/Work/swarmery", wd)
	target := startHeld(t, WithTag(env, uuid), exe)

	n, err := Reap(uuid, time.Second)
	if err != nil {
		t.Fatalf("Reap: %v", err)
	}
	if n != 1 {
		t.Errorf("Reap signalled %d, want only the one tagged process", n)
	}
	if aliveAs(t, target) {
		t.Errorf("tagged target %d survived", target.PID)
	}
	for name, p := range map[string]Proc{"untagged": untagged, "other-uuid": otherTagged, "argv-lookalike": lookalike} {
		if !aliveAs(t, p) {
			t.Errorf("%s process %d was signalled", name, p.PID)
		}
	}
}

// (c) an empty uuid — and a non-uuid id — signal nothing, even with processes
// carrying exactly that (degenerate) tag entry.
func TestReap_EmptyOrInvalidUUIDSignalsNothing(t *testing.T) {
	exe, env := helper(t, "sleep")
	emptyTagged := startHeld(t, append(env, Tag+"="), exe)
	shortTagged := startHeld(t, append(env, Tag+"=u-1"), exe)

	for _, id := range []string{"", "u-1"} {
		n, err := Reap(id, time.Second)
		if err != nil || n != 0 {
			t.Errorf("Reap(%q) = %d, %v; want 0, nil", id, n, err)
		}
		if found, err := Find(id); err != nil || len(found) != 0 {
			t.Errorf("Find(%q) = %+v, %v; want nothing", id, found, err)
		}
	}
	if !aliveAs(t, emptyTagged) || !aliveAs(t, shortTagged) {
		t.Error("a process was signalled for an empty/invalid uuid")
	}
}

// Addendum: an UNTAGGED descendant (its environment cleared down to the helper
// switch) is reaped through a tree snapshot taken while its parent was alive,
// after the parent exits and it is reparented.
func TestReapSet_TreeSnapshotReachesReparentedUntaggedGrandchild(t *testing.T) {
	exe, _ := helper(t, "sleep")
	cmd := exec.Command("/bin/sh", "-c",
		`set -m; env -i `+helperEnv+`=sleep "$0" >/dev/null 2>&1 & echo $!; read x`, exe)
	cmd.Env = WithTag(os.Environ(), "")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("read child pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("child pid %q", line)
	}
	waitEnvVisible(t, pid)
	grandchild := procOf(t, pid)
	t.Cleanup(func() { killOwn(t, grandchild) })

	tree, err := Descendants(cmd.Process.Pid)
	if err != nil {
		t.Fatalf("Descendants: %v", err)
	}
	inTree := false
	for _, p := range tree {
		if p.PID == grandchild.PID {
			inTree = true
		}
	}
	if !inTree {
		t.Fatalf("snapshot %+v misses the grandchild %d", tree, grandchild.PID)
	}

	_ = stdin.Close() // the shell exits; the grandchild is orphaned
	_ = cmd.Wait()

	n, err := ReapSet(newUUID(t), tree, time.Second)
	if err != nil {
		t.Fatalf("ReapSet: %v", err)
	}
	if n != 1 {
		t.Errorf("ReapSet signalled %d, want 1", n)
	}
	if aliveAs(t, grandchild) {
		t.Errorf("reparented grandchild %d survived", grandchild.PID)
	}
}

// The PID-reuse guard: a snapshot entry whose start stamp no longer matches the
// process now holding that pid is a different process and is not signalled.
func TestReapSet_SkipsRecycledPid(t *testing.T) {
	exe, env := helper(t, "sleep")
	p := startHeld(t, env, exe)
	stale := p
	stale.Start = "0.000001"
	n, err := ReapSet("", []Proc{stale}, time.Second)
	if err != nil || n != 0 {
		t.Errorf("ReapSet(stale) = %d, %v; want 0, nil", n, err)
	}
	if !aliveAs(t, p) {
		t.Error("a pid whose start stamp changed was signalled")
	}
}

// SIGTERM-ignoring processes are escalated to SIGKILL after the grace.
func TestReap_EscalatesToSIGKILL(t *testing.T) {
	uuid := newUUID(t)
	exe, env := helper(t, "ignoreterm")
	stubborn := startHeld(t, WithTag(env, uuid), exe)
	time.Sleep(200 * time.Millisecond) // let the helper install its SIGTERM ignore
	n, err := Reap(uuid, 200*time.Millisecond)
	if err != nil || n != 1 {
		t.Fatalf("Reap = %d, %v; want 1, nil", n, err)
	}
	if aliveAs(t, stubborn) {
		t.Error("a TERM-ignoring tagged process survived the SIGKILL escalation")
	}
}

// A failed scan reaps nothing and says so.
func TestReapAndFind_ScanFailureReapsNothing(t *testing.T) {
	orig := listProcs
	t.Cleanup(func() { listProcs = orig })
	boom := errors.New("scan failed")
	listProcs = func() (map[int]entry, error) { return nil, boom }

	uuid := newUUID(t)
	if n, err := Reap(uuid, time.Second); n != 0 || !errors.Is(err, boom) {
		t.Errorf("Reap = %d, %v; want 0, scan error", n, err)
	}
	if _, err := Find(uuid); !errors.Is(err, boom) {
		t.Errorf("Find err = %v, want scan error", err)
	}
	if _, err := Descendants(12345); !errors.Is(err, boom) {
		t.Errorf("Descendants err = %v, want scan error", err)
	}
	if got := waitGone([]Proc{{PID: 12345, Start: "x"}}, time.Second); got != nil {
		t.Errorf("waitGone with a broken scan = %+v, want nothing to escalate", got)
	}
}

func TestFind_SkipsUnreadableEnvAndExcludedPids(t *testing.T) {
	uuid := newUUID(t)
	origL, origE := listProcs, envOf
	t.Cleanup(func() { listProcs, envOf = origL, origE })
	listProcs = func() (map[int]entry, error) {
		return map[int]entry{
			os.Getpid(): {Proc: Proc{PID: os.Getpid(), Start: "s"}},
			1:           {Proc: Proc{PID: 1, Start: "s"}},
			900001:      {Proc: Proc{PID: 900001, Start: "s"}},
			900002:      {Proc: Proc{PID: 900002, Start: "s"}, zombie: true},
		}, nil
	}
	// 900001 is the only real candidate; make its env unreadable.
	envOf = func(pid int) ([]string, error) {
		if pid == 900001 {
			return nil, errors.New("gone")
		}
		return []string{Entry(uuid)}, nil
	}
	got, err := Find(uuid)
	if err != nil || len(got) != 0 {
		t.Errorf("Find = %+v, %v; want nothing (self, init, zombie and unreadable are all excluded)", got, err)
	}
}

func TestDescendants_TrivialRoots(t *testing.T) {
	for _, pid := range []int{0, 1, -5} {
		if got, err := Descendants(pid); err != nil || got != nil {
			t.Errorf("Descendants(%d) = %+v, %v; want nil, nil", pid, got, err)
		}
	}
}

func TestValidUUID(t *testing.T) {
	good := []string{"0f8fad5b-d9cb-469f-a165-70867728950e", "0F8FAD5B-D9CB-469F-A165-70867728950E"}
	bad := []string{"", "u", "u-tree", "0f8fad5b-d9cb-469f-a165-70867728950", "0f8fad5bxd9cb-469f-a165-70867728950e",
		"0f8fad5b-d9cb-469f-a165-70867728950g", " 0f8fad5b-d9cb-469f-a165-70867728950e"}
	for _, s := range good {
		if !ValidUUID(s) {
			t.Errorf("ValidUUID(%q) = false", s)
		}
	}
	for _, s := range bad {
		if ValidUUID(s) {
			t.Errorf("ValidUUID(%q) = true", s)
		}
	}
}

func TestWithTag(t *testing.T) {
	uuid := "0f8fad5b-d9cb-469f-a165-70867728950e"
	in := []string{"A=1", Tag + "=inherited", "B=2"}
	got := WithTag(in, uuid)
	want := []string{"A=1", "B=2", Entry(uuid)}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("WithTag = %q, want %q", got, want)
	}
	if in[1] != Tag+"=inherited" {
		t.Error("WithTag modified its input")
	}
	if got := WithTag(in, "not-a-uuid"); strings.Join(got, "|") != "A=1|B=2" {
		t.Errorf("WithTag(invalid) = %q, want the inherited tag stripped and none added", got)
	}
}
