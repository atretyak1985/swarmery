package phaserun

import (
	"strings"
	"testing"
)

// TestAdmitReverifyRequeued_CarriesRequeuedFrom: the daemon's startup re-queue of
// a verification a restart interrupted goes through the same admission as
// "Verify again", and the new run's inputs (inputs_json) name the run it replaces.
func TestAdmitReverifyRequeued_CarriesRequeuedFrom(t *testing.T) {
	db, _, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	s, _, v := newReverifyService(t, db)

	start, err := s.AdmitReverifyRequeued(p1, 77)
	if err != nil {
		t.Fatalf("AdmitReverifyRequeued: %v", err)
	}
	start()

	calls := v.calls()
	if len(calls) != 1 {
		t.Fatalf("VerifyPhase calls = %d, want 1", len(calls))
	}
	in := calls[0].Inputs
	if in.RequeuedFrom != 77 {
		t.Errorf("Inputs.RequeuedFrom = %d, want 77", in.RequeuedFrom)
	}
	if js := in.JSON(); !strings.Contains(js, `"requeuedFrom":77`) {
		t.Errorf("inputs_json = %s, want it to carry \"requeuedFrom\":77", js)
	}
}

// TestAdmitReverify_NoRequeuedFrom: an operator's "Verify again" is not a
// re-queue — its inputs_json carries no requeuedFrom key at all.
func TestAdmitReverify_NoRequeuedFrom(t *testing.T) {
	db, _, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	s, _, v := newReverifyService(t, db)

	start, err := s.AdmitReverify(p1)
	if err != nil {
		t.Fatalf("AdmitReverify: %v", err)
	}
	start()
	calls := v.calls()
	if len(calls) != 1 {
		t.Fatalf("VerifyPhase calls = %d, want 1", len(calls))
	}
	if js := calls[0].Inputs.JSON(); strings.Contains(js, "requeuedFrom") {
		t.Errorf("inputs_json = %s, want no requeuedFrom on an operator re-verify", js)
	}
}

// TestAdmitReverifyRequeued_RefusesIneligible: a re-queue is refused by the same
// rules as the button — here, a phase that already passed.
func TestAdmitReverifyRequeued_RefusesIneligible(t *testing.T) {
	db, _, p1, _ := fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	mustExec(t, db, `UPDATE epic_phases SET verify_verdict='pass' WHERE id=?`, p1)
	s, _, v := newReverifyService(t, db)

	_, err := s.AdmitReverifyRequeued(p1, 77)
	if ref := asRefusal(t, err); ref.Code != ReverifyCodeAlreadyPassed {
		t.Errorf("refusal code = %q, want %q", ref.Code, ReverifyCodeAlreadyPassed)
	}
	if len(v.calls()) != 0 {
		t.Error("a refused re-queue reached the verifier")
	}
}
