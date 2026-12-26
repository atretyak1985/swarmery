package landpoll

// Run branches the dashboard did not land.
//
// The land flow knows only the change request it opened (or discovered by the
// run branch's name). Work that reached the base by another road — a PR opened
// from a hand-made branch, a local merge — leaves the phase `ready` forever, and
// once the operator deletes the run branch the Push button fails on a branch that
// is not there. Two passes close that gap:
//
//   - settle: a finished phase with no change request recorded whose run branch
//     is gone (neither refs/heads nor refs/remotes/origin) is stored as `merged`,
//     with landed_at NULL — the merge time is unknown, and a guessed one would
//     skew the land-latency numbers. This is the rule phaserun.resolveBase already
//     stacks dependencies on: a deleted run branch is the operator saying its work
//     is accounted for. Its [LAND] criteria are ticked as a merge's are, but the
//     plan review is NOT started: there is no branch left to review, and a backlog
//     of old phases settling in one tick must not start a review per plan.
//   - cleanup: when a change request is seen merged (store's pr_open → merged
//     flip), the run branch is deleted locally. The merge is the proof the
//     branch's work is on the base; the remote branch is left to the host
//     (`gh pr merge -d`, the repo's auto-delete setting).
//   - cleanup retry: a cleanup that git refused at the flip (a checkout still
//     held the branch, a lock) used to leave the branch for good — nothing ever
//     looked again, and squash-merged phases piled up as local branches. Each
//     tick now retries it for merged phases that landed within
//     CleanupRetryWindow and whose run branch is still there. Only a success is
//     logged: the flip already logged why the first attempt failed.
//
// Both go through the RunBranches seam and are off while it is nil.

import (
	"context"
	"fmt"
	"time"
)

// DefaultSettleMax caps the phases one RunOnce probes for a gone run branch when
// Poller.SettleMax is unset. Each probe is one or two local `git rev-parse`, no
// network, so the cap only bounds a tick over a large backlog.
const DefaultSettleMax = 200

// DefaultCleanupMax caps the merged phases one RunOnce retries the branch
// cleanup for when Poller.CleanupMax is unset, and CleanupRetryWindow is how
// long after landing a merged phase's lingering run branch is still retried.
// Local git only (a rev-parse, a worktree list, a branch delete per phase).
const (
	DefaultCleanupMax  = 20
	CleanupRetryWindow = 14 * 24 * time.Hour
)

// RunBranches is the local git seam for a phase's run branch (production:
// *phaserun.Service).
type RunBranches interface {
	// RunBranchGone reports whether the phase's stamped run branch is absent from
	// its run repo, both as a local branch and as origin/<branch>.
	RunBranchGone(phaseID int64) (bool, error)
	// DeleteRunBranch deletes the phase's run branch; existed is false for one
	// that was already gone.
	DeleteRunBranch(phaseID int64) (branch string, existed bool, err error)
}

// settleFinished is what every settle needs: a run branch, a run that finished
// (done, or blocked by its verification), every executable criterion ticked
// (only [LAND] / [MANUAL] may be open), and a live plan.
const settleFinished = `
	 WHERE COALESCE(e.run_branch, '') <> ''
	   AND e.run_state IN ('done', 'blocked')
	   AND e.checkboxes_total > 0
	   AND e.checkboxes_done + COALESCE(e.criteria_land_open, 0) + COALESCE(e.criteria_manual_open, 0) >= e.checkboxes_total
	   AND t.archived_at IS NULL`

// settleWhere selects the phases settle may store as merged: finished, no change
// request recorded and nothing landed yet (none or pushed).
const settleWhere = settleFinished + `
	   AND COALESCE(e.pr_url, '') = '' AND COALESCE(e.pr_number, 0) = 0
	   AND COALESCE(e.landing_state, 'none') IN ('none', 'pushed')`

// closedUnmerged is a phase whose recorded change request was closed without
// merging.
const closedUnmerged = `
	   AND e.landing_state = 'pr_open'
	   AND CASE WHEN json_valid(e.pr_status) THEN json_extract(e.pr_status, '$.state') END = 'closed'`

// settlePass probes up to SettleMax candidates, newest first, and settles every
// one whose run branch is gone. changed counts the settled phases.
func (p *Poller) settlePass(ctx context.Context) (changed int, err error) {
	if p.Branches == nil {
		return 0, nil
	}
	limit := p.SettleMax
	if limit <= 0 {
		limit = DefaultSettleMax
	}
	rows, err := p.selectRows(ctx, "settle candidates", selectColumns+settleWhere+`
		 ORDER BY e.id DESC
		 LIMIT ?`, limit)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		ok, err := p.settle(r)
		if err != nil {
			return changed, err
		}
		if ok {
			changed++
		}
	}
	return changed, nil
}

// SettleOne settles one phase now if it qualifies (the land and refresh clicks):
// settled is true when this call stored it as merged. A phase that does not
// qualify, or whose run branch is still there, is (false, nil).
func (p *Poller) SettleOne(ctx context.Context, phaseID int64) (settled bool, err error) {
	if p.Branches == nil {
		return false, nil
	}
	rows, err := p.selectRows(ctx, "settle candidate", selectColumns+settleWhere+` AND e.id = ?`, phaseID)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	return p.settle(rows[0])
}

// SettleClosed settles one phase whose change request was closed without merging
// — for the operator's close only, after it proved the branch's content is on the
// default branch and deleted it. No background pass calls it: an abandoned change
// request with a deleted branch looks exactly the same from here, and must not
// count as landed on its own. The closed change request is cleared from the
// phase, which it did not land.
func (p *Poller) SettleClosed(ctx context.Context, phaseID int64) (settled bool, err error) {
	if p.Branches == nil {
		return false, nil
	}
	rows, err := p.selectRows(ctx, "closed change request", selectColumns+settleFinished+closedUnmerged+` AND e.id = ?`, phaseID)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	r := rows[0]
	if gone, err := p.Branches.RunBranchGone(r.phaseID); err != nil || !gone {
		return false, err
	}
	out, err := p.DB.Exec(`UPDATE epic_phases
		    SET landing_state = ?, landing_error = NULL, pr_checked_at = ?,
		        pr_url = NULL, pr_number = NULL, pr_provider = NULL, pr_status = NULL
		  WHERE id = ? AND landing_state = ? AND COALESCE(pr_url, '') = ? AND COALESCE(pr_number, 0) = ?`,
		StateMerged, p.now().UTC().Format(time.RFC3339), r.phaseID, StatePROpen, r.url, r.number)
	if err != nil {
		return false, fmt.Errorf("landpoll: settle phase %d: %w", r.phaseID, err)
	}
	if n, _ := out.RowsAffected(); n == 0 {
		return false, nil
	}
	p.logf("landpoll: phase %d (task %d): %s was closed unmerged, its work is on the default branch — counted as landed", r.phaseID, r.taskID, r.url)
	r.url, r.number = "", 0
	p.tickLandOnly(r)
	p.publish(r.taskID)
	return true, nil
}

// settle stores r as merged when its run branch is gone. A probe git could not
// answer (the repo moved, a lock) is logged and skipped: it says nothing about
// the branch. The UPDATE is guarded on the same landing it was selected with, so
// a land or a discovery that got there first wins.
func (p *Poller) settle(r phaseRow) (bool, error) {
	gone, err := p.Branches.RunBranchGone(r.phaseID)
	if err != nil {
		p.logf("landpoll: phase %d (task %d): probe run branch %s: %v", r.phaseID, r.taskID, r.runBranch, err)
		return false, nil
	}
	if !gone {
		return false, nil
	}
	out, err := p.DB.Exec(`UPDATE epic_phases
		    SET landing_state = ?, landing_error = NULL, pr_checked_at = ?
		  WHERE id = ? AND COALESCE(landing_state, ?) IN (?, ?)
		    AND COALESCE(pr_url, '') = '' AND COALESCE(pr_number, 0) = 0`,
		StateMerged, p.now().UTC().Format(time.RFC3339), r.phaseID, StateNone, StateNone, StatePushed)
	if err != nil {
		return false, fmt.Errorf("landpoll: settle phase %d: %w", r.phaseID, err)
	}
	if n, _ := out.RowsAffected(); n == 0 {
		return false, nil
	}
	p.logf("landpoll: phase %d (task %d): run branch %s is gone — counted as landed", r.phaseID, r.taskID, r.runBranch)
	p.tickLandOnly(r)
	p.publish(r.taskID)
	return true, nil
}

// MergedCheckoutReleaser is the optional part of RunBranches the merge cleanup
// uses first (production: *phaserun.Service): it removes the phase run's own
// leftover checkout when nothing in it can be lost, so the branch it holds can be
// deleted — git refuses `branch -D` on a branch a worktree has checked out.
// removed is false with a nil error when there is no such checkout; an error
// means the checkout was left in place (it holds work, unpushed commits, …).
type MergedCheckoutReleaser interface {
	ReleaseMergedCheckout(phaseID int64) (path string, removed bool, err error)
}

// cleanupMerged deletes the run branch of a phase whose change request was just
// seen merged, after releasing the run's own leftover checkout (when Branches is
// a MergedCheckoutReleaser). Best effort: the merge is stored; a checkout that
// holds work and a branch git refuses to delete (checked out somewhere else, a
// lock) are logged and left — the cleanup retry pass tries again every tick.
// quiet drops the failure lines (the retry pass: the flip logged them once).
func (p *Poller) cleanupMerged(r phaseRow, quiet bool) {
	if p.Branches == nil || r.runBranch == "" {
		return
	}
	if rel, ok := p.Branches.(MergedCheckoutReleaser); ok {
		switch path, removed, err := rel.ReleaseMergedCheckout(r.phaseID); {
		case err != nil:
			if !quiet {
				p.logf("landpoll: phase %d (task %d) merged, but its checkout %s was left in place: %v", r.phaseID, r.taskID, path, err)
			}
		case removed:
			p.logf("landpoll: phase %d (task %d) merged: removed its checkout %s", r.phaseID, r.taskID, path)
		}
	}
	branch, existed, err := p.Branches.DeleteRunBranch(r.phaseID)
	switch {
	case err != nil:
		if !quiet {
			p.logf("landpoll: phase %d (task %d) merged, but deleting run branch %s failed: %v", r.phaseID, r.taskID, r.runBranch, err)
		}
	case existed:
		p.logf("landpoll: phase %d (task %d) merged: deleted run branch %s", r.phaseID, r.taskID, branch)
	}
}

// cleanupRetryPass retries cleanupMerged for up to CleanupMax merged phases
// that landed within CleanupRetryWindow and still have their run branch. It
// runs before the status reads, so a phase that merges in this tick is cleaned
// once (by store), not twice. A probe git cannot answer skips the phase.
func (p *Poller) cleanupRetryPass(ctx context.Context) error {
	if p.Branches == nil {
		return nil
	}
	limit := p.CleanupMax
	if limit <= 0 {
		limit = DefaultCleanupMax
	}
	cutoff := p.now().Add(-CleanupRetryWindow).UTC().Format(time.RFC3339)
	rows, err := p.selectRows(ctx, "merged run branches", selectColumns+`
		 WHERE e.landing_state = ?
		   AND COALESCE(e.run_branch, '') <> ''
		   AND e.landed_at IS NOT NULL AND e.landed_at >= ?
		 ORDER BY e.landed_at DESC, e.id DESC
		 LIMIT ?`, StateMerged, cutoff, limit)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		gone, err := p.Branches.RunBranchGone(r.phaseID)
		if err != nil || gone {
			continue
		}
		p.cleanupMerged(r, true)
	}
	return nil
}
