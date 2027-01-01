package api

import (
	"testing"
)

// TestPlanStaysActiveWhileWorking: a plan whose every criterion is ticked and
// whose every phase passes the gate is still `active` while its plan run, one
// of its phases or a phase's verification is live, and `done` once none is. A
// phase sent back for a fix keeps its ticks and its last verdict, so without
// the live-run rule such a plan sat in Done while its executor worked.
//
// The lifecycle response answers from its own query, so each case checks that
// it agrees with the list.
func TestPlanStaysActiveWhileWorking(t *testing.T) {
	cases := []struct {
		name string
		sql  string // what is live; the task id is bound when it has a placeholder
		want string
	}{
		{"nothing live", ``, "done"},
		{"plan run live", `INSERT INTO plan_runs (workspace_task_id, run_state) VALUES (?, 'running')`, "active"},
		{"plan run over", `INSERT INTO plan_runs (workspace_task_id, run_state) VALUES (?, 'done')`, "done"},
		{"plan run failed", `INSERT INTO plan_runs (workspace_task_id, run_state) VALUES (?, 'failed')`, "done"},
		{"phase sent back and running", `UPDATE epic_phases SET run_state = 'running' WHERE workspace_task_id = ? AND seq = 2`, "active"},
		{"phase being verified", `INSERT INTO verification_runs (target_key, status, started_at)
			SELECT 'phase:' || id, 'running', '2026-07-24T01:00:00Z' FROM epic_phases WHERE workspace_task_id = ? AND seq = 2`, "active"},
		{"verification over", `INSERT INTO verification_runs (target_key, status, started_at)
			SELECT 'phase:' || id, 'pass', '2026-07-24T01:00:00Z' FROM epic_phases WHERE workspace_task_id = ? AND seq = 2`, "done"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, db, taskID, _ := epicFixture(t)
			if _, err := db.Exec(`UPDATE epic_phases
				   SET checkboxes_done = checkboxes_total, run_state = 'done',
				       run_started_at = '2026-07-24T00:10:00Z', run_ended_at = '2026-07-24T00:50:00Z',
				       completion_report = 'Shipped internal/store/x.sql and internal/api/x.go with their tests; go test ./... passed on the branch.',
				       verify_mode = 'normal', verify_verdict = 'pass'
				 WHERE workspace_task_id = ?`, taskID); err != nil {
				t.Fatal(err)
			}
			if c.sql != "" {
				if _, err := db.Exec(c.sql, taskID); err != nil {
					t.Fatal(err)
				}
			}

			var epics []epicDTO
			getJSON(t, srv.URL+"/api/epics", &epics)
			if len(epics) != 1 {
				t.Fatalf("epics = %d, want 1", len(epics))
			}
			if epics[0].Status != c.want {
				t.Errorf("list status = %q, want %q (blockers %v, %v)", epics[0].Status, c.want,
					epics[0].Phases[0].CompletionBlockers, epics[0].Phases[1].CompletionBlockers)
			}
			got, err := (&Handler{DB: db}).derivedPlanStatus(taskID)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("lifecycle status = %q, want %q", got, c.want)
			}
		})
	}
}
