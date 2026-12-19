package planstate_test

// SC-18: the wizard numbers a plan when it starts; while the operator works
// through its stages someone else may land a plan with the same number. When
// the plan's PR is opened and the default branch already holds specs/NNN-*
// with that number, the plan's dir on its plan branch takes the next free
// number instead, and the old id becomes an alias of the plan's task, so every
// link minted under the old id keeps working.

import (
	"context"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
)

const takenID = "003-bulk-export" // the number the wizard issued

// renumberedPR indexes the draft under takenID, lets the host's default branch
// take number 3 (and, when also is set, lets more happen on the host), then
// opens the plan's PR. It returns the one plan branch the host gained for it
// and a resolver of task_aliases.
func renumberedPR(t *testing.T, also func(*world)) (*world, *fakeHost, string, func(string) string) {
	t.Helper()
	w := newWorld(t)
	w.writeDraft(takenID, "Bulk export")
	db := w.indexedDB()
	if taskIDOf(t, db, takenID) == 0 {
		t.Fatalf("fixture: the scanner did not index the draft %s", takenID)
	}

	w.mateMerges("003-other", "Someone else's plan")
	if also != nil {
		also(w)
	}
	before := w.originPlanBranches()

	host := newFakeHost(w)
	if _, err := planstate.OpenPlanPR(context.Background(), db, w.home, takenID, host); err != nil {
		t.Fatalf("planstate.OpenPlanPR(%s): %v", takenID, err)
	}

	var ours []string
	for _, b := range w.originPlanBranches() {
		if !contains(before, b) {
			ours = append(ours, b)
		}
	}
	if len(ours) != 1 {
		t.Fatalf("the host gained plan branches %v, want exactly one for the plan", ours)
	}
	return w, host, ours[0], func(alias string) string { return aliasTarget(t, db, alias) }
}

// SC-18: the dir in the plan branch takes the next free number, 004, because
// the default branch already holds 003-other.
func TestSC18_TakenNumberMovesToTheNextFree(t *testing.T) {
	w, _, branch, _ := renumberedPR(t, nil)
	dirs := w.treeDirs(branch)
	if contains(dirs, takenID) {
		t.Errorf("plan branch %s still holds specs/%s next to the default branch's 003-other: %v", branch, takenID, dirs)
	}
	if !contains(dirs, "004-bulk-export") {
		t.Errorf("plan branch %s holds %v, want specs/004-bulk-export", branch, dirs)
	}
	if !contains(dirs, "003-other") {
		t.Errorf("plan branch %s is not built on the default branch that holds 003-other: %v", branch, dirs)
	}
	var want []string
	for _, name := range planFiles {
		want = append(want, "specs/004-bulk-export/"+name)
	}
	sort.Strings(want)
	if got := w.filesOfTip(branch); !reflect.DeepEqual(got, want) {
		t.Errorf("files of %s's commit = %v, want exactly %v", branch, got, want)
	}
	if n := w.commitsAhead(branch); n != "1" {
		t.Errorf("%s is %s commit(s) ahead of main, want exactly 1", branch, n)
	}
}

// SC-18: the renumbered plan keeps its content: only the dir's number changed.
func TestSC18_RenumberedPlanKeepsItsFiles(t *testing.T) {
	w, _, branch, _ := renumberedPR(t, nil)
	if got, want := w.showOnOrigin(branch, "specs/004-bulk-export/phase-1-core.md"),
		readFileFromPlan(t, "Bulk export", "phase-1-core.md"); got != want {
		t.Errorf("phase-1-core.md on %s = %q, want the draft's %q", branch, got, want)
	}
}

// SC-18: the old id is recorded in task_aliases and resolves to the plan's
// task, which now carries the new id.
func TestSC18_OldIDBecomesAnAlias(t *testing.T) {
	_, _, _, resolve := renumberedPR(t, nil)
	if got := resolve(takenID); got != "004-bulk-export" {
		t.Errorf("task_aliases resolves %q to %q, want the renumbered plan 004-bulk-export", takenID, got)
	}
}

// SC-18: the PR is opened for the renumbered plan's branch.
func TestSC18_PRIsOpenedForTheRenumberedBranch(t *testing.T) {
	_, host, branch, _ := renumberedPR(t, nil)
	reqs := host.requests()
	if len(reqs) != 1 || reqs[0].Head != branch {
		t.Errorf("PR requests = %+v, want one with head %s", reqs, branch)
	}
}

// SC-18: "next free" skips a number another plan's branch already holds on the
// host, not only the default branch's numbers.
func TestSC18_NextFreeSkipsANumberHeldByAnotherPlanBranch(t *testing.T) {
	w, _, branch, resolve := renumberedPR(t, func(w *world) {
		w.matePushesPlanBranch("004-queued", "Queued elsewhere")
	})
	dirs := w.treeDirs(branch)
	if !contains(dirs, "005-bulk-export") {
		t.Errorf("plan branch %s holds %v, want specs/005-bulk-export (003 merged, 004 on plan/004-queued)", branch, dirs)
	}
	if got := resolve(takenID); got != "005-bulk-export" {
		t.Errorf("task_aliases resolves %q to %q, want 005-bulk-export", takenID, got)
	}
}

// SC-18: a number nobody took is kept — no rename, no alias.
func TestSC18_FreeNumberIsKeptWithoutAlias(t *testing.T) {
	w := newWorld(t)
	w.writeDraft(takenID, "Bulk export")
	db := w.indexedDB()
	host := newFakeHost(w)
	if _, err := planstate.OpenPlanPR(context.Background(), db, w.home, takenID, host); err != nil {
		t.Fatalf("planstate.OpenPlanPR(%s): %v", takenID, err)
	}
	if dirs := w.treeDirs("plan/" + takenID); !contains(dirs, takenID) {
		t.Errorf("plan branch holds %v, want specs/%s kept", dirs, takenID)
	}
	if n := aliasRows(t, db, takenID); n != 0 {
		t.Errorf("task_aliases has %d row(s) for %s, whose number was free", n, takenID)
	}
	if taskIDOf(t, db, takenID) == 0 {
		t.Errorf("the plan's task no longer answers to %s", takenID)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// readFileFromPlan is the content writePlan gives a plan file, read back from
// a scratch plan written with the same title.
func readFileFromPlan(t *testing.T, title, name string) string {
	t.Helper()
	root := t.TempDir()
	writePlan(t, root, "000-scratch", title)
	return readFile(t, filepath.Join(root, "specs", "000-scratch", name))
}
