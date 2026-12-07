package phasegate

import (
	"strings"
	"testing"
)

// ticked is a phase whose criteria are all ticked, dispatched and run, with a
// real Completion Report — i.e. one that would be `complete` but for the TDD
// condition under test.
func ticked() Input {
	return Input{
		CriteriaDone:     3,
		CriteriaTotal:    3,
		Ran:              true,
		Dispatched:       true,
		ClosureRequired:  true,
		CompletionReport: "Shipped internal/tddcheck/run.go and its tests; commit abc1234 proves the red commit held tests only.",
	}
}

// The TDD condition: a dispatched `**TDD:** on` phase is held until its verdict
// is pass (or not-applicable, which is what a project with no suites stamps).
// Everything else behaves exactly as it did before the condition existed.
func TestCheckTDDCondition(t *testing.T) {
	for _, tc := range []struct {
		name      string
		mode      string
		verdict   string
		dispatched bool
		wantState string
	}{
		{"off and never checked", TDDOff, "", true, StateComplete},
		{"off with a failing verdict is not held", TDDOff, TDDVerdictFail, true, StateComplete},
		{"empty mode is off", "", "", true, StateComplete},
		{"on and passed", TDDOn, TDDVerdictPass, true, StateComplete},
		{"on with no suites configured", TDDOn, TDDVerdictNotApplicable, true, StateComplete},
		{"on and failed", TDDOn, TDDVerdictFail, true, StateUnverified},
		{"on and never checked", TDDOn, "", true, StateUnverified},
		{"on but never dispatched", TDDOn, "", false, StateComplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := ticked()
			in.TDDMode, in.TDDVerdict, in.Dispatched = tc.mode, tc.verdict, tc.dispatched
			got := Check(in)
			if got.State != tc.wantState {
				t.Fatalf("State = %q (reasons %v), want %q", got.State, got.Reasons, tc.wantState)
			}
			if tc.wantState == StateComplete {
				if len(got.Reasons) != 0 {
					t.Fatalf("a complete phase carries no reasons, got %v", got.Reasons)
				}
				return
			}
			if len(got.Reasons) == 0 {
				t.Fatal("a held phase must say why")
			}
			if !strings.Contains(strings.Join(got.Reasons, "\n"), "test-first") {
				t.Fatalf("reason %q does not name the rule it enforces", got.Reasons)
			}
		})
	}
}

// Unticked criteria still win: the TDD hold must not replace the pre-existing
// incomplete answer, which is about whether the work is there at all.
func TestCheckTDDDoesNotMaskIncomplete(t *testing.T) {
	in := ticked()
	in.CriteriaDone = 1
	in.TDDMode, in.TDDVerdict = TDDOn, TDDVerdictFail
	if got := Check(in); got.State != StateIncomplete {
		t.Fatalf("State = %q, want %q", got.State, StateIncomplete)
	}
}

// One gate, several reasons: a phase that owes both a grade and a TDD verdict
// sees both, rather than fixing one and being refused for the next.
func TestCheckTDDReasonJoinsTheVerifyReason(t *testing.T) {
	in := ticked()
	in.VerifyMode = "normal"
	in.TDDMode, in.TDDVerdict = TDDOn, TDDVerdictFail
	got := Check(in)
	if got.State != StateUnverified {
		t.Fatalf("State = %q, want %q", got.State, StateUnverified)
	}
	if len(got.Reasons) != 2 {
		t.Fatalf("Reasons = %v, want both the verify and the TDD reason", got.Reasons)
	}
}

// A TDD hold holds the DEPENDENTS too, for the same reason a review hold does:
// unproven work is not work the next phase may build on.
func TestDependencySatisfiedHonoursTDD(t *testing.T) {
	in := ticked()
	in.TDDMode, in.TDDVerdict = TDDOn, TDDVerdictFail
	if DependencySatisfied(in) {
		t.Fatal("a failed TDD verdict must not satisfy a dependent")
	}
	in.TDDVerdict = TDDVerdictPass
	if !DependencySatisfied(in) {
		t.Fatal("a passed TDD verdict must satisfy a dependent")
	}
}

// A legacy board task predates the whole mechanism and is never reopened by it.
func TestCheckTDDIgnoresLegacyDone(t *testing.T) {
	in := ticked()
	in.LegacyDone = true
	in.TDDMode, in.TDDVerdict = TDDOn, TDDVerdictFail
	if got := Check(in); got.State != StateComplete {
		t.Fatalf("State = %q, want %q", got.State, StateComplete)
	}
}
