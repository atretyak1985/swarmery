package phaserun

import (
	"fmt"
	"log"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// The daemon's restart of an orchestrator for a decision nobody is there to
// answer.
//
// Phase runs outlive the orchestrator that started them. When one then stops on a
// decision the autopilot may answer, the daemon does not choose the answer: that
// takes reading the phase doc, its report and the plan. It starts an
// orchestration of that one phase, whose controller answers through the endpoint
// that enforces the policy (autopilot.go) and the per-phase budget.
//
// One restart per decision, recorded in autopilot_resumes: a controller that
// reads the decision and leaves it open has handed it to the operator.

// AutopilotCanAnswer reports whether v holds any answer an autopilot may give.
func AutopilotCanAnswer(v AutopilotView) bool {
	if v.OtherAllowed {
		return true
	}
	for _, o := range v.Options {
		if o.Allowed {
			return true
		}
	}
	return false
}

// resumeOrchestrator starts an orchestration of open decision d's phase when an
// autopilot may answer d, no flow holds the phase, and d has not had its restart.
// A refused start (one is already running, the pool is full, the operator
// cancelled the last one) gives the claim back, so a later pass tries again.
func (s *Service) resumeOrchestrator(d store.Decision, now time.Time) {
	if s.Orchestrate == nil || !AutopilotCanAnswer(AutopilotViewOf(d)) {
		return
	}
	phaseID, taskID := *d.PhaseID, *d.WorkspaceTaskID
	if s.Slots != nil && s.Slots.IsActive(s.slotKey(phaseID)) {
		// The flow holding the slot runs the next pass when it ends.
		s.autopilotDue.Store(phaseID, struct{}{})
		return
	}
	// Re-read as daemonAnswer does: turning the switch off stops a pass under way.
	if on, err := store.PlanAutopilotEnabled(s.DB, taskID); err != nil || !on {
		return
	}
	claimed, err := store.ClaimAutopilotResume(s.DB, d.ID, taskID, phaseID, now.UTC().Format(time.RFC3339))
	if err != nil {
		log.Printf("error: phaserun: autopilot: phase=%d %s: orchestrator restart not claimed: %v", phaseID, d.DecisionID, err)
		return
	}
	if !claimed {
		return
	}
	if err := s.Orchestrate(taskID, phaseID); err != nil {
		if rerr := store.ReleaseAutopilotResume(s.DB, d.ID); rerr != nil {
			log.Printf("error: phaserun: autopilot: phase=%d %s: orchestrator restart not released: %v", phaseID, d.DecisionID, rerr)
		}
		if _, seen := s.sweepRefused.LoadOrStore(fmt.Sprintf("autoresume/%d/%s", d.ID, err), struct{}{}); !seen {
			log.Printf("phaserun: autopilot: phase=%d no orchestrator started for %s yet: %v", phaseID, d.DecisionID, err)
		}
		return
	}
	log.Printf("phaserun: autopilot: phase=%d orchestrator started to answer %s", phaseID, d.DecisionID)
}
