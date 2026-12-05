package phaserun

import (
	"errors"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

const accessReason = "AWS SSO session expired and the prod DB is not reachable from the sandbox"

const accessPR = "https://github.com/acme/widgets/pull/114"

// accessStop is an access-error stop with one need of each kind.
const accessStop = "kind: stop\ntrigger: access-error\nreason: " + accessReason + "\n" +
	"needs:\n" +
	"  - kind: login\n    label: AWS SSO login for the billing account\n    command: aws sso login --profile billing-prod\n" +
	"  - kind: operator-check\n    label: Confirm max_connections on the prod DB\n" +
	"  - kind: external\n    label: PR 114 merged\n    ref: " + accessPR + "\n" +
	"options:\n  - id: wait-for-access\n    label: I will restore the access\n    consequence: the next run repeats the checks\n" +
	"  - id: drop-checks\n    label: Skip these checks\n    consequence: the criteria stay open\n"

func TestAccessNeedsStoredOnTheStop(t *testing.T) {
	s, r, _, taskID, p1, _ := stopService(t)
	blockWithStop(t, s, r, p1, accessStop)
	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	st := StopOf(d)
	if st == nil || st.Trigger != mdfence.StopTriggerAccessError || len(st.Needs) != 3 {
		t.Fatalf("stop = %+v", st)
	}
	if n := st.Needs[0]; n.Kind != mdfence.StopNeedLogin || n.Command != "aws sso login --profile billing-prod" || n.Done() {
		t.Errorf("need 0 = %+v", n)
	}
	if n := st.Needs[2]; n.Kind != mdfence.StopNeedExternal || n.Ref != accessPR || n.Done() {
		t.Errorf("need 2 = %+v", n)
	}
}

func TestMarkNeedErrorsAndIdempotency(t *testing.T) {
	s, r, _, taskID, p1, _ := stopService(t)
	blockWithStop(t, s, r, p1, accessStop)
	at := answerAt(t)

	if _, err := MarkNeed(s.DB, taskID, p1, "D-9", 0, "", at); !errors.Is(err, ErrDecisionNotFound) {
		t.Errorf("unknown decision: %v, want ErrDecisionNotFound", err)
	}
	if _, err := MarkNeed(s.DB, taskID, p1+1000, "D-1", 0, "", at); !errors.Is(err, ErrDecisionNotFound) {
		t.Errorf("other phase: %v, want ErrDecisionNotFound", err)
	}
	for _, idx := range []int{-1, 3} {
		if _, err := MarkNeed(s.DB, taskID, p1, "D-1", idx, "", at); !errors.Is(err, ErrNeedNotFound) {
			t.Errorf("index %d: %v, want ErrNeedNotFound", idx, err)
		}
	}
	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 1, "  \n ", at); !errors.Is(err, ErrNeedNoteRequired) {
		t.Errorf("check without note: %v, want ErrNeedNoteRequired", err)
	}
	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 1, strings.Repeat("n", MaxNeedNoteLen+1), at); !errors.Is(err, ErrNeedNoteTooLong) {
		t.Errorf("long note: %v, want ErrNeedNoteTooLong", err)
	}

	d, err := MarkNeed(s.DB, taskID, p1, "D-1", 0, "", at)
	if err != nil {
		t.Fatal(err)
	}
	first := StopOf(d).Needs[0]
	if !first.Done() || first.DoneBy != NeedDoneByOperator || d.Status != store.DecisionUndecided {
		t.Fatalf("after the first mark: need %+v, status %q", first, d.Status)
	}
	// A second mark of the same need changes nothing.
	d2, err := MarkNeed(s.DB, taskID, p1, "D-1", 0, "", at.Add(5*60e9))
	if err != nil {
		t.Fatal(err)
	}
	if again := StopOf(d2).Needs[0]; again != first {
		t.Errorf("re-mark changed the need: %+v → %+v", first, again)
	}

	// The operator answers the stop by hand: an open need can no longer be marked,
	// a done one is still an idempotent 200.
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: "drop-checks"}, at); err != nil {
		t.Fatal(err)
	}
	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 1, "seen", at); !errors.Is(err, ErrDecisionClosed) {
		t.Errorf("open need on a closed decision: %v, want ErrDecisionClosed", err)
	}
	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 0, "", at); err != nil {
		t.Errorf("done need on a closed decision: %v, want nil", err)
	}
}

// A need on a decision that is not an agent's stop (a guard decision) is not
// found.
func TestMarkNeedOnGuardDecision(t *testing.T) {
	s, _, _, taskID, p1, _ := stopService(t)
	if _, _, err := store.UpsertStopDecision(s.DB, taskID, p1, "q", GuardOptions, "{}", testEpoch); err != nil {
		t.Fatal(err)
	}
	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 0, "", answerAt(t)); !errors.Is(err, ErrNeedNotFound) {
		t.Fatalf("guard decision: %v, want ErrNeedNotFound", err)
	}
}

// The last need closed answers the stop access-restored: the D-n line lists what
// was done, and the next run's prompt carries it — the operator-check's note
// included.
func TestMarkNeedLastOneAnswersAccessRestored(t *testing.T) {
	s, r, wt, taskID, p1, docPath := stopService(t)
	blockWithStop(t, s, r, p1, accessStop)
	at := answerAt(t)

	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 0, "", at); err != nil {
		t.Fatal(err)
	}
	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 1, "max_connections=500,\nengine 16.4", at); err != nil {
		t.Fatal(err)
	}
	needs, err := OpenExternalNeeds(s.DB)
	if err != nil || len(needs) != 1 || needs[0].Index != 2 || needs[0].Ref != accessPR || needs[0].PhaseID != p1 {
		t.Fatalf("open external needs = %+v, %v", needs, err)
	}
	// A stale listing (another ref) marks nothing.
	if changed, err := MarkNeedByProvider(s.DB, needs[0].DecisionRowID, 2, "https://github.com/acme/other/pull/1", at); err != nil || changed {
		t.Fatalf("stale ref: changed=%v err=%v", changed, err)
	}
	changed, err := MarkNeedByProvider(s.DB, needs[0].DecisionRowID, 2, accessPR, at)
	if err != nil || !changed {
		t.Fatalf("provider mark: changed=%v err=%v", changed, err)
	}
	if again, err := MarkNeedByProvider(s.DB, needs[0].DecisionRowID, 2, accessPR, at); err != nil || again {
		t.Fatalf("second provider mark: changed=%v err=%v", again, err)
	}
	if left, _ := OpenExternalNeeds(s.DB); len(left) != 0 {
		t.Fatalf("open external needs after the merge = %+v", left)
	}

	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	wantAnswer := "access-restored: login «AWS SSO login for the billing account» done; " +
		"check «Confirm max_connections on the prod DB»: max_connections=500, engine 16.4; external «PR 114 merged» merged"
	if d.Status != store.DecisionDecided || d.Answer != wantAnswer {
		t.Fatalf("decision = %q %q, want decided %q", d.Status, d.Answer, wantAnswer)
	}
	if st := StopOf(d); st.Needs[2].DoneBy != NeedDoneByProvider {
		t.Errorf("external need = %+v, want doneBy provider", st.Needs[2])
	}
	doc := readFileT(t, docPath)
	if line := "- **D-1** (stop: access-error) — " + accessReason + " → " + wantAnswer; !strings.Contains(doc, line+"\n") {
		t.Fatalf("doc lacks %q:\n%s", line, doc)
	}

	// The re-run is admitted (the answer changed the doc) and its prompt carries
	// the decision with the operator's note.
	wt.stubWt.mu.Lock()
	wt.stubWt.reclaimAhead = 1
	wt.stubWt.mu.Unlock()
	r.mu.Lock()
	r.runFn = func(spec RunSpec) (*Run, error) {
		tickEveryPhaseDoc(s.DB)
		seedTranscript(t, s.DB, spec.SessionUUID, "Checked with the access in place.\n\nPHASE DONE")
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	r.mu.Unlock()
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("re-run after access-restored: %v", err)
	}
	r.mu.Lock()
	prompt := r.specs[len(r.specs)-1].Prompt
	r.mu.Unlock()
	if want := "- Decision D-1: " + wantAnswer + " — answers your earlier stop (access-error): " + accessReason; !strings.Contains(prompt, want) {
		t.Errorf("re-run prompt lacks %q", want)
	}
}

// A re-raised stop with the same needs keeps what the operator already marked.
func TestRaiseStopDecisionCarriesDoneNeeds(t *testing.T) {
	s, r, _, taskID, p1, _ := stopService(t)
	blockWithStop(t, s, r, p1, accessStop)
	if _, err := MarkNeed(s.DB, taskID, p1, "D-1", 1, "seen it", answerAt(t)); err != nil {
		t.Fatal(err)
	}
	st, err := mdfence.ParseStop(stopOutput(accessStop))
	if err != nil {
		t.Fatal(err)
	}
	st.Needs[0].Label = "a different login"
	s.raiseStopDecision(p1, phaseInfo{WorkspaceTaskID: taskID}, st, GuardResult{}, nil)
	d, err := store.GetTaskDecision(s.DB, taskID, "D-1")
	if err != nil {
		t.Fatal(err)
	}
	needs := StopOf(d).Needs
	if needs[0].Done() || needs[2].Done() {
		t.Errorf("open needs became done: %+v", needs)
	}
	if !needs[1].Done() || needs[1].Note != "seen it" {
		t.Errorf("the marked check was not carried: %+v", needs[1])
	}
}

func TestAccessRestoredAnswerOperatorExternal(t *testing.T) {
	got := accessRestoredAnswer([]AccessNeed{
		{Kind: mdfence.StopNeedExternal, Label: "PR 1", DoneAt: "x", DoneBy: NeedDoneByOperator},
		{Kind: mdfence.StopNeedOperatorCheck, Label: "c", DoneAt: "x"},
		{Kind: "odd", Label: "o", DoneAt: "x"},
	})
	if want := "access-restored: external «PR 1» done; check «c» done; odd «o» done"; got != want {
		t.Fatalf("answer = %q, want %q", got, want)
	}
	if allNeedsDone(nil) {
		t.Error("allNeedsDone(nil) = true")
	}
}
