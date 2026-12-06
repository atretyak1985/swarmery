package store

import "testing"

// InsertAutoDecision continues the task's D-n sequence with a decided, cheap
// row that never holds work; DeleteDecision takes it back out.
func TestInsertAutoDecision(t *testing.T) {
	db := openRaw(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	const now = "2026-12-06T00:00:00Z"
	if _, created, err := UpsertStopDecision(db, 7, 70, "a guard stop", []string{"a", "b"}, "", now); err != nil || !created {
		t.Fatalf("seed stop decision: created=%v err=%v", created, err)
	}

	d, err := InsertAutoDecision(db, 7, 71, "PR opened in main", "marked [LAND]", now)
	if err != nil {
		t.Fatalf("InsertAutoDecision: %v", err)
	}
	if d.DecisionID != "D-2" || d.Seq != 2 {
		t.Errorf("id = %s seq %d, want D-2 continuing the task's sequence", d.DecisionID, d.Seq)
	}
	if d.Source != DecisionSourceStop || d.Status != DecisionDecided || d.Cost != DecisionCostCheap {
		t.Errorf("row = source %q status %q cost %q, want stop/decided/cheap", d.Source, d.Status, d.Cost)
	}
	if d.HoldsWork() {
		t.Error("an automatic decision must never hold a phase")
	}
	if d.Answer != "marked [LAND]" || d.DecidedAt == nil || *d.DecidedAt != now {
		t.Errorf("answer %q decided_at %v", d.Answer, d.DecidedAt)
	}
	if d.PhaseID == nil || *d.PhaseID != 71 || d.WorkspaceTaskID == nil || *d.WorkspaceTaskID != 7 {
		t.Errorf("phase/task = %v/%v, want 71/7", d.PhaseID, d.WorkspaceTaskID)
	}
	// Another task's sequence is its own.
	if other, err := InsertAutoDecision(db, 8, 80, "q", "a", now); err != nil || other.DecisionID != "D-1" {
		t.Errorf("other task = %+v, %v; want D-1", other, err)
	}

	if err := DeleteDecision(db, d.ID); err != nil {
		t.Fatalf("DeleteDecision: %v", err)
	}
	ds, err := ListTaskDecisions(db, 7)
	if err != nil || len(ds) != 1 || ds[0].DecisionID != "D-1" {
		t.Errorf("after delete = %+v, %v; want only D-1", ds, err)
	}
}
