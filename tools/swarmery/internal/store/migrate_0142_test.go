package store_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// TestMigrate0142TDDColumnOwnership: the five columns migration 0142 adds split
// into two halves that must behave OPPOSITELY under a re-scan.
//
//   - tdd_mode and tdd_allow are DOC-owned: the scan upsert rewrites them, back to
//     'off' and '[]' when the `**TDD:**` / `**TDD allow:**` headers are deleted —
//     removing the header has to actually retract the opt-in.
//   - tdd_verdict, tdd_detail and tdd_head are DAEMON-owned: a re-run of the EXACT
//     upsert must leave them alone. This is the dangerous half. A scan fires on the
//     executor's own checkbox tick, which happens WHILE the phase run that stamped
//     the verdict is still settling, so listing one of them in DO UPDATE SET would
//     wipe a verdict seconds after it was written — and the gate reads the column,
//     so the phase would silently fall back to "asked for the check, carries no
//     verdict" and be held forever.
//
// Same shape as TestMigrate0106ReviewColumnsOwnership, and for the same reason:
// the ownership split lives in one SQL constant with no type to enforce it, so the
// only thing that can catch a regression is re-running that constant.
func TestMigrate0142TDDColumnOwnership(t *testing.T) {
	db := openRaw0103(t)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 142`).Scan(&name); err != nil || name != "0142_phase_tdd.sql" {
		t.Fatalf("migration 142 = %q, %v; want 0142_phase_tdd.sql", name, err)
	}

	const doc = "/plan/phase-1-tdd.md"
	upsert := func(mode, allow string) {
		t.Helper()
		if _, err := db.Exec(wsingest.PhaseUpsertSQL,
			1, 1, "Phase one", doc, "[]", 3, 0, "in_progress", nil,
			nil, nil, "[]", "off", nil, 0, 0, "off", "", mode, allow); err != nil {
			t.Fatalf("PhaseUpsertSQL: %v", err)
		}
	}
	read := func() (mode, allow, verdict, detail, head string) {
		t.Helper()
		if err := db.QueryRow(
			`SELECT tdd_mode, tdd_allow, tdd_verdict, tdd_detail, tdd_head FROM epic_phases WHERE doc_path = ?`, doc).
			Scan(&mode, &allow, &verdict, &detail, &head); err != nil {
			t.Fatal(err)
		}
		return
	}

	// A row nobody declared anything for: the whole point of the defaults is that
	// every plan already in the database reads as "never asked, never checked".
	if _, err := db.Exec(`INSERT INTO epic_phases (workspace_task_id, seq, name, doc_path) VALUES (1, 9, 'Raw', '/plan/raw.md')`); err != nil {
		t.Fatal(err)
	}
	var dm, da, dv, dd, dh string
	if err := db.QueryRow(
		`SELECT tdd_mode, tdd_allow, tdd_verdict, tdd_detail, tdd_head FROM epic_phases WHERE doc_path = '/plan/raw.md'`).
		Scan(&dm, &da, &dv, &dd, &dh); err != nil {
		t.Fatal(err)
	}
	if dm != "off" || da != "[]" || dv != "" || dd != "" || dh != "" {
		t.Fatalf("defaults = mode %q allow %q verdict %q detail %q head %q; want off/[]/empty", dm, da, dv, dd, dh)
	}

	// The doc opts in, with an allow list.
	upsert("on", `["internal/orders/total_test.go"]`)
	if mode, allow, _, _, _ := read(); mode != "on" || allow != `["internal/orders/total_test.go"]` {
		t.Errorf("after the doc declared the opt-in: mode = %q, allow = %q", mode, allow)
	}

	// The run stamps its verdict (phaserun.stampTDD's exact statement).
	if _, err := db.Exec(
		`UPDATE epic_phases SET tdd_verdict = ?, tdd_detail = ?, tdd_head = ? WHERE doc_path = ?`,
		"fail", `{"class":"fixable","check":"green","files":[],"commit":"","output":"","suite":"go","reason":"x"}`,
		"deadbeefdeadbeefdeadbeefdeadbeefdeadbeef", doc); err != nil {
		t.Fatal(err)
	}

	// A re-scan — the one that fires on the executor ticking its own checkbox —
	// with the headers now deleted from the doc.
	upsert("off", "[]")
	mode, allow, verdict, detail, head := read()
	if mode != "off" {
		t.Errorf("tdd_mode = %q after a rescan found no header, want off (doc-owned)", mode)
	}
	if allow != "[]" {
		t.Errorf("tdd_allow = %q after a rescan found no header, want [] (doc-owned)", allow)
	}
	if verdict != "fail" {
		t.Errorf("tdd_verdict = %q after a rescan, want fail (daemon-owned, never in DO UPDATE SET)", verdict)
	}
	if detail == "" {
		t.Error("tdd_detail was cleared by a rescan; it is daemon-owned and must never be in DO UPDATE SET")
	}
	if head != "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef" {
		t.Errorf("tdd_head = %q after a rescan, want the stamped sha (daemon-owned)", head)
	}
}
