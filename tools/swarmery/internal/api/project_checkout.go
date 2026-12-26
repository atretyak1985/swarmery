package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/checkoutsync"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// projectCheckoutGitTimeout bounds one git call of the project checkout
// routes: a fetch over the network and a fast-forward that rewrites many files
// take longer than worktree.ExecGit's 30s default.
const projectCheckoutGitTimeout = 2 * time.Minute

// codeFetchFailed answers a fast-forward whose fetch failed; nothing changed.
const codeFetchFailed = "fetch-failed"

// projectCheckout is the project's own root as checkoutsync sees it — never the
// other repositories of a multi-repo project, never a check checkout.
func (h *Handler) projectCheckout(root string) checkoutsync.Checkout {
	return checkoutsync.Checkout{
		Git:      worktree.ExecGit{Timeout: projectCheckoutGitTimeout},
		Root:     root,
		Sessions: h.liveSessionsIn,
	}
}

// liveSessionsIn counts the sessions that may still be using root: a live
// status (wtjanitor's list) and a cwd at or under root. substr, not LIKE, so a
// path holding `%` or `_` matches only itself.
func (h *Handler) liveSessionsIn(root string) (int, error) {
	prefix := strings.TrimSuffix(root, "/") + "/"
	var n int
	err := h.DB.QueryRow(`SELECT COUNT(*) FROM sessions
		WHERE status IN ('active', 'idle', 'awaiting_reply')
		  AND (cwd = ? OR substr(cwd, 1, length(?)) = ?)`, root, prefix, prefix).Scan(&n)
	return n, err
}

// getProjectCheckout is GET /api/projects/{id}/checkout (plan 102, SC-7): how
// far the project's local default branch lags the last known remote ref, the
// files in the way and whether a fast-forward is safe. It never fetches. A
// project whose root is no repository, or has no remote default branch,
// answers 200 with behind 0 and that reason.
func (h *Handler) getProjectCheckout(w http.ResponseWriter, r *http.Request) {
	root, ok := h.sourceProjectPath(w, r.PathValue("id"))
	if !ok {
		return
	}
	st, err := h.projectCheckout(root).Status()
	writeJSON(w, st, err)
}

// fastForwardProjectCheckout is POST /api/projects/{id}/checkout/fast-forward,
// body {"confirmLiveSessions": bool}: fetch, judge the checkout again, then
// `git merge --ff-only` onto the remote's default branch. 409 with `reason`
// (and the status fields) when it is not safe, `live-sessions` when sessions
// use the checkout and the flag is not set, `fetch-failed` when the fetch did
// not go through — nothing changed in each. Behind requireDashboardSession: an
// orchestrator never updates the operator's checkout (AD-6, AD-8).
func (h *Handler) fastForwardProjectCheckout(w http.ResponseWriter, r *http.Request) {
	root, ok := h.sourceProjectPath(w, r.PathValue("id"))
	if !ok {
		return
	}
	var req struct {
		ConfirmLiveSessions bool `json:"confirmLiveSessions"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body: want {\"confirmLiveSessions\": bool}")
		return
	}
	res, err := h.projectCheckout(root).FastForward(req.ConfirmLiveSessions)
	var refused *checkoutsync.RefusedError
	switch {
	case err == nil:
		writeJSON(w, res, nil)
	case errors.As(err, &refused):
		fields := checkoutFields(refused.Status)
		fields["reason"] = refused.Reason
		writeConflictFields(w, refused.Reason, refusalMessage(refused), fields)
	case errors.Is(err, checkoutsync.ErrFetchFailed):
		writeConflictFields(w, codeFetchFailed, err.Error(), map[string]any{"reason": codeFetchFailed})
	default:
		writeErr(w, err)
	}
}

// checkoutFields are the status fields a refusal carries beside its reason.
func checkoutFields(st checkoutsync.Status) map[string]any {
	return map[string]any{
		"branch":         st.Branch,
		"defaultBranch":  st.DefaultBranch,
		"remoteRef":      st.RemoteRef,
		"behind":         st.Behind,
		"ahead":          st.Ahead,
		"dirtyFiles":     st.DirtyFiles,
		"blockingFiles":  st.BlockingFiles,
		"liveSessions":   st.LiveSessions,
		"canFastForward": st.CanFastForward,
	}
}

// refusalMessage says what to do first, for a client that shows `error`.
func refusalMessage(e *checkoutsync.RefusedError) string {
	b := e.Status.DefaultBranch
	switch e.Reason {
	case checkoutsync.ReasonNoRepository:
		return "the project's root is not the top level of a git repository"
	case checkoutsync.ReasonNoRemote:
		return "the repository has no known default branch on origin"
	case checkoutsync.ReasonOtherBranch:
		return "switch the project checkout to " + b + " first; nothing was changed"
	case checkoutsync.ReasonAhead:
		return b + " has local commits; push or move them first — only a fast-forward is done"
	case checkoutsync.ReasonUpToDate:
		return b + " is up to date"
	case checkoutsync.ReasonDirty:
		return "commit or discard the modified files first; nothing was changed"
	case checkoutsync.ReasonBlockedByUntracked:
		return "move or delete the local files the incoming commits change first; nothing was changed"
	case checkoutsync.ReasonOperationInProgress:
		return "finish or abort the merge or rebase in progress first; nothing was changed"
	case checkoutsync.ReasonLiveSessions:
		return "sessions are working in this checkout; confirm to update it anyway"
	default:
		return e.Error()
	}
}
