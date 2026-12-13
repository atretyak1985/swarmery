package worktree

// A lent plan document, report and guard log are never tracked by git — they
// are written into the worktree AFTER `git worktree add` checked out the
// committed tree (plandoc.go), so git has no idea they exist. That is exactly
// the problem: the execution contract tells the agent to stage its work with
// `git add -A`, which stages EVERYTHING under the worktree root regardless of
// whether git ever tracked it, and a lent copy caught in that net rides the
// commit into the PR and then into the project's default branch. One retro
// window found four such documents landed in a consumer's main, each breaking
// every phase run after it.
//
// git has a mechanism for exactly this: a worktree-local info/exclude, read by
// `add -A` (and `status`) the same way a committed .gitignore is, without ever
// being committed itself. ensureLentExcluded writes the three lent paths into
// it once, idempotently, the moment a worktree starts lending anything.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LentExcludeLines are the three paths LendPlanDoc, CollectReport and the
// phase-guard hook lend into a worktree, in git-exclude syntax: a leading "/"
// anchors each to the worktree root, so a project with its own unrelated
// nested "plan/" or "guard.log" directory elsewhere in its tree is unaffected.
//
// The guard log's own path (phaserun.GuardLogRel) cannot be imported here —
// phaserun already imports this package — so it is spelled out the same way
// ReportPath is: a literal, kept in sync by exclude_test.go asserting the
// three lines directly.
var LentExcludeLines = []string{
	"/" + PlanDocDir + "/",
	"/" + ReportPath,
	"/.swarmery/guard.log",
}

// IsLentPath reports whether name — a repo-relative path as `git diff
// --name-only` or `git status --porcelain` prints it, with no leading "/" —
// is one of the three paths LentExcludeLines keeps out of `git add -A`. Shared
// with the landing refusal (internal/api), which must refuse the same paths
// ensureLentExcluded was supposed to keep out of the branch in the first
// place.
func IsLentPath(name string) bool {
	for _, line := range LentExcludeLines {
		if strings.HasPrefix(name, strings.TrimPrefix(line, "/")) {
			return true
		}
	}
	return false
}

// ensureLentExcluded appends LentExcludeLines to worktreePath's info/exclude,
// creating it (and its parent directory) when missing. Idempotent: a line
// already present anywhere in the file is left alone, never duplicated; lines
// the file already carries for other reasons are never touched or reordered.
// Returns an error when worktreePath is not a git checkout at all (a plain
// temp dir, as plandoc_test.go uses throughout) — the caller logs it rather
// than failing, since a worktree that cannot be told to exclude these paths
// can still lend a document into it just fine.
func ensureLentExcluded(worktreePath string) error {
	out, err := (ExecGit{}).Run(worktreePath, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return fmt.Errorf("git rev-parse --git-path info/exclude: %w", err)
	}
	rel := strings.TrimSpace(out)
	if rel == "" {
		return fmt.Errorf("git rev-parse --git-path info/exclude: empty output")
	}
	path := rel
	if !filepath.IsAbs(path) {
		path = filepath.Join(worktreePath, rel)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", path, err)
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		have[line] = true
	}
	var missing []string
	for _, line := range LentExcludeLines {
		if !have[line] {
			missing = append(missing, line)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	var b strings.Builder
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		b.WriteString("\n")
	}
	for _, line := range missing {
		b.WriteString(line)
		b.WriteString("\n")
	}
	if _, err := f.WriteString(b.String()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
