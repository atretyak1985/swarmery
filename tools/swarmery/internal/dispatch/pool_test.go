package dispatch

import (
	"database/sql"
	"errors"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// The shared resource pool, wired into the board dispatcher (shared-resource-pool
// plan, Phase 7): a board run reserves the "default" share, every stage spawns
// under that one reservation with its own uuid bound to it, and every exit path
// gives the reservation back and closes its ledger row.

// poolMachine is the machine of the Dec 1 incident: 16 CPUs, 48 GB.
var poolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 49152}

// wirePool gives s the daemon's wiring over db: one pool whose limits are read
// live from a settings resolver (nothing stored, an EMPTY env), a reservation
// ledger, and the resolver's request builder as the Requests seam.
func wirePool(t *testing.T, s *Service, db *sql.DB) *poolcfg.Resolver {
	t.Helper()
	res, err := poolcfg.New(db, poolMachine, func(string) string { return "" })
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

// assertPoolEmpty: nothing reserved, nobody holding, and the task's one ledger
// row closed with reason exit — the state every exit path must leave behind.
func assertPoolEmpty(t *testing.T, s *Service, db *sql.DB, id int64) {
	t.Helper()
	u := s.Slots.Usage()
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("pool after the exit: %d sessions, %d workers, %d MB, holders %+v — want all zero", u.Sessions, u.Workers, u.MemMB, u.Holders)
	}
	rows, err := db.Query(`SELECT kind, released_at IS NOT NULL, COALESCE(release_reason, '')
		FROM session_reservations WHERE slot_key = ?`, s.slotKey(id))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var (
			kind, reason string
			released     bool
		)
		if err := rows.Scan(&kind, &released, &reason); err != nil {
			t.Fatal(err)
		}
		n++
		if kind != poolcfg.KindDefault || !released || reason != runcore.ReleaseExit {
			t.Errorf("ledger row kind=%s released=%v reason=%q, want a closed default row (exit)", kind, released, reason)
		}
	}
	if n != 1 {
		t.Errorf("%d ledger rows for the task, want 1", n)
	}
}

// grantAtSpawn records, per stage, the spec's grant and the pool's grant for the
// task read at the same instant — inside the runner, while the stage runs.
type grantAtSpawn struct {
	mu    sync.Mutex
	specs []*runcore.Grant
	pool  []runcore.Grant
	uuids []string
}

func (g *grantAtSpawn) record(s *Service, id int64, spec RunSpec) {
	held, _ := s.Slots.GrantOf(s.slotKey(id))
	g.mu.Lock()
	defer g.mu.Unlock()
	g.specs = append(g.specs, spec.Grant)
	g.pool = append(g.pool, held)
	g.uuids = append(g.uuids, spec.SessionUUID)
}

// A board run reserves the default share; its spawn carries the very grant the
// pool holds, with this session's uuid bound to it; with nothing stored that
// grant tells the session the landed budget (SC-24).
func TestPool_BoardRunReservesDefaultKindAndCarriesTheGrant(t *testing.T) {
	db := testDB(t)
	var s *Service
	var id int64
	seen := &grantAtSpawn{}
	r := &stubRunner{run: func(spec RunSpec) (*Run, error) {
		seen.record(s, id, spec)
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	s = newTestService(t, db, r, &stubWt{})
	wirePool(t, s, db)
	id = insertTask(t, db, "T-pool", taskOpts{})

	s.Schedule()

	if r.count() != 1 {
		t.Fatalf("runner started %d times, want 1", r.count())
	}
	g := seen.specs[0]
	if g == nil || !reflect.DeepEqual(*g, seen.pool[0]) {
		t.Fatalf("Spec.Grant = %+v, want Slots.GrantOf = %+v", g, seen.pool[0])
	}
	if g.Kind != poolcfg.KindDefault || g.Source != "profile:default" || g.UUID != seen.uuids[0] {
		t.Errorf("grant = %+v, want kind default bound to uuid %s", *g, seen.uuids[0])
	}
	// The landed budget divides the machine by the lease-era session cap
	// (poolcfg.LeaseDefaultMaxSessions, raised by the pressure gate phase).
	wantWorkers, _ := runcore.TestWorkerBudget(poolMachine.NumCPU, poolcfg.LeaseDefaultMaxSessions, "")
	wantMemMB, _ := runcore.SessionMemBudgetMB(poolMachine.RAMMB, poolcfg.LeaseDefaultMaxSessions, "")
	if g.BudgetWorkers != wantWorkers || g.BudgetMemMB != wantMemMB || g.CmdTimeout != 30*time.Minute {
		t.Errorf("grant budget %d/%d/%s, want the landed %d workers / %d MB / 30m",
			g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout, wantWorkers, wantMemMB)
	}
	assertPoolEmpty(t, s, db, id)
}

// A two-stage playbook spawns both stages under the task's ONE reservation, and
// each stage's grant names that stage's own session.
func TestPool_EveryStageSpawnsUnderTheOneReservation(t *testing.T) {
	db := testDB(t)
	var s *Service
	var id int64
	seen := &grantAtSpawn{}
	r := &stubRunner{run: func(spec RunSpec) (*Run, error) {
		seen.record(s, id, spec)
		ingestSession(t, db, spec.SessionUUID, "stage output for "+spec.SessionUUID)
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	s = newTestService(t, db, r, &stubWt{})
	s.Playbooks = newRegistry(t)
	wirePool(t, s, db)
	id = insertTask(t, db, "T-rh-pool", taskOpts{})
	setTaskPlaybook(t, db, id, "review-heavy")

	s.Schedule()

	if r.count() != 2 {
		t.Fatalf("runner started %d times, want 2 stages", r.count())
	}
	for i := range 2 {
		g := seen.specs[i]
		if g == nil || !reflect.DeepEqual(*g, seen.pool[i]) {
			t.Errorf("stage %d: Spec.Grant = %+v, want Slots.GrantOf = %+v", i+1, g, seen.pool[i])
			continue
		}
		if g.UUID != seen.uuids[i] {
			t.Errorf("stage %d: grant uuid %s, want the stage's own session %s", i+1, g.UUID, seen.uuids[i])
		}
	}
	if seen.pool[0].LedgerID != seen.pool[1].LedgerID {
		t.Errorf("ledger ids %d / %d — both stages must run under one reservation", seen.pool[0].LedgerID, seen.pool[1].LedgerID)
	}
	assertPoolEmpty(t, s, db, id)
}

// Without the seam (every older test's shape) the run is admitted through
// TryAcquire and its spawn carries no grant: the landed per-spawn budget.
func TestPool_BoardRunNoSeamSpawnsWithoutAGrant(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{})
	insertTask(t, db, "T-noseam", taskOpts{})

	s.Schedule()

	if r.count() != 1 {
		t.Fatalf("runner started %d times, want 1", r.count())
	}
	if g := r.spec(0).Grant; g != nil {
		t.Errorf("Spec.Grant = %+v without a Requests seam, want nil", g)
	}
}

// Every exit path gives the reservation back and closes its ledger row: a clean
// exit, the stage timeout (the board has no Stop — the timeout is the only way
// the daemon ends a board run), a runner that could not start, an admission that
// failed after the reserve, and a process that died on its own.
func TestPool_BoardRunReleasesOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name string
		wt   *stubWt
		run  func(spec RunSpec) (*Run, error)
	}{
		{"clean exit", &stubWt{}, nil},
		{"timeout (stop)", &stubWt{}, func(spec RunSpec) (*Run, error) {
			return &Run{SessionUUID: spec.SessionUUID, ExitCode: -1, TimedOut: true}, nil
		}},
		{"runner error", &stubWt{}, func(spec RunSpec) (*Run, error) {
			return nil, errors.New("fork: resource temporarily unavailable")
		}},
		{"failed admission after the reserve", &stubWt{acquireErr: errAcquire}, nil},
		{"died on its own", &stubWt{}, func(spec RunSpec) (*Run, error) {
			return &Run{SessionUUID: spec.SessionUUID, ExitCode: 137, Stderr: "killed"}, nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := testDB(t)
			s := newTestService(t, db, &stubRunner{run: tc.run}, tc.wt)
			wirePool(t, s, db)
			id := insertTask(t, db, "T-exit", taskOpts{})

			s.Schedule()

			assertPoolEmpty(t, s, db, id)
		})
	}
}

// The advisory pre-check asks the pool whether a default share still fits: a
// pool whose memory is reserved by others defers the board — the card stays in
// Todo, nothing spawns, no error lands on it — though a session is still free.
func TestPool_BoardDefersWhenTheShareDoesNotFit(t *testing.T) {
	db := testDB(t)
	r := &stubRunner{}
	s := newTestService(t, db, r, &stubWt{})
	res := wirePool(t, s, db)
	// One phase run per default session (poolcfg.LeaseDefaultMaxSessions) at
	// the landed share reserves the whole derived memory pool; then the session
	// cap is raised, so a session is free but memory is not.
	for i := range poolcfg.LeaseDefaultMaxSessions {
		req := res.Effective().Request(poolcfg.KindPhase, nil)
		req.Key = runcore.SlotKey("phaserun", int64(100+i))
		if _, release, err := s.Slots.Reserve(req); err != nil {
			t.Fatalf("phase run %d: %v", i, err)
		} else {
			defer release()
		}
	}
	raised := strconv.Itoa(poolcfg.LeaseDefaultMaxSessions + 1)
	if err := res.Set(poolcfg.KeySessionsMax, raised, poolcfg.OriginAPI); err != nil {
		t.Fatalf("sessions.max=%s: %v", raised, err)
	}
	id := insertTask(t, db, "T-defer", taskOpts{})
	if s.Slots.CanAdmit(s.poolRequest()) {
		t.Fatalf("the pool admits a default share with %+v reserved", s.Slots.Usage())
	}

	s.Schedule()

	if r.count() != 0 {
		t.Errorf("runner spawned %d times, want 0 — the share did not fit", r.count())
	}
	if got := column(t, db, id); got != "todo" {
		t.Errorf("column = %q, want todo — a full pool defers, it does not fail the row", got)
	}
	if e := taskField(t, db, id, "dispatch_error"); e.Valid && e.String != "" {
		t.Errorf("dispatch_error = %q, want empty", e.String)
	}
}
