package wtjanitor

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The janitor may only ever touch the two kinds of worktree doc.go names: the
// harness's isolated-subagent checkouts and the daemon's own task checkouts.
// An operator's feature worktree is neither, wherever it lives — on
// 2026-09-28 one under <repo>/.claude/worktrees was removed five times as
// "redundant" because its branch was pushed.
func TestAgentOwned(t *testing.T) {
	const repo = "/repo"
	const daemon = "/home/u/.swarmery/worktrees"
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"harness subagent worktree", "/repo/.claude/worktrees/agent-a5522fbe9cf1e1c0c", true},
		{"daemon task worktree", "/home/u/.swarmery/worktrees/swarmery/plan-308", true},
		{"operator feature worktree under .claude/worktrees", "/repo/.claude/worktrees/account-switch-estate", false},
		{"agent- name whose id is not hex", "/repo/.claude/worktrees/agent-notes", false},
		{"bare agent- name", "/repo/.claude/worktrees/agent-", false},
		{"agent- name outside .claude/worktrees", "/repo/agent-a1b2", false},
		{"agent- dir of another repository", "/other/.claude/worktrees/agent-a1b2", false},
		{"a directory below an agent worktree", "/repo/.claude/worktrees/agent-a1b2/sub", false},
		{"the daemon root itself", "/home/u/.swarmery/worktrees", false},
		{"a sibling sharing the daemon root's prefix", "/home/u/.swarmery/worktrees-old/x", false},
		{"a worktree anywhere else", "/home/u/src/scratch", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := agentOwned(repo, daemon, c.path); got != c.want {
				t.Errorf("agentOwned(%q) = %v, want %v", c.path, got, c.want)
			}
		})
	}
}

// With no daemon root known, only the harness rule applies: a path that merely
// looks like a daemon checkout is not owned.
func TestAgentOwned_NoDaemonRootOwnsOnlyHarnessWorktrees(t *testing.T) {
	if agentOwned("/repo", "", "/home/u/.swarmery/worktrees/swarmery/plan-308") {
		t.Error("a daemon-shaped path was owned with no daemon root configured")
	}
	if !agentOwned("/repo", "", "/repo/.claude/worktrees/agent-ab12") {
		t.Error("a harness worktree was not owned with no daemon root configured")
	}
}

// git prints the path it stored, which on macOS is often the resolved form
// (/private/var/…) of a repository the database knows by its symlinked form
// (/var/…). Ownership must survive that.
func TestAgentOwned_ResolvesSymlinks(t *testing.T) {
	real := t.TempDir()
	agentDir := filepath.Join(real, ".claude", "worktrees", "agent-ab12")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "repo-link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if !agentOwned(link, "", agentDir) {
		t.Errorf("agentOwned(%q via %q) = false, want true", agentDir, link)
	}
	if !agentOwned(real, "", filepath.Join(link, ".claude", "worktrees", "agent-ab12")) {
		t.Error("the symlinked spelling of an agent worktree was not owned")
	}
}

// SC-17: the mirror of a default branch and an open plan PR's working copy
// (internal/planstate, <data>/mirrors/…) are never the janitor's — not even
// when the daemon root is configured as the whole data dir, which would put
// them strictly below it.
func TestAgentOwned_NeverOwnsPlanMirrors(t *testing.T) {
	for _, daemon := range []string{"/home/u/.swarmery", "/home/u/.swarmery/worktrees.noindex"} {
		for _, p := range []string{
			"/home/u/.swarmery/mirrors/0123456789ab",
			"/home/u/.swarmery/mirrors/0123456789ab-plan-003-bulk-export",
		} {
			if agentOwned("/repo", daemon, p) {
				t.Errorf("agentOwned(daemon %s, %s) = true, want a mirror never owned", daemon, p)
			}
		}
	}
	// The rule is about the mirrors dir, not the data dir: a daemon checkout
	// beside it is still the janitor's.
	if !agentOwned("/repo", "/home/u/.swarmery", "/home/u/.swarmery/worktrees/acme/plan-7") {
		t.Error("a daemon checkout beside the mirrors stopped being owned")
	}
}

// SC-17: the janitor's listing marks a real mirror worktree Foreign — never
// observed, classified or offered for removal.
func TestInspect_MirrorIsForeign(t *testing.T) {
	base := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Janitor Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "janitor@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "Janitor Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "janitor@example.test")
	repo := filepath.Join(base, "repo")
	mirrorGit(t, base, "init", "-q", "-b", "main", repo)
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mirrorGit(t, repo, "add", "-A")
	mirrorGit(t, repo, "commit", "-q", "-m", "seed")
	dataDir := filepath.Join(base, "home", ".swarmery")
	mirror := filepath.Join(dataDir, "mirrors", "0123456789ab")
	if err := os.MkdirAll(filepath.Dir(mirror), 0o755); err != nil {
		t.Fatal(err)
	}
	mirrorGit(t, repo, "worktree", "add", "-q", "--detach", mirror, "HEAD")

	s := &Service{DaemonRoot: dataDir}
	wts, err := RepoGit{}.Inspect(repo, nil, func(p string) bool { return s.isAgentOwned(repo, p) })
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, wt := range wts {
		if wt.IsMain {
			continue
		}
		found = true
		if !wt.Foreign {
			t.Errorf("the mirror %s is listed as the janitor's: %+v", wt.Path, wt)
		}
	}
	if !found {
		t.Fatal("git listed no mirror worktree")
	}
}

func mirrorGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v (in %s): %v\n%s", args, dir, err, out)
	}
}
