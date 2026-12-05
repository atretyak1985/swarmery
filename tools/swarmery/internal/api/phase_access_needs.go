package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Error codes of the access-need endpoint (the body's `code`).
const (
	codeNeedNotFound   = "need-not-found"
	codeNoteRequired   = "note-required"
	codeNoteTooLong    = "note-too-long"
	codeDecisionClosed = "decision-closed"
)

// accessNeedMarked is the endpoint's 200 body: the decision row as it stands
// after the mark (decided access-restored once the last need closed) and its
// needs with their done state.
type accessNeedMarked struct {
	store.Decision
	Needs []phaserun.AccessNeed `json:"needs"`
}

// markAccessNeed — POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/needs/{index}
// {note?}. requireLocalOrigin.
//
// Marks need index (0-based) of an access-error stop decision done by the
// operator (phaserun.MarkNeed): an operator-check needs a non-empty note saying
// what they saw. A need already done is left as it is (200, idempotent). The
// mark that closes the last need answers the decision access-restored — the
// `D-n` line lists what was done and the next run's prompt carries it. Nothing
// starts: retry becomes the phase's next action.
//
// 200 {…decision, needs}; 400 a bad body, `note-required`, `note-too-long`; 404
// an unknown phase, decision or need; 409 `decision-closed` (the stop was
// answered while this need was open) or `phase-running` (the executor edits its
// own doc — mark once it has finished).
func (h *Handler) markAccessNeed(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	taskID, _ := strconv.ParseInt(r.PathValue("taskId"), 10, 64) // validated by parsePhaseRunParams
	decisionID := strings.TrimSpace(r.PathValue("decisionId"))
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || index < 0 {
		writeNeedErr(w, http.StatusNotFound, codeNeedNotFound, "need not found")
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeClientErr(w, http.StatusBadRequest, "body must be {note?}")
		return
	}
	if phaserunSvc != nil && phaserunSvc.ExecutorInFlight(phaseID) {
		writeNeedErr(w, http.StatusConflict, codePhaseRunning, "the phase is running — mark the need once its run has finished")
		return
	}
	d, err := phaserun.MarkNeed(h.DB, taskID, phaseID, decisionID, index, body.Note, time.Now())
	switch {
	case errors.Is(err, phaserun.ErrDecisionNotFound):
		writeClientErr(w, http.StatusNotFound, "decision not found")
		return
	case errors.Is(err, phaserun.ErrNeedNotFound):
		writeNeedErr(w, http.StatusNotFound, codeNeedNotFound, "need not found")
		return
	case errors.Is(err, phaserun.ErrNeedNoteRequired):
		writeNeedErr(w, http.StatusBadRequest, codeNoteRequired, err.Error())
		return
	case errors.Is(err, phaserun.ErrNeedNoteTooLong):
		writeNeedErr(w, http.StatusBadRequest, codeNoteTooLong, err.Error())
		return
	case errors.Is(err, phaserun.ErrDecisionClosed):
		writeNeedErr(w, http.StatusConflict, codeDecisionClosed, err.Error())
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	out := accessNeedMarked{Decision: d, Needs: []phaserun.AccessNeed{}}
	if st := phaserun.StopOf(d); st != nil && st.Needs != nil {
		out.Needs = st.Needs
	}
	publishPlanUpdated(taskID)
	writeJSON(w, out, nil)
}

// writeNeedErr replies {"error": msg, "code": code} with the given 4xx status.
func writeNeedErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSONStatus(w, status, map[string]string{"error": msg, "code": code})
}
