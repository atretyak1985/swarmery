package api

// "Check test-first":
//
//	POST /api/epics/{taskId}/phases/{phaseId}/tdd-check → 202 {"started": true}
//
// Runs the deterministic test-first check on a phase that carries no verdict —
// the same check, stamp and follow-up as a rerun-check answer
// (phaserun.AdmitTDDRecheck), without a decision to answer. Before this route a
// phase whose check never ran (a daemon restart mid-check, a run finished by
// hand, a landed phase) had no action that could get it a verdict: the only
// re-check path was an answer to a decision that is only opened once there IS a
// verdict. The daemon's own sweep (phaserun.TDDSweep) runs the same check within
// ten minutes; this is the operator's "now".
//
// Every admission gate runs synchronously, so a refusal comes back with its real
// status and the same codes as "Verify again" (writeReverifyRefusal): 422
// tdd-off / no-run-branch, 409 already-running / plan-running / branch-busy /
// worktree-dirty, 409 no-free-run-slot, 404 unknown phase, 503 not attached. A
// landed phase works: admission recreates a landing-deleted run branch from the
// remote.

import (
	"net/http"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// checkPhaseTDD — POST /api/epics/{taskId}/phases/{phaseId}/tdd-check.
// requireLocalOrigin.
func (h *Handler) checkPhaseTDD(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached — the test-first check cannot be run")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	start, _, err := phaserunSvc.AdmitTDDRecheck(phaseID)
	if err != nil {
		writeReverifyRefusal(w, err)
		return
	}
	// Recovered: a panic in the check goroutine must not take the daemon down.
	// start's own defers (worktree, then slot) still run while it unwinds.
	runcore.Go(phaserun.Engine, nil, start)
	writeJSONStatus(w, http.StatusAccepted, map[string]any{"started": true})
}
