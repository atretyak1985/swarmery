package worktree

import (
	"os/exec"
	"strings"
	"testing"
)

// TestBranchTipIntegration pins BranchTip against a real git repo: a branch
// with one commit reports that commit's full SHA, and a branch that was
// never created reports "" with a nil error — the same "missing is not an
// error" shape branchExists already uses, since DeleteRunBranch must never
// let an unresolvable tip block the delete.
func TestBranchTipIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test needs a real git binary; skipped in -short")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}

	repo := t.TempDir()
	git := ExecGit{}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
	} {
		if out, err := git.Run(repo, args...); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	mustWrite(t, repo+"/README.md", "hello\n")
	if out, err := git.Run(repo, "add", "README.md"); err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	if out, err := git.Run(repo, "commit", "-q", "-m", "init"); err != nil {
		t.Fatalf("commit: %v\n%s", err, out)
	}
	if out, err := git.Run(repo, "branch", "swarm/phase-1"); err != nil {
		t.Fatalf("branch: %v\n%s", err, out)
	}
	want, err := git.Run(repo, "rev-parse", "refs/heads/swarm/phase-1")
	if err != nil {
		t.Fatalf("rev-parse: %v", err)
	}
	want = strings.TrimSpace(want)

	m := &Manager{Git: git}

	tip, err := m.BranchTip(repo, "swarm/phase-1")
	if err != nil {
		t.Fatalf("BranchTip(present) error: %v", err)
	}
	if tip != want {
		t.Fatalf("BranchTip(present) = %q, want %q", tip, want)
	}

	tip, err = m.BranchTip(repo, "swarm/phase-missing")
	if err != nil || tip != "" {
		t.Fatalf("BranchTip(absent) = (%q, %v), want (\"\", nil)", tip, err)
	}
}
