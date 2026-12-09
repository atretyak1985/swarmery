package store_test

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wsingest"
)

// TestMigratePhaseQualityColumns: the phase_quality migration adds
// quality_header (doc-owned, written by the scan's own statement), and
// quality_level / quality_source (daemon-owned, stamped at run start).
//
// The migration is looked up by NAME, not by version: its number is assigned at
// landing (the next above main's highest), and the test must not need an edit
// when it is renumbered.
//
// Defaults are the no-change contract: every phase already in the database
// reads as "no header, effective level off, never resolved". None of the three
// columns may be in PhaseUpsertSQL's DO UPDATE SET list — a re-scan fires on the
// executor's own checkbox tick and would wipe the level its run just stamped.
func TestMigratePhaseQualityColumns(t *testing.T) {
	db := openRaw0103(t)
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name LIKE '%\_phase\_quality.sql' ESCAPE '\'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("phase_quality migration rows = %d, %v; want exactly 1", n, err)
	}

	if _, err := db.Exec(`INSERT INTO epic_phases (workspace_task_id, seq, name, doc_path) VALUES (1, 9, 'Raw', '/plan/raw.md')`); err != nil {
		t.Fatal(err)
	}
	var h, l, s string
	if err := db.QueryRow(`SELECT quality_header, quality_level, quality_source FROM epic_phases WHERE doc_path = '/plan/raw.md'`).
		Scan(&h, &l, &s); err != nil {
		t.Fatal(err)
	}
	if h != "" || l != "off" || s != "" {
		t.Fatalf("defaults = header %q level %q source %q; want ''/off/''", h, l, s)
	}

	const doc = "/plan/phase-1-quality.md"
	upsert := func() {
		t.Helper()
		if _, err := db.Exec(wsingest.PhaseUpsertSQL,
			1, 1, "Phase one", doc, "[]", 3, 0, "in_progress", nil,
			nil, nil, "[]", "off", nil, 0, 0, "off", "", "off", "[]"); err != nil {
			t.Fatalf("PhaseUpsertSQL: %v", err)
		}
	}
	upsert()
	if _, err := db.Exec(`UPDATE epic_phases SET quality_header = ?, quality_level = ?, quality_source = ? WHERE doc_path = ?`,
		"strict — D-3", "strict", "header", doc); err != nil {
		t.Fatal(err)
	}
	upsert()
	if err := db.QueryRow(`SELECT quality_header, quality_level, quality_source FROM epic_phases WHERE doc_path = ?`, doc).
		Scan(&h, &l, &s); err != nil {
		t.Fatal(err)
	}
	if h != "strict — D-3" || l != "strict" || s != "header" {
		t.Fatalf("after a re-scan upsert: header %q level %q source %q; the upsert must not touch them", h, l, s)
	}
}
