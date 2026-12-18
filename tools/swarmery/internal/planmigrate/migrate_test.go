package planmigrate_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// SC-15: plans from working/ and archive/ land in specs/NNN-slug/, numbered by
// their start date — not by zone, not by name.
func TestApplyNumbersPlansByStartDateAcrossWorkingAndArchive(t *testing.T) {
	f := newFixture(t)

	f.apply(t)

	want := []string{"001-zulu", "002-alpha", "003-mike", "004-kilo"}
	if got := f.specsPlans(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("specs/ plan dirs = %v, want %v (by start date: zulu 2026-01-10 from archive/, "+
			"alpha 2026-02-05, mike 2026-03-01, kilo 2026-04-12)", got, want)
	}
	for _, name := range want {
		if _, err := os.Stat(filepath.Join(f.specsDir(), name, "README.md")); err != nil {
			t.Errorf("specs/%s has no README.md: %v", name, err)
		}
	}
}

// SC-15: the move keeps every checkbox and every phase Status: row byte for
// byte — ticked, open, nested, bold and bare alike.
func TestApplyKeepsCheckboxesAndStatusLinesByteForByte(t *testing.T) {
	f := newFixture(t)
	before := map[string]map[string]string{}
	for _, p := range allPlans {
		before[p.slug] = map[string]string{}
		for _, name := range []string{phaseOne, phaseTwo, planSpec} {
			before[p.slug][name] = readFile(t, filepath.Join(f.taskDir(p), "plan", name))
		}
	}

	f.apply(t)

	for _, p := range allPlans {
		dst := f.migratedDir(t, p)
		for name, src := range before[p.slug] {
			want := keptLines(src)
			if len(want) == 0 {
				t.Fatalf("fixture: %s/%s has no checkbox or Status: line", p.slug, name)
			}
			got := keptLines(readFile(t, filepath.Join(dst, name)))
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s/%s: checkbox and Status: lines changed in the move\n got: %q\nwant: %q",
					filepath.Base(dst), name, got, want)
			}
		}
	}
}

// SC-15: every moved plan's old id is recorded in task_aliases, so the links
// that carry it keep resolving.
func TestApplyRecordsOldIDInTaskAliases(t *testing.T) {
	f := newFixture(t)

	f.apply(t)

	for _, p := range allPlans {
		if n := aliasRowsNaming(t, f.db, p.oldID()); n == 0 {
			t.Errorf("task_aliases has no row naming the old id %q", p.oldID())
		}
	}
}

// SC-15: a plan an agent is running right now is left where it is — not
// copied, not marked as migrated, not aliased — while the others move.
func TestApplySkipsPlanWithActiveRun(t *testing.T) {
	f := newFixture(t)
	f.markRun(t, kilo, "running")
	kiloBefore := snapshot(t, f.taskDir(kilo))

	f.apply(t)

	want := []string{"001-zulu", "002-alpha", "003-mike"}
	if got := f.specsPlans(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("specs/ plan dirs = %v, want %v (kilo has a running phase and must stay put)", got, want)
	}
	if diff := snapshotDiff(kiloBefore, snapshot(t, f.taskDir(kilo))); diff != "" {
		t.Errorf("the running plan's folder changed:\n%s", diff)
	}
	if markerAtOrAbove(f.taskDir(kilo), f.root) {
		t.Errorf("a .migrated marker covers the running plan %s — the scanner would stop reading it", kilo.oldID())
	}
	if n := aliasRowsNaming(t, f.db, kilo.oldID()); n != 0 {
		t.Errorf("task_aliases has %d row(s) for the skipped plan %s, want none", n, kilo.oldID())
	}
}

// SC-15: the old folder is not deleted — it stays, byte for byte, as the
// backup copy, and carries a .migrated marker.
func TestApplyLeavesOldFolderWithMigratedMarker(t *testing.T) {
	f := newFixture(t)
	before := map[string]map[string]string{}
	for _, p := range allPlans {
		before[p.slug] = snapshot(t, f.taskDir(p))
	}

	f.apply(t)

	for _, p := range allPlans {
		dir := f.taskDir(p)
		after := snapshot(t, dir)
		for path := range after {
			if filepath.Base(path) == ".migrated" {
				delete(after, path)
			}
		}
		if diff := snapshotDiff(before[p.slug], after); diff != "" {
			t.Errorf("plan %s: the old folder did not stay intact:\n%s", p.oldID(), diff)
		}
		if !markerAtOrAbove(dir, f.root) {
			t.Errorf("plan %s: no .migrated marker in %s or above it", p.oldID(), dir)
		}
	}
}

// SC-15: a plan skipped for its active run moves later with the same command,
// once the run has ended — and the plans already moved are not moved twice.
func TestApplyMovesSkippedPlanOnceItsRunEnds(t *testing.T) {
	f := newFixture(t)
	f.markRun(t, kilo, "running")
	f.apply(t)
	// The daemon runs between the two migrations and re-indexes.
	f.scan(t, wsingest.Config{WorkspaceRoot: f.root})
	f.markRun(t, kilo, "done")

	f.apply(t)

	want := []string{"001-zulu", "002-alpha", "003-mike", "004-kilo"}
	if got := f.specsPlans(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("specs/ plan dirs after the second run = %v, want %v", got, want)
	}
	if n := aliasRowsNaming(t, f.db, kilo.oldID()); n == 0 {
		t.Errorf("task_aliases has no row naming %q after it moved", kilo.oldID())
	}
}

// SC-16: after the migration the daemon scans the moved plans with no
// AGENT_WORKSPACE_ROOT and no workspace folder on disk, and finds each one
// with the phases and ticked boxes it had before.
func TestScanAfterApplyNeedsNoWorkspaceRoot(t *testing.T) {
	f := newFixture(t)
	type state struct{ phases, done int }
	before := map[string]state{}
	for _, p := range allPlans {
		ph, done := f.doneCheckboxes(t, p.oldID())
		before[p.slug] = state{ph, done}
	}

	f.apply(t)

	if err := os.RemoveAll(f.root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENT_WORKSPACE_ROOT", "")
	t.Setenv("SWARMERY_WORKSPACE_ROOT", "")
	if _, err := wsingest.New(f.db, wsingest.Config{}).Scan(); err != nil {
		t.Fatalf("scan without a workspace root: %v", err)
	}

	for _, p := range allPlans {
		id := filepath.Base(f.migratedDir(t, p))
		ph, done := f.doneCheckboxes(t, id)
		if got := (state{ph, done}); got != before[p.slug] {
			t.Errorf("plan %s → %s: indexed with %d phases / %d ticked boxes, want %d / %d as before the move",
				p.oldID(), id, ph, done, before[p.slug].phases, before[p.slug].done)
		}
	}
}
