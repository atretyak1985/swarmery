package phasegate

import (
	"strings"
	"testing"
)

// A phase with no test-first verdict yet is not a dead end: the blocker says the
// daemon re-runs the check on its own and names the action that runs it now.
func TestCheckTDDNoVerdictSaysWhatToDo(t *testing.T) {
	in := ticked()
	in.TDDMode, in.TDDVerdict = TDDOn, ""
	got := Check(in)
	if got.State != StateUnverified {
		t.Fatalf("State = %q, want %q", got.State, StateUnverified)
	}
	want := `this phase asked for the test-first check (TDD: on) and carries no verdict yet — the daemon re-runs it on its own within 10 minutes once the run's work is finished, or run it now with "Check test-first"`
	if reason := strings.Join(got.Reasons, "\n"); reason != want {
		t.Fatalf("reason = %q\nwant      %q", reason, want)
	}
}
