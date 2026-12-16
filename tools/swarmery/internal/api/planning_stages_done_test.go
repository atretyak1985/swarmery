package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
)

// Approving the last stage (phases) finishes the wizard without a planner turn:
// 200 {status:"done"}, no resume spawned.
func TestPlanningStageApprove_PhasesFinishesWithoutResume(t *testing.T) {
	srv, db, _ := serverWithPlanning(t, &planStubRunner{})
	const uuid = "uuid-approve-phases"
	seedWizard(t, db, uuid, planning.StatusAwaitingReview, false)
	seedPlannerSession(t, db, 106, uuid)
	if _, err := db.Exec(`UPDATE planning_sessions SET stage='phases', plan_dir=? WHERE session_uuid=?`,
		tSavedDirAPI, uuid); err != nil {
		t.Fatal(err)
	}

	resp := postPlanningJSON(t, srv.URL+"/api/projects/1/planning/stage/approve", nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve phases = %d, want 200", resp.StatusCode)
	}
	var out map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["status"] != planning.StatusDone {
		t.Errorf("body status = %q, want done", out["status"])
	}
	if s := wizardStatusInDB(t, db, uuid); s != planning.StatusDone {
		t.Errorf("wizard status = %q, want done", s)
	}
	if resumeInFlight(uuid) {
		t.Error("a resume was spawned for the last stage's approve")
	}
}
