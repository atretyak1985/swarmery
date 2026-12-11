package api

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// GET /api/epics runs its per-task and per-phase statements on every poll (the
// Plans page polls every 5 s while a phase run is live). In the N = 8 loadsim
// profile (daemon-cpu-under-load phase 2) the statements pinned here were full
// table scans repeated per task or per phase; these tests pin the plans the
// fix gives them, on a migrated empty store.

func explainPlan(t *testing.T, db *sql.DB, q string, args ...any) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+q, args...)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		b.WriteString(detail)
		b.WriteString("\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func openPlanStore(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "plan.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// phaseSurprises used to SCAN phase_surprise (every scored run of every plan,
// fat JSON columns included) once per task, testing each row against the
// task's phases. It must start from the task's phases and seek each current
// run's score by its unique session_uuid.
func TestPhaseSurprisesQuerySeeksByRunSession(t *testing.T) {
	db := openPlanStore(t)
	plan := explainPlan(t, db, phaseSurprisesQuery, 1)
	if strings.Contains(plan, "SCAN s") || strings.Contains(plan, "SCAN phase_surprise") {
		t.Errorf("phase_surprise is scanned, want a SEARCH by session_uuid — plan:\n%s", plan)
	}
	if !strings.Contains(plan, "idx_epic_phases_task") {
		t.Errorf("want the task's phases found through idx_epic_phases_task — plan:\n%s", plan)
	}
}

// The latest review and test-first decision of each phase are correlated
// subqueries in epicPhases' main SELECT: one per phase row. Each must seek the
// phase's decisions, not scan phase_decisions and sort.
func TestEpicPhasesDecisionSubqueriesSeek(t *testing.T) {
	db := openPlanStore(t)
	q := `SELECT ` + phasegate.ReviewDecisionSQL + `, ` + phasegate.TDDDecisionSQL + `
	        FROM epic_phases e WHERE e.workspace_task_id = ?`
	plan := explainPlan(t, db, q, 1)
	if strings.Contains(plan, "SCAN d") {
		t.Errorf("phase_decisions is scanned per phase row — plan:\n%s", plan)
	}
	if strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("a per-phase decision lookup sorts in a temp b-tree — plan:\n%s", plan)
	}
}
