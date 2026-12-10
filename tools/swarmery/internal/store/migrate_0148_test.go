package store

import (
	"database/sql"
	"testing"
)

// TestMigrate0148VerifyAccept: epic_phases gains the two nullable acceptance
// columns, NULL on an existing row and writable.
func TestMigrate0148VerifyAccept(t *testing.T) {
	db, err := Open(t.TempDir() + "/m148.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 148`).Scan(&name); err != nil {
		t.Fatalf("migration 148 not recorded: %v", err)
	}
	if name != "0148_verify_accept.sql" {
		t.Errorf("migration 148 name = %s", name)
	}
	if _, err := db.Exec(`INSERT INTO epic_phases (workspace_task_id, seq, name, doc_path, depends_on)
		VALUES (1, 1, 'p', '/plan/phase-1.md', '[]')`); err != nil {
		t.Fatalf("insert phase: %v", err)
	}
	var at, reason sql.NullString
	if err := db.QueryRow(`SELECT verify_accepted_at, verify_accept_reason FROM epic_phases`).Scan(&at, &reason); err != nil {
		t.Fatalf("read acceptance columns: %v", err)
	}
	if at.Valid || reason.Valid {
		t.Errorf("acceptance = (%v, %v), want NULL by default", at, reason)
	}
	if _, err := db.Exec(`UPDATE epic_phases SET verify_accepted_at = '2026-12-10T00:00:00Z',
		verify_accept_reason = 'ok'`); err != nil {
		t.Fatalf("write acceptance columns: %v", err)
	}
}
