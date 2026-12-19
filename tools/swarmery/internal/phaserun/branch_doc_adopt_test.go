package phaserun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
)

// SC-19: a branch-mode run adopted after a daemon restart is graded on the
// document it ticked in its worktree, and what it left uncommitted there is
// committed to its run branch — the plan's own copy is neither read nor written.
func TestBranchDoc_AdoptedRunIsGradedAndCommittedInItsBranch(t *testing.T) {
	w := bdNewWorld(t, nil)
	p := w.phases[0]
	s := w.service(t, &stubRunner{})

	wt, err := s.Wt.Path("p", runcore.PhaseTaskName(p.id))
	if err != nil {
		t.Fatal(err)
	}
	branch := runcore.PhaseBranch(p.id)
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, w.checkout, "worktree", "add", "-q", "-b", branch, wt, "origin/main")
	doc := filepath.Join(wt, filepath.FromSlash(p.rel))
	writeFile(t, wt, p.rel, bdTickAll(p.name)(bdDoc(1, "Schema")))

	mustExec(t, w.db, `UPDATE epic_phases SET run_state='running', run_session_uuid='live-uuid', run_branch=? WHERE id=?`, branch, p.id)
	seedTranscript(t, w.db, "live-uuid", "Here is where I got to.")

	var watcher func()
	s.Go = func(fn func()) { watcher = fn }
	s.FindRun = func(uuid string) (int, bool) { return 4242, uuid == "live-uuid" }
	alive := true
	s.ProcAlive = func(pid int) bool { return alive && pid == 4242 }
	if err := s.HealStale(); err != nil {
		t.Fatalf("HealStale: %v", err)
	}
	if watcher == nil {
		t.Fatal("adoption spawned no watcher")
	}
	alive = false
	watcher()

	state, _, _, runErr := phaseRow(t, w.db, p.id)
	if state != "done" {
		t.Errorf("state = %q (%s), want done — every criterion is ticked in the worktree's document", state, runErr.String)
	}
	if got := runGit(t, wt, "status", "--porcelain", "--", p.rel); got != "" {
		t.Errorf("the worktree's document is still uncommitted after adoption settled: %q", got)
	}
	if body, ok := w.showAt(t, branch, p.rel); !ok || !strings.Contains(body, bdReport(p.name)) {
		t.Errorf("the run branch does not carry the ticked document:\n%s", body)
	}
	if body, err := os.ReadFile(p.path); err != nil || strings.Contains(string(body), "- [x]") {
		t.Errorf("the plan's own copy was written (%v):\n%s", err, body)
	}
	if _, err := os.Stat(doc); err != nil {
		t.Errorf("the worktree's document is gone: %v", err)
	}
}
