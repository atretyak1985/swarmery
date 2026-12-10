package phaserun

// The missing-grade sweep: a phase that asked to be verified, whose run is over
// and whose executor work is finished, never sits on "carries no verdict" because
// the settle that would have graded it died (a daemon restart mid-settle) — the
// daemon grades it itself, once per run.

import (
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"
)

// verifySweepFixture: phase p1 is a finished run that was never graded — verify
// normal, no verdict, TDD off, every criterion ticked, ended an hour ago.
func verifySweepFixture(t *testing.T) (s *Service, db *sql.DB, taskID, p1 int64, v *stubVerifier) {
	t.Helper()
	db, taskID, p1, _ = fixture(t)
	readyForReverify(t, db, p1, "start0ffee")
	ended := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	started := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	mustExec(t, db, `UPDATE epic_phases SET verify_verdict='', tdd_mode='off',
		run_started_at=?, run_ended_at=? WHERE id=?`, started, ended, p1)
	s, _, v = newReverifyService(t, db)
	return s, db, taskID, p1, v
}

func TestVerifySweep_GradesAFinishedPhaseWithNoVerdict(t *testing.T) {
	s, _, _, p1, v := verifySweepFixture(t)

	started, err := s.VerifySweep(time.Now())
	if err != nil {
		t.Fatalf("VerifySweep: %v", err)
	}
	if !slices.Equal(started, []int64{p1}) {
		t.Fatalf("started = %v, want [%d]", started, p1)
	}
	if n := len(v.calls()); n != 1 {
		t.Fatalf("VerifyPhase calls = %d, want 1", n)
	}
	if s.Slots.IsActive(s.slotKey(p1)) {
		t.Error("the run slot is still held after the sweep's grade")
	}
}

// The daemon leaves the Go seam nil (nil ⇒ a real `go`). The sweep must spawn
// through s.spawn: calling the nil field directly panics the daemon on the first
// pass that finds an ungraded phase, and launchd's restarts hit it forever.
func TestVerifySweep_NilGoSeamSpawnsARealGoroutine(t *testing.T) {
	s, _, _, p1, v := verifySweepFixture(t)
	s.Go = nil

	started, err := s.VerifySweep(time.Now())
	if err != nil {
		t.Fatalf("VerifySweep: %v", err)
	}
	if !slices.Equal(started, []int64{p1}) {
		t.Fatalf("started = %v, want [%d]", started, p1)
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(v.calls()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the grade spawned on a real goroutine never reached the verifier")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestVerifySweep_LeavesAlone(t *testing.T) {
	cases := []struct {
		name string
		set  func(t *testing.T, db *sql.DB, taskID, p1 int64)
	}{
		{"verify off", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET verify_mode='off' WHERE id=?`, p1)
		}},
		{"verdict present", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET verify_verdict='inconclusive' WHERE id=?`, p1)
		}},
		{"verify accepted", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET verify_accepted_at='2026-12-10T00:00:00Z' WHERE id=?`, p1)
		}},
		{"run not done", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET run_state='blocked' WHERE id=?`, p1)
		}},
		{"no run branch", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET run_branch='' WHERE id=?`, p1)
		}},
		// One attempt per run: a grade that ran (and errored, or is running) since
		// the run started is not repeated by the sweep — that is the operator's call.
		{"already graded once since the run started", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `INSERT INTO verification_runs (target_key, status, started_at)
				VALUES ('phase:'||?, 'error', ?)`, p1, time.Now().UTC().Format(time.RFC3339))
		}},
		// TDD first: the settle grades only after the test-first check let it, so the
		// sweep waits for a pass (the TDD sweep runs a missing check itself).
		{"tdd on without a verdict", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET tdd_mode='on', tdd_verdict='' WHERE id=?`, p1)
		}},
		{"tdd on and failed", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET tdd_mode='on', tdd_verdict='fail' WHERE id=?`, p1)
		}},
		// A forgotten old phase is not graded on the daemon's dime.
		{"run ended long ago", func(t *testing.T, db *sql.DB, _, p1 int64) {
			mustExec(t, db, `UPDATE epic_phases SET run_ended_at=? WHERE id=?`,
				time.Now().Add(-VerifySweepMaxAge-time.Hour).UTC().Format(time.RFC3339), p1)
		}},
		{"open decision", func(t *testing.T, db *sql.DB, taskID, p1 int64) {
			mustExec(t, db, `INSERT INTO phase_decisions (workspace_task_id, decision_id, seq, source, question, status, phase_id, created_at)
				VALUES (?, 'D-1', 1, 'stop', 'which way?', 'undecided', ?, '2026-12-10T00:00:00Z')`, taskID, p1)
		}},
		{"executable criterion open in the doc", func(t *testing.T, db *sql.DB, _, p1 int64) {
			doc := phaseDocPath(t, db, p1)
			mustWriteDoc(t, doc, strings.Replace(readFileT(t, doc), "- [x] ", "- [ ] ", 1))
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, db, taskID, p1, v := verifySweepFixture(t)
			c.set(t, db, taskID, p1)
			started, err := s.VerifySweep(time.Now())
			if err != nil {
				t.Fatalf("VerifySweep: %v", err)
			}
			if len(started) != 0 || len(v.calls()) != 0 {
				t.Fatalf("started %v (grades %d), want nothing", started, len(v.calls()))
			}
		})
	}
}

// TDD on with a pass is graded: the check let the settle through.
func TestVerifySweep_GradesAfterATDDPass(t *testing.T) {
	s, db, _, p1, v := verifySweepFixture(t)
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode='on', tdd_verdict='pass' WHERE id=?`, p1)
	if started, err := s.VerifySweep(time.Now()); err != nil || len(started) != 1 {
		t.Fatalf("VerifySweep = %v, %v; want one grade", started, err)
	}
	if n := len(v.calls()); n != 1 {
		t.Fatalf("VerifyPhase calls = %d, want 1", n)
	}
}
