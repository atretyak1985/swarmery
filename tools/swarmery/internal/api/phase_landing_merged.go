package api

// A land of a branch whose change request is already merged. The host accepts a
// second change request for a merged branch as soon as the branch has one more
// commit, and the daemon itself adds such commits (the phase doc's ticks and
// report). Before this check the second one replaced the first on the phase row
// and then conflicted with the squash of its own work (#1155 → #1156,
// 2026-12-26), so the phase never read as landed.

import (
	"context"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider/credstore"
)

// mergedChangeOf returns the merged change request that already carries the
// phase's run branch. ok=false whenever that is not certain — a provider that
// cannot tell, a host that did not answer, a merged head this clone does not
// have, new work on the branch — and the land then goes on as it always did.
func (h *Handler) mergedChangeOf(ctx context.Context, provider repoprovider.Provider, target repoprovider.Target, t landingTarget) (repoprovider.MergedChange, bool) {
	finder, ok := provider.(repoprovider.MergedChangeFinder)
	if !ok {
		return repoprovider.MergedChange{}, false
	}
	m, found, err := finder.FindMergedChange(ctx, target, t.RunBranch)
	if err != nil {
		log.Printf("phase landing: phase=%d merged change request of %s not looked up: %s",
			t.PhaseID, t.RunBranch, credstore.Redact(err.Error()))
		return repoprovider.MergedChange{}, false
	}
	if !found || m.Ref.URL == "" || m.HeadSHA == "" || !repoprovider.ValidRef(m.HeadSHA) {
		return repoprovider.MergedChange{}, false
	}
	return m, nothingNewSince(target.RepoDir, m.HeadSHA, t.RunBranch, h.branchDocOwnPaths(ctx, t, target.RepoDir))
}

// nothingNewSince reports whether branch adds nothing to mergedHead but the
// phase's own documents (own, repo-relative). A branch that does not descend
// from mergedHead, and any git failure, is "something new".
func nothingNewSince(repoDir, mergedHead, branch string, own []string) bool {
	// A branch that survives only as origin/<branch> is read through that ref.
	if !gitRevExists(repoDir, "refs/heads/"+branch) && gitRevExists(repoDir, "refs/remotes/origin/"+branch) {
		branch = "origin/" + branch
	}
	if _, _, err := gitReview(repoDir, "merge-base", "--is-ancestor", mergedHead, branch); err != nil {
		return false
	}
	out, _, err := gitReview(repoDir, "diff", "--name-only", "--no-renames", mergedHead, branch, "--")
	if err != nil {
		return false
	}
	mine := map[string]bool{}
	for _, o := range own {
		mine[path.Clean(o)] = true
	}
	for _, name := range strings.Split(strings.TrimSpace(out), "\n") {
		if name != "" && !mine[path.Clean(name)] {
			return false
		}
	}
	return true
}

// landAlreadyMerged records m as the phase's change request and reads it at
// once, so the phase reaches merged the way every merge does (landpoll: the
// merge time, the [LAND] tick, the branch cleanup). Nothing is pushed or opened.
// 200 with the land's usual body plus alreadyMerged:true.
func (h *Handler) landAlreadyMerged(ctx context.Context, w http.ResponseWriter, t landingTarget, action string, base landingBase, terms repoprovider.Terms, m repoprovider.MergedChange) {
	var number any
	if m.Ref.Number > 0 {
		number = m.Ref.Number
	}
	if _, err := h.DB.Exec(`
		UPDATE epic_phases
		   SET landing_state = ?, pr_url = ?, pr_number = ?, pr_provider = ?, landing_error = NULL,
		       pr_status = CASE WHEN pr_url IS ? THEN pr_status ELSE NULL END
		 WHERE id = ? AND NOT (landing_state = ? AND COALESCE(pr_url, '') = ?)`,
		landingPROpen, m.Ref.URL, number, string(m.Ref.Provider), m.Ref.URL, t.PhaseID, landingMerged, m.Ref.URL); err != nil {
		writeErr(w, err)
		return
	}
	log.Printf("phase landing: phase=%d %s is already merged as %s: no second change request opened", t.PhaseID, t.RunBranch, m.Ref.URL)
	if _, _, err := h.newLandPoller().RefreshOne(ctx, t.PhaseID); err != nil {
		// Recorded all the same: the poller's next tick reads it.
		log.Printf("phase landing: phase=%d reading %s: %s", t.PhaseID, m.Ref.URL, credstore.Redact(err.Error()))
	}
	publishPlanUpdated(t.TaskID)
	landing, err := h.phaseLanding(t.PhaseID)
	if err != nil {
		writeErr(w, err)
		return
	}
	baseName := base.PRBase
	if baseName == "" {
		baseName = base.Name
	}
	writeJSON(w, map[string]any{
		"branch": t.RunBranch, "base": baseName, "action": action, "landing": landing, "terms": terms, "alreadyMerged": true,
	}, nil)
}
