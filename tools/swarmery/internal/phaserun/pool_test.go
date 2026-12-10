package phaserun

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// The shared resource pool, wired into the phase-run engine (shared-resource-pool
// plan, Phase 7): a phase run reserves the "phase" share and a re-verification
// the "verify" one, from limits read live through the settings resolver; the
// spawn carries the grant; every exit path gives the reservation back and closes
// its ledger row; a full pool is refused at once, naming the short resource.

// poolMachine is the machine of the Dec 1 incident: 16 CPUs, 48 GB.
var poolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 49152}

// The landed test-worker-budget numbers for poolMachine with four sessions and
// an empty env — what every session was told before grants existed.
var (
	landedWorkers, _ = runcore.TestWorkerBudget(poolMachine.NumCPU, runcore.DefaultMaxRuns, "")
	landedMemMB, _   = runcore.SessionMemBudgetMB(poolMachine.RAMMB, runcore.DefaultMaxRuns, "")
	landedTimeout, _ = runcore.CmdTimeout("")
)

// wirePool gives s the daemon's wiring over db: one pool whose limits are read
// live from a settings resolver (nothing stored, an EMPTY env — the test never
// sees the developer's own SWARMERY_* variables), a reservation ledger, and the
// resolver's request builder as the Requests seam.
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

// seqUUIDs makes every run's session uuid distinct.
func seqUUIDs(s *Service) {
	var n atomic.Int64
	s.UUID = func() string { return fmt.Sprintf("pool-uuid-%d", n.Add(1)) }
}

// gatedRunner holds each run until the test releases it by session uuid, then
// exits it with code 1 (a process that died on its own). A run whose context is
// cancelled meanwhile returns at once and is recorded as cancelled.
type gatedRunner struct {
	mu        sync.Mutex
	gates     map[string]chan struct{}
	specs     map[string]RunSpec
	order     []string
	cancelled map[string]bool
}

func newGatedRunner() *gatedRunner {
	return &gatedRunner{gates: map[string]chan struct{}{}, specs: map[string]RunSpec{}, cancelled: map[string]bool{}}
}

func (r *gatedRunner) gate(uuid string) chan struct{} {
	g, ok := r.gates[uuid]
	if !ok {
		g = make(chan struct{})
		r.gates[uuid] = g
	}
	return g
}

func (r *gatedRunner) Start(ctx context.Context, spec RunSpec) (*Run, error) {
	r.mu.Lock()
	g := r.gate(spec.SessionUUID)
	r.specs[spec.SessionUUID] = spec
	r.order = append(r.order, spec.SessionUUID)
	r.mu.Unlock()
	select {
	case <-g:
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 1, Stderr: "exited on its own"}, nil
	case <-ctx.Done():
		r.mu.Lock()
		r.cancelled[spec.SessionUUID] = true
		r.mu.Unlock()
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: -1}, nil
	}
}

func (r *gatedRunner) release(uuid string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	close(r.gate(uuid))
}

func (r *gatedRunner) started(uuid string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.specs[uuid]
	return ok
}

func (r *gatedRunner) spec(uuid string) RunSpec {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.specs[uuid]
}

func (r *gatedRunner) anyCancelled() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.cancelled) > 0
}

// poolWait polls cond for up to 30s — generous, because the suite runs beside
// other packages' tests and a 2s poll is load-flaky there.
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

// addPhases inserts n more dependency-free phases into the fixture's plan, each
// with its own doc, and returns their ids.
func addPhases(t *testing.T, db *sql.DB, taskID, anyPhase int64, n int) []int64 {
	t.Helper()
	dir := filepath.Dir(phaseDocPath(t, db, anyPhase))
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		seq := 10 + i
		doc := filepath.Join(dir, fmt.Sprintf("phase-%d-extra.md", seq))
		if err := os.WriteFile(doc, []byte(fmt.Sprintf("# Phase %d — Extra\n\n- [ ] x\n", seq)), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := db.Exec(`INSERT INTO epic_phases
			(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done)
			VALUES (?, ?, ?, ?, '[]', 1, 0)`, taskID, seq, fmt.Sprintf("Phase %d — Extra", seq), doc)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		ids = append(ids, id)
	}
	return ids
}

// assertPoolEmpty: nothing reserved, nobody holding, and every ledger row of the
// engine closed — the state every exit path must leave behind.
func assertPoolEmpty(t *testing.T, slots *runcore.Slots, db *sql.DB) {
	t.Helper()
	u := slots.Usage()
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("pool after the exit: %d sessions, %d workers, %d MB, holders %+v — want all zero", u.Sessions, u.Workers, u.MemMB, u.Holders)
	}
	var open int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_reservations WHERE released_at IS NULL`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Errorf("%d ledger row(s) still open after the exit", open)
	}
}

// ledgerRow is one session_reservations row, as the assertions need it.
type ledgerRow struct {
	kind, source, reason string
	workers, memMB       int
	budgetW, budgetM     int
	released             bool
}

func ledgerRows(t *testing.T, db *sql.DB, key string) []ledgerRow {
	t.Helper()
	rows, err := db.Query(`SELECT kind, share_source, COALESCE(release_reason, ''), workers, mem_mb,
		budget_workers, budget_mem_mb, released_at IS NOT NULL FROM session_reservations WHERE slot_key = ? ORDER BY id`, key)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []ledgerRow
	for rows.Next() {
		var r ledgerRow
		if err := rows.Scan(&r.kind, &r.source, &r.reason, &r.workers, &r.memMB, &r.budgetW, &r.budgetM, &r.released); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// A phase run reserves the "phase" share, records it in the ledger, and spawns
// with exactly the grant the pool holds for its key.
func TestPool_PhaseRunReservesPhaseKindAndCarriesTheGrant(t *testing.T) {
	db, _, p1, _ := fixture(t)
	r := newGatedRunner()
	s := newTestService(db, r, &stubWt{})
	s.Go = nil // a real goroutine: the run stays in flight
	seqUUIDs(s)
	wirePool(t, s, db)

	uuid, err := s.Start(p1, "", "")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	poolWait(t, "the run to spawn", func() bool { return r.started(uuid) })

	g, ok := s.Slots.GrantOf(s.slotKey(p1))
	if !ok {
		t.Fatal("no grant held for the running phase")
	}
	if g.Kind != poolcfg.KindPhase || g.Source != "profile:phase" || g.UUID != uuid || !g.CountsCap {
		t.Errorf("grant = %+v, want kind phase, source profile:phase, uuid %s, counting the cap", g, uuid)
	}
	if g.Share != (runcore.Share{Workers: landedWorkers, MemMB: landedMemMB}) || g.BudgetWorkers != landedWorkers ||
		g.BudgetMemMB != landedMemMB || g.CmdTimeout != landedTimeout {
		t.Errorf("grant share %+v budget %d/%d/%s, want the default share %d/%d/%s", g.Share,
			g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout, landedWorkers, landedMemMB, landedTimeout)
	}
	spec := r.spec(uuid)
	if spec.Grant == nil || !reflect.DeepEqual(*spec.Grant, g) {
		t.Errorf("Spec.Grant = %+v, want Slots.GrantOf = %+v", spec.Grant, g)
	}
	if rows := ledgerRows(t, db, s.slotKey(p1)); len(rows) != 1 || rows[0].kind != poolcfg.KindPhase || rows[0].released {
		t.Errorf("ledger rows = %+v, want one open phase row", rows)
	}

	r.release(uuid)
	poolWait(t, "the slot to free", func() bool { return !s.InFlight(p1) })
	assertPoolEmpty(t, s.Slots, db)
}

// Without the seam (every older test's shape) the run is admitted through
// TryAcquire and its spawn carries no grant: the landed per-spawn budget.
func TestPool_NoSeamSpawnsWithoutAGrant(t *testing.T) {
	db, _, p1, _ := fixture(t)
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if g := r.firstSpec().Grant; g != nil {
		t.Errorf("Spec.Grant = %+v without a Requests seam, want nil", g)
	}
}

// Every exit path gives the reservation back and closes its ledger row: a clean
// exit, a Stop, a runner that could not start, an admission that failed after
// the reserve, and a process that died on its own.
func TestPool_PhaseRunReleasesOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name string
		// run starts phase p1 on s and returns once the run has ended.
		run func(t *testing.T, s *Service, p1 int64)
	}{
		{"clean exit", func(t *testing.T, s *Service, p1 int64) {
			if _, err := s.Start(p1, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
		}},
		{"stop", func(t *testing.T, s *Service, p1 int64) {
			r := newGatedRunner()
			s.Run, s.Go = r, nil
			uuid, err := s.Start(p1, "", "")
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			poolWait(t, "the run to spawn", func() bool { return r.started(uuid) })
			if !s.Cancel(p1) {
				t.Fatal("Cancel found no run")
			}
			poolWait(t, "the slot to free", func() bool { return !s.InFlight(p1) })
			if !r.anyCancelled() {
				t.Error("the run was not cancelled")
			}
		}},
		{"runner error", func(t *testing.T, s *Service, p1 int64) {
			s.Run = &stubRunner{startErr: errors.New("fork: resource temporarily unavailable")}
			if _, err := s.Start(p1, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
		}},
		{"failed admission after the reserve", func(t *testing.T, s *Service, p1 int64) {
			s.Wt = &stubWt{acquireErr: errors.New("no space left on device")}
			if _, err := s.Start(p1, "", ""); err == nil {
				t.Fatal("Start succeeded with a failing worktree acquire")
			}
		}},
		{"died on its own", func(t *testing.T, s *Service, p1 int64) {
			s.Run = &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
				return &Run{SessionUUID: spec.SessionUUID, ExitCode: 137, Stderr: "killed"}, nil
			}}
			if _, err := s.Start(p1, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, _, p1, _ := fixture(t)
			s := newTestService(db, &stubRunner{}, &stubWt{})
			wirePool(t, s, db)
			tc.run(t, s, p1)
			assertPoolEmpty(t, s.Slots, db)
			rows := ledgerRows(t, db, s.slotKey(p1))
			if len(rows) != 1 || !rows[0].released || rows[0].reason != runcore.ReleaseExit || rows[0].kind != poolcfg.KindPhase {
				t.Errorf("ledger rows = %+v, want the one phase reservation, closed with reason exit", rows)
			}
		})
	}
}

// A re-verification reserves the "verify" share for as long as the verifier
// runs, and gives it back when it finishes.
func TestPool_ReverifyReservesVerifyKind(t *testing.T) {
	db, _, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	s, _, v := newReverifyService(t, db)
	wirePool(t, s, db)
	var held runcore.Grant
	var ok bool
	v.onVerify = func() { held, ok = s.Slots.GrantOf(s.slotKey(p1)) }

	start, err := s.AdmitReverify(p1)
	if err != nil {
		t.Fatalf("AdmitReverify: %v", err)
	}
	start()
	if !ok {
		t.Fatal("no grant held while the verifier ran")
	}
	if held.Kind != poolcfg.KindVerify || held.Source != "profile:verify" ||
		held.Share != (runcore.Share{Workers: landedWorkers, MemMB: landedMemMB}) {
		t.Errorf("grant = %+v, want the verify share %d/%d", held, landedWorkers, landedMemMB)
	}
	assertPoolEmpty(t, s.Slots, db)
	if rows := ledgerRows(t, db, s.slotKey(p1)); len(rows) != 1 || rows[0].kind != poolcfg.KindVerify || !rows[0].released {
		t.Errorf("ledger rows = %+v, want one closed verify row", rows)
	}
}

// startInFlight starts each phase with r holding it, and returns their uuids.
func startInFlight(t *testing.T, s *Service, r *gatedRunner, phases ...int64) []string {
	t.Helper()
	uuids := make([]string, 0, len(phases))
	for _, id := range phases {
		uuid, err := s.Start(id, "", "")
		if err != nil {
			t.Fatalf("Start phase %d: %v", id, err)
		}
		poolWait(t, "phase "+fmt.Sprint(id)+" to spawn", func() bool { return r.started(uuid) })
		uuids = append(uuids, uuid)
	}
	return uuids
}

// asNoSlot asserts err is a pool refusal on resource and returns it.
func asNoSlot(t *testing.T, err error, resource string) *runcore.NoSlotError {
	t.Helper()
	var ns *runcore.NoSlotError
	if !errors.As(err, &ns) {
		t.Fatalf("err = %v, want a *runcore.NoSlotError", err)
	}
	if ns.Resource != resource {
		t.Errorf("refused on %q (%v), want %q", ns.Resource, err, resource)
	}
	return ns
}

// releaseAll lets every held run exit and waits for their slots.
func releaseAll(t *testing.T, s *Service, r *gatedRunner, phases []int64, uuids []string) {
	t.Helper()
	for i, u := range uuids {
		r.release(u)
		id := phases[i]
		poolWait(t, "phase "+fmt.Sprint(id)+" to exit", func() bool { return !s.InFlight(id) })
	}
}

// SC-24, the compatibility gate: with nothing stored and an empty env the pool
// admits exactly what the run counter did — four runs, the fifth refused on the
// session cap — and every spawn is told exactly the landed test-worker-budget
// numbers for the machine (16 CPUs / 48 GB: 3 workers, 9216 MB, 30m). A
// difference here is a defect in the settings or the pool, not in this test.
func TestPool_CompatibilityDefaultAdmitsFourRefusesTheFifth(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	phases := append([]int64{p1}, addPhases(t, db, taskID, p1, 4)...)
	r := newGatedRunner()
	s := newTestService(db, r, &stubWt{})
	s.Go = nil
	seqUUIDs(s)
	wirePool(t, s, db)

	uuids := startInFlight(t, s, r, phases[:4]...)
	for i, u := range uuids {
		spec := r.spec(u)
		if spec.Grant == nil {
			t.Fatalf("run %d spawned without a grant", i+1)
		}
		g := *spec.Grant
		t.Logf("run %d: %s kind=%s share=%d/%dMB budget=%d workers/%d MB/%s", i+1, g.Key, g.Kind,
			g.Share.Workers, g.Share.MemMB, g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout)
		if g.BudgetWorkers != landedWorkers || g.BudgetMemMB != landedMemMB || g.CmdTimeout != landedTimeout {
			t.Errorf("run %d budget = %d workers / %d MB / %s, want the landed %d / %d / %s", i+1,
				g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout, landedWorkers, landedMemMB, landedTimeout)
		}
		if held, _ := s.Slots.GrantOf(g.Key); !reflect.DeepEqual(held, g) {
			t.Errorf("run %d Spec.Grant %+v differs from Slots.GrantOf %+v", i+1, g, held)
		}
	}
	if landedWorkers != 3 || landedMemMB != 9216 || landedTimeout != 30*time.Minute {
		t.Errorf("landed numbers for the fixture moved: %d / %d / %s", landedWorkers, landedMemMB, landedTimeout)
	}

	_, err := s.Start(phases[4], "", "")
	ns := asNoSlot(t, err, runcore.ResourceSessions)
	if ns.Limit != 4 || ns.Reserved != 4 || ns.Free != 0 || ns.Requested != 1 || len(ns.Holders) != 4 {
		t.Errorf("refusal = %+v, want sessions 4/4 reserved, 0 free, 1 requested, four holders", ns)
	}
	if got := phaseRunState(t, db, phases[4]); got != "" && got != "idle" {
		t.Errorf("the refused phase was stamped %q", got)
	}
	releaseAll(t, s, r, phases[:4], uuids)
	assertPoolEmpty(t, s.Slots, db)
}

// SC-26, the Dec 1 scenario: on a 16 CPU / 48 GB machine, one plan
// orchestrator and three phase runs are in flight and a fourth phase run asks
// to start. With the recommended preset applied it is admitted — the
// orchestrator holds no workers and a small memory share; without the preset
// the same request is refused on the session cap, as it was that day.
func TestPool_Dec1ScenarioPresetAdmitsTheFourthPhase(t *testing.T) {
	for _, preset := range []bool{true, false} {
		t.Run(fmt.Sprintf("preset=%v", preset), func(t *testing.T) {
			db, taskID, p1, _ := fixture(t)
			phases := append([]int64{p1}, addPhases(t, db, taskID, p1, 3)...)
			r := newGatedRunner()
			s := newTestService(db, r, &stubWt{})
			s.Go = nil
			seqUUIDs(s)
			res := wirePool(t, s, db)
			if preset {
				if err := res.ApplyRecommended(); err != nil {
					t.Fatalf("ApplyRecommended: %v", err)
				}
			}

			// The orchestrator, admitted the way planrun admits ModeOrchestrate
			// (planrun's own pool test pins that it asks for this kind).
			orch := res.Effective().Request(poolcfg.KindOrchestrator, nil)
			orch.Key, orch.UUID = runcore.SlotKey("planrun", 900), "orchestrator-uuid"
			_, releaseOrch, err := s.Slots.Reserve(orch)
			if err != nil {
				t.Fatalf("orchestrator refused: %v", err)
			}
			defer releaseOrch()

			uuids := startInFlight(t, s, r, phases[:3]...)
			uuid, err := s.Start(phases[3], "", "")
			u := s.Slots.Usage()
			t.Logf("preset=%v: %d/%d sessions, %d/%d workers, %d/%d MB reserved; fourth phase: %v",
				preset, u.Sessions, u.Limits.MaxSessions, u.Workers, u.Limits.Workers, u.MemMB, u.Limits.MemMB, err)
			if preset {
				if err != nil {
					t.Fatalf("fourth phase run refused with the preset applied: %v", err)
				}
				poolWait(t, "the fourth phase to spawn", func() bool { return r.started(uuid) })
				uuids = append(uuids, uuid)
				if g, _ := s.Slots.GrantOf(orch.Key); g.Share.Workers != 0 || g.BudgetWorkers != 1 {
					t.Errorf("orchestrator grant = %+v, want 0 workers reserved and a budget of 1", g)
				}
				if u.Sessions != 5 || u.Workers > u.Limits.Workers || u.MemMB > u.Limits.MemMB {
					t.Errorf("usage %+v exceeds its limits", u)
				}
				releaseAll(t, s, r, phases, uuids)
			} else {
				asNoSlot(t, err, runcore.ResourceSessions)
				releaseAll(t, s, r, phases[:3], uuids)
			}
			releaseOrch()
			assertPoolEmpty(t, s.Slots, db)
		})
	}
}

// SC-15 and SC-16, through the resolver: raising the short limit lets the
// refused start through on retry; lowering one below what is held cancels
// nothing, refuses new starts, and admits again once enough runs have exited.
//
// On default settings the shares are DERIVED (pool ÷ sessions.max), so four
// sessions reserve the whole derived memory pool: raising sessions.max alone
// moves the refusal from the session cap to memory, and the start is admitted
// once the memory pool is raised too. Each raise is retried at once, with no
// restart.
func TestPool_LiveLimitChanges(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	phases := append([]int64{p1}, addPhases(t, db, taskID, p1, 5)...)
	r := newGatedRunner()
	s := newTestService(db, r, &stubWt{})
	s.Go = nil
	seqUUIDs(s)
	res := wirePool(t, s, db)

	uuids := startInFlight(t, s, r, phases[:4]...)
	_, err := s.Start(phases[4], "", "")
	asNoSlot(t, err, runcore.ResourceSessions)

	// Raise the session cap: the session check now passes, and the retry is
	// refused on the next short resource — the derived memory pool four
	// sessions already fill.
	if err := res.Set(poolcfg.KeySessionsMax, "5", poolcfg.OriginAPI); err != nil {
		t.Fatalf("raise sessions.max: %v", err)
	}
	_, err = s.Start(phases[4], "", "")
	if ns := asNoSlot(t, err, runcore.ResourceMemory); ns.Free != 0 || ns.Limit != poolMachine.RAMMB*3/4 {
		t.Errorf("refusal = %+v, want the full %d MB memory pool", ns, poolMachine.RAMMB*3/4)
	}
	// Raise the memory pool to the machine's RAM: the very next attempt is
	// admitted.
	if err := res.Set(poolcfg.KeyPoolMemMB, fmt.Sprint(poolMachine.RAMMB), poolcfg.OriginAPI); err != nil {
		t.Fatalf("raise pool.mem_mb: %v", err)
	}
	uuids = append(uuids, startInFlight(t, s, r, phases[4])...)

	// Lower below the five held: nothing is cancelled or evicted…
	if err := res.Set(poolcfg.KeySessionsMax, "3", poolcfg.OriginAPI); err != nil {
		t.Fatalf("lower sessions.max: %v", err)
	}
	time.Sleep(50 * time.Millisecond) // room for a wrongly-sent cancel to land
	if r.anyCancelled() {
		t.Error("lowering the limit cancelled a running session")
	}
	for _, id := range phases[:5] {
		if !s.InFlight(id) {
			t.Errorf("phase %d lost its slot when the limit was lowered", id)
		}
	}
	// …new starts are refused while the pool is over-subscribed…
	_, err = s.Start(phases[5], "", "")
	if ns := asNoSlot(t, err, runcore.ResourceSessions); ns.Limit != 3 || ns.Reserved != 5 || ns.Free != 0 {
		t.Errorf("refusal = %+v, want 5 reserved against a limit of 3, 0 free", ns)
	}
	// …and admitted again once enough runs exit: two exits leave three, still
	// full; the third leaves two, which fits.
	releaseAll(t, s, r, phases[:2], uuids[:2])
	_, err = s.Start(phases[5], "", "")
	asNoSlot(t, err, runcore.ResourceSessions)
	releaseAll(t, s, r, phases[2:3], uuids[2:3])
	uuids = append(uuids, startInFlight(t, s, r, phases[5])...)

	releaseAll(t, s, r, phases[3:6], uuids[3:6])
	assertPoolEmpty(t, s.Slots, db)
}
