package procbudget

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testUUID  = "11111111-2222-3333-4444-555555555555"
	otherUUID = "99999999-8888-7777-6666-555555555555"
	claudePID = 100
)

// fakeTable is the fake snapshot provider: the test edits the table between
// ticks.
type fakeTable struct {
	mu    sync.Mutex
	procs []Proc
	err   error
	calls int
}

func (f *fakeTable) set(procs ...Proc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.procs = procs
}

func (f *fakeTable) snapshot(context.Context) ([]Proc, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return append([]Proc(nil), f.procs...), f.err
}

// fakeSignaller records every plan instead of signalling anything.
type fakeSignaller struct {
	mu    sync.Mutex
	plans []KillPlan
	err   error
}

func (f *fakeSignaller) Stop(plan KillPlan, _ time.Duration) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.plans = append(f.plans, plan)
	return len(plan.Procs), f.err
}

func (f *fakeSignaller) got() []KillPlan {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]KillPlan(nil), f.plans...)
}

type harness struct {
	t     *testing.T
	w     *Watchdog
	table *fakeTable
	sig   *fakeSignaller
	now   time.Time
	logs  []string
	logMu sync.Mutex
	dir   string
	tags  map[string][]int
	scans int
}

func newHarness(t *testing.T, mutate func(*Config)) *harness {
	h := &harness{t: t, table: &fakeTable{}, sig: &fakeSignaller{}, dir: t.TempDir(), tags: map[string][]int{},
		now: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)}
	cfg := Config{
		RunDir:   h.dir,
		Snapshot: h.table.snapshot,
		FindTagged: func(uuid string) ([]int, error) {
			h.scans++
			return h.tags[uuid], nil
		},
		Signaller: h.sig,
		Now:       func() time.Time { return h.now },
		Logf: func(f string, a ...any) {
			h.logMu.Lock()
			defer h.logMu.Unlock()
			h.logs = append(h.logs, fmt.Sprintf(f, a...))
		},
	}
	if mutate != nil {
		mutate(&cfg)
	}
	h.w = New(cfg)
	return h
}

// tick advances the fake clock by the interval, samples and waits for stops.
func (h *harness) tick() {
	h.now = h.now.Add(DefaultInterval)
	h.w.Tick(context.Background())
	h.w.Wait()
}

func (h *harness) logged(sub string) bool {
	h.logMu.Lock()
	defer h.logMu.Unlock()
	for _, l := range h.logs {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func (h *harness) events(uuid string) []Event {
	h.t.Helper()
	f, err := os.Open(filepath.Join(h.dir, uuid, EventsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	var out []Event
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var ev Event
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			h.t.Fatalf("bad event line %q: %v", sc.Text(), err)
		}
		out = append(out, ev)
	}
	return out
}

func p(pid, ppid, pgid int, rssKB int64, elapsed time.Duration, cmd string) Proc {
	return Proc{PID: pid, PPID: ppid, PGID: pgid, RSSKB: rssKB, Elapsed: elapsed, Start: fmt.Sprintf("start-%d", pid), Command: cmd}
}

const jestWorker = "node /r/node_modules/jest-worker/build/workers/processChild.js"

// table4 is a session whose shell 200 runs turbo → jest with four workers, a
// second shell 300 runs jest with one worker, and 400 is a dev server.
func table4() []Proc {
	return []Proc{
		p(1, 0, 1, 0, time.Hour, "launchd"),
		p(claudePID, 1, claudePID, 300_000, time.Hour, "claude -p --session-id "+testUUID),
		p(200, claudePID, 200, 1_000, 3*time.Minute, "/bin/bash -c source s && eval 'pnpm turbo run test --concurrency=4' < /dev/null && pwd -P >| /tmp/x"),
		p(210, 200, 200, 50_000, 3*time.Minute, "turbo run test --concurrency=4"),
		p(220, 210, 200, 80_000, 3*time.Minute, "node /r/node_modules/.bin/jest"),
		p(221, 220, 200, 400_000, 2*time.Minute, jestWorker),
		p(222, 220, 200, 400_000, 2*time.Minute, jestWorker),
		p(223, 220, 200, 400_000, 2*time.Minute, jestWorker),
		p(224, 220, 200, 400_000, 2*time.Minute, jestWorker),
		p(300, claudePID, 300, 1_000, time.Minute, "/bin/bash -c eval 'npx jest a.test.ts' < /dev/null"),
		p(310, 300, 300, 80_000, time.Minute, "node /r/node_modules/.bin/jest a.test.ts"),
		p(311, 310, 300, 300_000, time.Minute, jestWorker),
		p(400, claudePID, 400, 1_000, 2*time.Hour, "/bin/bash -c eval 'pnpm dev' < /dev/null"),
		p(410, 400, 400, 200_000, 2*time.Hour, "node /r/node_modules/.bin/vite"),
	}
}

func assertNoClaude(t *testing.T, plans []KillPlan) {
	t.Helper()
	for _, pl := range plans {
		if pl.Group == claudePID {
			t.Errorf("plan signals claude's process group: %+v", pl)
		}
		for _, pr := range pl.Procs {
			if pr.PID == claudePID || pr.PID <= 1 || pr.PID == os.Getpid() {
				t.Errorf("plan signals protected pid %d: %+v", pr.PID, pl)
			}
		}
	}
}

func TestWatchdog_WorkersBreachStopsTheHeaviestCommand(t *testing.T) {
	h := newHarness(t, nil)
	h.table.set(table4()...)
	h.w.Track(testUUID, claudePID, Budgets{Workers: 2})

	h.tick()
	if got := h.sig.got(); len(got) != 0 {
		t.Fatalf("stopped after ONE breached sample: %+v", got)
	}
	st, ok := h.w.Stats(testUUID)
	if !ok || st.Workers != 5 || st.Procs != 13 {
		t.Fatalf("stats = %+v, %v; want 5 workers in 13 procs", st, ok)
	}
	h.tick()
	plans := h.sig.got()
	if len(plans) != 1 {
		t.Fatalf("plans = %+v, want exactly one stop", plans)
	}
	if plans[0].Group != 200 {
		t.Errorf("group = %d, want the shell's own group 200", plans[0].Group)
	}
	want := []int{224, 223, 222, 221, 220, 210, 200}
	if got := pids(plans[0].Procs); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("plan procs = %v, want leaf-first %v", got, want)
	}
	assertNoClaude(t, plans)

	evs := h.events(testUUID)
	if len(evs) != 1 {
		t.Fatalf("events = %+v, want one", evs)
	}
	ev := evs[0]
	if ev.Limit != LimitWorkers || ev.Observed != 5 || ev.Budget != 2 || ev.Unit != "workers" || ev.PID != 200 {
		t.Errorf("event = %+v", ev)
	}
	if ev.Command != "pnpm turbo run test --concurrency=4" {
		t.Errorf("event command = %q", ev.Command)
	}
	if ev.Rerun != "rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=2" {
		t.Errorf("event rerun = %q", ev.Rerun)
	}
	if _, err := time.Parse(time.RFC3339, ev.TS); err != nil {
		t.Errorf("event ts %q: %v", ev.TS, err)
	}

	// The stopped command is still in the table (it is dying): it is never
	// stopped twice, and its workers no longer count — the 1 worker left is
	// within budget, so the innocent shell 300 is not stopped in its place.
	for i := 0; i < 3; i++ {
		h.tick()
	}
	if got := h.sig.got(); len(got) != 1 {
		t.Fatalf("while the first command dies: %d stops, want still 1", len(got))
	}
	if st, _ := h.w.Stats(testUUID); st.Workers != 5 {
		t.Errorf("stats count %d workers, want the real 5 (dying ones included)", st.Workers)
	}

	// A genuinely new breach — shell 300 grows to three workers — is stopped
	// after two fresh samples.
	grown := append(table4(), p(312, 310, 300, 300_000, time.Minute, jestWorker), p(313, 310, 300, 300_000, time.Minute, jestWorker))
	h.table.set(grown...)
	h.tick()
	if got := h.sig.got(); len(got) != 1 {
		t.Fatalf("one sample of the new breach: %d stops, want still 1", len(got))
	}
	h.tick()
	plans = h.sig.got()
	if len(plans) != 2 || plans[1].Procs[len(plans[1].Procs)-1].PID != 300 {
		t.Fatalf("second stop = %+v, want shell 300", plans)
	}
	if evs := h.events(testUUID); len(evs) != 2 || evs[1].Observed != 3 {
		t.Errorf("second event = %+v, want observed 3 (the dying command left out)", evs)
	}
	assertNoClaude(t, plans)
}

func TestWatchdog_HysteresisNeedsConsecutiveSamples(t *testing.T) {
	h := newHarness(t, nil)
	under := table4()[:10] // drop shell 300 and the dev server: 4 workers
	h.w.Track(testUUID, claudePID, Budgets{Workers: 4})
	h.table.set(table4()...) // 5 > 4
	h.tick()
	h.table.set(under...) // 4, within budget
	h.tick()
	h.table.set(table4()...)
	h.tick()
	if got := h.sig.got(); len(got) != 0 {
		t.Fatalf("an interrupted breach was acted on: %+v", got)
	}
	h.tick()
	if got := h.sig.got(); len(got) != 1 {
		t.Fatalf("two consecutive breached samples: %d stops, want 1", len(got))
	}
}

func TestWatchdog_MemoryBreach(t *testing.T) {
	h := newHarness(t, nil)
	h.table.set(table4()...) // ~2.7 GB total; shell 200 holds ~1.7 GB
	h.w.Track(testUUID, claudePID, Budgets{MemMB: 2000})
	h.tick()
	h.tick()
	plans := h.sig.got()
	if len(plans) != 1 || plans[0].Group != 200 {
		t.Fatalf("plans = %+v, want shell 200 stopped", plans)
	}
	ev := h.events(testUUID)
	if len(ev) != 1 || ev[0].Limit != LimitMemory || ev[0].Unit != "MB" || ev[0].Budget != 2000 || ev[0].Observed <= 2000 {
		t.Fatalf("events = %+v", ev)
	}
	if !strings.Contains(ev[0].Rerun, "SWARMERY_SESSION_MEM_MB") {
		t.Errorf("memory rerun hint = %q", ev[0].Rerun)
	}
	assertNoClaude(t, plans)
}

// The largest command runs no runner (a dev server): logged once, never stopped.
func TestWatchdog_RunnerlessCommandIsNeverStopped(t *testing.T) {
	h := newHarness(t, nil)
	table := table4()
	for i := range table {
		if table[i].PID == 410 {
			table[i].RSSKB = 5_000_000
		}
	}
	h.table.set(table...)
	h.w.Track(testUUID, claudePID, Budgets{MemMB: 2000, CmdTimeout: time.Hour})
	for i := 0; i < 6; i++ {
		h.tick()
	}
	if got := h.sig.got(); len(got) != 0 {
		t.Fatalf("a runner-less command was stopped: %+v", got)
	}
	if !h.logged("runs no test or build runner") {
		t.Errorf("the runner-less breach was not logged: %v", h.logs)
	}
	n := 0
	for _, l := range h.logs {
		if strings.Contains(l, "runs no test or build runner") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("runner-less breach logged %d times, want once per streak", n)
	}
	if len(h.events(testUUID)) != 0 {
		t.Error("an event was written for a command nobody stopped")
	}
}

func TestWatchdog_TimeBreach(t *testing.T) {
	h := newHarness(t, nil)
	h.table.set(table4()...)
	// shell 200 (turbo) is 3 min old, 300 (jest) 1 min, dev server 400 2 h.
	h.w.Track(testUUID, claudePID, Budgets{CmdTimeout: 2 * time.Minute})
	h.tick()
	if len(h.sig.got()) != 0 {
		t.Fatal("stopped after one sample")
	}
	h.tick()
	plans := h.sig.got()
	if len(plans) != 1 || plans[0].Group != 200 {
		t.Fatalf("plans = %+v, want only shell 200 (the dev server has no runner)", plans)
	}
	ev := h.events(testUUID)
	if len(ev) != 1 || ev[0].Limit != LimitTime || ev[0].Observed != 180 || ev[0].Budget != 120 || ev[0].Unit != "s" {
		t.Fatalf("events = %+v", ev)
	}
	if !strings.Contains(ev[0].Rerun, "ran 3m0s") || !strings.Contains(ev[0].Rerun, "SWARMERY_CMD_TIMEOUT") {
		t.Errorf("time rerun hint = %q", ev[0].Rerun)
	}
	for i := 0; i < 4; i++ {
		h.tick()
	}
	if got := h.sig.got(); len(got) != 1 {
		t.Errorf("%d stops after more samples, want 1", len(got))
	}
}

func TestWatchdog_OffSwitches(t *testing.T) {
	big := table4()
	for i := range big {
		big[i].Elapsed = 10 * time.Hour
	}
	for _, tc := range []struct {
		name string
		b    Budgets
	}{
		{"workers off", Budgets{MemMB: 1 << 20, CmdTimeout: 100 * time.Hour}},
		{"memory off", Budgets{Workers: 100, CmdTimeout: 100 * time.Hour}},
		{"time off", Budgets{Workers: 100, MemMB: 1 << 20}},
		{"all off", Budgets{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, nil)
			h.table.set(big...)
			h.w.Track(testUUID, claudePID, tc.b)
			for i := 0; i < 4; i++ {
				h.tick()
			}
			if got := h.sig.got(); len(got) != 0 {
				t.Fatalf("%s: stopped %+v", tc.name, got)
			}
			if st, ok := h.w.Stats(testUUID); !ok || st.Workers != 5 {
				t.Errorf("%s: still sampled for stats: %+v %v", tc.name, st, ok)
			}
		})
	}
}

func TestWatchdog_InteractiveSampledOnlyByDefault(t *testing.T) {
	lives := []Live{{UUID: testUUID, PID: claudePID}}
	h := newHarness(t, func(c *Config) {
		c.Defaults = Budgets{Workers: 1}
		c.Sessions = func() []Live { return lives }
	})
	h.table.set(table4()...)
	for i := 0; i < 4; i++ {
		h.tick()
	}
	if got := h.sig.got(); len(got) != 0 {
		t.Fatalf("an interactive session was signalled without the opt-in: %+v", got)
	}
	st, ok := h.w.Stats(testUUID)
	if !ok || st.Workers != 5 {
		t.Errorf("interactive stats = %+v %v", st, ok)
	}
	// Stats-only: the defaults ride along for display, never as enforcement.
	if st.Enforced || st.Budgets != (Budgets{Workers: 1}) {
		t.Errorf("interactive stats enforced=%v budgets=%+v, want stats-only with the defaults", st.Enforced, st.Budgets)
	}
	if evs := h.events(testUUID); len(evs) != 0 {
		t.Errorf("a stats-only session wrote limit events: %+v", evs)
	}
	if h.scans != 0 {
		t.Errorf("interactive sessions carry no tag, yet %d tag scans ran", h.scans)
	}
	if h.w.Interactive() {
		t.Error("Interactive() = true by default")
	}

	// The session leaves procwatch's table: it is forgotten at the next refresh.
	lives = nil
	h.now = h.now.Add(DefaultTagScanEvery)
	h.tick()
	if _, ok := h.w.Stats(testUUID); ok {
		t.Error("a session gone from procwatch's table is still sampled")
	}
}

func TestWatchdog_InteractiveOptIn(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Interactive = true
		c.Defaults = Budgets{Workers: 1}
		c.Sessions = func() []Live { return []Live{{UUID: testUUID, PID: claudePID, Start: "start-100"}} }
	})
	h.table.set(table4()...)
	h.tick()
	h.tick()
	plans := h.sig.got()
	if len(plans) != 1 {
		t.Fatalf("opted-in interactive session: plans = %+v, want one stop", plans)
	}
	assertNoClaude(t, plans)
	if st, ok := h.w.Stats(testUUID); !ok || !st.Enforced || st.Budgets.Workers != 1 {
		t.Errorf("opted-in stats = %+v %v, want enforced with workers budget 1", st, ok)
	}
}

// A Track wins over the interactive observation of the same uuid, and the
// refresh never downgrades it.
func TestWatchdog_TrackWinsOverInteractive(t *testing.T) {
	h := newHarness(t, func(c *Config) {
		c.Sessions = func() []Live { return []Live{{UUID: testUUID, PID: claudePID}} }
	})
	h.table.set(table4()...)
	h.tick()
	h.w.Track(testUUID, claudePID, Budgets{Workers: 1})
	h.now = h.now.Add(DefaultTagScanEvery)
	h.tick()
	h.tick()
	if got := h.sig.got(); len(got) != 1 {
		t.Fatalf("tracked run: %d stops, want 1", len(got))
	}
}

func TestWatchdog_RecycledRootIsNotEnforced(t *testing.T) {
	h := newHarness(t, nil)
	h.table.set(table4()...)
	h.w.Track(testUUID, claudePID, Budgets{Workers: 1})
	h.tick() // learns claude's start
	recycled := table4()
	recycled[1].Start = "a-different-process"
	h.table.set(recycled...)
	h.tick()
	h.tick()
	if got := h.sig.got(); len(got) != 0 {
		t.Fatalf("a recycled root pid was enforced: %+v", got)
	}
	if st, _ := h.w.Stats(testUUID); st.Procs != 0 {
		t.Errorf("a recycled root's tree was sampled: %+v", st)
	}
}

func TestWatchdog_ClaudeGoneStopsNothing(t *testing.T) {
	h := newHarness(t, nil)
	var noClaude []Proc
	for _, pr := range table4() {
		if pr.PID != claudePID {
			noClaude = append(noClaude, pr)
		}
	}
	h.table.set(noClaude...)
	h.w.Track(testUUID, claudePID, Budgets{Workers: 1})
	for i := 0; i < 3; i++ {
		h.tick()
	}
	if got := h.sig.got(); len(got) != 0 {
		t.Fatalf("stopped processes of a session whose claude is gone: %+v", got)
	}
}

// A tagged escapee (reparented to init) is the session's: its workers count and
// it can be stopped — but not the untagged look-alike beside it.
func TestWatchdog_TaggedEscapee(t *testing.T) {
	h := newHarness(t, nil)
	table := []Proc{
		p(claudePID, 1, claudePID, 1000, time.Hour, "claude"),
		p(500, 1, 500, 1000, time.Minute, "node /r/node_modules/.bin/jest"),
		p(501, 500, 500, 1000, time.Minute, jestWorker),
		p(502, 500, 500, 1000, time.Minute, jestWorker),
		p(600, 1, 600, 1000, time.Minute, jestWorker), // untagged, not ours
	}
	h.table.set(table...)
	h.tags[testUUID] = []int{claudePID, 500, 501, 502}
	h.w.Track(testUUID, claudePID, Budgets{Workers: 1})
	h.tick()
	h.tick()
	plans := h.sig.got()
	if len(plans) != 1 || fmt.Sprint(pids(plans[0].Procs)) != "[502 501 500]" {
		t.Fatalf("plans = %+v, want the escaped subtree 500", plans)
	}
	if h.scans != 1 {
		t.Errorf("tag scans = %d in 4 s, want 1 (cached for 15 s)", h.scans)
	}
	h.now = h.now.Add(DefaultTagScanEvery)
	h.tick()
	if h.scans != 2 {
		t.Errorf("tag scans = %d after 15 s, want 2", h.scans)
	}
}

func TestWatchdog_TrackUntrackStats(t *testing.T) {
	h := newHarness(t, nil)
	if _, ok := h.w.Stats(testUUID); ok {
		t.Fatal("stats for an unknown session")
	}
	h.tick()
	if h.table.calls != 0 {
		t.Errorf("an idle watchdog ran ps %d times", h.table.calls)
	}
	h.table.set(table4()...)
	h.w.Track(testUUID, claudePID, Budgets{})
	h.w.Track("", claudePID, Budgets{})
	h.w.Track(otherUUID, 1, Budgets{})
	if _, ok := h.w.Stats(testUUID); ok {
		t.Fatal("stats before the first sample")
	}
	h.tick()
	st, ok := h.w.Stats(testUUID)
	if !st.Enforced || st.Budgets != (Budgets{}) {
		t.Errorf("tracked stats enforced=%v budgets=%+v, want the Track budgets", st.Enforced, st.Budgets)
	}
	if !ok || st.RSSBytes != (300_000+1_000+50_000+80_000+4*400_000+1_000+80_000+300_000+1_000+200_000)*1024 || !st.SampledAt.Equal(h.now) {
		t.Fatalf("stats = %+v %v", st, ok)
	}
	if _, ok := h.w.Stats(otherUUID); ok {
		t.Error("pid 1 was accepted as a claude pid")
	}
	h.w.Untrack(testUUID)
	if _, ok := h.w.Stats(testUUID); ok {
		t.Error("stats after Untrack")
	}
	var nilW *Watchdog
	nilW.Track(testUUID, claudePID, Budgets{})
	nilW.Untrack(testUUID)
	if _, ok := nilW.Stats(testUUID); ok {
		t.Error("a nil watchdog has stats")
	}
}

func TestWatchdog_SnapshotErrorIsLogged(t *testing.T) {
	h := newHarness(t, nil)
	h.table.err = errors.New("ps exploded")
	h.w.Track(testUUID, claudePID, Budgets{Workers: 1})
	h.tick()
	if !h.logged("ps exploded") {
		t.Errorf("logs = %v", h.logs)
	}
	if _, ok := h.w.Stats(testUUID); ok {
		t.Error("stats from a failed snapshot")
	}
}

func TestWatchdog_SignallerErrorAndEventErrorAreLogged(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.RunDir = filepath.Join(t.TempDir(), "file") })
	if err := os.WriteFile(h.w.cfg.RunDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.sig.err = errors.New("no such process table")
	h.table.set(table4()...)
	h.w.Track(testUUID, claudePID, Budgets{Workers: 1})
	h.tick()
	h.tick()
	if !h.logged("limit event not written") || !h.logged("no such process table") {
		t.Errorf("logs = %v", h.logs)
	}
}

func TestWatchdog_RunStopsWithContext(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.Interval = 5 * time.Millisecond })
	h.table.set(table4()...)
	h.w.Track(testUUID, claudePID, Budgets{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.w.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.table.mu.Lock()
		n := h.table.calls
		h.table.mu.Unlock()
		if n >= 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	if !strings.Contains(h.w.String(), "interval=5ms interactive=false") || h.w.Interval() != 5*time.Millisecond {
		t.Errorf("String() = %q", h.w.String())
	}
	if d := New(Config{}); d.Interval() != DefaultInterval || d.cfg.Grace != DefaultGrace || d.cfg.TagScanEvery != DefaultTagScanEvery {
		t.Errorf("defaults = %+v", d.cfg)
	}
}

func TestPlanKill(t *testing.T) {
	claude := p(claudePID, 1, claudePID, 0, 0, "claude")
	// Shell leads its own group: group signal + every proc leaf-first.
	cmds := Commands(Tree(table4(), claudePID, nil), claudePID)
	pl := PlanKill(cmds[0], claude)
	if pl.Group != 200 || len(pl.Procs) != 7 {
		t.Errorf("own-group plan = %+v", pl)
	}
	// Shell shares claude's group: no group signal at all.
	shared := Command{Shell: p(200, claudePID, claudePID, 0, 0, "bash"),
		Procs: []Proc{p(200, claudePID, claudePID, 0, 0, "bash"), p(201, 200, claudePID, 0, 0, jestWorker)}}
	if pl := PlanKill(shared, claude); pl.Group != 0 || fmt.Sprint(pids(pl.Procs)) != "[201 200]" {
		t.Errorf("shared-group plan = %+v", pl)
	}
	// A command that somehow lists protected pids never signals them.
	bad := Command{Shell: p(claudePID, 1, claudePID, 0, 0, "claude"),
		Procs: []Proc{p(claudePID, 1, claudePID, 0, 0, "claude"), p(1, 0, 1, 0, 0, "init"), p(os.Getpid(), 1, 0, 0, 0, "self"), p(os.Getppid(), 1, 0, 0, 0, "parent"), p(7777, claudePID, 7777, 0, 0, "x")}}
	pl = PlanKill(bad, claude)
	if pl.Group != 0 || fmt.Sprint(pids(pl.Procs)) != "[7777]" {
		t.Errorf("protected pids planned: %+v", pl)
	}
}

func TestAppendEvent(t *testing.T) {
	dir := t.TempDir()
	if _, err := AppendEvent(dir, "../../etc", Event{}); err == nil {
		t.Fatal("a non-uuid session id was used as a path")
	}
	if _, err := AppendEvent("", testUUID, Event{}); err == nil {
		t.Fatal("an empty run dir was accepted")
	}
	for i := 0; i < 2; i++ {
		file, err := AppendEvent(dir, testUUID, Event{Limit: LimitWorkers, Observed: int64(i)})
		if err != nil {
			t.Fatal(err)
		}
		if file != filepath.Join(dir, testUUID, EventsFile) {
			t.Errorf("file = %s", file)
		}
	}
	data, _ := os.ReadFile(filepath.Join(dir, testUUID, EventsFile))
	if n := strings.Count(string(data), "\n"); n != 2 {
		t.Errorf("%d lines, want 2: %q", n, data)
	}
	for _, key := range []string{`"ts"`, `"limit"`, `"observed"`, `"budget"`, `"command"`, `"rerun"`} {
		if !strings.Contains(string(data), key) {
			t.Errorf("event line lacks %s: %s", key, data)
		}
	}
	di, _ := os.Stat(filepath.Join(dir, testUUID))
	fi, _ := os.Stat(filepath.Join(dir, testUUID, EventsFile))
	if di.Mode().Perm() != 0o700 || fi.Mode().Perm() != 0o600 {
		t.Errorf("modes dir=%v file=%v, want 0700/0600", di.Mode().Perm(), fi.Mode().Perm())
	}
}

// TestDefaultRunDir: the watchdog writes where the notice hook reads —
// $SWARMERY_RUN_DIR when set (trimmed, cleaned), else $HOME/.swarmery/run.
func TestDefaultRunDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	override := filepath.Join(t.TempDir(), "run")
	t.Setenv(RunDirEnv, " "+override+"/ ")
	if d, err := DefaultRunDir(); err != nil || d != override {
		t.Errorf("with %s set: DefaultRunDir = %q, %v; want %q", RunDirEnv, d, err, override)
	}

	for _, unset := range []string{"", "   "} {
		t.Setenv(RunDirEnv, unset)
		want := filepath.Join(home, ".swarmery", "run")
		if d, err := DefaultRunDir(); err != nil || d != want {
			t.Errorf("with %s=%q: DefaultRunDir = %q, %v; want %q", RunDirEnv, unset, d, err, want)
		}
	}
}

func TestUserCommand(t *testing.T) {
	cases := map[string]string{
		`/bin/bash -c source /x/snap.sh 2>/dev/null || true && eval 'pnpm turbo run test' < /dev/null && pwd -P >| /tmp/c`: "pnpm turbo run test",
		`/bin/zsh -c eval 'echo '\''hi there'\'' | wc' < /dev/null`:                                                        "echo 'hi there' | wc",
		`/bin/bash -c eval 'go test ./... `:                                                                                "go test ./...",
		`node /r/node_modules/jest-worker/build/workers/processChild.js`:                                                   "node /r/node_modules/jest-worker/build/workers/processChild.js",
	}
	for in, want := range cases {
		if got := UserCommand(in); got != want {
			t.Errorf("UserCommand(%q) = %q, want %q", in, got, want)
		}
	}
	if got := UserCommand(strings.Repeat("y", 3000)); len(got) > maxEventCommand+len("…") {
		t.Errorf("long command not clipped: %d", len(got))
	}
}

func TestRerun(t *testing.T) {
	cases := []struct {
		limit, cmd, want string
	}{
		{LimitWorkers, "pnpm turbo run test --concurrency=2 --continue", "rerun as: pnpm turbo run test --concurrency=1 --continue -- --maxWorkers=3"},
		{LimitWorkers, "pnpm turbo run test", "rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=3"},
		{LimitWorkers, "pnpm turbo run test --concurrency 8 -- --ci", "rerun as: pnpm turbo run test --concurrency=1 -- --ci --maxWorkers=3"},
		{LimitWorkers, "NODE_OPTIONS=--max-old-space-size=6144 pnpm turbo run typecheck lint test --concurrency=2 --continue",
			"rerun as: NODE_OPTIONS=--max-old-space-size=6144 pnpm turbo run typecheck lint test --concurrency=1 --continue"},
		{LimitWorkers, "pnpm turbo run test -- --maxWorkers=1", "rerun as: pnpm turbo run test --concurrency=1 -- --maxWorkers=1"},
		{LimitWorkers, "cd a && pnpm turbo run test", "rerun with at most 3 workers and turbo --concurrency=1 (jest/vitest --maxWorkers=3, playwright --workers=3, go test -p 3)"},
		{LimitWorkers, "npx jest", "rerun with at most 3 workers and turbo --concurrency=1 (jest/vitest --maxWorkers=3, playwright --workers=3, go test -p 3)"},
		{"bogus", "x", ""},
	}
	for _, c := range cases {
		if got := Rerun(c.limit, c.cmd, 3, 0, 0, 0); got != c.want {
			t.Errorf("Rerun(%s, %q) = %q\nwant %q", c.limit, c.cmd, got, c.want)
		}
	}
	if got := Rerun(LimitMemory, "x", 0, 0, 0, 9216); !strings.Contains(got, "9216 MB") || !strings.Contains(got, "at most 1 workers") {
		t.Errorf("memory hint = %q", got)
	}
	if got := Rerun(LimitTime, "x", 2, 31*time.Minute+400*time.Millisecond, 30*time.Minute, 0); !strings.Contains(got, "ran 31m0s (limit 30m0s)") {
		t.Errorf("time hint = %q", got)
	}
}
