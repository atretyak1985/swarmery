package store_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// A doc-conflict decision (the copy-back could not merge the executor's doc with
// the workspace's) shares the stop source like the test-first decision and is
// told apart by its own guard_json marker. A guard or agent stop raised after it
// on the same run must not refresh it, nor it them: the operator has two
// questions, and one overwriting the other loses the returned text's pointer.
func TestDocConflictDecisionIsSeparateFromTheOtherStopDecisions(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	const task, phase = int64(7), int64(70)
	const now = "2026-12-10T10:00:00Z"
	opts := []string{"take-run", "keep-workspace"}

	conflict, created, err := store.UpsertDocConflictDecision(db, task, phase, "Goal changed on both sides", opts,
		`{"docConflict":true,"sections":["Goal"]}`, now)
	if err != nil || !created {
		t.Fatalf("doc-conflict decision: %+v, %v, %v", conflict, created, err)
	}
	if !store.IsDocConflictDecision(conflict) || conflict.Source != store.DecisionSourceStop {
		t.Fatalf("doc-conflict decision = %+v, want a stop-source row carrying the marker", conflict)
	}
	guard, created, err := store.UpsertStopDecision(db, task, phase, "protected paths changed", []string{"allow-add-to-scope", "reject"}, `{"protectedChanged":["a.yml"]}`, now)
	if err != nil || !created || guard.ID == conflict.ID {
		t.Fatalf("stop decision = %+v, created %v, %v — it must not refresh the doc-conflict row", guard, created, err)
	}
	if store.IsDocConflictDecision(guard) {
		t.Fatal("a guard decision reads as a doc conflict")
	}
	tdd, created, err := store.UpsertTDDDecision(db, task, phase, "not tests-only", []string{"relaunch"}, `{"tdd":true}`, now)
	if err != nil || !created || tdd.ID == conflict.ID {
		t.Fatalf("tdd decision = %+v, created %v, %v — it must not refresh the doc-conflict row", tdd, created, err)
	}
	again, created, err := store.UpsertDocConflictDecision(db, task, phase, "Goal and Design changed on both sides", opts,
		`{"docConflict":true,"sections":["Goal","Design"]}`, now)
	if err != nil || created || again.ID != conflict.ID || !strings.Contains(again.Question, "Design") {
		t.Fatalf("doc-conflict refresh = %+v, created %v, %v", again, created, err)
	}
	if _, _, err := store.UpsertDocConflictDecision(db, task, phase, "q", opts, `{"sections":[]}`, now); err == nil {
		t.Fatal("a doc-conflict decision without the marker was accepted")
	}
}
