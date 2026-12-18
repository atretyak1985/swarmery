package store

import "testing"

// Migration 0153 — plan autopilot: a plan with no row reads as off, the switch
// round-trips, and the answers are counted per phase.
func TestMigrate0153PlanAutopilot(t *testing.T) {
	db := openRaw(t)
	if err := Migrate(db); err != nil {
		t.Fatalf("migrate fresh db: %v", err)
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM schema_migrations WHERE version = 153`).Scan(&name); err != nil {
		t.Fatalf("migration 153 not recorded: %v", err)
	}
	if name != "0153_plan_autopilot.sql" {
		t.Errorf("migration 153 name = %s, want 0153_plan_autopilot.sql", name)
	}
	on, err := PlanAutopilotEnabled(db, 7)
	if err != nil || on {
		t.Fatalf("a plan with no row = (%v, %v), want off", on, err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false, true} {
		if err := SetPlanAutopilot(db, 7, want, "2026-12-17T00:00:00Z"); err != nil {
			t.Fatalf("set %v: %v", want, err)
		}
		if got, err := PlanAutopilotEnabled(db, 7); err != nil || got != want {
			t.Fatalf("enabled = (%v, %v), want %v", got, err, want)
		}
	}
	for _, phase := range []int64{3, 3, 4} {
		if err := InsertAutopilotAnswer(db, AutopilotAnswer{
			TaskID: 7, PhaseID: phase, DecisionID: "D-1", Option: "other", Note: "n", CreatedAt: "2026-12-17T00:00:00Z",
		}); err != nil {
			t.Fatalf("insert answer: %v", err)
		}
	}
	if n, err := CountAutopilotAnswers(db, 3); err != nil || n != 2 {
		t.Errorf("answers on phase 3 = (%d, %v), want 2", n, err)
	}
	all, err := ListAutopilotAnswers(db, 7)
	if err != nil || len(all) != 3 {
		t.Errorf("answers of the plan = (%d, %v), want 3", len(all), err)
	}
}
