package phaserun

// Phase 2 — phase-guard reads only the run's own doc. The service's half of
// the contract: Start lends the phase doc into the acquired worktree
// (worktree.LendPlanDoc) and must carry that SAME relative path onto the
// spawned RunSpec, so the runner (runner_phasedoc_test.go) can put it on
// SWARMERY_PHASE_DOC. A mismatch here would mean phase-guard.sh is told the
// wrong doc name — i.e. it would guard nothing, or guard the wrong phase's
// paths, while the daemon believes the scoping is live.

import (
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

func TestStart_SetsPhaseDocRelOnTheSpec(t *testing.T) {
	db, _, p1, docPath, wtPath := mergeFixture(t)
	r := &stubRunner{}
	s := newTestService(db, r, &stubWt{pathOverride: wtPath})

	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	want := worktree.LentPlanDocRel(docPath)
	if got := r.firstSpec().PhaseDocRel; got != want {
		t.Errorf("spec.PhaseDocRel = %q, want %q (worktree.LendPlanDoc's own rel path)", got, want)
	}
}
