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
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// The resource pool, wired the way the daemon wires it (shared-resource-pool
// plan, Phase 7): limits and requests come from a live poolcfg resolver, every
// grant is written to the ledger, and a phase run reserves the phase profile.

// poolMachine is the Dec 1 machine: 16 CPUs, 48 GB.
var poolMachine = poolcfg.Machine{NumCPU: 16, RAMMB: 48 << 10}

// pooled gives s a ledgered pool sized by a resolver on poolMachine under env
// (nothing else in the environment is read) and returns the resolver.
func pooled(t *testing.T, db *sql.DB, s *Service, env map[string]string) *poolcfg.Resolver {
	t.Helper()
	res, err := poolcfg.New(db, poolMachine, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	slots := runcore.NewSlots(1) // the resolver's limits replace this cap
	slots.SetLedger(runcore.NewLedger(db))
	s.Slots = slots
	s.Requests = res.Attach(slots)
	return res
}

// ledgerRows counts key's ledger rows: all of them, and those still open.
func ledgerRows(t *testing.T, db *sql.DB, key string) (total, open int) {
	t.Helper()
	if err := db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(released_at IS NULL), 0) FROM session_reservations WHERE slot_key=?`,
		key).Scan(&total, &open); err != nil {
		t.Fatal(err)
	}
	return total, open
}

// assertReleased: nothing is reserved any more and key's ledger row was
// written and closed.
func assertReleased(t *testing.T, s *Service, db *sql.DB, key string) {
	t.Helper()
	u := s.Slots.Usage()
	if u.Sessions != 0 || u.Workers != 0 || u.MemMB != 0 || len(u.Holders) != 0 {
		t.Errorf("pool still reserved after the exit: sessions %d workers %d mem %d holders %+v", u.Sessions, u.Workers, u.MemMB, u.Holders)
	}
	if total, open := ledgerRows(t, db, key); total == 0 || open != 0 {
		t.Errorf("ledger rows for %s: %d written, %d open — want the admission written and closed", key, total, open)
	}
}

// poolWait polls cond for up to 10s (runs here are real goroutines under -race).
func poolWait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// landedGrant is what the landed test-worker-budget code gives every session
// on poolMachine with an empty environment and the default cap of 4.
func landedGrant(t *testing.T) runcore.SessionBudget {
	t.Helper()
	b := runcore.ResolveSessionBudget(func(string) string { return "" }, poolMachine.NumCPU, runcore.DefaultMaxRuns, poolMachine.RAMMB)
	if b.Workers != 3 || b.MemMB != 9216 || b.Timeout != 30*time.Minute {
		t.Fatalf("landed budget on the fixture moved: %+v", b)
	}
	return b
}

// A phase run reserves the phase profile and its spawn carries exactly the
// grant the pool holds under its key.
func TestPool_PhaseRunReservesPhaseKindAndGrantReachesSpec(t *testing.T) {
	db, _, p1, _ := fixture(t)
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{})
	pooled(t, db, s, nil)
	key := s.slotKey(p1)
	var held runcore.Grant
	r.runFn = func(spec RunSpec) (*Run, error) {
		held, _ = s.Slots.GrantOf(key)
		tickEveryPhaseDoc(db)
		return &Run{SessionUUID: spec.SessionUUID}, nil
	}
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	spec := r.firstSpec()
	if spec.Grant == nil {
		t.Fatal("the spawn carries no grant")
	}
	if !reflect.DeepEqual(*spec.Grant, held) {
		t.Errorf("spec grant %+v != GrantOf(%s) %+v", *spec.Grant, key, held)
	}
	b := landedGrant(t)
	if held.Kind != runcore.KindPhase || held.Source != "profile:phase" || held.UUID != spec.SessionUUID ||
		held.BudgetWorkers != b.Workers || held.BudgetMemMB != b.MemMB || held.CmdTimeout != b.Timeout || held.LedgerID == 0 {
		t.Errorf("grant %+v, want kind phase from profile:phase with the landed budget, recorded", held)
	}
	assertReleased(t, s, db, key)
}

// The five exit paths each give the reservation back and close its row.
func TestPool_PhaseRunReleasesOnEveryExitPath(t *testing.T) {
	cases := []struct {
		name  string
		setup func(db *sql.DB, r *stubRunner, wt *stubWt)
		async bool // a Stop needs the run in flight
		start bool // Start is expected to succeed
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
			db, _, p1, _ := fixture(t)
			r, wt := &stubRunner{}, &stubWt{}
			c.setup(db, r, wt)
			s := newTestService(db, r, wt)
			pooled(t, db, s, nil)
			key := s.slotKey(p1)
			if c.async {
				s.Go = nil
			}
			_, err := s.Start(p1, "", "")
			if (err == nil) != c.start {
				t.Fatalf("Start err = %v, want success %v", err, c.start)
			}
			if c.async {
				poolWait(t, "the run in flight", func() bool { return r.specCount() == 1 })
				if g, ok := s.Slots.GrantOf(key); !ok || g.Kind != runcore.KindPhase {
					t.Fatalf("in flight: grant %+v held %v", g, ok)
				}
				if !s.Cancel(p1) {
					t.Fatal("Cancel found no run")
				}
				poolWait(t, "the slot released", func() bool { return !s.Slots.IsActive(key) })
			}
			assertReleased(t, s, db, key)
		})
	}
}

// A re-verification reserves the verify profile for as long as it grades.
func TestPool_ReverifyReservesVerifyKind(t *testing.T) {
	db, _, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	s, _, _ := newReverifyService(t, db)
	pooled(t, db, s, nil)
	key := s.slotKey(p1)
	pv := &grantProbe{slots: s.Slots, key: key}
	s.Verify = pv
	start, err := s.AdmitReverify(p1)
	if err != nil {
		t.Fatalf("AdmitReverify: %v", err)
	}
	start()
	if !pv.called || !pv.held || pv.grant.Kind != runcore.KindVerify || pv.grant.Source != "profile:verify" {
		t.Errorf("while grading: called %v held %v grant %+v, want the verify profile held", pv.called, pv.held, pv.grant)
	}
	assertReleased(t, s, db, key)
}

// grantProbe is a PhaseVerifier that records the grant held under key while
// it grades.
type grantProbe struct {
	slots        *runcore.Slots
	key          string
	called, held bool
	grant        runcore.Grant
}

func (p *grantProbe) VerifyPhase(context.Context, runcore.PhaseVerifyRequest) error {
	p.called = true
	p.grant, p.held = p.slots.GrantOf(p.key)
	return nil
}

// ── scenarios across the pool ──

// addPhases adds n phases without dependencies to taskID's plan and returns
// their ids.
func addPhases(t *testing.T, db *sql.DB, taskID int64, n int) []int64 {
	t.Helper()
	dir := t.TempDir()
	ids := make([]int64, 0, n)
	for i := range n {
		doc := filepath.Join(dir, fmt.Sprintf("phase-%d-extra.md", 10+i))
		if err := os.WriteFile(doc, []byte(fmt.Sprintf("# Phase %d — Extra\n\n- [ ] a\n", 10+i)), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := db.Exec(`INSERT INTO epic_phases
			(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done)
			VALUES (?, ?, ?, ?, '[]', 1, 0)`, taskID, 10+i, fmt.Sprintf("Phase %d — Extra", 10+i), doc)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		ids = append(ids, id)
	}
	return ids
}

// heldRuns is a runner whose every run blocks until it is let go one by one
// (or Cancel()ed), then exits 0 having ticked its doc. It counts how many runs
// ended by cancellation, so a test can prove nothing was cancelled.
type heldRuns struct {
	db        *sql.DB
	mu        sync.Mutex
	specs     []RunSpec
	gates     map[string]chan struct{}
	cancelled int
}

func newHeldRuns(db *sql.DB) *heldRuns {
	return &heldRuns{db: db, gates: map[string]chan struct{}{}}
}

func (h *heldRuns) Start(ctx context.Context, spec RunSpec) (*Run, error) {
	h.mu.Lock()
	h.specs = append(h.specs, spec)
	gate, ok := h.gates[spec.SessionUUID]
	if !ok {
		gate = make(chan struct{})
		h.gates[spec.SessionUUID] = gate
	}
	h.mu.Unlock()
	select {
	case <-gate:
	case <-ctx.Done():
		h.mu.Lock()
		h.cancelled++
		h.mu.Unlock()
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: -1}, nil
	}
	tickEveryPhaseDoc(h.db)
	return &Run{SessionUUID: spec.SessionUUID}, nil
}

func (h *heldRuns) count() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.specs) }

func (h *heldRuns) spec(i int) RunSpec { h.mu.Lock(); defer h.mu.Unlock(); return h.specs[i] }

func (h *heldRuns) release(uuid string) {
	h.mu.Lock()
	gate, ok := h.gates[uuid]
	if !ok {
		gate = make(chan struct{})
		h.gates[uuid] = gate
	}
	h.mu.Unlock()
	close(gate)
}

func (h *heldRuns) cancels() int { h.mu.Lock(); defer h.mu.Unlock(); return h.cancelled }

// heldService is a phaserun service whose runs stay in flight (real
// goroutines, held runner) with a distinct uuid per run.
func heldService(t *testing.T, db *sql.DB, env map[string]string) (*Service, *heldRuns, *poolcfg.Resolver) {
	t.Helper()
	h := newHeldRuns(db)
	s := newTestService(db, h, &stubWt{})
	s.Go = nil
	var (
		mu sync.Mutex
		n  int
	)
	s.UUID = func() string { mu.Lock(); defer mu.Unlock(); n++; return fmt.Sprintf("uuid-%d", n) }
	res := pooled(t, db, s, env)
	return s, h, res
}

// startHeld starts phase id and waits until its run is in flight.
func startHeld(t *testing.T, s *Service, h *heldRuns, id int64) string {
	t.Helper()
	before := h.count()
	uuid, err := s.Start(id, "", "")
	if err != nil {
		t.Fatalf("Start(%d): %v", id, err)
	}
	poolWait(t, fmt.Sprintf("phase %d in flight", id), func() bool { return h.count() > before })
	return uuid
}

// asNoSlot asserts err is a pool refusal on resource and returns it.
func asNoSlot(t *testing.T, err error, resource string) *runcore.NoSlotError {
	t.Helper()
	var ns *runcore.NoSlotError
	if !errors.As(err, &ns) {
		t.Fatalf("err = %v, want a *runcore.NoSlotError", err)
	}
	if ns.Resource != resource {
		t.Fatalf("refused on %q (%v), want %q", ns.Resource, err, resource)
	}
	return ns
}

// Compatibility (SC-24): no stored settings and an empty environment admit four
// runs and refuse the fifth on sessions — today's SWARMERY_MAX_RUNS behaviour —
// and every run's grant carries the landed test-worker-budget numbers.
func TestPool_CompatibilityDefaultAdmitsFourRefusesFifth(t *testing.T) {
	db, taskID, _, _ := fixture(t)
	ids := addPhases(t, db, taskID, 5)
	s, h, _ := heldService(t, db, nil)
	b := landedGrant(t)
	for _, id := range ids[:4] {
		startHeld(t, s, h, id)
	}
	_, err := s.Start(ids[4], "", "")
	ns := asNoSlot(t, err, runcore.ResourceSessions)
	if ns.Limit != 4 || ns.Reserved != 4 || ns.Free != 0 || ns.Requested != 1 || len(ns.Holders) != 4 {
		t.Errorf("refusal %+v, want 4/4 reserved, 0 free, 1 requested, four holders", ns)
	}
	for i := range 4 {
		g := h.spec(i).Grant
		if g == nil || g.BudgetWorkers != b.Workers || g.BudgetMemMB != b.MemMB || g.CmdTimeout != b.Timeout ||
			g.Share != (runcore.Share{Workers: b.Workers, MemMB: b.MemMB}) {
			t.Errorf("run %d grant %+v, want the landed %d workers / %d MB / %s", i+1, g, b.Workers, b.MemMB, b.Timeout)
		}
		t.Logf("compat row %d: kind=%s share=%dw/%dMB budget=%dw/%dMB timeout=%s source=%s",
			i+1, g.Kind, g.Share.Workers, g.Share.MemMB, g.BudgetWorkers, g.BudgetMemMB, g.CmdTimeout, g.Source)
	}
	for i := range 4 {
		h.release(h.spec(i).SessionUUID)
	}
	poolWait(t, "every run released", func() bool { return s.Slots.Count() == 0 })
}

// The Dec 1 scenario (SC-26): with the recommended preset applied, one
// orchestrator and three phase runs hold reservations and a fourth phase run is
// admitted; with nothing stored the same start is refused on sessions.
func TestPool_Dec1ScenarioPresetAdmitsAFourthPhaseRun(t *testing.T) {
	for _, preset := range []bool{true, false} {
		t.Run(fmt.Sprintf("preset=%v", preset), func(t *testing.T) {
			db, taskID, _, _ := fixture(t)
			ids := addPhases(t, db, taskID, 4)
			s, h, res := heldService(t, db, nil)
			if preset {
				if err := res.ApplyRecommended(); err != nil {
					t.Fatal(err)
				}
			}
			// The orchestrating plan controller, admitted as planrun admits it.
			_, releaseOrch, err := s.Slots.Reserve(s.Slots.RequestFor(s.Requests, runcore.KindOrchestrator, runcore.SlotKey("planrun", 900), "u-orch", nil))
			if err != nil {
				t.Fatalf("orchestrator admission: %v", err)
			}
			defer releaseOrch()
			for _, id := range ids[:3] {
				startHeld(t, s, h, id)
			}
			_, err = s.Start(ids[3], "", "")
			if preset {
				if err != nil {
					t.Fatalf("fourth phase run refused with the preset applied: %v", err)
				}
				poolWait(t, "the fourth phase run in flight", func() bool { return h.count() == 4 })
				u := s.Slots.Usage()
				if u.Sessions != 5 || u.Workers != 12 || u.MemMB != 1024+4*8960 {
					t.Errorf("usage %d sessions / %d workers / %d MB, want 5 / 12 / %d", u.Sessions, u.Workers, u.MemMB, 1024+4*8960)
				}
			} else {
				asNoSlot(t, err, runcore.ResourceSessions)
			}
			for i := range h.count() {
				h.release(h.spec(i).SessionUUID)
			}
			poolWait(t, "phase runs released", func() bool { return s.Slots.CountEngine(Engine) == 0 })
		})
	}
}

// Live changes through the resolver (SC-15): a raised cap lets the retried start
// in; a cap lowered below what is held cancels nothing, refuses new starts, and
// admits again once enough runs have exited.
func TestPool_LiveLimitChanges(t *testing.T) {
	db, taskID, _, _ := fixture(t)
	ids := addPhases(t, db, taskID, 6)
	s, h, res := heldService(t, db, nil)
	for _, id := range ids[:4] {
		startHeld(t, s, h, id)
	}
	if _, err := s.Start(ids[4], "", ""); err == nil {
		t.Fatal("fifth start admitted under the default cap of 4")
	}
	// Raise the cap alone: a session is free now, but with nothing stored the
	// memory pool is derived (A-3) and the four held runs reserve all of it, so
	// the retry is refused on memory — the next short resource, named.
	if err := res.Set(poolcfg.KeySessionsMax, "5", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	_, err := s.Start(ids[4], "", "")
	asNoSlot(t, err, runcore.ResourceMemory)
	// Raise the memory pool too: the very same start is admitted on retry.
	if err := res.Set(poolcfg.KeyPoolMemMB, "46080", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	startHeld(t, s, h, ids[4])

	// Lower below the five held: nothing is cancelled, the pool reports the
	// overshoot, and a new start is refused.
	if err := res.Set(poolcfg.KeySessionsMax, "2", poolcfg.OriginAPI); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond) // a cancel, had one run, would land here
	if n := h.cancels(); n != 0 {
		t.Fatalf("%d held runs were cancelled by a lowered limit", n)
	}
	if u := s.Slots.Usage(); u.Sessions != 5 || u.Limits.MaxSessions != 2 {
		t.Fatalf("usage %d/%d, want 5 held over a cap of 2", u.Sessions, u.Limits.MaxSessions)
	}
	_, err = s.Start(ids[5], "", "")
	asNoSlot(t, err, runcore.ResourceSessions)

	// Exits bring the sum under the cap: four of the five leave, one remains.
	for i := range 4 {
		h.release(h.spec(i).SessionUUID)
	}
	poolWait(t, "four runs released", func() bool { return s.Slots.Count() == 1 })
	startHeld(t, s, h, ids[5])
	if n := h.cancels(); n != 0 {
		t.Errorf("%d runs ended by cancellation, want none", n)
	}
	for i := 4; i < h.count(); i++ {
		h.release(h.spec(i).SessionUUID)
	}
	poolWait(t, "every run released", func() bool { return s.Slots.Count() == 0 })
}
