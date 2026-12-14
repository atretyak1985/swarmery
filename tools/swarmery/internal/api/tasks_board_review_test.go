package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// Phase 13 review round 2 (R2-1): scanBoardTask reads t.verify_detail straight
// off the row into boardTaskDTO.VerifyDetail, which GET /api/board/tasks (and
// the web board card / RunLog) renders verbatim. A FAIL stamped with
// verify.EncodeFailDetail's structured suffix must not leak its marker/\x1f
// bytes through that path.
func TestListBoardTasks_FailDetail_HidesStructuredSuffix(t *testing.T) {
	srv, db := testServerWithDB(t)

	resp := postBoard(t, srv.URL, `{"projectId":1,"title":"t","prompt":"p"}`)
	var created boardTaskDTO
	json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()

	stored := verify.EncodeFailDetail("go test ./internal/plan/... failed",
		verify.FailDetail{Command: "go test ./internal/plan/...", ExitCode: 1, OutputTail: "no such package"})
	if _, err := db.Exec(`UPDATE tasks SET verify_verdict='fail', verify_detail=? WHERE id=?`,
		stored, created.ID); err != nil {
		t.Fatal(err)
	}

	var tasks []boardTaskDTO
	getJSON(t, srv.URL+"/api/board/tasks", &tasks)
	var got *boardTaskDTO
	for i := range tasks {
		if tasks[i].ID == created.ID {
			got = &tasks[i]
		}
	}
	if got == nil || got.VerifyDetail == nil {
		t.Fatal("expected the task back with a non-nil verifyDetail")
	}
	if strings.Contains(*got.VerifyDetail, "VERIFY_FAIL_DETAIL") || strings.ContainsRune(*got.VerifyDetail, '\x1f') {
		t.Fatalf("verifyDetail leaks the encoded suffix: %q", *got.VerifyDetail)
	}
	if *got.VerifyDetail != "go test ./internal/plan/... failed" {
		t.Errorf("verifyDetail = %q, want the plain reasons", *got.VerifyDetail)
	}
}
