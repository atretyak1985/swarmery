package planstate_test

// SC-17: approving the wizard's third stage of a plan that is not ignored
// sends the plan for review on its own: a plan/<id> branch on the host holding
// one commit on top of the default branch with the plan's files and nothing
// else, a PR requested from the code host for it, and the draft gone from the
// operator's checkout (the plan now lives on its branch). The plan then reads
// pr-open.

import (
	"context"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

const draftID = "003-bulk-export"

// openPlanPR writes the draft (plus an unrelated second draft and a tracked
// edit, which must both survive), indexes it, and opens the plan's PR.
func openPlanPR(t *testing.T) (*world, *fakeHost) {
	t.Helper()
	w := newWorld(t)
	w.writeDraft(draftID, "Bulk export")
	db := w.indexedDB()
	if taskIDOf(t, db, draftID) == 0 {
		t.Fatalf("fixture: the scanner did not index the draft %s", draftID)
	}
	host := newFakeHost(w)
	if _, err := planstate.OpenPlanPR(context.Background(), db, w.home, draftID, host); err != nil {
		t.Fatalf("planstate.OpenPlanPR(%s): %v", draftID, err)
	}
	return w, host
}

// SC-17: the host has plan/<id> with exactly one commit on top of the
// default branch.
func TestSC17_PlanBranchIsOneCommitOnTheDefaultBranch(t *testing.T) {
	w, _ := openPlanPR(t)
	branch := "plan/" + draftID
	if !w.originHas("refs/heads/" + branch) {
		t.Fatalf("the host has no %s; it has plan branches %v", branch, w.originPlanBranches())
	}
	if n := w.commitsAhead(branch); n != "1" {
		t.Errorf("%s is %s commit(s) ahead of main, want exactly 1", branch, n)
	}
	if !gitOK(w.origin, "merge-base", "--is-ancestor", "main", branch) {
		t.Errorf("%s is not built on the default branch's tip", branch)
	}
}

// SC-17: that one commit holds the plan's files and only them, as the wizard
// wrote them.
func TestSC17_PlanBranchCommitHoldsOnlyThePlansFiles(t *testing.T) {
	w, _ := openPlanPR(t)
	branch := "plan/" + draftID
	var want []string
	for _, name := range planFiles {
		want = append(want, "specs/"+draftID+"/"+name)
	}
	sort.Strings(want)
	if got := w.filesOfTip(branch); !reflect.DeepEqual(got, want) {
		t.Errorf("files of %s's commit = %v, want exactly %v", branch, got, want)
	}
	if got, want := w.showOnOrigin(branch, "specs/"+draftID+"/README.md"), planReadme(draftID, "Bulk export"); got != want {
		t.Errorf("README.md on %s = %q, want the draft's %q", branch, got, want)
	}
}

// SC-17: the PR is requested from the code host, once, for the plan branch.
func TestSC17_PlanPRIsRequestedFromTheProvider(t *testing.T) {
	_, host := openPlanPR(t)
	reqs := host.requests()
	if len(reqs) != 1 {
		t.Fatalf("the provider was asked for %d PR(s), want 1: %+v", len(reqs), reqs)
	}
	req := reqs[0]
	if req.Head != "plan/"+draftID {
		t.Errorf("PR head = %q, want plan/%s", req.Head, draftID)
	}
	if req.Base != "" && req.Base != "main" {
		t.Errorf("PR base = %q, want the default branch (main, or empty for the host's default)", req.Base)
	}
	if strings.TrimSpace(req.Title) == "" {
		t.Error("PR title is empty")
	}
}

// SC-17: the draft is gone from the operator's checkout — and nothing else
// there changed: the branch it is on, the other draft, the tracked plans.
func TestSC17_DraftLeavesTheMainCheckout(t *testing.T) {
	w := newWorld(t)
	w.writeDraft(draftID, "Bulk export")
	w.writeDraft("004-unrelated", "Unrelated draft")
	db := w.indexedDB()
	host := newFakeHost(w)
	branchBefore := w.codeBranch()
	headBefore := runGit(t, w.code, "rev-parse", "HEAD")

	if _, err := planstate.OpenPlanPR(context.Background(), db, w.home, draftID, host); err != nil {
		t.Fatalf("planstate.OpenPlanPR(%s): %v", draftID, err)
	}

	if exists(w.draftDir(draftID)) {
		t.Errorf("the draft %s is still in the checkout at %s", draftID, w.draftDir(draftID))
	}
	if got := w.codeBranch(); got != branchBefore {
		t.Errorf("checkout branch = %q, want it left on %q", got, branchBefore)
	}
	if got := runGit(t, w.code, "rev-parse", "HEAD"); got != headBefore {
		t.Errorf("checkout HEAD moved from %s to %s", headBefore, got)
	}
	if got, want := readFile(t, filepath.Join(w.draftDir("004-unrelated"), "README.md")), planReadme("004-unrelated", "Unrelated draft"); got != want {
		t.Errorf("the unrelated draft changed: %q", got)
	}
	if !exists(filepath.Join(w.draftDir("001-alpha"), "README.md")) {
		t.Error("the merged plan 001-alpha left the checkout")
	}
	for _, line := range strings.Split(w.codeStatus(), "\n") {
		if strings.Contains(line, "specs/"+draftID) {
			t.Errorf("checkout status still names the plan: %q", line)
		}
	}
}

// SC-17: once its PR is open the plan reads pr-open.
func TestSC17_PlanReadsPROpenAfterItsPR(t *testing.T) {
	w, _ := openPlanPR(t)
	w.wantState(draftID, planstate.PROpen)
}
