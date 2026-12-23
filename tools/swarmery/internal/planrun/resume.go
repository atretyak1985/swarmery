package planrun

import (
	"database/sql"
	"errors"
)

// ErrCancelled: the operator cancelled this plan's last run, so the daemon does
// not start another by itself.
var ErrCancelled = errors.New("the operator cancelled the last run of this plan")

// ResumeForDecision starts an orchestration of phase phaseID alone, for an open
// decision an autopilot may answer while no plan run is there to answer it
// (phaserun.Service.Orchestrate). It runs with the agent of the plan's last run
// and passes every gate StartWith has; a plan whose last run the operator
// cancelled is refused with ErrCancelled.
func (s *Service) ResumeForDecision(taskID, phaseID int64) error {
	var agent, state, runErr sql.NullString
	err := s.DB.QueryRow(
		`SELECT agent, run_state, run_error FROM plan_runs WHERE workspace_task_id = ?`, taskID).
		Scan(&agent, &state, &runErr)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if state.String == "failed" && runErr.String == cancelledDetail {
		return ErrCancelled
	}
	_, err = s.StartWith(taskID, agent.String, string(ModeOrchestrate), StartOptions{OnlyPhaseID: phaseID})
	return err
}
