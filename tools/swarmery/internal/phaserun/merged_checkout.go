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
	// ErrCheckoutHasWork: the checkout holds an uncommitted edit to a tracked file.
	ErrCheckoutHasWork = errors.New("the run's checkout holds uncommitted work")
	// ErrCheckoutUnpushed: the run branch has commits no remote ref contains and
	// its tip could not be kept under LandedArchiveRef (the phase is not recorded
	// as landed, or update-ref failed).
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
// (worktree.Manager.OwnCheckoutOf, which also knows the pre-migration root).
// A merged phase's branch is done with (the operator's rule: what reached the
// base needs no branch), so the checkout goes unless it holds something that
// exists nowhere else and is cheap to keep:
//
//   - a tracked edit (`git status` names a modified, added, deleted or renamed
//     path) refuses with ErrCheckoutHasWork — it is small, deliberate and
//     outside the merged change;
//   - untracked files do NOT refuse: a merged run's scratch output (evidence
//     dumps, copied databases — 3.4 GB in one observed leftover) is what kept
//     squash-merged phases' branches alive forever. They are listed in the log
//     before the checkout goes, so a removal is never silent;
//   - commits on no remote ref (`rev-list --not --remotes` — every commit of a
//     squash-merged branch once the host deleted its remote branch) are kept by
//     archiving the tip under LandedArchiveRef first; only when that archive
//     cannot be written does it refuse with ErrCheckoutUnpushed.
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
	tracked, untracked := splitStatus(status, worktree.ManagerPlacedPaths(path))
	if tracked {
		return path, false, ErrCheckoutHasWork
	}
	unpushed, err := s.Git.Run(root, "rev-list", "--max-count=1", "refs/heads/"+branch, "--not", "--remotes")
	if err != nil {
		return path, false, fmt.Errorf("list unpushed commits of %s: %w", branch, err)
	}
	if strings.TrimSpace(unpushed) != "" {
		if !s.archiveLandedTip(phaseID, root, branch, s.branchTip(root, branch)) {
			return path, false, ErrCheckoutUnpushed
		}
	}
	if len(untracked) > 0 {
		log.Printf("phaserun: merged run's checkout %s (phase=%d) drops %d untracked path(s): %s",
			path, phaseID, len(untracked), strings.Join(untracked, ", "))
	}
	if err := s.Wt.Remove(root, worktree.Acquired{Path: path, Branch: branch}, true /* keepBranch */); err != nil {
		return path, false, err
	}
	log.Printf("phaserun: removed the merged run's checkout %s (phase=%d, branch %s)", path, phaseID, branch)
	return path, true, nil
}

// splitStatus reads `git status --porcelain=v1` output: tracked reports any
// change to a tracked path; untracked lists the untracked paths the worktree
// manager did not place there itself (placed: lent symlinks, synced config).
func splitStatus(status string, placed []string) (tracked bool, untracked []string) {
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		rest, isUntracked := strings.CutPrefix(line, "?? ")
		if !isUntracked {
			tracked = true
			continue
		}
		if !isPlacedPath(rest, placed) {
			untracked = append(untracked, rest)
		}
	}
	return tracked, untracked
}
