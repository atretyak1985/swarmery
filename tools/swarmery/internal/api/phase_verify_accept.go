package api

// Accepting an inconclusive verdict:
//
//	POST /api/epics/{taskId}/phases/{phaseId}/verify/accept {"reason": "…"}
//	  → 200 {phaseId, verifyAcceptedAt, verifyAcceptReason}
//
// An inconclusive verdict says the verifier could not conclude — it is not
// evidence about the work. When grading again is pointless (the work already
// landed, the verifier keeps failing on unchanged work) the operator accepts the
// phase without a verdict and says why. The verdict is NOT rewritten: only the
// two acceptance columns (migration 0149) are written, and the next verdict stamp
// clears them (internal/verify). Nothing about completion gating changes here.
//
// 400 an empty / blank / missing reason or a malformed body; 404 an unknown
// phase or one of another plan; 409 `not-inconclusive` when the stamped verdict
// is anything but inconclusive.

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// codeNotInconclusive: only an inconclusive verdict can be accepted — a pass
	// needs nothing, a fail is a finding to fix, and no verdict is nothing to accept.
	codeNotInconclusive = "not-inconclusive"
	// verifyAcceptBodyMax caps the request body; verifyAcceptReasonMax the reason
	// (runes) — a sentence or two, not a transcript.
	verifyAcceptBodyMax   = 16 << 10
	verifyAcceptReasonMax = 2000
)

type verifyAcceptRequest struct {
	Reason string `json:"reason"`
}

type verifyAcceptResponse struct {
	PhaseID            int64  `json:"phaseId"`
	VerifyAcceptedAt   string `json:"verifyAcceptedAt"`
	VerifyAcceptReason string `json:"verifyAcceptReason"`
}

// acceptPhaseVerify — POST …/verify/accept (requireLocalOrigin).
func (h *Handler) acceptPhaseVerify(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	var req verifyAcceptRequest
	if err := decodeJSONLimited(w, r, &req, verifyAcceptBodyMax); err != nil {
		if !isBodyTooLarge(err) {
			writeClientErr(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		}
		return
	}
	reason := strings.TrimSpace(req.Reason)
	switch {
	case reason == "":
		writeClientErr(w, http.StatusBadRequest, "a reason is required to accept a phase without a verdict")
		return
	case utf8.RuneCountInString(reason) > verifyAcceptReasonMax:
		writeClientErr(w, http.StatusBadRequest, "the reason is longer than 2000 characters")
		return
	}

	now := time.Now().UTC().Format(needsYouTSFormat)
	taskID, accepted, err := h.stampVerifyAccept(phaseID, now, reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !accepted {
		writeConflict(w, codeNotInconclusive, h.verifyAcceptRefusalMessage(phaseID))
		return
	}
	publishPlanUpdated(taskID)
	writeJSON(w, verifyAcceptResponse{PhaseID: phaseID, VerifyAcceptedAt: now, VerifyAcceptReason: reason}, nil)
}

// verifyAcceptRefusalMessage is the not-inconclusive refusal's sentence. A
// FAIL verdict names the follow-up endpoint (POST …/follow-up) instead of
// leaving the operator to find it: that FAIL may belong to work whose change
// request already merged (merged-before-verdict), and a follow-up phase — not
// acceptance — is the one fix for criteria a merge left unconfirmed.
func (h *Handler) verifyAcceptRefusalMessage(phaseID int64) string {
	const base = "only an inconclusive verdict can be accepted — this phase's verdict is "
	var verdict string
	if err := h.DB.QueryRow(`SELECT COALESCE(verify_verdict, '') FROM epic_phases WHERE id = ?`, phaseID).
		Scan(&verdict); err != nil || verdict != "fail" {
		return base + "not inconclusive"
	}
	return base + "fail. If the work already merged, open a follow-up phase for what is still unconfirmed " +
		"instead: POST …/phases/" + strconv.FormatInt(phaseID, 10) + "/follow-up"
}

// stampVerifyAccept writes the acceptance in one transaction, guarded on the
// verdict it accepts: a verdict stamped between the request and the write (a
// re-verification finishing) makes the guard miss, and the caller answers 409
// rather than pinning an acceptance onto a verdict the operator never saw.
// Returns the phase's plan id for the plan.updated nudge.
func (h *Handler) stampVerifyAccept(phaseID int64, at, reason string) (taskID int64, accepted bool, err error) {
	tx, err := h.DB.Begin()
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	res, err := tx.Exec(`UPDATE epic_phases
		SET verify_accepted_at = ?, verify_accept_reason = ?
		WHERE id = ? AND verify_verdict = 'inconclusive'`, at, reason, phaseID)
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if n == 0 {
		return 0, false, nil
	}
	if err := tx.QueryRow(`SELECT workspace_task_id FROM epic_phases WHERE id = ?`, phaseID).Scan(&taskID); err != nil {
		return 0, false, err
	}
	return taskID, true, tx.Commit()
}
