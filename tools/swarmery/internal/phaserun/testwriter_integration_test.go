package phaserun

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The whole strict sequence with nothing stubbed but the two agents: real git,
// the REAL test-first runner (tddcheck) and a real go suite. The stage's commit
// must read as red to the runner (its green check fails at the commit, which is
// the stage's success), the executor then commits the code, and the run-end
// check — with the stage's commit as the run's red commit — passes.
func TestTestWriter_RealCheckerRedThenExecutorThenTDDPass(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain on PATH")
	}
	db, _, p1, _ := fixture(t)
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte(twDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(docPath), "spec.md"), []byte(twSpec), 0o644); err != nil {
		t.Fatal(err)
	}

	// The repository is the project AND the run's worktree: its project.json and
	// go.mod are committed, so the stage's audit sees only what the agents wrote.
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	writeFile(t, repo, "go.mod", "module example.com/tw\n\ngo 1.21\n")
	writeFile(t, repo, ".claude/project.json",
		`{"quality":{"level":"strict"},"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],"command":"go test -count=1 {dirs}","timeoutSeconds":300}]}}`)
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "init")
	runGit(t, repo, "checkout", "-q", "-b", runcore.PhaseBranch(p1))
	base := runGit(t, repo, "rev-parse", "HEAD")

	mustExec(t, db, `UPDATE projects SET path = ? WHERE id = 1`, repo)
	mustExec(t, db, `UPDATE epic_phases SET checkboxes_total = 2 WHERE id = ?`, p1)
	setTDDMode(t, db, p1, TDDOn)

	var order []string
	executor := &stubRunner{runFn: func(spec RunSpec) (*Run, error) {
		order = append(order, "executor")
		writeFile(t, spec.Cwd, "pkg/colour.go", "package pkg\n\n// Colour is the widget's persisted colour.\nfunc Colour(id string) string { return \"red\" }\n")
		runGit(t, spec.Cwd, "add", "pkg/colour.go")
		runGit(t, spec.Cwd, "commit", "-q", "-m", "feat: persist the widget colour")
		tickEveryPhaseDoc(db)
		lent := filepath.Join(spec.Cwd, filepath.FromSlash(worktree.LentPlanDocRel(docPath)))
		if b, err := os.ReadFile(lent); err == nil {
			_ = os.WriteFile(lent, []byte(strings.ReplaceAll(string(b), "- [ ] ", "- [x] ")), 0o644)
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}}
	writer := &fakeReviewer{outputs: []string{"TESTS COMMITTED"}, onRun: func(spec verify.RunSpec) {
		order = append(order, "test-writer")
		writeFile(t, spec.Cwd, "pkg/colour_test.go", "package pkg\n\nimport \"testing\"\n\n// SC-1\nfunc TestColourPersists(t *testing.T) {\n\tif got := Colour(\"a\"); got != \"red\" {\n\t\tt.Fatalf(\"Colour(a) = %q, want red\", got)\n\t}\n}\n")
		runGit(t, spec.Cwd, "add", "pkg/colour_test.go")
		runGit(t, spec.Cwd, "commit", "-q", "-m", "test: failing tests for Phase 1 — Schema")
	}}

	s := newTestService(db, executor, &stubWt{pathOverride: repo, startPoint: base})
	s.Git = worktree.ExecGit{} // the production checker is derived from it (tddChecker)
	s.TestWriter = writer
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if got := strings.Join(order, ","); got != "test-writer,executor" {
		t.Fatalf("order = %q, want test-writer,executor", got)
	}
	var twState, twCommit, twReason, verdict, detail string
	if err := db.QueryRow(`SELECT testwriter_state, testwriter_commit, testwriter_reason, tdd_verdict, tdd_detail
		FROM epic_phases WHERE id = ?`, p1).Scan(&twState, &twCommit, &twReason, &verdict, &detail); err != nil {
		t.Fatal(err)
	}
	if twState != TestWriterDone {
		t.Fatalf("test-writer = (%q, %q), want done", twState, twReason)
	}
	if verdict != tddcheck.VerdictPass {
		t.Fatalf("run-end tdd_verdict = %q (%s), want pass", verdict, detail)
	}
	commits := strings.Fields(runGit(t, repo, "rev-list", "--reverse", base+"..HEAD"))
	if len(commits) != 2 || commits[0] != twCommit {
		t.Fatalf("branch history = %v, want [test-writer %s, executor]", commits, twCommit)
	}
}
