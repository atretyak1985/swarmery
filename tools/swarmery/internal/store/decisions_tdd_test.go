package store_test

import (
	"path/filepath"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// A test-first decision shares the `stop` source (the CHECK on
// phase_decisions.source is a closed set) and is told apart by its guard_json
// marker. The two kinds must never refresh each other: a guard decision and a
// test-first decision on the same phase are two questions with different
// answers, and one overwriting the other would lose a question the operator
// still has to answer.
func TestTDDDecisionIsSeparateFromTheStopDecision(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	const task, phase = int64(7), int64(70)
	const now = "2026-12-08T10:00:00Z"

	guard, created, err := store.UpsertStopDecision(db, task, phase, "protected paths changed", []string{"allow-add-to-scope", "reject"}, `{"protectedChanged":["a.yml"]}`, now)
	if err != nil || !created {
		t.Fatalf("stop decision: %+v, %v, %v", guard, created, err)
	}
	tdd, created, err := store.UpsertTDDDecision(db, task, phase, "the first commit is not tests-only", []string{"relaunch", "accept", "tdd-off"}, `{"tdd":true,"check":"tests-only"}`, now)
	if err != nil || !created {
		t.Fatalf("tdd decision: %+v, %v, %v", tdd, created, err)
	}
	if tdd.ID == guard.ID || tdd.Seq != guard.Seq+1 || tdd.Source != store.DecisionSourceStop {
		t.Fatalf("tdd decision = %+v, want a new stop-source row continuing the D-n sequence after %+v", tdd, guard)
	}
	if !store.IsTDDDecision(tdd) || store.IsTDDDecision(guard) {
		t.Fatalf("IsTDDDecision: tdd=%v guard=%v, want true/false", store.IsTDDDecision(tdd), store.IsTDDDecision(guard))
	}

	// Each refreshes only itself.
	again, created, err := store.UpsertTDDDecision(db, task, phase, "still not tests-only", []string{"relaunch", "accept", "tdd-off"}, `{"tdd":true,"check":"tests-only"}`, now)
	if err != nil || created || again.ID != tdd.ID || again.Question != "still not tests-only" {
		t.Fatalf("tdd refresh = %+v, created %v, %v", again, created, err)
	}
	g2, created, err := store.UpsertStopDecision(db, task, phase, "protected paths changed again", []string{"allow-add-to-scope", "reject"}, `{"protectedChanged":["b.yml"]}`, now)
	if err != nil || created || g2.ID != guard.ID {
		t.Fatalf("stop refresh = %+v, created %v, %v — it must refresh the guard decision, not the test-first one", g2, created, err)
	}
	got, err := store.GetDecision(db, tdd.ID)
	if err != nil || got.Question != "still not tests-only" || !store.IsTDDDecision(got) {
		t.Fatalf("the stop refresh overwrote the test-first decision: %+v, %v", got, err)
	}

	latest, ok, err := store.LatestTDDDecision(db, task, phase)
	if err != nil || !ok || latest.ID != tdd.ID {
		t.Fatalf("LatestTDDDecision = %+v, %v, %v", latest, ok, err)
	}
	if _, ok, err := store.LatestTDDDecision(db, task, phase+1); err != nil || ok {
		t.Fatalf("LatestTDDDecision of another phase = %v, %v, want none", ok, err)
	}
}

// Migration 0143 adds the daemon-owned round counter, defaulting to 0 so every
// phase already in the database reads as "no automatic round spent".
func TestMigrate0143TDDFixRound(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 143`).Scan(&name); err != nil || name != "0143_phase_tdd_rounds.sql" {
		t.Fatalf("migration 143 = %q, %v; want 0143_phase_tdd_rounds.sql", name, err)
	}
	if _, err := db.Exec(`INSERT INTO epic_phases (workspace_task_id, seq, name, doc_path) VALUES (1, 1, 'Raw', '/plan/raw.md')`); err != nil {
		t.Fatal(err)
	}
	var round int
	if err := db.QueryRow(`SELECT tdd_fix_round FROM epic_phases WHERE doc_path = '/plan/raw.md'`).Scan(&round); err != nil || round != 0 {
		t.Fatalf("tdd_fix_round default = %d, %v; want 0", round, err)
	}
}
