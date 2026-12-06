package api

// Skip a plan phase the plan no longer needs (phase-block-resolution, phase 8):
//
//	POST /api/epics/{taskId}/phases/{phaseId}/skip  {reason, dependents?}
//	     → 200 {state, skipped: [{phaseId,seq,name}], decision, alreadySkipped}
//
// The doc says `Status: Skipped` and its `## Decisions` carry a `(skip)` D-n
// (phaserun.SkipPhase). A skipped phase's one answer is the `skipped` blocker
// with no action, so it leaves the needs-you queue; reopen undoes it
// (POST …/reopen on a skipped phase, see phase_reopen.go).
//
// D-5 (the operator's answer: ask at skip time): a phase with dependents needs
// dependents = "release" (they may start as if it were done) or "skip-too"
// (they are skipped with it, transitively, in one write). Without it the
// answer is 409 dependents-required listing the direct dependents, so the
// dialog can ask.
//
// Refusals, all before any write: 400 reason-required / reason-too-long /
// bad-dependents; 404 an unknown phase or one of another plan; 409
// phase-running (the phase, or a skip-too dependent, holds a run) and
// dependents-required. A second skip of a skipped phase is 200 with
// alreadySkipped and changes nothing.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
)

const (
	codeReasonRequired     = "reason-required"
	codeReasonTooLong      = "reason-too-long"
	codeBadDependents      = "bad-dependents"
	codeDependentsRequired = "dependents-required"
)

// writeBadRequest replies 400 {"error": msg, "code": code}.
func writeBadRequest(w http.ResponseWriter, code, msg string) {
	writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": msg, "code": code})
}

// skipInFlight is the run service's slot check, nil when no service is attached
// (phaserun then reads run_state alone).
func skipInFlight() func(int64) bool {
	if svc := phaserunSvc; svc != nil && svc.Slots != nil {
		return svc.InFlight
	}
	return nil
}

// writeSkipErr maps a phaserun skip/reopen refusal onto its status and code;
// false means err is none of them.
func writeSkipErr(w http.ResponseWriter, err error) bool {
	var depsErr *phaserun.SkipDependentsRequiredError
	switch {
	case errors.Is(err, phaserun.ErrSkipReasonRequired):
		writeBadRequest(w, codeReasonRequired, "reason is required — say why the phase is skipped")
	case errors.Is(err, phaserun.ErrSkipReasonTooLong):
		writeBadRequest(w, codeReasonTooLong, err.Error())
	case errors.Is(err, phaserun.ErrSkipBadDependents):
		writeBadRequest(w, codeBadDependents, err.Error())
	case errors.Is(err, phaserun.ErrSkipPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case errors.Is(err, phaserun.ErrSkipPhaseRunning):
		writeConflict(w, codePhaseRunning, err.Error()+" — let the run finish first")
	case errors.As(err, &depsErr):
		writeConflictFields(w, codeDependentsRequired, err.Error(),
			map[string]any{"dependents": depsErr.Dependents})
	default:
		return false
	}
	return true
}

// skipPhase — POST /api/epics/{taskId}/phases/{phaseId}/skip. requireLocalOrigin.
func (h *Handler) skipPhase(w http.ResponseWriter, r *http.Request) {
	taskID, phaseID, ok := parseLandingParams(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason     string `json:"reason"`
		Dependents string `json:"dependents"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	res, err := phaserun.SkipPhase(h.DB, phaserun.SkipRequest{
		TaskID: taskID, PhaseID: phaseID,
		Reason: body.Reason, Dependents: body.Dependents,
		InFlight: skipInFlight(),
	}, time.Now())
	if err != nil {
		if !writeSkipErr(w, err) {
			writeErr(w, err)
		}
		return
	}
	if !res.AlreadySkipped {
		publishPlanUpdated(taskID)
	}
	st, ok := h.skipState(w, phaseID)
	if !ok {
		return
	}
	writeJSON(w, map[string]any{
		"state":          st,
		"skipped":        res.Skipped,
		"decision":       res.Decision,
		"alreadySkipped": res.AlreadySkipped,
	}, nil)
}

// reopenSkipped answers POST …/reopen for a skipped phase: only the reason is
// read (the criteria, caughtBy and fixUrl of a defect reopen do not apply).
// → 200 {state, decision}.
func (h *Handler) reopenSkipped(w http.ResponseWriter, taskID, phaseID int64, reason string) {
	d, err := phaserun.ReopenSkipped(h.DB, phaserun.ReopenRequest{
		TaskID: taskID, PhaseID: phaseID, Reason: reason, InFlight: skipInFlight(),
	}, time.Now())
	if err != nil {
		if !writeSkipErr(w, err) {
			writeErr(w, err)
		}
		return
	}
	publishPlanUpdated(taskID)
	st, ok := h.skipState(w, phaseID)
	if !ok {
		return
	}
	writeJSON(w, map[string]any{"state": st, "decision": d}, nil)
}

// skipState is the phase's one answer after a skip or its reopen; ok=false
// means it already wrote the error.
func (h *Handler) skipState(w http.ResponseWriter, phaseID int64) (phasestate.PhaseState, bool) {
	f, _, err := h.phaseFacts(phaseID)
	if err != nil {
		writeErr(w, err)
		return phasestate.PhaseState{}, false
	}
	return phasestate.Derive(f), true
}

// phaseDocSkipped reports whether the phase (of taskID) has a doc reading
// `Status: Skipped`; false for an unknown phase, which the caller's own path
// then refuses.
func (h *Handler) phaseDocSkipped(taskID, phaseID int64) bool {
	var (
		wsTaskID int64
		docPath  string
	)
	if err := h.DB.QueryRow(`SELECT workspace_task_id, doc_path FROM epic_phases WHERE id = ?`, phaseID).
		Scan(&wsTaskID, &docPath); err != nil || wsTaskID != taskID {
		return false
	}
	return phaserun.IsSkipped(docPath)
}
