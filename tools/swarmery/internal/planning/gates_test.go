package planning

// The stage gates are behind SWARMERY_PLANNING_STAGES (default off). With the
// setting off — unset or explicitly "off" — the wizard keeps its one-shot path
// byte-for-byte: Proceed → "PLAN SAVED:" → done, never awaiting_review.

import "testing"

// SC-1 (gate): with stages off, PLAN SAVED ends the wizard in done and it never
// stops in awaiting_review; there is no stage to approve.
func TestStagesOff_PlanSavedGoesStraightToDone(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(t *testing.T)
	}{
		{"unset", tStagesUnset},
		{"off", func(t *testing.T) { t.Setenv(tStagesSetting, "off") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.set(t)
			db := testDB(t)
			s, uuid := answeredFixture(t, db)
			if _, _, err := s.Proceed(1); err != nil {
				t.Fatalf("Proceed: %v", err)
			}
			if status, stage := tStageSnap(t, s); status != StatusProceeding || stage != "" {
				t.Errorf("after Proceed: status=%q stage=%q, want proceeding and no stage", status, stage)
			}

			insertAssistantTurn(t, db, 42, 2, "Plan written.\nPLAN SAVED: "+tSavedDir+"\n")
			s.OnSessionTurns(uuid)

			status, _, _, planDir := wizardState(t, db, uuid)
			if status == tAwaitingReview {
				t.Fatalf("status = %s with stages off, want done", tAwaitingReview)
			}
			if status != StatusDone {
				t.Fatalf("status = %q, want done", status)
			}
			if planDir.String != tSavedDir {
				t.Errorf("plan_dir = %q, want %q", planDir.String, tSavedDir)
			}
			if _, _, err := s.ApproveStage(1); err == nil {
				t.Error("ApproveStage on a done wizard: err = nil, want a refusal")
			}
		})
	}
}
