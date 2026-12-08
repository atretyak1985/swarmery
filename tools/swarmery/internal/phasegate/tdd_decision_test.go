package phasegate

import (
	"strings"
	"testing"
)

// The operator's answer to a test-first decision is part of the gate: `accept`
// is the one way a failed verdict stops holding, and an open decision is named
// in the reason so the operator knows which question the phase waits on.
func TestCheckTDDDecision(t *testing.T) {
	for _, tc := range []struct {
		name      string
		verdict   string
		accepted  bool
		open      string
		wantState string
		wantWord  string
	}{
		{"failed, nobody asked yet", TDDVerdictFail, false, "", StateUnverified, "did not pass"},
		{"failed, decision open", TDDVerdictFail, false, "D-7", StateUnverified, "D-7"},
		{"failed, accepted as is", TDDVerdictFail, true, "", StateComplete, ""},
		{"error, accepted as is", TDDVerdictError, true, "", StateComplete, ""},
		// A pass needs no answer, and a decision the pass made moot does not hold.
		{"passed with a stale open decision", TDDVerdictPass, false, "D-7", StateComplete, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := ticked()
			in.TDDMode, in.TDDVerdict = TDDOn, tc.verdict
			in.TDDAccepted, in.TDDDecisionOpen = tc.accepted, tc.open
			got := Check(in)
			if got.State != tc.wantState {
				t.Fatalf("state = %q, want %q (reasons %v)", got.State, tc.wantState, got.Reasons)
			}
			if tc.wantWord != "" && !strings.Contains(strings.Join(got.Reasons, " | "), tc.wantWord) {
				t.Fatalf("reasons = %v, want one naming %q", got.Reasons, tc.wantWord)
			}
		})
	}
}

// An accepted answer on a phase that never opted in changes nothing: the
// fields are read only where the check is owed.
func TestTDDAcceptedIsInertWithoutTheOptIn(t *testing.T) {
	in := ticked()
	in.TDDMode, in.TDDAccepted, in.TDDDecisionOpen = TDDOff, true, "D-2"
	if got := Check(in); got.State != StateComplete {
		t.Fatalf("state = %q, want complete", got.State)
	}
}

func TestParseTDDDecision(t *testing.T) {
	for raw, want := range map[string]struct {
		open     string
		accepted bool
	}{
		"":             {"", false},
		"open:D-4":     {"D-4", false},
		"accepted:D-4": {"", true},
		"answered:D-4": {"", false},
	} {
		open, accepted := ParseTDDDecision(raw)
		if open != want.open || accepted != want.accepted {
			t.Errorf("ParseTDDDecision(%q) = (%q, %v), want (%q, %v)", raw, open, accepted, want.open, want.accepted)
		}
	}
	if !strings.Contains(TDDDecisionSQL, `"tdd":true`) || !strings.Contains(TDDDecisionSQL, "e.id") {
		t.Errorf("TDDDecisionSQL does not select the phase's test-first decision: %s", TDDDecisionSQL)
	}
}
