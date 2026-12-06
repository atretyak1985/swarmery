package phaserun

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/decide"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// Every stop is a decision (SC-4): a run that stops without a readable `kind:
// stop` block — a bare sentinel, a refusal, a block that does not parse, a
// question asked in prose — raises a synthesized criterion-impossible stop with
// the daemon's hand-over and split-off, flagged stop_unstructured.

// unreadableStop is a `kind: stop` block whose options are not a list: ParseStop
// refuses it.
const unreadableStop = "```yaml\nkind: stop\ntrigger: criterion-impossible\nreason: x\noptions: not-a-list\n```\n"

func TestSynthesizeStop(t *testing.T) {
	long := strings.Repeat("слово ", 100) // 600 runes
	for _, c := range []struct {
		name, text, state, reason string
		want                      string // exact reason, or a prefix when prefix is set
		prefix                    bool
	}{
		{name: "sentinel", text: "I read the callback code.\n\nPHASE BLOCKED: the vendor sandbox is down\n",
			state: "blocked", reason: "the vendor sandbox is down", want: "the vendor sandbox is down"},
		{name: "sentinel wins over refusal", text: "PHASE BLOCKED: the migration slot is taken",
			state: "blocked", reason: "the migration slot is taken", want: "the migration slot is taken"},
		{name: "refusal", text: "", state: "blocked", reason: "safeguard refusal (cyber)",
			want: "модель відмовилась продовжувати: safeguard refusal (cyber)"},
		{name: "refusal with prose", text: "I can't help with that part.", state: "blocked",
			reason: "safeguard refusal (no category reported)",
			want:   "модель відмовилась продовжувати: safeguard refusal (no category reported)"},
		{name: "unreadable block", text: "I stopped.\n\n" + unreadableStop + "\nPHASE BLOCKED: criterion-impossible",
			state: "blocked", reason: "criterion-impossible", want: "criterion-impossible"},
		{name: "question", text: "This needs a paid API key.\n\nIt will cost money — should I go ahead?",
			state: "partial", reason: "the run asked the operator a question (classifier 0.95): 1 of 2 criteria ticked — needs operator",
			want: "This needs a paid API key. It will cost money — should I go ahead?"},
		{name: "D1 blocked", text: "I cannot reach the staging database.", state: "blocked",
			reason: "classifier: the run reads as blocked (0.95) with 1 of 2 criteria ticked",
			want:   "I cannot reach the staging database."},
		{name: "no text", text: "", state: "blocked", reason: "classifier: the run reads as blocked",
			want: "classifier: the run reads as blocked"},
		{name: "nothing at all", state: "partial", want: "Запуск зупинився (partial) і не сказав чому."},
		{name: "long question is clipped", text: long + "?", state: "partial", want: strings.TrimSpace(string([]rune(long)[:maxSynthReason-1])) + "…"},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := synthesizeStop(c.text, c.state, c.reason)
			if st.Trigger != mdfence.StopTriggerCriterionImpossible {
				t.Errorf("trigger = %q, want criterion-impossible", st.Trigger)
			}
			if !reflect.DeepEqual(st.Flags, []string{mdfence.LintStopUnstructured}) {
				t.Errorf("flags = %q, want stop_unstructured", st.Flags)
			}
			if len(st.Options) != 0 || len(st.Criteria) != 0 || len(st.Paths) != 0 || len(st.Needs) != 0 {
				t.Errorf("stop = %+v, want no options, criteria, paths or needs", st)
			}
			if st.Reason != c.want {
				t.Errorf("reason = %q, want %q", st.Reason, c.want)
			}
			if strings.ContainsAny(st.Reason, "\r\n") || len([]rune(st.Reason)) > maxSynthReason {
				t.Errorf("reason %q is not one line of at most %d runes", st.Reason, maxSynthReason)
			}
		})
	}
}

// blockPlain runs p1 once; the executor's reply is text and the run settles
// blocked (stopReason, when set, is the last turn's API stop_reason).
func blockPlain(t *testing.T, s *Service, r *stubRunner, p1 int64, text, stopReason string) {
	t.Helper()
	r.mu.Lock()
	r.runFn = func(spec RunSpec) (*Run, error) {
		seedTranscript(t, s.DB, spec.SessionUUID, text)
		if stopReason != "" {
			setStopReason(t, s.DB, spec.SessionUUID, stopReason)
		}
		return &Run{SessionUUID: spec.SessionUUID, ExitCode: 0}, nil
	}
	r.mu.Unlock()
	if _, err := s.Start(p1, "", ""); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if state, _, _, runErr := phaseRow(t, s.DB, p1); state != "blocked" {
		t.Fatalf("run_state = %q (%q), want blocked (premise)", state, runErr.String)
	}
}

func setStopReason(t *testing.T, db *sql.DB, uuid, reason string) {
	t.Helper()
	if _, err := db.Exec(`UPDATE turns SET stop_reason=?
		WHERE session_id=(SELECT id FROM sessions WHERE session_uuid=?)`, reason, uuid); err != nil {
		t.Fatalf("stop_reason: %v", err)
	}
}

// onlyStopDecision is the task's one decision, which must be an undecided stop.
func onlyStopDecision(t *testing.T, db *sql.DB, taskID, p1 int64) (store.Decision, *StopPayload) {
	t.Helper()
	ds, err := store.ListTaskDecisions(db, taskID)
	if err != nil || len(ds) != 1 {
		t.Fatalf("decisions = %+v, %v; want exactly one", ds, err)
	}
	d := ds[0]
	if d.Source != store.DecisionSourceStop || d.Status != store.DecisionUndecided || d.PhaseID == nil || *d.PhaseID != p1 {
		t.Fatalf("decision = %+v, want an undecided stop on phase %d", d, p1)
	}
	st := StopOf(d)
	if st == nil {
		t.Fatal("the decision carries no stop")
	}
	return d, st
}

// ciOpen are ciPhaseDoc's open executable criteria: what an unstructured stop
// is about.
var ciOpen = []string{"`go vet ./...` is clean", "check the production console by hand", "confirm the vendor sandbox accepts the callback"}

// A blocked run with a plain sentinel raises exactly one undecided stop
// decision offering the daemon's hand-over and split-off on every open
// executable criterion; a second block of the same phase refreshes it.
func TestUnstructuredStopRaisesOneDecisionAndRefreshesIt(t *testing.T) {
	t.Setenv(blockedCooldownEnv, "0") // the second run repeats the unchanged block
	s, r, taskID, p1, _ := ciService(t)

	blockPlain(t, s, r, p1, "I read the callback code.\n\nPHASE BLOCKED: the vendor sandbox is down", "")
	d, st := onlyStopDecision(t, s.DB, taskID, p1)
	want := []string{mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff}
	if !reflect.DeepEqual(d.OptionIDs, want) {
		t.Fatalf("option ids = %q, want %q", d.OptionIDs, want)
	}
	if d.DecisionID != "D-1" || d.Question != "the vendor sandbox is down" {
		t.Errorf("decision %s question = %q", d.DecisionID, d.Question)
	}
	if st.Trigger != mdfence.StopTriggerCriterionImpossible || !reflect.DeepEqual(st.Criteria, ciOpen) ||
		!reflect.DeepEqual(st.Flags, []string{mdfence.LintStopUnstructured}) {
		t.Fatalf("stop = %+v", st)
	}
	if opts := StopOptionsOf(d.GuardJSON); len(opts) != 2 || opts[0] != stopHandOverOption || opts[1] != stopSplitOffOption {
		t.Fatalf("card options = %+v, want the daemon's hand-over and split-off", opts)
	}

	blockPlain(t, s, r, p1, "PHASE BLOCKED: the vendor sandbox is still down", "")
	d2, _ := onlyStopDecision(t, s.DB, taskID, p1)
	if d2.DecisionID != "D-1" || d2.ID != d.ID || d2.Question != "the vendor sandbox is still down" {
		t.Fatalf("second block: %s %q, want D-1 refreshed with the new reason", d2.DecisionID, d2.Question)
	}

	// `other` answers it, like any stop.
	if _, err := AnswerGuardDecision(s.DB, taskID, p1, "D-1", GuardAnswer{Option: mdfence.StopOptionOther, Note: "use the mock"}, answerAt(t)); err != nil {
		t.Fatalf("answer other: %v", err)
	}
}

// A refused run (stop_reason refusal, no sentinel) raises the stop with the
// refusal as its reason.
func TestUnstructuredStopOnRefusal(t *testing.T) {
	s, r, taskID, p1, _ := ciService(t)
	blockPlain(t, s, r, p1, "I can't help with that.", "refusal")
	d, st := onlyStopDecision(t, s.DB, taskID, p1)
	if !strings.HasPrefix(d.Question, "модель відмовилась продовжувати: safeguard refusal (") {
		t.Errorf("question = %q, want the refusal", d.Question)
	}
	if len(st.Criteria) != len(ciOpen) || len(d.OptionIDs) != 2 {
		t.Errorf("stop = %+v options %q", st, d.OptionIDs)
	}
}

// A blocked run whose stop block does not parse raises the stop anyway: the
// sentinel's reason, then the parse error.
func TestUnstructuredStopOnUnreadableBlock(t *testing.T) {
	s, r, taskID, p1, _ := ciService(t)
	blockPlain(t, s, r, p1, "I stopped.\n\n"+unreadableStop+"\nPHASE BLOCKED: criterion-impossible", "")
	d, st := onlyStopDecision(t, s.DB, taskID, p1)
	if !strings.HasPrefix(d.Question, "criterion-impossible (блок kind: stop не читається: ") || strings.Contains(d.Question, "\n") {
		t.Errorf("question = %q, want the sentinel's reason and the parse error", d.Question)
	}
	if !reflect.DeepEqual(st.Flags, []string{mdfence.LintStopUnstructured}) || !reflect.DeepEqual(d.OptionIDs,
		[]string{mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff}) {
		t.Errorf("stop flags %q options %q", st.Flags, d.OptionIDs)
	}
}

// A partial run D1 read as asking the operator a question raises the stop (the
// run stays partial); one D1 was merely unsure about raises nothing.
func TestUnstructuredStopOnAskedPartial(t *testing.T) {
	for _, c := range []struct {
		name  string
		a     decide.Answer
		raise bool
	}{
		{"question", decide.Answer{Value: decide.D1Question, Confidence: 0.95, Calibrated: true}, true},
		{"unsure", decide.Answer{Value: decide.D1Report, Confidence: 0.4, Calibrated: true}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, p1, _ := runWithD1(t, d1Engine(decide.ModeActive, c.a, nil))
			if state, _, _, runErr := phaseRow(t, db, p1); state != "partial" {
				t.Fatalf("run_state = %q (%q), want partial (premise)", state, runErr.String)
			}
			var taskID int64
			if err := db.QueryRow(`SELECT workspace_task_id FROM epic_phases WHERE id=?`, p1).Scan(&taskID); err != nil {
				t.Fatal(err)
			}
			if !c.raise {
				if ds, _ := store.ListTaskDecisions(db, taskID); len(ds) != 0 {
					t.Fatalf("decisions = %+v, want none for an unsure classifier", ds)
				}
				return
			}
			d, st := onlyStopDecision(t, db, taskID, p1)
			if d.Question != "I finished the first criterion. Should I continue with the second?" {
				t.Errorf("question = %q, want the run's question", d.Question)
			}
			if !reflect.DeepEqual(st.Criteria, []string{"b"}) ||
				!reflect.DeepEqual(d.OptionIDs, []string{mdfence.StopOptionHandOver, mdfence.StopOptionSplitOff}) {
				t.Errorf("stop criteria %q options %q", st.Criteria, d.OptionIDs)
			}
		})
	}
}
