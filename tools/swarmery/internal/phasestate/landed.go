package phasestate

import (
	"errors"
	"fmt"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// AlreadyLanded reports whether every change branch made since it forked from
// defaultRef is already in defaultRef — the work reached the default branch by
// another road (a squash merge, a hand-made PR, a local merge), so the run branch
// holds nothing that is not there.
//
//  1. files = git diff --name-only <merge-base(branch, default)> <branch>
//     — what the branch changed. None ⇒ true: the branch is the default branch,
//     or behind it.
//  2. git diff --name-only <branch> <default> -- <files>
//     — whether any of those files differ between the branch and the default
//     branch now. None ⇒ true.
//
// Content, not commits: a squash merge rewrites every commit, so ancestry says
// "not merged" for work that is. The check is conservative where it can be — a
// file the default branch changed again since the squash reads as "differs", and
// any git failure (a missing ref, no common ancestor) is an error, never true —
// because DeleteRunBranch force-deletes on its word.
//
// Step 2 lists names instead of `git diff --quiet`: the Git seam returns an
// error for any non-zero exit, so --quiet's "differs" (exit 1) and a real
// failure would be indistinguishable. Any output — stray stderr included —
// reads as "differs", the safe direction.
func AlreadyLanded(git worktree.Git, repo, branch, defaultRef string) (bool, error) {
	res, err := Landed(git, repo, branch, defaultRef)
	return res.Landed, err
}

// LandedResult is AlreadyLanded's answer with the reason it holds. NoChanges
// marks a branch that changed no file since it forked (step 1 found none): a
// phase that only checked things, which has nothing a change request could
// carry — distinct from work that landed by another road, so a surface can say
// "nothing to land" instead of "already landed".
type LandedResult struct {
	Landed    bool
	NoChanges bool
}

// Landed is AlreadyLanded with its reason; see there for the rule.
func Landed(git worktree.Git, repo, branch, defaultRef string) (LandedResult, error) {
	differs, noChanges, err := landedDetail(git, repo, branch, defaultRef)
	return LandedResult{Landed: err == nil && len(differs) == 0, NoChanges: noChanges}, err
}

// UnlandedFiles lists the files branch changed whose content on defaultRef is
// not the branch's — what keeps Landed false; none when it landed.
func UnlandedFiles(git worktree.Git, repo, branch, defaultRef string) ([]string, error) {
	differs, _, err := landedDetail(git, repo, branch, defaultRef)
	return differs, err
}

// RunBranchRef names the ref a run branch can be read through: the local
// branch when it exists, else its remote-tracking ref origin/<branch> — a run
// whose worktree was reclaimed after the push leaves only that one — else the
// bare name, so the caller's own git call reports the missing ref.
func RunBranchRef(git worktree.Git, repo, branch string) string {
	if git == nil || repo == "" || branch == "" {
		return branch
	}
	if _, err := git.Run(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch+"^{commit}"); err == nil {
		return branch
	}
	if _, err := git.Run(repo, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch+"^{commit}"); err == nil {
		return "origin/" + branch
	}
	return branch
}

func landedDetail(git worktree.Git, repo, branch, defaultRef string) (differs []string, noChanges bool, err error) {
	if git == nil {
		return nil, false, errors.New("phasestate: no git seam")
	}
	if repo == "" || branch == "" || defaultRef == "" {
		return nil, false, errors.New("phasestate: repo, branch and default ref are required")
	}
	// A ref is never an option: refuse a leading dash rather than let it reach argv.
	if strings.HasPrefix(branch, "-") || strings.HasPrefix(defaultRef, "-") {
		return nil, false, fmt.Errorf("phasestate: refusing ref %q / %q", branch, defaultRef)
	}
	out, err := git.Run(repo, "merge-base", branch, defaultRef)
	if err != nil {
		return nil, false, fmt.Errorf("phasestate: merge-base %s %s: %w", branch, defaultRef, err)
	}
	base := strings.TrimSpace(out)
	if base == "" {
		return nil, false, fmt.Errorf("phasestate: %s and %s share no merge base", branch, defaultRef)
	}
	// -z: names verbatim, NUL-separated — the default output C-quotes unusual
	// names, and a quoted name would match nothing in step 2 and read as landed.
	out, err = git.Run(repo, "diff", "--name-only", "-z", "--no-renames", base, branch, "--")
	if err != nil {
		return nil, false, fmt.Errorf("phasestate: files changed on %s: %w", branch, err)
	}
	files := nulFields(out)
	if len(files) == 0 {
		return nil, true, nil
	}
	// --literal-pathspecs: a name like `a[1].txt` is that file, not a glob.
	args := append([]string{"--literal-pathspecs", "diff", "--name-only", "-z", "--no-renames", branch, defaultRef, "--"}, files...)
	out, err = git.Run(repo, args...)
	if err != nil {
		return nil, false, fmt.Errorf("phasestate: compare %s with %s: %w", branch, defaultRef, err)
	}
	return nulFields(out), false, nil
}

// nulFields splits `-z` output into its names. Not trimmed: a name may begin or
// end with a space.
func nulFields(out string) []string {
	var res []string
	for _, s := range strings.Split(out, "\x00") {
		if strings.TrimSpace(s) != "" {
			res = append(res, s)
		}
	}
	return res
}

// DefaultRef names the branch "landed" is measured against: origin's HEAD when
// the clone knows it, else origin/<checked-out branch> when that remote-tracking
// ref exists, else the checked-out branch itself — the order phaserun's guard
// check uses, so a squash that reached origin but not the local checkout still
// counts. "" when none resolves (a detached HEAD in a repo without origin).
func DefaultRef(git worktree.Git, repo string) string {
	if git == nil || repo == "" {
		return ""
	}
	if out, err := git.Run(repo, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if ref := strings.TrimSpace(out); ref != "" {
			return ref
		}
	}
	out, err := git.Run(repo, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(out)
	if branch == "" {
		return ""
	}
	if _, err := git.Run(repo, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch+"^{commit}"); err == nil {
		return "origin/" + branch
	}
	return branch
}
