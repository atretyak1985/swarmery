package store

import "testing"

const insReservation0141 = `INSERT INTO session_reservations
	(slot_key, kind, workers, mem_mb, budget_workers, budget_mem_mb, cmd_timeout_s,
	 share_source, admitted_at, released_at)
	VALUES (?, 'default', 1, 512, 1, 512, 0, 'default', '2026-12-02T00:00:00Z', ?)`

// TestMigrate0141SessionReservations: on a fresh database the ledger exists, its
// defaults hold, the partial unique index refuses a second OPEN row for one key
// while allowing closed history beside it, and the uuid index is present.
func TestMigrate0141SessionReservations(t *testing.T) {
	db, err := Open(t.TempDir() + "/m141.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 141`).Scan(&name); err != nil {
		t.Fatalf("migration 141 not recorded: %v", err)
	}
	if name != "0141_session_reservations.sql" {
		t.Errorf("migration 141 name = %s", name)
	}

	if _, err := db.Exec(insReservation0141, "phaserun:1", nil); err != nil {
		t.Fatalf("first open row refused: %v", err)
	}
	var uuid string
	var countsCap int
	var reqW, reqM any
	if err := db.QueryRow(`SELECT session_uuid, counts_cap, requested_workers, requested_mem_mb
		FROM session_reservations WHERE slot_key = 'phaserun:1'`).Scan(&uuid, &countsCap, &reqW, &reqM); err != nil {
		t.Fatal(err)
	}
	if uuid != "" || countsCap != 1 || reqW != nil || reqM != nil {
		t.Errorf("defaults: uuid=%q counts_cap=%d requested=(%v,%v), want '', 1, NULL, NULL", uuid, countsCap, reqW, reqM)
	}

	if _, err := db.Exec(insReservation0141, "phaserun:1", nil); err == nil {
		t.Error("a second OPEN row for one slot key was accepted")
	}
	if _, err := db.Exec(insReservation0141, "phaserun:1", "2026-12-02T01:00:00Z"); err != nil {
		t.Errorf("a CLOSED row beside the open one refused: %v", err)
	}
	if _, err := db.Exec(insReservation0141, "phaserun:1", "2026-12-02T02:00:00Z"); err != nil {
		t.Errorf("a second closed row for one key refused: %v", err)
	}
	if _, err := db.Exec(insReservation0141, "planrun:1", nil); err != nil {
		t.Errorf("an open row for another key refused: %v", err)
	}

	// Closing the open row frees the key for the next admission.
	if _, err := db.Exec(`UPDATE session_reservations SET released_at = '2026-12-02T03:00:00Z'
		WHERE slot_key = 'phaserun:1' AND released_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(insReservation0141, "phaserun:1", nil); err != nil {
		t.Errorf("a new open row after the close refused: %v", err)
	}

	for _, idx := range []string{"idx_session_reservations_open_key", "idx_session_reservations_uuid"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx).
			Scan(&n); err != nil || n != 1 {
			t.Errorf("%s present = %d, %v", idx, n, err)
		}
	}
}

// TestMigrate0141OnAnExistingDB: a database migrated to the previous version
// (0139) migrates forward and gets the ledger.
func TestMigrate0141OnAnExistingDB(t *testing.T) {
	raw := openRaw(t)
	if err := MigrateUpTo(raw, 139); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'session_reservations'`).
		Scan(&n); err != nil || n != 0 {
		t.Fatalf("session_reservations before 0141 = %d, %v; want absent", n, err)
	}
	if err := Migrate(raw); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := raw.Exec(insReservation0141, "dispatch:4", nil); err != nil {
		t.Fatalf("insert after migrating forward: %v", err)
	}
	if _, err := raw.Exec(insReservation0141, "dispatch:4", nil); err == nil {
		t.Error("a second OPEN row for one slot key was accepted after migrating forward")
	}
}
