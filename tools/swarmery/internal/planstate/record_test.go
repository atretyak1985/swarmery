package planstate_test

// SC-21 (phase 14): planstate.WriteTarget is the one place that decides where
// the daemon writes a file of a plan, and FlushRecord carries what a merged
// plan's overlay holds into the plan's record branch plan/<id>-record.
//
// The contract these tests hold the package to:
//
//	planstate.WriteTarget(ctx, h, info, planstate.Write{By, RelPath, Run, Running}) (planstate.Target, error)
//
// Write.By is who writes: WriterRun (a phase's own run, asked before it
// starts), WriterDecision (the operator's answer to a phase decision),
// WriterRevision (an applied plan revision), WriterLand (the [LAND] tick) or
// WriterEdit (an edit made on the dashboard). RelPath is the file, relative to
// the plan's dir; Run is the run of the phase the file belongs to; Running
// says whether that phase is running now.
//
// Target.Dest is where the file goes — DestRunBranch, DestPlanBranch,
// DestRecordBranch or DestWorkdir; Target.Branch names the branch (the run's,
// plan/<id>, plan/<id>-record; "" for the working tree); Target.Dir is the dir
// the file is written into now (the plan's own dir for the working tree and
// the plan branch, the plan's overlay for the record branch).
//
// Refusals: ErrRecordUnmerged (wire code plan-record-unmerged) for the run of
// a phase whose document has an edit the default branch does not have yet;
// ErrTrackedReadonly (plan-tracked-readonly) for a dashboard edit of the
// document of a merged plan's phase that is running.
//
//	planstate.FlushRecord(ctx, h, planID, deps) (…, error)
//
// commits what the plan's overlay holds onto plan/<id>-record, cut from the
// default branch, and pushes it through deps.Provider: one commit per flush,
// under specs/<id>/ only, never a forced push.
//
// A local plan — ignored ones included — writes to its dir in the working
// tree, as it always did.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

const (
	recMerged  = "001-alpha"
	recLocal   = "003-gamma"
	recPROpen  = "004-delta"
	recIgnored = "005-secret"

	recDoc1 = "phase-1-core.md"
	recDoc2 = "phase-2-ui.md"

	recBranch = "plan/" + recMerged + "-record"
)

// alphaTwoPhases gives the merged plan 001-alpha a second phase on the default
// branch (from the teammate's clone) and brings the operator's checkout up to
// date with it.
func (w *world) alphaTwoPhases() {
	w.t.Helper()
	runGit(w.t, w.mate, "checkout", "-q", "main")
	runGit(w.t, w.mate, "pull", "-q", "--ff-only", "origin", "main")
	dir := filepath.Join(w.mate, "specs", recMerged)
	writeFile(w.t, filepath.Join(dir, "README.md"), `# Alpha

**Started:** 2026-12-18 · **Status:** active

Objective: ship Alpha (001-alpha).

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Core | `+"`phase-1-core.md`"+` | — |
| 2 | UI | `+"`phase-2-ui.md`"+` | — |
`)
	writeFile(w.t, filepath.Join(dir, recDoc2), `# Phase 2 — UI of Alpha

**Covers:** SC-1

## Acceptance criteria

- [ ] The Alpha UI exists.

## Completion Report
`)
	runGit(w.t, w.mate, "add", "-A")
	runGit(w.t, w.mate, "commit", "-q", "-m", "plan 001-alpha: phase 2")
	runGit(w.t, w.mate, "push", "-q", "origin", "main")
	w.fetch()
	runGit(w.t, w.code, "pull", "-q", "--ff-only", "origin", "main")
}

// resolve is Resolve of id that must succeed in the wanted state.
func (w *world) resolve(id string, want planstate.State) planstate.Info {
	w.t.Helper()
	info, err := planstate.Resolve(context.Background(), w.home, id, planstate.Deps{})
	if err != nil {
		w.t.Fatalf("Resolve(%s): %v", id, err)
	}
	if info.State != want {
		w.t.Fatalf("fixture: %s is %q, want %q", id, info.State, want)
	}
	return info
}

// editOverlay writes content as rel of the merged plan's overlay — what a
// revision, a [LAND] tick or a dashboard edit leaves there.
func (w *world) editOverlay(rel, content string) {
	w.t.Helper()
	writeFile(w.t, filepath.Join(planstate.OverlayDir(w.home, recMerged), rel), content)
}

// mergedDoc is rel of the merged plan as the default branch holds it.
func (w *world) mergedDoc(rel string) string {
	w.t.Helper()
	return w.showOnOrigin("main", "specs/"+recMerged+"/"+rel)
}

// trackedStatus is `git status` of the operator's checkout over tracked files.
func (w *world) trackedStatus() string {
	w.t.Helper()
	return runGit(w.t, w.code, "status", "--porcelain", "--untracked-files=no")
}

// flush is FlushRecord of the merged plan through host, which must succeed.
func (w *world) flush(host *fakeHost) {
	w.t.Helper()
	if _, err := planstate.FlushRecord(context.Background(), w.home, recMerged, planstate.Deps{Provider: host}); err != nil {
		w.t.Fatalf("planstate.FlushRecord(%s): %v", recMerged, err)
	}
}

// runWrite is what a phase's run in the plans home's repository asks for
// before it starts on branch: the right to write rel there.
func runWrite(w *world, rel, branch string) planstate.Write {
	run := planstate.RunRef{Repo: w.code, Branch: branch}
	return planstate.Write{By: planstate.WriterRun, RelPath: rel, Run: run}
}

// ─── WriteTarget: the table ────────────────────────────────────────────────

// SC-21: who writes and the plan's state decide the destination. A local
// plan (ignored or not) writes to its dir in the working tree for every
// writer, even while its phase runs; a plan under review writes to its plan
// branch; a merged plan sends the answer to a phase decision to that phase's
// run branch and a revision, a [LAND] tick or a dashboard edit to its record
// branch by way of its overlay; a merged plan's phase run with nothing
// pending goes to its run branch.
func TestWriteTarget_SC21_Table(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.writeDraft(recLocal, "Gamma")
	writeFile(t, filepath.Join(w.code, ".git", "info", "exclude"), "specs/"+recIgnored+"/\n")
	w.writeDraft(recIgnored, "Secret")
	w.writeDraft(recPROpen, "Delta")
	db := w.indexedDB()
	if _, err := planstate.OpenPlanPR(ctx, db, w.home, recPROpen, newFakeHost(w)); err != nil {
		t.Fatalf("fixture: OpenPlanPR(%s): %v", recPROpen, err)
	}

	infos, err := planstate.ResolveMany(ctx, w.home, []string{recLocal, recIgnored, recPROpen, recMerged}, planstate.Deps{DB: db})
	if err != nil {
		t.Fatalf("ResolveMany: %v", err)
	}
	local, ignored, propen, merged := infos[recLocal], infos[recIgnored], infos[recPROpen], infos[recMerged]
	if local.State != planstate.Local || !ignored.Ignored || propen.State != planstate.PROpen || merged.State != planstate.Merged {
		t.Fatalf("fixture states: local=%+v ignored=%+v pr-open=%+v merged=%+v", local, ignored, propen, merged)
	}
	overlay := planstate.OverlayDir(w.home, recMerged)
	// The run that raised a decision has its branch, cut from the default branch.
	runGit(t, w.code, "branch", "swarm/phase-7", "origin/main")
	runRef := planstate.RunRef{Repo: w.code, Branch: "swarm/phase-7"}

	type row struct {
		name   string
		info   planstate.Info
		write  planstate.Write
		dest   planstate.Dest
		branch string // checked when the row names one; "-" = not checked
		dir    string // checked when not ""
	}
	rows := []row{
		{"local/run", local, planstate.Write{By: planstate.WriterRun, RelPath: recDoc1, Run: runRef}, planstate.DestWorkdir, "", local.Dir},
		{"local/decision", local, planstate.Write{By: planstate.WriterDecision, RelPath: recDoc1, Run: runRef}, planstate.DestWorkdir, "", local.Dir},
		{"local/revision", local, planstate.Write{By: planstate.WriterRevision, RelPath: recDoc1}, planstate.DestWorkdir, "", local.Dir},
		{"local/land", local, planstate.Write{By: planstate.WriterLand, RelPath: recDoc1}, planstate.DestWorkdir, "", local.Dir},
		{"local/edit", local, planstate.Write{By: planstate.WriterEdit, RelPath: recDoc1}, planstate.DestWorkdir, "", local.Dir},
		{"local/edit-while-running", local, planstate.Write{By: planstate.WriterEdit, RelPath: recDoc1, Run: runRef, Running: true}, planstate.DestWorkdir, "", local.Dir},
		{"ignored/edit", ignored, planstate.Write{By: planstate.WriterEdit, RelPath: recDoc1}, planstate.DestWorkdir, "", ignored.Dir},
		{"ignored/land", ignored, planstate.Write{By: planstate.WriterLand, RelPath: recDoc1}, planstate.DestWorkdir, "", ignored.Dir},
		{"pr-open/revision", propen, planstate.Write{By: planstate.WriterRevision, RelPath: recDoc1}, planstate.DestPlanBranch, "plan/" + recPROpen, propen.Dir},
		{"pr-open/land", propen, planstate.Write{By: planstate.WriterLand, RelPath: recDoc1}, planstate.DestPlanBranch, "plan/" + recPROpen, propen.Dir},
		{"pr-open/edit", propen, planstate.Write{By: planstate.WriterEdit, RelPath: recDoc1}, planstate.DestPlanBranch, "plan/" + recPROpen, propen.Dir},
		{"merged/decision", merged, planstate.Write{By: planstate.WriterDecision, RelPath: recDoc1, Run: runRef}, planstate.DestRunBranch, runRef.Branch, ""},
		{"merged/revision", merged, planstate.Write{By: planstate.WriterRevision, RelPath: recDoc1}, planstate.DestRecordBranch, recBranch, overlay},
		{"merged/land", merged, planstate.Write{By: planstate.WriterLand, RelPath: recDoc1}, planstate.DestRecordBranch, recBranch, overlay},
		{"merged/edit", merged, planstate.Write{By: planstate.WriterEdit, RelPath: recDoc1}, planstate.DestRecordBranch, recBranch, overlay},
		{"merged/edit-readme", merged, planstate.Write{By: planstate.WriterEdit, RelPath: "README.md"}, planstate.DestRecordBranch, recBranch, overlay},
		{"merged/run", merged, planstate.Write{By: planstate.WriterRun, RelPath: recDoc1, Run: runRef}, planstate.DestRunBranch, "-", ""},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			got, err := planstate.WriteTarget(ctx, w.home, r.info, r.write)
			if err != nil {
				t.Fatalf("WriteTarget(%+v) = %v", r.write, err)
			}
			if got.Dest != r.dest {
				t.Errorf("Dest = %q, want %q (target %+v)", got.Dest, r.dest, got)
			}
			if r.branch != "-" && got.Branch != r.branch {
				t.Errorf("Branch = %q, want %q", got.Branch, r.branch)
			}
			if r.dir != "" && !samePath(got.Dir, r.dir) {
				t.Errorf("Dir = %q, want %q", got.Dir, r.dir)
			}
		})
	}
}

// ─── WriteTarget: the refusals ─────────────────────────────────────────────

// SC-21: the document of a merged plan's phase that is running is read-only
// to the dashboard: plan-tracked-readonly.
func TestWriteTarget_SC21_EditOfARunningMergedPhaseIsReadonly(t *testing.T) {
	w := newWorld(t)
	merged := w.resolve(recMerged, planstate.Merged)
	runGit(t, w.code, "branch", "swarm/phase-7", "origin/main") // the running phase's branch
	_, err := planstate.WriteTarget(context.Background(), w.home, merged, planstate.Write{
		By:      planstate.WriterEdit,
		RelPath: recDoc1,
		Run:     planstate.RunRef{Repo: w.code, Branch: "swarm/phase-7"},
		Running: true,
	})
	if !errors.Is(err, planstate.ErrTrackedReadonly) {
		t.Errorf("WriteTarget(edit of a running phase's doc) = %v, want ErrTrackedReadonly", err)
	}
}

// SC-21: a phase whose document has an edit in the overlay — not merged — does
// not start (plan-record-unmerged); a phase of the same plan whose document
// has none does.
func TestWriteTarget_SC21_RunOfAPhaseWithAnUnmergedEditIsRefused(t *testing.T) {
	w := newWorld(t)
	w.alphaTwoPhases()
	w.editOverlay(recDoc1, w.mergedDoc(recDoc1)+"\nAn operator's clarification.\n")
	merged := w.resolve(recMerged, planstate.Merged)
	ctx := context.Background()

	_, err := planstate.WriteTarget(ctx, w.home, merged, runWrite(w, recDoc1, "swarm/phase-1"))
	if !errors.Is(err, planstate.ErrRecordUnmerged) {
		t.Errorf("WriteTarget(run of phase 1, its doc edited in the overlay) = %v, want ErrRecordUnmerged", err)
	}

	got, err := planstate.WriteTarget(ctx, w.home, merged, runWrite(w, recDoc2, "swarm/phase-2"))
	if err != nil || got.Dest != planstate.DestRunBranch {
		t.Errorf("WriteTarget(run of phase 2, nothing pending) = %+v, %v; want its run branch", got, err)
	}
}

// SC-21: an edit flushed into the record branch whose PR is not merged yet
// still holds its phase.
func TestRecord_SC21_FlushedButUnmergedEditStillHoldsThePhase(t *testing.T) {
	w := newWorld(t)
	w.alphaTwoPhases()
	w.editOverlay(recDoc1, w.mergedDoc(recDoc1)+"\nAn operator's clarification.\n")
	w.flush(newFakeHost(w))
	merged := w.resolve(recMerged, planstate.Merged)

	_, err := planstate.WriteTarget(context.Background(), w.home, merged, runWrite(w, recDoc1, "swarm/phase-1"))
	if !errors.Is(err, planstate.ErrRecordUnmerged) {
		t.Errorf("WriteTarget(run of phase 1, its edit on an unmerged %s) = %v, want ErrRecordUnmerged", recBranch, err)
	}
}

// SC-21: once the record branch is merged into the default branch, the phase
// whose document it carried starts again.
func TestRecord_SC21_MergedRecordReleasesThePhase(t *testing.T) {
	w := newWorld(t)
	w.alphaTwoPhases()
	w.editOverlay(recDoc1, w.mergedDoc(recDoc1)+"\nAn operator's clarification.\n")
	w.flush(newFakeHost(w))
	runGit(t, w.mate, "fetch", "-q", "origin") // the teammate sees the record branch the daemon pushed
	w.mateMergesPlanBranch(recMerged + "-record")
	merged := w.resolve(recMerged, planstate.Merged)

	got, err := planstate.WriteTarget(context.Background(), w.home, merged, runWrite(w, recDoc1, "swarm/phase-1"))
	if err != nil || got.Dest != planstate.DestRunBranch {
		t.Errorf("WriteTarget(run of phase 1 after %s merged) = %+v, %v; want its run branch", recBranch, got, err)
	}
}

// ─── FlushRecord: the record branch ────────────────────────────────────────

// SC-21: the first flush makes plan/<id>-record on the host: one commit on top
// of the default branch, holding the overlay's file under specs/<id>/ and
// nothing else; the operator's checkout is not touched.
func TestRecord_SC21_FlushMakesTheRecordBranchWithOneCommitUnderThePlan(t *testing.T) {
	w := newWorld(t)
	edited := w.mergedDoc(recDoc1) + "\nAn operator's clarification.\n"
	w.editOverlay(recDoc1, edited)
	headBefore := runGit(t, w.code, "rev-parse", "HEAD")

	w.flush(newFakeHost(w))

	if !w.originHas("refs/heads/" + recBranch) {
		t.Fatalf("the host has no %s; it has plan branches %v", recBranch, w.originPlanBranches())
	}
	if n := w.commitsAhead(recBranch); n != "1" {
		t.Errorf("%s is %s commit(s) ahead of main, want exactly 1", recBranch, n)
	}
	if !gitOK(w.origin, "merge-base", "--is-ancestor", "main", recBranch) {
		t.Errorf("%s is not built on the default branch", recBranch)
	}
	rel := "specs/" + recMerged + "/" + recDoc1
	if files := w.filesOfTip(recBranch); len(files) != 1 || files[0] != rel {
		t.Errorf("files of %s's commit = %v, want exactly [%s]", recBranch, files, rel)
	}
	if got := w.showOnOrigin(recBranch, rel); got != edited {
		t.Errorf("%s on %s = %q, want the overlay's %q", rel, recBranch, got, edited)
	}
	if got := w.codeBranch(); got != "main" {
		t.Errorf("checkout branch = %q, want it left on main", got)
	}
	if got := runGit(t, w.code, "rev-parse", "HEAD"); got != headBefore {
		t.Errorf("checkout HEAD moved from %s to %s", headBefore, got)
	}
	if st := w.trackedStatus(); st != "" {
		t.Errorf("the checkout's tracked files changed:\n%s", st)
	}
}

// SC-21: a second flush adds a commit on top of the first — a fast-forward,
// never a forced push — every commit of the branch stays under specs/<id>/,
// and the plan's edits are asked for in one PR at most.
func TestRecord_SC21_SecondFlushAddsACommitWithoutForcePush(t *testing.T) {
	w := newWorld(t)
	host := newFakeHost(w)
	rel := "specs/" + recMerged + "/" + recDoc1
	w.editOverlay(recDoc1, w.mergedDoc(recDoc1)+"\nFirst clarification.\n")
	w.flush(host)
	first := runGit(t, w.origin, "rev-parse", "refs/heads/"+recBranch)

	second := w.mergedDoc(recDoc1) + "\nFirst clarification.\nSecond clarification.\n"
	w.editOverlay(recDoc1, second)
	w.flush(host)
	tip := runGit(t, w.origin, "rev-parse", "refs/heads/"+recBranch)

	if tip == first {
		t.Fatalf("the second flush left %s at %s", recBranch, first)
	}
	if !gitOK(w.origin, "merge-base", "--is-ancestor", first, tip) {
		t.Errorf("%s moved from %s to %s without keeping it: a forced push", recBranch, first, tip)
	}
	if n := w.commitsAhead(recBranch); n != "2" {
		t.Errorf("%s is %s commit(s) ahead of main after two flushes, want 2", recBranch, n)
	}
	if got := w.showOnOrigin(recBranch, rel); got != second {
		t.Errorf("%s on %s = %q, want the second edit %q", rel, recBranch, got, second)
	}
	for _, f := range strings.Split(runGit(t, w.origin, "log", "--name-only", "--format=", "main.."+recBranch), "\n") {
		if f = strings.TrimSpace(f); f != "" && !strings.HasPrefix(f, "specs/"+recMerged+"/") {
			t.Errorf("%s carries %s, outside specs/%s/", recBranch, f, recMerged)
		}
	}
	n := 0
	for _, req := range host.requests() {
		if req.Head == recBranch {
			n++
		}
	}
	if n > 1 {
		t.Errorf("the provider was asked for %d PRs of %s, want one at most", n, recBranch)
	}
}

// ─── the setting ───────────────────────────────────────────────────────────

// SC-21: plan branch mode is on by default — a merged plan's writes take the
// roads above without any setting — and an explicit off still turns it off.
func TestRecord_SC21_PlanBranchModeIsOnByDefault(t *testing.T) {
	newWorld(t) // hermetic HOME: no stored setting
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "")
	os.Unsetenv("SWARMERY_PLAN_BRANCH_MODE")
	if !planstate.BranchMode() {
		t.Error("BranchMode() = false with SWARMERY_PLAN_BRANCH_MODE unset, want true (on by default)")
	}
	t.Setenv("SWARMERY_PLAN_BRANCH_MODE", "0")
	if planstate.BranchMode() {
		t.Error("BranchMode() = true with SWARMERY_PLAN_BRANCH_MODE=0, want false")
	}
}
