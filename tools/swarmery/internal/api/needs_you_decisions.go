// A phase's open guard and review decisions, as the phase card shows them
// (verify-not-trust phase 4, D25; phase 9 for review decisions).
//
// A guard decision: a phase run touched protected paths — changed them, or tried
// to and was refused by the phase-guard hook — and the daemon raised a
// source='stop' phase_decisions row instead of killing the run. What it did to
// protected paths waits on the operator: allow (add to scope) or reject. A
// review decision: a review cycle that could not settle on its own — repeat the
// review or accept it as is. Both are answered through POST
// /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}.
//
// The needs-you queue no longer carries them: a phase with an open decision is
// listed as a `phase` item (needs_you_phase_state.go) that links into the phase,
// where this payload is rendered and answered.
package api

import (
	"encoding/json"
	"log"
	"slices"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// needsYouDecisionOption is one answer a decision offers.
type needsYouDecisionOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Consequence is what follows from choosing it — an agent-declared stop's
	// options carry one; guard and review options do not.
	Consequence string `json:"consequence,omitempty"`
}

// needsYouDecision is a phase card's open decision (epics.go guardDecision /
// reviewDecision). Mirrors NeedsYouDecision in web/src/api/types.ts.
type needsYouDecision struct {
	TaskID     int64  `json:"taskId"`
	PhaseID    int64  `json:"phaseId"`
	DecisionID string `json:"decisionId"`
	// Source is the decision's source: "stop" (a guard decision or an
	// agent-declared stop) or "review".
	Source   string                   `json:"source"`
	Question string                   `json:"question"`
	Options  []needsYouDecisionOption `json:"options"`
	// Guard is the run's guard check (phaserun.GuardResult as stored; an
	// agent-declared stop adds its block under "stop").
	Guard json.RawMessage `json:"guard"`
	// The agent-declared stop (verify-not-trust phase 10), absent for a guard or
	// review decision: Trigger is the block's trigger verbatim (the closed
	// vocabulary unless Flags says stop_trigger_unknown), Reason its sentence,
	// Flags the block's lints (stop_trigger_unknown, stop_options_count,
	// stop_reason_missing, stop_option_invalid, stop_paths_rejected). FreeText is
	// true when the operator may answer in their own words: POST {option:
	// "other", note}. Paths are exactly the files an allow-add-to-scope answer
	// would add to the guard's `allow:` list (phaserun.DecisionAllowPaths): the
	// guard check's findings and, for a protected-path stop, the agent's
	// `paths:`, every one vetted as a literal file under a protected glob —
	// never a raw file name or guard.log field. A guard decision carries them
	// too, and stop_paths_rejected in Flags when vetting dropped a candidate.
	Trigger  string   `json:"trigger,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Flags    []string `json:"flags,omitempty"`
	FreeText bool     `json:"freeText,omitempty"`
	Paths    []string `json:"paths,omitempty"`
}

// withStop fills the agent-declared stop's fields from the decision's stored
// guard_json. The options come from the block — labels and consequences as the
// agent wrote them, except the guard's own allow/reject ids, which carry the
// daemon's, and which a stop on a run its guard check flagged always offers
// (phaserun.StopOptionsOf). A guard decision (source stop, no block) gets only
// its vetted Paths and a stop_paths_rejected flag; a review decision is
// returned unchanged.
func (d needsYouDecision) withStop(guardJSON string) needsYouDecision {
	paths, rejected := phaserun.DecisionAllowPaths(guardJSON)
	st := phaserun.StopFromJSON(guardJSON)
	if st == nil {
		// A test-first decision is about the branch's history, not about paths:
		// it offers nothing to add to a guard's scope.
		// Nor is a doc-conflict decision: it is about the phase doc's text.
		if d.Source == store.DecisionSourceStop && !strings.Contains(guardJSON, store.DecisionTDDMarker) &&
			!strings.Contains(guardJSON, store.DecisionDocConflictMarker) {
			d.Paths = paths
			if rejected {
				d.Flags = []string{mdfence.LintStopPathsRejected}
			}
		}
		return d
	}
	d.Trigger, d.Reason, d.FreeText = st.Trigger, st.Reason, true
	d.Flags = append([]string{}, st.Flags...)
	if rejected && !slices.Contains(d.Flags, mdfence.LintStopPathsRejected) {
		d.Flags = append(d.Flags, mdfence.LintStopPathsRejected)
	}
	d.Paths = paths
	opts := phaserun.StopOptionsOf(guardJSON)
	d.Options = make([]needsYouDecisionOption, 0, len(opts))
	for _, o := range opts {
		d.Options = append(d.Options, needsYouDecisionOption{ID: o.ID, Label: o.Label, Consequence: o.Consequence})
	}
	return d
}

// guardOptionLabels are the operator-facing labels of the guard options.
var guardOptionLabels = map[string]string{
	phaserun.GuardOptionAllow:   "Allow (add to scope)",
	phaserun.GuardOptionReject:  "Reject",
	phaserun.ReviewOptionRepeat: "Repeat the review",
	phaserun.ReviewOptionAccept: "Accept as is",
	// A test-first decision (phaserun/tdd_rounds.go).
	phaserun.TDDOptionRelaunch: "Relaunch from a clean branch",
	phaserun.TDDOptionAccept:   "Accept as is",
	phaserun.TDDOptionOff:      "Turn the test-first check off for this phase",
	phaserun.TDDOptionRerun:    "Re-run the check",
	// A doc-conflict decision (phaserun/doc_conflict.go).
	phaserun.DocConflictOptionTakeRun:       "Take the run's doc",
	phaserun.DocConflictOptionKeepWorkspace: "Keep the workspace doc (apply the run's ticks)",
	// Offered by a review or test-first decision below strict (phaserun/raise_quality.go).
	phaserun.QualityOptionRaise: phaserun.QualityLabelRaise,
}

// decisionOptions turns stored option ids into labelled options; an id without
// a known label is shown as itself, and an unreadable list falls back to the
// guard options — a card without buttons could not be answered at all.
func decisionOptions(optJSON string) []needsYouDecisionOption {
	var ids []string
	if json.Unmarshal([]byte(optJSON), &ids) != nil || len(ids) == 0 {
		ids = phaserun.GuardOptions
	}
	out := make([]needsYouDecisionOption, 0, len(ids))
	for _, id := range ids {
		label := guardOptionLabels[id]
		if label == "" {
			label = id
		}
		out = append(out, needsYouDecisionOption{ID: id, Label: label})
	}
	return out
}

// phaseGuardDecisions maps each phase of a plan to its open guard decision —
// the newest one, should a phase hold several. Best-effort, like the other
// per-plan reads: a failed read leaves every phase without one.
func (h *epicsReq) phaseGuardDecisions(taskID int64) map[int64]*needsYouDecision {
	return h.phaseOpenDecisions(taskID, store.DecisionSourceStop)
}

// phaseReviewDecisions maps each phase of a plan to its open review decision
// (verify-not-trust phase 9) — the Review tab answers it inline.
func (h *epicsReq) phaseReviewDecisions(taskID int64) map[int64]*needsYouDecision {
	return h.phaseOpenDecisions(taskID, store.DecisionSourceReview)
}

// phaseOpenDecisions maps each phase of a plan to its newest open decision of
// source.
func (h *epicsReq) phaseOpenDecisions(taskID int64, source string) map[int64]*needsYouDecision {
	out := map[int64]*needsYouDecision{}
	ds, err := store.ListTaskDecisions(h.rq(), taskID)
	if err != nil {
		log.Printf("warning: epics: guard decisions unreadable (task %d): %v", taskID, err)
		return out
	}
	for _, d := range ds {
		if d.Source != source || d.Status != store.DecisionUndecided || d.PhaseID == nil {
			continue
		}
		g := json.RawMessage(d.GuardJSON)
		if !json.Valid(g) {
			g = json.RawMessage("{}")
		}
		dec := needsYouDecision{TaskID: taskID, PhaseID: *d.PhaseID, DecisionID: d.DecisionID, Source: d.Source,
			Question: d.Question, Options: decisionOptions(mustJSON(d.OptionIDs)), Guard: g}.withStop(d.GuardJSON)
		out[*d.PhaseID] = &dec
	}
	return out
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}
