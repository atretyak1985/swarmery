package store

import (
	"database/sql"
	"testing"
)

// TestMigrate0140ResourceSettings: on a fresh database both tables and the
// changed_at index land, a stored row and a log row round-trip, and the log
// accepts NULL old/new values (an unset).
func TestMigrate0140ResourceSettings(t *testing.T) {
	db, err := Open(t.TempDir() + "/m140.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	assertResourceSettingsSchema(t, db)
}

// TestMigrate0140FromPrevious: a database migrated only up to 0139 (the
// previous version, as a live daemon's would be) takes 0140 on the next
// Migrate without touching what was there.
func TestMigrate0140FromPrevious(t *testing.T) {
	path := t.TempDir() + "/m139.db"
	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if err := MigrateUpTo(raw, 139); err != nil {
		t.Fatalf("migrate to 139: %v", err)
	}
	var n int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'resource_settings'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("resource_settings before 0140: count=%d err=%v", n, err)
	}
	raw.Close()

	db, err := Open(path)
	if err != nil {
		t.Fatalf("open + migrate from 139: %v", err)
	}
	defer db.Close()
	assertResourceSettingsSchema(t, db)
}

func assertResourceSettingsSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 140`).Scan(&name); err != nil {
		t.Fatalf("migration 140 not recorded: %v", err)
	}
	if name != "0140_resource_settings.sql" {
		t.Errorf("migration 140 name = %s", name)
	}
	var idx int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_resource_settings_log_changed_at'`).Scan(&idx); err != nil || idx != 1 {
		t.Errorf("changed_at index: count=%d err=%v", idx, err)
	}
	if _, err := db.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES ('sessions.max', '5', '2026-12-02T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES ('sessions.max', '6', '2026-12-02T00:00:00Z')`); err == nil {
		t.Error("duplicate key accepted: key must be the primary key")
	}
	if _, err := db.Exec(`INSERT INTO resource_settings_log (key, old_value, new_value, old_effective, new_effective, origin, changed_at)
		VALUES ('sessions.max', NULL, '5', '4', '5', 'api', '2026-12-02T00:00:00Z'),
		       ('sessions.max', '5', NULL, '5', '4', 'api', '2026-12-02T00:00:01Z')`); err != nil {
		t.Fatal(err)
	}
	var oldV, newV sql.NullString
	if err := db.QueryRow(`SELECT old_value, new_value FROM resource_settings_log ORDER BY id LIMIT 1`).Scan(&oldV, &newV); err != nil {
		t.Fatal(err)
	}
	if oldV.Valid || !newV.Valid || newV.String != "5" {
		t.Errorf("first log row old=%v new=%v, want NULL → 5", oldV, newV)
	}
	if _, err := db.Exec(`INSERT INTO resource_settings_log (key, old_effective, new_effective, changed_at) VALUES ('k', '1', '2', 'now')`); err == nil {
		t.Error("log row without origin accepted")
	}
}
