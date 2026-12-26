package planstate_test

// The record of a phase that ran on a branch: an edit of its document starts
// from what the run left there, never from the default branch as it was before
// the phase landed, and shows as soon as it is made.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

const (
	rbBranch = "swarm/phase-7"
	rbReport = "What shipped: the Alpha core.\n"
	rbNote   = "\nLanded.\n"
)

// ranPhase leaves phase 1 of the merged plan as its run does: the doc ticked
// and reported on the run's branch, pushed, its worktree gone.
func (w *world) ranPhase() (run planstate.RunRef, doc string) {
	w.t.Helper()
	rel := "specs/" + recMerged + "/" + recDoc1
	wt := filepath.Join(w.base, "wt-run")
	runGit(w.t, w.code, "worktree", "add", "-q", "-b", rbBranch, wt, "origin/main")
	doc = strings.ReplaceAll(w.mergedDoc(recDoc1), "- [ ]", "- [x]") + rbReport
	writeFile(w.t, filepath.Join(wt, filepath.FromSlash(rel)), doc)
	runGit(w.t, wt, "commit", "-q", "-am", "docs(specs): record phase 1 progress")
	runGit(w.t, wt, "push", "-q", "origin", rbBranch)
	runGit(w.t, w.code, "worktree", "remove", "--force", wt)
	return planstate.RunRef{Repo: w.code, Branch: rbBranch}, doc
}

// landPhase squash-merges the run's doc on the host. The daemon has not
// fetched it.
func (w *world) landPhase(doc string) {
	w.t.Helper()
	runGit(w.t, w.mate, "checkout", "-q", "main")
	runGit(w.t, w.mate, "pull", "-q", "--ff-only", "origin", "main")
	writeFile(w.t, filepath.Join(w.mate, "specs", recMerged, recDoc1), doc)
	runGit(w.t, w.mate, "commit", "-q", "-am", "phase 1 (#7)")
	runGit(w.t, w.mate, "push", "-q", "origin", "main")
}

func (w *world) rewrite(info planstate.Info, by planstate.Writer, run planstate.RunRef, note string) string {
	w.t.Helper()
	ctx := context.Background()
	target, err := planstate.WriteTarget(ctx, w.home, info, planstate.Write{By: by, RelPath: recDoc1, Run: run})
	if err != nil {
		w.t.Fatalf("WriteTarget: %v", err)
	}
	got, _, err := planstate.Rewrite(ctx, w.home, info, target, recDoc1, func(b []byte) ([]byte, error) {
		return append(append([]byte{}, b...), note...), nil
	}, "docs(specs): test", planstate.Deps{})
	if err != nil {
		w.t.Fatalf("Rewrite: %v", err)
	}
	return string(got)
}

// The [LAND] tick comes right after the merge, before the mirror moved: it
// keeps the run's ticks and report, whether or not the run's branch is left.
func TestRecordBase_LandTickKeepsTheRunsProgress(t *testing.T) {
	for _, branchGone := range []bool{false, true} {
		w := newWorld(t)
		info := w.resolve(recMerged, planstate.Merged)
		run, doc := w.ranPhase()
		w.landPhase(doc)
		if branchGone {
			runGit(t, w.code, "branch", "-D", rbBranch)
			runGit(t, w.code, "push", "-q", "origin", "--delete", rbBranch)
		}
		if got := w.rewrite(info, planstate.WriterLand, run, rbNote); got != doc+rbNote {
			t.Errorf("branch gone %v: the tick wrote\n%s\nwant the run's doc with the tick\n%s", branchGone, got, doc+rbNote)
		}
		w.flush(newFakeHost(w))
		if got := w.showOnOrigin(recBranch, "specs/"+recMerged+"/"+recDoc1); got != doc+rbNote {
			t.Errorf("branch gone %v: the record PR carries\n%s\nwant\n%s", branchGone, got, doc+rbNote)
		}
	}
}

// Once the phase landed its branch has nothing newer: the record's edit shows,
// although the branch is still there.
func TestPhaseDoc_LandedBranchDoesNotHideTheRecord(t *testing.T) {
	w := newWorld(t)
	info := w.resolve(recMerged, planstate.Merged)
	run, doc := w.ranPhase()
	w.landPhase(doc)
	w.fetch()
	w.editOverlay(recDoc1, doc+rbNote)
	got, origin, err := planstate.PhaseDoc(context.Background(), info, w.home, recDoc1, run)
	if err != nil || origin != planstate.OriginOverlay || string(got) != doc+rbNote {
		t.Errorf("PhaseDoc = %q, %q, %v; want the overlay's copy", got, origin, err)
	}
}

// An edit made before the phase landed starts from the run's doc, shows at
// once, and waits for the phase to land before it is sent.
func TestRecordBase_EditBeforeLanding(t *testing.T) {
	w := newWorld(t)
	info := w.resolve(recMerged, planstate.Merged)
	run, doc := w.ranPhase()
	if got := w.rewrite(info, planstate.WriterEdit, run, rbNote); got != doc+rbNote {
		t.Fatalf("the edit wrote\n%s\nwant it on top of the run's doc", got)
	}
	got, origin, err := planstate.PhaseDoc(context.Background(), info, w.home, recDoc1, run)
	if err != nil || origin != planstate.OriginOverlay || string(got) != doc+rbNote {
		t.Errorf("PhaseDoc = %q, %q, %v; want the edit", got, origin, err)
	}
	host := newFakeHost(w)
	w.flush(host)
	if w.originHas("refs/heads/" + recBranch) {
		t.Errorf("the edit was sent before its phase landed")
	}
	w.landPhase(doc)
	w.flush(host)
	if got := w.showOnOrigin(recBranch, "specs/"+recMerged+"/"+recDoc1); got != doc+rbNote {
		t.Errorf("after landing the record PR carries\n%s\nwant\n%s", got, doc+rbNote)
	}
	if _, err := os.Stat(filepath.Join(planstate.OverlayDir(w.home, recMerged), recDoc1)); err != nil {
		t.Errorf("the overlay is gone before the record merged: %v", err)
	}
}
