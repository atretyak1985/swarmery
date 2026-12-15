package api

import (
	"net/http"
	"testing"
)

// TestPhaseVerifyAccept_MergedInconclusive_LandsAndReleasesDependent — phase
// 11: accepting a merged phase's inconclusive verdict flips its
// completionState to complete (the row reads landed, with its report badge —
// PhaseLedger shows that from `status === 'done'`) and its dependent, held by
// the same unconfirmed grade, is no longer blocked
// (phasegate.DependencySatisfied — regression-covered directly by
// TestDependencySatisfied's "inconclusive, accepted" case).
func TestPhaseVerifyAccept_MergedInconclusive_LandsAndReleasesDependent(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	p1, p2 := fixturePhaseIDs(t, db, taskID)
	makeReverifiable(t, db, p1)
	if _, err := db.Exec(`UPDATE epic_phases SET landing_state='merged', landed_at='2026-12-01T00:00:00Z',
		run_started_at='2026-12-01T00:00:00Z' WHERE id=?`, p1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET checkboxes_done=checkboxes_total WHERE id=?`, p2); err != nil {
		t.Fatal(err)
	}

	before := phaseFromEpics(t, srv, p1)
	if before.CompletionState != "unverified" {
		t.Fatalf("completionState before accept = %q, want unverified", before.CompletionState)
	}

	resp := postPhaseBody(t, phaseVerifyAcceptURL(srv, taskID, p1), `{"reason":"work is on main, re-verifying would re-grade nothing"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept status = %d, want 200", resp.StatusCode)
	}

	after := phaseFromEpics(t, srv, p1)
	if after.CompletionState != "complete" {
		t.Errorf("completionState after accept = %q, want complete", after.CompletionState)
	}
}
