package phaserun

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// driftRepo is a repository whose main checkout sits on main and a linked
// worktree on the run branch swarm/phase-1, both at one base commit. git runs a
// git command in dir and returns its trimmed output.
func driftRepo(t *testing.T) (wt string, git func(dir string, args ...string) string) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	wt = filepath.Join(root, "wt")
	git = func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git(repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(repo, "add", ".")
	git(repo, "commit", "-q", "-m", "base")
	git(repo, "worktree", "add", "-q", "-b", "swarm/phase-1", wt)
	return wt, git
}

func commitIn(t *testing.T, git func(string, ...string) string, wt, name string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(wt, name), []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(wt, "add", name)
	git(wt, "commit", "-q", "-m", "work: "+name)
	return git(wt, "rev-parse", "HEAD")
}

func TestBranchDriftSameBranchRecordsNothing(t *testing.T) {
	wt, git := driftRepo(t)
	commitIn(t, git, wt, "b.txt")
	res := checkBranchDrift(worktree.ExecGit{}, wt, "swarm/phase-1")
	if res.Outcome != DriftNone {
		t.Fatalf("same branch: %+v, want no drift", res)
	}
}

func TestBranchDriftDescendantBranchFastForwards(t *testing.T) {
	wt, git := driftRepo(t)
	commitIn(t, git, wt, "b.txt")
	git(wt, "checkout", "-q", "-b", "feat/blueprint-state-based-sales-tax")
	tip := commitIn(t, git, wt, "c.txt")

	res := checkBranchDrift(worktree.ExecGit{}, wt, "swarm/phase-1")
	if res.Outcome != DriftFastForwarded || res.From != "feat/blueprint-state-based-sales-tax" {
		t.Fatalf("descendant branch: %+v, want fast-forward from the feature branch", res)
	}
	if got := git(wt, "rev-parse", "swarm/phase-1"); got != tip {
		t.Errorf("run branch at %s, want the executor's tip %s", got, tip)
	}
	if got := git(wt, "symbolic-ref", "--short", "HEAD"); got != "swarm/phase-1" {
		t.Errorf("worktree on %q, want back on the run branch", got)
	}
	if !strings.Contains(res.Detail(), "feat/blueprint-state-based-sales-tax → swarm/phase-1 (fast-forward)") {
		t.Errorf("detail = %q", res.Detail())
	}
}

func TestBranchDriftDetachedDescendantFastForwards(t *testing.T) {
	wt, git := driftRepo(t)
	git(wt, "checkout", "-q", "--detach")
	tip := commitIn(t, git, wt, "d.txt")

	res := checkBranchDrift(worktree.ExecGit{}, wt, "swarm/phase-1")
	if res.Outcome != DriftFastForwarded || !strings.HasPrefix(tip, res.From) {
		t.Fatalf("detached descendant: %+v, want fast-forward from the commit id", res)
	}
	if got := git(wt, "rev-parse", "swarm/phase-1"); got != tip {
		t.Errorf("run branch at %s, want %s", got, tip)
	}
	if got := git(wt, "symbolic-ref", "--short", "HEAD"); got != "swarm/phase-1" {
		t.Errorf("worktree on %q, want back on the run branch", got)
	}
}

func TestBranchDriftDivergedMovesNothing(t *testing.T) {
	wt, git := driftRepo(t)
	runTip := commitIn(t, git, wt, "b.txt")
	git(wt, "checkout", "-q", "-b", "other", "main")
	commitIn(t, git, wt, "e.txt")

	res := checkBranchDrift(worktree.ExecGit{}, wt, "swarm/phase-1")
	if res.Outcome != DriftDiverged || res.From != "other" || res.RunBranch != "swarm/phase-1" {
		t.Fatalf("diverged: %+v, want diverged naming both branches", res)
	}
	if got := git(wt, "rev-parse", "swarm/phase-1"); got != runTip {
		t.Errorf("run branch moved to %s, want it left at %s", got, runTip)
	}
	if got := git(wt, "symbolic-ref", "--short", "HEAD"); got != "other" {
		t.Errorf("worktree switched to %q, want it left on other", got)
	}
}

// The run's end: a fast-forward is recorded on the run; a divergence raises a
// branch-drift decision naming both branches.
func TestBranchDriftStageRecordsAndRaises(t *testing.T) {
	db, taskID, p1, _ := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.Git = worktree.ExecGit{}
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}

	wt, git := driftRepo(t)
	commitIn(t, git, wt, "b.txt")
	git(wt, "checkout", "-q", "-b", "feat/x")
	commitIn(t, git, wt, "c.txt")
	s.branchDriftStage(p1, info, "uuid-1", worktree.Acquired{Path: wt, Branch: "swarm/phase-1"})
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM run_events WHERE subject_id = ? AND kind = ?`, p1, EventBranchDrift).Scan(&n)
	if n != 1 {
		t.Fatalf("branch_drift events = %d, want 1", n)
	}

	wt2, git2 := driftRepo(t)
	commitIn(t, git2, wt2, "b.txt")
	git2(wt2, "checkout", "-q", "-b", "other", "main")
	commitIn(t, git2, wt2, "e.txt")
	s.branchDriftStage(p1, info, "uuid-2", worktree.Acquired{Path: wt2, Branch: "swarm/phase-1"})
	ds, err := store.ListTaskDecisions(db, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v; want one branch-drift decision", ds, err)
	}
	if !strings.Contains(ds[0].Question, "other") || !strings.Contains(ds[0].Question, "swarm/phase-1") {
		t.Errorf("question = %q, want both branches named", ds[0].Question)
	}
	var rec struct {
		BranchDrift bool `json:"branchDrift"`
	}
	_ = json.Unmarshal([]byte(ds[0].GuardJSON), &rec)
	if !rec.BranchDrift || !strings.Contains(ds[0].GuardJSON, DecisionKindBranchDrift) {
		t.Errorf("guard_json = %s, want the branch-drift kind", ds[0].GuardJSON)
	}
}
