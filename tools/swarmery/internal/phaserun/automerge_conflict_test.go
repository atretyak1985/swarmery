package phaserun

// The autopilot merge and a stack of phases: a phase another run branch is built
// on is merged with a merge commit, because a squash of it leaves the dependent's
// change request in conflict — and a merge the host refuses for a conflict
// becomes the operator's decision instead of a retry on every tick.
//
// The git half runs against a real repository (tempRepo): what a squash does to
// a stacked branch is git's own behaviour, and a scripted stub could only assume
// it.

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// stackFixture is fixture with the project on a real repository: phase 1 ran on
// its run branch (one commit), phase 2 depends on it.
func stackFixture(t *testing.T) (s *Service, repo *tempRepo, taskID, p1, p2 int64, head string) {
	t.Helper()
	repo = newTempRepo(t)
	db, taskID, p1, p2 := fixture(t)
	mustExec(t, db, `UPDATE projects SET path = ? WHERE id = 1`, repo.dir)
	b1 := "swarm/phase-" + strconv.FormatInt(p1, 10)
	head = repo.branch(b1, "main", 1)
	mustExec(t, db, `UPDATE epic_phases SET run_state = 'done', run_branch = ?, landing_state = 'pr_open' WHERE id = ?`, b1, p1)
	s = newTestService(db, &stubRunner{}, &stubWt{})
	s.Git = repo.git
	return s, repo, taskID, p1, p2, head
}

func TestStackedOn(t *testing.T) {
	branchOf := func(id int64) string { return "swarm/phase-" + strconv.FormatInt(id, 10) }

	t.Run("no other run branch", func(t *testing.T) {
		s, _, _, p1, _, head := stackFixture(t)
		if got, err := s.StackedOn(p1, head); err != nil || got {
			t.Fatalf("StackedOn = %v, %v; want false, nil", got, err)
		}
	})

	t.Run("a dependent just cut from the head, with no commit of its own yet", func(t *testing.T) {
		s, repo, _, p1, p2, head := stackFixture(t)
		repo.branch(branchOf(p2), head, 0)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'running', run_branch = ? WHERE id = ?`, branchOf(p2), p2)
		if got, err := s.StackedOn(p1, head); err != nil || !got {
			t.Fatalf("StackedOn = %v, %v; want true, nil", got, err)
		}
	})

	t.Run("a dependent with commits on top of the head", func(t *testing.T) {
		s, repo, _, p1, p2, head := stackFixture(t)
		repo.branch(branchOf(p2), head, 2)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'done', run_branch = ? WHERE id = ?`, branchOf(p2), p2)
		if got, err := s.StackedOn(p1, head); err != nil || !got {
			t.Fatalf("StackedOn = %v, %v; want true, nil", got, err)
		}
	})

	t.Run("another phase's branch cut from the base is not a stack", func(t *testing.T) {
		s, repo, _, p1, p2, head := stackFixture(t)
		repo.branch(branchOf(p2), "main", 1)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'done', run_branch = ? WHERE id = ?`, branchOf(p2), p2)
		if got, err := s.StackedOn(p1, head); err != nil || got {
			t.Fatalf("StackedOn = %v, %v; want false, nil", got, err)
		}
	})

	// The dependent was cut from this branch, and a fix round then moved this
	// branch's head on: the dependent does not hold the new head, but it still
	// carries the run's earlier commits.
	t.Run("a dependent cut before a later fix round still counts", func(t *testing.T) {
		s, repo, _, p1, p2, head := stackFixture(t)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_start_point = ? WHERE id = ?`, repo.tip("main"), p1)
		repo.branch(branchOf(p2), head, 1)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'done', run_branch = ? WHERE id = ?`, branchOf(p2), p2)
		repo.run("checkout", "-q", branchOf(p1))
		fixed := repo.commit("fix round")
		repo.run("checkout", "-q", "main")
		if got, err := s.StackedOn(p1, fixed); err != nil || !got {
			t.Fatalf("StackedOn = %v, %v; want true, nil", got, err)
		}
	})

	t.Run("two branches cut from the same base share only the base", func(t *testing.T) {
		s, repo, _, p1, p2, head := stackFixture(t)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_start_point = ? WHERE id = ?`, repo.tip("main"), p1)
		repo.commit("the base moved on")
		repo.branch(branchOf(p2), "main", 1)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'done', run_branch = ? WHERE id = ?`, branchOf(p2), p2)
		if got, err := s.StackedOn(p1, head); err != nil || got {
			t.Fatalf("StackedOn = %v, %v; want false, nil", got, err)
		}
	})

	t.Run("a branch that is stamped but gone does not count", func(t *testing.T) {
		s, _, _, p1, p2, head := stackFixture(t)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'done', run_branch = ? WHERE id = ?`, branchOf(p2), p2)
		if got, err := s.StackedOn(p1, head); err != nil || got {
			t.Fatalf("StackedOn = %v, %v; want false, nil", got, err)
		}
	})

	t.Run("a phase that already merged does not count", func(t *testing.T) {
		s, repo, _, p1, p2, head := stackFixture(t)
		repo.branch(branchOf(p2), head, 1)
		mustExec(t, s.DB, `UPDATE epic_phases SET run_state = 'done', run_branch = ?, landing_state = 'merged' WHERE id = ?`, branchOf(p2), p2)
		if got, err := s.StackedOn(p1, head); err != nil || got {
			t.Fatalf("StackedOn = %v, %v; want false, nil", got, err)
		}
	})

	t.Run("without a git seam it cannot tell, and says so", func(t *testing.T) {
		s, _, _, p1, _, head := stackFixture(t)
		s.Git = nil
		if _, err := s.StackedOn(p1, head); !errors.Is(err, ErrNoGit) {
			t.Fatalf("StackedOn err = %v, want ErrNoGit", err)
		}
	})

	t.Run("an unknown phase", func(t *testing.T) {
		s, _, _, _, _, head := stackFixture(t)
		if _, err := s.StackedOn(9999, head); !errors.Is(err, ErrPhaseNotFound) {
			t.Fatalf("StackedOn err = %v, want ErrPhaseNotFound", err)
		}
	})
}

// The reason StackedOn exists, on git itself: phase 2 is stacked on phase 1 and
// edits a file phase 1 added. After a SQUASH of phase 1 into the base, phase 2
// no longer merges cleanly; after a MERGE COMMIT of phase 1 it does.
func TestStackedDependent_SquashConflictsMergeCommitDoesNot(t *testing.T) {
	build := func(t *testing.T) (repo *tempRepo, p1Tip, p2Tip string) {
		t.Helper()
		repo = newTempRepo(t)
		write := func(body string) {
			if err := os.WriteFile(filepath.Join(repo.dir, "added.txt"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			repo.run("add", "added.txt")
			repo.run("commit", "-q", "-m", "edit added.txt")
		}
		repo.run("checkout", "-q", "-b", "swarm/phase-1", "main")
		write("phase 1\n")
		p1Tip = repo.tip("HEAD")
		repo.run("checkout", "-q", "-b", "swarm/phase-2", "swarm/phase-1")
		write("phase 1\nphase 2\n")
		p2Tip = repo.tip("HEAD")
		repo.run("checkout", "-q", "main")
		return repo, p1Tip, p2Tip
	}
	outcome := func(t *testing.T, repo *tempRepo, p2Tip string) mergeOutcome {
		t.Helper()
		o, err := probeMerge(repo.git, &gitCapability{}, repo.dir, repo.tip("main"), p2Tip)
		if err != nil {
			t.Fatalf("probeMerge: %v", err)
		}
		if o == mergeUnsupported {
			t.Skip("this git cannot run merge-tree --write-tree")
		}
		return o
	}

	t.Run("squash", func(t *testing.T) {
		repo, _, p2Tip := build(t)
		repo.run("merge", "-q", "--squash", "swarm/phase-1")
		repo.run("commit", "-q", "-m", "phase 1 (squashed)")
		if o := outcome(t, repo, p2Tip); o != mergeConflicts {
			t.Fatalf("phase 2 into a base that squashed phase 1: outcome %v, want a conflict", o)
		}
	})

	t.Run("merge commit", func(t *testing.T) {
		repo, _, p2Tip := build(t)
		repo.run("merge", "-q", "--no-ff", "-m", "phase 1 (merge commit)", "swarm/phase-1")
		if o := outcome(t, repo, p2Tip); o != mergeChanges {
			t.Fatalf("phase 2 into a base that merged phase 1 with a merge commit: outcome %v, want a clean merge", o)
		}
	})
}

func TestRaiseMergeConflict(t *testing.T) {
	const detail = "X Pull request acme/widgets#42 is not mergeable: the merge commit cannot be cleanly created."

	t.Run("opens one operator decision that holds the merge", func(t *testing.T) {
		s, taskID, p1, _ := autoMergeFixture(t)
		if err := s.RaiseMergeConflict(p1, detail); err != nil {
			t.Fatalf("RaiseMergeConflict: %v", err)
		}
		ds := phaseDecisions(t, s.DB, taskID, p1)
		if len(ds) != 1 {
			t.Fatalf("decisions = %+v, want exactly one", ds)
		}
		d := ds[0]
		if d.Status != store.DecisionUndecided || d.Source != store.DecisionSourceStop {
			t.Errorf("decision = %s/%s, want an undecided stop decision", d.Status, d.Source)
		}
		st := StopOf(d)
		if st == nil || st.Trigger != mdfence.StopTriggerMergeConflict {
			t.Fatalf("stop = %+v, want trigger %s", st, mdfence.StopTriggerMergeConflict)
		}
		if !st.HasOption(MergeConflictOptionRetry) {
			t.Errorf("options = %+v, want %s offered", st.Options, MergeConflictOptionRetry)
		}
		for _, want := range []string{"https://github.com/acme/widgets/pull/42", "swarm/phase-" + strconv.FormatInt(p1, 10), "cannot be cleanly created"} {
			if !strings.Contains(d.Question, want) {
				t.Errorf("question %q does not name %q", d.Question, want)
			}
		}
		if n, err := s.OpenDecisions(p1); err != nil || n != 1 {
			t.Errorf("OpenDecisions = %d, %v; want 1 — the open decision is what holds the merge", n, err)
		}
	})

	t.Run("a second refusal refreshes the same decision", func(t *testing.T) {
		s, taskID, p1, _ := autoMergeFixture(t)
		for i := 0; i < 2; i++ {
			if err := s.RaiseMergeConflict(p1, detail); err != nil {
				t.Fatalf("RaiseMergeConflict #%d: %v", i+1, err)
			}
		}
		if ds := phaseDecisions(t, s.DB, taskID, p1); len(ds) != 1 {
			t.Fatalf("decisions after two refusals = %+v, want still one", ds)
		}
	})

	t.Run("the autopilot may not answer it, with any option", func(t *testing.T) {
		s, taskID, p1, _ := autoMergeFixture(t)
		if err := s.RaiseMergeConflict(p1, detail); err != nil {
			t.Fatal(err)
		}
		d := phaseDecisions(t, s.DB, taskID, p1)[0]
		if AutopilotCanAnswer(AutopilotViewOf(d)) {
			t.Fatalf("the autopilot may answer a merge conflict: %+v", AutopilotViewOf(d))
		}
		for _, opt := range []string{MergeConflictOptionRetry, mdfence.StopOptionOther} {
			if ok, _ := AutopilotMayAnswer(d, opt); ok {
				t.Errorf("AutopilotMayAnswer(%q) = true, want the operator's only", opt)
			}
		}
	})

	t.Run("the operator's retry answer closes it and is written to the doc", func(t *testing.T) {
		s, taskID, p1, doc := autoMergeFixture(t)
		if err := s.RaiseMergeConflict(p1, detail); err != nil {
			t.Fatal(err)
		}
		d := phaseDecisions(t, s.DB, taskID, p1)[0]
		got, err := AnswerGuardDecision(s.DB, taskID, p1, d.DecisionID, GuardAnswer{Option: MergeConflictOptionRetry}, time.Now())
		if err != nil {
			t.Fatalf("AnswerGuardDecision: %v", err)
		}
		if got.Status != store.DecisionDecided {
			t.Errorf("status = %s, want decided", got.Status)
		}
		if n, err := s.OpenDecisions(p1); err != nil || n != 0 {
			t.Errorf("OpenDecisions after the answer = %d, %v; want 0 — the merge may be tried again", n, err)
		}
		if body := readDoc(t, doc); !strings.Contains(body, "(stop: "+mdfence.StopTriggerMergeConflict+")") || !strings.Contains(body, MergeConflictOptionRetry) {
			t.Errorf("the doc does not carry the answered decision:\n%s", body)
		}
	})

	t.Run("another open decision on the phase is left as it is", func(t *testing.T) {
		s, taskID, p1, _ := autoMergeFixture(t)
		const question = "Review round 2 did not settle. Repeat the review or accept it as is?"
		if _, _, err := store.UpsertReviewDecision(s.DB, taskID, p1, question, []string{"repeat-review", "accept-as-is"}, testEpoch); err != nil {
			t.Fatal(err)
		}
		if err := s.RaiseMergeConflict(p1, detail); err != nil {
			t.Fatalf("RaiseMergeConflict: %v", err)
		}
		ds := phaseDecisions(t, s.DB, taskID, p1)
		if len(ds) != 1 || ds[0].Question != question {
			t.Fatalf("decisions = %+v, want only the review decision, untouched", ds)
		}
	})

	t.Run("an open agent stop is not rewritten into a merge conflict", func(t *testing.T) {
		s, taskID, p1, _ := autoMergeFixture(t)
		const question = "The criterion needs a production deploy."
		if _, _, err := store.UpsertStopDecision(s.DB, taskID, p1, question, []string{"hand-over"},
			`{"stop":{"trigger":"criterion-impossible","reason":"x","options":[]}}`, testEpoch); err != nil {
			t.Fatal(err)
		}
		if err := s.RaiseMergeConflict(p1, detail); err != nil {
			t.Fatalf("RaiseMergeConflict: %v", err)
		}
		ds := phaseDecisions(t, s.DB, taskID, p1)
		if len(ds) != 1 || ds[0].Question != question {
			t.Fatalf("decisions = %+v, want the agent's stop untouched", ds)
		}
	})

	t.Run("an unknown phase", func(t *testing.T) {
		s, _, _, _ := autoMergeFixture(t)
		if err := s.RaiseMergeConflict(9999, detail); !errors.Is(err, ErrPhaseNotFound) {
			t.Fatalf("RaiseMergeConflict err = %v, want ErrPhaseNotFound", err)
		}
	})
}
