package planstate

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskmove"
)

// Renumber moves a plan under review off a number the default branch took
// meanwhile (SC-18). When origin/<default> holds a specs/NNN-* dir with the
// plan's number and another name, the plan's dir on its branch is renamed to
// the next free number (planhome.NextNumber) with `git mv`, committed and
// pushed to the SAME branch — the branch keeps its name, so the PR stays open
// — and the plan's task takes the new id, the old one recorded in
// task_aliases. changed=false (and newID = planID) when the number is free, or
// the plan has no open PR: a local plan is renumbered by OpenPlanPR, before
// its branch exists.
//
// It fetches origin first (best effort) so it sees what the host has.
func Renumber(ctx context.Context, h planhome.Home, planID string, deps Deps) (newID string, changed bool, err error) {
	if h.RepoRoot == "" {
		return planID, false, nil
	}
	unlock := lockRepo(h.RepoRoot)
	defer unlock()
	return renumber(ctx, h, planID, deps)
}

func renumber(ctx context.Context, h planhome.Home, planID string, deps Deps) (string, bool, error) {
	repo := h.RepoRoot
	num, slug, ok := planhome.ParseDirName(planID)
	if !ok {
		return planID, false, fmt.Errorf("%w: %q", ErrNotAPlan, planID)
	}
	row, ok, err := latestRow(ctx, deps.DB, repo, planID)
	if err != nil || !ok || row.state != rowOpen || row.worktree == "" || !isWorktree(row.worktree) {
		return planID, false, err
	}
	if err := fetch(ctx, repo); err != nil {
		deps.logf("planstate: fetch before renumbering %s: %v", planID, err)
	}
	ref, _, ok := defaultBranch(ctx, repo)
	if !ok {
		return planID, false, nil
	}
	taken, err := numberTaken(ctx, repo, ref, num, planID, false)
	if err != nil || !taken {
		return planID, false, err
	}
	if deps.Provider == nil {
		return planID, false, ErrNoProvider
	}
	n, err := planhome.NextNumber(h)
	if err != nil {
		return planID, false, fmt.Errorf("planstate: next free number: %w", err)
	}
	newID := planhome.DirName(n, slug)

	wt := row.worktree
	if _, err := git(ctx, wt, "mv", "specs/"+planID, "specs/"+newID); err != nil {
		return planID, false, fmt.Errorf("planstate: rename specs/%s on %s: %w", planID, row.branch, err)
	}
	if _, err := git(ctx, wt, "commit", "--quiet", "-m",
		fmt.Sprintf("docs(specs): renumber plan %s to %s", planID, newID)); err != nil {
		_, _ = git(ctx, wt, "reset", "--quiet", "--hard", "HEAD")
		return planID, false, fmt.Errorf("planstate: commit the renumber: %w", err)
	}
	if err := deps.Provider.Push(ctx, targetFor(ctx, wt), row.branch); err != nil {
		// Not on the host: take the local commit back so the next pass starts
		// from what the PR holds.
		_, _ = git(ctx, wt, "reset", "--quiet", "--hard", "HEAD~1")
		return planID, false, fmt.Errorf("planstate: push the renumber of %s: %w", planID, err)
	}

	if err := movePlan(ctx, deps.DB, taskmove.Rename{TaskID: row.taskID, WorkspaceID: workspaceOf(ctx, deps, row.taskID),
		OldID: planID, NewID: newID, At: deps.now()},
		filepath.Join(wt, "specs", planID), filepath.Join(wt, "specs", newID)); err != nil {
		return newID, true, err
	}
	row.planID = newID
	if err := updateRow(ctx, deps.DB, row, deps.now()); err != nil {
		return newID, true, err
	}
	return newID, true, nil
}

// workspaceOf is the workspace row task is filed under (0 when unknown).
func workspaceOf(ctx context.Context, deps Deps, taskID int64) int64 {
	if deps.DB == nil || taskID == 0 {
		return 0
	}
	var ws int64
	_ = deps.DB.QueryRowContext(ctx, `SELECT COALESCE(workspace_id, 0) FROM tasks WHERE id = ?`, taskID).Scan(&ws)
	return ws
}
