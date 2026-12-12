package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newGitWorktree builds a fresh one-commit repo and a linked worktree on a
// throwaway branch, returning (repoDir, worktreeDir). Skips the caller under
// -short or without a git binary, mirroring TestAcquireIntegration.
func newGitWorktree(t *testing.T) (string, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test needs a real git binary; skipped in -short")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	repo := t.TempDir()
	git := ExecGit{}
	run := func(dir string, args ...string) string {
		t.Helper()
		out, err := git.Run(dir, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	run(repo, "init", "-q", "-b", "main")
	run(repo, "config", "user.email", "test@example.com")
	run(repo, "config", "user.name", "Test")
	mustWrite(t, filepath.Join(repo, "README.md"), "hello\n")
	run(repo, "add", "README.md")
	run(repo, "commit", "-q", "-m", "init")

	wt := filepath.Join(t.TempDir(), "wt")
	run(repo, "worktree", "add", "-q", "-b", "swarm/exclude-test", wt)
	return repo, wt
}

// TestLendPlanDocExcludesFromAddA exercises LendPlanDoc against a REAL git
// worktree: a lend must make `git add -A` blind to everything under
// .swarmery/, because the agent contract tells the executor to run exactly
// that command, and a lent doc it swept up would ride the commit into the PR
// and then into the project's main branch (the bloomblum incident this phase
// fixes).
func TestLendPlanDocExcludesFromAddA(t *testing.T) {
	repo, wt := newGitWorktree(t)

	docPath := filepath.Join(repo, "phase-1.md")
	mustWrite(t, docPath, "# Phase 1\n")

	if _, err := LendPlanDoc(wt, docPath); err != nil {
		t.Fatalf("LendPlanDoc: %v", err)
	}

	git := ExecGit{}
	if out, err := git.Run(wt, "status", "--porcelain"); err != nil {
		t.Fatalf("git status --porcelain: %v\n%s", err, out)
	} else if strings.TrimSpace(out) != "" {
		t.Fatalf("git status --porcelain not empty right after a lend:\n%s", out)
	}

	mustWrite(t, filepath.Join(wt, "feature.txt"), "work\n")
	if out, err := git.Run(wt, "add", "-A"); err != nil {
		t.Fatalf("git add -A: %v\n%s", err, out)
	}
	out, err := git.Run(wt, "diff", "--cached", "--name-only")
	if err != nil {
		t.Fatalf("git diff --cached --name-only: %v\n%s", err, out)
	}
	staged := strings.Split(strings.TrimSpace(out), "\n")
	for _, name := range staged {
		if strings.HasPrefix(name, ".swarmery/") {
			t.Fatalf("git add -A staged a lent file under .swarmery/: %s\nall staged:\n%s", name, out)
		}
	}
	if !strings.Contains(out, "feature.txt") {
		t.Fatalf("git add -A did not stage the real file; staged:\n%s", out)
	}
}

// TestEnsureLentExcludedIsIdempotent calls it twice (as a re-lend, or a second
// run reusing the same worktree, would) and requires exactly one copy of each
// exclude line — never a duplicate pile-up, never a dropped line.
func TestEnsureLentExcludedIsIdempotent(t *testing.T) {
	_, wt := newGitWorktree(t)

	if err := ensureLentExcluded(wt); err != nil {
		t.Fatalf("ensureLentExcluded (1st): %v", err)
	}
	if err := ensureLentExcluded(wt); err != nil {
		t.Fatalf("ensureLentExcluded (2nd): %v", err)
	}

	git := ExecGit{}
	out, err := git.Run(wt, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		t.Fatalf("git rev-parse --git-path info/exclude: %v\n%s", err, out)
	}
	excludePath := strings.TrimSpace(out)
	data, err := os.ReadFile(excludePath)
	if err != nil {
		t.Fatalf("read %s: %v", excludePath, err)
	}
	lines := strings.Split(string(data), "\n")
	for _, want := range LentExcludeLines {
		n := 0
		for _, l := range lines {
			if l == want {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("line %q appears %d times in %s, want exactly 1:\n%s", want, n, excludePath, data)
		}
	}
}

// TestEnsureLentExcludedPreservesExistingLines never rewrites a line the
// project (or the user) already put in info/exclude.
func TestEnsureLentExcludedPreservesExistingLines(t *testing.T) {
	_, wt := newGitWorktree(t)

	git := ExecGit{}
	out, err := git.Run(wt, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		t.Fatalf("git rev-parse --git-path info/exclude: %v\n%s", err, out)
	}
	excludePath := strings.TrimSpace(out)
	mustMkdir(t, filepath.Dir(excludePath))
	mustWrite(t, excludePath, "/some-other-ignore\n")

	if err := ensureLentExcluded(wt); err != nil {
		t.Fatalf("ensureLentExcluded: %v", err)
	}

	data, err := os.ReadFile(excludePath)
	if err != nil {
		t.Fatalf("read %s: %v", excludePath, err)
	}
	if !strings.Contains(string(data), "/some-other-ignore") {
		t.Fatalf("ensureLentExcluded dropped a pre-existing line; got:\n%s", data)
	}
	for _, want := range LentExcludeLines {
		if !strings.Contains(string(data), want) {
			t.Fatalf("ensureLentExcluded did not add %q; got:\n%s", want, data)
		}
	}
}

// TestEnsureLentExcludedWithoutGitLogsNotFails: LendPlanDoc is called against
// plain, non-git temp dirs all over the existing test suite (see
// TestLendPlanDocPutsItInsideTheWorktree). ensureLentExcluded must fail loudly
// enough for its own test, but LendPlanDoc must swallow that failure — never
// turn a working lend into an error just because info/exclude could not be
// touched.
func TestEnsureLentExcludedWithoutGitLogsNotFails(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	wt := t.TempDir() // not a git repository at all
	if err := ensureLentExcluded(wt); err == nil {
		t.Fatal("ensureLentExcluded on a non-git dir should report an error")
	}

	doc := filepath.Join(t.TempDir(), "phase-1.md")
	mustWrite(t, doc, "# Phase 1\n")
	if _, err := LendPlanDoc(wt, doc); err != nil {
		t.Fatalf("LendPlanDoc must not fail when the exclude step cannot run: %v", err)
	}
}
