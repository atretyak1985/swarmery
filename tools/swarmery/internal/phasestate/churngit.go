package phasestate

import (
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// ApplyChurnGit fills f.Decision.Churn.OwnCommitsTouch with git: whether any
// commit the run branch holds past its merge-base with defaultRef touches
// Churn.File. Left nil (unknown) — never guessed — when there is no open churn
// decision, no churn file, no git seam, no run branch or no default ref, or the
// git calls themselves fail: headline.go's rule table recommends accept only on
// an explicit false, so an unestablished fact must read the same as "touched".
//
// Churn's own ChurnFacts is a pointer shared with f.Decision, so this mutates it
// in place; f is still returned for the caller's assignment style.
func ApplyChurnGit(f Facts, git worktree.Git, repo, defaultRef string) Facts {
	c := churnFactsOf(f)
	if c == nil || c.File == "" || git == nil || repo == "" || f.RunBranch == "" || defaultRef == "" {
		return f
	}
	base, err := git.Run(repo, "merge-base", f.RunBranch, defaultRef)
	if err != nil {
		return f
	}
	base = strings.TrimSpace(base)
	if base == "" {
		return f
	}
	out, err := git.Run(repo, "log", "--format=%H", base+".."+f.RunBranch, "--", c.File)
	if err != nil {
		return f
	}
	touch := strings.TrimSpace(out) != ""
	c.OwnCommitsTouch = &touch
	return f
}

// churnFactsOf is f.Decision.Churn, nil-safe through the Decision pointer.
func churnFactsOf(f Facts) *ChurnFacts {
	if f.Decision == nil {
		return nil
	}
	return f.Decision.Churn
}
