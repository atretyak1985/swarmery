package store

import (
	"database/sql"
	"testing"
)

// checkResourceSettings0140 asserts the shape migration 0140 lands: both tables
// accept a row, NULL old/new values mean unset, and the changed_at index exists.
func checkResourceSettings0140(t *testing.T, db *sql.DB) {
	t.Helper()
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 140`).Scan(&name); err != nil {
		t.Fatalf("migration 140 not recorded: %v", err)
	}
	if name != "0140_resource_settings.sql" {
		t.Errorf("migration 140 name = %s", name)
	}
	if _, err := db.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES ('pool.workers', '10', '2026-12-03T00:00:00Z')`); err != nil {
		t.Fatalf("insert setting: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO resource_settings (key, value, updated_at) VALUES ('pool.workers', '11', '2026-12-03T00:00:00Z')`); err == nil {
		t.Error("a second row for the same key accepted; key is the primary key")
	}
	if _, err := db.Exec(`INSERT INTO resource_settings_log
		(key, old_value, new_value, old_effective, new_effective, origin, changed_at)
		VALUES ('pool.workers', NULL, '10', '14', '10', 'api', '2026-12-03T00:00:00Z')`); err != nil {
		t.Fatalf("insert log row: %v", err)
	}
	var old sql.NullString
	if err := db.QueryRow(`SELECT old_value FROM resource_settings_log WHERE key = 'pool.workers'`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if old.Valid {
		t.Errorf("old_value = %q, want NULL (unset)", old.String)
	}
	if _, err := db.Exec(`INSERT INTO resource_settings_log
		(key, old_value, new_value, old_effective, new_effective, origin, changed_at)
		VALUES ('pool.workers', '10', NULL, NULL, '14', 'api', '2026-12-03T00:00:00Z')`); err == nil {
		t.Error("NULL old_effective accepted; it is NOT NULL")
	}
	var idx int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_resource_settings_log_changed_at'`).
		Scan(&idx); err != nil || idx != 1 {
		t.Errorf("idx_resource_settings_log_changed_at present = %d, %v", idx, err)
	}
}

// TestMigrate0140ResourceSettingsFresh: a fresh database gets both tables.
func TestMigrate0140ResourceSettingsFresh(t *testing.T) {
	db, err := Open(t.TempDir() + "/m140.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkResourceSettings0140(t, db)
}

// TestMigrate0140OnAnExistingDB: a database already migrated to 0139 (the
// previous version, as a copied live DB would be) migrates forward.
func TestMigrate0140OnAnExistingDB(t *testing.T) {
	raw := openRaw(t)
	if err := MigrateUpTo(raw, 139); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'resource_settings'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("resource_settings before 0140 = %d, %v; want absent", n, err)
	}
	if err := Migrate(raw); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	checkResourceSettings0140(t, raw)
}
