package phaserun

// Quality-gates phase 2 on the phaserun side: the phase's quality level reaches
// the check, the verdict's Fix reaches the executor and the operator, and an
// `error` verdict — a check that could not run — finally reaches Needs you
// instead of holding the phase with nothing to answer.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
)

const remedyFix = "make the new tests assert the behaviour the phase adds"

func erroredWithFix() tddcheck.Verdict {
	v := tddcheck.Errored("suite go could not run (exit 127)")
	v.Suite = "go"
	v.Fix = "install the suite's toolchain on the daemon's machine, then re-run the check"
	return v
}

// The phase's stamped quality level is what the check is asked to apply.
func TestTDDStagePassesTheQualityLevel(t *testing.T) {
	s, db, _, p1, _, _, stub := tddFixture(t, tddcheck.Passed())
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	doc := strings.Replace(tddDoc, "**TDD:** on\n", "**TDD:** on\n**Quality:** strict\n", 1)
	if err := os.WriteFile(docPath, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(stub.reqs) != 1 {
		t.Fatalf("checks = %d, want 1", len(stub.reqs))
	}
	if got := stub.reqs[0].Quality; got != "strict" {
		t.Fatalf("Request.Quality = %q, want the phase's stamped level strict", got)
	}
}

// The fix round's prompt carries the verdict's remedy, word for word.
func TestTDDFixRoundPromptCarriesTheFix(t *testing.T) {
	v := fixableGreen()
	v.Fix = remedyFix
	s, _, _, p1, runner, _, _ := tddFixture(t, v)
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.specs) < 2 {
		t.Fatalf("executor runs = %d, want a fix round after the first run", len(runner.specs))
	}
	if !strings.Contains(runner.specs[1].Prompt, remedyFix) {
		t.Fatalf("the fix round's prompt does not carry the Fix %q:\n%s", remedyFix, firstLines(runner.specs[1].Prompt, 20))
	}
	if !strings.Contains(TDDFixNote(v, 1), remedyFix) {
		t.Fatal("TDDFixNote drops the Fix")
	}
}

// The stamped detail the API returns carries Fix, Line and Pattern.
func TestTDDDetailCarriesFixLinePattern(t *testing.T) {
	v := tddcheck.Fail(tddcheck.ClassHistory, tddcheck.CheckHollow, "no assertion")
	v.Fix, v.Line, v.Pattern = remedyFix, 5, `\bt\.Fatal\b`
	v.Files = []string{"internal/a_test.go"}
	var got map[string]any
	if err := json.Unmarshal([]byte(tddDetail(v)), &got); err != nil {
		t.Fatalf("tddDetail is not valid JSON: %v", err)
	}
	if got["fix"] != remedyFix || got["line"] != float64(5) || got["pattern"] != `\bt\.Fatal\b` {
		t.Fatalf("detail = %v, want fix/line/pattern", got)
	}
}

// An `error` verdict opens the test-first decision with the verdict's Fix and
// the two answers that make sense for a check that never reached an answer:
// re-run the check, or accept. Answering rerun-check re-runs the check — and
// only the check: no executor session is started.
func TestTDDErrorOpensRerunCheckDecision(t *testing.T) {
	s, db, taskID, p1, runner, _, stub := tddFixture(t, erroredWithFix())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if n := runner.specCount(); n != 1 {
		t.Fatalf("executor runs = %d, want 1 — an error starts no fix round", n)
	}
	ds := tddDecisions(t, db, taskID)
	if len(ds) != 1 || ds[0].Status != store.DecisionUndecided {
		t.Fatalf("decisions = %+v, want one open test-first decision", ds)
	}
	d := ds[0]
	if got := strings.Join(d.OptionIDs, ","); got != TDDOptionRerun+","+TDDOptionAccept {
		t.Fatalf("options = %s, want %s,%s", got, TDDOptionRerun, TDDOptionAccept)
	}
	if !strings.Contains(d.Question, erroredWithFix().Fix) {
		t.Fatalf("question = %q, want it to carry the verdict's Fix", d.Question)
	}

	// The answer is recorded…
	got, err := AnswerTDDDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: TDDOptionRerun}, time.Now())
	if err != nil {
		t.Fatalf("AnswerTDDDecision(rerun-check): %v", err)
	}
	if got.Status != store.DecisionDecided || !strings.HasPrefix(got.Answer, TDDAnswerRerun) {
		t.Fatalf("decision = %+v, want decided %q", got, TDDAnswerRerun)
	}

	// …and the check runs again, on the run branch, with nothing else.
	ew := &existingStubWt{stubWt: s.Wt.(*stubWt)}
	s.Wt = ew
	s.Git = &stubGit{head: stubBranchTip}
	stub.verdict = tddcheck.Passed()
	start, abort, err := s.AdmitTDDRecheck(p1)
	if err != nil {
		t.Fatalf("AdmitTDDRecheck: %v", err)
	}
	_ = abort
	start()
	if n := len(stub.reqs); n != 2 {
		t.Fatalf("checks = %d, want 2 (the run's + the re-run)", n)
	}
	if n := runner.specCount(); n != 1 {
		t.Fatalf("executor runs = %d, want still 1 — rerun-check starts no session", n)
	}
	var verdict string
	if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id = ?`, p1).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictPass {
		t.Fatalf("tdd_verdict = %q, want the re-run's pass stamped", verdict)
	}
	if s.Slots.IsActive(s.slotKey(p1)) {
		t.Error("the run slot is still held after the re-run check")
	}
}

// rerun-check is not offered on a history failure: no commit and no doc row
// can change that verdict, so re-running the check would only repeat it.
func TestTDDRerunCheckRefusedOnAHistoryFailDecision(t *testing.T) {
	s, db, taskID, p1, _, _, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ds := tddDecisions(t, db, taskID)
	if len(ds) != 1 {
		t.Fatalf("decisions = %+v, want one", ds)
	}
	if _, err := AnswerTDDDecision(db, taskID, p1, ds[0].DecisionID, GuardAnswer{Option: TDDOptionRerun}, time.Now()); err == nil {
		t.Fatal("rerun-check was accepted on a decision that does not offer it")
	}
}
