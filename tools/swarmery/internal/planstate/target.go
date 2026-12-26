package planstate

// Where the daemon writes a file of a plan (phase 14, SC-21).
//
// Not every change to a plan is a phase run's own: the dashboard ticks a
// [LAND] criterion when the phase's PR merges, the operator edits a phase that
// has not started or answers a phase's question, a revision is applied, a
// relaunch records an attempt. For a plan already in the default branch nobody
// writes into that branch directly, so each of those writes needs a road of
// its own. WriteTarget is the one place that picks it:
//
//   - a local plan (ignored ones included) — its dir in the working tree, as
//     it always was (DestWorkdir);
//   - a plan under review — the working copy of its plan/<id> branch, committed
//     and pushed (DestPlanBranch);
//   - a merged plan, the operator's answer to a decision of a phase whose run
//     branch is in the plans home's repository — that run branch, one commit
//     touching the phase document alone (DestRunBranch);
//   - a merged plan, everything else — the plan's overlay dir, which the next
//     flush carries into the plan's record branch plan/<id>-record and its one
//     PR (DestRecordBranch).
//
// Two refusals come out of it: a phase whose document has an edit the default
// branch does not have yet does not start (ErrRecordUnmerged), and the document
// of a merged plan's phase that is running on its branch is not the
// dashboard's to edit (ErrTrackedReadonly).

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repopath"
)

// Writer is who asks to write a file of a plan.
type Writer string

const (
	// WriterRun: a phase's own run, asked before it starts.
	WriterRun Writer = "run"
	// WriterDecision: the operator's answer to a phase decision.
	WriterDecision Writer = "decision"
	// WriterRevision: an applied plan revision.
	WriterRevision Writer = "revision"
	// WriterLand: the [LAND] tick when the phase's PR merged.
	WriterLand Writer = "land"
	// WriterEdit: an edit made on the dashboard (PUT/PATCH of a plan doc).
	WriterEdit Writer = "edit"
	// WriterAttempt: a relaunch's `## Attempts` entry. The run branch it
	// belongs to is discarded by the same relaunch, so for a merged plan the
	// entry is deferred to the phase's next run (Target.Deferred).
	WriterAttempt Writer = "attempt"
)

// Dest is where a write goes. Stable values.
type Dest string

const (
	DestWorkdir      Dest = "workdir"
	DestPlanBranch   Dest = "plan-branch"
	DestRunBranch    Dest = "run-branch"
	DestRecordBranch Dest = "record"
)

// Write is one request to write a file of a plan.
type Write struct {
	By Writer
	// RelPath is the file, relative to the plan's dir.
	RelPath string
	// Run is the run of the phase the file belongs to (its repository and
	// branch); the zero value when the file is no phase's or the phase has no
	// run.
	Run RunRef
	// Running: that phase is running now.
	Running bool
}

// Target is where a write goes.
type Target struct {
	Dest Dest
	// Branch is the branch that takes the write: the run's, plan/<id>, or the
	// record branch plan/<id>-record; "" for the working tree.
	Branch string
	// Dir is the dir the file is written into now: the plan's own dir for the
	// working tree and the plan branch, the overlay for the record branch; ""
	// for a run branch (the file is committed onto it).
	Dir string
	// Run is the run whose branch takes the write (DestRunBranch), or whose copy
	// of the document an edit kept in the record starts from (DestRecordBranch).
	Run RunRef
	// Deferred (DestRunBranch): the write waits for the phase's next run and is
	// committed as its first step (TakeDeferred).
	Deferred bool
}

var (
	// ErrRecordUnmerged (wire code plan-record-unmerged): the phase's document
	// has an edit the default branch does not have yet — in the plan's overlay,
	// or on its record branch whose PR is not merged — so a run would work from
	// a stale text.
	ErrRecordUnmerged = errors.New("planstate: the phase's document has an edit the default branch does not have yet")
	// ErrTrackedReadonly (wire code plan-tracked-readonly): the document belongs
	// to a merged plan's phase that is running on its branch; the run owns it.
	ErrTrackedReadonly = errors.New("planstate: the document belongs to a phase that is running on its branch")
)

// RecordUnmergedError is ErrRecordUnmerged with what holds the phase: the
// file, and the record branch and PR when the edit was already sent.
type RecordUnmergedError struct {
	PlanID   string
	RelPath  string
	Branch   string
	PRNumber int
	PRURL    string
}

func (e *RecordUnmergedError) Error() string {
	msg := fmt.Sprintf("the document %s of plan %s has an edit the default branch does not have yet", e.RelPath, e.PlanID)
	switch {
	case e.PRURL != "":
		msg += " — merge the plan's record PR " + e.PRURL + " first"
	case e.Branch != "":
		msg += " — send the plan's edits (" + e.Branch + ") and merge their PR first"
	default:
		msg += " — send the plan's edits and merge their PR first"
	}
	return msg
}

func (e *RecordUnmergedError) Unwrap() error { return ErrRecordUnmerged }

// WriteTarget decides where w goes for the plan info of h (see the file
// comment). It reads git for a merged plan only: whether the run branch exists,
// and — for a run — whether the document is pending in the record.
func WriteTarget(ctx context.Context, h planhome.Home, info Info, w Write) (Target, error) {
	rel, err := planRel(w.RelPath)
	if err != nil {
		return Target{}, err
	}
	switch {
	case info.Ignored || info.State == Local || info.State == "":
		return Target{Dest: DestWorkdir, Dir: info.Dir}, nil
	case info.State == PROpen:
		branch := info.Branch
		if branch == "" {
			branch = "plan/" + filepath.Base(info.Dir)
		}
		return Target{Dest: DestPlanBranch, Branch: branch, Dir: info.Dir}, nil
	}

	planID := filepath.Base(info.Dir)
	run := w.Run
	if run.Repo == "" {
		run.Repo = h.RepoRoot
	}
	inHome := h.RepoRoot != "" && sameRepo(run.Repo, h.RepoRoot)
	record := func() (Target, error) {
		return Target{Dest: DestRecordBranch, Branch: RecordBranch(ctx, h, planID), Dir: OverlayDir(h, planID), Run: run}, nil
	}

	switch w.By {
	case WriterRun:
		if !inHome {
			// A phase in another repository is lent its document and returns it
			// into the overlay (phase 13).
			return record()
		}
		pending, err := pendingRecord(ctx, h, planID)
		if err != nil {
			return Target{}, err
		}
		if pending.has(rel) {
			st := readRecordState(h, planID)
			e := &RecordUnmergedError{PlanID: planID, RelPath: rel}
			if st.State == recordOpen {
				e.Branch, e.PRNumber, e.PRURL = st.Branch, st.PRNumber, st.PRURL
			}
			return Target{}, e
		}
		return Target{Dest: DestRunBranch, Branch: run.Branch, Run: run}, nil
	case WriterDecision:
		if inHome && run.Branch != "" && localBranchExists(ctx, run.Repo, run.Branch) {
			return Target{Dest: DestRunBranch, Branch: run.Branch, Run: run}, nil
		}
		return record()
	case WriterAttempt:
		if inHome {
			return Target{Dest: DestRunBranch, Branch: run.Branch, Run: run, Deferred: true}, nil
		}
		return record()
	case WriterEdit:
		if w.Running && inHome {
			return Target{}, ErrTrackedReadonly
		}
		return record()
	default: // WriterRevision, WriterLand
		return record()
	}
}

// planRel validates a path relative to the plan's dir and returns it
// slash-separated and cleaned.
func planRel(relPath string) (string, error) {
	if strings.TrimSpace(relPath) == "" || filepath.IsAbs(relPath) || !filepath.IsLocal(relPath) {
		return "", fmt.Errorf("planstate: %q is not a path inside the plan", relPath)
	}
	return path.Clean(filepath.ToSlash(relPath)), nil
}

// sameRepo compares two repository roots, symlinks resolved.
func sameRepo(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b) || repopath.SameDir(a, b)
}

// localBranchExists reports whether repo has the local branch.
func localBranchExists(ctx context.Context, repo, branch string) bool {
	if repo == "" || branch == "" || strings.HasPrefix(branch, "-") {
		return false
	}
	return refExists(ctx, repo, "refs/heads/"+branch)
}
