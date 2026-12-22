package phaserun

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

func TestMaxRunUSD(t *testing.T) {
	for raw, want := range map[string]float64{
		"": DefaultMaxRunUSD, "12.5": 12.5, "0": 0, "off": 0, "-3": DefaultMaxRunUSD, "ten": DefaultMaxRunUSD, "NaN": DefaultMaxRunUSD,
	} {
		t.Setenv(maxUSDEnv, raw)
		if got := maxRunUSD(); got != want {
			t.Errorf("maxRunUSD(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestBudgetExceeded(t *testing.T) {
	cases := []struct {
		name string
		exit int
		out  string
		want bool
	}{
		{"the CLI's budget stop", 1, "some text\nError: Exceeded USD budget (30)\n", true},
		{"a clean exit that quotes it", 0, "Error: Exceeded USD budget (30)", false},
		{"another failure", 1, "Error: Reached max turns (3)", false},
		{"quoted earlier in a run that died of something else", 1, "Error: Exceeded USD budget (30)\nExecution error", false},
	}
	for _, c := range cases {
		if got := budgetExceeded(c.exit, c.out); got != c.want {
			t.Errorf("%s: budgetExceeded = %v, want %v", c.name, got, c.want)
		}
	}
}

func setSessionCost(t *testing.T, s *Service, uuid string, usd float64) {
	t.Helper()
	res, err := s.DB.Exec(`UPDATE turns SET cost_usd = ? WHERE id = (SELECT MAX(t.id) FROM turns t
		JOIN sessions se ON se.id = t.session_id WHERE se.session_uuid = ?)`, usd, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("priced %d turns of %s, want 1", n, uuid)
	}
}

// openBudgetStop asserts p1 is blocked on its budget and returns the decision.
func openBudgetStop(t *testing.T, s *Service, taskID, p1 int64) store.Decision {
	t.Helper()
	if state, _, _, runErr := phaseRow(t, s.DB, p1); state != "blocked" || !isBudgetStop(runErr.String) {
		t.Fatalf("run_state/run_error = %q/%q, want blocked on the budget", state, runErr.String)
	}
	ds, err := store.ListTaskDecisions(s.DB, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v; want one", ds, err)
	}
	if st := StopOf(ds[0]); st == nil || st.Trigger != mdfence.StopTriggerBudget {
		t.Fatalf("stop = %+v, want trigger %s", st, mdfence.StopTriggerBudget)
	}
	return ds[0]
}

// A run its cap ended asks the operator, whatever the cut-off session was
// saying; the autopilot may not answer; the answer continues the branch.
func TestBudgetStopBecomesADecision(t *testing.T) {
	s, r, _, taskID, p1, _ := stopService(t)
	t.Setenv(maxUSDEnv, "7")
	r.runFn = func(spec RunSpec) (*Run, error) {
		seedTranscript(t, s.DB, spec.SessionUUID, "Now I will edit the writer.")
		setSessionCost(t, s, spec.SessionUUID, 7.25)
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 1, BudgetHit: true}, nil
	}
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatal(err)
	}
	if got := r.firstSpec().MaxUSD; got != 7 {
		t.Errorf("first spawn's cap = %v, want 7", got)
	}
	d := openBudgetStop(t, s, taskID, p1)
	if !strings.Contains(d.Question, "$7.00") || !strings.Contains(d.Question, "$7.25") || strings.Contains(d.Question, "edit the writer") {
		t.Errorf("question = %q, want the cap and the spend", d.Question)
	}
	for _, option := range []string{BudgetOptionContinue, mdfence.StopOptionOther} {
		if ok, _ := AutopilotMayAnswer(d, option); ok {
			t.Errorf("the autopilot may answer %q on a budget stop", option)
		}
	}
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, d.DecisionID, GuardAnswer{Option: BudgetOptionContinue}, answerAt(t)); err != nil {
		t.Fatalf("answer: %v", err)
	}
	r.runFn = nil
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("the answered phase does not start: %v", err)
	}
	if got := r.lastSpec().MaxUSD; got != 7 {
		t.Errorf("re-run's cap = %v, want a fresh 7", got)
	}
}

// Continuations share the run's cap: each gets what the session has left, and
// one that could not do anything useful is not spawned.
func TestContinuationGetsWhatIsLeft(t *testing.T) {
	s, r, _, taskID, p1, _ := stopService(t)
	t.Setenv(maxUSDEnv, "10")
	costs := []float64{4, 5.8}
	r.runFn = func(spec RunSpec) (*Run, error) {
		seedTranscript(t, s.DB, spec.SessionUUID, "Part of the work is done.")
		setSessionCost(t, s, spec.SessionUUID, costs[0])
		costs = costs[1:]
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatal(err)
	}
	if len(r.specs) != 2 || r.specs[0].MaxUSD != 10 || r.specs[1].MaxUSD != 6 {
		t.Fatalf("spawns = %d, caps = %v; want 10 then 6 and no third", len(r.specs), func() (c []float64) {
			for _, sp := range r.specs {
				c = append(c, sp.MaxUSD)
			}
			return
		}())
	}
	openBudgetStop(t, s, taskID, p1)
}
