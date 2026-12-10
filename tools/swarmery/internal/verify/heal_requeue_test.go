package verify

import (
	"fmt"
	"testing"
)

// TestHealStale_ReturnsHealedPhaseTargets: the boot heal still finishes every
// stale run as error / "interrupted by daemon restart", and now hands the caller
// the healed phase targets so the daemon can re-queue each one once. A board
// card's run is healed exactly as before but is not a phase target.
func TestHealStale_ReturnsHealedPhaseTargets(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{}, stubTrees{hash: "h"})
	s.FindRun = func(string) (int, bool) { return 0, false }
	phaseID, _ := insertPhase(t, db, "normal")
	taskID := insertTask(t, db, taskOpts{})

	res, err := db.Exec(`INSERT INTO verification_runs(target_key, status, started_at) VALUES(?, 'running', ?)`,
		PhaseKey(phaseID), s.ts())
	if err != nil {
		t.Fatal(err)
	}
	phaseRun, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO verification_runs(target_key, task_id, status, started_at)
		VALUES('task:'||?, ?, 'running', ?)`, taskID, taskID, s.ts()); err != nil {
		t.Fatal(err)
	}

	healed, err := s.HealStale()
	if err != nil {
		t.Fatalf("HealStale: %v", err)
	}
	if len(healed) != 1 {
		t.Fatalf("healed = %+v, want exactly the one phase target", healed)
	}
	h := healed[0]
	if h.RunID != phaseRun || h.Key != PhaseKey(phaseID) || !h.Requeued {
		t.Errorf("healed = %+v, want run %d key %s Requeued=true", h, phaseRun, PhaseKey(phaseID))
	}
	if id, ok := h.PhaseID(); !ok || id != phaseID {
		t.Errorf("PhaseID() = (%d, %v), want (%d, true)", id, ok, phaseID)
	}

	var status, detail string
	if err := db.QueryRow(`SELECT status, COALESCE(detail,'') FROM verification_runs WHERE id=?`, phaseRun).
		Scan(&status, &detail); err != nil {
		t.Fatal(err)
	}
	if status != "error" || detail != "interrupted by daemon restart" {
		t.Errorf("healed run = (%q, %q), want (error, interrupted by daemon restart)", status, detail)
	}
	if v, _ := phaseVerdict(t, db, phaseID); v != string(VerdictInconclusive) {
		t.Errorf("phase verdict = %q, want inconclusive", v)
	}
}

// TestHealStale_RequeuedRunIsNotRequeuedAgain: a run that was itself a re-queue
// (inputs_json carries requeuedFrom) is healed but reported Requeued=false — the
// single-requeue rule that bounds a crash loop.
func TestHealStale_RequeuedRunIsNotRequeuedAgain(t *testing.T) {
	db := testDB(t)
	s := newTestService(t, db, &stubRunner{}, stubTrees{hash: "h"})
	s.FindRun = func(string) (int, bool) { return 0, false }
	phaseID, _ := insertPhase(t, db, "normal")

	if _, err := db.Exec(`INSERT INTO verification_runs(target_key, status, started_at, inputs_json)
		VALUES(?, 'running', ?, ?)`, PhaseKey(phaseID), s.ts(),
		fmt.Sprintf(`{"v":1,"grader":"verify","requeuedFrom":%d}`, 41)); err != nil {
		t.Fatal(err)
	}

	healed, err := s.HealStale()
	if err != nil {
		t.Fatalf("HealStale: %v", err)
	}
	if len(healed) != 1 || healed[0].Requeued {
		t.Fatalf("healed = %+v, want one target with Requeued=false", healed)
	}
	if v, _ := phaseVerdict(t, db, phaseID); v != string(VerdictInconclusive) {
		t.Errorf("phase verdict = %q, want the inconclusive stamp kept", v)
	}
}
