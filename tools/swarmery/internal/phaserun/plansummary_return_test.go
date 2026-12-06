package phaserun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The plan contract asks the final phase to write plan/SUMMARY.md, and a daemon
// run can only write inside its worktree. phase-guard.sh lends it
// .swarmery/plan/SUMMARY.md; the run's doc return must carry that file into the
// plan directory beside the phase doc, or the summary is lost with the worktree.
func TestRunReturnsThePlanSummaryWithTheDoc(t *testing.T) {
	db, _, p1, _ := fixture(t)

	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatalf("read doc_path: %v", err)
	}
	planDir := filepath.Dir(docPath)
	old := filepath.Join(planDir, worktree.PlanSummaryName)
	if err := os.WriteFile(old, []byte("# Summary\n\nan earlier draft\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wtPath := t.TempDir()

	r := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		lent := filepath.Join(wtPath, worktree.PlanDocDir, filepath.Base(docPath))
		b, err := os.ReadFile(lent)
		if err != nil {
			t.Errorf("executor could not read its lent doc: %v", err)
			return &Run{SessionUUID: spec.SessionUUID, ExitCode: 1}, nil
		}
		if err := os.WriteFile(lent, []byte(strings.ReplaceAll(string(b), "- [ ]", "- [x]")), 0o644); err != nil {
			t.Errorf("executor could not write its lent doc: %v", err)
		}
		summary := filepath.Join(wtPath, worktree.PlanDocDir, worktree.PlanSummaryName)
		if err := os.WriteFile(summary, []byte("# Summary\n\nevery phase shipped\n"), 0o644); err != nil {
			t.Errorf("executor could not write the plan summary: %v", err)
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}

	s := newTestService(db, r, &stubWt{pathOverride: wtPath})
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("start: %v", err)
	}
	var state string
	waitFor(t, func() bool {
		db.QueryRow(`SELECT run_state FROM epic_phases WHERE id=?`, p1).Scan(&state)
		return state == "done"
	})

	got, err := os.ReadFile(old)
	if err != nil {
		t.Fatalf("read plan summary: %v", err)
	}
	if string(got) != "# Summary\n\nevery phase shipped\n" {
		t.Errorf("plan summary = %q, want the run's SUMMARY.md", got)
	}
	baks, _ := filepath.Glob(old + ".bak-*")
	if len(baks) != 1 {
		t.Fatalf("backups = %v, want the earlier draft kept once", baks)
	}
	if b, _ := os.ReadFile(baks[0]); string(b) != "# Summary\n\nan earlier draft\n" {
		t.Errorf("backup = %q, want the earlier draft", b)
	}
}
