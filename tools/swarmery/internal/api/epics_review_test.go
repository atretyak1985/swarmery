package api

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// Phase 13 review round 2 (R2-1): EncodeFailDetail's structured suffix
// (marker + \x1f field separators) is written to the shared verify_detail
// column so it survives a single TEXT column without a migration, but
// phasestate.Derive is not the only reader of that column — GET /api/epics
// returns epicPhaseDTO.VerifyDetail straight from the row. Before the fix,
// that leaked the raw marker/\x1f bytes into the API response (and from
// there into the board card and landing UI).
func TestListEpics_FailDetail_HidesStructuredSuffixFromVerifyDetail(t *testing.T) {
	srv, db, taskID, _ := epicFixture(t)

	stored := verify.EncodeFailDetail("go test ./internal/plan/... failed",
		verify.FailDetail{Command: "go test ./internal/plan/...", ExitCode: 1, OutputTail: "no such package"})

	if _, err := db.Exec(`UPDATE epic_phases SET verify_mode='normal', verify_verdict='fail',
		verify_detail=? WHERE seq=1 AND workspace_task_id=?`, stored, taskID); err != nil {
		t.Fatal(err)
	}

	var epics []epicDTO
	getJSON(t, srv.URL+"/api/epics", &epics)
	if len(epics) != 1 {
		t.Fatalf("epics = %d, want 1", len(epics))
	}
	var detail *string
	for _, p := range epics[0].Phases {
		if p.Seq == 1 {
			detail = p.VerifyDetail
		}
	}
	if detail == nil {
		t.Fatal("phase 1 verifyDetail is nil, want the plain reasons text")
	}
	if strings.Contains(*detail, "VERIFY_FAIL_DETAIL") || strings.ContainsRune(*detail, '\x1f') {
		t.Fatalf("verifyDetail leaks the encoded suffix: %q", *detail)
	}
	if *detail != "go test ./internal/plan/... failed" {
		t.Errorf("verifyDetail = %q, want the plain reasons", *detail)
	}
}
