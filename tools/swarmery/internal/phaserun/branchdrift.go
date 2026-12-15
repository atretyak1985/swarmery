package phaserun

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// Branch drift (AD-5, D-3): an executor that commits on a branch of its own
// instead of the run branch leaves the run branch empty, and landing — which
// only ever pushes the run branch — sees no work (bloomblum phase 76,
// 2026-12-11: fixed by hand with `git branch -f`). At the run's end the daemon
// looks at what the worktree's HEAD is on: a HEAD that descends from the run
// branch's tip is fast-forwarded onto the run branch and recorded on the run;
// anything else is the operator's, as a branch-drift decision, and no ref moves.

// Drift outcomes.
const (
	DriftNone          = ""
	DriftFastForwarded = "fast-forward"
	DriftDiverged      = "diverged"
)

// EventBranchDrift is the run_events kind of a fast-forwarded drift: its detail
// reads `branch-drift: <other> → <run branch> (fast-forward)`.
const EventBranchDrift = "branch_drift"

// DriftResult is what checkBranchDrift found. From is the branch HEAD was on, or
// its short commit id when detached.
type DriftResult struct {
	Outcome   string
	From      string
	RunBranch string
	Head      string // HEAD's full commit id ("" when unread)
}

// Detail is the run event's text for a fast-forward.
func (r DriftResult) Detail() string {
	return fmt.Sprintf("branch-drift: %s → %s (%s)", r.From, r.RunBranch, r.Outcome)
}

// checkBranchDrift inspects worktree wt at a run's end and, when its HEAD is a
// descendant of runBranch on another branch (or detached) with commits the run
// branch lacks, moves runBranch to HEAD and checks it out again. Only
// `git -C <wt>` is run — never the main checkout. A git that refuses the move
// (the run branch checked out in another worktree) is reported as diverged.
func checkBranchDrift(git worktree.Git, wt, runBranch string) DriftResult {
	res := DriftResult{RunBranch: runBranch}
	if git == nil || wt == "" || runBranch == "" {
		return res
	}
	head, err := git.Run(wt, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil {
		return res
	}
	res.Head = strings.TrimSpace(head)
	onBranch := ""
	if out, err := git.Run(wt, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		onBranch = strings.TrimSpace(out)
	}
	if onBranch == runBranch {
		return res
	}
	runTip, err := git.Run(wt, "rev-parse", "--verify", "-q", "refs/heads/"+runBranch)
	if err != nil {
		return res // no run branch to compare with: nothing this check can say
	}
	if strings.TrimSpace(runTip) == res.Head {
		return res // HEAD moved off the run branch but carries nothing new
	}
	res.From = onBranch
	if res.From == "" {
		res.From = shortSHA(res.Head)
	}
	if _, err := git.Run(wt, "merge-base", "--is-ancestor", strings.TrimSpace(runTip), res.Head); err != nil {
		res.Outcome = DriftDiverged
		return res
	}
	if onBranch == "" {
		// Detached: checkout -B moves the run branch to HEAD and onto it at once.
		if _, err := git.Run(wt, "checkout", "-q", "-B", runBranch, res.Head); err != nil {
			res.Outcome = DriftDiverged
			return res
		}
	} else {
		if _, err := git.Run(wt, "branch", "-f", runBranch, res.Head); err != nil {
			res.Outcome = DriftDiverged
			return res
		}
		if _, err := git.Run(wt, "checkout", "-q", runBranch); err != nil {
			log.Printf("warning: phaserun: run branch %s moved to %s but the worktree could not check it out: %v", runBranch, shortSHA(res.Head), err)
		}
	}
	res.Outcome = DriftFastForwarded
	return res
}

// branchDriftRecord is a branch-drift decision's guard_json: a stop record whose
// marker names the kind, so the answer path reads it as an agent-shaped stop
// (its own two options and free text) and nothing else mistakes it for a guard.
type branchDriftRecord struct {
	BranchDrift bool         `json:"branchDrift"`
	Stop        *StopPayload `json:"stop"`
}

// branchDriftStage runs checkBranchDrift at a run's end, before the guard check
// and landing read the run branch: a fast-forward is recorded on the run, a
// divergence raises a branch-drift decision naming both branches.
func (s *Service) branchDriftStage(phaseID int64, info phaseInfo, sessionUUID string, acq worktree.Acquired) {
	if acq.Path == "" || acq.Branch == "" {
		return
	}
	res := checkBranchDrift(s.reviewGit(), acq.Path, acq.Branch)
	switch res.Outcome {
	case DriftFastForwarded:
		log.Printf("phaserun: phase=%d %s", phaseID, res.Detail())
		runcore.RecordRunEvent(s.DB, Engine, phaseID, sessionUUID, EventBranchDrift, 0, res.Detail(), s.ts())
	case DriftDiverged:
		log.Printf("warning: phaserun: phase=%d the executor committed on %s, which does not descend from %s: asking the operator", phaseID, res.From, res.RunBranch)
		question := fmt.Sprintf("The run committed on %s, which does not descend from the run branch %s — landing sees only %s. "+
			"Which branch holds the work?", res.From, res.RunBranch, res.RunBranch)
		st := &StopPayload{
			Trigger: DecisionKindBranchDrift,
			Reason:  question,
			Options: []mdfence.StopOption{
				{ID: "take-" + DecisionKindBranchDrift, Label: fmt.Sprintf("The work is on %s: I will move %s to it", res.From, res.RunBranch),
					Consequence: "the run branch is moved by hand, then landed"},
				{ID: "keep-run-branch", Label: fmt.Sprintf("Keep %s as it is", res.RunBranch),
					Consequence: fmt.Sprintf("the commits on %s are not landed", res.From)},
			},
		}
		raw, err := json.Marshal(branchDriftRecord{BranchDrift: true, Stop: st})
		if err != nil {
			return
		}
		opts := []string{st.Options[0].ID, st.Options[1].ID}
		if _, _, err := store.UpsertStopDecision(s.DB, info.WorkspaceTaskID, phaseID, question, opts, string(raw), s.ts()); err != nil {
			log.Printf("error: phaserun: phase=%d branch-drift decision not raised: %v", phaseID, err)
		}
	}
}
