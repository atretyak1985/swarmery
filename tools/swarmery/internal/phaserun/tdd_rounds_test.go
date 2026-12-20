package phaserun

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// tddDoc is a phase doc that opts into the check, with the header rows a real
// one carries — the `tdd-off` answer rewrites the `**TDD:**` row in place.
const tddDoc = "# Phase 1 — Schema\nStatus: Pending\n**Verify:** off\n**TDD:** on\n\n## Acceptance Criteria\n\n- [ ] a\n- [ ] b\n"

// tddFixture is the fixture with phase 1 opted in, its doc carrying the header,
// and the project declaring a suite. It returns the service with the stub
// checker wired, unstarted.
func tddFixture(t *testing.T, v tddcheck.Verdict) (s *Service, db *sql.DB, taskID, p1 int64, runner *stubRunner, wt *stubWt, stub *stubTDD) {
	t.Helper()
	db, taskID, p1, _ = fixture(t)
	mustExec(t, db, `UPDATE projects SET path = ? WHERE id = 1`, withTDDSuites(t, t.TempDir()))
	setTDDMode(t, db, p1, TDDOn)
	var docPath string
	if err := db.QueryRow(`SELECT doc_path FROM epic_phases WHERE id = ?`, p1).Scan(&docPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docPath, []byte(tddDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	runner = &stubRunner{}
	wt = &stubWt{}
	s = newTestService(db, runner, wt)
	stub = &stubTDD{verdict: v}
	s.TDD = stub
	return s, db, taskID, p1, runner, wt, stub
}

func fixableGreen() tddcheck.Verdict {
	return tddcheck.Verdict{
		Verdict: tddcheck.VerdictFail,
		Class:   tddcheck.ClassFixable,
		Check:   tddcheck.CheckGreen,
		Files:   []string{"internal/orders/total_test.go"},
		Commit:  "abc1234",
		Suite:   "go",
		Output:  "--- FAIL: TestTotal (0.00s)\nFAIL",
		Reason:  "suite go still fails at the branch tip",
	}
}

func historyTestsOnly() tddcheck.Verdict {
	return tddcheck.Verdict{
		Verdict: tddcheck.VerdictFail,
		Class:   tddcheck.ClassHistory,
		Check:   tddcheck.CheckTestsOnly,
		Files:   []string{"internal/orders/total.go"},
		Commit:  "deadbee",
		Reason:  "the first commit also changes non-test files",
	}
}

func tddFixRound(t *testing.T, db *sql.DB, phaseID int64) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT tdd_fix_round FROM epic_phases WHERE id = ?`, phaseID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func tddDecisions(t *testing.T, db *sql.DB, taskID int64) []store.Decision {
	t.Helper()
	all, err := store.ListTaskDecisions(db, taskID)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.Decision
	for _, d := range all {
		if store.IsTDDDecision(d) {
			out = append(out, d)
		}
	}
	return out
}

// SC-8: a fixable verdict sends the phase back to its executor on its own, a
// bounded number of times, and each round's prompt says exactly what failed.
// When the rounds are spent the operator is asked (SC-9).
func TestTDDFixableStartsBoundedFixRounds(t *testing.T) {
	s, db, taskID, p1, runner, wt, stub := tddFixture(t, fixableGreen())
	setVerifyMode(t, db, p1, "normal")
	v := &stubVerifier{}
	s.Verify = v

	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if n := runner.specCount(); n != 1+maxAutoTDDRounds {
		t.Fatalf("executor runs = %d, want %d (the run + %d automatic fix rounds)", n, 1+maxAutoTDDRounds, maxAutoTDDRounds)
	}
	if n := len(stub.reqs); n != 1+maxAutoTDDRounds {
		t.Fatalf("checks = %d, want one per run (%d)", n, 1+maxAutoTDDRounds)
	}
	runner.mu.Lock()
	first, second := runner.specs[0], runner.specs[1]
	runner.mu.Unlock()
	if first.Returned || strings.Contains(first.Prompt, "TEST-FIRST CHECK") {
		t.Error("the first run is marked as a test-first fix round")
	}
	if !second.Returned {
		t.Error("the fix round is not a continuation of the run branch (Returned=false)")
	}
	for _, want := range []string{"TEST-FIRST CHECK", "green", "internal/orders/total_test.go", "abc1234", "--- FAIL: TestTotal"} {
		if !strings.Contains(second.Prompt, want) {
			t.Errorf("the fix round's prompt does not name %q:\n%s", want, firstLines(second.Prompt, 12))
		}
	}
	if strings.Contains(second.Prompt, ReturnedNote) || strings.Contains(second.Prompt, ReviewFixNote) {
		t.Error("the test-first fix round carries the operator's or the review's note")
	}
	// Each run's failure is first owed its one automatic re-check (SC-8), and a
	// run whose follow-up is a re-check is graded as it stands — a re-check that
	// passes starts nothing that would grade it later. Here the re-check is
	// refused (the fixture's worktree manager cannot check a branch out), so
	// each run falls back to its fix round after being graded.
	if n := len(v.calls()); n != 1+maxAutoTDDRounds {
		t.Errorf("verifier calls = %d, want %d — one per run, each run's follow-up being a re-check first", n, 1+maxAutoTDDRounds)
	}

	if got := tddFixRound(t, db, p1); got != maxAutoTDDRounds {
		t.Errorf("tdd_fix_round = %d, want %d", got, maxAutoTDDRounds)
	}
	ds := tddDecisions(t, db, taskID)
	if len(ds) != 1 || ds[0].Status != store.DecisionUndecided ||
		strings.Join(ds[0].OptionIDs, ",") != "rerun-check,relaunch,accept,tdd-off" {
		t.Fatalf("decisions = %+v, want one open test-first decision with rerun-check, relaunch, accept, tdd-off", ds)
	}
	// A fixable failure is one a `**TDD allow:**` row or a later commit can
	// change, so the question says what a re-check is for.
	if !strings.Contains(ds[0].Question, "rerun-check") {
		t.Errorf("question = %q, want it to explain rerun-check", ds[0].Question)
	}
	if !strings.Contains(ds[0].Question, "green") || !strings.Contains(ds[0].Question, "automatic") {
		t.Errorf("question = %q, want it to name the check and the spent automatic rounds", ds[0].Question)
	}
	// Nothing on the agent's behalf touched the branch's history.
	if len(wt.deleted) != 0 {
		t.Errorf("branches deleted during the rounds: %v", wt.deleted)
	}
}

// SC-8: the round prompt forbids every way of rewriting the red commit.
func TestTDDFixNoteForbidsRewritingHistory(t *testing.T) {
	note := TDDFixNote(fixableGreen(), 1)
	for _, want := range []string{"git rebase", "git reset", "--amend", "force", "immutable", "NEW commits"} {
		if !strings.Contains(note, want) {
			t.Errorf("the fix note does not mention %q:\n%s", want, note)
		}
	}
	if !strings.Contains(note, "do NOT") {
		t.Errorf("the fix note names the history commands without forbidding them:\n%s", note)
	}
}

// SC-9: a history verdict cannot be fixed by another commit, so no round is
// started — the operator is asked at once, with the three answers plus
// raise-quality (the fixture's project has no quality block, so the run ran at off).
func TestTDDHistoryRaisesTheDecisionImmediately(t *testing.T) {
	s, db, taskID, p1, runner, wt, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if n := runner.specCount(); n != 1 {
		t.Fatalf("executor runs = %d, want 1 — a history failure starts no fix round", n)
	}
	ds := tddDecisions(t, db, taskID)
	if len(ds) != 1 {
		t.Fatalf("decisions = %+v, want one", ds)
	}
	d := ds[0]
	if d.Source != store.DecisionSourceStop || d.Status != store.DecisionUndecided || d.PhaseID == nil || *d.PhaseID != p1 ||
		strings.Join(d.OptionIDs, ",") != TDDOptionRelaunch+","+TDDOptionAccept+","+TDDOptionOff+","+QualityOptionRaise {
		t.Fatalf("decision = %+v", d)
	}
	if !strings.Contains(d.Question, "tests-only") || !strings.Contains(d.Question, "discards") {
		t.Errorf("question = %q, want it to name the check and say relaunch discards the run's commits", d.Question)
	}
	// The relaunch reset is the operator's: nothing was deleted before an answer.
	if len(wt.deleted) != 0 {
		t.Fatalf("the run branch was deleted before the operator answered: %v", wt.deleted)
	}

	// The open decision holds the phase, and the gate says which decision.
	var raw string
	if err := db.QueryRow(`SELECT `+phasegate.TDDDecisionSQL+` FROM epic_phases e WHERE e.id = ?`, p1).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	open, accepted := phasegate.ParseTDDDecision(raw)
	if open != d.DecisionID || accepted {
		t.Fatalf("TDDDecisionSQL = %q → (%q, %v), want open %s", raw, open, accepted, d.DecisionID)
	}
}

// SC-9: `accept` lifts the hold and is recorded in the doc and on the row; the
// decision is not asked again on the next settle of the same branch.
func TestAnswerTDDDecisionAccept(t *testing.T) {
	s, db, taskID, p1, _, _, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	d := tddDecisions(t, db, taskID)[0]

	if _, err := AnswerTDDDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: "maybe"}, time.Now()); !errors.Is(err, ErrDecisionBadOption) {
		t.Errorf("bad option: %v, want ErrDecisionBadOption", err)
	}
	got, err := AnswerTDDDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: TDDOptionAccept, Note: "spike branch"}, time.Now())
	if err != nil || got.Status != store.DecisionDecided || got.Answer != "accept as is — spike branch" {
		t.Fatalf("accept = %+v, %v", got, err)
	}
	doc, _, _, _ := phaseDocAndState(t, db, p1)
	if !strings.Contains(doc, "**"+d.DecisionID+"**") || !strings.Contains(doc, "→ accept as is — spike branch") {
		t.Errorf("doc lacks the D-n line:\n%s", doc)
	}
	if !strings.Contains(doc, "**TDD:** on") {
		t.Errorf("accept rewrote the TDD header:\n%s", doc)
	}

	var raw, mode, verdict string
	if err := db.QueryRow(`SELECT `+phasegate.TDDDecisionSQL+`, tdd_mode, tdd_verdict FROM epic_phases e WHERE e.id = ?`, p1).
		Scan(&raw, &mode, &verdict); err != nil {
		t.Fatal(err)
	}
	open, accepted := phasegate.ParseTDDDecision(raw)
	if open != "" || !accepted {
		t.Fatalf("after accept TDDDecisionSQL = %q → (%q, %v), want accepted", raw, open, accepted)
	}
	in := phasegate.Input{
		CriteriaDone: 2, CriteriaTotal: 2, Dispatched: true,
		TDDMode: mode, TDDVerdict: verdict, TDDAccepted: accepted, TDDDecisionOpen: open,
	}
	if r := phasegate.Check(in); !r.Complete() {
		t.Fatalf("accepted, the gate still holds: %+v", r)
	}
	if _, err := AnswerTDDDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: TDDOptionAccept}, time.Now()); !errors.Is(err, ErrDecisionNotOpen) {
		t.Errorf("second answer: %v, want ErrDecisionNotOpen", err)
	}

	// The same history failure on the next settle: accepted means accepted.
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}
	if next := s.tddFollowUp(p1, info, historyTestsOnly(), true); next != tddNextNone {
		t.Error("an accepted history failure started a fix round")
	}
	if n := len(tddDecisions(t, db, taskID)); n != 1 {
		t.Errorf("decisions after the next settle = %d, want still 1 — accept is not asked twice", n)
	}
}

// SC-9: `tdd-off` writes the header row with who turned it off and under which
// decision, and the phase stops owing a verdict.
func TestAnswerTDDDecisionOffWritesTheHeader(t *testing.T) {
	s, db, taskID, p1, _, _, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	d := tddDecisions(t, db, taskID)[0]
	got, err := AnswerTDDDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: TDDOptionOff}, time.Now())
	if err != nil || got.Status != store.DecisionDecided {
		t.Fatalf("tdd-off = %+v, %v", got, err)
	}
	doc, _, _, _ := phaseDocAndState(t, db, p1)
	if !strings.Contains(doc, "**TDD:** off — operator, "+d.DecisionID+"\n") {
		t.Errorf("the header row was not rewritten:\n%s", doc)
	}
	if strings.Contains(doc, "**TDD:** on") {
		t.Errorf("the doc still opts in:\n%s", doc)
	}
	var mode string
	if err := db.QueryRow(`SELECT tdd_mode FROM epic_phases WHERE id = ?`, p1).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != TDDOff {
		t.Errorf("tdd_mode = %q after tdd-off, want off without waiting for a rescan", mode)
	}
}

// SC-9 and the no-rewrite rule: `relaunch` is the ONLY path that discards the
// run's commits, and it does so only once the operator has answered.
func TestRelaunchTDDResetsOnlyAfterTheAnswer(t *testing.T) {
	s, db, taskID, p1, runner, wt, stub := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	d := tddDecisions(t, db, taskID)[0]

	// Unanswered: the relaunch refuses, and the branch is untouched.
	if _, err := s.RelaunchTDD(p1); !errors.Is(err, ErrTDDRelaunchNotAnswered) {
		t.Fatalf("relaunch before the answer: %v, want ErrTDDRelaunchNotAnswered", err)
	}
	if len(wt.deleted) != 0 {
		t.Fatalf("the branch was deleted without an answer: %v", wt.deleted)
	}

	got, err := AnswerTDDDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: TDDOptionRelaunch}, time.Now())
	if err != nil || got.Status != store.DecisionDecided || !strings.HasPrefix(got.Answer, TDDAnswerRelaunch) {
		t.Fatalf("relaunch = %+v, %v", got, err)
	}
	// The next run is a clean one, and it passes.
	stub.verdict = tddcheck.Passed()
	if _, err := s.RelaunchTDD(p1); err != nil {
		t.Fatalf("RelaunchTDD: %v", err)
	}
	if len(wt.deleted) != 1 {
		t.Fatalf("deleted branches = %v, want the run branch, once", wt.deleted)
	}
	if n := runner.specCount(); n != 2 {
		t.Fatalf("executor runs = %d, want 2 (the run + the relaunch)", n)
	}
	runner.mu.Lock()
	relaunched := runner.specs[1]
	runner.mu.Unlock()
	if relaunched.Returned || strings.Contains(relaunched.Prompt, "TEST-FIRST CHECK") {
		t.Error("the relaunch is a continuation, want a fresh run")
	}
	var verdict string
	if err := db.QueryRow(`SELECT tdd_verdict FROM epic_phases WHERE id = ?`, p1).Scan(&verdict); err != nil {
		t.Fatal(err)
	}
	if verdict != tddcheck.VerdictPass {
		t.Errorf("tdd_verdict after the relaunch = %q, want the new run's pass", verdict)
	}
	if got := tddFixRound(t, db, p1); got != 0 {
		t.Errorf("tdd_fix_round = %d after a passing relaunch, want 0", got)
	}
}

// A pass closes the cycle: the round counter is reset, and an open decision the
// pass made moot is closed rather than left in the operator's queue.
func TestTDDPassResetsTheRoundAndClosesAMootDecision(t *testing.T) {
	s, db, taskID, p1, _, _, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	mustExec(t, db, `UPDATE epic_phases SET tdd_fix_round = 1 WHERE id = ?`, p1)
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}
	if next := s.tddFollowUp(p1, info, tddcheck.Passed(), true); next != tddNextNone {
		t.Fatal("a pass started a fix round")
	}
	if got := tddFixRound(t, db, p1); got != 0 {
		t.Errorf("tdd_fix_round = %d after a pass, want 0", got)
	}
	ds := tddDecisions(t, db, taskID)
	if len(ds) != 1 || ds[0].Status != store.DecisionDecided {
		t.Fatalf("decisions = %+v, want the open one closed by the pass", ds)
	}
}

// A check that did not run, or had nothing to check, starts nothing and asks
// nothing. An `error` starts no fix round either — nothing on the branch was
// judged — but since quality-gates phase 2 it does ask: the gate holds an
// errored phase, and a hold with no decision behind it could not be lifted
// (tdd_hollow_test.go pins that decision's options and text).
func TestTDDFollowUpIgnoresVerdictsItCannotActOn(t *testing.T) {
	s, db, taskID, p1, runner, _, _ := tddFixture(t, tddcheck.Passed())
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		v   tddcheck.Verdict
		ran bool
	}{
		"not run":        {fixableGreen(), false},
		"not-applicable": {tddcheck.NotApplicable("no suites"), true},
	} {
		if next := s.tddFollowUp(p1, info, tc.v, tc.ran); next != tddNextNone {
			t.Errorf("%s: a fix round was asked for", name)
		}
	}
	if n := len(tddDecisions(t, db, taskID)); n != 0 {
		t.Errorf("decisions = %d, want none", n)
	}
	if next := s.tddFollowUp(p1, info, tddcheck.Errored("no temp root"), true); next != tddNextNone {
		t.Error("error: a fix round was asked for")
	}
	if ds := tddDecisions(t, db, taskID); len(ds) != 1 || strings.Join(ds[0].OptionIDs, ",") != "rerun-check,accept" {
		t.Errorf("error: decisions = %+v, want one rerun-check/accept decision", ds)
	}
	if n := runner.specCount(); n != 0 {
		t.Errorf("executor runs = %d, want none", n)
	}
}

// The dependency gate reads the same two facts as the completion gate: a phase
// held on an open test-first decision does not release its dependents, and an
// accepted one does.
func TestDepSatisfiedReadsTheTDDDecision(t *testing.T) {
	s, db, taskID, p1, _, _, _ := tddFixture(t, historyTestsOnly())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	mustExec(t, db, `UPDATE epic_phases SET checkboxes_done = checkboxes_total WHERE id = ?`, p1)
	if ok, err := s.depSatisfied(taskID, 1); err != nil || ok {
		t.Fatalf("failed test-first check, open decision: depSatisfied = (%v, %v), want held", ok, err)
	}
	d := tddDecisions(t, db, taskID)[0]
	if _, err := AnswerTDDDecision(db, taskID, p1, d.DecisionID, GuardAnswer{Option: TDDOptionAccept}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.depSatisfied(taskID, 1); err != nil || !ok {
		t.Fatalf("accepted: depSatisfied = (%v, %v), want satisfied", ok, err)
	}
}

// SC-10: the executor of a test-first phase is told the rule before it makes
// its first commit; a phase that did not opt in, or a project with nothing to
// check, keeps the prompt it always had.
func TestExecutorPromptCarriesTheTestFirstRule(t *testing.T) {
	s, _, _, p1, runner, _, _ := tddFixture(t, tddcheck.Passed())
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	runner.mu.Lock()
	prompt := runner.specs[0].Prompt
	runner.mu.Unlock()
	for _, want := range []string{"TEST-FIRST", "FIRST commit", "**/*_test.go", "fail", "git rebase", "--amend"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt of a test-first phase lacks %q", want)
		}
	}
}

func TestExecutorPromptUnchangedWithoutTheOptIn(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T, db *sql.DB, p1 int64){
		"TDD off": func(t *testing.T, db *sql.DB, p1 int64) { setTDDMode(t, db, p1, TDDOff) },
		"no suites": func(t *testing.T, db *sql.DB, _ int64) {
			mustExec(t, db, `UPDATE projects SET path = ? WHERE id = 1`, t.TempDir())
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, db, _, p1, runner, _, _ := tddFixture(t, tddcheck.Passed())
			setup(t, db, p1)
			if _, err := s.Start(p1, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			runner.mu.Lock()
			prompt := runner.specs[0].Prompt
			runner.mu.Unlock()
			if strings.Contains(prompt, "TEST-FIRST") {
				t.Error("the prompt carries the test-first rule")
			}
		})
	}
	if got := testFirstNote(nil); got != "" {
		t.Errorf("testFirstNote(nil) = %q, want empty — the unchanged prompt depends on it", got)
	}
}

// tddStage reports what it stamped, so the follow-up acts on the same verdict
// the gate will read rather than re-reading the row.
func TestTDDStageReturnsItsVerdict(t *testing.T) {
	s, _, _, p1, _, _, _ := tddFixture(t, fixableGreen())
	info, err := s.loadPhase(p1)
	if err != nil {
		t.Fatal(err)
	}
	v, ran := s.tddStage(p1, info, worktree.Acquired{Path: "/tmp/wt", Branch: "swarm/phase-1", StartPoint: "base1"}, "done")
	if !ran || v.Check != tddcheck.CheckGreen {
		t.Fatalf("tddStage = (%+v, %v), want the stub's verdict and ran", v, ran)
	}
	if _, ran := s.tddStage(p1, info, worktree.Acquired{Path: "/tmp/wt"}, "partial"); ran {
		t.Error("a partial run reports a check that did not run")
	}
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
