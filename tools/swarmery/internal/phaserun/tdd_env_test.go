package phaserun

import (
	"slices"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

// D-4: the suite runs in the daemon's env minus the daemon's own SWARMERY_*
// settings, with the `tdd` grant's budget applied on top — so the pool's
// `profile.tdd.workers` reaches the suite instead of being bookkeeping only.
func TestTDDStageHandsTheSuiteACleanBudgetedEnv(t *testing.T) {
	t.Setenv("SWARMERY_ROUTE_POLICY", "leak")
	s, db, _, p1, _, _, stub := tddFixture(t, tddcheck.Verdict{Verdict: tddcheck.VerdictPass, Pass: true})
	wirePool(t, s, db)

	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(stub.reqs) == 0 {
		t.Fatal("the checker was never called")
	}
	env := stub.reqs[0].Env
	if env == nil {
		t.Fatal("the request carries no env: the suite would inherit the daemon's own")
	}
	if slices.Contains(env, "SWARMERY_ROUTE_POLICY=leak") {
		t.Error("the daemon's SWARMERY_ROUTE_POLICY reached the suite")
	}
	if !slices.Contains(env, "CI=1") {
		t.Error("CI=1 is missing")
	}
	if !slices.Contains(env, "SWARMERY_TEST_WORKERS=1") {
		t.Errorf("the tdd grant's worker budget (1) is not applied: %v", budgetVars(env))
	}
}

func budgetVars(env []string) []string {
	var out []string
	for _, kv := range env {
		if strings.HasPrefix(kv, "SWARMERY_") || strings.HasPrefix(kv, "GOFLAGS=") {
			out = append(out, kv)
		}
	}
	return out
}

// D-5: a verdict describes the latest run. A plain (re-)run clears whatever an
// earlier run stamped, so a run that then ends short of `done` cannot leave an
// older `pass` standing for work that has since changed.
func TestAPlainRunClearsAStaleTDDVerdict(t *testing.T) {
	s, db, _, p1, runner, _, _ := tddFixture(t, tddcheck.Verdict{Verdict: tddcheck.VerdictPass, Pass: true})
	mustExec(t, db, `UPDATE epic_phases SET tdd_verdict = 'pass', tdd_detail = '{}', tdd_head = 'old' WHERE id = ?`, p1)

	var seen []string
	runner.runFn = func(spec RunSpec) (*Run, error) {
		var v, h string
		if err := db.QueryRow(`SELECT tdd_verdict, tdd_head FROM epic_phases WHERE id = ?`, p1).Scan(&v, &h); err != nil {
			t.Error(err)
		}
		seen = append(seen, v+"|"+h)
		tickEveryPhaseDoc(db)
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(seen) == 0 || seen[0] != "|" {
		t.Fatalf("verdict while the run executes = %q, want it cleared when the run opened", seen)
	}
}
