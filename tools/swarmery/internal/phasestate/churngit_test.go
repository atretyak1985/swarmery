package phasestate

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// newRepo (landed_test.go) gives a run branch (swarm/phase-7) forked from main
// whose own two commits touch README.md (and add/remove other files), never
// go.mod.

func churnDecision(file string) Facts {
	return Facts{
		RunBranch: runBranch,
		Decision:  &Decision{ID: "D-9", Source: DecisionSourceStop, Churn: &ChurnFacts{File: file}},
	}
}

func TestApplyChurnGit_OwnCommitsTouchTrue(t *testing.T) {
	repo := newRepo(t)
	f := ApplyChurnGit(churnDecision("README.md"), worktree.ExecGit{}, repo, "main")
	if touch := f.Decision.Churn.OwnCommitsTouch; touch == nil || !*touch {
		t.Errorf("OwnCommitsTouch = %v, want true (the run branch's own commit changes README.md)", touch)
	}
}

func TestApplyChurnGit_OwnCommitsTouchFalse(t *testing.T) {
	repo := newRepo(t)
	f := ApplyChurnGit(churnDecision("untouched.txt"), worktree.ExecGit{}, repo, "main")
	if touch := f.Decision.Churn.OwnCommitsTouch; touch == nil || *touch {
		t.Errorf("OwnCommitsTouch = %v, want false (no commit on the run branch touches it)", touch)
	}
}

func TestApplyChurnGit_LeavesUnestablishedWhenMissingInputs(t *testing.T) {
	repo := newRepo(t)
	cases := []struct {
		name string
		f    Facts
		git  worktree.Git
		repo string
		ref  string
	}{
		{"no churn decision", Facts{RunBranch: runBranch}, worktree.ExecGit{}, repo, "main"},
		{"no file", churnDecision(""), worktree.ExecGit{}, repo, "main"},
		{"no git seam", churnDecision("README.md"), nil, repo, "main"},
		{"no repo", churnDecision("README.md"), worktree.ExecGit{}, "", "main"},
		{"no default ref", churnDecision("README.md"), worktree.ExecGit{}, repo, ""},
		{"no run branch", func() Facts { f := churnDecision("README.md"); f.RunBranch = ""; return f }(), worktree.ExecGit{}, repo, "main"},
	}
	for _, c := range cases {
		got := ApplyChurnGit(c.f, c.git, c.repo, c.ref)
		if got.Decision != nil && got.Decision.Churn != nil && got.Decision.Churn.OwnCommitsTouch != nil {
			t.Errorf("%s: OwnCommitsTouch = %v, want nil (unestablished)", c.name, *got.Decision.Churn.OwnCommitsTouch)
		}
	}
}

func TestApplyChurnGit_GitFailureLeavesUnestablished(t *testing.T) {
	f := ApplyChurnGit(churnDecision("README.md"), &failingGit{}, "/repo", "main")
	if f.Decision.Churn.OwnCommitsTouch != nil {
		t.Errorf("OwnCommitsTouch = %v, want nil on a git failure", *f.Decision.Churn.OwnCommitsTouch)
	}
}
