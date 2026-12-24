package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// resolvePhaseWorktree is POST /api/epics/{taskId}/phases/{phaseId}/worktree/resolve
// (plan 098 D-3): the operator's click that resolves a leftover worktree refusing
// the phase's next run with cannot-stack — {"action":"continue"} keeps the work
// and merges the missing commit in, {"action":"discard","confirm":"<branch>"}
// throws the worktree and its branch away. It never starts a run: the dashboard
// retries the run it was refused. Behind requireDashboardSession, not
// requireLocalOrigin, which would let a link-signed `swarmery api` call in: an
// orchestrator never resolves this (D-7).
func (h *Handler) resolvePhaseWorktree(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	var req struct {
		Action  string `json:"action"`
		Confirm string `json:"confirm"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body: want {\"action\":\"continue\"} or {\"action\":\"discard\",\"confirm\":\"<branch>\"}")
		return
	}
	if req.Action != phaserun.ResolveContinue && req.Action != phaserun.ResolveDiscard {
		writeClientErr(w, http.StatusBadRequest, "action must be continue or discard")
		return
	}
	res, err := phaserunSvc.ResolveStaleWorktree(phaseID, req.Action, req.Confirm)
	var conflict *phaserun.MergeConflictError
	var commitErr *phaserun.CommitFailedError
	var noSlot *runcore.NoSlotError
	wtCode, wtMsg, isWtConflict := worktreeConflict(err)
	switch {
	case err == nil:
		writeJSON(w, res, nil)
	case errors.Is(err, phaserun.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case errors.Is(err, phaserun.ErrUnknownResolveAction):
		writeClientErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, phaserun.ErrRunning):
		writeConflict(w, codeAlreadyRunning, "a run is active for this phase")
	case errors.Is(err, phaserun.ErrNotStale):
		writeConflict(w, codeNotStale, err.Error())
	case errors.Is(err, phaserun.ErrConfirmMismatch):
		writeConflict(w, codeConfirmMismatch, err.Error())
	case errors.As(err, &conflict):
		writeConflictFields(w, codeMergeConflict, err.Error(), map[string]any{
			"files": conflict.Files, "wipCommit": conflict.WipCommit,
		})
	case errors.As(err, &commitErr):
		writeConflictFields(w, codeCommitFailed, err.Error(), map[string]any{"output": commitErr.Output})
	case errors.As(err, &noSlot):
		writeNoRunSlot(w, noSlot)
	case errors.Is(err, phaserun.ErrNoPath):
		writeConflict(w, codeNoProjectPath, "project has no known path")
	case errors.Is(err, phaserun.ErrRepoOutsideProject):
		writeConflict(w, codeRepoOutsideProject, err.Error())
	case errors.Is(err, phaserun.ErrNoRepoRoot):
		writeConflict(w, codeNoRepoRoot, err.Error())
	case isWtConflict:
		writeConflict(w, wtCode, wtMsg)
	default:
		writeErr(w, err)
	}
}
