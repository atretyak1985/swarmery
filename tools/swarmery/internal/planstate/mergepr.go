package planstate

import (
	"context"
	"errors"
	"fmt"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

var (
	// ErrNotUnderReview: the plan has no open PR to merge.
	ErrNotUnderReview = errors.New("planstate: the plan is not under review")
	// ErrPlanCI: the plan PR's CI failed or has not finished.
	ErrPlanCI = errors.New("planstate: the plan PR's CI is not green")
	// ErrPlanUnpushed: the plan branch's working copy holds edits the host does
	// not have; merging now would lose them with the working copy.
	ErrPlanUnpushed = errors.New("planstate: the plan has edits that are not pushed to its PR yet")
)

// MergePlanPR merges the PR of a plan under review — the operator's click — and
// settles the plan as the poller would: the mirror moves to the default branch
// that now holds it, and the plan branch's working copy goes.
//
// The merge is a squash pinned to the branch's head as just fetched, never
// forced and never with admin rights. A draft, a closed PR, CI that failed or
// still runs, and edits not pushed yet are refused before the host is asked. A
// PR somebody already merged is only settled. Once the host accepted the merge
// the answer is Merged, even when settling has to wait for the poller.
func MergePlanPR(ctx context.Context, h planhome.Home, planID string, deps Deps) (Info, error) {
	if deps.Provider == nil {
		return Info{}, ErrNoProvider
	}
	if h.RepoRoot == "" {
		return Info{}, ErrNoOrigin
	}
	repo := h.RepoRoot
	if err := lockedFetch(ctx, repo); err != nil {
		return Info{}, fmt.Errorf("planstate: fetch before merging the PR of %s: %w", planID, err)
	}
	info, err := Resolve(ctx, h, planID, deps)
	if err != nil {
		return info, err
	}
	row, hasRow, err := latestRow(ctx, deps.DB, repo, planID)
	if err != nil {
		return info, err
	}
	hasRow = hasRow && row.state == rowOpen
	if info.State == Merged {
		return settleMerged(ctx, h, planID, info, row, hasRow, deps), nil
	}
	if info.State != PROpen {
		return info, ErrNotUnderReview
	}

	target := targetFor(ctx, repo)
	ref := repoprovider.ChangeRef{URL: info.PRURL, Number: info.PRNumber}
	if hasRow {
		ref.Provider = repoprovider.Kind(row.provider)
	}
	if ref.URL == "" && ref.Number == 0 {
		// A teammate's plan branch: the host knows its PR, plan_prs does not.
		found, ok, err := deps.Provider.FindChangeRequest(ctx, target, info.Branch)
		if err != nil {
			return info, err
		}
		if !ok {
			return info, fmt.Errorf("%w: %s has no open PR", ErrNotUnderReview, info.Branch)
		}
		ref = found
		info.PRNumber, info.PRURL = found.Number, found.URL
	}

	st, err := deps.Provider.Status(ctx, target, ref)
	if err != nil {
		return info, err
	}
	switch {
	case st.State == repoprovider.StateMerged:
		return settleMerged(ctx, h, planID, info, row, hasRow, deps), nil
	case st.State != repoprovider.StateOpen:
		return info, repoprovider.ErrMergeClosed
	case st.Draft:
		return info, repoprovider.ErrMergeDraft
	}
	switch st.CI {
	case repoprovider.CISuccess, repoprovider.CINone:
	case repoprovider.CIPending:
		return info, fmt.Errorf("%w: it is still running", ErrPlanCI)
	case repoprovider.CIFailure:
		return info, fmt.Errorf("%w: it failed", ErrPlanCI)
	default:
		return info, fmt.Errorf("%w: its status is unknown (%q)", ErrPlanCI, st.CI)
	}

	head, err := revParse(ctx, repo, "refs/remotes/origin/"+info.Branch)
	if err != nil {
		return info, fmt.Errorf("planstate: resolve the head of %s: %w", info.Branch, err)
	}
	if hasRow && row.worktree != "" && isWorktree(row.worktree) {
		if _, err := git(ctx, row.worktree, "merge-base", "--is-ancestor", "HEAD", head); err != nil || !clean(ctx, row.worktree) {
			return info, ErrPlanUnpushed
		}
	}
	if err := deps.Provider.Merge(ctx, target, ref, repoprovider.MergeRequest{
		HeadSHA: head, Method: repoprovider.MergeSquash,
	}); err != nil {
		return info, err
	}
	return settleMerged(ctx, h, planID, info, row, hasRow, deps), nil
}

func lockedFetch(ctx context.Context, repo string) error {
	unlock := lockRepo(repo)
	defer unlock()
	return fetch(ctx, repo)
}

// settleMerged moves a plan whose PR merged to the mirror. What fails here is
// logged: the merge stands, and the poller settles an open row on its next tick.
func settleMerged(ctx context.Context, h planhome.Home, planID string, info Info, row prRow, hasRow bool, deps Deps) Info {
	var err error
	if hasRow {
		_, err = (&Poller{DB: deps.DB}).merged(ctx, h, row, deps)
	} else {
		err = RefreshMirror(ctx, h, deps)
	}
	if err != nil {
		deps.logf("planstate: settle %s after its PR merged: %v", planID, err)
	}
	if after, rerr := Resolve(ctx, h, planID, deps); rerr == nil && after.State == Merged {
		return after
	}
	info.State = Merged
	return info
}
