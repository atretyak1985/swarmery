package onboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitProjectConfig is baseConfig with the project dir already a git checkout,
// optionally carrying a .gitignore with the given body ("" = no .gitignore).
func gitProjectConfig(t *testing.T, gitignore string) Config {
	t.Helper()
	cfg := baseConfig(t)
	if err := os.MkdirAll(filepath.Join(cfg.ProjectDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if gitignore != "" {
		if err := os.WriteFile(filepath.Join(cfg.ProjectDir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return cfg
}

func readGitignoreLines(t *testing.T, projectDir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(projectDir, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	return strings.Split(string(raw), "\n")
}

func countLine(lines []string, want string) int {
	n := 0
	for _, l := range lines {
		if strings.TrimSpace(l) == want {
			n++
		}
	}
	return n
}

// SC-14: onboarding a project creates its service dirs under
// <project>/.swarmery/workspace/ — where card micro-plans, logs, metrics and
// session notes now live.
func TestRun_SC14_CreatesServiceDirsUnderTheProject(t *testing.T) {
	cfg := gitProjectConfig(t, "")

	if _, err := Run(cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, sub := range []string{"working", "sessions", "logs", "metrics"} {
		p := filepath.Join(cfg.ProjectDir, ".swarmery", "workspace", sub)
		if info, err := os.Stat(p); err != nil || !info.IsDir() {
			t.Errorf("expected service dir %s (err=%v)", p, err)
		}
	}
}

// SC-14: onboarding a new project no longer creates anything in the separate
// workspace tree.
func TestRun_SC14_CreatesNothingUnderTheWorkspaceRoot(t *testing.T) {
	cfg := gitProjectConfig(t, "")
	if err := os.MkdirAll(cfg.WorkspaceRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := Run(cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}

	entries, err := os.ReadDir(cfg.WorkspaceRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("onboarding wrote into the workspace root: %v", names)
	}
}

// SC-14: the service dir never reaches the project's history — onboarding
// appends `.swarmery/` to an existing .gitignore and keeps what was there.
func TestRun_SC14_AppendsSwarmeryDirToTheGitignore(t *testing.T) {
	cfg := gitProjectConfig(t, "node_modules/\n*.log\n")

	if _, err := Run(cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}

	lines := readGitignoreLines(t, cfg.ProjectDir)
	if countLine(lines, ".swarmery/") != 1 {
		t.Errorf(".gitignore lines = %q, want exactly one `.swarmery/` line", lines)
	}
	for _, kept := range []string{"node_modules/", "*.log"} {
		if countLine(lines, kept) != 1 {
			t.Errorf(".gitignore lost the existing %q line: %q", kept, lines)
		}
	}
}

// SC-14: `.swarmery/` is appended exactly once — re-running onboarding (it is
// idempotent) must not stack a second entry.
func TestRun_SC14_GitignoreEntryIsWrittenExactlyOnceAcrossReruns(t *testing.T) {
	cfg := gitProjectConfig(t, "node_modules/\n")

	for i := 0; i < 2; i++ {
		if _, err := Run(cfg); err != nil {
			t.Fatalf("Run #%d: %v", i+1, err)
		}
	}

	lines := readGitignoreLines(t, cfg.ProjectDir)
	if n := countLine(lines, ".swarmery/"); n != 1 {
		t.Errorf("`.swarmery/` appears %d times after two runs, want 1:\n%q", n, lines)
	}
}

// SC-14: a .gitignore whose last line has no trailing newline gets `.swarmery/`
// on a line of its own, never glued onto the previous pattern.
func TestRun_SC14_GitignoreWithoutTrailingNewlineKeepsItsLastLine(t *testing.T) {
	cfg := gitProjectConfig(t, "build")

	if _, err := Run(cfg); err != nil {
		t.Fatalf("Run: %v", err)
	}

	lines := readGitignoreLines(t, cfg.ProjectDir)
	if countLine(lines, "build") != 1 || countLine(lines, ".swarmery/") != 1 {
		t.Errorf(".gitignore lines = %q, want `build` and `.swarmery/` on separate lines", lines)
	}
}
