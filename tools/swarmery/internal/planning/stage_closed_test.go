package planning

// The StageClosed seam (plan 101, phase 2): the writer whose compare-and-set
// moved a staged wizard to awaiting_review — and only that writer — reports the
// closed stage, so cmd/swarmery can start the plan critic on the first close of
// the plan stage. SC-1.

import (
	"sync"
	"testing"
)

// tClosedRecorder collects every StageClosed call.
type tClosedRecorder struct {
	mu    sync.Mutex
	calls []StageClose
}

func (r *tClosedRecorder) record(c StageClose) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}

func (r *tClosedRecorder) snapshot() []StageClose {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]StageClose(nil), r.calls...)
}

// tWizardIDOf reads the planning_sessions row id of the wizard with uuid.
func tWizardIDOf(t *testing.T, s *Service, uuid string) int64 {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(`SELECT id FROM planning_sessions WHERE session_uuid=?`, uuid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// SC-1: every stage the planner closes is reported exactly once, with the
// wizard, its project, the stage and the plan dir the close wrote.
func TestStageClosed_OneCallPerClosedStage_SC1(t *testing.T) {
	s, uuid := tProceedStaged(t)
	rec := &tClosedRecorder{}
	s.StageClosed = rec.record
	wid := tWizardIDOf(t, s, uuid)

	tCloseStage(t, s, uuid, 2, "spec")
	if _, _, err := s.ApproveStage(1); err != nil {
		t.Fatalf("ApproveStage: %v", err)
	}
	tCloseStage(t, s, uuid, 3, "plan")

	calls := rec.snapshot()
	if len(calls) != 2 {
		t.Fatalf("StageClosed calls = %d (%+v), want 2 (spec, plan)", len(calls), calls)
	}
	for i, want := range []Stage{StageSpec, StagePlan} {
		c := calls[i]
		if c.Stage != want {
			t.Errorf("call %d: Stage = %q, want %q", i, c.Stage, want)
		}
		if c.WizardID != wid {
			t.Errorf("call %d: WizardID = %d, want %d", i, c.WizardID, wid)
		}
		if c.ProjectID != 1 {
			t.Errorf("call %d: ProjectID = %d, want 1", i, c.ProjectID)
		}
		if c.PlanDir != tSavedDir {
			t.Errorf("call %d: PlanDir = %q, want %q", i, c.PlanDir, tSavedDir)
		}
	}
}

// SC-1: re-reading the transcript — the same closing reply ingested again —
// changes no row and reports nothing.
func TestStageClosed_NoneForReReadTurn_SC1(t *testing.T) {
	s, uuid := tProceedStaged(t)
	rec := &tClosedRecorder{}
	s.StageClosed = rec.record

	tCloseStage(t, s, uuid, 2, "spec")
	s.OnSessionTurns(uuid)
	s.OnSessionTurns(uuid)

	if n := len(rec.snapshot()); n != 1 {
		t.Errorf("StageClosed calls after two re-reads = %d, want 1", n)
	}
}

// SC-1: a close whose compare-and-set lost to a cancel landing between the row
// read and the write reports nothing.
func TestStageClosed_NoneWhenLostToCancel_SC1(t *testing.T) {
	s, uuid := tProceedStaged(t)
	rec := &tClosedRecorder{}
	s.StageClosed = rec.record

	insertAssistantTurn(t, s.DB, 42, 2, tStageReply("spec"))
	row, err := s.wizardByUUID(uuid)
	if err != nil || row == nil {
		t.Fatalf("wizardByUUID: row=%v err=%v", row, err)
	}
	if !s.Cancel(1) {
		t.Fatal("Cancel returned false with an open wizard")
	}
	s.onStageTurn(row)

	if n := len(rec.snapshot()); n != 0 {
		t.Errorf("StageClosed calls after a close that lost to a cancel = %d, want 0", n)
	}
	if st, _, _, _ := wizardState(t, s.DB, uuid); st != StatusCancelled {
		t.Errorf("status = %q, want cancelled", st)
	}
}

// SC-1: a nil seam does nothing — the stage still closes for review.
func TestStageClosed_NilSeamClosesTheStage_SC1(t *testing.T) {
	s, uuid := tProceedStaged(t)
	s.StageClosed = nil
	tCloseStage(t, s, uuid, 2, "spec")
	if status, stage := tStageSnap(t, s); status != tAwaitingReview || stage != "spec" {
		t.Errorf("status=%q stage=%q, want %s/spec", status, stage, tAwaitingReview)
	}
}
