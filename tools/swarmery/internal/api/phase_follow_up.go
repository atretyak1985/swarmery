package api

// Open a follow-up phase for a merged-before-verdict phase (phasestate's
// merged-before-verdict, plan phase 9 / bloomblum 12.12.2026):
//
//	POST /api/epics/{taskId}/phases/{phaseId}/follow-up {"criteria":[idx,…], "reason"}
//	  → 200 {seq, docPath, docName, moved}
//
// criteria are positions in the phase doc's checkbox list — the same order
// the Criteria tab lists them in (wsingest.ListCriteria). The named criteria
// move into a new phase at the end of the plan, depending on this one, with a
// [LAND] line of its own; this phase is marked done with verdict
// "superseded-by-follow-up" (phasegate.Check already treats any value outside
// ""/"inconclusive" as a grade, same as pass or fail) so its own dependents'
// gate releases, and a dated note is appended to its doc — criteria kept, not
// removed, because the work already reached the base branch.
//
// 400 an empty criteria list, an unknown index, or a malformed body; 404 an
// unknown phase or one of another plan.

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
)

// followUpBodyMax caps the request body — a reason is a sentence or two, not
// a transcript.
const followUpBodyMax = 16 << 10

type followUpRequest struct {
	Criteria []int  `json:"criteria"`
	Reason   string `json:"reason"`
}

type followUpResponse struct {
	Seq     int      `json:"seq"`
	DocPath string   `json:"docPath"`
	DocName string   `json:"docName"`
	Moved   []string `json:"moved"`
}

// createPhaseFollowUp — POST …/follow-up (requireLocalOrigin).
func (h *Handler) createPhaseFollowUp(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	var req followUpRequest
	if err := decodeJSONLimited(w, r, &req, followUpBodyMax); err != nil {
		if !isBodyTooLarge(err) {
			writeClientErr(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		}
		return
	}

	res, err := phaserun.CreateFollowUp(h.DB, phaseID, req.Criteria, strings.TrimSpace(req.Reason), time.Now())
	switch {
	case err == nil:
	case errors.Is(err, phaserun.ErrFollowUpPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
		return
	case errors.Is(err, phaserun.ErrFollowUpNoCriteria):
		writeClientErr(w, http.StatusBadRequest, "at least one criterion is required")
		return
	case errors.Is(err, phaserun.ErrFollowUpBadIndex):
		writeClientErr(w, http.StatusBadRequest, err.Error())
		return
	default:
		writeErr(w, err)
		return
	}

	publishPlanUpdated(res.TaskID)
	writeJSON(w, followUpResponse{Seq: res.Seq, DocPath: res.DocPath, DocName: res.DocName, Moved: res.Moved}, nil)
}
