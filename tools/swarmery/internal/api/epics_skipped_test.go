package api

import "testing"

// A skipped phase leaves the rollup: its criteria are not counted and it does
// not hold the plan back as incomplete.
func TestListEpicsSkippedPhaseLeavesTheRollup(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)
	// Phase 1 is fully ticked; phase 2 (1 open criterion) is skipped.
	if _, err := db.Exec(`UPDATE epic_phases SET checkboxes_done = checkboxes_total WHERE seq = 1 AND workspace_task_id = ?`, taskID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET doc_status = 'skipped' WHERE seq = 2 AND workspace_task_id = ?`, taskID); err != nil {
		t.Fatal(err)
	}
	var epics []epicDTO
	getJSON(t, srv.URL+"/api/epics", &epics)
	if len(epics) != 1 {
		t.Fatalf("epics = %d, want 1", len(epics))
	}
	r := epics[0].Rollup
	if r.Total != 2 || r.Done != 2 || r.IncompletePhases != 0 {
		t.Errorf("rollup = %+v, want phase 1's 2 of 2 and no incomplete phase", r)
	}
	var skipped *epicPhaseDTO
	for i := range epics[0].Phases {
		if epics[0].Phases[i].Seq == 2 {
			skipped = &epics[0].Phases[i]
		}
	}
	if skipped == nil || skipped.DocStatus == nil || *skipped.DocStatus != "skipped" {
		t.Errorf("phase 2 docStatus = %v, want skipped", skipped)
	}
}
