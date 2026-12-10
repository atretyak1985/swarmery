package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestDefaultRoot_PlatformSplit pins the build-tag split in root_darwin.go /
// root_other.go: on darwin, DefaultRoot is LegacyDefaultRoot suffixed with
// ".noindex" (the mechanism the spike in phase-6-spotlight-worktrees.md
// proved actually excludes a directory from Spotlight on this macOS); off
// darwin there is nothing to exclude, so the two stay identical.
func TestDefaultRoot_PlatformSplit(t *testing.T) {
	if runtime.GOOS == "darwin" {
		if DefaultRoot != LegacyDefaultRoot+".noindex" {
			t.Fatalf("darwin DefaultRoot = %q, want %q", DefaultRoot, LegacyDefaultRoot+".noindex")
		}
		return
	}
	if DefaultRoot != LegacyDefaultRoot {
		t.Fatalf("non-darwin DefaultRoot = %q, want it == LegacyDefaultRoot %q", DefaultRoot, LegacyDefaultRoot)
	}
}

// TestManager_LegacyRootDir covers both branches of LegacyRootDir: the
// default-Root case (used by the daemon's real wiring) resolves under $HOME,
// and an explicit Root — a caller that never used the default — has no
// legacy path to reconcile.
func TestManager_LegacyRootDir(t *testing.T) {
	m := &Manager{Git: ExecGit{}}
	got, err := m.LegacyRootDir()
	if err != nil {
		t.Fatalf("LegacyRootDir: %v", err)
	}
	if !strings.HasSuffix(got, filepath.FromSlash(LegacyDefaultRoot)) {
		t.Fatalf("LegacyRootDir = %q, want suffix %q", got, LegacyDefaultRoot)
	}

	explicit := &Manager{Git: ExecGit{}, Root: t.TempDir()}
	got, err = explicit.LegacyRootDir()
	if err != nil {
		t.Fatalf("LegacyRootDir (explicit Root): %v", err)
	}
	if got != "" {
		t.Fatalf("LegacyRootDir with explicit Root = %q, want \"\"", got)
	}
}

// TestAcquire_LeavesNoUntrackedFile proves the ".noindex" directory-name
// mechanism needs no marker file written INTO the worktree (unlike
// .metadata_never_index, which the spike also showed does not work on this
// macOS anyway) — so a freshly acquired worktree is clean under its own
// `git status --porcelain`.
func TestAcquire_LeavesNoUntrackedFile(t *testing.T) {
	if testing.Short() {
		t.Skip("needs a real git binary; skipped in -short")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}

	repo := t.TempDir()
	git := ExecGit{}
	run := func(args ...string) string {
		t.Helper()
		out, err := git.Run(repo, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	run("init", "-q", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	mustWrite(t, filepath.Join(repo, "README.md"), "hello\n")
	run("add", "README.md")
	run("commit", "-q", "-m", "init")

	m := &Manager{Git: git, Root: filepath.Join(t.TempDir(), "wts.noindex")}
	a, err := m.Acquire(repo, "proj", "T-clean001")
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}

	status, err := git.Run(a.Path, "status", "--porcelain")
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	if strings.TrimSpace(status) != "" {
		t.Fatalf("git status --porcelain not empty in fresh worktree:\n%s", status)
	}
}

// TestAcquire_ExcludedFromSpotlight is the live check the phase doc asks
// for: a worktree acquired under a ".noindex"-suffixed root is never
// surfaced by mdfind. Darwin-only, needs mdfind/mdutil, and indexing lags
// real time — skipped everywhere that cannot afford to wait for it.
func TestAcquire_ExcludedFromSpotlight(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Spotlight exclusion is darwin-only")
	}
	if testing.Short() {
		t.Skip("polls mdfind for real; skipped in -short")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	if _, err := exec.LookPath("mdfind"); err != nil {
		t.Skip("mdfind not on PATH")
	}

	home := t.TempDir() // HOME override so the root really lands under $HOME/.noindex
	t.Setenv("HOME", home)

	repo := filepath.Join(home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	git := ExecGit{}
	run := func(args ...string) string {
		t.Helper()
		out, err := git.Run(repo, args...)
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	run("init", "-q", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	mustWrite(t, filepath.Join(repo, "README.md"), "hello\n")
	run("add", "README.md")
	run("commit", "-q", "-m", "init")

	m := &Manager{Git: git} // Root "" => resolveRoot() under the overridden $HOME
	a, err := m.Acquire(repo, "proj", "T-spotlight001")
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if !strings.Contains(a.Path, ".noindex") {
		t.Fatalf("worktree path %q does not contain .noindex", a.Path)
	}

	token := "spotlighttesttoken001"
	mustWrite(t, filepath.Join(a.Path, "token.txt"), token+"\n")

	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		out, _ := exec.Command("mdfind", "-onlyin", a.Path, token).CombinedOutput()
		if strings.Contains(string(out), "token.txt") {
			t.Fatalf("mdfind found the excluded worktree's file:\n%s", out)
		}
		time.Sleep(5 * time.Second)
	}
}
