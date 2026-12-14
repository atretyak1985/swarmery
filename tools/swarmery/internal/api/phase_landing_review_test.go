package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// Phase 13 review round 2 (R2-1): loadLandingTarget reads e.verify_detail
// straight off the row into phaseReviewDTO.VerifyDetail (GET
// …/phases/{id}/review), which the web Review tab renders verbatim. A FAIL
// stamped with verify.EncodeFailDetail's structured suffix must not leak its
// marker/\x1f bytes through that path either.
func TestPhaseReview_FailDetail_HidesStructuredSuffix(t *testing.T) {
	f := newPhaseLandingFixture(t, "done")
	useFakePhaseLand(t, phaseLandOK())

	stored := verify.EncodeFailDetail("go test ./internal/plan/... failed",
		verify.FailDetail{Command: "go test ./internal/plan/...", ExitCode: 1, OutputTail: "no such package"})
	if _, err := f.db.Exec(`UPDATE epic_phases SET verify_verdict='fail', verify_detail=? WHERE id=?`,
		stored, f.phaseID); err != nil {
		t.Fatal(err)
	}

	resp, body := f.review(t)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %v)", resp.StatusCode, body)
	}
	detail, _ := body["verifyDetail"].(string)
	if strings.Contains(detail, "VERIFY_FAIL_DETAIL") || strings.ContainsRune(detail, '\x1f') {
		t.Fatalf("verifyDetail leaks the encoded suffix: %q", detail)
	}
	if detail != "go test ./internal/plan/... failed" {
		t.Errorf("verifyDetail = %q, want the plain reasons", detail)
	}
}
