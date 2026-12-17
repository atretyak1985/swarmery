package planhome

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitRepo makes a real git repository and writes the given .gitignore body
// ("" = none). These tests need git on PATH: EnsureIgnored asks git first.
func gitRepo(t *testing.T, gitignore string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is required for the EnsureIgnored tests: %v", err)
	}
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-q", dir)
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if gitignore != "" {
		writeFile(t, filepath.Join(dir, ".gitignore"), gitignore)
	}
	return dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// SC-14: the micro-plan tree a caller gets from the service namespace.
func TestServiceWorkspace_SC14_IsTheWorkspaceSubtree(t *testing.T) {
	if got, want := ServiceWorkspace("/p"), filepath.Join("/p", ".swarmery", "workspace"); got != want {
		t.Fatalf("ServiceWorkspace = %q, want %q", got, want)
	}
}

// SC-14: a real repository gets ".swarmery/" appended exactly once.
func TestEnsureIgnored_SC14_AppendsOnceInARealRepo(t *testing.T) {
	repo := gitRepo(t, "node_modules/\n")
	for i := 0; i < 2; i++ {
		if err := EnsureIgnored(repo); err != nil {
			t.Fatalf("EnsureIgnored #%d: %v", i+1, err)
		}
	}
	if got, want := readFile(t, filepath.Join(repo, ".gitignore")), "node_modules/\n.swarmery/\n"; got != want {
		t.Fatalf(".gitignore = %q, want %q", got, want)
	}
}

// SC-14: a broader pattern that already ignores the dir leaves .gitignore alone.
func TestEnsureIgnored_SC14_BroaderPatternIsANoOp(t *testing.T) {
	repo := gitRepo(t, ".*\n")
	appended, err := EnsureIgnoredReport(repo)
	if err != nil {
		t.Fatal(err)
	}
	if appended {
		t.Fatal("appended although `.*` already ignores .swarmery/")
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != ".*\n" {
		t.Fatalf(".gitignore changed: %q", got)
	}
}

// SC-14: a repository with no .gitignore gets one.
func TestEnsureIgnored_SC14_CreatesAMissingGitignore(t *testing.T) {
	repo := gitRepo(t, "")
	if err := EnsureIgnored(repo); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != ".swarmery/\n" {
		t.Fatalf(".gitignore = %q", got)
	}
}

// SC-14: a project registered at a subdir of a repository is ignored through
// the repository root's .gitignore.
func TestEnsureIgnored_SC14_SubdirProjectWritesTheRepoRootGitignore(t *testing.T) {
	repo := gitRepo(t, "build\n")
	sub := filepath.Join(repo, "apps", "web")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureIgnored(sub); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != "build\n.swarmery/\n" {
		t.Fatalf("repo .gitignore = %q", got)
	}
	if _, err := os.Stat(filepath.Join(sub, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf("a .gitignore was written in the subdir: %v", err)
	}
}

// SC-14: outside any git repository nothing is written.
func TestEnsureIgnored_SC14_OutsideARepoIsANoOp(t *testing.T) {
	dir := t.TempDir()
	appended, err := EnsureIgnoredReport(dir)
	if err != nil || appended {
		t.Fatalf("EnsureIgnoredReport = (%v, %v), want (false, nil)", appended, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf(".gitignore written outside a repository: %v", err)
	}
}

// SC-14: when git cannot read the repository, an existing entry naming the dir
// is still recognised and a missing one is still appended on its own line.
func TestEnsureIgnored_SC14_FallsBackToReadingTheGitignore(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"build", "build\n.swarmery/\n"},
		{"/.swarmery\n", "/.swarmery\n"},
		{".swarmery/**\n", ".swarmery/**\n"},
	} {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil { // unreadable to git
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, ".gitignore"), tc.body)
		if err := EnsureIgnored(dir); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dir, ".gitignore")); got != tc.want {
			t.Errorf("body %q → %q, want %q", tc.body, got, tc.want)
		}
	}
}

func TestEnsureIgnored_RequiresAPath(t *testing.T) {
	if err := EnsureIgnored("  "); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("err = %v, want a required-path error", err)
	}
}
