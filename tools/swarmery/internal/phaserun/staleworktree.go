package phaserun

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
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
	// A run in flight owns its worktree: it is live, not a leftover.
	if s.Slots != nil && s.InFlight(phaseID) {
		if _, err := s.loadPhase(phaseID); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return s.staleWorktree(phaseID)
}

// staleWorktree is StaleWorktree without the in-flight check, for a caller that
// holds the phase's run slot itself (ResolveStaleWorktree) and would otherwise
// read its own reservation as a live run.
func (s *Service) staleWorktree(phaseID int64) (*StaleWorktreeError, error) {
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return nil, err
	}
	if s.Git == nil || info.ProjectPath == "" {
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

// The two ways an operator resolves a stale leftover worktree (plan 098 D-3).
const (
	ResolveContinue = "continue"
	ResolveDiscard  = "discard"
)

var (
	// ErrNotStale: the phase has no leftover worktree that would refuse its next
	// run, so there is nothing to resolve (409 not-stale).
	ErrNotStale = errors.New("the phase has no stale leftover worktree")
	// ErrConfirmMismatch: discard's confirm is not exactly the branch name; nothing
	// was touched (409 confirm-mismatch).
	ErrConfirmMismatch = errors.New("confirm does not match the leftover worktree's branch")
	// ErrUnknownResolveAction: action is neither continue nor discard (400).
	ErrUnknownResolveAction = errors.New("unknown resolve action: want continue or discard")
	// ErrMergeConflict is what a *MergeConflictError unwraps to.
	ErrMergeConflict = errors.New("merging the missing commit conflicts")
	// ErrCommitFailed is what a *CommitFailedError unwraps to.
	ErrCommitFailed = errors.New("committing the leftover worktree's files failed")
)

// MergeConflictError: continue committed the uncommitted files (WipCommit, ""
// when there were none) but merging MissingTip conflicts in Files. The merge was
// aborted; the branch keeps the wip: commit and nothing else changed.
type MergeConflictError struct {
	Files     []string
	WipCommit string
}

func (e *MergeConflictError) Error() string {
	return fmt.Sprintf("%v: %s (the merge was aborted, the work is kept on the branch)", ErrMergeConflict, strings.Join(e.Files, ", "))
}

func (e *MergeConflictError) Unwrap() error { return ErrMergeConflict }

// CommitFailedError: the wip: commit failed — typically a commit hook of the
// repository. Output is git's; nothing was merged. Hooks are never bypassed.
type CommitFailedError struct{ Output string }

func (e *CommitFailedError) Error() string {
	return fmt.Sprintf("%v: %s", ErrCommitFailed, strings.TrimSpace(e.Output))
}

func (e *CommitFailedError) Unwrap() error { return ErrCommitFailed }

// StaleResolution is what ResolveStaleWorktree did — the 200 body.
type StaleResolution struct {
	Action string `json:"action"`
	Branch string `json:"branch"`
	// continue
	Committed   bool   `json:"committed,omitempty"`
	WipCommit   string `json:"wipCommit,omitempty"`
	MergeCommit string `json:"mergeCommit,omitempty"`
	// discard: counted before removal.
	DiscardedCommits int `json:"discardedCommits,omitempty"`
	DiscardedFiles   int `json:"discardedFiles,omitempty"`
}

// ResolveStaleWorktree resolves the leftover worktree that refuses the phase's
// next run (StaleWorktree), on the operator's explicit request only:
//
//   - continue commits the worktree's uncommitted files as one `wip:` commit
//     (`git add -A`, so .gitignore applies; the paths the worktree manager placed
//     there itself are left out; hooks stay on) and merges the missing commit into
//     the phase branch — a merge, never a rebase. A conflicting merge is aborted
//     and answered *MergeConflictError; the wip: commit stays.
//   - discard needs confirm equal to the branch name, then removes the worktree
//     (dirty or not) and deletes the branch, reporting what it threw away.
//
// It holds the phase's run slot for the whole call, so it is refused while a run
// is in flight (ErrRunning) and no run can start underneath it. It never starts
// a run: the caller retries the run that was refused.
func (s *Service) ResolveStaleWorktree(phaseID int64, action, confirm string) (StaleResolution, error) {
	if action != ResolveContinue && action != ResolveDiscard {
		return StaleResolution{}, ErrUnknownResolveAction
	}
	if s.Wt == nil {
		return StaleResolution{}, ErrNoWorktrees
	}
	// The run's own slot, so Start answers ErrRunning meanwhile. A cheap git
	// operation, so it reserves the small "verify" share the read-only judges use.
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	release, _, err := s.reserve(s.slotKey(phaseID), "resolve-worktree", poolcfg.KindVerify, nil, cancel)
	if err != nil {
		if errors.Is(err, runcore.ErrBusy) {
			if _, lErr := s.loadPhase(phaseID); lErr != nil {
				return StaleResolution{}, lErr
			}
			return StaleResolution{}, ErrRunning
		}
		return StaleResolution{}, err
	}
	defer release()

	sw, err := s.staleWorktree(phaseID)
	if err != nil {
		return StaleResolution{}, err
	}
	if sw == nil {
		return StaleResolution{}, ErrNotStale
	}
	if action == ResolveContinue {
		return s.continueStale(phaseID, sw)
	}
	return s.discardStale(phaseID, sw, confirm)
}

func (s *Service) continueStale(phaseID int64, sw *StaleWorktreeError) (StaleResolution, error) {
	res := StaleResolution{Action: ResolveContinue, Branch: sw.Branch}
	status, err := s.Git.Run(sw.Path, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return res, fmt.Errorf("status of %s: %w", sw.Path, err)
	}
	if work, placed := workToCommit(status, worktree.ManagerPlacedPaths(sw.Path)); work {
		args := []string{"add", "-A", "--", "."}
		for _, p := range placed {
			args = append(args, ":(exclude,literal)"+p)
		}
		if out, err := s.Git.Run(sw.Path, args...); err != nil {
			return res, &CommitFailedError{Output: out + err.Error()}
		}
		name := s.phaseName(phaseID)
		msg := fmt.Sprintf("wip: %s, unfinished work of the interrupted run", name)
		if out, err := s.Git.Run(sw.Path, "commit", "-q", "-m", msg); err != nil {
			return res, &CommitFailedError{Output: out + err.Error()}
		}
		res.Committed = true
		res.WipCommit = s.headOf(sw.Path)
		log.Printf("phaserun: committed the leftover worktree's work of phase=%d as %s on %s", phaseID, shortSHA(res.WipCommit), sw.Branch)
	}
	if out, err := s.Git.Run(sw.Path, "merge", "--no-edit", sw.MissingTip); err != nil {
		files := conflictedFiles(s.Git, sw.Path)
		_, _ = s.Git.Run(sw.Path, "merge", "--abort")
		if len(files) > 0 {
			return res, &MergeConflictError{Files: files, WipCommit: res.WipCommit}
		}
		return res, fmt.Errorf("merge %s into %s: %w: %s", shortSHA(sw.MissingTip), sw.Branch, err, strings.TrimSpace(out))
	}
	res.MergeCommit = s.headOf(sw.Path)
	log.Printf("phaserun: merged %s into the leftover branch %s of phase=%d", shortSHA(sw.MissingTip), sw.Branch, phaseID)
	return res, nil
}

func (s *Service) discardStale(phaseID int64, sw *StaleWorktreeError, confirm string) (StaleResolution, error) {
	if confirm != sw.Branch {
		return StaleResolution{}, ErrConfirmMismatch
	}
	info, err := s.loadPhase(phaseID)
	if err != nil {
		return StaleResolution{}, err
	}
	root, err := s.runRoot(info)
	if err != nil {
		return StaleResolution{}, err
	}
	tip := s.branchTip(root, sw.Branch)
	if err := s.Wt.Remove(root, worktree.Acquired{Path: sw.Path, Branch: sw.Branch}, false /* keepBranch */); err != nil {
		return StaleResolution{}, err
	}
	log.Printf("phaserun: discarded the leftover worktree %s of phase=%d (branch %s at %s, %d commit(s), %d uncommitted file(s))",
		sw.Path, phaseID, sw.Branch, shortSHA(tip), sw.CommitsAhead, sw.DirtyFiles)
	return StaleResolution{
		Action: ResolveDiscard, Branch: sw.Branch,
		DiscardedCommits: sw.CommitsAhead, DiscardedFiles: sw.DirtyFiles,
	}, nil
}

// workToCommit reads `git status --porcelain=v1 --untracked-files=all`: work is
// true when anything other than an untracked path the worktree manager placed
// there itself is listed; placed returns those placed paths, to leave out of
// `git add -A`.
func workToCommit(status string, managerPlaced []string) (work bool, placed []string) {
	for _, line := range strings.Split(status, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "?? "); ok && isPlacedPath(rest, managerPlaced) {
			placed = append(placed, strings.TrimSuffix(strings.Trim(rest, `"`), "/"))
			continue
		}
		work = true
	}
	return work, placed
}

// conflictedFiles lists the unmerged paths of a merge in progress at dir.
func conflictedFiles(git worktree.Git, dir string) []string {
	out, err := git.Run(dir, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil
	}
	var files []string
	for _, f := range strings.Split(out, "\n") {
		if f = strings.TrimSpace(f); f != "" {
			files = append(files, f)
		}
	}
	return files
}

func (s *Service) headOf(dir string) string {
	out, err := s.Git.Run(dir, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// phaseName is the phase's title for the wip: commit subject; "phase <id>"
// when the row has none.
func (s *Service) phaseName(phaseID int64) string {
	if info, err := s.loadPhase(phaseID); err == nil && strings.TrimSpace(info.Name) != "" {
		return strings.TrimSpace(info.Name)
	}
	return "phase " + strconv.FormatInt(phaseID, 10)
}
