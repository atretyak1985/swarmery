package planrun

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// The shared resource pool, wired into the plan-run engine (shared-resource-pool
// plan, Phase 7): an orchestrating controller reserves the "orchestrator" share,
// every other mode the "phase" one; the spawn carries the grant; every exit path
// gives the reservation back and closes its ledger row.

// poolMachine is the machine of the Dec 1 incident: 16 CPUs, 48 GB.
var poolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 49152}

// wirePool gives s the daemon's wiring over db: one pool whose limits are read
// live from a settings resolver (nothing stored, an EMPTY env), a reservation
// ledger, and the resolver's request builder as the Requests seam.
func wirePool(t *testing.T, s *Service, db *sql.DB) *poolcfg.Resolver {
	t.Helper()
	// lease.enabled pinned off: these tests pin the pool's worker reservation at
	// admission, which the heavy-command lease (Phase 4) zeroes for phase/verify
	// kinds by default. The lease-on shares are covered in internal/poolcfg.
	res, err := poolcfg.New(db, poolMachine, func(k string) string {
		if k == poolcfg.EnvLeaseEnabled {
			return "false"
		}
		return ""
	})
	if err != nil {
		t.Fatalf("poolcfg.New: %v", err)
	}
	slots := runcore.NewSlots(runcore.DefaultMaxRuns)
	slots.SetLimits(func() runcore.Limits { return res.Effective().Limits() })
	slots.SetLedger(runcore.NewLedger(db))
	s.Slots = slots
	s.Requests = func(kind string, override *runcore.Share) runcore.Request {
		return res.Effective().Request(kind, override)
	}
	return res
}

// poolWait polls cond for up to 30s (2s is load-flaky beside other suites).
func poolWait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// assertPoolEmpty: nothing reserved, nobody holding, and the plan's ledger row
// closed with reason exit — the state every exit path must leave behind.
func assertPoolEmpty(t *testing.T, s *Service, db *sql.DB, taskID int64, kind string) {
	t.Helper()
	u := s.Slots.Usage()
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("pool after the exit: %d sessions, %d workers, %d MB, holders %+v — want all zero", u.Sessions, u.Workers, u.MemMB, u.Holders)
	}
	rows, err := db.Query(`SELECT kind, released_at IS NOT NULL, COALESCE(release_reason, '')
		FROM session_reservations WHERE slot_key = ?`, s.slotKey(taskID))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var (
			gotKind, reason string
			released        bool
		)
		if err := rows.Scan(&gotKind, &released, &reason); err != nil {
			t.Fatal(err)
		}
		n++
		if gotKind != kind || !released || reason != runcore.ReleaseExit {
			t.Errorf("ledger row kind=%s released=%v reason=%q, want a closed %s row (exit)", gotKind, released, reason, kind)
		}
	}
	if n != 1 {
		t.Errorf("%d ledger rows for the plan, want 1", n)
	}
}

// The kind follows the mode: an orchestrator reserves the orchestrator share,
// a controller executing the phases itself a phase run's. The spawn carries the
// very grant the pool holds.
func TestPool_PlanRunKindFollowsTheMode(t *testing.T) {
	cases := []struct {
		mode string
		kind string
	}{
		{"", poolcfg.KindPhase},
		{string(ModeSubagents), poolcfg.KindPhase},
		{string(ModeInline), poolcfg.KindPhase},
		{string(ModeOrchestrate), poolcfg.KindOrchestrator},
	}
	for _, tc := range cases {
		t.Run("mode="+tc.mode, func(t *testing.T) {
			db, taskID, _ := fixture(t)
			r := &stubRunner{block: make(chan struct{}), tickDB: db}
			s := newTestService(db, r, &stubWt{})
			s.Go = nil
			wirePool(t, s, db)

			if _, err := s.Start(taskID, "", tc.mode); err != nil {
				t.Fatalf("Start: %v", err)
			}
			poolWait(t, "the run to spawn", func() bool { return r.count() == 1 })
			g, ok := s.Slots.GrantOf(s.slotKey(taskID))
			if !ok {
				t.Fatal("no grant held for the running plan")
			}
			if g.Kind != tc.kind || g.Source != "profile:"+tc.kind || g.UUID != "uuid-1" {
				t.Errorf("grant = %+v, want kind %s, uuid uuid-1", g, tc.kind)
			}
			if spec := r.firstSpec(); spec.Grant == nil || !reflect.DeepEqual(*spec.Grant, g) {
				t.Errorf("Spec.Grant = %+v, want Slots.GrantOf = %+v", spec.Grant, g)
			}
			// SC-24: with nothing stored every kind is told the landed budget.
			if g.BudgetWorkers != 3 || g.BudgetMemMB != 9216 || g.CmdTimeout != 30*time.Minute {
				t.Errorf("grant budget %d/%d/%s, want the landed 3 workers / 9216 MB / 30m", g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout)
			}

			close(r.block)
			poolWait(t, "the slot to free", func() bool { return !s.Slots.IsActive(s.slotKey(taskID)) })
			assertPoolEmpty(t, s, db, taskID, tc.kind)
		})
	}
}

// With the recommended preset an orchestrator reserves no workers and a small
// memory share, and is still told one worker (README A-5).
func TestPool_OrchestratorUnderThePreset(t *testing.T) {
	db, taskID, _ := fixture(t)
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	res := wirePool(t, s, db)
	if err := res.ApplyRecommended(); err != nil {
		t.Fatalf("ApplyRecommended: %v", err)
	}
	if _, err := s.Start(taskID, "", string(ModeOrchestrate)); err != nil {
		t.Fatalf("Start: %v", err)
	}
	g := r.firstSpec().Grant
	if g == nil {
		t.Fatal("the orchestrator spawned without a grant")
	}
	if g.Kind != poolcfg.KindOrchestrator || g.Share.Workers != 0 || g.Share.MemMB != 1024 || g.BudgetWorkers != 1 || g.BudgetMemMB != 1024 {
		t.Errorf("orchestrator grant = %+v, want 0 workers / 1024 MB reserved, told 1 worker / 1024 MB", *g)
	}
	assertPoolEmpty(t, s, db, taskID, poolcfg.KindOrchestrator)
}

// Without the seam (every older test's shape) the run is admitted through
// TryAcquire and its spawn carries no grant: the landed per-spawn budget.
func TestPool_PlanRunNoSeamSpawnsWithoutAGrant(t *testing.T) {
	db, taskID, _ := fixture(t)
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(taskID, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if g := r.firstSpec().Grant; g != nil {
		t.Errorf("Spec.Grant = %+v without a Requests seam, want nil", g)
	}
}

// Every exit path gives the reservation back and closes its ledger row: a clean
// exit, a Stop, a runner that could not start, an admission that failed after
// the reserve, and a process that died on its own.
func TestPool_PlanRunReleasesOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T, s *Service, db *sql.DB, taskID int64)
	}{
		{"clean exit", func(t *testing.T, s *Service, db *sql.DB, taskID int64) {
			if _, err := s.Start(taskID, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
		}},
		{"stop", func(t *testing.T, s *Service, db *sql.DB, taskID int64) {
			r := &stubRunner{block: make(chan struct{}), tickDB: db}
			s.Run, s.Go = r, nil
			if _, err := s.Start(taskID, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			poolWait(t, "the run to spawn", func() bool { return r.count() == 1 })
			if !s.Cancel(taskID) {
				t.Fatal("Cancel found no run")
			}
			poolWait(t, "the slot to free", func() bool { return !s.Slots.IsActive(s.slotKey(taskID)) })
		}},
		{"runner error", func(t *testing.T, s *Service, db *sql.DB, taskID int64) {
			s.Run = &stubRunner{startErr: errors.New("fork: resource temporarily unavailable")}
			if _, err := s.Start(taskID, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
		}},
		{"failed admission after the reserve", func(t *testing.T, s *Service, db *sql.DB, taskID int64) {
			s.Wt = &stubWt{acquireErr: errors.New("no space left on device")}
			if _, err := s.Start(taskID, "", ""); err == nil {
				t.Fatal("Start succeeded with a failing worktree acquire")
			}
		}},
		{"died on its own", func(t *testing.T, s *Service, db *sql.DB, taskID int64) {
			s.Run = &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
				return &Run{SessionUUID: spec.SessionUUID, ExitCode: 137, Stderr: "killed"}, nil
			}}
			if _, err := s.Start(taskID, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, taskID, _ := fixture(t)
			s := newTestService(db, &stubRunner{}, &stubWt{})
			wirePool(t, s, db)
			tc.run(t, s, db, taskID)
			assertPoolEmpty(t, s, db, taskID, poolcfg.KindPhase)
		})
	}
}

// A full pool refuses a plan run with the pool's evidence, as itself — never a
// stamped failure.
func TestPool_PlanRunRefusalNamesTheShortResource(t *testing.T) {
	db, taskID, _ := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	res := wirePool(t, s, db)
	if err := res.Set(poolcfg.KeySessionsMax, "1", poolcfg.OriginAPI); err != nil {
		t.Fatalf("sessions.max=1: %v", err)
	}
	other := res.Effective().Request(poolcfg.KindPhase, nil)
	other.Key = runcore.SlotKey("phaserun", 7)
	_, release, err := s.Slots.Reserve(other)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, err = s.Start(taskID, "", "")
	var ns *runcore.NoSlotError
	if !errors.As(err, &ns) || ns.Resource != runcore.ResourceSessions || ns.Limit != 1 || ns.Reserved != 1 {
		t.Fatalf("err = %v, want a sessions refusal 1/1", err)
	}
	if len(ns.Holders) != 1 || ns.Holders[0].Kind != poolcfg.KindPhase || ns.Holders[0].Workers == 0 {
		t.Errorf("holders = %+v, want the phase run with its share", ns.Holders)
	}
	if s.Slots.IsActive(s.slotKey(taskID)) {
		t.Error("a refused plan run holds a slot")
	}
}
