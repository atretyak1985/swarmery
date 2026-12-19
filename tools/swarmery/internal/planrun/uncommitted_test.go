package planrun

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A plan directory in the project's repository: its untracked files are named,
// except the run's own output (logs/, SUMMARY.md) and what git ignores; a
// committed plan with only edited tracked files has none.
func TestUntrackedPlanFiles(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, ".gitignore"), "*.bak\n")
	plan := filepath.Join(repo, "specs", "007-thing")
	writeFile(t, filepath.Join(plan, "README.md"), "# plan\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "plan")

	git := worktree.ExecGit{}
	writeFile(t, filepath.Join(plan, "README.md"), "# plan, edited\n")
	if _, files := untrackedPlanFiles(git, repo, plan); len(files) != 0 {
		t.Fatalf("a committed plan with an edited tracked file: got %v, want none", files)
	}

	writeFile(t, filepath.Join(plan, "mockup", "page.html"), "<html>")
	writeFile(t, filepath.Join(plan, "phase-2-more.md"), "# phase 2\n")
	writeFile(t, filepath.Join(plan, "logs", "run-ledger.md"), "ledger")
	writeFile(t, filepath.Join(plan, "SUMMARY.md"), "summary")
	writeFile(t, filepath.Join(plan, "phase-1.md.bak"), "backup")
	writeFile(t, filepath.Join(repo, "other.txt"), "outside the plan")

	rel, files := untrackedPlanFiles(git, repo, plan)
	want := []string{"specs/007-thing/mockup/page.html", "specs/007-thing/phase-2-more.md"}
	if rel != "specs/007-thing" || !reflect.DeepEqual(files, want) {
		t.Fatalf("got dir %q files %v, want dir %q files %v", rel, files, "specs/007-thing", want)
	}
}

// A plan outside the project's repository — the private workspace — is lent to
// its runs and is never refused, even though nothing of it is tracked there.
func TestUntrackedPlanFiles_PlanOutsideProject(t *testing.T) {
	project, workspace := t.TempDir(), t.TempDir()
	gitIn(t, project, "init", "-q")
	gitIn(t, workspace, "init", "-q")
	plan := filepath.Join(workspace, "plans", "x")
	writeFile(t, filepath.Join(plan, "README.md"), "# plan\n")

	if _, files := untrackedPlanFiles(worktree.ExecGit{}, project, plan); len(files) != 0 {
		t.Fatalf("a workspace plan: got %v, want none", files)
	}
	notRepo := filepath.Join(t.TempDir(), "plan")
	writeFile(t, filepath.Join(notRepo, "README.md"), "# plan\n")
	if _, files := untrackedPlanFiles(worktree.ExecGit{}, project, notRepo); len(files) != 0 {
		t.Fatalf("a plan outside any repository: got %v, want none", files)
	}
	if _, files := untrackedPlanFiles(nil, project, plan); len(files) != 0 {
		t.Fatalf("no git seam: got %v, want none", files)
	}
}
