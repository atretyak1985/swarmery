package phaserun

// SC-9 (plan 099, AD-9/AD-10): on a plan whose autopilot switch is on, the
// daemon answers an open test-first decision with rerun-check and an open review
// decision with repeat-review by itself — no orchestrated run needed — within
// the per-phase answer budget; it never answers anything that discards commits,
// waives a gate or widens a guard; and once a phase's budget is spent its open
// decision says so, once, and nothing else is opened for it.

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/tddcheck"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// autoAnswerTDDGuard is the guard_json handOverTDD writes for a fixable `green`
// failure whose rounds and re-check are spent.
const autoAnswerTDDGuard = `{"tdd":true,"check":"green","class":"fixable","commit":"abc1234","suite":"go","rounds":2,"verdict":"fail"}`

// autoAnswerTDDQuestion is that decision's question, as tddQuestion words it.
const autoAnswerTDDQuestion = "The test-first check still fails (green) after 2 automatic fix round(s) and 1 automatic re-check: suite go still fails at the branch tip."

// autoAnswerFixture is sweepFixture with the plan's autopilot switch set to
// autopilot, phase 1's failed verdict stamped, and one open fixable test-first
// decision on it. recheck is what the stub checker answers when the daemon's
// re-check runs. No plan run of any mode exists.
func autoAnswerFixture(t *testing.T, autopilot bool, recheck tddcheck.Verdict) (s *Service, db *sql.DB, taskID, p1 int64, stub *stubTDD, d store.Decision) {
	t.Helper()
	s, db, taskID, p1, _, stub = sweepFixture(t, recheck)
	mustExec(t, db, `UPDATE epic_phases SET tdd_verdict = 'fail', tdd_fix_round = ? WHERE id = ?`, maxAutoTDDRounds, p1)
	if err := store.SetPlanAutopilot(db, taskID, autopilot, testEpoch); err != nil {
		t.Fatal(err)
	}
	d, _, err := store.UpsertTDDDecision(db, taskID, p1, autoAnswerTDDQuestion, TDDFixableOptions, autoAnswerTDDGuard, testEpoch)
	if err != nil {
		t.Fatal(err)
	}
	return s, db, taskID, p1, stub, d
}

func decisionNow(t *testing.T, db *sql.DB, taskID int64, decisionID string) store.Decision {
	t.Helper()
	d, err := store.GetTaskDecision(db, taskID, decisionID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func autopilotAnswersOf(t *testing.T, db *sql.DB, phaseID int64) int {
	t.Helper()
	n, err := store.CountAutopilotAnswers(db, phaseID)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// phaseDecisions lists every decision of the plan on phase phaseID.
func phaseDecisions(t *testing.T, db *sql.DB, taskID, phaseID int64) []store.Decision {
	t.Helper()
	all, err := store.ListTaskDecisions(db, taskID)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.Decision
	for _, d := range all {
		if d.PhaseID != nil && *d.PhaseID == phaseID {
			out = append(out, d)
		}
	}
	return out
}

// docLineOf is the doc's `- **D-n** …` line for decisionID, "" when there is none.
func docLineOf(t *testing.T, db *sql.DB, phaseID int64, decisionID string) string {
	t.Helper()
	b, err := os.ReadFile(phaseDocPath(t, db, phaseID))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.Contains(line, "**"+decisionID+"**") {
			return line
		}
	}
	return ""
}

// hookedExistingWt is existingStubWt with a hook that runs as admission checks
// the run branch out — after the pass selected its decision, before it answers.
type hookedExistingWt struct {
	*existingStubWt
	mu        sync.Mutex
	acquired  int
	onAcquire func()
}

func (w *hookedExistingWt) AcquireExisting(repoRoot, projectSlug, taskID string) (worktree.Acquired, error) {
	w.mu.Lock()
	w.acquired++
	hook := w.onAcquire
	w.mu.Unlock()
	if hook != nil {
		hook()
	}
	return w.existingStubWt.AcquireExisting(repoRoot, projectSlug, taskID)
}

// SC-9: the daemon's answer is chosen by kind — rerun-check for a test-first
// decision that offers it, repeat-review for a review decision — and never
// anything else; and whatever it picks, the autopilot policy allows.
func TestDaemonAnswerFor(t *testing.T) {
	stop := func(guard string, options ...string) store.Decision {
		return store.Decision{Source: store.DecisionSourceStop, Status: store.DecisionUndecided, GuardJSON: guard, OptionIDs: options}
	}
	fixable := stop(autoAnswerTDDGuard, TDDFixableOptions...)
	errored := stop(`{"tdd":true,"check":"","class":"","rounds":0,"verdict":"error"}`, TDDErrorOptions...)
	history := stop(`{"tdd":true,"check":"tests-only","class":"history","commit":"deadbee","rounds":0,"verdict":"fail"}`,
		append(append([]string{}, TDDOptions...), QualityOptionRaise)...)
	review := store.Decision{Source: store.DecisionSourceReview, Status: store.DecisionUndecided, GuardJSON: `{}`,
		OptionIDs: []string{ReviewOptionRepeat, ReviewOptionAccept}}
	reviewRaise := review
	reviewRaise.OptionIDs = []string{ReviewOptionRepeat, ReviewOptionAccept, QualityOptionRaise}
	guard := stop(`{}`, GuardOptionAllow, GuardOptionReject)
	conflict := stop(`{"docConflict":true}`, DocConflictOptionTakeRun, DocConflictOptionKeepWorkspace)
	constructive := mdfence.StopOption{ID: "move-assertions", Label: "Move the assertions into the service tree"}
	impossible := autopilotStop(t, mdfence.StopTriggerCriterionImpossible, constructive)
	access := autopilotStop(t, mdfence.StopTriggerAccessError, constructive)

	for _, c := range []struct {
		name string
		d    store.Decision
		// view, when set, replaces AutopilotViewOf(d): a view that disagrees with
		// the policy must not win.
		view *AutopilotView
		want string // "" — the daemon leaves it
	}{
		{name: "a fixable test-first failure", d: fixable, want: TDDOptionRerun},
		{name: "a test-first error", d: errored, want: TDDOptionRerun},
		{name: "a review decision", d: review, want: ReviewOptionRepeat},
		{name: "a review decision that also offers raise-quality", d: reviewRaise, want: ReviewOptionRepeat},
		{name: "a history test-first failure (no rerun-check offered)", d: history},
		{name: "a guard decision", d: guard},
		{name: "a doc-conflict", d: conflict},
		{name: "a criterion-impossible stop", d: impossible},
		{name: "an access-error stop", d: access},
		{name: "a view allowing what the decision does not offer", d: history,
			view: &AutopilotView{Kind: AutopilotKindTDD, Options: []AutopilotOption{{ID: TDDOptionRerun, Allowed: true}}}},
		{name: "a view refusing the re-check", d: fixable,
			view: &AutopilotView{Kind: AutopilotKindTDD, Options: []AutopilotOption{{ID: TDDOptionRerun, Refusal: "no"}}}},
	} {
		v := AutopilotViewOf(c.d)
		if c.view != nil {
			v = *c.view
		}
		got, ok := daemonAnswerFor(v, c.d)
		if ok != (c.want != "") || got != c.want {
			t.Errorf("%s: daemonAnswerFor = (%q, %v), want (%q, %v)", c.name, got, ok, c.want, c.want != "")
			continue
		}
		if !ok {
			continue
		}
		if may, refusal := AutopilotMayAnswer(c.d, got); !may {
			t.Errorf("%s: the daemon picked %q, which the policy refuses: %s", c.name, got, refusal)
		}
		switch got {
		case TDDOptionRelaunch, TDDOptionAccept, TDDOptionOff, ReviewOptionAccept, GuardOptionAllow, QualityOptionRaise, mdfence.StopOptionOther:
			t.Errorf("%s: the daemon answered %q, which is never its answer", c.name, got)
		}
	}
}

func TestAutopilotAnswerPass(t *testing.T) {
	// SC-9: no orchestrated run, autopilot on, one open fixable test-first
	// decision — the daemon answers rerun-check itself, records it in the doc
	// and the budget, and the re-check runs.
	t.Run("answers", func(t *testing.T) {
		s, db, taskID, p1, stub, d := autoAnswerFixture(t, true, tddcheck.Passed())

		answered, err := s.AutopilotAnswerPass(time.Now())
		if err != nil {
			t.Fatalf("AutopilotAnswerPass: %v", err)
		}
		if len(answered) != 1 || answered[0] != d.DecisionID {
			t.Fatalf("answered = %v, want [%s]", answered, d.DecisionID)
		}
		got := decisionNow(t, db, taskID, d.DecisionID)
		if got.Status != store.DecisionDecided || !strings.HasPrefix(got.Answer, TDDAnswerRerun) {
			t.Fatalf("decision = %s %q, want decided %q", got.Status, got.Answer, TDDAnswerRerun)
		}
		line := docLineOf(t, db, p1, d.DecisionID)
		if !strings.Contains(line, TDDAnswerRerun) || !strings.Contains(line, AutopilotNotePrefix+"daemon:") {
			t.Fatalf("doc line = %q, want the re-check answered with an `autopilot: daemon:` note", line)
		}
		as, err := store.ListAutopilotAnswers(db, taskID)
		if err != nil {
			t.Fatal(err)
		}
		if len(as) != 1 || as[0].PhaseID != p1 || as[0].DecisionID != d.DecisionID || as[0].Option != TDDOptionRerun {
			t.Fatalf("autopilot answers = %+v, want one rerun-check on %s", as, d.DecisionID)
		}
		if n := len(stub.reqs); n != 1 {
			t.Fatalf("checks = %d, want 1 — the re-check the answer asked for", n)
		}
		if got := stub.reqs[0].Head; got != fmt.Sprintf("swarm/phase-%d", p1) {
			t.Errorf("re-check head = %q, want the run branch", got)
		}
		if v := tddVerdictOf(t, db, p1); v != tddcheck.VerdictPass {
			t.Errorf("tdd_verdict = %q, want the re-check's pass", v)
		}
		if s.Slots.IsActive(s.slotKey(p1)) {
			t.Error("the phase slot is still held after the re-check")
		}
	})

	// SC-9: the switch is what lets the daemon answer — off, the decision waits.
	t.Run("off", func(t *testing.T) {
		s, db, taskID, p1, stub, d := autoAnswerFixture(t, false, tddcheck.Passed())

		answered, err := s.AutopilotAnswerPass(time.Now())
		if err != nil {
			t.Fatalf("AutopilotAnswerPass: %v", err)
		}
		if len(answered) != 0 {
			t.Fatalf("answered = %v, want none with autopilot off", answered)
		}
		if got := decisionNow(t, db, taskID, d.DecisionID); got.Status != store.DecisionUndecided || got.Question != autoAnswerTDDQuestion {
			t.Fatalf("decision = %s %q, want untouched", got.Status, got.Question)
		}
		if n := autopilotAnswersOf(t, db, p1); n != 0 {
			t.Fatalf("autopilot answers = %d, want 0", n)
		}
		if n := len(stub.reqs); n != 0 {
			t.Fatalf("checks = %d, want 0", n)
		}
	})

	// SC-9: an archived plan is not answered for, whatever its switch says.
	t.Run("archived", func(t *testing.T) {
		s, db, taskID, p1, stub, d := autoAnswerFixture(t, true, tddcheck.Passed())
		mustExec(t, db, `UPDATE tasks SET archived_at = ? WHERE id = ?`, testEpoch, taskID)

		if answered, err := s.AutopilotAnswerPass(time.Now()); err != nil || len(answered) != 0 {
			t.Fatalf("AutopilotAnswerPass = %v, %v, want nothing answered", answered, err)
		}
		if got := decisionNow(t, db, taskID, d.DecisionID); got.Status != store.DecisionUndecided {
			t.Fatalf("decision = %s, want undecided", got.Status)
		}
		if n := autopilotAnswersOf(t, db, p1); n != 0 || len(stub.reqs) != 0 {
			t.Fatalf("answers = %d, checks = %d, want 0 and 0", n, len(stub.reqs))
		}
	})

	// SC-9 / AD-10: a spent budget gets no 4th answer; the open decision says
	// so once, however many passes see it, and nothing else is opened.
	t.Run("budget", func(t *testing.T) {
		s, db, taskID, p1, stub, d := autoAnswerFixture(t, true, tddcheck.Passed())
		for i := 0; i < AutopilotMaxAnswersPerPhase; i++ {
			if err := store.InsertAutopilotAnswer(db, store.AutopilotAnswer{
				TaskID: taskID, PhaseID: p1, DecisionID: fmt.Sprintf("D-%d", 100+i), Option: TDDOptionRerun,
				Note: "an earlier answer", CreatedAt: testEpoch,
			}); err != nil {
				t.Fatal(err)
			}
		}

		for pass := 1; pass <= 2; pass++ {
			answered, err := s.AutopilotAnswerPass(time.Now())
			if err != nil {
				t.Fatalf("pass %d: %v", pass, err)
			}
			if len(answered) != 0 {
				t.Fatalf("pass %d answered %v, want nothing — the budget is spent", pass, answered)
			}
		}
		if n := autopilotAnswersOf(t, db, p1); n != AutopilotMaxAnswersPerPhase {
			t.Fatalf("autopilot answers = %d, want still %d", n, AutopilotMaxAnswersPerPhase)
		}
		got := decisionNow(t, db, taskID, d.DecisionID)
		const prefix = "Autopilot spent its 3 answers on this phase — "
		if got.Status != store.DecisionUndecided {
			t.Fatalf("decision = %s %q, want still open for the operator", got.Status, got.Answer)
		}
		if !strings.HasPrefix(got.Question, prefix) || strings.Count(got.Question, "Autopilot spent its") != 1 {
			t.Fatalf("question = %q, want it to start %q exactly once", got.Question, prefix)
		}
		if !strings.Contains(got.Question, autoAnswerTDDQuestion) {
			t.Errorf("question = %q lost what it asked", got.Question)
		}
		if ds := phaseDecisions(t, db, taskID, p1); len(ds) != 1 {
			t.Fatalf("decisions on the phase = %+v, want the one open decision and nothing else", ds)
		}
		if n := len(stub.reqs); n != 0 {
			t.Fatalf("checks = %d, want 0", n)
		}
	})

	// SC-9: the orchestrator (or the operator) answers the same decision while
	// the daemon is admitting its re-check: the daemon's answer is dropped, the
	// admitted re-check never runs, and nothing counts against the budget.
	t.Run("race", func(t *testing.T) {
		s, db, taskID, p1, stub, d := autoAnswerFixture(t, true, tddcheck.Passed())
		const theirs = TDDAnswerRerun + " — autopilot: the orchestrator answered first"
		hw := &hookedExistingWt{existingStubWt: s.Wt.(*existingStubWt)}
		hw.onAcquire = func() {
			if ok, err := store.DecideDecision(db, d.ID, theirs, testEpoch); err != nil || !ok {
				t.Errorf("deciding the decision under the daemon's admission: %v, %v", ok, err)
			}
		}
		s.Wt = hw

		answered, err := s.AutopilotAnswerPass(time.Now())
		if err != nil {
			t.Fatalf("AutopilotAnswerPass: %v", err)
		}
		if hw.acquired != 1 {
			t.Fatalf("admissions = %d, want 1 — the race is between admission and answer", hw.acquired)
		}
		if len(answered) != 0 {
			t.Fatalf("answered = %v, want none — the decision was answered meanwhile", answered)
		}
		if got := decisionNow(t, db, taskID, d.DecisionID); got.Status != store.DecisionDecided || got.Answer != theirs {
			t.Fatalf("decision = %s %q, want the first answer kept", got.Status, got.Answer)
		}
		if n := autopilotAnswersOf(t, db, p1); n != 0 {
			t.Fatalf("autopilot answers = %d, want 0", n)
		}
		if n := len(stub.reqs); n != 0 {
			t.Fatalf("checks = %d, want 0 — the admitted re-check is aborted", n)
		}
		if s.Slots.IsActive(s.slotKey(p1)) {
			t.Error("the aborted admission still holds the phase slot")
		}
	})

	// SC-9: a review decision is answered repeat-review the same way, and the
	// review runs again.
	t.Run("review", func(t *testing.T) {
		db, taskID, p1, _ := fixture(t)
		setReviewMode(t, db, p1, "on")
		mustExec(t, db, `UPDATE epic_phases SET run_state='done', run_branch=?, run_start_point='start-sha', review_fix_round=? WHERE id=?`,
			fmt.Sprintf("swarm/phase-%d", p1), maxAutoReviewRounds, p1)
		s := newTestService(db, &stubRunner{}, &stubWt{})
		s.Wt = &existingStubWt{stubWt: s.Wt.(*stubWt)}
		s.Git = &stubGit{head: stubBranchTip}
		rv := &fakeReviewer{outputs: []string{reviewerOutput("PASS", "[]")}}
		s.Review = rv
		s.treeFingerprint = func(string) (string, error) { return "tree-1", nil }
		if err := store.SetPlanAutopilot(db, taskID, true, testEpoch); err != nil {
			t.Fatal(err)
		}
		d, _, err := store.UpsertReviewDecision(db, taskID, p1,
			"Review round 2 did not settle: review-incomplete: reviewer-timed-out. Repeat the review or accept it as is?",
			[]string{ReviewOptionRepeat, ReviewOptionAccept}, testEpoch)
		if err != nil {
			t.Fatal(err)
		}

		answered, err := s.AutopilotAnswerPass(time.Now())
		if err != nil {
			t.Fatalf("AutopilotAnswerPass: %v", err)
		}
		if len(answered) != 1 || answered[0] != d.DecisionID {
			t.Fatalf("answered = %v, want [%s]", answered, d.DecisionID)
		}
		got := decisionNow(t, db, taskID, d.DecisionID)
		if got.Status != store.DecisionDecided || !strings.HasPrefix(got.Answer, ReviewAnswerRepeat) {
			t.Fatalf("decision = %s %q, want decided %q", got.Status, got.Answer, ReviewAnswerRepeat)
		}
		if line := docLineOf(t, db, p1, d.DecisionID); !strings.Contains(line, AutopilotNotePrefix+"daemon:") {
			t.Fatalf("doc line = %q, want an `autopilot: daemon:` note", line)
		}
		as, err := store.ListAutopilotAnswers(db, taskID)
		if err != nil {
			t.Fatal(err)
		}
		if len(as) != 1 || as[0].Option != ReviewOptionRepeat {
			t.Fatalf("autopilot answers = %+v, want one repeat-review", as)
		}
		if n := len(rv.calls()); n != 1 {
			t.Fatalf("reviews = %d, want 1 — the repeat the answer asked for", n)
		}
	})
}

// SC-9: a decision raised inside a run's flow is answered when that flow ends,
// not on the next tick; each re-check that fails again opens the next decision,
// which the daemon answers too, until the budget is spent — then the last
// decision says so and stays the operator's.
func TestAutopilotAnswersWithoutATick(t *testing.T) {
	s, db, taskID, p1, runner, stub := sweepFixture(t, greenFailAt("tipX"))
	mustExec(t, db, `UPDATE epic_phases SET tdd_fix_round = ? WHERE id = ?`, maxAutoTDDRounds, p1)
	if err := store.SetPlanAutopilot(db, taskID, true, testEpoch); err != nil {
		t.Fatal(err)
	}

	// The sweep's check fails, its one automatic re-check fails at the same tip
	// (SC-8), and the hand-over opens the first decision — inside the re-check's
	// slot. Nothing below calls the answer pass by hand.
	if _, err := s.TDDSweep(time.Now()); err != nil {
		t.Fatalf("TDDSweep: %v", err)
	}

	if n := autopilotAnswersOf(t, db, p1); n != AutopilotMaxAnswersPerPhase {
		t.Fatalf("autopilot answers = %d, want %d — one per decision until the budget is spent", n, AutopilotMaxAnswersPerPhase)
	}
	if n := len(stub.reqs); n != 2+AutopilotMaxAnswersPerPhase {
		t.Fatalf("checks = %d, want %d (the check, its automatic re-check, one per answer)", n, 2+AutopilotMaxAnswersPerPhase)
	}
	ds := tddDecisions(t, db, taskID)
	if len(ds) != AutopilotMaxAnswersPerPhase+1 {
		t.Fatalf("test-first decisions = %d, want %d", len(ds), AutopilotMaxAnswersPerPhase+1)
	}
	for _, d := range ds[:AutopilotMaxAnswersPerPhase] {
		if d.Status != store.DecisionDecided || !strings.HasPrefix(d.Answer, TDDAnswerRerun) ||
			!strings.Contains(d.Answer, AutopilotNotePrefix+"daemon:") {
			t.Errorf("%s = %s %q, want answered rerun-check by the daemon", d.DecisionID, d.Status, d.Answer)
		}
	}
	last := ds[len(ds)-1]
	if last.Status != store.DecisionUndecided || !strings.HasPrefix(last.Question, "Autopilot spent its 3 answers on this phase — ") {
		t.Fatalf("last decision = %s %q, want open and saying the budget is spent", last.Status, last.Question)
	}
	if n := runner.specCount(); n != 0 {
		t.Errorf("executor runs = %d, want 0 — the daemon's answers never start an executor", n)
	}
	if s.Slots.IsActive(s.slotKey(p1)) {
		t.Error("the phase slot is still held")
	}
}
