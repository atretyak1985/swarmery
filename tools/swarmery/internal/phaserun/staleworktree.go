package phaserun

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// ownCheckouts is the part of *worktree.Manager that names the worktree this
// daemon created for a run branch, when one is still checked out on it, and the
// path a run's worktree is acquired at.
type ownCheckouts interface {
	OwnCheckoutOf(repoRoot, branch string) (string, bool)
	Path(projectSlug, taskID string) (string, error)
}

// sameWorktreeDir compares two paths after resolving symlinks — git lists a worktree by
// its resolved path, the manager derives it unresolved.
func sameWorktreeDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// StaleWorktree answers, without starting anything, whether the phase's next run
// would be refused because a leftover worktree of the phase lacks the commit that
// run would start on — the *StaleWorktreeError Start returns after acquire — and
// with which facts. nil, nil when it would not be (no leftover, a leftover that
// contains the start commit, an unstacked run, a run in flight) or when the
// question cannot be answered (no git, no path, an unresolvable repo or base).
// Only ErrPhaseNotFound and database failures are errors.
//
// Read-only: it acquires no worktree, stamps nothing and takes no run slot. Base
// resolution runs WITHOUT the upstream/default fetches Start does first, so the
// answer is measured against the refs as they are now; every git call is local.
func (s *Service) StaleWorktree(phaseID int64) (*StaleWorktreeError, error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return nil, err
	}
	if s.Git == nil || info.ProjectPath == "" {
		return nil, nil
	}
	// A run in flight owns its worktree: it is live, not a leftover.
	if s.Slots != nil && s.InFlight(phaseID) {
		return nil, nil
	}
	own, ok := s.Wt.(ownCheckouts)
	if !ok {
		return nil, nil
	}
	if info.RepoRoot, err = s.runRoot(info); err != nil {
		return nil, nil
	}
	branch := runcore.PhaseBranch(phaseID)
	listed, ok := own.OwnCheckoutOf(info.RepoRoot, branch)
	if !ok {
		return nil, nil
	}
	// Start warm-reuses only the worktree registered at the run's own path; a
	// branch held at any other path (a legacy one) is refused as busy instead.
	// The path reported is the one Start's refusal names.
	path, err := own.Path(info.ProjectSlug, runcore.PhaseTaskName(phaseID))
	if err != nil || !sameWorktreeDir(listed, path) {
		return nil, nil
	}
	deps, err := s.depRunBranches(info)
	if err != nil {
		return nil, err
	}
	base, err := resolveBaseWith(s.Git, &s.gitCaps, info.RepoRoot, deps)
	// Unstacked: a warm reuse is never refused (service.go compares only when
	// StartRef is set). A base that cannot be resolved refuses the run for a
	// different reason, which is not this one.
	if err != nil || base.StartRef == "" {
		return nil, nil
	}
	fork, err := s.Git.Run(info.RepoRoot, "merge-base", "refs/heads/"+branch, base.StartRef)
	fork = strings.TrimSpace(fork)
	if err != nil || fork == "" || fork == base.StartRef {
		return nil, nil
	}
	return s.staleWorktreeError(info.RepoRoot, path, branch, base.StackedOn, fork, base.StartRef), nil
}

// staleWorktreeError assembles the refusal for a leftover worktree at path on
// branch, forking from stackedOn at forkPoint and lacking missingTip, with the two
// counts filled in best-effort: a count git cannot give is 0.
func (s *Service) staleWorktreeError(repoRoot, path, branch, stackedOn, forkPoint, missingTip string) *StaleWorktreeError {
	e := &StaleWorktreeError{
		Path: path, Branch: branch, StackedOn: stackedOn,
		ForkPoint: forkPoint, MissingTip: missingTip,
	}
	if s.Git == nil {
		return e
	}
	if out, err := s.Git.Run(repoRoot, "rev-list", "--count", missingTip+"..refs/heads/"+branch); err == nil {
		if n, convErr := strconv.Atoi(strings.TrimSpace(out)); convErr == nil && n > 0 {
			e.CommitsAhead = n
		}
	}
	if out, err := s.Git.Run(path, "status", "--porcelain"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) != "" {
				e.DirtyFiles++
			}
		}
	}
	return e
}
