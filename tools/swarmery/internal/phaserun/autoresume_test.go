package phaserun

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// resumeFixture is a plan with one open stop decision of trigger on phase 1, its
// autopilot switch set to autopilot, and an Orchestrate stub that records the
// phases it was called for and answers *refusal.
func resumeFixture(t *testing.T, autopilot bool, trigger string) (s *Service, db *sql.DB, taskID, p1 int64, calls *[]int64, refusal *error) {
	t.Helper()
	db, taskID, p1, _ = fixture(t)
	s = newTestService(db, &stubRunner{}, &stubWt{})
	if err := store.SetPlanAutopilot(db, taskID, autopilot, testEpoch); err != nil {
		t.Fatal(err)
	}
	stop := autopilotStop(t, trigger, mdfence.StopOption{ID: "move-assertions", Label: "Move the assertions"})
	if _, _, err := store.UpsertStopDecision(db, taskID, p1, "Only the operator can do this.", stop.OptionIDs, stop.GuardJSON, testEpoch); err != nil {
		t.Fatal(err)
	}
	calls, refusal = &[]int64{}, new(error)
	s.Orchestrate = func(gotTask, gotPhase int64) error {
		if gotTask != taskID {
			t.Errorf("orchestrate plan = %d, want %d", gotTask, taskID)
		}
		*calls = append(*calls, gotPhase)
		return *refusal
	}
	return s, db, taskID, p1, calls, refusal
}

func answerPass(t *testing.T, s *Service) {
	t.Helper()
	answered, err := s.AutopilotAnswerPass(time.Now())
	if err != nil {
		t.Fatalf("AutopilotAnswerPass: %v", err)
	}
	if len(answered) != 0 {
		t.Fatalf("answered = %v, want none: the choice is the orchestrator's", answered)
	}
}

func TestAutopilotResumesOrchestrator(t *testing.T) {
	t.Run("once per decision", func(t *testing.T) {
		s, _, _, p1, calls, _ := resumeFixture(t, true, mdfence.StopTriggerCriterionImpossible)
		answerPass(t, s)
		answerPass(t, s)
		if len(*calls) != 1 || (*calls)[0] != p1 {
			t.Fatalf("orchestrations = %v, want one of phase %d", *calls, p1)
		}
	})

	t.Run("a refused start is tried again", func(t *testing.T) {
		s, _, _, _, calls, refusal := resumeFixture(t, true, mdfence.StopTriggerCriterionImpossible)
		*refusal = errors.New("a run is already active for this plan")
		answerPass(t, s)
		*refusal = nil
		answerPass(t, s)
		answerPass(t, s)
		if len(*calls) != 2 {
			t.Fatalf("orchestrations = %d, want the refused one and one more", len(*calls))
		}
	})

	t.Run("operator-only stops wait", func(t *testing.T) {
		for _, trigger := range []string{mdfence.StopTriggerAccessError, mdfence.StopTriggerProtectedPath} {
			s, _, _, _, calls, _ := resumeFixture(t, true, trigger)
			answerPass(t, s)
			if len(*calls) != 0 {
				t.Errorf("%s: orchestrations = %d, want 0", trigger, len(*calls))
			}
		}
	})

	t.Run("autopilot off", func(t *testing.T) {
		s, _, _, _, calls, _ := resumeFixture(t, false, mdfence.StopTriggerCriterionImpossible)
		answerPass(t, s)
		if len(*calls) != 0 {
			t.Fatalf("orchestrations = %d, want 0", len(*calls))
		}
	})

	t.Run("budget spent", func(t *testing.T) {
		s, db, taskID, p1, calls, _ := resumeFixture(t, true, mdfence.StopTriggerCriterionImpossible)
		for range AutopilotMaxAnswersPerPhase {
			if err := store.InsertAutopilotAnswer(db, store.AutopilotAnswer{
				TaskID: taskID, PhaseID: p1, DecisionID: "D-100", Option: "other", Note: "earlier", CreatedAt: testEpoch,
			}); err != nil {
				t.Fatal(err)
			}
		}
		answerPass(t, s)
		if len(*calls) != 0 {
			t.Fatalf("orchestrations = %d, want 0", len(*calls))
		}
	})

	t.Run("a busy phase waits for its flow to end", func(t *testing.T) {
		s, _, _, p1, calls, _ := resumeFixture(t, true, mdfence.StopTriggerCriterionImpossible)
		release, err := s.Slots.TryAcquire(s.slotKey(p1), "busy", func() {})
		if err != nil {
			t.Fatal(err)
		}
		answerPass(t, s)
		if len(*calls) != 0 {
			t.Fatalf("orchestrations = %d while the phase is busy, want 0", len(*calls))
		}
		release()
		s.fireAutopilotDue(p1)
		waitFor(t, func() bool { return len(*calls) == 1 })
	})

	t.Run("a raised stop does not wait for the sweep", func(t *testing.T) {
		s, db, taskID, p1, calls, _ := resumeFixture(t, true, mdfence.StopTriggerCriterionImpossible)
		s.Go = func(fn func()) { fn() }
		s.raiseStopDecision(p1, phaseInfo{WorkspaceTaskID: taskID, DocPath: phaseDocPath(t, db, p1)},
			&mdfence.Stop{Trigger: mdfence.StopTriggerCriterionImpossible, Reason: "needs production"}, GuardResult{}, nil)
		if len(*calls) != 1 {
			t.Fatalf("orchestrations = %d, want 1 right after the stop", len(*calls))
		}
	})
}
