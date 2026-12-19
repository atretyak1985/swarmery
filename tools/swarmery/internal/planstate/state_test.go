package planstate_test

// SC-17: a plan is in one of three states, and the state is what the host's
// default branch and the plan's branch say — never what the operator's own
// checkout happens to have checked out:
//
//   - local   — the plan is only on this computer;
//   - pr-open — its plan/<id> branch is on the host, its dir not yet in the
//     default branch (sent for review);
//   - merged  — its specs/<id>/ dir is in the default branch.

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

// wantState asserts planstate.Of's answer for plan id.
func (w *world) wantState(id string, want planstate.State) {
	w.t.Helper()
	got, err := planstate.Of(w.home, id)
	if err != nil {
		w.t.Fatalf("planstate.Of(%s): %v", id, err)
	}
	if got != want {
		w.t.Fatalf("planstate.Of(%s) = %q, want %q", id, got, want)
	}
}

// SC-17: the three states travel on the wire as local, pr-open and merged.
func TestSC17_StateWireValues(t *testing.T) {
	for state, want := range map[planstate.State]string{
		planstate.Local:  "local",
		planstate.PROpen: "pr-open",
		planstate.Merged: "merged",
	} {
		if string(state) != want {
			t.Errorf("state %q, want wire value %q", string(state), want)
		}
	}
}

// SC-17: a draft the wizard wrote into the checkout, on no branch anywhere,
// is local.
func TestSC17_DraftOnlyOnDiskIsLocal(t *testing.T) {
	w := newWorld(t)
	w.writeDraft("003-bulk-export", "Bulk export")
	w.wantState("003-bulk-export", planstate.Local)
}

// SC-17: a plan whose dir is in the default branch is merged.
func TestSC17_PlanInDefaultBranchIsMerged(t *testing.T) {
	w := newWorld(t)
	w.wantState("001-alpha", planstate.Merged)
	w.wantState("002-beta", planstate.Merged)
}

// SC-17: a plan a teammate merged is merged as soon as the host's default
// branch has it, although the operator's own main has not been pulled and the
// checkout has no such dir on disk.
func TestSC17_MergedUpstreamBeforePullIsMerged(t *testing.T) {
	w := newWorld(t)
	w.mateMerges("003-other", "Other")
	if exists(w.draftDir("003-other")) {
		t.Fatal("fixture: the operator's checkout already has 003-other on disk")
	}
	w.wantState("003-other", planstate.Merged)
}

// SC-17: a plan whose plan/<id> branch is on the host, and whose dir is not in
// the default branch, is pr-open.
func TestSC17_PlanBranchOnHostIsPROpen(t *testing.T) {
	w := newWorld(t)
	w.matePushesPlanBranch("003-bulk-export", "Bulk export")
	w.wantState("003-bulk-export", planstate.PROpen)
}

// SC-17: a stale draft of the same plan still on the operator's disk does not
// make a plan under review local again — the branch decides.
func TestSC17_PROpenWithStaleDraftOnDisk(t *testing.T) {
	w := newWorld(t)
	w.matePushesPlanBranch("003-bulk-export", "Bulk export")
	w.writeDraft("003-bulk-export", "Bulk export")
	w.wantState("003-bulk-export", planstate.PROpen)
}

// SC-17: the state does not follow the checkout's branch — with the plan
// branch itself checked out (its files are in HEAD) the plan is still under
// review, not merged.
func TestSC17_PROpenWhileCheckoutIsOnThePlanBranch(t *testing.T) {
	w := newWorld(t)
	w.matePushesPlanBranch("003-bulk-export", "Bulk export")
	runGit(t, w.code, "checkout", "-q", "-b", "plan/003-bulk-export", "--track", "origin/plan/003-bulk-export")
	if !exists(w.draftDir("003-bulk-export")) {
		t.Fatal("fixture: the plan branch's files are not in the checkout")
	}
	w.wantState("003-bulk-export", planstate.PROpen)
}

// SC-17: a plan committed only on the checkout's own feature branch — never
// pushed, no plan branch — is still only on this computer: local, not merged.
func TestSC17_CommittedOnFeatureBranchOnlyIsLocal(t *testing.T) {
	w := newWorld(t)
	runGit(t, w.code, "checkout", "-q", "-b", "feature/export")
	w.writeDraft("003-bulk-export", "Bulk export")
	runGit(t, w.code, "add", "-A")
	runGit(t, w.code, "commit", "-q", "-m", "wip plan")
	w.wantState("003-bulk-export", planstate.Local)
}

// SC-17: once the plan's dir reaches the default branch the plan is merged,
// even while its plan branch is still on the host.
func TestSC17_MergedWinsOverLeftoverPlanBranch(t *testing.T) {
	w := newWorld(t)
	w.matePushesPlanBranch("003-bulk-export", "Bulk export")
	w.wantState("003-bulk-export", planstate.PROpen)
	w.mateMergesPlanBranch("003-bulk-export")
	if !w.originHas("refs/heads/plan/003-bulk-export") {
		t.Fatal("fixture: the plan branch should still be on the host")
	}
	w.wantState("003-bulk-export", planstate.Merged)
}
