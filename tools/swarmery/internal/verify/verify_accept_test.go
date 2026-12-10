package verify

import (
	"database/sql"
	"testing"
)

// acceptPhase stamps an operator acceptance of an inconclusive verdict, the way
// POST …/verify/accept writes it.
func acceptPhase(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	if _, err := db.Exec(`UPDATE epic_phases
		SET verify_verdict='inconclusive', verify_accepted_at='2026-12-10T00:00:00Z',
		    verify_accept_reason='verifier timed out on a merged branch'
		WHERE id=?`, id); err != nil {
		t.Fatalf("accept phase %d: %v", id, err)
	}
}

// acceptance reads the two acceptance columns; ok is true when either is set.
func acceptance(t *testing.T, db *sql.DB, id int64) (at, reason sql.NullString) {
	t.Helper()
	if err := db.QueryRow(`SELECT verify_accepted_at, verify_accept_reason FROM epic_phases WHERE id=?`, id).
		Scan(&at, &reason); err != nil {
		t.Fatal(err)
	}
	return at, reason
}

// TestPhaseStampClearsVerifyAcceptance — an acceptance answers one verdict. Any
// later stamp (a re-verification, the reaper, the restart heal) is a new verdict
// the acceptance never saw, so it clears both columns.
func TestPhaseStampClearsVerifyAcceptance(t *testing.T) {
	stamps := []struct {
		name  string
		stamp func(t *testing.T, db *sql.DB, epic, id int64)
	}{
		{"VerifyPhase stamp", func(t *testing.T, db *sql.DB, epic, id int64) {
			if _, err := stampPhaseVerdict(db, id, epic, "swarm/phase-1", VerdictFail, "still failing"); err != nil {
				t.Fatal(err)
			}
		}},
		{"VerifyPhase stamp, inconclusive again", func(t *testing.T, db *sql.DB, epic, id int64) {
			if _, err := stampPhaseVerdict(db, id, epic, "swarm/phase-1", VerdictInconclusive, "timed out"); err != nil {
				t.Fatal(err)
			}
		}},
		{"stampByKey (reaper)", func(t *testing.T, db *sql.DB, _, id int64) {
			(&Service{DB: db}).stampByKey(PhaseKey(id), VerdictInconclusive, "reaped", false)
		}},
	}
	for _, c := range stamps {
		t.Run(c.name, func(t *testing.T) {
			db := testDB(t)
			epic := insertEpic(t, db, "W-a")
			id := insertBranchPhase(t, db, epic, 1, "/plan/phase-1.md", "swarm/phase-1")
			acceptPhase(t, db, id)

			c.stamp(t, db, epic, id)

			if at, reason := acceptance(t, db, id); at.Valid || reason.Valid {
				t.Errorf("acceptance = (%v, %v), want both NULL after a new stamp", at, reason)
			}
		})
	}
}

// TestPhaseStampFollowingTheBranchClearsVerifyAcceptance — the re-routed stamp (the
// row was re-keyed while grading ran) clears the successor's acceptance too.
func TestPhaseStampFollowingTheBranchClearsVerifyAcceptance(t *testing.T) {
	const branch = "swarm/phase-31"
	db := testDB(t)
	epic := insertEpic(t, db, "W-a")
	old := insertBranchPhase(t, db, epic, 1, "/working/phase-1.md", branch)
	successor := rekeyPhase(t, db, old, "/archive/phase-1.md")
	acceptPhase(t, db, successor)

	got, err := stampPhaseVerdict(db, old, epic, branch, VerdictPass, "graded")
	if err != nil {
		t.Fatal(err)
	}
	if got != successor {
		t.Fatalf("stamped id = %d, want the successor %d", got, successor)
	}
	if at, reason := acceptance(t, db, successor); at.Valid || reason.Valid {
		t.Errorf("successor acceptance = (%v, %v), want both NULL", at, reason)
	}
}
