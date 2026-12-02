package runcore

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procgroup"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// reapRecorder captures the Adopter's Snapshot/Reap seams.
type reapRecorder struct {
	mu        sync.Mutex
	snapshots []int
	reaps     []string
	trees     [][]procreap.Proc
}

func (r *reapRecorder) snapshot(pid int) []procreap.Proc {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshots = append(r.snapshots, pid)
	return []procreap.Proc{{PID: pid + 1, PPID: pid, Start: "s"}}
}

func (r *reapRecorder) reap(_ string, uuid string, tree []procreap.Proc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reaps = append(r.reaps, uuid)
	r.trees = append(r.trees, tree)
}

func (r *reapRecorder) state() ([]int, []string, [][]procreap.Proc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]int(nil), r.snapshots...), append([]string(nil), r.reaps...), append([][]procreap.Proc(nil), r.trees...)
}

// A Stop on an adopted run snapshots the tree first; when the pid is gone the
// reap gets the run's uuid and that snapshot.
func TestAdopt_StopSnapshotsTreeAndEndReaps(t *testing.T) {
	tr := &fakeTracked{candidates: []Candidate{{ID: 11, UUID: "uuid-11"}}}
	rec := &reapRecorder{}
	var alive atomic.Bool
	alive.Store(true)
	slots := NewSlots(2)
	a := Adopter{
		Slots: slots, Tracked: tr,
		FindRun:   func(string) (int, bool) { return 500, true },
		ProcAlive: func(int) bool { return alive.Load() },
		Poll:      time.Millisecond,
		Go:        func(fn func()) { go fn() },
		Snapshot:  rec.snapshot,
		Reap:      rec.reap,
	}
	if _, err := a.AdoptSurvivors(); err != nil {
		t.Fatal(err)
	}
	if !slots.Cancel(SlotKey("faketest", 11)) {
		t.Fatal("Cancel found no live run")
	}
	snaps, reaps, _ := rec.state()
	if !reflect.DeepEqual(snaps, []int{500}) || len(reaps) != 0 {
		t.Fatalf("after Stop: snapshots=%v reaps=%v; want one snapshot of pid 500 and no reap yet", snaps, reaps)
	}

	alive.Store(false)
	waitUntil(t, func() bool { _, ended, _, _ := tr.snapshot(); return len(ended) == 1 }, "the adopted run to end")
	_, reaps, trees := rec.state()
	if !reflect.DeepEqual(reaps, []string{"uuid-11"}) {
		t.Fatalf("reaps = %v, want [uuid-11]", reaps)
	}
	if len(trees[0]) != 1 || trees[0][0].PID != 501 {
		t.Errorf("reap got tree %+v, want the Stop-time snapshot", trees[0])
	}
}

// A natural end reaps by tag (no snapshot), and reaps even when something else
// already closed the row out — escaped processes outlive a stamped row too.
func TestAdopt_NaturalEndAndReleasedElsewhereStillReap(t *testing.T) {
	tr := &fakeTracked{candidates: []Candidate{{ID: 12, UUID: "uuid-12"}, {ID: 13, UUID: "uuid-13"}}}
	rec := &reapRecorder{}
	var alive atomic.Bool
	alive.Store(true)
	slots := NewSlots(4)
	a := Adopter{
		Slots: slots, Tracked: tr,
		FindRun:   func(string) (int, bool) { return 600, true },
		ProcAlive: func(int) bool { return alive.Load() },
		Poll:      time.Millisecond,
		Go:        func(fn func()) { go fn() },
		Snapshot:  rec.snapshot,
		Reap:      rec.reap,
	}
	if _, err := a.AdoptSurvivors(); err != nil {
		t.Fatal(err)
	}
	slots.Release(SlotKey("faketest", 13)) // closed out elsewhere
	alive.Store(false)
	waitUntil(t, func() bool { _, r, _ := rec.state(); return len(r) == 2 }, "both adopted runs to be reaped")

	snaps, _, trees := rec.state()
	if len(snaps) != 0 {
		t.Errorf("a natural end took a tree snapshot: %v", snaps)
	}
	for i, tree := range trees {
		if tree != nil {
			t.Errorf("reap %d got tree %+v, want nil (tag only)", i, tree)
		}
	}
	_, ended, _, _ := tr.snapshot()
	if !reflect.DeepEqual(ended, []int64{12}) {
		t.Errorf("ended = %v, want only [12] (13 was closed out elsewhere)", ended)
	}
}

// killTracked is phaserun's/planrun's Stop policy in miniature: the Kill hook
// signals the orphan's process group.
type killTracked struct {
	fakeTracked
	pid int
}

func (k *killTracked) Adopt(c Candidate, pid int) (AdoptHooks, bool) {
	h, ok := k.fakeTracked.Adopt(c, pid)
	inner := h.Kill
	h.Kill = func() {
		_ = procgroup.Kill(pid)
		inner()
	}
	return h, ok
}

// End to end with real processes and the production Snapshot/Reap: an adopted
// "claude" (a tagged script leading its own group) left an escaped, tagged
// helper behind. After a Stop, the group kill takes the script and the reap takes
// the helper.
func TestAdopt_RealOrphanStopReapsEscapedDescendant(t *testing.T) {
	uuid := NewUUID()
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "helper.pid")

	leader := exec.Command("/bin/sh", "-c",
		"set -m\n"+runcoreHelperEnv+"=sleep \"$0\" >/dev/null 2>&1 &\necho $! > "+pidFile+"\nwait\n", helperExe(t))
	leader.Env = procreap.WithTag(os.Environ(), uuid)
	leader.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := leader.Start(); err != nil {
		t.Fatal(err)
	}
	var exited atomic.Bool
	go func() { _ = leader.Wait(); exited.Store(true) }()
	t.Cleanup(func() { _ = procgroup.Kill(leader.Process.Pid) })

	helper := waitForPid(t, pidFile)
	cleanupPid(t, helper)
	time.Sleep(100 * time.Millisecond) // helper exec'd, env in place

	tr := &killTracked{fakeTracked: fakeTracked{candidates: []Candidate{{ID: 21, UUID: uuid}}}}
	slots := NewSlots(2)
	a := Adopter{
		Slots: slots, Tracked: tr,
		FindRun:   func(string) (int, bool) { return leader.Process.Pid, true },
		ProcAlive: func(int) bool { return !exited.Load() },
		Poll:      10 * time.Millisecond,
		Go:        func(fn func()) { go fn() },
	}
	if _, err := a.AdoptSurvivors(); err != nil {
		t.Fatal(err)
	}
	if !slots.Cancel(SlotKey("faketest", 21)) {
		t.Fatal("Cancel found no live run")
	}
	waitUntil(t, func() bool { _, ended, _, _ := tr.snapshot(); return len(ended) == 1 }, "the adopted run to end")
	if !gone(helper) {
		t.Errorf("the adopted run's escaped helper %d survived its Stop", helper)
	}
}
