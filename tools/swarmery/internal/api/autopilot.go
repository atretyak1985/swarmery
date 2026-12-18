package api

// Plan autopilot: an orchestrated plan run that answers the decisions its phase
// runs raise, so a plan runs from its first phase to its last without the
// operator. The switch is per plan (plan_autopilot, migration 0153); what may be
// answered is phaserun's policy (phaserun/autopilot.go), enforced here.
//
//	GET  /api/epics/{taskId}/autopilot   → {enabled, running, maxAnswersPerPhase, decisions, answers}
//	PUT  /api/epics/{taskId}/autopilot   {enabled} → the same view
//	POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/autopilot
//	     {option, note} → the answer endpoint's "answer and rerun" body
//
// The POST is the orchestrator's only way to answer: it records the answer
// through the operator's own endpoint (answerDecision), after four gates the
// operator's endpoint does not have — the switch is on, an orchestrated run of
// the plan is running, the policy lets this option through, and the phase has
// answers left. PUT is the operator's: turning the switch off stops the answers
// of a run already in flight, because every POST re-reads it.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planrun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Refusal codes of the autopilot answer endpoint (all 409). Each is final for
// the orchestrator: it marks the phase held and moves on.
const (
	// codeAutopilotOff: the plan's switch is off.
	codeAutopilotOff = "autopilot-off"
	// codeAutopilotNotRunning: no orchestrated run of the plan is running — the
	// endpoint answers for a run, never for a caller that merely knows the URL.
	codeAutopilotNotRunning = "autopilot-not-running"
	// codeAutopilotRefused: the policy keeps this answer for the operator.
	codeAutopilotRefused = "autopilot-refused"
	// codeAutopilotBudget: the phase used its autopilot answers.
	codeAutopilotBudget = "autopilot-budget"
)

// autopilotDecisionDTO is one open decision of the plan as the autopilot may
// act on it.
type autopilotDecisionDTO struct {
	DecisionID string `json:"decisionId"`
	PhaseID    int64  `json:"phaseId"`
	Question   string `json:"question"`
	phaserun.AutopilotView
	AnswersUsed int `json:"answersUsed"`
	AnswersLeft int `json:"answersLeft"`
}

// autopilotDTO is the plan's autopilot view.
type autopilotDTO struct {
	Enabled bool `json:"enabled"`
	// Running: an orchestrated run of the plan is running now.
	Running            bool                    `json:"running"`
	MaxAnswersPerPhase int                     `json:"maxAnswersPerPhase"`
	Decisions          []autopilotDecisionDTO  `json:"decisions"`
	Answers            []store.AutopilotAnswer `json:"answers"`
}

// orchestrationRunning reports whether an orchestrated run of the plan is
// running.
func (h *Handler) orchestrationRunning(taskID int64) (bool, error) {
	var n int
	err := h.DB.QueryRow(`
		SELECT COUNT(*) FROM plan_runs
		 WHERE workspace_task_id = ? AND run_state = 'running' AND mode = ?`,
		taskID, string(planrun.ModeOrchestrate)).Scan(&n)
	return n > 0, err
}

// autopilotView builds the plan's autopilot view.
func (h *Handler) autopilotView(taskID int64) (autopilotDTO, error) {
	out := autopilotDTO{MaxAnswersPerPhase: phaserun.AutopilotMaxAnswersPerPhase, Decisions: []autopilotDecisionDTO{}}
	var err error
	if out.Enabled, err = store.PlanAutopilotEnabled(h.DB, taskID); err != nil {
		return out, err
	}
	if out.Running, err = h.orchestrationRunning(taskID); err != nil {
		return out, err
	}
	if out.Answers, err = store.ListAutopilotAnswers(h.DB, taskID); err != nil {
		return out, err
	}
	used := map[int64]int{}
	for _, a := range out.Answers {
		used[a.PhaseID]++
	}
	ds, err := store.ListTaskDecisions(h.DB, taskID)
	if err != nil {
		return out, err
	}
	for _, d := range ds {
		if d.Status != store.DecisionUndecided || d.PhaseID == nil {
			continue
		}
		left := max(phaserun.AutopilotMaxAnswersPerPhase-used[*d.PhaseID], 0)
		out.Decisions = append(out.Decisions, autopilotDecisionDTO{
			DecisionID: d.DecisionID, PhaseID: *d.PhaseID, Question: d.Question,
			AutopilotView: phaserun.AutopilotViewOf(d),
			AnswersUsed:   used[*d.PhaseID], AnswersLeft: left,
		})
	}
	return out, nil
}

// planExists reports whether taskID is a task row; it writes the 404 or the
// error itself.
func (h *Handler) planExists(w http.ResponseWriter, taskID int64) bool {
	var one int
	err := h.DB.QueryRow(`SELECT 1 FROM tasks WHERE id = ?`, taskID).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeClientErr(w, http.StatusNotFound, "plan not found")
		return false
	case err != nil:
		writeErr(w, err)
		return false
	}
	return true
}

// getAutopilot — GET /api/epics/{taskId}/autopilot.
func (h *Handler) getAutopilot(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parsePlanRunTask(w, r)
	if !ok || !h.planExists(w, taskID) {
		return
	}
	v, err := h.autopilotView(taskID)
	writeJSON(w, v, err)
}

// putAutopilot — PUT /api/epics/{taskId}/autopilot {enabled}. requireLocalOrigin.
// Answers the view as it stands after the write.
func (h *Handler) putAutopilot(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parsePlanRunTask(w, r)
	if !ok {
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil || body.Enabled == nil {
		writeClientErr(w, http.StatusBadRequest, "body must be {enabled}")
		return
	}
	if !h.planExists(w, taskID) {
		return
	}
	if err := store.SetPlanAutopilot(h.DB, taskID, *body.Enabled, time.Now().UTC().Format(time.RFC3339)); err != nil {
		writeErr(w, err)
		return
	}
	log.Printf("epics: plan=%d autopilot set to %v", taskID, *body.Enabled)
	publishPlanUpdated(taskID)
	v, err := h.autopilotView(taskID)
	writeJSON(w, v, err)
}

// setAutopilotForRun writes the plan's switch as a run starts (runPlan): on for
// an autopilot run, off for every other, so a run is never on autopilot because
// an earlier one was. A switch that is already where it should be is left alone.
// false when it wrote the response itself.
func (h *Handler) setAutopilotForRun(w http.ResponseWriter, taskID int64, enabled bool) bool {
	on, err := store.PlanAutopilotEnabled(h.DB, taskID)
	if err != nil {
		writeErr(w, err)
		return false
	}
	if on == enabled {
		return true
	}
	if !h.planExists(w, taskID) {
		return false
	}
	if err := store.SetPlanAutopilot(h.DB, taskID, enabled, time.Now().UTC().Format(time.RFC3339)); err != nil {
		writeErr(w, err)
		return false
	}
	return true
}

// answerDecisionAutopilot — POST …/decisions/{decisionId}/autopilot {option, note}.
// requireLocalOrigin. The orchestrator's answer to one phase decision: gated
// (409 autopilot-off | autopilot-not-running | autopilot-refused |
// autopilot-budget, each leaving the decision open), then recorded exactly as the
// operator's "answer and rerun" would be, with the note marked as the
// autopilot's. 400 without a note: it is the audit trail.
func (h *Handler) answerDecisionAutopilot(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	taskID, _ := strconv.ParseInt(r.PathValue("taskId"), 10, 64) // validated by parsePhaseRunParams
	decisionID := strings.TrimSpace(r.PathValue("decisionId"))
	var body struct {
		Option string `json:"option"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "body must be {option, note}")
		return
	}
	option, note := strings.ToLower(strings.TrimSpace(body.Option)), strings.TrimSpace(body.Note)
	if option == "" || note == "" {
		writeClientErr(w, http.StatusBadRequest, "option and note are both required — the note is the reason the operator reads")
		return
	}
	on, err := store.PlanAutopilotEnabled(h.DB, taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !on {
		writeConflict(w, codeAutopilotOff, "autopilot is off for this plan — the decision is the operator's")
		return
	}
	running, err := h.orchestrationRunning(taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !running {
		writeConflict(w, codeAutopilotNotRunning, "no orchestrated run of this plan is running")
		return
	}
	d, err := store.GetTaskDecision(h.DB, taskID, decisionID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (d.PhaseID == nil || *d.PhaseID != phaseID)) {
		writeClientErr(w, http.StatusNotFound, "decision not found")
		return
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	if d.Status != store.DecisionUndecided {
		writeClientErr(w, http.StatusConflict, "the decision is already answered")
		return
	}
	if ok, refusal := phaserun.AutopilotMayAnswer(d, option); !ok {
		writeConflict(w, codeAutopilotRefused, "the autopilot may not answer "+decisionID+" with "+option+": "+refusal)
		return
	}
	used, err := store.CountAutopilotAnswers(h.DB, phaseID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if used >= phaserun.AutopilotMaxAnswersPerPhase {
		writeConflict(w, codeAutopilotBudget, "the autopilot has already answered "+strconv.Itoa(used)+
			" decisions of this phase — the next one is the operator's")
		return
	}
	h.answerDecision(w, taskID, phaseID, decisionID,
		decisionAnswerBody{Option: option, Note: phaserun.AutopilotNotePrefix + note, Rerun: true},
		func(decided store.Decision) {
			if err := store.InsertAutopilotAnswer(h.DB, store.AutopilotAnswer{
				TaskID: taskID, PhaseID: phaseID, DecisionID: decided.DecisionID, Option: option, Note: note,
				CreatedAt: time.Now().UTC().Format(time.RFC3339),
			}); err != nil {
				// The answer stands; only its audit row and its count toward the
				// budget are missing.
				log.Printf("error: epics: phase=%d autopilot answer to %s not recorded: %v", phaseID, decided.DecisionID, err)
			}
			log.Printf("epics: phase=%d autopilot answered %s with %s: %s", phaseID, decided.DecisionID, option, note)
		})
}
