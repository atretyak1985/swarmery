package api

// Closing a phase as landed through a change request the operator names.
//
//	POST /api/epics/{taskId}/phases/{phaseId}/close {"changeRequest": "817"}
//
// The way out for a phase whose own change request was closed because its work
// went in through another one: the run branch is usually deleted by then, so
// there is nothing to compare with the default branch and nothing to push. The
// host's answer is the proof instead — the named change request must be merged,
// into the branch this phase lands on. It then becomes the phase's change
// request and is read at once, so the phase reaches merged the way every merge
// does (landpoll: the merge time, the [LAND] tick, the branch cleanup).
//
// 200 phasestate.PhaseState, or
//
//	400                         changeRequest is not a number or a link into
//	                            this phase's repository
//	409 already-running         the run slot is held
//	409 not-closable            the phase itself is not ready (`blocker`)
//	409 change-not-read         the host did not answer for that number
//	409 change-not-merged       it is open, or closed unmerged (`state`)
//	409 change-other-base       it was merged into another branch (`base`)
//	409 branch-not-landed       the run branch still exists and holds content the
//	                            default branch lacks (`paths`): the cleanup would
//	                            delete it, so the operator confirms with
//	                            {"dropBranch": true}

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasestate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider/credstore"
)

const (
	codeChangeNotRead   = "change-not-read"
	codeChangeNotMerged = "change-not-merged"
	codeChangeOtherBase = "change-other-base"
	codeBranchNotLanded = "branch-not-landed"
)

// closeRequest is POST close's optional body; empty is the plain close.
type closeRequest struct {
	ChangeRequest string `json:"changeRequest"`
	DropBranch    bool   `json:"dropBranch"`
}

var (
	changeNumberRe = regexp.MustCompile(`^[#!]?([0-9]{1,9})$`)
	changePathRe   = regexp.MustCompile(`^(?:-/)?(?:pull|merge_requests)/([0-9]{1,9})(?:/.*)?$`)
)

// parseChangeNumber reads the change request the operator named: 817, #817, !817
// or its link, which must point into remote's repository — the number alone is
// what gets looked up there, so a link to another repository would silently mean
// a different change request.
func parseChangeNumber(s string, remote repoprovider.Remote) (int, error) {
	s = strings.TrimSpace(s)
	m := changeNumberRe.FindStringSubmatch(s)
	if m == nil {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return 0, errors.New("changeRequest must be a number or a link")
		}
		path := strings.TrimPrefix(u.Path, "/")
		prefix := remote.Slug() + "/"
		if !strings.EqualFold(u.Hostname(), hostOnly(remote.Host)) ||
			len(path) < len(prefix) || !strings.EqualFold(path[:len(prefix)], prefix) {
			return 0, fmt.Errorf("that link is not in this phase's repository (%s/%s)", remote.Host, remote.Slug())
		}
		if m = changePathRe.FindStringSubmatch(path[len(prefix):]); m == nil {
			return 0, errors.New("that link is not a change request")
		}
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return 0, errors.New("changeRequest must be a positive number")
	}
	return n, nil
}

// hostOnly drops a port from host.
func hostOnly(host string) string {
	name, _, _ := strings.Cut(host, ":")
	return name
}

// closeAsChange answers a close that names a change request; see the file
// comment. The caller has checked the run slot.
func (h *Handler) closeAsChange(w http.ResponseWriter, r *http.Request, f phasestate.Facts, lc landedCheck, req closeRequest) {
	if why := f.LandedAsRefusal(); why != "" {
		st := phasestate.Derive(f)
		writeConflictFields(w, codeNotClosable, "this phase cannot be closed now: "+why,
			map[string]any{"blocker": st.Blocker.Code, "state": st})
		return
	}
	t, ok := h.loadLandingTarget(w, f.TaskID, f.PhaseID)
	if !ok {
		return
	}
	repoDir, ok := h.landingRepoDir(w, f.PhaseID)
	if !ok {
		return
	}
	// As a land's, the calls outlive a closed tab.
	ctx := context.WithoutCancel(r.Context())
	cfg := repoprovider.LoadConfig(t.ProjectPath)
	provider, det, err := landProvider(ctx, repoDir, cfg)
	if err != nil || provider == nil {
		extra := map[string]any{}
		if err != nil {
			extra["detail"] = credstore.Redact(err.Error())
		}
		writeConflictFields(w, codeChangeNotRead, "the host of this repository's origin could not be asked", extra)
		return
	}
	n, err := parseChangeNumber(req.ChangeRequest, det.Remote)
	if err != nil {
		writeClientErr(w, http.StatusBadRequest, err.Error())
		return
	}
	st, err := provider.Status(ctx, repoprovider.Target{RepoDir: repoDir, RemoteName: repoprovider.DefaultRemote, Remote: det.Remote},
		repoprovider.ChangeRef{Number: n, Provider: det.Kind})
	switch {
	case err != nil:
		writeConflictFields(w, codeChangeNotRead, fmt.Sprintf("the code host did not answer for change request %d", n),
			map[string]any{"changeRequest": n, "detail": credstore.Redact(err.Error())})
		return
	case st.State != repoprovider.StateMerged:
		writeConflictFields(w, codeChangeNotMerged, fmt.Sprintf("change request %d is %s, not merged", n, st.State),
			map[string]any{"changeRequest": n, "state": st.State})
		return
	}
	base := resolveLandingBase(ctx, landExec, repoDir, cfg, t.RunStartPoint)
	if st.Base != "" && base.PRBase != "" && st.Base != base.PRBase && st.Base != base.OriginHead {
		writeConflictFields(w, codeChangeOtherBase,
			fmt.Sprintf("change request %d was merged into %s, and this phase lands on %s", n, st.Base, base.PRBase),
			map[string]any{"changeRequest": n, "base": st.Base, "want": base.PRBase})
		return
	}
	if !f.BranchGone && !lc.landed && !req.DropBranch {
		extra := map[string]any{"changeRequest": n, "branch": f.RunBranch, "base": lc.ref}
		if paths, err := phasestate.UnlandedFiles(phasediagGit, lc.repo, lc.branchRef, lc.ref); err == nil {
			extra["paths"] = paths
		} else {
			extra["detail"] = err.Error()
		}
		writeConflictFields(w, codeBranchNotLanded,
			"the run branch still holds content the default branch does not. Closing the phase deletes the local branch — confirm that change request "+
				strconv.Itoa(n)+" carries the work", extra)
		return
	}

	res, err := h.DB.Exec(`
		UPDATE epic_phases
		   SET landing_state = ?, pr_url = ?, pr_number = ?, pr_provider = ?, pr_status = NULL, landing_error = NULL
		 WHERE id = ? AND COALESCE(landing_state, ?) = ? AND COALESCE(pr_url, '') = ? AND COALESCE(run_state, '') <> 'running'`,
		landingPROpen, nullStr(st.URL), n, string(det.Kind), f.PhaseID, landingNone, landingOr(f.LandingState), f.PRURL)
	if err != nil {
		writeErr(w, err)
		return
	}
	if changed, _ := res.RowsAffected(); changed == 0 {
		writeConflict(w, codeCloseNotSettled, "the phase changed under the request and was not closed — refresh it")
		return
	}
	log.Printf("phase landing: phase=%d closed by the operator as landed through change request %d (was %q)", f.PhaseID, n, f.PRURL)
	_, state, err := h.newLandPoller().RefreshOne(ctx, f.PhaseID)
	publishPlanUpdated(f.TaskID)
	if err != nil || state != landingMerged {
		// Recorded: the poller's next tick reads it again.
		extra := map[string]any{"changeRequest": n}
		if err != nil {
			extra["detail"] = credstore.Redact(err.Error())
		}
		writeConflictFields(w, codeCloseNotSettled,
			"the change request is recorded on the phase, but reading it back failed — the daemon tries again within minutes", extra)
		return
	}
	after, _, err := h.phaseFacts(f.PhaseID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, phasestate.Derive(after), nil)
}

// landingOr is a stored landing state, none when empty.
func landingOr(s string) string {
	if s == "" {
		return landingNone
	}
	return s
}
