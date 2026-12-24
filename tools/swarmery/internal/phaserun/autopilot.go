package phaserun

// Plan autopilot: which answers to a phase decision an orchestrating plan run
// may give without the operator.
//
// The orchestrator of a plan whose autopilot switch is on answers the decisions
// its phase runs raise, so the plan runs from its first phase to its last with
// nobody at the dashboard. This file is the whole policy and it is the daemon's:
// the orchestrator's prompt names the same rules, but the answer endpoint asks
// AutopilotMayAnswer, never the prompt.
//
// What stays the operator's, whatever the orchestrator thinks:
//
//   - a stop that needs a person or a deliberate fence moved — access-error
//     (a login, an external check) and protected-path;
//   - a merge the host refused for a conflict (automerge_conflict.go): how the
//     two lines combine is the operator's call;
//   - every answer that widens a guard or waives a gate: allow-add-to-scope,
//     the test-first `accept` and `tdd-off`, the review's `accept-as-is`;
//   - raise-quality, which rewrites the doc's quality row in the operator's name;
//   - a doc-conflict, where either answer may drop an edit the operator made;
//   - an agent's own option whose words say it deletes, skips or disables
//     something (autopilotDestructiveRe) — a screen on the option's text, so a
//     miss in either direction is possible; a refused option only waits.
//
// What the daemon does itself on an autopilot plan, under the amended C-5:
//
//   - it answers a test-first `rerun-check` and a review `repeat-review` with no
//     orchestrator running, inside the same
//     AutopilotMaxAnswersPerPhase budget (autoanswer.go); a phase whose budget
//     is spent keeps its decision open for the operator;
//   - it starts an orchestration of the phase when a decision the orchestrator
//     may answer is open and none is running, once per decision (autoresume.go);
//   - it merges a green phase's change request at the judged head, never forced
//     (landpoll automerge, automerge.go), and records it as `(auto: merge)`;
//   - it opens the follow-up phase for a phase merged with a failing
//     verification verdict (autofollowup.go).
//
// Waivers stay refused (D-2): none of these paths ever gives `accept`,
// `tdd-off`, `accept-as-is`, allow-add-to-scope or raise-quality.

import (
	"regexp"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// AutopilotMaxAnswersPerPhase bounds the answers an autopilot gives on one
// phase. A phase that still stops after that many is not converging, and each
// answer restarts a run.
const AutopilotMaxAnswersPerPhase = runcore.AutopilotMaxAnswersPerPhase

// AutopilotNotePrefix opens the note of every autopilot answer, so the doc's
// `D-n` line and the next run's prompt say who answered.
const AutopilotNotePrefix = "autopilot: "

// Decision kinds, as the autopilot view names them.
const (
	AutopilotKindStop        = "stop"
	AutopilotKindGuard       = "guard"
	AutopilotKindTDD         = "tdd"
	AutopilotKindReview      = "review"
	AutopilotKindDocConflict = "doc-conflict"
)

// AutopilotOption is one option of a decision as the autopilot sees it.
type AutopilotOption struct {
	ID          string `json:"id"`
	Label       string `json:"label,omitempty"`
	Consequence string `json:"consequence,omitempty"`
	// Allowed: the autopilot may answer with this option.
	Allowed bool `json:"allowed"`
	// Refusal says why not, when it may not.
	Refusal string `json:"refusal,omitempty"`
}

// AutopilotView is a decision as the autopilot sees it.
type AutopilotView struct {
	Kind    string            `json:"kind"`
	Trigger string            `json:"trigger,omitempty"`
	Options []AutopilotOption `json:"options"`
	// OtherAllowed: the autopilot may answer `other` with its own instruction.
	OtherAllowed bool `json:"otherAllowed"`
}

const (
	refusalOperatorOnly = "this stop needs the operator"
	refusalWidensGuard  = "it widens the guard — only the operator opens a protected path"
	refusalWaivesGate   = "it waives a quality gate"
	refusalRaise        = "it rewrites the phase's quality level in the operator's name"
	refusalDocConflict  = "either answer may drop an edit the operator made"
	refusalDestructive  = "its text says it deletes, skips or disables something"
	refusalNotOffered   = "the decision does not offer it"
)

// autopilotDestructiveRe matches an agent-written option that reads as deleting,
// skipping or disabling something. English and Ukrainian stems: a stop block is
// written in either.
var autopilotDestructiveRe = regexp.MustCompile(
	`(?i)delet|remov|\bdrop|\bskip|disabl|weaken|bypass|\bforce|turn(ing)? off|` +
		`видал|вилуч|вимкн|пропу[сщ]|послаб|обійти|обход`)

// autopilotVerdicts is the verdict on every option id the daemon itself defines.
// An id that is not here is an agent's own option of a stop.
var autopilotVerdicts = map[string]string{
	GuardOptionAllow:               refusalWidensGuard,
	GuardOptionReject:              "",
	mdfence.StopOptionHandOver:     "",
	mdfence.StopOptionSplitOff:     "",
	stopWaitOption.ID:              "",
	TDDOptionRelaunch:              "",
	TDDOptionRerun:                 "",
	TDDOptionAccept:                refusalWaivesGate,
	TDDOptionOff:                   refusalWaivesGate,
	ReviewOptionRepeat:             "",
	ReviewOptionAccept:             refusalWaivesGate,
	QualityOptionRaise:             refusalRaise,
	DocConflictOptionTakeRun:       refusalDocConflict,
	DocConflictOptionKeepWorkspace: refusalDocConflict,
	BudgetOptionContinue:           refusalOperatorOnly,
	MergeConflictOptionRetry:       refusalOperatorOnly,
}

// autopilotTriggers are the stop triggers an autopilot may answer at all.
var autopilotTriggers = map[string]bool{
	mdfence.StopTriggerCriterionImpossible: true,
	mdfence.StopTriggerOutOfScope:          true,
}

// AutopilotViewOf is decision d as the autopilot sees it: its kind, every option
// it offers and whether the autopilot may take it.
func AutopilotViewOf(d store.Decision) AutopilotView {
	switch {
	case d.Source == store.DecisionSourceReview:
		return AutopilotView{Kind: AutopilotKindReview, Options: daemonOptions(d.OptionIDs, "")}
	case store.IsTDDDecision(d):
		return AutopilotView{Kind: AutopilotKindTDD, Options: daemonOptions(d.OptionIDs, "")}
	case store.IsDocConflictDecision(d):
		return AutopilotView{Kind: AutopilotKindDocConflict, Options: daemonOptions(d.OptionIDs, refusalDocConflict)}
	}
	st := StopOf(d)
	if st == nil {
		return AutopilotView{Kind: AutopilotKindGuard, Options: daemonOptions([]string{GuardOptionAllow, GuardOptionReject}, "")}
	}
	v := AutopilotView{Kind: AutopilotKindStop, Trigger: st.Trigger, OtherAllowed: autopilotTriggers[st.Trigger]}
	for _, o := range StopOptionsOf(d.GuardJSON) {
		ao := AutopilotOption{ID: o.ID, Label: o.Label, Consequence: o.Consequence}
		switch refusal, known := autopilotVerdicts[o.ID]; {
		case !autopilotTriggers[st.Trigger]:
			ao.Refusal = refusalOperatorOnly
		case known:
			ao.Refusal = refusal
		case autopilotDestructiveRe.MatchString(o.ID + " " + o.Label + " " + o.Consequence):
			ao.Refusal = refusalDestructive
		}
		ao.Allowed = ao.Refusal == ""
		v.Options = append(v.Options, ao)
	}
	return v
}

// daemonOptions is the view of a decision whose options are all the daemon's
// own. every, when set, refuses each of them with that reason; an id the daemon
// does not know is refused too — a new option is the operator's until this
// policy names it.
func daemonOptions(ids []string, every string) []AutopilotOption {
	out := make([]AutopilotOption, 0, len(ids))
	for _, id := range ids {
		refusal, known := autopilotVerdicts[id]
		switch {
		case every != "":
			refusal = every
		case !known:
			refusal = refusalOperatorOnly
		}
		out = append(out, AutopilotOption{ID: id, Allowed: refusal == "", Refusal: refusal})
	}
	return out
}

// AutopilotMayAnswer reports whether the autopilot may answer decision d with
// option, and why not when it may not. `other` is the autopilot's own
// instruction to the next run; it is open only where the view says so.
func AutopilotMayAnswer(d store.Decision, option string) (ok bool, refusal string) {
	option = strings.ToLower(strings.TrimSpace(option))
	v := AutopilotViewOf(d)
	if option == mdfence.StopOptionOther {
		if v.OtherAllowed {
			return true, ""
		}
		if v.Kind == AutopilotKindStop {
			return false, refusalOperatorOnly
		}
		return false, refusalNotOffered
	}
	for _, o := range v.Options {
		if o.ID == option {
			return o.Allowed, o.Refusal
		}
	}
	return false, refusalNotOffered
}
