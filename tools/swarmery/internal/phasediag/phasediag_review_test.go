package phasediag

import (
	"fmt"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// Phase 13 review round 2 (R2-1): Diagnose reads e.verify_detail straight off
// the row into Diagnosis.VerifyDetail, which GET …/phases/{id}/diagnose
// returns verbatim to the web diagnosis modal. A FAIL stamped with
// verify.EncodeFailDetail's structured suffix (marker + \x1f field
// separators) must not leak those wire-format bytes through that path.
func TestDiagnose_FailDetail_HidesStructuredSuffix(t *testing.T) {
	f := newFixture(t)
	id := f.addPhase(t, 1, "Phase 1", "[]", 1, 1)
	f.setRun(t, id, "done", "", 1)
	git := newGit("dev").branchMissing(fmt.Sprintf("swarm/phase-%d", id))

	stored := verify.EncodeFailDetail("go test ./internal/plan/... failed",
		verify.FailDetail{Command: "go test ./internal/plan/...", ExitCode: 1, OutputTail: "no such package"})
	mustExec(t, f.db, `UPDATE epic_phases SET verify_verdict='fail', verify_detail=? WHERE id=?`, stored, id)

	d, err := Diagnose(f.db, git, nil, id)
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if d.VerifyDetail == nil {
		t.Fatal("VerifyDetail is nil, want the plain reasons text")
	}
	if strings.Contains(*d.VerifyDetail, "VERIFY_FAIL_DETAIL") || strings.ContainsRune(*d.VerifyDetail, '\x1f') {
		t.Fatalf("VerifyDetail leaks the encoded suffix: %q", *d.VerifyDetail)
	}
	if *d.VerifyDetail != "go test ./internal/plan/... failed" {
		t.Errorf("VerifyDetail = %q, want the plain reasons", *d.VerifyDetail)
	}
}
