package hoststat

import (
	"errors"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
)

var errBoom = errors.New("boom")

func testConfig(t *testing.T) Config {
	calls := 0
	procs := []procbudget.Proc{
		proc(10, 1, 5.0, 100_000, "/usr/local/bin/swarmery"),
		proc(20, 10, 2.0, 50_000, "/Users/x/.local/bin/claude"),
	}
	return Config{
		GOOS:      "darwin",
		Readers:   fixtureReaders(t),
		DaemonPID: 10,
		LastProcs: func() ([]procbudget.Proc, time.Time, bool) {
			calls++
			return procs, time.Now(), true
		},
		SessionRoots: func() []procbudget.SessionRoot {
			return []procbudget.SessionRoot{{UUID: "u1", PID: 20}}
		},
	}
}

func TestSampler_TickFillsHistoryAndLatest(t *testing.T) {
	s := New(testConfig(t))
	if _, ok := s.Latest(); ok {
		t.Fatal("Latest before any Tick should be false")
	}
	s.Tick()
	snap, ok := s.Latest()
	if !ok {
		t.Fatal("Latest after Tick should be true")
	}
	if snap.NumCPU <= 0 {
		t.Errorf("NumCPU = %d", snap.NumCPU)
	}
	if snap.SwarmeryCPUPct != 7.0 {
		t.Errorf("SwarmeryCPUPct = %v, want 7.0 (daemon 5 + session 2)", snap.SwarmeryCPUPct)
	}
	if len(s.History()) != 1 {
		t.Errorf("history len = %d, want 1", len(s.History()))
	}
}

func TestSampler_HistoryBoundedAndRingWraps(t *testing.T) {
	s := New(testConfig(t))
	for i := 0; i < HistorySize+10; i++ {
		s.Tick()
	}
	h := s.History()
	if len(h) != HistorySize {
		t.Fatalf("history len = %d, want %d", len(h), HistorySize)
	}
	for i := 1; i < len(h); i++ {
		if h[i].At.Before(h[i-1].At) {
			t.Fatalf("history not oldest-first at index %d", i)
		}
	}
}

// TestSampler_NoSecondPSCallPerTick pins the design's core cost guarantee:
// the sampler reads procbudget's shared snapshot through LastProcs exactly
// once per Tick, and never shells out to `ps` itself.
func TestSampler_NoSecondPSCallPerTick(t *testing.T) {
	calls := 0
	cfg := testConfig(t)
	procs := []procbudget.Proc{proc(10, 1, 1.0, 1000, "/usr/local/bin/swarmery")}
	cfg.LastProcs = func() ([]procbudget.Proc, time.Time, bool) {
		calls++
		return procs, time.Now(), true
	}
	s := New(cfg)
	for i := 0; i < 5; i++ {
		s.Tick()
	}
	if calls != 5 {
		t.Fatalf("LastProcs called %d times for 5 ticks, want exactly 5 (one read per tick, no extra ps call)", calls)
	}
}

func TestSampler_GroupedReflectsLatestWithoutExtraCall(t *testing.T) {
	cfg := testConfig(t)
	s := New(cfg)
	g, _, ok := s.Grouped()
	if !ok {
		t.Fatal("Grouped() = false")
	}
	if g.Daemon.CPUPct != 5.0 {
		t.Errorf("daemon cpu = %v", g.Daemon.CPUPct)
	}
	if len(g.Sessions) != 1 || g.Sessions[0].UUID != "u1" {
		t.Errorf("sessions = %+v", g.Sessions)
	}
}

func TestSampler_TickSkipsOnReadError(t *testing.T) {
	cfg := testConfig(t)
	cfg.Readers.Sysctl = func(args ...string) ([]byte, error) { return nil, errBoom }
	s := New(cfg)
	s.Tick()
	if _, ok := s.Latest(); ok {
		t.Fatal("a failed OS read must not publish a Snapshot")
	}
}
