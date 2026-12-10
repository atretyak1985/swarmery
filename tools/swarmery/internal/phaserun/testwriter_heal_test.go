package phaserun

import "testing"

// A daemon restart during the test-writer stage leaves the run row `running`
// with no executor to adopt; HealStale fails the run, and the stage's record must
// follow it instead of reading `running` for ever.
func TestHealStale_FailsAnOrphanedTestWriterStage(t *testing.T) {
	db, _, p1, p2 := fixture(t)
	mustExec(t, db, `UPDATE epic_phases SET run_state='running', run_session_uuid='gone-1',
		testwriter_state='running', testwriter_session_uuid='tw-1' WHERE id=?`, p1)
	mustExec(t, db, `UPDATE epic_phases SET testwriter_state='done', testwriter_commit='abc' WHERE id=?`, p2)

	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.FindRun = func(string) (int, bool) { return 0, false }
	if err := s.HealStale(); err != nil {
		t.Fatalf("HealStale: %v", err)
	}

	var state, reason string
	if err := db.QueryRow(`SELECT testwriter_state, testwriter_reason FROM epic_phases WHERE id=?`, p1).Scan(&state, &reason); err != nil {
		t.Fatal(err)
	}
	if state != TestWriterFailed || reason == "" {
		t.Errorf("orphaned stage = (%q, %q), want failed with a reason", state, reason)
	}
	if err := db.QueryRow(`SELECT testwriter_state FROM epic_phases WHERE id=?`, p2).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != TestWriterDone {
		t.Errorf("a finished stage was rewritten to %q", state)
	}
}
