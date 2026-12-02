package store

import "testing"

// TestMigrate0139AddsGraderInputs: both inputs_json columns land with the '{}'
// default, so rows written before the record read as "inputs not recorded".
func TestMigrate0139AddsGraderInputs(t *testing.T) {
	db, err := Open(t.TempDir() + "/m139.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 139`).Scan(&name); err != nil {
		t.Fatalf("migration 139 not recorded: %v", err)
	}
	if name != "0139_grader_inputs.sql" {
		t.Errorf("migration 139 name: want 0139_grader_inputs.sql, got %s", name)
	}
	if _, err := db.Exec(`INSERT INTO phase_reviews (scope, phase_id, workspace_task_id, verdict, started_at)
		VALUES ('phase', 1, '1', 'pass', '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO verification_runs (target_key, status, started_at)
		VALUES ('phase:1', 'pass', '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"phase_reviews", "verification_runs"} {
		var g string
		if err := db.QueryRow(`SELECT inputs_json FROM ` + table).Scan(&g); err != nil {
			t.Fatalf("%s.inputs_json: %v", table, err)
		}
		if g != "{}" {
			t.Errorf("%s.inputs_json default = %q, want {}", table, g)
		}
	}
}
