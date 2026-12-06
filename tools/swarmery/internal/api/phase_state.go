package api

// The one answer per phase (internal/phasestate): what blocks it, what the
// operator does next and whether that can be done now — plus the action for a
// phase whose work reached the default branch by another road.
//
//	GET  /api/epics/{taskId}/phases/{phaseId}/state → 200 phasestate.PhaseState
//	POST /api/epics/{taskId}/phases/{phaseId}/close → 200 phasestate.PhaseState
//
// GET is a read, so no requireLocalOrigin (as /diagnosis). It works without the
// phase-run service or a git seam: the database half still answers, and the
// in-flight flags fall back to run_state.
//
// POST close is the `close-phase` action. It deletes the run branch and settles
// the phase as merged, which ticks its [LAND] criteria (landpoll.SettleOne):
//
//	409 already-running         the run slot is held (executor or teardown)
//	409 not-landed              the run branch's changes are not all on the
//	                            default branch (phasestate.AlreadyLanded), or
//	                            there is no branch / default ref to compare
//	409 not-closable            landed, but the state's next action is not
//	                            close-phase (`blocker` names why) — settle would
//	                            refuse the phase, so nothing is deleted
//	409 remote-branch-exists    origin/<branch> is still there; settle counts
//	                            only a branch gone from both places, so the
//	                            local delete alone would leave the phase open
//	409 close-not-settled       the branch was deleted but the phase did not
//	                            settle (it changed under the request)
//	503                         no phase-run service or git seam attached
//
// DeleteRunBranch force-deletes; AlreadyLanded is its only guard, which is why
// every refusal above that can be decided before the delete is.

import (
	"context"
	"errors"
	"net/http"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
)

const (
	codeNotLanded          = "not-landed"
	codeNotClosable        = "not-closable"
	codeRemoteBranchExists = "remote-branch-exists"
	codeCloseNotSettled    = "close-not-settled"
)

// landedCheck is how the run branch was compared with the default branch.
// err is why it could not be (no branch, no repo, no default ref, git failed).
type landedCheck struct {
	repo, ref string
	landed    bool
	err       error
}

// phaseFacts gathers everything phasestate.Derive ranks: the database half
// (LoadFacts), the live run service's in-flight flags, phasediag's git
// diagnosis and the AlreadyLanded answer.
//
// ExecutorInFlight is the held slot while run_state still reads running: the
// service stamps the terminal state BEFORE its teardown (doc return, review,
// verification), so a held slot past that stamp is the settle.
func (h *Handler) phaseFacts(phaseID int64) (phasestate.Facts, landedCheck, error) {
	f, err := phasestate.LoadFacts(h.DB, phaseID)
	if err != nil {
		return phasestate.Facts{}, landedCheck{}, err
	}
	if svc := phaserunSvc; svc != nil && svc.Slots != nil {
		f.InFlight = svc.InFlight(phaseID)
		f.ExecutorInFlight = f.InFlight && f.RunState == "running"
	}
	d, err := phasediag.Diagnose(h.DB, phasediagGit, phasediagOwn, phaseID)
	if errors.Is(err, phasediag.ErrPhaseNotFound) {
		return phasestate.Facts{}, landedCheck{}, phasestate.ErrPhaseNotFound
	}
	if err != nil {
		return phasestate.Facts{}, landedCheck{}, err
	}
	lc := h.checkLanded(phaseID, f.RunBranch)
	// git may add dependencies the database half did not see (dep-unmerged);
	// expand those too — the ones LoadFacts expanded are not read again.
	f, err = phasestate.ExpandDeps(h.DB, phasestate.WithGit(f, d, lc.landed))
	if err != nil {
		return phasestate.Facts{}, landedCheck{}, err
	}
	return f, lc, nil
}

// checkLanded compares the phase's run branch with the default branch in the
// repository its runs commit in (phaserun's RunRoot, as landing does).
func (h *Handler) checkLanded(phaseID int64, branch string) landedCheck {
	git := phasediagGit
	switch {
	case git == nil:
		return landedCheck{err: errors.New("no git seam attached")}
	case branch == "":
		return landedCheck{err: errors.New("this phase has no run branch")}
	}
	svc := phaserunSvc
	if svc == nil {
		svc = &phaserun.Service{DB: h.DB}
	}
	repo, err := svc.RunRoot(phaseID)
	if err != nil {
		return landedCheck{err: err}
	}
	lc := landedCheck{repo: repo, ref: phasestate.DefaultRef(git, repo)}
	if lc.ref == "" {
		lc.err = errors.New("the repository has no default branch to compare with")
		return lc
	}
	lc.landed, lc.err = phasestate.AlreadyLanded(git, repo, branch, lc.ref)
	return lc
}

// getPhaseState — GET /api/epics/{taskId}/phases/{phaseId}/state. 200
// phasestate.PhaseState; 404 an unknown phase or one of another epic.
func (h *Handler) getPhaseState(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	f, _, err := h.phaseFacts(phaseID)
	switch {
	case errors.Is(err, phasestate.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case err != nil:
		writeErr(w, err)
	default:
		writeJSON(w, phasestate.Derive(f), nil)
	}
}

// closePhase — POST /api/epics/{taskId}/phases/{phaseId}/close. requireLocalOrigin.
// See the file comment for the answers.
func (h *Handler) closePhase(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil || phaserunSvc.Slots == nil || phasediagGit == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	if phaserunSvc.InFlight(phaseID) {
		writeConflict(w, codeAlreadyRunning, "a run is active for this phase — wait for it to finish")
		return
	}
	f, lc, err := h.phaseFacts(phaseID)
	switch {
	case errors.Is(err, phasestate.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
		return
	case err != nil:
		writeErr(w, err)
		return
	}
	if !lc.landed {
		extra := map[string]any{"branch": f.RunBranch, "base": lc.ref}
		msg := "the run branch holds changes the default branch does not — land it instead of closing the phase"
		if lc.err != nil {
			extra["detail"] = lc.err.Error()
			msg = "could not show that the run branch is already on the default branch: " + lc.err.Error()
		}
		writeConflictFields(w, codeNotLanded, msg, extra)
		return
	}
	st := phasestate.Derive(f)
	if st.Next == nil || st.Next.ID != phasestate.ActionClosePhase || !st.Next.Enabled {
		writeConflictFields(w, codeNotClosable,
			"the work is on the default branch, but this phase cannot be closed now: "+st.Blocker.Code,
			map[string]any{"blocker": st.Blocker.Code, "state": st})
		return
	}
	// Settle counts only a branch gone from BOTH refs/heads and origin; decide
	// that before deleting anything, so a refusal leaves the branch in place.
	if _, err := phasediagGit.Run(lc.repo, "rev-parse", "--verify", "--quiet",
		"refs/remotes/origin/"+f.RunBranch+"^{commit}"); err == nil {
		writeConflictFields(w, codeRemoteBranchExists,
			"origin/"+f.RunBranch+" still exists — delete it on the host (and fetch --prune), then close again",
			map[string]any{"branch": f.RunBranch})
		return
	}

	if _, _, err := phaserunSvc.DeleteRunBranch(phaseID); err != nil {
		wtCode, wtMsg, isWtConflict := worktreeConflict(err)
		switch {
		case errors.Is(err, phaserun.ErrRunning):
			writeConflict(w, codeAlreadyRunning, "a run is active for this phase — wait for it to finish")
		case isWtConflict:
			writeConflict(w, wtCode, wtMsg)
		default:
			writeErr(w, err)
		}
		return
	}
	// The settle outlives the request, as a landing refresh's does: the branch is
	// already gone, so its merged stamp must not be lost to a closed tab.
	settled, err := h.newLandPoller().SettleOne(context.WithoutCancel(r.Context()), phaseID)
	publishPlanUpdated(f.TaskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !settled {
		writeConflict(w, codeCloseNotSettled,
			"the run branch was deleted, but the phase changed under the request and was not settled — refresh it")
		return
	}

	after, _, err := h.phaseFacts(phaseID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, phasestate.Derive(after), nil)
}
