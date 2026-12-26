package api

import (
	"errors"
	"net/http"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
)

// prepareCheckCheckout is POST /api/epics/{taskId}/phases/{phaseId}/check-checkout
// (plan 102): the operator's click that creates or updates the phase's check
// checkout — a detached, locked worktree holding the code its [MANUAL] checks
// need (phaserun.PrepareCheckCheckout). 200 with the checkout; 409
// check-checkout-moved / check-checkout-dirty (`files`) when it holds work made
// there, and nothing changed. Behind requireDashboardSession like
// worktree/resolve: an orchestrator never calls it (AD-6).
func (h *Handler) prepareCheckCheckout(w http.ResponseWriter, r *http.Request) {
	h.checkCheckout(w, r, func(id int64) (phaserun.CheckCheckout, error) {
		return phaserunSvc.PrepareCheckCheckout(id)
	})
}

// getCheckCheckout is GET on the same path: the checkout as it is, without
// fetching or changing anything; {"exists":false} when there is none.
func (h *Handler) getCheckCheckout(w http.ResponseWriter, r *http.Request) {
	h.checkCheckout(w, r, func(id int64) (phaserun.CheckCheckout, error) {
		return phaserunSvc.CheckCheckout(id)
	})
}

func (h *Handler) checkCheckout(w http.ResponseWriter, r *http.Request, call func(int64) (phaserun.CheckCheckout, error)) {
	if phaserunSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	cc, err := call(phaseID)
	var dirty *phaserun.CheckCheckoutDirtyError
	switch {
	case err == nil && !cc.Exists:
		writeJSON(w, map[string]bool{"exists": false}, nil)
	case err == nil:
		writeJSON(w, cc, nil)
	case errors.Is(err, phaserun.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case errors.Is(err, phaserun.ErrNoWorktrees):
		writeClientErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.As(err, &dirty):
		writeConflictFields(w, codeCheckCheckoutDirty, err.Error(), map[string]any{"files": dirty.Files})
	case errors.Is(err, phaserun.ErrCheckCheckoutMoved):
		writeConflict(w, codeCheckCheckoutMoved, err.Error())
	case errors.Is(err, phaserun.ErrCheckPathForeign):
		writeConflict(w, codePathOccupied, err.Error())
	case errors.Is(err, phaserun.ErrNoPath):
		writeConflict(w, codeNoProjectPath, "project has no known path")
	case errors.Is(err, phaserun.ErrRepoOutsideProject):
		writeConflict(w, codeRepoOutsideProject, err.Error())
	case errors.Is(err, phaserun.ErrNoRepoRoot):
		writeConflict(w, codeNoRepoRoot, err.Error())
	default:
		writeErr(w, err)
	}
}
