package planhome_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// nnGit runs git in dir with a neutral identity and no user/system config, so a
// developer's signing or hook settings cannot leak into the fixture.
func nnGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

// nnWritePlan puts specs/<name>/README.md under repo (on disk only).
func nnWritePlan(t *testing.T, repo, name string) {
	t.Helper()
	dir := filepath.Join(repo, "specs", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nnCommitPlan writes specs/<name>/ and commits it on the current branch.
func nnCommitPlan(t *testing.T, repo, name string) {
	t.Helper()
	nnWritePlan(t, repo, name)
	nnGit(t, repo, "add", "specs/"+name)
	nnGit(t, repo, "commit", "-q", "-m", "plan "+name)
}

// nnRepo is a git repository on branch main, published to a bare "origin"
// (origin/HEAD → main), whose first commit holds specs/001-first/.
func nnRepo(t *testing.T) string {
	t.Helper()
	parent := t.TempDir()
	upstream := filepath.Join(parent, "origin.git")
	repo := filepath.Join(parent, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	nnGit(t, parent, "init", "-q", "--bare", "-b", "main", upstream)
	nnGit(t, repo, "init", "-q", "-b", "main")
	nnCommitPlan(t, repo, "001-first")
	nnGit(t, repo, "remote", "add", "origin", upstream)
	nnGit(t, repo, "push", "-q", "-u", "origin", "main")
	nnGit(t, repo, "remote", "set-head", "origin", "main")
	return repo
}

func nnNext(t *testing.T, repo string) int {
	t.Helper()
	h, err := planhome.Resolve(repo)
	if err != nil {
		t.Fatalf("Resolve(%s): %v", repo, err)
	}
	n, err := planhome.NextNumber(h)
	if err != nil {
		t.Fatalf("NextNumber: %v", err)
	}
	return n
}

// SC-13: a repository with no plan dirs anywhere starts numbering at 1.
func TestNextNumber_SC13_EmptyHomeStartsAtOne(t *testing.T) {
	repo := t.TempDir()
	nnGit(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nnGit(t, repo, "add", "README.md")
	nnGit(t, repo, "commit", "-q", "-m", "init")

	if got := nnNext(t, repo); got != 1 {
		t.Errorf("NextNumber = %d, want 1", got)
	}
}

// SC-13: local plan dirs count — uncommitted ones too — and anything under
// specs/ that is not an NNN-slug dir is ignored.
func TestNextNumber_SC13_LocalDirsCount(t *testing.T) {
	repo := nnRepo(t)
	nnWritePlan(t, repo, "004-local-draft") // on disk, never committed
	nnWritePlan(t, repo, "notes")           // not a plan dir
	nnWritePlan(t, repo, "12-two-digits")   // not a plan dir (number under 3 digits)
	if err := os.WriteFile(filepath.Join(repo, "specs", "constitution.md"), []byte("# C\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := nnNext(t, repo); got != 5 {
		t.Errorf("NextNumber = %d, want 5 (one past local 004)", got)
	}
}

// SC-13: a plan already on the default branch counts even when the checked-out
// branch does not have it.
func TestNextNumber_SC13_DefaultBranchCounts(t *testing.T) {
	repo := nnRepo(t)
	nnGit(t, repo, "branch", "work") // forked before 007 lands on main
	nnCommitPlan(t, repo, "007-on-main")
	nnGit(t, repo, "push", "-q", "origin", "main")
	nnGit(t, repo, "checkout", "-q", "work")
	if _, err := os.Stat(filepath.Join(repo, "specs", "007-on-main")); !os.IsNotExist(err) {
		t.Fatalf("fixture: specs/007-on-main must be absent from the working tree, stat err = %v", err)
	}

	if got := nnNext(t, repo); got != 8 {
		t.Errorf("NextNumber = %d, want 8 (one past 007 on the default branch)", got)
	}
}

// SC-13: a plan on an unmerged plan/* branch counts even though neither the
// working tree nor the default branch has it.
func TestNextNumber_SC13_UnmergedPlanBranchCounts(t *testing.T) {
	repo := nnRepo(t)
	nnGit(t, repo, "checkout", "-q", "-b", "plan/009-pending")
	nnCommitPlan(t, repo, "009-pending")
	nnGit(t, repo, "push", "-q", "origin", "plan/009-pending")
	nnGit(t, repo, "checkout", "-q", "main")
	if _, err := os.Stat(filepath.Join(repo, "specs", "009-pending")); !os.IsNotExist(err) {
		t.Fatalf("fixture: specs/009-pending must be absent from the working tree, stat err = %v", err)
	}

	if got := nnNext(t, repo); got != 10 {
		t.Errorf("NextNumber = %d, want 10 (one past plan/009-pending)", got)
	}
}

// SC-13: the number is one past the largest across all three sources, not the
// first one found.
func TestNextNumber_SC13_MaxAcrossAllSources(t *testing.T) {
	repo := nnRepo(t)
	nnGit(t, repo, "branch", "work")
	nnCommitPlan(t, repo, "007-on-main")
	nnGit(t, repo, "push", "-q", "origin", "main")

	nnGit(t, repo, "checkout", "-q", "-b", "plan/011-pending")
	nnCommitPlan(t, repo, "011-pending")
	nnGit(t, repo, "push", "-q", "origin", "plan/011-pending")

	nnGit(t, repo, "checkout", "-q", "work")
	nnWritePlan(t, repo, "003-local-draft")

	if got := nnNext(t, repo); got != 12 {
		t.Errorf("NextNumber = %d, want 12 (local 003, main 007, plan/011 → 011 + 1)", got)
	}
}
