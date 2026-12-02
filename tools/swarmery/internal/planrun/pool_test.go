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

// The resource pool, wired the way the daemon wires it (shared-resource-pool
// plan, Phase 7): an orchestrating controller reserves the orchestrator
// profile, a plan run in a worktree the phase profile.

// poolMachine is the Dec 1 machine: 16 CPUs, 48 GB.
var poolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 48 << 10}

// pooled gives s a ledgered pool sized by a resolver on poolMachine with an
// empty environment, optionally with the recommended preset stored.
func pooled(t *testing.T, db *sql.DB, s *Service, preset bool) {
	t.Helper()
	res, err := poolcfg.New(db, poolMachine, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if preset {
		if err := res.ApplyRecommended(); err != nil {
			t.Fatal(err)
		}
	}
	slots := runcore.NewSlots(1)
	slots.SetLedger(runcore.NewLedger(db))
	s.Slots = slots
	s.Requests = res.Attach(slots)
}

// assertReleased: nothing is reserved any more and key's ledger row was
// written and closed.
func assertReleased(t *testing.T, s *Service, db *sql.DB, key string) {
	t.Helper()
	u := s.Slots.Usage()
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("pool still reserved after the exit: %+v", u)
	}
	var total, open int
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(released_at IS NULL), 0) FROM session_reservations WHERE slot_key=?`,
		key).Scan(&total, &open); err != nil {
		t.Fatal(err)
	}
	if total == 0 || open != 0 {
		t.Errorf("ledger rows for %s: %d written, %d open — want the admission written and closed", key, total, open)
	}
}

// The kind follows the run mode, and the spawn carries exactly the grant the
// pool holds under the plan's key. With the preset stored the two kinds differ:
// the orchestrator reserves no worker and a small memory share, yet is still
// held to one worker (A-5).
func TestPool_PlanRunKindByModeAndGrantReachesSpec(t *testing.T) {
	cases := []struct {
		mode, kind string
		share      runcore.Share
		budgetW    int
	}{
		{"orchestrate", runcore.KindOrchestrator, runcore.Share{Workers: 0, MemMB: 1024}, 1},
		{"", runcore.KindPhase, runcore.Share{Workers: 3, MemMB: 8960}, 3},
	}
	for _, c := range cases {
		t.Run("mode="+c.mode, func(t *testing.T) {
			db, taskID, _ := fixture(t)
			r := &stubRunner{}
			s := newTestService(db, r, &stubWt{})
			s.SwarmeryBin = "/opt/bin/swarmery"
			pooled(t, db, s, true)
			key := s.slotKey(taskID)
			var held runcore.Grant
			r.runFn = func(spec RunSpec) (*Run, error) {
				held, _ = s.Slots.GrantOf(key)
				tickEveryPhaseDoc(db)
				return &Run{SessionUUID: spec.SessionUUID}, nil
			}
			if _, err := s.Start(taskID, "", c.mode); err != nil {
				t.Fatalf("Start: %v", err)
			}
			spec := r.firstSpec()
			if spec.Grant == nil || !reflect.DeepEqual(*spec.Grant, held) {
				t.Fatalf("spec grant %+v, want GrantOf(%s) %+v", spec.Grant, key, held)
			}
			if held.Kind != c.kind || held.Share != c.share || held.BudgetWorkers != c.budgetW ||
				held.BudgetMemMB != c.share.MemMB || held.CmdTimeout != 30*time.Minute || held.Source != "profile:"+c.kind {
				t.Errorf("grant %+v, want kind %s share %+v budget %dw", held, c.kind, c.share, c.budgetW)
			}
			assertReleased(t, s, db, key)
		})
	}
}

// The five exit paths each give the reservation back and close its row.
func TestPool_PlanRunReleasesOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name  string
		setup func(db *sql.DB, r *stubRunner, wt *stubWt)
		async bool
		start bool
	}{
		{"clean exit", func(db *sql.DB, r *stubRunner, _ *stubWt) {
			r.runFn = func(spec RunSpec) (*Run, error) {
				tickEveryPhaseDoc(db)
				return &Run{SessionUUID: spec.SessionUUID}, nil
			}
		}, false, true},
		{"runner error", func(_ *sql.DB, r *stubRunner, _ *stubWt) { r.startErr = errors.New("claude not found") }, false, true},
		{"died on its own", func(_ *sql.DB, r *stubRunner, _ *stubWt) {
			r.runFn = func(spec RunSpec) (*Run, error) {
				return &Run{SessionUUID: spec.SessionUUID, ExitCode: 137, Stderr: "killed"}, nil
			}
		}, false, true},
		{"admission fails after the reserve", func(_ *sql.DB, _ *stubRunner, wt *stubWt) { wt.acquireErr = errors.New("disk full") }, false, false},
		{"stop", func(_ *sql.DB, r *stubRunner, _ *stubWt) { r.block = make(chan struct{}) }, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, taskID, _ := fixture(t)
			r, wt := &stubRunner{}, &stubWt{}
			c.setup(db, r, wt)
			s := newTestService(db, r, wt)
			pooled(t, db, s, false)
			key := s.slotKey(taskID)
			if c.async {
				s.Go = nil
			}
			_, err := s.Start(taskID, "", "")
			if (err == nil) != c.start {
				t.Fatalf("Start err = %v, want success %v", err, c.start)
			}
			if c.async {
				poolWaitPlan(t, func() bool { return r.count() == 1 })
				if g, ok := s.Slots.GrantOf(key); !ok || g.Kind != runcore.KindPhase {
					t.Fatalf("in flight: grant %+v held %v", g, ok)
				}
				if !s.Cancel(taskID) {
					t.Fatal("Cancel found no run")
				}
				poolWaitPlan(t, func() bool { return !s.Slots.IsActive(key) })
			}
			assertReleased(t, s, db, key)
		})
	}
}

// poolWaitPlan polls cond for up to 10s (real goroutines under -race).
func poolWaitPlan(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not reached in 10s")
}
