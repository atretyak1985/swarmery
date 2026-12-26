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
// POST close is the `close-phase` action. It deletes the run branch — locally
// and, when origin still has it, on origin (deleteRemoteRunBranch) — and
// settles the phase as merged, which ticks its [LAND] criteria
// (landpoll.SettleOne). It is how a phase that changed nothing in the
// repository finishes: no change request can be opened for it.
//
//	409 already-running         the run slot is held (executor or teardown)
//	409 not-landed              the run branch's changes are not all on the
//	                            default branch (phasestate.AlreadyLanded), or
//	                            there is no branch / default ref to compare
//	409 not-closable            landed, but the state's next action is not
//	                            close-phase (`blocker` names why) — settle would
//	                            refuse the phase, so nothing is deleted
//	409 remote-branch-exists    origin/<branch> is still there and could not
//	                            be deleted (it holds changes the default
//	                            branch lacks, or the delete failed — `hint`
//	                            carries the command); settle counts only a
//	                            branch gone from both places, so the local
//	                            delete alone would leave the phase open
//	409 close-not-settled       the branch was deleted but the phase did not
//	                            settle (it changed under the request)
//	503                         no phase-run service or git seam attached
//
// With a body naming a change request it closes the phase as landed through that
// one instead — phase_landed_as.go.
//
// A change request of the phase that was closed without merging does not stand
// in the way: the same content check decides, and settle drops the closed one
// (landpoll.SettleClosed).
//
// DeleteRunBranch force-deletes; AlreadyLanded is its only guard, which is why
// every refusal above that can be decided before the delete is.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider/credstore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

const (
	codeNotLanded          = "not-landed"
	codeNotClosable        = "not-closable"
	codeRemoteBranchExists = "remote-branch-exists"
	codeCloseNotSettled    = "close-not-settled"
)

// landedCheck is how the run branch was compared with the default branch.
// err is why it could not be (no branch, no repo, no default ref, git failed).
// branchRef is the ref the branch was read through (phasestate.RunBranchRef);
// noChanges and remote are the already-landed blocker's two params.
type landedCheck struct {
	repo, ref string
	branchRef string
	landed    bool
	noChanges bool
	remote    bool
	err       error
}

// deleteRemoteRunBranch removes branch from origin with the project's code-host
// credentials (the provider landing pushes with). A package var so the close
// tests need no remote.
var deleteRemoteRunBranch = func(ctx context.Context, repoDir, projectPath, branch string) error {
	cfg := repoprovider.LoadConfig(projectPath)
	if cfg.ForkRemote != "" {
		return errors.New("this project sets vcs.forkRemote, and the fork workflow is not supported yet")
	}
	provider, det, err := landProvider(ctx, repoDir, cfg)
	if err != nil {
		return err
	}
	del, ok := provider.(repoprovider.RemoteBranchDeleter)
	if provider == nil || !ok {
		return errors.New("the host of this repo's origin is not a recognised code host")
	}
	return del.DeleteRemoteBranch(ctx,
		repoprovider.Target{RepoDir: repoDir, RemoteName: repoprovider.DefaultRemote, Remote: det.Remote}, branch)
}

// remoteBranchExists reports whether origin/<branch> is still tracked in repo.
func remoteBranchExists(git worktree.Git, repo, branch string) bool {
	_, err := git.Run(repo, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch+"^{commit}")
	return err == nil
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
	d, err := phasediag.DiagnoseWith(h.DB, phasediagGit, phasediagOwn, phasediagStale(), phaseID)
	if errors.Is(err, phasediag.ErrPhaseNotFound) {
		return phasestate.Facts{}, landedCheck{}, phasestate.ErrPhaseNotFound
	}
	if err != nil {
		return phasestate.Facts{}, landedCheck{}, err
	}
	lc := h.checkLanded(phaseID, f.RunBranch)
	// git may add dependencies the database half did not see (dep-unmerged);
	// expand those too — the ones LoadFacts expanded are not read again.
	f = phasestate.WithGit(f, d, lc.landed)
	f.BranchNoChanges, f.RemoteBranch = lc.landed && lc.noChanges, lc.landed && lc.remote
	f.BranchGone = runBranchGone(phaseID, f.RunBranch)
	// An open churn decision's OwnCommitsTouch needs the repository too — the
	// same seam and ref checkLanded already resolved for the landed check.
	f = phasestate.ApplyChurnGit(f, phasediagGit, lc.repo, lc.ref)
	f, err = phasestate.ExpandDeps(h.DB, f)
	if err != nil {
		return phasestate.Facts{}, landedCheck{}, err
	}
	return f, lc, nil
}

// runBranchGone reports whether the phase's run branch exists nowhere; false
// whenever that cannot be told.
func runBranchGone(phaseID int64, branch string) bool {
	if phaserunSvc == nil || branch == "" {
		return false
	}
	gone, err := phaserunSvc.RunBranchGone(phaseID)
	return err == nil && gone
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
	// A run whose worktree was reclaimed after its push leaves only
	// origin/<branch>: read through that, or the comparison fails on a missing
	// ref and the phase is offered a change request it can never open.
	lc.branchRef = phasestate.RunBranchRef(git, repo, branch)
	lc.remote = remoteBranchExists(git, repo, branch)
	res, err := phasestate.Landed(git, repo, lc.branchRef, lc.ref)
	lc.landed, lc.noChanges, lc.err = res.Landed, res.NoChanges, err
	return lc
}

// closeRemoteRunBranch deletes origin/<run branch> for a close. It reports
// false after writing a 409 remote-branch-exists: origin's copy holds changes
// the default branch lacks (it may be ahead of the local branch the landed
// check read), or the delete failed — `hint` then carries the command that
// does it by hand.
func (h *Handler) closeRemoteRunBranch(w http.ResponseWriter, r *http.Request, f phasestate.Facts, lc landedCheck) bool {
	remoteRef := "origin/" + f.RunBranch
	hint := "git -C " + shellQuote(lc.repo) + " push origin --delete " + shellQuote(f.RunBranch)
	if lc.branchRef != remoteRef {
		landed, err := phasestate.AlreadyLanded(phasediagGit, lc.repo, remoteRef, lc.ref)
		if err != nil || !landed {
			extra := map[string]any{"branch": f.RunBranch, "base": lc.ref}
			if err != nil {
				extra["detail"] = err.Error()
			}
			writeConflictFields(w, codeRemoteBranchExists,
				remoteRef+" holds changes "+lc.ref+" does not, so it was left alone — land it, or delete it on the host, then close again",
				extra)
			return false
		}
	}
	var projectPath string
	if err := h.DB.QueryRow(`SELECT COALESCE(p.path, '') FROM tasks t JOIN projects p ON p.id = t.project_id WHERE t.id = ?`,
		f.TaskID).Scan(&projectPath); err != nil {
		writeErr(w, err)
		return false
	}
	if err := deleteRemoteRunBranch(context.WithoutCancel(r.Context()), lc.repo, projectPath, f.RunBranch); err != nil {
		writeConflictFields(w, codeRemoteBranchExists,
			remoteRef+" could not be deleted, so the phase was left open. Delete it by hand, then close again",
			map[string]any{"branch": f.RunBranch, "hint": hint, "detail": credstore.Redact(err.Error())})
		return false
	}
	return true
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
	var req closeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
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
	if strings.TrimSpace(req.ChangeRequest) != "" {
		h.closeAsChange(w, r, f, lc, req)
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
	// Settle counts only a branch gone from BOTH refs/heads and origin, so
	// origin's copy goes first: a refusal there leaves the local branch in place.
	if lc.remote && !h.closeRemoteRunBranch(w, r, f, lc) {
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
	settle := h.newLandPoller().SettleOne
	if f.LandingState == landingPROpen {
		settle = h.newLandPoller().SettleClosed // closed unmerged: the only pr_open a close reaches
	}
	settled, err := settle(context.WithoutCancel(r.Context()), phaseID)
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
