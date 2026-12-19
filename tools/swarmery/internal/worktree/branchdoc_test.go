package worktree

// CommitDoc (phase 13, SC-19): the daemon's commit of one phase document in a
// run's worktree — exactly that file, never anything else the tree or the
// index holds, and no commit at all when the file has not changed.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// bdocGit runs git in dir with a pinned identity and no global config, and
// returns its output trimmed.
func bdocGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(bdocGitRaw(t, dir, args...))
}

// bdocGitRaw is bdocGit without the trim: `git status --porcelain` lines start
// with a space for a change that is not staged.
func bdocGitRaw(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return string(out)
}

const bdocRel = "specs/090-demo/phase-1-schema.md"

// bdocRepo is a repository holding the phase doc and one code file, committed.
func bdocRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.invalid")
	bdocGit(t, dir, "init", "-q", "-b", "main")
	mustMkdir(t, filepath.Join(dir, "specs", "090-demo"))
	mustMkdir(t, filepath.Join(dir, "pkg"))
	mustWrite(t, filepath.Join(dir, filepath.FromSlash(bdocRel)), "# Phase 1\n\n- [ ] alpha\n")
	mustWrite(t, filepath.Join(dir, "pkg", "a.go"), "package pkg\n")
	bdocGit(t, dir, "add", "-A")
	bdocGit(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// SC-19: CommitDoc commits exactly the one file — an edited code file in the
// tree and a staged one in the index both stay out of the commit, uncommitted.
func TestCommitDoc_CommitsExactlyTheOneFile(t *testing.T) {
	dir := bdocRepo(t)
	before := bdocGit(t, dir, "rev-parse", "HEAD")
	mustWrite(t, filepath.Join(dir, filepath.FromSlash(bdocRel)), "# Phase 1\n\n- [x] alpha\n")
	mustWrite(t, filepath.Join(dir, "pkg", "a.go"), "package pkg\n\n// edited\n")
	mustWrite(t, filepath.Join(dir, "pkg", "b.go"), "package pkg\n")
	bdocGit(t, dir, "add", "pkg/b.go")

	changed, err := CommitDoc(context.Background(), dir, bdocRel, "docs(specs): record phase 1 progress")
	if err != nil {
		t.Fatalf("CommitDoc: %v", err)
	}
	if !changed {
		t.Fatalf("CommitDoc reported no change for an edited doc")
	}
	if parent := bdocGit(t, dir, "rev-parse", "HEAD~1"); parent != before {
		t.Errorf("the new commit's parent is %s, want the previous HEAD %s", parent, before)
	}
	if files := bdocGit(t, dir, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); files != bdocRel {
		t.Errorf("the commit holds %q, want exactly %s", files, bdocRel)
	}
	if msg := bdocGit(t, dir, "log", "-1", "--format=%s"); msg != "docs(specs): record phase 1 progress" {
		t.Errorf("commit message = %q", msg)
	}
	if got := bdocGit(t, dir, "show", "HEAD:"+bdocRel); !strings.Contains(got, "- [x] alpha") {
		t.Errorf("the committed doc lacks the tick:\n%s", got)
	}
	st := bdocGitRaw(t, dir, "status", "--porcelain")
	if !strings.Contains(st, " M pkg/a.go") || !strings.Contains(st, "A  pkg/b.go") {
		t.Errorf("the other changes did not stay as they were (edited a.go, staged b.go):\n%s", st)
	}
}

// SC-19: nothing changed → changed=false and no commit.
func TestCommitDoc_CleanDocMakesNoCommit(t *testing.T) {
	dir := bdocRepo(t)
	before := bdocGit(t, dir, "rev-parse", "HEAD")
	mustWrite(t, filepath.Join(dir, "pkg", "a.go"), "package pkg\n\n// edited\n")
	changed, err := CommitDoc(context.Background(), dir, bdocRel, "docs(specs): record phase 1 progress")
	if err != nil {
		t.Fatalf("CommitDoc: %v", err)
	}
	if changed {
		t.Errorf("CommitDoc reported a change for an untouched doc")
	}
	if after := bdocGit(t, dir, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved from %s to %s with nothing to commit", before, after)
	}
}

// SC-19: a file git does not track yet (the final phase's specs/<id>/SUMMARY.md)
// is added and committed alone.
func TestCommitDoc_CommitsANewFile(t *testing.T) {
	dir := bdocRepo(t)
	rel := "specs/090-demo/SUMMARY.md"
	mustWrite(t, filepath.Join(dir, filepath.FromSlash(rel)), "# Summary\n")
	mustWrite(t, filepath.Join(dir, "pkg", "c.go"), "package pkg\n")
	changed, err := CommitDoc(context.Background(), dir, rel, "docs(specs): record phase 2 progress")
	if err != nil || !changed {
		t.Fatalf("CommitDoc = %v, %v; want a commit of the new file", changed, err)
	}
	if files := bdocGit(t, dir, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); files != rel {
		t.Errorf("the commit holds %q, want exactly %s", files, rel)
	}
	if st := bdocGit(t, dir, "status", "--porcelain"); !strings.Contains(st, "?? pkg/c.go") {
		t.Errorf("an unrelated untracked file was swept in:\n%s", st)
	}
}

// A path that leaves the worktree, or is absolute, is refused before git runs.
func TestCommitDoc_RefusesPathsOutsideTheWorktree(t *testing.T) {
	dir := bdocRepo(t)
	for _, rel := range []string{"../outside.md", "/etc/passwd", "", "specs/../../x.md"} {
		if _, err := CommitDoc(context.Background(), dir, rel, "docs(specs): x"); err == nil {
			t.Errorf("CommitDoc(%q) = nil error, want a refusal", rel)
		}
	}
}
