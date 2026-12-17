package store

import "testing"

// Migration 0152 — the staged planning wizard's columns: every existing row
// reads as the one-shot wizard (empty stage), with no closing reply recorded.
func TestMigrate0152PlanningStage(t *testing.T) {
	db := openRaw(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 152`).Scan(&name); err != nil {
		t.Fatalf("migration 152 not recorded: %v", err)
	}
	if name != "0152_planning_stage.sql" {
		t.Errorf("migration 152 name = %s, want 0152_planning_stage.sql", name)
	}
	cols := map[string]struct {
		notNull bool
		dflt    *string
	}{}
	rows, err := db.Query(`PRAGMA table_info(planning_sessions)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid     int
			n, typ  string
			notNull int
			dflt    *string
			pk      int
		)
		if err := rows.Scan(&cid, &n, &typ, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		cols[n] = struct {
			notNull bool
			dflt    *string
		}{notNull == 1, dflt}
	}
	st, ok := cols["stage"]
	if !ok || !st.notNull || st.dflt == nil || *st.dflt != "''" {
		t.Errorf("stage column = %+v (present %v), want TEXT NOT NULL DEFAULT ''", st, ok)
	}
	if c, ok := cols["stage_turn_id"]; !ok || c.notNull {
		t.Errorf("stage_turn_id column = %+v (present %v), want a nullable INTEGER", c, ok)
	}
}
