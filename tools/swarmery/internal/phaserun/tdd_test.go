package phaserun

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// The stage runs only for a `**TDD:** on` phase whose run ended cleanly with a
// worktree to read — the same skip set verifyRun applies, for the same reasons.
func TestTDDAppliesSkips(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mode     string
		endState string
		wt       string
		want     bool
	}{
		{"on + done", TDDOn, "done", "/tmp/wt", true},
		{"off", TDDOff, "done", "/tmp/wt", false},
		{"unset", "", "done", "/tmp/wt", false},
		{"partial", TDDOn, "partial", "/tmp/wt", false},
		{"failed", TDDOn, "failed", "/tmp/wt", false},
		{"blocked", TDDOn, "blocked", "/tmp/wt", false},
		{"no worktree", TDDOn, "done", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tddApplies(tc.mode, tc.endState, tc.wt); got != tc.want {
				t.Fatalf("tddApplies(%q, %q, %q) = %v, want %v", tc.mode, tc.endState, tc.wt, got, tc.want)
			}
		})
	}
}

// tddDetail is what the dashboard renders, so its shape is pinned: the failed
// check, its class, the files, the commit and the output tail.
func TestTDDDetailJSON(t *testing.T) {
	v := tddcheck.Verdict{
		Verdict: tddcheck.VerdictFail,
		Class:   tddcheck.ClassFixable,
		Check:   tddcheck.CheckFrozen,
		Files:   []string{"internal/a_test.go"},
		Commit:  "abc1234",
		Output:  "FAIL\n",
		Suite:   "go",
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(tddDetail(v)), &got); err != nil {
		t.Fatalf("tddDetail is not valid JSON: %v", err)
	}
	for k, want := range map[string]any{
		"class":  "fixable",
		"check":  "frozen",
		"commit": "abc1234",
		"suite":  "go",
		"output": "FAIL\n",
	} {
		if got[k] != want {
			t.Fatalf("detail[%q] = %v, want %v", k, got[k], want)
		}
	}
	files, ok := got["files"].([]any)
	if !ok || len(files) != 1 || files[0] != "internal/a_test.go" {
		t.Fatalf("detail[\"files\"] = %v", got["files"])
	}
	// A pass carries no failed check, and the detail must not invent one.
	var pass map[string]any
	if err := json.Unmarshal([]byte(tddDetail(tddcheck.Verdict{Verdict: tddcheck.VerdictPass, Pass: true})), &pass); err != nil {
		t.Fatalf("tddDetail(pass) is not valid JSON: %v", err)
	}
	if pass["check"] != "" || pass["class"] != "" {
		t.Fatalf("a passing detail names a check: %v", pass)
	}
}

// stubTDD is the TDD seam: it records the request and answers with a fixed
// verdict.
type stubTDD struct {
	verdict tddcheck.Verdict
	reqs    []tddcheck.Request
	onCheck func()
}

func (s *stubTDD) Check(_ context.Context, req tddcheck.Request) tddcheck.Verdict {
	s.reqs = append(s.reqs, req)
	if s.onCheck != nil {
		s.onCheck()
	}
	return s.verdict
}

// The stage stamps the verdict and its detail on the phase row, so the gate and
// the dashboard read the same answer.
func TestTDDStageStampsTheVerdict(t *testing.T) {
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode = 'on', tdd_allow = ?  WHERE id = ?`,
		`["internal/a_test.go"]`, p1)

	stub := &stubTDD{verdict: tddcheck.Verdict{
		Verdict: tddcheck.VerdictFail,
		Class:   tddcheck.ClassHistory,
		Check:   tddcheck.CheckTestsOnly,
		Files:   []string{"internal/a.go"},
		Commit:  "deadbee",
	}}
	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.TDD = stub

	repo := withTDDSuites(t, t.TempDir())
	info := phaseInfo{RepoRoot: repo, ProjectPath: repo, TDDMode: TDDOn, TDDAllow: []string{"internal/a_test.go"}}
	acq := worktree.Acquired{Path: filepath.Join(repo, "wt"), Branch: "swarm/phase-1", StartPoint: "base1"}
	s.tddStage(p1, info, acq, "done")

	var verdict, detail string
	if err := db.QueryRow(`SELECT tdd_verdict, tdd_detail FROM epic_phases WHERE id = ?`, p1).
		Scan(&verdict, &detail); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictFail {
		t.Fatalf("tdd_verdict = %q, want %q", verdict, tddcheck.VerdictFail)
	}
	if !strings.Contains(detail, "tests-only") {
		t.Fatalf("tdd_detail = %q, want it to name the failed check", detail)
	}
	if len(stub.reqs) != 1 {
		t.Fatalf("the checker was called %d times, want once", len(stub.reqs))
	}
	req := stub.reqs[0]
	if req.RepoRoot != repo || req.Head != "swarm/phase-1" {
		t.Fatalf("request = %+v, want the phase's repo and run branch", req)
	}
	if len(req.Allow) != 1 || req.Allow[0] != "internal/a_test.go" {
		t.Fatalf("request Allow = %v, want the doc's allow list", req.Allow)
	}
}

// The allow list the check honours is the doc's as it stands when the check
// runs — a row the run itself added and returned counts — not the copy read
// when the run was admitted.
func TestTDDCheckReadsTheAllowListFromTheReturnedDoc(t *testing.T) {
	db, _, p1, _ := fixture(t)
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode = 'on' WHERE id = ?`, p1)
	stub := &stubTDD{verdict: tddcheck.Verdict{Verdict: tddcheck.VerdictPass, Pass: true}}
	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.TDD = stub

	repo := withTDDSuites(t, t.TempDir())
	doc := filepath.Join(t.TempDir(), "phase-1-x.md")
	if err := os.WriteFile(doc, []byte("# Phase 1\n\n**TDD:** on\n**TDD allow:** web/src/a.test.tsx — renamed with the tabs\n\n## Goal\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	info := phaseInfo{RepoRoot: repo, ProjectPath: repo, DocPath: doc, TDDMode: TDDOn, TDDAllow: []string{"internal/stale_test.go"}}
	s.tddCheck(p1, info, "base1", "swarm/phase-1")

	if len(stub.reqs) != 1 {
		t.Fatalf("the checker was called %d times, want once", len(stub.reqs))
	}
	if got := stub.reqs[0].Allow; len(got) != 1 || got[0] != "web/src/a.test.tsx" {
		t.Fatalf("request Allow = %v, want the returned doc's row", got)
	}

	// A doc that cannot be read leaves the admission copy in force.
	info.DocPath = filepath.Join(t.TempDir(), "gone.md")
	s.tddCheck(p1, info, "base1", "swarm/phase-1")
	if got := stub.reqs[1].Allow; len(got) != 1 || got[0] != "internal/stale_test.go" {
		t.Fatalf("request Allow = %v, want the admission copy when the doc is unreadable", got)
	}
}

// A phase that did not opt in is never checked and never stamped: SC-7, and the
// reason every plan that predates this keeps behaving exactly as it did.
func TestTDDStageSkipsAPhaseThatDidNotOptIn(t *testing.T) {
	db, _, p1, _ := fixture(t)
	stub := &stubTDD{verdict: tddcheck.Verdict{Verdict: tddcheck.VerdictPass, Pass: true}}
	s := newTestService(db, &stubRunner{}, &stubWt{})
	s.TDD = stub

	repo := t.TempDir()
	s.tddStage(p1, phaseInfo{RepoRoot: repo, TDDMode: TDDOff}, worktree.Acquired{Path: "/tmp/wt"}, "done")

	if len(stub.reqs) != 0 {
		t.Fatalf("the checker ran for an opted-out phase: %+v", stub.reqs)
	}
	var verdict string
	if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id = ?`, p1).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != "" {
		t.Fatalf("tdd_verdict = %q, want it untouched", verdict)
	}
}

// The stage runs BEFORE the review and the verifier: all three read the same
// worktree, and a phase whose history is not test-first should be refused
// before a session is spent grading it. Pinned end-to-end through Start, like
// TestReviewRunsBeforeVerify, so the real defer's ordering is what is asserted.
func TestTDDRunsBeforeReviewAndVerify(t *testing.T) {
	db, _, p1, _ := fixture(t)
	// The run's repo root is the project path (newTestService installs an identity
	// resolver), so the suites declaration has to live there.
	mustExec(t, db, `UPDATE projects SET path = ? WHERE id = 1`, withTDDSuites(t, t.TempDir()))
	setTDDMode(t, db, p1, TDDOn)
	setReviewMode(t, db, p1, "on")
	setVerifyMode(t, db, p1, "strict")
	wt := &stubWt{}
	s := newTestService(db, &stubRunner{}, wt)
	s.treeFingerprint = func(string) (string, error) { return "tree-1", nil }

	var order []string
	s.TDD = &stubTDD{
		verdict: tddcheck.Verdict{Verdict: tddcheck.VerdictPass, Pass: true},
		onCheck: func() { order = append(order, "tdd") },
	}
	s.Review = &fakeReviewer{onRun: func(verify.RunSpec) { order = append(order, "review") }}
	s.Verify = &stubVerifier{onVerify: func() { order = append(order, "verify") }}
	wt.onRemove = func() { order = append(order, "remove") }

	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if strings.Join(order, ",") != "tdd,review,verify,remove" {
		t.Fatalf("call order = %v, want [tdd review verify remove]", order)
	}
}

// withTDDSuites writes a `.claude/project.json` declaring one suite under dir and
// returns dir. Without a declaration the stage stamps `not-applicable` and never
// calls the checker — which is itself a contract, tested separately.
func withTDDSuites(t *testing.T, dir string) string {
	t.Helper()
	cdir := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(cdir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"tdd":{"suites":[{"name":"go","globs":["**/*_test.go"],"command":"go test ./..."}]}}`
	if err := os.WriteFile(filepath.Join(cdir, "project.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func setTDDMode(t *testing.T, db *sql.DB, phaseID int64, mode string) {
	t.Helper()
	mustExec(t, db, `UPDATE epic_phases SET tdd_mode=? WHERE id=?`, mode, phaseID)
}
