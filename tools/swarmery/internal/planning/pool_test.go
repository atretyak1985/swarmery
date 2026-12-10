package planning

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// Planning under the pool's D-1 answer (three-engines-inherit,
// shared-resource-pool Phase 9): a planner run stays OUTSIDE the pool. Its
// admission is still the per-project single flight and nothing else; its
// session is told the "planning" profile's budget through an unpooled grant,
// listed under Usage().Unpooled for as long as the process runs, reserving
// nothing — so a full pool never refuses a planner.

var planningPoolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 49152}

var (
	pLandedWorkers, _ = runcore.TestWorkerBudget(planningPoolMachine.NumCPU, poolcfg.LeaseDefaultMaxSessions, "")
	pLandedMemMB, _   = runcore.SessionMemBudgetMB(planningPoolMachine.RAMMB, poolcfg.LeaseDefaultMaxSessions, "")
	pLandedTimeout, _ = runcore.CmdTimeout("")
)

func wirePlanningPool(t *testing.T, s *Service) *poolcfg.Resolver {
	t.Helper()
	res, err := poolcfg.New(s.DB, planningPoolMachine, func(string) string { return "" })
	if err != nil {
		t.Fatalf("poolcfg.New: %v", err)
	}
	slots := runcore.NewSlots(runcore.DefaultMaxRuns)
	slots.SetLimits(func() runcore.Limits { return res.Effective().Limits() })
	s.Slots = slots
	s.Requests = func(kind string, override *runcore.Share) runcore.Request {
		return res.Effective().Request(kind, override)
	}
	return res
}

// assertPlanningGrant: the spec's grant is an unpooled "planning" grant for
// project 1 with want's budget, listed (alone) in usage, nothing reserved.
func assertPlanningGrant(t *testing.T, spec RunSpec, usage runcore.Usage, want runcore.Share) {
	t.Helper()
	g := spec.Grant
	if g == nil {
		t.Fatal("the planner spawned without a grant")
	}
	if g.Kind != poolcfg.KindPlanning || g.Source != "unpooled:planning" || g.Key != "planning:1" || g.UUID != spec.SessionUUID {
		t.Errorf("grant = %+v, want unpooled planning under planning:1 for %s", *g, spec.SessionUUID)
	}
	if g.Share != (runcore.Share{}) || g.CountsCap {
		t.Errorf("grant reserves %+v (countsCap %v), want nothing", g.Share, g.CountsCap)
	}
	if g.BudgetWorkers != want.Workers || g.BudgetMemMB != want.MemMB || g.CmdTimeout != pLandedTimeout {
		t.Errorf("budget = %d/%d/%s, want %d/%d/%s", g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout, want.Workers, want.MemMB, pLandedTimeout)
	}
	if usage.Sessions != 0 || usage.Workers != 0 || usage.MemMB != 0 || len(usage.Holders) != 0 {
		t.Errorf("reserved while the planner ran: %+v, want nothing", usage)
	}
	if len(usage.Unpooled) != 1 || usage.Unpooled[0].Key != "planning:1" || usage.Unpooled[0].UUID != spec.SessionUUID {
		t.Errorf("unpooled while the planner ran = %+v, want exactly this planner", usage.Unpooled)
	}
}

func assertPlanningPoolEmpty(t *testing.T, s *Service) {
	t.Helper()
	if u := s.Slots.Usage(); len(u.Unpooled) != 0 || len(u.Holders) != 0 || u.Workers != 0 || u.MemMB != 0 {
		t.Errorf("pool after the planner ended: %+v, want empty", u)
	}
}

// A plan run carries the "planning" profile; with nothing stored that is the
// default share (the landed numbers). A stored profile is followed.
func TestPool_PlanRunCarriesThePlanningProfileUnpooled(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stored *runcore.Share
		want   runcore.Share
	}{
		{"default configuration", nil, runcore.Share{Workers: pLandedWorkers, MemMB: pLandedMemMB}},
		{"stored profile", &runcore.Share{Workers: 1, MemMB: 1536}, runcore.Share{Workers: 1, MemMB: 1536}},
		// A profile of 0 workers reserves none but the session is still held to
		// one (README A-5): Request's BudgetWorkers = max(1, workers).
		{"zero-worker profile", &runcore.Share{Workers: 0, MemMB: 1024}, runcore.Share{Workers: 1, MemMB: 1024}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			var usage runcore.Usage
			s := newInlineService(t, db, nil)
			r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
				usage = s.Slots.Usage()
				return &Run{SessionUUID: spec.SessionUUID}, nil
			}}
			s.Run = r
			res := wirePlanningPool(t, s)
			if tc.stored != nil {
				for k, v := range map[string]int{
					poolcfg.ProfileWorkersKey(poolcfg.KindPlanning): tc.stored.Workers,
					poolcfg.ProfileMemKey(poolcfg.KindPlanning):     tc.stored.MemMB,
				} {
					if err := res.Set(k, fmt.Sprint(v), poolcfg.OriginAPI); err != nil {
						t.Fatalf("set %s: %v", k, err)
					}
				}
			}
			if _, err := s.Start(1, "idea", "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			assertPlanningGrant(t, r.lastSpec(), usage, tc.want)
			assertPlanningPoolEmpty(t, s)
		})
	}
}

// Every way a planner ends removes it from the unpooled list: a clean exit, a
// nonzero exit, a timeout, a runner that never started, and an operator's stop.
func TestPool_PlannerUnlistedOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name string
		r    *stubRunner
	}{
		{"clean exit", &stubRunner{}},
		{"nonzero exit", &stubRunner{runFn: func(s RunSpec) (*Run, error) {
			return &Run{SessionUUID: s.SessionUUID, ExitCode: 1, Stderr: "boom"}, nil
		}}},
		{"timeout", &stubRunner{runFn: func(s RunSpec) (*Run, error) {
			return &Run{SessionUUID: s.SessionUUID, ExitCode: -1, TimedOut: true}, nil
		}}},
		{"runner error", &stubRunner{startErr: errors.New("fork failed")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			s := newInlineService(t, db, tc.r)
			wirePlanningPool(t, s)
			if _, err := s.Start(1, "idea", "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			if g := tc.r.lastSpec().Grant; g == nil || g.Source != "unpooled:planning" {
				t.Errorf("spawned with %+v, want an unpooled planning grant", g)
			}
			assertPlanningPoolEmpty(t, s)
		})
	}

	t.Run("stop", func(t *testing.T) {
		db := testDB(t)
		r := &stubRunner{block: make(chan struct{})}
		s := NewService(db, r)
		s.UUID = func() string { return "uuid-stop" }
		wirePlanningPool(t, s)
		if _, err := s.Start(1, "idea", "", ""); err != nil {
			t.Fatalf("Start: %v", err)
		}
		waitFor(t, func() bool { return len(s.Slots.Usage().Unpooled) == 1 })
		if !s.Cancel(1) {
			t.Fatal("Cancel found no run")
		}
		waitFor(t, func() bool { return !s.Snapshot(1).Active })
		waitFor(t, func() bool { return len(s.Slots.Usage().Unpooled) == 0 })
		assertPlanningPoolEmpty(t, s)
	})
}

// A refused start (single flight) lists nothing and builds no second grant:
// the one running planner stays the only unpooled entry.
func TestPool_RefusedPlannerStartListsNothing(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{block: make(chan struct{})}
	s := NewService(db, r)
	s.UUID = func() string { return "uuid-first" }
	wirePlanningPool(t, s)
	if _, err := s.Start(1, "idea", "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, func() bool { return len(s.Slots.Usage().Unpooled) == 1 })
	if _, err := s.Start(1, "again", "", ""); !errors.Is(err, ErrActive) {
		t.Fatalf("second Start = %v, want ErrActive", err)
	}
	if u := s.Slots.Usage().Unpooled; len(u) != 1 || u[0].UUID != "uuid-first" {
		t.Errorf("unpooled after a refused start = %+v, want only the first planner", u)
	}
	close(r.block)
	waitFor(t, func() bool { return !s.Snapshot(1).Active && len(s.Slots.Usage().Unpooled) == 0 })
}

// A full pool never refuses a planner: it reserves nothing.
func TestPool_PlannerStartsBesideAFullPool(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newInlineService(t, db, r)
	wirePlanningPool(t, s)
	var releases []func()
	for i := 0; i < runcore.DefaultMaxRuns; i++ {
		rel, err := s.Slots.TryAcquire(fmt.Sprintf("phaserun:%d", i), "", nil)
		if err != nil {
			t.Fatalf("fill slot %d: %v", i, err)
		}
		releases = append(releases, rel)
	}
	if _, err := s.Start(1, "idea", "", ""); err != nil {
		t.Fatalf("Start beside a full pool: %v", err)
	}
	if r.count() != 1 {
		t.Fatalf("planner spawns = %d, want 1", r.count())
	}
	for _, rel := range releases {
		rel()
	}
	assertPlanningPoolEmpty(t, s)
}

// A revise run passes through the same spawn path and carries the same grant.
func TestPool_ReviseRunCarriesThePlanningGrant(t *testing.T) {
	db := testDB(t)
	revisePlanFixture(t, db)
	r := &stubRunner{}
	s := newInlineService(t, db, r)
	s.ScratchRoot = filepath.Join(t.TempDir(), "revisions")
	wirePlanningPool(t, s)
	if _, err := s.StartRevise(reviseTaskID, "phase 2 needs a different endpoint", nil); err != nil {
		t.Fatalf("StartRevise: %v", err)
	}
	g := r.lastSpec().Grant
	if g == nil || g.Kind != poolcfg.KindPlanning || g.Source != "unpooled:planning" || g.Key != "planning:1" {
		t.Errorf("revise grant = %+v, want an unpooled planning grant", g)
	}
	assertPlanningPoolEmpty(t, s)
}

// Without the seam the planner spawns grant-less, exactly as before the pool.
func TestPool_PlannerWithoutTheSeamHasNoGrant(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newInlineService(t, db, r)
	if _, err := s.Start(1, "idea", "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if g := r.lastSpec().Grant; g != nil {
		t.Errorf("Spec.Grant = %+v without the seam, want nil", g)
	}
}
