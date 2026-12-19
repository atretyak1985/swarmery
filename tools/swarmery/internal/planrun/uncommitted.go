package planrun

// A plan that lives inside the project's repository reaches a phase run only as
// far as git has it: the run's worktree holds committed files, plus the one
// phase document the daemon lends in. A plan file git does not track — the whole
// directory of a plan that was never committed, or a mockup added to it later —
// is not there, and a phase told to read it stops on a criterion nobody can
// close from inside the worktree. Start refuses such a plan before it stamps
// anything, so the operator hears it while they are still at the dashboard and
// not as a stopped first phase.

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// ErrPlanUncommitted is returned by Start when the plan directory holds files
// git does not track. Returned as a *PlanUncommittedError.
var ErrPlanUncommitted = errors.New("plan has uncommitted files")

// PlanUncommittedError names the plan directory and its untracked files, both
// relative to the repository root.
type PlanUncommittedError struct {
	PlanDir string
	Files   []string
}

func (e *PlanUncommittedError) Error() string {
	return fmt.Sprintf("the plan is not committed: %s holds %d file(s) git does not track, and a phase run only sees committed files",
		e.PlanDir, len(e.Files))
}

func (e *PlanUncommittedError) Unwrap() error { return ErrPlanUncommitted }

// untrackedPlanFiles lists the files of planDir that git does not track and does
// not ignore, relative to the repository root. It answers nil — no verdict — for
// a plan that is not inside projectPath's repository (a plan in the private
// workspace is lent, never read from the run's tree), and whenever git cannot
// say: this is an admission check, and a check that cannot run admits.
//
// The plan's own run output is not counted: logs/ is the orchestrator's ledger
// and SUMMARY.md is written when the plan closes.
func untrackedPlanFiles(git worktree.Git, projectPath, planDir string) (planRel string, files []string) {
	if git == nil || projectPath == "" || planDir == "" {
		return "", nil
	}
	out, err := git.Run(planDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil
	}
	top := resolved(strings.TrimSpace(out))
	if top == "" || !within(resolved(projectPath), top) {
		return "", nil
	}
	planRel, err = filepath.Rel(top, resolved(planDir))
	if err != nil || !filepath.IsLocal(planRel) {
		return "", nil
	}
	out, err = git.Run(planDir, "ls-files", "--others", "--exclude-standard", "--full-name", "-z", "--", ".")
	if err != nil {
		return "", nil
	}
	for _, name := range strings.Split(out, "\x00") {
		if name == "" {
			continue
		}
		in, err := filepath.Rel(planRel, filepath.FromSlash(name))
		if err != nil || !filepath.IsLocal(in) {
			continue
		}
		in = filepath.ToSlash(in)
		if in == "SUMMARY.md" || strings.HasPrefix(in, "logs/") {
			continue
		}
		files = append(files, name)
	}
	sort.Strings(files)
	return filepath.ToSlash(planRel), files
}

// resolved is path with its symlinks followed, or path itself when that fails.
func resolved(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return filepath.Clean(path)
}

// within reports whether path is root or lies under it.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}
