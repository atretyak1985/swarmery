package phaserun

// SC-8: a failed test-first check that runs a suite is re-run once at the same
// branch tip before anyone is asked. One flaky failure used to open a decision
// that the next run of the same check would have closed. These tests drive the
// check through the missing-verdict sweep (AdmitTDDRecheck → tddFollowUp) with
// the stub checker, and count how many times the check ran.

import (
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

// greenFailAt is a fixable `green` failure judged at tip.
func greenFailAt(tip string) tddcheck.Verdict {
	v := fixableGreen()
	v.Commit = tip
	return v
}

// passAt is a passing verdict, what a flaky suite answers on its second run.
func passAt() tddcheck.Verdict { return tddcheck.Passed() }

func TestTDDRerunOnce(t *testing.T) {
	// SC-8: fail at tip X, pass at tip X — the re-run closes the matter on its
	// own: no decision, no executor fix round, the check ran twice.
	t.Run("flaky", func(t *testing.T) {
		s, db, taskID, p1, runner, stub := sweepFixture(t, greenFailAt("tipX"))
		stub.onCheck = func() {
			if len(stub.reqs) >= 2 {
				stub.verdict = passAt()
			}
		}
		if _, err := s.TDDSweep(time.Now()); err != nil {
			t.Fatalf("TDDSweep: %v", err)
		}
		if n := len(stub.reqs); n != 2 {
			t.Fatalf("checks = %d, want 2 (the failure and its one re-run)", n)
		}
		if ds := tddDecisions(t, db, taskID); len(ds) != 0 {
			t.Fatalf("decisions = %+v, want none — the re-run passed", ds)
		}
		if n := runner.specCount(); n != 0 {
			t.Fatalf("executor runs = %d, want 0 — the re-run comes before any fix round", n)
		}
		if v := tddVerdictOf(t, db, p1); v != tddcheck.VerdictPass {
			t.Fatalf("tdd_verdict = %q, want pass stamped by the re-run", v)
		}
	})

	// SC-8: two failures at the same tip — exactly one re-run, then the
	// operator. The rounds are spent, so the second failure hands over.
	t.Run("twice", func(t *testing.T) {
		s, db, taskID, p1, runner, stub := sweepFixture(t, greenFailAt("tipX"))
		mustExec(t, db, `UPDATE epic_phases SET tdd_fix_round = ? WHERE id = ?`, maxAutoTDDRounds, p1)
		if _, err := s.TDDSweep(time.Now()); err != nil {
			t.Fatalf("TDDSweep: %v", err)
		}
		if n := len(stub.reqs); n != 2 {
			t.Fatalf("checks = %d, want 2 (not 3) — one re-run per tip", n)
		}
		ds := tddDecisions(t, db, taskID)
		if len(ds) != 1 {
			t.Fatalf("decisions = %+v, want exactly one", ds)
		}
		if !strings.Contains(ds[0].Question, "1 automatic re-check") {
			t.Errorf("question = %q, want it to say the check was re-run once", ds[0].Question)
		}
		if n := runner.specCount(); n != 0 {
			t.Errorf("executor runs = %d, want 0", n)
		}
	})

	// SC-8: a merged phase — today's incident — gets the re-run too, before the
	// hand-over that a landed phase goes straight to otherwise.
	t.Run("merged", func(t *testing.T) {
		s, db, taskID, p1, runner, stub := sweepFixture(t, greenFailAt("tipX"))
		mustExec(t, db, `UPDATE epic_phases SET landing_state='merged' WHERE id=?`, p1)
		decisionsAtRerun := -1
		stub.onCheck = func() {
			if len(stub.reqs) == 2 {
				decisionsAtRerun = len(tddDecisions(t, db, taskID))
			}
		}
		if _, err := s.TDDSweep(time.Now()); err != nil {
			t.Fatalf("TDDSweep: %v", err)
		}
		if n := len(stub.reqs); n != 2 {
			t.Fatalf("checks = %d, want 2 — the first failure re-runs instead of handing over", n)
		}
		if decisionsAtRerun != 0 {
			t.Fatalf("decisions open when the re-run started = %d, want 0", decisionsAtRerun)
		}
		if ds := tddDecisions(t, db, taskID); len(ds) != 1 {
			t.Fatalf("decisions = %+v, want one after the re-run failed too", ds)
		}
		if n := runner.specCount(); n != 0 {
			t.Fatalf("executor runs = %d, want 0 — no fix round on a merged phase", n)
		}
	})

	// SC-8: a history failure is read from git and reruns to the same answer —
	// its decision opens at once.
	t.Run("history", func(t *testing.T) {
		s, db, taskID, _, runner, stub := sweepFixture(t, historyTestsOnly())
		if _, err := s.TDDSweep(time.Now()); err != nil {
			t.Fatalf("TDDSweep: %v", err)
		}
		if n := len(stub.reqs); n != 1 {
			t.Fatalf("checks = %d, want 1 — a history failure is not re-run", n)
		}
		ds := tddDecisions(t, db, taskID)
		if len(ds) != 1 {
			t.Fatalf("decisions = %+v, want one opened at once", ds)
		}
		if strings.Contains(ds[0].Question, "automatic re-check") {
			t.Errorf("question = %q claims an automatic re-check that never ran", ds[0].Question)
		}
		if n := runner.specCount(); n != 0 {
			t.Errorf("executor runs = %d, want 0", n)
		}
	})

	// SC-8: the bound is per tip, not per phase — a failure at a new tip Y
	// after a re-run at tip X earns its own re-run.
	t.Run("newtip", func(t *testing.T) {
		s, db, taskID, p1, runner, stub := sweepFixture(t, greenFailAt("tipX"))
		stub.onCheck = func() {
			switch len(stub.reqs) {
			case 2, 4:
				stub.verdict = passAt()
			case 3:
				stub.verdict = greenFailAt("tipY")
			}
		}
		if _, err := s.TDDSweep(time.Now()); err != nil {
			t.Fatalf("TDDSweep (tip X): %v", err)
		}
		if n := len(stub.reqs); n != 2 {
			t.Fatalf("checks at tip X = %d, want 2", n)
		}
		// The phase is left without a verdict again, as a later run on a new
		// tip leaves it, and the sweep picks it up.
		makeSweepable(t, db, p1)
		if _, err := s.TDDSweep(time.Now()); err != nil {
			t.Fatalf("TDDSweep (tip Y): %v", err)
		}
		if n := len(stub.reqs); n != 4 {
			t.Fatalf("checks = %d, want 4 — tip Y earns its own re-run", n)
		}
		if ds := tddDecisions(t, db, taskID); len(ds) != 0 {
			t.Fatalf("decisions = %+v, want none — both re-runs passed", ds)
		}
		if n := runner.specCount(); n != 0 {
			t.Fatalf("executor runs = %d, want 0", n)
		}
	})
}
