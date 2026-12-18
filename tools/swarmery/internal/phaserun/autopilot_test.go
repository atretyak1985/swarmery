package phaserun

import (
	"encoding/json"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

func autopilotStop(t *testing.T, trigger string, opts ...mdfence.StopOption) store.Decision {
	t.Helper()
	raw, err := json.Marshal(stopRecord{Stop: &StopPayload{
		Trigger: trigger, Reason: "r", Options: opts, Criteria: []string{"a criterion"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return store.Decision{Source: store.DecisionSourceStop, Status: store.DecisionUndecided, GuardJSON: string(raw)}
}

func TestAutopilotMayAnswer(t *testing.T) {
	rewrite := mdfence.StopOption{ID: "move-assertions", Label: "Add the four test files to TDD allow so their assertions move to the service tree"}
	del := mdfence.StopOption{ID: "legacy-tests", Label: "Allow deleting the 12 legacy-location tests without rewriting them"}
	skip := mdfence.StopOption{ID: "leave-it", Label: "Залишити як є", Consequence: "критерій буде пропущено"}
	impossible := autopilotStop(t, mdfence.StopTriggerCriterionImpossible, rewrite, del, skip)
	access := autopilotStop(t, mdfence.StopTriggerAccessError, rewrite)
	protected := autopilotStop(t, mdfence.StopTriggerProtectedPath, rewrite)
	guard := store.Decision{Source: store.DecisionSourceStop, GuardJSON: `{}`}
	tdd := store.Decision{Source: store.DecisionSourceStop, GuardJSON: `{"tdd":true}`,
		OptionIDs: []string{TDDOptionRelaunch, TDDOptionAccept, TDDOptionOff, QualityOptionRaise}}
	tddFixable := store.Decision{Source: store.DecisionSourceStop, GuardJSON: `{"tdd":true}`, OptionIDs: TDDFixableOptions}
	review := store.Decision{Source: store.DecisionSourceReview, GuardJSON: `{}`,
		OptionIDs: []string{ReviewOptionRepeat, ReviewOptionAccept}}
	conflict := store.Decision{Source: store.DecisionSourceStop, GuardJSON: `{"docConflict":true}`,
		OptionIDs: []string{DocConflictOptionTakeRun, DocConflictOptionKeepWorkspace}}

	for _, c := range []struct {
		name   string
		d      store.Decision
		option string
		want   bool
	}{
		{"an agent's constructive option", impossible, "move-assertions", true},
		{"an agent's option that deletes", impossible, "legacy-tests", false},
		{"an agent's option whose consequence skips", impossible, "leave-it", false},
		{"hand-over", impossible, mdfence.StopOptionHandOver, true},
		{"split-off", impossible, mdfence.StopOptionSplitOff, true},
		{"its own instruction", impossible, " Other ", true},
		{"an option nobody offered", impossible, "made-up", false},
		{"access-error is the operator's", access, "move-assertions", false},
		{"access-error takes no instruction", access, mdfence.StopOptionOther, false},
		{"protected-path is the operator's", protected, "move-assertions", false},
		{"a guard decision is never widened", guard, GuardOptionAllow, false},
		{"a guard decision may be rejected", guard, GuardOptionReject, true},
		{"a guard decision takes no instruction", guard, mdfence.StopOptionOther, false},
		{"test-first relaunch", tdd, TDDOptionRelaunch, true},
		{"test-first accept waives the gate", tdd, TDDOptionAccept, false},
		{"test-first off waives the gate", tdd, TDDOptionOff, false},
		{"raise-quality is the operator's", tdd, QualityOptionRaise, false},
		{"a re-check the decision does not offer", tdd, TDDOptionRerun, false},
		{"a re-check of a fixable failure", tddFixable, TDDOptionRerun, true},
		{"a fixable failure is still not waived", tddFixable, TDDOptionAccept, false},
		{"repeat the review", review, ReviewOptionRepeat, true},
		{"accept the review as is", review, ReviewOptionAccept, false},
		{"a doc conflict, either way", conflict, DocConflictOptionTakeRun, false},
	} {
		got, refusal := AutopilotMayAnswer(c.d, c.option)
		if got != c.want {
			t.Errorf("%s: may answer %q = %v (%s), want %v", c.name, c.option, got, refusal, c.want)
		}
		if !got && refusal == "" {
			t.Errorf("%s: refused %q without a reason", c.name, c.option)
		}
	}
}

// A guard finding that rides on a stop keeps the guard's verdicts: reject is
// open, allow is not.
func TestAutopilotViewOfStopWithGuardFinding(t *testing.T) {
	raw, err := json.Marshal(stopRecord{
		GuardResult: GuardResult{HasGuard: true, ProtectedChanged: []string{"a/b_test.go"}, ProtectedPaths: []string{"a/**"}},
		Stop:        &StopPayload{Trigger: mdfence.StopTriggerOutOfScope, Reason: "r"},
	})
	if err != nil {
		t.Fatal(err)
	}
	d := store.Decision{Source: store.DecisionSourceStop, GuardJSON: string(raw)}
	v := AutopilotViewOf(d)
	if v.Kind != AutopilotKindStop || !v.OtherAllowed {
		t.Fatalf("view = %+v, want an answerable stop", v)
	}
	seen := map[string]bool{}
	for _, o := range v.Options {
		seen[o.ID] = o.Allowed
	}
	if allowed, ok := seen[GuardOptionAllow]; !ok || allowed {
		t.Errorf("allow-add-to-scope offered %v, open to the autopilot %v: %+v", ok, allowed, v.Options)
	}
	if !seen[GuardOptionReject] {
		t.Errorf("reject is not open to the autopilot: %+v", v.Options)
	}
}
