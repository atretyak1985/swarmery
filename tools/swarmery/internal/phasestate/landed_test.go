package phasestate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// These run against a REAL temp repository: AlreadyLanded's whole job is to read
// git correctly, and its answer is what DeleteRunBranch force-deletes on.

const runBranch = "swarm/phase-7"

// gitT runs git in dir with the environment pinned, so the developer's own
// gitconfig (signing, default branch, hooks) cannot decide whether this passes.
func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=swarmery-test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=swarmery-test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir, msg string) {
	t.Helper()
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-qm", msg)
}

// newRepo is main with one commit, and the run branch forked from it carrying
// two commits (a changed file, a new file with an awkward name, a deleted file).
// It ends checked out on main, as the daemon sees it.
func newRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitT(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "README.md", "base\n")
	write(t, repo, "gone.txt", "to be deleted\n")
	commitAll(t, repo, "base")

	gitT(t, repo, "checkout", "-q", "-b", runBranch)
	write(t, repo, "README.md", "base\nfeature\n")
	commitAll(t, repo, "feature: readme")
	write(t, repo, "dir/a[1] é.txt", "awkward\n")
	if err := os.Remove(filepath.Join(repo, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, repo, "feature: awkward file, drop gone.txt")
	gitT(t, repo, "checkout", "-q", "main")
	return repo
}

// squashInto lands the run branch on main as ONE new commit, the way a
// squash-merged PR does: the branch's own commits never become ancestors.
func squashInto(t *testing.T, repo string) {
	t.Helper()
	gitT(t, repo, "merge", "-q", "--squash", runBranch)
	gitT(t, repo, "commit", "-qm", "squash: feature (#1)")
}

func landed(t *testing.T, repo, defaultRef string) bool {
	t.Helper()
	ok, err := AlreadyLanded(worktree.ExecGit{}, repo, runBranch, defaultRef)
	if err != nil {
		t.Fatalf("AlreadyLanded: %v", err)
	}
	return ok
}

func TestAlreadyLanded_BranchEqualsDefault(t *testing.T) {
	repo := t.TempDir()
	gitT(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "README.md", "base\n")
	commitAll(t, repo, "base")
	gitT(t, repo, "branch", runBranch)
	if !landed(t, repo, "main") {
		t.Error("a branch at the default branch's tip is not landed")
	}
	// Behind the default branch is landed too: it changed nothing of its own.
	write(t, repo, "later.txt", "later\n")
	commitAll(t, repo, "later on main")
	if !landed(t, repo, "main") {
		t.Error("a branch behind the default branch is not landed")
	}
}

func TestAlreadyLanded_SquashMerged(t *testing.T) {
	repo := newRepo(t)
	if landed(t, repo, "main") {
		t.Fatal("landed before the squash")
	}
	squashInto(t, repo)
	if !landed(t, repo, "main") {
		t.Error("a squash-merged branch is not landed")
	}
	// Unrelated work on main afterwards does not change the answer.
	write(t, repo, "other.txt", "unrelated\n")
	commitAll(t, repo, "unrelated")
	if !landed(t, repo, "main") {
		t.Error("unrelated work on main un-landed the branch")
	}
}

func TestAlreadyLanded_UnmergedChange(t *testing.T) {
	repo := newRepo(t)
	squashInto(t, repo)
	// The branch moves on after the squash: that commit is on no other branch.
	gitT(t, repo, "checkout", "-q", runBranch)
	write(t, repo, "README.md", "base\nfeature\nafter the squash\n")
	commitAll(t, repo, "feature: more")
	gitT(t, repo, "checkout", "-q", "main")
	if landed(t, repo, "main") {
		t.Error("a branch with a change main lacks reads as landed")
	}
}

// TestAlreadyLanded_LaterEditReadsAsUnlanded: main edited a file the branch
// changed after the squash. The content no longer matches, so the answer is
// "not landed" — over-cautious, never a delete of unlanded work.
func TestAlreadyLanded_LaterEditReadsAsUnlanded(t *testing.T) {
	repo := newRepo(t)
	squashInto(t, repo)
	write(t, repo, "README.md", "base\nfeature\nedited on main\n")
	commitAll(t, repo, "edit on main")
	if landed(t, repo, "main") {
		t.Error("a file main changed again reads as landed")
	}
}

// TestAlreadyLanded_AwkwardNameIsCompared: a quoted or glob-looking name must
// still be compared — a name that matched nothing would read as landed.
func TestAlreadyLanded_AwkwardNameIsCompared(t *testing.T) {
	repo := newRepo(t)
	// Land everything except the awkward file.
	gitT(t, repo, "checkout", "-q", runBranch, "--", "README.md")
	gitT(t, repo, "rm", "-q", "gone.txt")
	commitAll(t, repo, "partial land")
	if landed(t, repo, "main") {
		t.Error("the awkward file was not compared")
	}
}

func TestAlreadyLanded_Errors(t *testing.T) {
	repo := newRepo(t)
	g := worktree.ExecGit{}
	if _, err := AlreadyLanded(nil, repo, runBranch, "main"); err == nil {
		t.Error("nil git: want an error")
	}
	if _, err := AlreadyLanded(g, repo, "", "main"); err == nil {
		t.Error("no branch: want an error")
	}
	if _, err := AlreadyLanded(g, repo, "-x", "main"); err == nil {
		t.Error("option-shaped ref: want an error")
	}
	if ok, err := AlreadyLanded(g, repo, "swarm/phase-404", "main"); err == nil || ok {
		t.Errorf("missing branch: (%v, %v), want an error", ok, err)
	}
	// No common ancestor.
	gitT(t, repo, "checkout", "-q", "--orphan", "island")
	write(t, repo, "island.txt", "alone\n")
	commitAll(t, repo, "island")
	gitT(t, repo, "checkout", "-q", "main")
	if ok, err := AlreadyLanded(g, repo, runBranch, "island"); err == nil || ok {
		t.Errorf("unrelated histories: (%v, %v), want an error", ok, err)
	}
}

// failingGit answers merge-base, then fails the first diff — a git that dies
// mid-check must never read as landed.
type failingGit struct{ calls int }

func (g *failingGit) Run(dir string, args ...string) (string, error) {
	g.calls++
	if g.calls == 1 {
		return "abc123\n", nil
	}
	return "", errors.New("boom")
}

func TestAlreadyLanded_GitFailureIsNotLanded(t *testing.T) {
	if ok, err := AlreadyLanded(&failingGit{}, "/repo", runBranch, "main"); err == nil || ok {
		t.Errorf("(%v, %v), want (false, error)", ok, err)
	}
	g := &scriptGit{out: map[string]string{"merge-base": "abc\n", "diff": "a.txt\x00"}, fail: "--literal-pathspecs"}
	if ok, err := AlreadyLanded(g, "/repo", runBranch, "main"); err == nil || ok {
		t.Errorf("second diff failed: (%v, %v), want (false, error)", ok, err)
	}
	g = &scriptGit{out: map[string]string{"merge-base": "\n"}}
	if ok, err := AlreadyLanded(g, "/repo", runBranch, "main"); err == nil || ok {
		t.Errorf("empty merge-base: (%v, %v), want (false, error)", ok, err)
	}
}

// scriptGit answers by the first argument (or fails when an argument equals fail).
type scriptGit struct {
	out  map[string]string
	fail string
}

func (g *scriptGit) Run(dir string, args ...string) (string, error) {
	for _, a := range args {
		if g.fail != "" && a == g.fail {
			return "", errors.New("scripted failure")
		}
	}
	if out, ok := g.out[args[0]]; ok {
		return out, nil
	}
	return "", errors.New("unscripted: " + strings.Join(args, " "))
}

func TestDefaultRef(t *testing.T) {
	repo := newRepo(t)
	g := worktree.ExecGit{}
	if got := DefaultRef(g, repo); got != "main" {
		t.Errorf("no origin: %q, want main", got)
	}
	tip := gitT(t, repo, "rev-parse", "main")
	gitT(t, repo, "update-ref", "refs/remotes/origin/main", tip)
	if got := DefaultRef(g, repo); got != "origin/main" {
		t.Errorf("origin/main exists: %q, want origin/main", got)
	}
	gitT(t, repo, "update-ref", "refs/remotes/origin/trunk", tip)
	gitT(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	if got := DefaultRef(g, repo); got != "origin/trunk" {
		t.Errorf("origin/HEAD → trunk: %q, want origin/trunk", got)
	}
	if got := DefaultRef(nil, repo); got != "" {
		t.Errorf("nil git: %q, want empty", got)
	}
	detached := newRepo(t)
	gitT(t, detached, "checkout", "-q", "--detach", "main")
	if got := DefaultRef(g, detached); got != "" {
		t.Errorf("detached HEAD without origin: %q, want empty", got)
	}
}

// A branch that changed nothing is landed AND says why: nothing to land is not
// the same as work that reached the default branch by another road.
func TestLanded_NoChangesIsNamed(t *testing.T) {
	repo := newRepo(t)
	gitT(t, repo, "branch", "swarm/phase-8", "main")
	res, err := Landed(worktree.ExecGit{}, repo, "swarm/phase-8", "main")
	if err != nil || !res.Landed || !res.NoChanges {
		t.Fatalf("empty branch: %+v err=%v, want landed with no changes", res, err)
	}
	squashInto(t, repo)
	res, err = Landed(worktree.ExecGit{}, repo, runBranch, "main")
	if err != nil || !res.Landed || res.NoChanges {
		t.Fatalf("squashed branch: %+v err=%v, want landed with changes", res, err)
	}
}

func TestRunBranchRef(t *testing.T) {
	repo := newRepo(t)
	git := worktree.ExecGit{}
	if got := RunBranchRef(git, repo, runBranch); got != runBranch {
		t.Errorf("local branch: %q, want %q", got, runBranch)
	}
	// Only the remote-tracking ref is left once the run's worktree is reclaimed.
	gitT(t, repo, "update-ref", "refs/remotes/origin/"+runBranch, runBranch)
	gitT(t, repo, "branch", "-D", runBranch)
	if got := RunBranchRef(git, repo, runBranch); got != "origin/"+runBranch {
		t.Errorf("pushed-only branch: %q, want origin/%s", got, runBranch)
	}
	if ok, err := AlreadyLanded(git, repo, RunBranchRef(git, repo, runBranch), "main"); err != nil || ok {
		t.Errorf("pushed-only unlanded branch: landed=%v err=%v, want false", ok, err)
	}
	// Neither ref: the bare name comes back, and the caller's git call reports it.
	if got := RunBranchRef(git, repo, "swarm/none"); got != "swarm/none" {
		t.Errorf("missing branch: %q", got)
	}
}
