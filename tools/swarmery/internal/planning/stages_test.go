package planning

// Staged wizard (SWARMERY_PLANNING_STAGES=on): after the interview the wizard
// stops three times — after the spec, after the technical plan and after the
// phase breakdown — in status awaiting_review, and only the operator's
// approve starts the next stage; a return with a remark re-runs the same one.
//
// Names here carry a t-prefix on purpose: they share the package namespace with
// the implementation and must never collide with it.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// tStagesSetting is the settings key that switches staged planning on.
const tStagesSetting = "SWARMERY_PLANNING_STAGES"

// tAwaitingReview is the wizard status of a stage waiting for the operator.
const tAwaitingReview = "awaiting_review"

// tSavedDir is a scanner-visible plan dir (passes validPlanDir).
const tSavedDir = "/ws/acme/workspace/working/2026/08/09/dark-mode/plan"

// tStagesOn switches staged planning on for one test.
func tStagesOn(t *testing.T) {
	t.Helper()
	t.Setenv(tStagesSetting, "on")
}

// tStagesUnset removes the setting for one test (restored on cleanup).
func tStagesUnset(t *testing.T) {
	t.Helper()
	t.Setenv(tStagesSetting, "")
	os.Unsetenv(tStagesSetting)
}

// tStageReply is a planner reply closing one stage: distinct prose per stage
// plus the completion sentinel.
func tStageReply(stage string) string {
	return "Stage " + stage + " written — ready for your review.\nPLAN SAVED: " + tSavedDir + "\n"
}

// tStageSnap reads the wizard's status and stage through the public status DTO
// (the JSON the dashboard receives), so the test does not depend on a Go field
// name — only on the wire contract.
func tStageSnap(t *testing.T, s *Service) (status, stage string) {
	t.Helper()
	st, err := s.WizardSnapshot(1)
	if err != nil {
		t.Fatalf("WizardSnapshot: %v", err)
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	status, _ = m["status"].(string)
	stage, _ = m["stage"].(string)
	return status, stage
}

// tProceedStaged drives an answered wizard through Proceed with stages on and
// returns the service + uuid; the wizard is then proceeding on stage spec.
func tProceedStaged(t *testing.T) (*Service, string) {
	t.Helper()
	tStagesOn(t)
	db := testDB(t)
	s, uuid := answeredFixture(t, db)
	if _, _, err := s.Proceed(1); err != nil {
		t.Fatalf("Proceed: %v", err)
	}
	return s, uuid
}

// tCloseStage lands the planner's reply for a stage and ingests it.
func tCloseStage(t *testing.T, s *Service, uuid string, seq int, stage string) {
	t.Helper()
	insertAssistantTurn(t, s.DB, 42, seq, tStageReply(stage))
	s.OnSessionTurns(uuid)
}

// SC-1: Proceed with stages on starts the first stage, spec.
func TestStages_ProceedStartsSpecStage(t *testing.T) {
	s, _ := tProceedStaged(t)
	status, stage := tStageSnap(t, s)
	if status != StatusProceeding {
		t.Errorf("status after Proceed = %q, want proceeding", status)
	}
	if stage != "spec" {
		t.Errorf("stage after Proceed = %q, want spec", stage)
	}
}

// SC-1: the full walk — spec → plan → phases → done, with awaiting_review
// between the stages and each next stage started only by ApproveStage.
func TestStages_SpecPlanPhasesDoneWithReviewBetween(t *testing.T) {
	s, uuid := tProceedStaged(t)

	stages := []string{"spec", "plan", "phases"}
	seq := 2
	for i, stage := range stages {
		tCloseStage(t, s, uuid, seq, stage)
		seq++

		status, got := tStageSnap(t, s)
		if status != tAwaitingReview {
			t.Fatalf("stage %s closed: status = %q, want %s", stage, status, tAwaitingReview)
		}
		if got != stage {
			t.Fatalf("stage %s closed: stage = %q, want %q", stage, got, stage)
		}

		text, gotUUID, err := s.ApproveStage(1)
		if err != nil {
			t.Fatalf("ApproveStage on %s: %v", stage, err)
		}
		if gotUUID != uuid {
			t.Errorf("ApproveStage on %s: uuid = %q, want %q", stage, gotUUID, uuid)
		}

		status, got = tStageSnap(t, s)
		if i < len(stages)-1 {
			next := stages[i+1]
			if status != StatusProceeding {
				t.Fatalf("approved %s: status = %q, want proceeding", stage, status)
			}
			if got != next {
				t.Fatalf("approved %s: stage = %q, want %q", stage, got, next)
			}
			if strings.TrimSpace(text) == "" {
				t.Errorf("approved %s: resume text is empty — stage %s has nothing to start with", stage, next)
			}
			continue
		}
		if status != StatusDone {
			t.Fatalf("approved the last stage (phases): status = %q, want done", status)
		}
	}

	_, _, _, planDir := wizardState(t, s.DB, uuid)
	if planDir.String != tSavedDir {
		t.Errorf("plan_dir = %q, want %q", planDir.String, tSavedDir)
	}
}

// SC-1: a closed stage WAITS — re-ingesting the same reply neither advances the
// stage nor finishes the wizard, and (loop guard) does not notify.
func TestStages_ClosedStageWaitsForApprove(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")

	var notified int
	s.Notify = func(int64) { notified++ }
	s.OnSessionTurns(uuid)
	s.OnSessionTurns(uuid)

	status, stage := tStageSnap(t, s)
	if status != tAwaitingReview || stage != "spec" {
		t.Errorf("after re-ingest: status=%q stage=%q, want %s/spec", status, stage, tAwaitingReview)
	}
	if notified != 0 {
		t.Errorf("Notify fired %d times on a no-change re-ingest, want 0", notified)
	}
}

// SC-1: after an approve the previous stage's reply is still the newest
// transcript turn — re-ingesting it must not close the stage that just started
// (only that stage's own reply may).
func TestStages_StaleReplyDoesNotCloseNextStage(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")
	if _, _, err := s.ApproveStage(1); err != nil {
		t.Fatalf("ApproveStage: %v", err)
	}

	s.OnSessionTurns(uuid) // the spec reply again, e.g. via the notify → bus edge

	status, stage := tStageSnap(t, s)
	if status != StatusProceeding || stage != "plan" {
		t.Errorf("after a stale re-ingest: status=%q stage=%q, want proceeding/plan", status, stage)
	}
}

// SC-1: approve is refused while a stage is still being written.
func TestStages_ApproveRefusedWhileProceeding(t *testing.T) {
	s, _ := tProceedStaged(t)
	if _, _, err := s.ApproveStage(1); err == nil {
		t.Fatal("ApproveStage while proceeding: err = nil, want a refusal")
	}
	status, stage := tStageSnap(t, s)
	if status != StatusProceeding || stage != "spec" {
		t.Errorf("after a refused approve: status=%q stage=%q, want proceeding/spec", status, stage)
	}
}

// SC-1: approve is refused during the interview (awaiting_answer is not
// awaiting_review).
func TestStages_ApproveRefusedDuringInterview(t *testing.T) {
	tStagesOn(t)
	db := testDB(t)
	s, uuid := answeredFixture(t, db)
	if _, _, err := s.ApproveStage(1); err == nil {
		t.Fatal("ApproveStage while awaiting_answer: err = nil, want a refusal")
	}
	if status, _, _, _ := wizardState(t, db, uuid); status != StatusAwaiting {
		t.Errorf("status after a refused approve = %q, want awaiting_answer", status)
	}
}

// SC-2: returning a stage with a remark re-runs THE SAME stage.
func TestStages_ReturnRestartsSameStage(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")
	if _, _, err := s.ApproveStage(1); err != nil {
		t.Fatalf("ApproveStage: %v", err)
	}
	tCloseStage(t, s, uuid, 3, "plan")

	_, gotUUID, err := s.ReturnStage(1, "split the storage work into its own phase")
	if err != nil {
		t.Fatalf("ReturnStage: %v", err)
	}
	if gotUUID != uuid {
		t.Errorf("ReturnStage uuid = %q, want %q", gotUUID, uuid)
	}
	status, stage := tStageSnap(t, s)
	if status != StatusProceeding {
		t.Errorf("status after return = %q, want proceeding", status)
	}
	if stage != "plan" {
		t.Errorf("stage after return = %q, want plan (the same stage)", stage)
	}
}

// SC-2: the message that re-runs a returned stage carries the operator's remark
// verbatim and names the stage it is confined to.
func TestStages_ReturnMessageCarriesRemarkAndStage(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")

	const remark = "the success criteria must name the error budget"
	text, _, err := s.ReturnStage(1, remark)
	if err != nil {
		t.Fatalf("ReturnStage: %v", err)
	}
	if !strings.Contains(text, remark) {
		t.Errorf("return message lacks the remark verbatim:\n%s", text)
	}
	if !strings.Contains(text, "spec") {
		t.Errorf("return message does not name the returned stage (spec):\n%s", text)
	}
}

// SC-2: a return with a blank remark is refused and leaves the stage waiting.
func TestStages_ReturnRefusesBlankRemark(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")

	if _, _, err := s.ReturnStage(1, "   "); err == nil {
		t.Fatal("ReturnStage with a blank remark: err = nil, want a refusal")
	}
	status, stage := tStageSnap(t, s)
	if status != tAwaitingReview || stage != "spec" {
		t.Errorf("after a refused return: status=%q stage=%q, want %s/spec", status, stage, tAwaitingReview)
	}
}

// SC-2: a return is refused outside awaiting_review.
func TestStages_ReturnRefusedWhileProceeding(t *testing.T) {
	s, _ := tProceedStaged(t)
	if _, _, err := s.ReturnStage(1, "redo it"); err == nil {
		t.Fatal("ReturnStage while proceeding: err = nil, want a refusal")
	}
	if status, _ := tStageSnap(t, s); status != StatusProceeding {
		t.Errorf("status after a refused return = %q, want proceeding", status)
	}
}

// SC-2: after a return, the stage's new reply closes it again for review (the
// re-run reply is not mistaken for the next stage).
func TestStages_ReturnedStageReopensForReview(t *testing.T) {
	s, uuid := tProceedStaged(t)
	tCloseStage(t, s, uuid, 2, "spec")
	if _, _, err := s.ReturnStage(1, "tighten the scope"); err != nil {
		t.Fatalf("ReturnStage: %v", err)
	}
	insertAssistantTurn(t, s.DB, 42, 3, "Spec rewritten per your remark.\nPLAN SAVED: "+tSavedDir+"\n")
	s.OnSessionTurns(uuid)

	status, stage := tStageSnap(t, s)
	if status != tAwaitingReview || stage != "spec" {
		t.Errorf("after the re-run reply: status=%q stage=%q, want %s/spec", status, stage, tAwaitingReview)
	}
}
