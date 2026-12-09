package api

import (
	"os"
	"testing"
)

// The epic payload carries the planning-time criteria lints at the level the
// phase's next run would resolve: a `**Quality:** standard` doc with a vague
// criterion and no `## Out of scope` gets both lints; the same doc at off gets
// neither.
func TestEpicPayloadQualityLintsFollowLevel(t *testing.T) {
	srv, db, taskID, phases := findingsFixture(t)
	p1 := phases[1]
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	lints := func(level string) map[string]bool {
		t.Helper()
		doc := "# Phase 2 — Export\n**Quality:** " + level + "\n**Effort:** medium\n\n## Goal\n\nx\n\n" +
			"## Acceptance Criteria\n\n- [ ] the export works correctly\n\n## Completion Report\n"
		if err := os.WriteFile(docPath, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		var epics []struct {
			TaskID int64 `json:"taskId"`
			Phases []struct {
				ID            int64 `json:"id"`
				ForecastLints []struct {
					Code string `json:"code"`
				} `json:"forecastLints"`
			} `json:"phases"`
		}
		getJSON(t, srv.URL+"/api/epics", &epics)
		got := map[string]bool{}
		for _, e := range epics {
			for _, p := range e.Phases {
				if e.TaskID == taskID && p.ID == p1 {
					for _, l := range p.ForecastLints {
						got[l.Code] = true
					}
					return got
				}
			}
		}
		t.Fatal("phase not in the payload")
		return nil
	}
	if got := lints("standard"); !got["criterion_vague"] || !got["out_of_scope_missing"] {
		t.Errorf("standard: lints = %v, want criterion_vague and out_of_scope_missing", got)
	}
	if got := lints("off"); got["criterion_vague"] || got["out_of_scope_missing"] {
		t.Errorf("off: lints = %v, want neither quality lint", got)
	}
}
