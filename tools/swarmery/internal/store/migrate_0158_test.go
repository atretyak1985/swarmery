package store

import "testing"

// Migration 0158: a decision's orchestrator restart is claimed once, and a
// released claim can be taken again.
func TestMigrate0158AutopilotResumes(t *testing.T) {
	db := openRaw(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	claim := func(want bool) {
		t.Helper()
		got, err := ClaimAutopilotResume(db, 5, 7, 3, "2026-12-23T00:00:00Z")
		if err != nil || got != want {
			t.Fatalf("claim = (%v, %v), want %v", got, err, want)
		}
	}
	claim(true)
	claim(false)
	if err := ReleaseAutopilotResume(db, 5); err != nil {
		t.Fatal(err)
	}
	claim(true)
}
