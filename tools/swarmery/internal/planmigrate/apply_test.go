package planmigrate_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planmigrate"
)

// SC-15: a failure between copying the plans and writing the database leaves
// both as they were — no half-moved plan in specs/, no .migrated marker, no
// changed row. The failure is injected from outside: a trigger that aborts any
// write of an alias, the database step every applied migration must take.
func TestApplyFailureBetweenCopyAndDatabaseLeavesFilesAndDatabaseUnchanged(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.Exec(`CREATE TRIGGER planmigrate_test_fail_alias BEFORE INSERT ON task_aliases
		BEGIN SELECT RAISE(ABORT, 'injected failure: database step'); END`); err != nil {
		t.Fatalf("install the failing trigger (task_aliases must exist): %v", err)
	}
	filesBefore := snapshot(t, f.root, f.code)
	dbBefore := dumpTables(t, f.db)

	if _, err := planmigrate.Apply(f.db, f.options()); err == nil {
		t.Fatal("Apply reported success although every task_aliases write fails — the failure was swallowed")
	}

	if diff := snapshotDiff(filesBefore, snapshot(t, f.root, f.code)); diff != "" {
		t.Errorf("a failed Apply left the files changed:\n%s", diff)
	}
	if got := dumpTables(t, f.db); got != dbBefore {
		t.Errorf("a failed Apply left the database changed\nbefore:\n%s\nafter:\n%s", dbBefore, got)
	}
}
