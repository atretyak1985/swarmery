package api

import (
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// Phase 13 review round 2 (R2-1): landPRBody embeds t.VerifyDetail verbatim
// into a landed PR's description. A FAIL stamped with
// verify.EncodeFailDetail's structured suffix (marker + \x1f field
// separators) must not leak those wire-format bytes into a GitHub PR body.
func TestLandPRBody_FailDetail_HidesStructuredSuffix(t *testing.T) {
	stored := verify.EncodeFailDetail("go test ./internal/plan/... failed",
		verify.FailDetail{Command: "go test ./internal/plan/...", ExitCode: 1, OutputTail: "no such package"})

	got := landPRBody(reviewTarget{
		ExternalID: "T-abc123", Prompt: "p",
		VerifyVerdict: "fail", VerifyDetail: stored,
	})
	if strings.Contains(got, "VERIFY_FAIL_DETAIL") || strings.ContainsRune(got, '\x1f') {
		t.Fatalf("PR body leaks the encoded suffix:\n%s", got)
	}
	if !strings.Contains(got, "Verification: fail — go test ./internal/plan/... failed") {
		t.Errorf("PR body missing the plain reasons:\n%s", got)
	}
}
