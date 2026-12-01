package store

import (
	"strings"
	"testing"
)

// TestMigrate0138SessionRuntime: the table lands without a FK onto sessions
// (the spawner writes before ingest creates the session), a row round-trips,
// and a second write for the same uuid replaces the first.
func TestMigrate0138SessionRuntime(t *testing.T) {
	db, err := Open(t.TempDir() + "/m138.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 138`).Scan(&name); err != nil {
		t.Fatalf("migration 138 not recorded: %v", err)
	}
	if name != "0138_session_runtime.sql" {
		t.Errorf("migration 138 name = %s", name)
	}
	var ddl string
	if err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE name = 'session_runtime'`).Scan(&ddl); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToUpper(ddl), "REFERENCES") {
		t.Errorf("session_runtime must carry no FK: %s", ddl)
	}

	if _, ok, err := GetSessionRuntime(db, "u-1"); err != nil || ok {
		t.Fatalf("empty table: ok=%v err=%v", ok, err)
	}
	in := SessionRuntime{
		SessionUUID: "u-1", NodePath: "/opt/homebrew/bin/node", NodeVersion: "v24.22.2",
		PathSource: "override", PathHead: "/opt/homebrew/bin:/usr/bin", RecordedAt: "2026-12-01T22:00:00Z",
	}
	if err := UpsertSessionRuntime(db, in); err != nil {
		t.Fatal(err)
	}
	got, ok, err := GetSessionRuntime(db, "u-1")
	if err != nil || !ok || got != in {
		t.Fatalf("read back %+v ok=%v err=%v, want %+v", got, ok, err, in)
	}

	// A resume re-spawns the uuid: the latest write wins; RecordedAt defaults.
	again := SessionRuntime{SessionUUID: "u-1", PathSource: "spawnpath", PathHead: "/usr/bin"}
	if err := UpsertSessionRuntime(db, again); err != nil {
		t.Fatal(err)
	}
	got, _, _ = GetSessionRuntime(db, "u-1")
	if got.NodePath != "" || got.PathSource != "spawnpath" || got.RecordedAt == "" || got.RecordedAt == in.RecordedAt {
		t.Errorf("after replace: %+v", got)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_runtime`).Scan(&n); err != nil || n != 1 {
		t.Errorf("rows = %d (%v), want 1", n, err)
	}

	if err := UpsertSessionRuntime(db, SessionRuntime{}); err == nil {
		t.Error("empty uuid accepted")
	}
}
