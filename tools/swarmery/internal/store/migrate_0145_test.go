package store

import (
	"database/sql"
	"testing"
)

// checkDaemonSettings0145 asserts the shape migration 0145 lands: one stored
// row per key with its origin, a change log whose NULL old/new value means
// unset, and the changed_at index.
func checkDaemonSettings0145(t *testing.T, db *sql.DB) {
	t.Helper()
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 145`).Scan(&name); err != nil {
		t.Fatalf("migration 145 not recorded: %v", err)
	}
	if name != "0145_daemon_settings.sql" {
		t.Errorf("migration 145 name = %s", name)
	}
	if _, err := db.Exec(`INSERT INTO daemon_settings (key, value, origin, updated_at)
		VALUES ('SWARMERY_DISPATCH_TIMEOUT_MIN', '60', 'api', '2026-12-09T00:00:00Z')`); err != nil {
		t.Fatalf("insert setting: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO daemon_settings (key, value, origin, updated_at)
		VALUES ('SWARMERY_DISPATCH_TIMEOUT_MIN', '61', 'api', '2026-12-09T00:00:00Z')`); err == nil {
		t.Error("a second row for the same key accepted; key is the primary key")
	}
	if _, err := db.Exec(`INSERT INTO daemon_settings (key, value, origin, updated_at)
		VALUES ('SWARMERY_STALL', NULL, 'api', '2026-12-09T00:00:00Z')`); err == nil {
		t.Error("NULL value accepted; an unset key has no row")
	}
	if _, err := db.Exec(`INSERT INTO daemon_settings_log
		(key, old_value, new_value, old_effective, new_effective, origin, changed_at)
		VALUES ('SWARMERY_DISPATCH_TIMEOUT_MIN', NULL, '60', '45', '60', 'api', '2026-12-09T00:00:00Z')`); err != nil {
		t.Fatalf("insert log row: %v", err)
	}
	var old sql.NullString
	if err := db.QueryRow(`SELECT old_value FROM daemon_settings_log WHERE key = 'SWARMERY_DISPATCH_TIMEOUT_MIN'`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if old.Valid {
		t.Errorf("old_value = %q, want NULL (unset)", old.String)
	}
	if _, err := db.Exec(`INSERT INTO daemon_settings_log
		(key, old_value, new_value, old_effective, new_effective, origin, changed_at)
		VALUES ('SWARMERY_DISPATCH_TIMEOUT_MIN', '60', NULL, NULL, '45', 'api', '2026-12-09T00:00:00Z')`); err == nil {
		t.Error("NULL old_effective accepted; it is NOT NULL")
	}
	var idx int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_daemon_settings_log_changed_at'`).
		Scan(&idx); err != nil || idx != 1 {
		t.Errorf("idx_daemon_settings_log_changed_at present = %d, %v", idx, err)
	}
}

// TestMigrate0145DaemonSettingsFresh: a fresh database gets both tables.
func TestMigrate0145DaemonSettingsFresh(t *testing.T) {
	db, err := Open(t.TempDir() + "/m145.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkDaemonSettings0145(t, db)
}

// TestMigrate0145OnAnExistingDB: a database already migrated to 0144 (the
// previous version, as a copied live DB would be) migrates forward.
func TestMigrate0145OnAnExistingDB(t *testing.T) {
	raw := openRaw(t)
	if err := MigrateUpTo(raw, 144); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'daemon_settings'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("daemon_settings before 0145 = %d, %v; want absent", n, err)
	}
	if err := Migrate(raw); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	checkDaemonSettings0145(t, raw)
}
