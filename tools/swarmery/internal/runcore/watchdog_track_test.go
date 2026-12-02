package runcore

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procreap"
)

// trackRecorder is a fake watchdog: it records Track/Untrack in order, and
// whether the tracked pid was alive when Track was called.
type trackRecorder struct {
	mu        sync.Mutex
	events    []string
	budgets   []procbudget.Budgets
	pidAlive  []bool
	trackedAt map[string]int
}

func (r *trackRecorder) Track(uuid string, pid int, b procbudget.Budgets) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.trackedAt == nil {
		r.trackedAt = map[string]int{}
	}
	r.events = append(r.events, fmt.Sprintf("track %s %d", uuid, pid))
	r.budgets = append(r.budgets, b)
	r.pidAlive = append(r.pidAlive, syscall.Kill(pid, 0) == nil)
	r.trackedAt[uuid] = pid
}

func (r *trackRecorder) Untrack(uuid string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, "untrack "+uuid)
	delete(r.trackedAt, uuid)
}

func (r *trackRecorder) state() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

func installTracker(t *testing.T, tr ProcTracker) {
	t.Helper()
	SetProcTracker(tr)
	t.Cleanup(func() { SetProcTracker(nil) })
}

// Start registers the run's claude pid with the watchdog while it runs, with
// the spawn's session budget, and removes it once Start is done with it.
func TestStart_TracksAndUntracksWithTheWatchdog(t *testing.T) {
	t.Setenv(TestBudgetEnv, "3")
	t.Setenv(SessionMemEnv, "off")
	t.Setenv(CmdTimeoutEnv, "7m")
	rec := &trackRecorder{}
	installTracker(t, rec)

	uuid := NewUUID()
	res, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: uuid, Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin:           fakeBin(t, "printf '%s' \"$$\"\n"),
		CaptureStdout: true,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(res.Output))
	if err != nil {
		t.Fatalf("fake claude printed %q", res.Output)
	}
	want := []string{fmt.Sprintf("track %s %d", uuid, pid), "untrack " + uuid}
	if got := rec.state(); !reflect.DeepEqual(got, want) {
		t.Fatalf("watchdog calls = %v, want %v", got, want)
	}
	if !rec.pidAlive[0] {
		t.Error("Track was called for a pid that was not running")
	}
	if b := rec.budgets[0]; b != (procbudget.Budgets{Workers: 3, MemMB: 0, CmdTimeout: 7 * time.Minute}) {
		t.Errorf("tracked budgets = %+v, want workers 3, memory off, 7m", b)
	}
}

// Every end path untracks: a nonzero exit and a cancelled run included. A
// session id that is not a canonical uuid is never tracked, and a spawn that
// never started has nothing to track.
func TestStart_UntracksOnEveryEndPath(t *testing.T) {
	rec := &trackRecorder{}
	installTracker(t, rec)

	failing := NewUUID()
	if _, err := (ClaudeRunner{Engine: "test"}).Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: failing, Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin: fakeBin(t, "exit 3\n"),
	}); err != nil {
		t.Fatal(err)
	}

	cancelled := NewUUID()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = (ClaudeRunner{Engine: "test"}).Start(ctx, Spec{
			Prompt: "p", SessionUUID: cancelled, Cwd: t.TempDir(), Timeout: 30 * time.Second,
			Bin: fakeBin(t, "exec sleep 30\n"),
		})
	}()
	waitUntil(t, func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		_, ok := rec.trackedAt[cancelled]
		return ok
	}, "the cancellable run to be tracked")
	cancel()
	<-done

	if _, err := (ClaudeRunner{Engine: "test"}).Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: "not-a-uuid", Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin: fakeBin(t, "exit 0\n"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := (ClaudeRunner{Engine: "test"}).Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: NewUUID(), Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin: func() (string, error) { return "/nonexistent/claude", nil },
	}); err == nil {
		t.Fatal("a missing binary started")
	}

	got := rec.state()
	if len(got) != 4 || !strings.HasPrefix(got[0], "track "+failing) || got[1] != "untrack "+failing ||
		!strings.HasPrefix(got[2], "track "+cancelled) || got[3] != "untrack "+cancelled {
		t.Fatalf("watchdog calls = %v, want track/untrack for the failing and the cancelled run only", got)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.trackedAt) != 0 {
		t.Errorf("still tracked after Start returned: %v", rec.trackedAt)
	}
}

// Without a watchdog installed Start still runs (the CLI, every other test).
func TestStart_NoWatchdogInstalled(t *testing.T) {
	SetProcTracker(nil)
	res, err := ClaudeRunner{Engine: "test"}.Start(context.Background(), Spec{
		Prompt: "p", SessionUUID: NewUUID(), Cwd: t.TempDir(), Timeout: 30 * time.Second,
		Bin: fakeBin(t, "exit 0\n"),
	})
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("Start = %+v, %v", res, err)
	}
}

// The real watchdog, end to end through Start: while the run is up its tree is
// sampled; once Start returns the session is gone from the watchdog.
func TestStart_RealWatchdogSamplesTheRun(t *testing.T) {
	w := procbudget.New(procbudget.Config{RunDir: t.TempDir(), Interval: 50 * time.Millisecond, Logf: t.Logf})
	installTracker(t, w)
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() { w.Run(ctx); close(runDone) }()
	defer func() { cancel(); <-runDone }() // no t.Logf after the test returns

	uuid := NewUUID()
	var sampled atomic.Bool
	runCtx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = (ClaudeRunner{Engine: "test"}).Start(runCtx, Spec{
			Prompt: "p", SessionUUID: uuid, Cwd: t.TempDir(), Timeout: 30 * time.Second,
			Bin: fakeBin(t, "sleep 30 &\nwait\n"),
		})
	}()
	waitUntil(t, func() bool {
		st, ok := w.Stats(uuid)
		if ok && st.Procs >= 2 {
			sampled.Store(true)
		}
		return sampled.Load()
	}, "the watchdog to sample the run's tree (claude + its child)")
	stop()
	<-done
	if _, ok := w.Stats(uuid); ok {
		t.Error("the watchdog still holds the run after Start returned")
	}
}

// An adopted run is tracked by the pid findRun matched, with the current
// session budget, and untracked after its teardown reap — on a Stop as well as
// on a natural end.
func TestAdopt_TracksAndUntracksAfterReap(t *testing.T) {
	t.Setenv(TestBudgetEnv, "2")
	rec := &trackRecorder{}
	installTracker(t, rec)

	u1, u2 := NewUUID(), NewUUID()
	tr := &fakeTracked{candidates: []Candidate{{ID: 21, UUID: u1}, {ID: 22, UUID: "not-a-uuid"}}}
	var order []string
	var mu sync.Mutex
	var alive atomic.Bool
	alive.Store(true)
	pids := map[string]int{u1: 701, u2: 702, "not-a-uuid": 703}
	slots := NewSlots(4)
	a := Adopter{
		Slots: slots, Tracked: tr,
		FindRun:   func(u string) (int, bool) { return pids[u], true },
		ProcAlive: func(int) bool { return alive.Load() },
		Poll:      time.Millisecond,
		Go:        func(fn func()) { go fn() },
		Snapshot:  func(int) []procreap.Proc { return nil },
		Reap: func(_ string, uuid string, _ []procreap.Proc) {
			mu.Lock()
			defer mu.Unlock()
			order = append(order, "reap "+uuid)
			rec.mu.Lock()
			_, still := rec.trackedAt[uuid]
			rec.mu.Unlock()
			if !still && uuid == u1 {
				order = append(order, "BUG: untracked before the reap")
			}
		},
	}
	if _, err := a.AdoptSurvivors(); err != nil {
		t.Fatal(err)
	}
	if got := rec.state(); !reflect.DeepEqual(got, []string{fmt.Sprintf("track %s 701", u1)}) {
		t.Fatalf("after adoption: %v, want only the uuid run tracked by its pid", got)
	}
	if rec.budgets[0].Workers != 2 {
		t.Errorf("adopted budget = %+v, want the current session budget (2 workers)", rec.budgets[0])
	}

	alive.Store(false)
	waitUntil(t, func() bool {
		_, ended, _, _ := tr.snapshot()
		return len(ended) == 2
	}, "both adopted runs to end")
	if got := rec.state(); !reflect.DeepEqual(got, []string{fmt.Sprintf("track %s 701", u1), "untrack " + u1}) {
		t.Fatalf("after the end: %v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, o := range order {
		if strings.HasPrefix(o, "BUG") {
			t.Error(o)
		}
	}
}

func TestSessionBudget_BudgetsMapsOffToZero(t *testing.T) {
	b := ResolveSessionBudget(func(k string) string {
		return map[string]string{TestBudgetEnv: "off", SessionMemEnv: "off", CmdTimeoutEnv: "off"}[k]
	}, 12, 4, 49152)
	if got := b.Budgets(); got != (procbudget.Budgets{}) || !got.Off() {
		t.Errorf("all-off budget = %+v, want zero (sample only)", got)
	}
	b = ResolveSessionBudget(func(string) string { return "" }, 12, 4, 49152)
	if got := b.Budgets(); got != (procbudget.Budgets{Workers: 2, MemMB: 9216, CmdTimeout: DefaultCmdTimeout}) {
		t.Errorf("default budget = %+v", got)
	}
}
