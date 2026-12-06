package phaserun

import (
	"database/sql"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// ── healing a stale `blocked` (decision D-7, SC-7) ──

// seedBlocked adds a phase of the fixture's plan in the given state.
func seedBlocked(t *testing.T, db *sql.DB, taskID int64, seq int, runState, landing string, done, total int) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO epic_phases
		(workspace_task_id, seq, name, doc_path, depends_on, checkboxes_total, checkboxes_done,
		 run_state, run_error, run_blocked_fingerprint, landing_state)
		VALUES (?, ?, 'P', ?, '[]', ?, ?, ?, 'cannot open the PR', 'fp', ?)`,
		taskID, seq, "/plan/phase-"+string(rune('0'+seq))+".md", total, done, runState, landing)
	if err != nil {
		t.Fatalf("seed phase: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

type healedRow struct {
	state, runError string
	fingerprint     sql.NullString
}

func healRow(t *testing.T, db *sql.DB, id int64) healedRow {
	t.Helper()
	var r healedRow
	var re sql.NullString
	if err := db.QueryRow(`SELECT run_state, run_error, run_blocked_fingerprint FROM epic_phases WHERE id = ?`, id).
		Scan(&r.state, &re, &r.fingerprint); err != nil {
		t.Fatal(err)
	}
	r.runError = re.String
	return r
}

func TestHealResolvedBlocked(t *testing.T) {
	db, taskID, _, _ := fixture(t)
	merged := seedBlocked(t, db, taskID, 3, "blocked", "merged", 2, 4)
	allTicked := seedBlocked(t, db, taskID, 4, "blocked", "none", 3, 3)
	openCrit := seedBlocked(t, db, taskID, 5, "blocked", "pr_open", 2, 3)
	inFlight := seedBlocked(t, db, taskID, 6, "blocked", "merged", 3, 3)
	noCriteria := seedBlocked(t, db, taskID, 7, "blocked", "none", 0, 0)
	notBlocked := seedBlocked(t, db, taskID, 8, "partial", "merged", 3, 3)

	n, err := HealResolvedBlocked(db, 0, func(id int64) bool { return id == inFlight })
	if err != nil {
		t.Fatalf("HealResolvedBlocked: %v", err)
	}
	if n != 2 {
		t.Errorf("healed %d rows, want 2 (merged + all ticked)", n)
	}
	for _, id := range []int64{merged, allTicked} {
		r := healRow(t, db, id)
		if r.state != "done" {
			t.Errorf("phase %d run_state = %q, want done", id, r.state)
		}
		if r.runError != "cannot open the PR · resolved after the run" {
			t.Errorf("phase %d run_error = %q, want the reason kept with the suffix", id, r.runError)
		}
		if r.fingerprint.Valid {
			t.Errorf("phase %d kept its blocked fingerprint %q", id, r.fingerprint.String)
		}
	}
	for id, want := range map[int64]string{openCrit: "blocked", inFlight: "blocked", noCriteria: "blocked", notBlocked: "partial"} {
		r := healRow(t, db, id)
		if r.state != want || r.runError != "cannot open the PR" {
			t.Errorf("phase %d = %q / %q, want %q untouched", id, r.state, r.runError, want)
		}
	}

	// Idempotent: a second pass finds nothing — the suffix is never stacked.
	if n, err := HealResolvedBlocked(db, 0, nil); err != nil || n != 1 {
		// The in-flight row is healed once its slot is gone (nil ⇒ none in flight).
		t.Errorf("second pass = %d, %v; want 1 (the formerly in-flight row)", n, err)
	}
	if n, err := HealResolvedBlocked(db, 0, nil); err != nil || n != 0 {
		t.Errorf("third pass = %d, %v; want 0", n, err)
	}
	if r := healRow(t, db, merged); r.runError != "cannot open the PR · resolved after the run" {
		t.Errorf("run_error after re-runs = %q", r.runError)
	}
}

// A NULL run_error heals to the bare suffix; taskID scopes the heal to one plan.
func TestHealResolvedBlocked_ScopeAndNullError(t *testing.T) {
	db, taskID, _, _ := fixture(t)
	mine := seedBlocked(t, db, taskID, 3, "blocked", "merged", 0, 1)
	mustExec(t, db, `UPDATE epic_phases SET run_error = NULL WHERE id = ?`, mine)
	res, err := db.Exec(`INSERT INTO tasks (project_id, title, prompt, status, created_at, source, external_id)
		VALUES (1, 'Other', 'g', 'running', '2026-07-27T00:00:00Z', 'workspace', '2026-07-27-other')`)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := res.LastInsertId()
	theirs := seedBlocked(t, db, other, 1, "blocked", "merged", 0, 1)

	if n, err := HealResolvedBlocked(db, taskID, nil); err != nil || n != 1 {
		t.Fatalf("scoped heal = %d, %v; want 1", n, err)
	}
	if r := healRow(t, db, mine); r.state != "done" || r.runError != "resolved after the run" {
		t.Errorf("mine = %+v", r)
	}
	if r := healRow(t, db, theirs); r.state != "blocked" {
		t.Errorf("another plan's phase healed by a scoped pass: %+v", r)
	}
}

// HealStale (the boot heal) runs the stale-blocked heal too, and the service's
// own run slots decide what is in flight.
func TestHealStale_HealsResolvedBlocked(t *testing.T) {
	db, taskID, _, _ := fixture(t)
	resolved := seedBlocked(t, db, taskID, 3, "blocked", "none", 2, 2)
	held := seedBlocked(t, db, taskID, 4, "blocked", "none", 2, 2)

	s := newTestService(db, &stubRunner{}, &stubWt{})
	if _, err := s.Slots.TryAcquire(runcore.SlotKey(Engine, held), "uuid-held", func() {}); err != nil {
		t.Fatalf("hold slot: %v", err)
	}
	if err := s.HealStale(); err != nil {
		t.Fatalf("HealStale: %v", err)
	}
	if r := healRow(t, db, resolved); r.state != "done" {
		t.Errorf("resolved phase = %q, want done", r.state)
	}
	if r := healRow(t, db, held); r.state != "blocked" {
		t.Errorf("phase whose run holds its slot = %q, want blocked", r.state)
	}
}
