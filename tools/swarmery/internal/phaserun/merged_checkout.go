package phaserun

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// Errors ReleaseMergedCheckout returns when it leaves a checkout in place.
var (
	// ErrCheckoutHasWork: the checkout holds uncommitted work (a tracked edit, or
	// an untracked file the worktree manager did not place there itself).
	ErrCheckoutHasWork = errors.New("the run's checkout holds uncommitted work")
	// ErrCheckoutUnpushed: the run branch has commits no remote ref contains.
	ErrCheckoutUnpushed = errors.New("the run branch has commits that are on no remote")
)

// ownCheckoutFinder is the optional part of the worktree manager
// ReleaseMergedCheckout needs (*worktree.Manager implements it), kept off
// runcore.WorktreeManager for the same reason as branchProber.
type ownCheckoutFinder interface {
	OwnCheckoutOf(repoRoot, branch string) (string, bool)
}

// ReleaseMergedCheckout removes the leftover checkout of a phase whose change
// request was just seen merged, so the landing poller's branch cleanup that
// follows can delete the run branch: git refuses `branch -D` on a branch any
// worktree has checked out, and before this every phase whose run left its own
// checkout behind kept a merged branch — and a retry that tripped over the
// stale checkout — until the operator removed it by hand.
//
// Only the checkout THIS manager created for the branch's own task is touched
// (worktree.Manager.OwnCheckoutOf), and only when nothing in it can be lost:
//
//   - `git status` names no work — tracked edits and untracked files count, the
//     lent dependency symlinks and copied config files the manager placed there
//     do not (statusHasWork, the rule reverify already applies to the same
//     leftover); otherwise ErrCheckoutHasWork;
//   - every commit on the branch is on some remote ref (`rev-list --not
//     --remotes`); otherwise ErrCheckoutUnpushed. The merge proves the change
//     request's commits are on the base, not ones committed locally after it.
//
// The branch is kept: deleting it stays DeleteRunBranch's job. removed is false
// with a nil error when there is no such checkout. Refuses while a run holds the
// phase's slot (ErrRunning).
func (s *Service) ReleaseMergedCheckout(phaseID int64) (path string, removed bool, err error) {
	if s.Wt == nil {
		return "", false, ErrNoWorktrees
	}
	finder, ok := s.Wt.(ownCheckoutFinder)
	if !ok || s.Git == nil {
		return "", false, nil // nothing to find a checkout with, or to prove it safe
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return "", false, err
	}
	if info.ProjectPath == "" {
		return "", false, ErrNoPath
	}
	if s.Slots.IsActive(s.slotKey(phaseID)) {
		return "", false, ErrRunning
	}
	branch := info.RunBranch
	if branch == "" {
		return "", false, ErrNoRunBranch
	}
	root, err := s.runRoot(info)
	if err != nil {
		return "", false, err
	}
	path, ok = finder.OwnCheckoutOf(root, branch)
	if !ok {
		return "", false, nil
	}
	status, err := s.Git.Run(path, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return path, false, fmt.Errorf("status of %s: %w", path, err)
	}
	if statusHasWork(status, worktree.ManagerPlacedPaths(path)) {
		return path, false, ErrCheckoutHasWork
	}
	unpushed, err := s.Git.Run(root, "rev-list", "--max-count=1", "refs/heads/"+branch, "--not", "--remotes")
	if err != nil {
		return path, false, fmt.Errorf("list unpushed commits of %s: %w", branch, err)
	}
	if strings.TrimSpace(unpushed) != "" {
		return path, false, ErrCheckoutUnpushed
	}
	if err := s.Wt.Remove(root, worktree.Acquired{Path: path, Branch: branch}, true /* keepBranch */); err != nil {
		return path, false, err
	}
	log.Printf("phaserun: removed the merged run's checkout %s (phase=%d, branch %s)", path, phaseID, branch)
	return path, true, nil
}
