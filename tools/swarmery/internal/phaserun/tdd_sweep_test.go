package phaserun

// The missing-verdict sweep (phase 16): a `**TDD:** on` phase whose run is over
// and whose executor work is finished never sits on "carries no verdict" — the
// daemon finds it and runs the check itself. These tests pin what the sweep
// selects, what it leaves alone, that it starts at most one check per tick,
// that a refusal is logged once, and that a check it starts on a merged phase
// hands over instead of starting a fix round.

import (
	"bytes"
	"database/sql"
	"fmt"
	"log"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

// sweepDoc is a TDD-on phase doc whose executor work is finished: every
// executable criterion ticked, a [LAND] one still open (not the executor's).
const sweepDoc = "# Phase 1 — Schema\nStatus: In progress\n**Verify:** off\n**TDD:** on\n\n## Acceptance Criteria\n\n- [x] a\n- [x] b\n- [ ] [LAND] phase PR merged into main\n"

// sweepFixture is tddFixture with phase 1 left exactly as an interrupted check
// leaves it: run done on its run branch, TDD on, no verdict, every executable
// criterion ticked. The worktree manager and git resolve the existing branch.
func sweepFixture(t *testing.T, v tddcheck.Verdict) (s *Service, db *sql.DB, taskID, p1 int64, runner *stubRunner, stub *stubTDD) {
	t.Helper()
	s, db, taskID, p1, runner, _, stub = tddFixture(t, v)
	makeSweepable(t, db, p1)
	s.Wt = &existingStubWt{stubWt: s.Wt.(*stubWt)}
	s.Git = &stubGit{head: stubBranchTip}
	return s, db, taskID, p1, runner, stub
}

// makeSweepable stamps phase id as a finished TDD-on run with no verdict.
func makeSweepable(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	mustWriteDoc(t, phaseDocPath(t, db, id), sweepDoc)
	mustExec(t, db, `UPDATE epic_phases SET run_state='done', run_branch=?, run_start_point='start-sha',
		tdd_mode='on', tdd_verdict='', checkboxes_total=3, checkboxes_done=2, criteria_land_open=1 WHERE id=?`,
		fmt.Sprintf("swarm/phase-%d", id), id)
}

func tddVerdictOf(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	var v string
	if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id = ?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

func TestTDDSweep_SelectsAFinishedPhaseWithNoVerdict(t *testing.T) {
	s, db, _, p1, runner, stub := sweepFixture(t, tddcheck.Passed())

	started, err := s.TDDSweep(time.Now())
	if err != nil {
		t.Fatalf("TDDSweep: %v", err)
	}
	if !slices.Equal(started, []int64{p1}) {
		t.Fatalf("started = %v, want [%d]", started, p1)
	}
	if n := len(stub.reqs); n != 1 {
		t.Fatalf("checks = %d, want 1", n)
	}
	if got := stub.reqs[0].Head; got != fmt.Sprintf("swarm/phase-%d", p1) {
		t.Errorf("check head = %q, want the phase's run branch", got)
	}
	if v := tddVerdictOf(t, db, p1); v != tddcheck.VerdictPass {
		t.Fatalf("tdd_verdict = %q, want the check's pass stamped", v)
	}
	if n := runner.specCount(); n != 0 {
		t.Errorf("executor runs = %d, want 0 — the sweep starts no session", n)
	}
	if s.Slots.IsActive(s.slotKey(p1)) {
		t.Error("the run slot is still held after the sweep's check")
	}

	// A stamped verdict takes the phase out of the selection: the next tick does nothing.
	started, err = s.TDDSweep(time.Now())
	if err != nil {
		t.Fatalf("TDDSweep (second tick): %v", err)
	}
	if len(started) != 0 || len(stub.reqs) != 1 {
		t.Fatalf("second tick started %v (checks %d), want nothing — the phase has a verdict", started, len(stub.reqs))
	}
}

// The daemon leaves the Go seam nil (nil ⇒ a real `go`). The sweep must spawn
// through it like every other path: calling the nil field directly panicked the
// daemon on its boot pass and launchd's restarts hit the same panic forever.
func TestTDDSweep_NilGoSeamSpawnsARealGoroutine(t *testing.T) {
	s, db, _, p1, _, _ := sweepFixture(t, tddcheck.Passed())
	s.Go = nil

	started, err := s.TDDSweep(time.Now())
	if err != nil {
		t.Fatalf("TDDSweep: %v", err)
	}
	if !slices.Equal(started, []int64{p1}) {
		t.Fatalf("started = %v, want [%d]", started, p1)
	}
	deadline := time.Now().Add(10 * time.Second)
	for tddVerdictOf(t, db, p1) != tddcheck.VerdictPass {
		if time.Now().After(deadline) {
			t.Fatal("the check spawned on a real goroutine never stamped its verdict")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTDDSweep_LeavesAlone(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, s *Service, db *sql.DB, taskID, p1 int64) (cleanup func())
	}{
		{"tdd off with an empty verdict", func(t *testing.T, s *Service, db *sql.DB, _, p1 int64) func() {
			mustWriteDoc(t, phaseDocPath(t, db, p1), strings.Replace(sweepDoc, "**TDD:** on", "**TDD:** off", 1))
			setTDDMode(t, db, p1, TDDOff)
			return nil
		}},
		{"verdict present", func(t *testing.T, s *Service, db *sql.DB, _, p1 int64) func() {
			mustExec(t, db, `UPDATE epic_phases SET tdd_verdict='error' WHERE id=?`, p1)
			return nil
		}},
		{"run state running", func(t *testing.T, s *Service, db *sql.DB, _, p1 int64) func() {
			mustExec(t, db, `UPDATE epic_phases SET run_state='running' WHERE id=?`, p1)
			return nil
		}},
		{"run slot held", func(t *testing.T, s *Service, db *sql.DB, _, p1 int64) func() {
			_, abort, err := s.AdmitTDDRecheck(p1)
			if err != nil {
				t.Fatalf("AdmitTDDRecheck (to hold the slot): %v", err)
			}
			return abort
		}},
		{"no run branch", func(t *testing.T, s *Service, db *sql.DB, _, p1 int64) func() {
			mustExec(t, db, `UPDATE epic_phases SET run_branch='' WHERE id=?`, p1)
			return nil
		}},
		{"open decision", func(t *testing.T, s *Service, db *sql.DB, taskID, p1 int64) func() {
			mustExec(t, db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status, phase_id, created_at)
				VALUES (?, 'D-1', 1, 'stop', 'which way?', 'undecided', ?, '2026-12-10T00:00:00Z')`, taskID, p1)
			return nil
		}},
		{"plan run active", func(t *testing.T, s *Service, db *sql.DB, taskID, _ int64) func() {
			mustExec(t, db, `INSERT INTO plan_runs (workspace_task_id, run_state) VALUES (?, 'running')`, taskID)
			return nil
		}},
		{"an executable criterion unticked", func(t *testing.T, s *Service, db *sql.DB, _, p1 int64) func() {
			mustWriteDoc(t, phaseDocPath(t, db, p1), strings.Replace(sweepDoc, "- [x] b", "- [ ] b", 1))
			return nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, db, taskID, p1, _, stub := sweepFixture(t, tddcheck.Passed())
			if cleanup := tc.setup(t, s, db, taskID, p1); cleanup != nil {
				defer cleanup()
			}
			started, err := s.TDDSweep(time.Now())
			if err != nil {
				t.Fatalf("TDDSweep: %v", err)
			}
			if len(started) != 0 {
				t.Fatalf("started = %v, want nothing", started)
			}
			if n := len(stub.reqs); n != 0 {
				t.Fatalf("checks = %d, want 0", n)
			}
		})
	}
}

// At most one admitted check per tick, so a backlog does not hold the daemon's
// one test slot for an hour; the next tick takes the next phase.
func TestTDDSweep_OneCheckPerTick(t *testing.T) {
	s, db, _, p1, _, stub := sweepFixture(t, tddcheck.Passed())
	var p2 int64
	if err := db.QueryRow(`SELECT id FROM epic_phases WHERE id <> ? ORDER BY id LIMIT 1`, p1).Scan(&p2); err != nil {
		t.Fatal(err)
	}
	makeSweepable(t, db, p2)

	first, err := s.TDDSweep(time.Now())
	if err != nil {
		t.Fatalf("TDDSweep: %v", err)
	}
	if len(first) != 1 || len(stub.reqs) != 1 {
		t.Fatalf("first tick started %v (checks %d), want exactly one", first, len(stub.reqs))
	}
	second, err := s.TDDSweep(time.Now())
	if err != nil {
		t.Fatalf("TDDSweep: %v", err)
	}
	if len(second) != 1 || second[0] == first[0] || len(stub.reqs) != 2 {
		t.Fatalf("second tick started %v after %v (checks %d), want the other phase", second, first, len(stub.reqs))
	}
	for _, id := range []int64{p1, p2} {
		if v := tddVerdictOf(t, db, id); v != tddcheck.VerdictPass {
			t.Errorf("phase %d tdd_verdict = %q, want pass", id, v)
		}
	}
}

// A refusal is logged once per phase and refusal code, not every ten minutes.
func TestTDDSweep_RefusalLoggedOnce(t *testing.T) {
	s, db, _, p1, _, stub := sweepFixture(t, tddcheck.Passed())
	// A hand-made branch name: AdmitTDDRecheck refuses no-run-branch.
	mustExec(t, db, `UPDATE epic_phases SET run_branch='feature/by-hand' WHERE id=?`, p1)
	buf := captureLog(t)

	for tick := 0; tick < 2; tick++ {
		started, err := s.TDDSweep(time.Now())
		if err != nil {
			t.Fatalf("TDDSweep tick %d: %v", tick, err)
		}
		if len(started) != 0 {
			t.Fatalf("tick %d started %v, want nothing — the phase is refused", tick, started)
		}
	}
	if n := len(stub.reqs); n != 0 {
		t.Fatalf("checks = %d, want 0", n)
	}
	needle := fmt.Sprintf("tdd sweep: phase=%d not checked (%s)", p1, ReverifyCodeNoRunBranch)
	if n := strings.Count(buf.String(), needle); n != 1 {
		t.Fatalf("refusal logged %d times, want once (%q)\nlog:\n%s", n, needle, buf.String())
	}
}

// A sweep-started check that fails on a merged phase opens the test-first
// decision and starts no fix round: new commits on a merged branch land nowhere.
func TestTDDSweep_MergedFailHandsOverWithoutAFixRound(t *testing.T) {
	s, db, taskID, p1, runner, stub := sweepFixture(t, fixableGreen())
	mustExec(t, db, `UPDATE epic_phases SET landing_state='merged' WHERE id=?`, p1)

	started, err := s.TDDSweep(time.Now())
	if err != nil {
		t.Fatalf("TDDSweep: %v", err)
	}
	// Twice: the first failure at the tip is re-checked once before the
	// hand-over (SC-8, tdd_rerun_test.go).
	if !slices.Equal(started, []int64{p1}) || len(stub.reqs) != 2 {
		t.Fatalf("started = %v (checks %d), want the merged phase checked and re-checked once", started, len(stub.reqs))
	}
	if v := tddVerdictOf(t, db, p1); v != tddcheck.VerdictFail {
		t.Fatalf("tdd_verdict = %q, want fail stamped", v)
	}
	if n := runner.specCount(); n != 0 {
		t.Fatalf("executor runs = %d, want 0 — no fix round on a merged phase", n)
	}
	ds := tddDecisions(t, db, taskID)
	if len(ds) != 1 || ds[0].Status != store.DecisionUndecided {
		t.Fatalf("decisions = %+v, want one open test-first decision", ds)
	}
}

// The same fixable fail on a phase that has NOT landed still gets its automatic
// fix round — the merged guard is narrow.
func TestTDDSweep_UnmergedFixableFailStillGetsAFixRound(t *testing.T) {
	s, db, _, p1, runner, _ := sweepFixture(t, fixableGreen())
	if _, err := s.TDDSweep(time.Now()); err != nil {
		t.Fatalf("TDDSweep: %v", err)
	}
	if got := tddFixRound(t, db, p1); got == 0 {
		t.Fatalf("tdd_fix_round = %d, want it advanced — an unmerged fixable fail earns a round", got)
	}
	if n := runner.specCount(); n == 0 {
		t.Fatal("executor runs = 0, want the fix round started")
	}
}
