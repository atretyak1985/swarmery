package store

import (
	"database/sql"
	"errors"
)

// AutopilotAnswer is one autopilot_answers row (migration 0153): an answer the
// plan's autopilot gave to a phase decision.
type AutopilotAnswer struct {
	ID         int64  `json:"id"`
	TaskID     int64  `json:"taskId"`
	PhaseID    int64  `json:"phaseId"`
	DecisionID string `json:"decisionId"`
	Option     string `json:"option"`
	Note       string `json:"note"`
	CreatedAt  string `json:"createdAt"`
}

// PlanAutopilotEnabled reports whether the plan's autopilot switch is on. A plan
// with no row reads as off.
func PlanAutopilotEnabled(q Querier, taskID int64) (bool, error) {
	var on int
	err := q.QueryRow(`SELECT enabled FROM plan_autopilot WHERE workspace_task_id = ?`, taskID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return on != 0, err
}

// SetPlanAutopilot turns the plan's autopilot switch on or off.
func SetPlanAutopilot(q Querier, taskID int64, enabled bool, now string) error {
	on := 0
	if enabled {
		on = 1
	}
	_, err := q.Exec(`
		INSERT INTO plan_autopilot (workspace_task_id, enabled, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(workspace_task_id) DO UPDATE SET enabled = excluded.enabled, updated_at = excluded.updated_at`,
		taskID, on, now)
	return err
}

// InsertAutopilotAnswer records one answer the autopilot gave.
func InsertAutopilotAnswer(q Querier, a AutopilotAnswer) error {
	_, err := q.Exec(`
		INSERT INTO autopilot_answers (workspace_task_id, phase_id, decision_id, option_id, note, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		a.TaskID, a.PhaseID, a.DecisionID, a.Option, a.Note, a.CreatedAt)
	return err
}

// CountAutopilotAnswers is how many answers the autopilot has given on one
// phase — what the per-phase answer budget is counted from.
func CountAutopilotAnswers(q Querier, phaseID int64) (int, error) {
	var n int
	err := q.QueryRow(`SELECT COUNT(*) FROM autopilot_answers WHERE phase_id = ?`, phaseID).Scan(&n)
	return n, err
}

// ListAutopilotOpenDecisions lists every undecided phase decision of a plan
// whose autopilot switch is on and which is not archived — what the daemon's own
// answer pass (phaserun/autoanswer.go) looks at — in D-n order within a plan.
func ListAutopilotOpenDecisions(q Querier) ([]Decision, error) {
	return queryDecisions(q, `status = ? AND phase_id IS NOT NULL AND workspace_task_id IN (
		SELECT a.workspace_task_id FROM plan_autopilot a JOIN tasks t ON t.id = a.workspace_task_id
		 WHERE a.enabled = 1 AND t.archived_at IS NULL)`, DecisionUndecided)
}

// ClaimAutopilotResume takes decision decisionRowID's one orchestrator restart
// (migration 0158). claimed=false: it was already taken.
func ClaimAutopilotResume(q Querier, decisionRowID, taskID, phaseID int64, now string) (claimed bool, err error) {
	res, err := q.Exec(`
		INSERT INTO autopilot_resumes (decision_row_id, workspace_task_id, phase_id, created_at)
		VALUES (?, ?, ?, ?) ON CONFLICT(decision_row_id) DO NOTHING`,
		decisionRowID, taskID, phaseID, now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ReleaseAutopilotResume gives the claim back: the orchestrator was refused, so
// the restart was not used.
func ReleaseAutopilotResume(q Querier, decisionRowID int64) error {
	_, err := q.Exec(`DELETE FROM autopilot_resumes WHERE decision_row_id = ?`, decisionRowID)
	return err
}

// ListAutopilotAnswers lists the plan's autopilot answers, oldest first.
func ListAutopilotAnswers(q Querier, taskID int64) ([]AutopilotAnswer, error) {
	rows, err := q.Query(`
		SELECT id, workspace_task_id, phase_id, decision_id, option_id, note, created_at
		  FROM autopilot_answers WHERE workspace_task_id = ? ORDER BY id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AutopilotAnswer{}
	for rows.Next() {
		var a AutopilotAnswer
		if err := rows.Scan(&a.ID, &a.TaskID, &a.PhaseID, &a.DecisionID, &a.Option, &a.Note, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
