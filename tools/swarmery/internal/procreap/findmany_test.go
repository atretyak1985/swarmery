package procreap

import (
	"errors"
	"sync"
	"testing"
)

// envCounter wraps an envOf and counts how often each pid's environment was
// read, remembering which reads succeeded.
type envCounter struct {
	mu    sync.Mutex
	inner func(int) ([]string, error)
	reads map[int]int
	ok    map[int]bool
}

func countEnv(t *testing.T) *envCounter {
	t.Helper()
	orig := envOf
	c := &envCounter{inner: orig, reads: map[int]int{}, ok: map[int]bool{}}
	envOf = func(pid int) ([]string, error) {
		env, err := c.inner(pid)
		c.mu.Lock()
		c.reads[pid]++
		if err == nil && len(env) > 0 {
			c.ok[pid] = true
		}
		c.mu.Unlock()
		return env, err
	}
	t.Cleanup(func() { envOf = orig })
	return c
}

func (c *envCounter) reset() (reads map[int]int, ok map[int]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	reads, ok = c.reads, c.ok
	c.reads, c.ok = map[int]int{}, map[int]bool{}
	return reads, ok
}

func pidsOf(ps []Proc) map[int]bool {
	out := map[int]bool{}
	for _, p := range ps {
		out[p.PID] = true
	}
	return out
}

// Two runs' tagged trees are both found by one call, each under its own uuid,
// and an invalid id is ignored rather than matched.
func TestFindMany_FindsTwoTaggedTreesInOneCall(t *testing.T) {
	u1, u2 := newUUID(t), newUUID(t)
	exe, env := helper(t, "sleep")
	a := startHeld(t, WithTag(env, u1), exe)
	a2 := startHeld(t, WithTag(env, u1), exe)
	b := startHeld(t, WithTag(env, u2), exe)
	untagged := startHeld(t, env, exe)

	got, err := FindMany([]string{u1, u2, "not-a-uuid", ""})
	if err != nil {
		t.Fatalf("FindMany: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("FindMany keys = %d (%v), want exactly the two valid uuids", len(got), got)
	}
	g1, g2 := pidsOf(got[u1]), pidsOf(got[u2])
	if len(g1) != 2 || !g1[a.PID] || !g1[a2.PID] {
		t.Errorf("FindMany[%s] = %+v, want pids %d and %d", u1, got[u1], a.PID, a2.PID)
	}
	if len(g2) != 1 || !g2[b.PID] {
		t.Errorf("FindMany[%s] = %+v, want pid %d", u2, got[u2], b.PID)
	}
	if g1[untagged.PID] || g2[untagged.PID] {
		t.Errorf("untagged pid %d was returned", untagged.PID)
	}
	for _, p := range got[u1] {
		if p.PID == a.PID && p.Start != a.Start {
			t.Errorf("FindMany[%s] pid %d start = %q, want %q", u1, p.PID, p.Start, a.Start)
		}
	}

	// Find answers the same as FindMany for one uuid.
	one, err := Find(u1)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if f := pidsOf(one); len(f) != len(g1) || !f[a.PID] || !f[a2.PID] {
		t.Errorf("Find(%s) = %+v, FindMany = %+v — must agree", u1, one, got[u1])
	}
}

// A second call reads no environment the first call already read: each live
// process's environment is read once across calls.
func TestFindMany_ReadsEachEnvOnceAcrossCalls(t *testing.T) {
	u := newUUID(t)
	exe, env := helper(t, "sleep")
	p := startHeld(t, WithTag(env, u), exe)

	c := countEnv(t)
	first, err := FindMany([]string{u})
	if err != nil {
		t.Fatalf("FindMany #1: %v", err)
	}
	if !pidsOf(first[u])[p.PID] {
		t.Fatalf("FindMany #1 = %+v, want pid %d", first, p.PID)
	}
	reads1, ok1 := c.reset()
	if reads1[p.PID] != 1 {
		t.Errorf("first call read pid %d's env %d times, want 1", p.PID, reads1[p.PID])
	}

	second, err := FindMany([]string{u})
	if err != nil {
		t.Fatalf("FindMany #2: %v", err)
	}
	if !pidsOf(second[u])[p.PID] {
		t.Fatalf("FindMany #2 = %+v, want pid %d (served from the cache)", second, p.PID)
	}
	reads2, _ := c.reset()
	for pid, n := range reads2 {
		if ok1[pid] {
			t.Errorf("second call re-read pid %d's env (%d times) although the first call read it", pid, n)
		}
	}
}

// A recycled pid — same pid, new start — is a different process: its
// environment is read again and it is matched by its own tag, not the old one.
func TestFindMany_RereadsRecycledPid(t *testing.T) {
	u1, u2 := newUUID(t), newUUID(t)
	const pid = 900101
	origL := listProcs
	t.Cleanup(func() { listProcs = origL })
	start := "recycle-test-1"
	listProcs = func() (map[int]entry, error) {
		return map[int]entry{pid: {Proc: Proc{PID: pid, PPID: 1, Start: start}}}, nil
	}
	c := countEnv(t)
	tag := Entry(u1)
	c.inner = func(p int) ([]string, error) {
		if p != pid {
			return nil, errors.New("not in the fake table")
		}
		return []string{"PATH=/bin", tag}, nil
	}

	got, err := FindMany([]string{u1, u2})
	if err != nil {
		t.Fatalf("FindMany #1: %v", err)
	}
	if len(got[u1]) != 1 || got[u1][0].PID != pid || len(got[u2]) != 0 {
		t.Fatalf("FindMany #1 = %+v, want pid %d under %s only", got, pid, u1)
	}

	start, tag = "recycle-test-2", Entry(u2)
	got, err = FindMany([]string{u1, u2})
	if err != nil {
		t.Fatalf("FindMany #2: %v", err)
	}
	if len(got[u1]) != 0 || len(got[u2]) != 1 || got[u2][0].Start != "recycle-test-2" {
		t.Errorf("FindMany #2 = %+v, want the recycled pid under %s with its new start", got, u2)
	}
	if reads, _ := c.reset(); reads[pid] != 2 {
		t.Errorf("pid %d's env read %d times over a recycle, want 2 (once per process)", pid, reads[pid])
	}
}

// Nothing to look for means no scan at all; a failed scan is an error and
// finds nothing; an unreadable environment is never ours.
func TestFindMany_EmptyScanFailureAndUnreadable(t *testing.T) {
	origL := listProcs
	t.Cleanup(func() { listProcs = origL })
	scans := 0
	boom := errors.New("scan failed")
	listProcs = func() (map[int]entry, error) {
		scans++
		return nil, boom
	}
	if got, err := FindMany(nil); got != nil || err != nil || scans != 0 {
		t.Errorf("FindMany(nil) = %v, %v after %d scans; want nil, nil, no scan", got, err, scans)
	}
	if got, err := FindMany([]string{"", "nope"}); got != nil || err != nil || scans != 0 {
		t.Errorf("FindMany(invalid) = %v, %v after %d scans; want nil, nil, no scan", got, err, scans)
	}
	u := newUUID(t)
	if got, err := FindMany([]string{u}); !errors.Is(err, boom) || len(got) != 0 {
		t.Errorf("FindMany with a failed scan = %v, %v; want nothing and the scan error", got, err)
	}

	const pid = 900102
	listProcs = func() (map[int]entry, error) {
		return map[int]entry{
			pid:     {Proc: Proc{PID: pid, Start: "unreadable-test"}},
			pid + 1: {Proc: Proc{PID: pid + 1, Start: "zombie-test"}, zombie: true},
		}, nil
	}
	c := countEnv(t)
	c.inner = func(p int) ([]string, error) {
		if p == pid {
			return nil, errors.New("another user's process")
		}
		return []string{Entry(u)}, nil
	}
	for i := 0; i < 3; i++ {
		got, err := FindMany([]string{u})
		if err != nil || len(got[u]) != 0 {
			t.Errorf("FindMany over an unreadable env and a zombie = %+v, %v; want nothing", got, err)
		}
	}
	if reads, _ := c.reset(); reads[pid+1] != 0 {
		t.Errorf("a zombie's env was read %d times, want 0", reads[pid+1])
	}
}
