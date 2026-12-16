package api

// HTTP surface of the staged wizard (SWARMERY_PLANNING_STAGES=on):
//
//	POST /api/projects/{id}/planning/stage/approve          → next stage
//	POST /api/projects/{id}/planning/stage/return {remark}  → same stage again
//
// Every test name carries "Planning" so the phase's `-run 'Planning'` gate
// selects it.

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
)

const (
	tStagesSettingAPI  = "SWARMERY_PLANNING_STAGES"
	tAwaitingReviewAPI = "awaiting_review"
	tSavedDirAPI       = "/ws/acme/workspace/working/2026/08/09/dark-mode/plan"
)

// tPlanningStageOf reads status + stage off GET /api/projects/1/planning.
func tPlanningStageOf(t *testing.T, base string) (status, stage string) {
	t.Helper()
	resp, err := http.Get(base + "/api/projects/1/planning")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET planning = %d, want 200", resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	status, _ = m["status"].(string)
	stage, _ = m["stage"].(string)
	return status, stage
}

// tPlanningToReview drives a seeded interview through PROCEED and the spec
// stage's reply, leaving the wizard in awaiting_review on stage spec.
func tPlanningToReview(t *testing.T, base string, svc *planning.Service, uuid string, sid int64) {
	t.Helper()
	db := svc.DB
	seedWizard(t, db, uuid, planning.StatusAwaiting, true)
	seedPlannerSession(t, db, sid, uuid)

	resp := postPlanningJSON(t, base+"/api/projects/1/planning/proceed", nil)
	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Fatalf("proceed = %d, want 202; body: %s", resp.StatusCode, body)
	}
	resp.Body.Close()
	waitResumeSettled(t, uuid)

	if _, err := db.Exec(
		`INSERT INTO turns(session_id, seq, role, started_at, text)
		 VALUES(?, 1, 'assistant', '2026-01-01T00:00:01Z', ?)`,
		sid, "Spec written.\nPLAN SAVED: "+tSavedDirAPI+"\n"); err != nil {
		t.Fatal(err)
	}
	svc.OnSessionTurns(uuid)

	if s := wizardStatusInDB(t, db, uuid); s != tAwaitingReviewAPI {
		t.Fatalf("wizard status = %q, want %s after the spec stage's reply", s, tAwaitingReviewAPI)
	}
}

// SC-1: approve outside awaiting_review → 409, nothing moves.
func TestPlanningStageApprove_409OutsideAwaitingReview(t *testing.T) {
	t.Setenv(tStagesSettingAPI, "on")
	for _, status := range []string{planning.StatusAwaiting, planning.StatusGenerating, planning.StatusProceeding} {
		t.Run(status, func(t *testing.T) {
			srv, db, _ := serverWithPlanning(t, &planStubRunner{})
			uuid := "uuid-approve-409-" + status
			seedWizard(t, db, uuid, status, true)
			seedPlannerSession(t, db, 101, uuid)

			resp := postPlanningJSON(t, srv.URL+"/api/projects/1/planning/stage/approve", nil)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusConflict {
				t.Errorf("approve while %s = %d, want 409", status, resp.StatusCode)
			}
			if s := wizardStatusInDB(t, db, uuid); s != status {
				t.Errorf("status after a refused approve = %q, want %q", s, status)
			}
		})
	}
}

// SC-1: approve in awaiting_review → 202 and the NEXT stage starts.
func TestPlanningStageApprove_202StartsNextStage(t *testing.T) {
	t.Setenv(tStagesSettingAPI, "on")
	t.Setenv("SWARMERY_CLAUDE_BIN", "/usr/bin/true")
	srv, _, svc := serverWithPlanning(t, &planStubRunner{})
	tPlanningToReview(t, srv.URL, svc, "uuid-approve", 102)

	resp := postPlanningJSON(t, srv.URL+"/api/projects/1/planning/stage/approve", nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("approve = %d, want 202; body: %s", resp.StatusCode, body)
	}
	var out map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["status"] != planning.StatusProceeding {
		t.Errorf("body status = %q, want proceeding", out["status"])
	}
	waitResumeSettled(t, "uuid-approve")

	status, stage := tPlanningStageOf(t, srv.URL)
	if status != planning.StatusProceeding || stage != "plan" {
		t.Errorf("after approve: status=%q stage=%q, want proceeding/plan", status, stage)
	}
}

// SC-2: return with an empty remark → 400, the stage keeps waiting.
func TestPlanningStageReturn_400EmptyRemark(t *testing.T) {
	t.Setenv(tStagesSettingAPI, "on")
	t.Setenv("SWARMERY_CLAUDE_BIN", "/usr/bin/true")
	srv, db, svc := serverWithPlanning(t, &planStubRunner{})
	tPlanningToReview(t, srv.URL, svc, "uuid-return-400", 103)

	for _, body := range []any{
		map[string]string{"remark": ""},
		map[string]string{"remark": "   "},
		map[string]string{},
	} {
		resp := postPlanningJSON(t, srv.URL+"/api/projects/1/planning/stage/return", body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("return with body %v = %d, want 400", body, resp.StatusCode)
		}
	}
	if s := wizardStatusInDB(t, db, "uuid-return-400"); s != tAwaitingReviewAPI {
		t.Errorf("status after refused returns = %q, want %s", s, tAwaitingReviewAPI)
	}
	if resumeInFlight("uuid-return-400") {
		t.Error("a resume was spawned for a refused return")
	}
}

// SC-2: return with a remark → 202, status proceeding on THE SAME stage.
func TestPlanningStageReturn_202SameStage(t *testing.T) {
	t.Setenv(tStagesSettingAPI, "on")
	t.Setenv("SWARMERY_CLAUDE_BIN", "/usr/bin/true")
	srv, _, svc := serverWithPlanning(t, &planStubRunner{})
	tPlanningToReview(t, srv.URL, svc, "uuid-return", 104)

	resp := postPlanningJSON(t, srv.URL+"/api/projects/1/planning/stage/return",
		map[string]string{"remark": "name the error budget in the success criteria"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("return = %d, want 202; body: %s", resp.StatusCode, body)
	}
	var out map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["status"] != planning.StatusProceeding {
		t.Errorf("body status = %q, want proceeding", out["status"])
	}
	waitResumeSettled(t, "uuid-return")

	status, stage := tPlanningStageOf(t, srv.URL)
	if status != planning.StatusProceeding || stage != "spec" {
		t.Errorf("after return: status=%q stage=%q, want proceeding/spec (the same stage)", status, stage)
	}
}

// SC-2: return outside awaiting_review → 409.
func TestPlanningStageReturn_409OutsideAwaitingReview(t *testing.T) {
	t.Setenv(tStagesSettingAPI, "on")
	srv, db, _ := serverWithPlanning(t, &planStubRunner{})
	seedWizard(t, db, "uuid-return-409", planning.StatusAwaiting, true)
	seedPlannerSession(t, db, 105, "uuid-return-409")

	resp := postPlanningJSON(t, srv.URL+"/api/projects/1/planning/stage/return",
		map[string]string{"remark": "redo it"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("return while awaiting_answer = %d, want 409", resp.StatusCode)
	}
	if s := wizardStatusInDB(t, db, "uuid-return-409"); s != planning.StatusAwaiting {
		t.Errorf("status after a refused return = %q, want awaiting_answer", s)
	}
}
