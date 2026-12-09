package phaserun

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"
)

// stubWtWithTip embeds stubWt and adds BranchTip, making it satisfy
// branchTipper — the optional interface DeleteRunBranch checks for before
// logging a deleted branch's tip SHA.
type stubWtWithTip struct {
	*stubWt
	tip    string
	tipErr error
}

func (w *stubWtWithTip) BranchTip(repoRoot, branch string) (string, error) {
	return w.tip, w.tipErr
}

// captureLog redirects the standard logger to a buffer for the duration of
// the test and restores it on cleanup.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

// TestDeleteRunBranch_LogsTip: when the worktree manager can resolve the
// deleted branch's tip, the log line names it — that SHA is what lets the
// operator bring the branch's commits back after a force-delete.
func TestDeleteRunBranch_LogsTip(t *testing.T) {
	db, _, p1, _ := fixture(t)
	want := "swarm/phase-" + itoa64(p1)
	mustExec(t, db, `UPDATE epic_phases SET run_state='done', run_branch=? WHERE id=?`, want, p1)

	const tip = "0123456789abcdef0123456789abcdef01234567"
	wt := &stubWtWithTip{stubWt: &stubWt{}, tip: tip}
	s := newTestService(db, &stubRunner{}, wt.stubWt)
	s.Wt = wt

	buf := captureLog(t)
	branch, existed, err := s.DeleteRunBranch(p1)
	if err != nil {
		t.Fatalf("DeleteRunBranch: %v", err)
	}
	if !existed || branch != want {
		t.Fatalf("branch=%q existed=%v, want %q true", branch, existed, want)
	}
	wantLine := "deleted run branch " + want + " at " + tip
	if !strings.Contains(buf.String(), wantLine) {
		t.Fatalf("log = %q, want it to contain %q", buf.String(), wantLine)
	}
}

// TestDeleteRunBranch_UnknownTipStillDeletes: a tip that cannot be resolved
// must never block the delete — the branch is still gone, just logged as
// "at <unknown>".
func TestDeleteRunBranch_UnknownTipStillDeletes(t *testing.T) {
	db, _, p1, _ := fixture(t)
	want := "swarm/phase-" + itoa64(p1)
	mustExec(t, db, `UPDATE epic_phases SET run_state='done', run_branch=? WHERE id=?`, want, p1)

	wt := &stubWtWithTip{stubWt: &stubWt{}, tipErr: errors.New("tip unresolvable")}
	s := newTestService(db, &stubRunner{}, wt.stubWt)
	s.Wt = wt

	buf := captureLog(t)
	branch, existed, err := s.DeleteRunBranch(p1)
	if err != nil {
		t.Fatalf("DeleteRunBranch: %v", err)
	}
	if !existed || branch != want {
		t.Fatalf("branch=%q existed=%v, want %q true", branch, existed, want)
	}
	wantLine := "deleted run branch " + want + " at <unknown>"
	if !strings.Contains(buf.String(), wantLine) {
		t.Fatalf("log = %q, want it to contain %q", buf.String(), wantLine)
	}
}
