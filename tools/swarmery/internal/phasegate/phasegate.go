// Package phasegate is THE completion gate for a plan phase: one derivation that
// answers "may this phase be recorded as complete?" and, when the answer is no,
// says why.
//
// It exists because completion used to be decided in four places from the same
// two columns (checkboxes_done / checkboxes_total) and nothing else — so a phase
// whose verification never ran read exactly like one that had been graded and
// passed. The store still holds the proof: a verification row 1.1 seconds long
// with an empty detail, and another reading "verifier did not run: fork/exec
// …/claude: no such file or directory". Both stamped INCONCLUSIVE, and both
// phases presented as done.
//
// Design notes, so this does not get widened by accident:
//
//   - The gate is ONE call returning ONE state plus reasons, not a set of
//     independent checks. An operator should see a single completion gate that can
//     cite more than one reason, rather than several half-gates each refusing for
//     its own cause. Later conditions (a mandatory Completion Report, a recorded
//     lesson) belong in Input and Result.Reasons — not in a second gate beside
//     this one.
//   - It is PURE: no DB, no clock, no git. Callers hand it the row's fields.
//   - It deliberately does NOT restate phasediag.Outcome. That vocabulary answers
//     "did work land?" and is closed on purpose (decision D5 rejected a
//     `completed-unverified` outcome, because it forks that one question in two).
//     This package answers a different question — "may we call it done?" — and
//     the two travel side by side.
//   - `fail` is NOT this gate's business. A phase graded FAIL keeps the behaviour
//     decision D5 settled: it reads as completed work with a verify-failed blocker
//     beside it. Turning FAIL into "not complete" here would silently re-open a
//     settled decision, and FAIL is already visible. The gate covers the case that
//     was invisible: an ABSENT verdict.
package phasegate

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// Completion states. Closed set.
const (
	// StateComplete — every condition met; the phase may be recorded as complete.
	StateComplete = "complete"
	// StateUnverified — the work is there (criteria ticked) but the grade is
	// missing or could not conclude. Distinct from complete AND from failed: the
	// work may well be fine, and nobody knows.
	StateUnverified = "unverified"
	// StateIncomplete — the criteria themselves are not met. The pre-existing
	// answer, unchanged.
	StateIncomplete = "incomplete"
	// StateUnreported — the work is there and (where asked for) confirmed, but the
	// record of it is not: an empty or placeholder Completion Report, or no lesson.
	// Separate from StateUnverified because they call for different actions —
	// re-run the verifier versus write down what happened — and one label for both
	// would send the operator to the wrong one half the time. When BOTH are true
	// the state is StateUnverified: unconfirmed work is the more serious of the
	// two, and Reasons carries the rest.
	StateUnreported = "unreported"
)

// Verdict values as stamped on the row. Mirrors verify.Verdict without importing
// it: phasegate must stay leaf-level so both api and phaserun can depend on it.
const (
	VerdictPass         = "pass"
	VerdictFail         = "fail"
	VerdictInconclusive = "inconclusive"
)

// TDD vocabulary, mirrored from wsingest / tddcheck without importing either:
// phasegate must stay leaf-level so both api and phaserun can depend on it.
const (
	// TDDOn / TDDOff are the epic_phases.tdd_mode values — the doc's `**TDD:**`
	// opt-in. Empty is TDDOff, matching wsingest's own normalisation.
	TDDOn  = "on"
	TDDOff = "off"
	// TDDVerdictPass / TDDVerdictFail are the deterministic check's answer
	// (internal/tddcheck).
	TDDVerdictPass = "pass"
	TDDVerdictFail = "fail"
	// TDDVerdictNotApplicable: the project declares no `tdd.suites`, so there was
	// nothing to check. It is a PASSING verdict here, and that is the whole of
	// SC-7: a project that has not configured its suites behaves exactly as it did
	// before the check existed, even for a doc that asks for `**TDD:** on`.
	//
	// The daemon never stamps it for a run that merely made no commits — that case
	// is `fail`, because "nothing to prove" and "nothing was proven" must not
	// arrive here as the same word (see tddcheck.VerdictNotApplicable).
	TDDVerdictNotApplicable = "not-applicable"
	// TDDVerdictError: the check COULD NOT RUN — an unreadable history, a temp
	// worktree that could not be created, a daemon with no git boundary wired.
	// It HOLDS, like a `fail` but for a different reason, and the hold says which:
	// a failure is about the phase's commits, an error is about the check never
	// reaching them.
	//
	// It exists because every one of those cases used to arrive as
	// `not-applicable` — a passing verdict — so a phase that asked to be checked
	// could close with no suite ever executed. Holding is the only honest answer:
	// the doc claims test-first, and nothing confirmed it.
	TDDVerdictError = "error"
)

// VerifyOff is the verify_mode value meaning "this doc never asked to be graded".
// A phase that did not opt in cannot be held to a verdict it never requested —
// gating those would stall every plan that does not use verification.
const VerifyOff = "off"

// Input is one phase's completion-relevant row fields.
type Input struct {
	CriteriaDone  int
	CriteriaTotal int
	// ManualOpen is the unticked `[MANUAL]` criteria (epic_phases.
	// criteria_manual_open) — hand checks only an operator can close. Check
	// ignores it: a phase with a hand check open is not complete. Only
	// DependencySatisfied reads it (D-3): a hand check does not hold the next
	// phase back.
	ManualOpen int
	// SkipReleased: the phase was skipped (`Status: Skipped`) and the operator
	// answered D-5 for its dependents with `release` — they may start without
	// it. Only DependencySatisfied reads it; callers select SkipReleasedSQL.
	SkipReleased bool
	// VerifyMode is the doc's `**Verify:**` opt-in: off | normal | strict. Empty
	// is treated as off, matching wsingest's own normalisation.
	VerifyMode string
	// VerifyVerdict is the stamped grade: "" (never graded) | pass | fail |
	// inconclusive.
	VerifyVerdict string
	// VerifyAccepted is epic_phases.verify_accepted_at IS NOT NULL: the operator
	// accepted an inconclusive verdict (POST …/verify/accept) — the route a
	// landed phase is sent to, since it can no longer be re-verified. An
	// accepted inconclusive verdict counts as settled everywhere: it releases
	// the phase's dependents and Check records the phase complete. It never
	// answers a missing verdict or a FAIL.
	VerifyAccepted bool
	// LegacyDone marks a legacy activated board task that reached done/archived.
	// Those predate acceptance-criteria counting and prove completion by their
	// column; the gate honours that rather than retroactively re-opening them.
	LegacyDone bool
	// CompletionReport is the phase doc's `## Completion Report` body as
	// wsingest parsed it — "" when the section is absent OR present but empty,
	// which the parser already treats as the same thing.
	//
	// The contract has demanded this section in three places (the dispatcher's
	// execution contract, phaserun's prompt, the phase-doc template) and nothing
	// refused an empty one, so the instruction was advice: churn was measurable
	// for exactly two tasks in a fourteen-day window.
	CompletionReport string
	// Ran reports whether this phase was actually EXECUTED by the daemon —
	// epic_phases.run_ended_at is set.
	//
	// It gates the Completion Report condition, and the reason is fairness: the
	// contract that demands a report is the dispatcher's and phaserun's, given to
	// an executor when the daemon runs a phase. A phase a human worked through by
	// hand was never handed that contract, so holding it to one is not enforcing
	// an agreement — it is inventing one retroactively, for work that is finished.
	//
	// This is not a hypothetical softening. Without it the gate reopened 48 of 49
	// completed plans in the live store and emptied the dashboard's Done tab. With
	// it, the gate bites on the three dispatched phases that genuinely shipped
	// without a report, which is the case SC-11 exists for.
	Ran bool
	// Dispatched reports whether the daemon's phase runner ever STARTED this
	// phase — epic_phases.run_started_at is set. It is what makes a missing
	// verdict a debt rather than an impossibility.
	//
	// The verifier runs only behind a phaserun run (and Verify again needs that
	// run's branch), so a phase worked through by hand, by an interactive
	// session or by a plan run can never be graded, whatever its doc's
	// **Verify:** line asks for. Holding such a phase to a verdict left it
	// `unverified` forever — every criterion ticked, the code merged, no action
	// that could clear it (2026-10-19: all six phases of the phase-reverify and
	// reverify-rekeyed-phases plans).
	//
	// It is deliberately NOT Ran: during a run the executor ticks the last
	// criterion before the verifier grades, and run_ended_at is not yet set —
	// keying on Ran would let that phase read complete, and unblock its
	// dependents, before its grade landed.
	Dispatched bool
	// ClosureRequired is the closure gate's own opt-in, resolved by the caller
	// from ClosureGateEnabled(). Off ⇒ the report is not required, which is the
	// migration path for plans already in flight when the gate shipped.
	ClosureRequired bool
	// ReviewHold is the review-incomplete hold (D20): why the phase doc's latest
	// numbered `kind: review` round is incomplete (`complete: false` — a
	// reviewer that stopped early, timed out, wrote no readable block, …), ""
	// when it is complete or there is none. Callers read it with ReviewHoldSQL.
	// Unlike a verdict it is not keyed on Dispatched: run-plan's interactive
	// reviewer writes the same blocks, and an incomplete review is never a
	// passed one whoever ran it.
	ReviewHold string
	// ReviewAccepted: the operator answered the phase's latest review decision
	// with accept-as-is, which lifts ReviewHold (and is recorded as a D-n
	// decision). Callers read it with ReviewDecisionSQL / ParseReviewDecision.
	ReviewAccepted bool
	// ReviewDecisionOpen is the `D-n` of the phase's OPEN review decision (an
	// incomplete review, or one still failing after its automatic rounds, handed
	// to the operator), "" when there is none. An open one holds the phase even
	// when the doc's latest round is complete: a FAIL at round 2 waits on it.
	ReviewDecisionOpen string
	// LegacyReview: D21 — the phase finished before review blocks existed
	// (epic_phases.legacy_review). Excluded from the review-incomplete rule.
	LegacyReview bool
	// TDDMode is the doc's `**TDD:**` opt-in (epic_phases.tdd_mode): on | off.
	// Empty is off — a plan that never asked keeps today's behaviour exactly.
	TDDMode string
	// TDDVerdict is the DETERMINISTIC test-first check's stamped answer
	// (epic_phases.tdd_verdict): "" (never checked) | pass | fail |
	// not-applicable.
	//
	// It sits beside VerifyVerdict rather than inside it because the two answer
	// different questions and are produced by different things. VerifyVerdict is
	// an agent's judgement of whether the work met its criteria; this is git's
	// answer to whether the branch was written test-first — four questions about a
	// history and two exit codes, with no judgement in them. Folding a `fail` of
	// one into the other would make the operator's next action unguessable: one
	// says "the work may be wrong", the other says "the work may be fine and the
	// process was not".
	//
	// Keyed on Dispatched for the reason VerificationOwed is: the check runs only
	// behind a phaserun run (it needs that run's base and branch), so a phase
	// worked through by hand can never carry a verdict, whatever its doc asks for
	// — and holding it on one forever would be a debt with no action that clears
	// it.
	TDDVerdict string
	// TDDAccepted: the operator answered the phase's latest test-first decision
	// with accept-as-is, which lifts the hold of a verdict that did not pass. The
	// counterpart of ReviewAccepted, and read with TDDDecisionSQL /
	// ParseTDDDecision. It is the only way a failed verdict stops holding without
	// the doc itself retracting the opt-in (`**TDD:** off`, the tdd-off answer).
	TDDAccepted bool
	// TDDDecisionOpen is the `D-n` of the phase's OPEN test-first decision — a
	// failure no further commit can change, or one still failing after its
	// automatic fix rounds, handed to the operator — "" when there is none. It
	// adds nothing to WHETHER the phase is held (the verdict already holds it);
	// it names the question the phase is waiting on.
	TDDDecisionOpen string
}

// TDDDecisionSQL is the SQL expression a caller selects for the phase's latest
// test-first decision, for a query whose epic_phases alias is `e`: "open:D-n",
// "accepted:D-n", "answered:D-n" or ”. Decode it with ParseTDDDecision.
//
// The decision is a phase_decisions row of source 'stop' told apart by the
// `"tdd":true` marker in its guard_json (store.DecisionTDDMarker; the source
// column's CHECK is a closed set). `accept as is` is how phaserun records the
// accept answer (TDDAnswerAccept).
const TDDDecisionSQL = `COALESCE((
	SELECT CASE WHEN d.status = 'undecided' THEN 'open:'
	            WHEN d.answer LIKE 'accept as is%' THEN 'accepted:'
	            ELSE 'answered:' END || d.decision_id
	  FROM phase_decisions d
	 WHERE d.phase_id = e.id AND d.source = 'stop' AND d.guard_json LIKE '%"tdd":true%'
	 ORDER BY d.seq DESC LIMIT 1), '')`

// ParseTDDDecision decodes a TDDDecisionSQL value into Input's fields. The
// encoding is ReviewDecisionSQL's, on purpose.
func ParseTDDDecision(v string) (open string, accepted bool) {
	return ParseReviewDecision(v)
}

// ReviewHoldSQL is the SQL expression a caller selects as Input.ReviewHold, for
// a query whose epic_phases alias is `e`: the latest numbered review round of
// the doc (review_blocks, projected by wsingest) when it is incomplete —
// "round N: <its last scope_left entry>" — else ”. A constant, not a query:
// the gate itself stays free of the database.
const ReviewHoldSQL = `COALESCE((
	SELECT CASE WHEN rb.complete = 0 THEN
	       'round ' || rb.round || ': ' ||
	       COALESCE(NULLIF(json_extract(rb.scope_left_json, '$[#-1]'), ''), 'complete: false')
	       END
	  FROM review_blocks rb
	 WHERE rb.doc_path = e.doc_path AND rb.round <> 'plan'
	 ORDER BY CAST(rb.round AS INTEGER) DESC LIMIT 1), '')`

// ReviewDecisionSQL is the SQL expression a caller selects for the phase's latest
// review decision (phase_decisions, source 'review'), for a query whose
// epic_phases alias is `e`: "open:D-n", "accepted:D-n", "answered:D-n" or ”.
// Decode it with ParseReviewDecision.
const ReviewDecisionSQL = `COALESCE((
	SELECT CASE WHEN d.status = 'undecided' THEN 'open:'
	            WHEN d.answer LIKE 'accept as is%' THEN 'accepted:'
	            ELSE 'answered:' END || d.decision_id
	  FROM phase_decisions d
	 WHERE d.phase_id = e.id AND d.source = 'review'
	 ORDER BY d.seq DESC LIMIT 1), '')`

// Skip vocabulary (D-5): what a skip did to the skipped phase's dependents, as
// phaserun.SkipPhase records it in the skip decision's guard_json
// (`{"skip":true,"dependents":"release"|"skip-too"}`).
const (
	DocStatusSkipped      = "skipped"
	SkipDependentsRelease = "release"
	SkipDependentsSkipToo = "skip-too"
)

// SkipReleasedSQL is the SQL expression a caller selects as Input.SkipReleased,
// for a query whose epic_phases alias is `e`: 1 when the doc reads `Status:
// Skipped` AND the phase's latest skip decision (phase_decisions rows whose
// guard_json carries `"skip": true`; a reopen writes one too, without
// dependents) released its dependents, else 0.
const SkipReleasedSQL = `(COALESCE(e.doc_status, '') = 'skipped' AND COALESCE((
	SELECT json_extract(d.guard_json, '$.dependents')
	  FROM phase_decisions d
	 WHERE d.phase_id = e.id AND json_valid(d.guard_json) AND json_extract(d.guard_json, '$.skip') = 1
	 ORDER BY d.seq DESC LIMIT 1), '') = 'release')`

// ParseReviewDecision decodes a ReviewDecisionSQL value into Input's fields.
func ParseReviewDecision(v string) (open string, accepted bool) {
	state, id, _ := strings.Cut(strings.TrimSpace(v), ":")
	switch state {
	case "open":
		return id, false
	case "accepted":
		return "", true
	}
	return "", false
}

// ReviewHoldReason is the gate's reason for a ReviewHold.
func ReviewHoldReason(hold string) string {
	hold = strings.TrimSpace(hold)
	return ReviewIncomplete + ": the latest review is incomplete (" + hold +
		") — it is not a passed review; repeat the review or accept it as is"
}

// ReviewIncomplete is the hold's class, as phaserun.ClassReviewIncomplete.
const ReviewIncomplete = "review-incomplete"

// reviewHeld reports whether the review-incomplete hold applies.
func (in Input) reviewHeld() bool {
	return strings.TrimSpace(in.ReviewHold) != "" && !in.ReviewAccepted && !in.LegacyReview
}

// Result is the gate's answer. Reasons is empty exactly when State is
// StateComplete.
type Result struct {
	State   string
	Reasons []string
}

// Complete reports whether the phase may be recorded as complete.
func (r Result) Complete() bool { return r.State == StateComplete }

// HoldsPlanBack reports whether this phase should stop its PLAN from reading
// done. It is Complete() with one exception: a phase with NO acceptance criteria.
//
// Such a phase is unprovable — it is `incomplete` and says so on its own row,
// which is right and predates this gate. But a plan is measured by its checkbox
// ROLLUP, and a phase with nothing to count contributes nothing to that rollup in
// either direction. Letting it veto the plan means one prose-only phase doc keeps
// a finished plan out of Done forever, with no action available that would ever
// clear it: the doc has no criteria to tick, and writing some retroactively would
// be inventing an agreement nobody made.
//
// That is not hypothetical — it is what two live plans looked like at 102/102 and
// 13/13 ticked while reading `active`. The dependency gate in phaserun keeps the
// stricter rule (a 0/0 dependency cannot unblock a dependent), because there the
// question is "may work START on top of this", where unprovable must mean no.
func (r Result) HoldsPlanBack(in Input) bool {
	if in.CriteriaTotal == 0 && !in.VerificationOwed() && !in.TDDOwed() {
		return false
	}
	return !r.Complete()
}

// VerificationRequired reports whether this phase opted into being graded.
func (in Input) VerificationRequired() bool {
	return in.VerifyMode != "" && in.VerifyMode != VerifyOff
}

// VerificationOwed reports whether the gate holds this phase to a verdict: it
// asked to be graded AND the daemon dispatched it, so a grade can land. See
// Input.Dispatched.
func (in Input) VerificationOwed() bool {
	return in.VerificationRequired() && in.Dispatched
}

// TDDRequired reports whether this phase's doc opted into the test-first check.
func (in Input) TDDRequired() bool {
	return in.TDDMode != "" && in.TDDMode != TDDOff
}

// TDDOwed reports whether the gate holds this phase to a TDD verdict: it asked
// for the check AND the daemon dispatched it, so a verdict can land. See
// Input.TDDVerdict.
func (in Input) TDDOwed() bool { return in.TDDRequired() && in.Dispatched }

// tddUnmet reports whether the TDD condition is unsatisfied, and why.
//
// `pass` and `not-applicable` are the two met answers (see
// TDDVerdictNotApplicable). Everything else — a `fail`, or no verdict at all —
// holds, and the reason names the rule rather than the grade, because the
// operator's next move depends on which check failed and that detail lives in
// epic_phases.tdd_detail, not here.
func (in Input) tddUnmet() (string, bool) {
	if !in.TDDOwed() {
		return "", false
	}
	switch in.TDDVerdict {
	case TDDVerdictPass, TDDVerdictNotApplicable:
		return "", false
	}
	// The operator's accept-as-is: the verdict stands as recorded, and the phase
	// stops waiting on it. After the passing verdicts, so a pass never needs it;
	// before everything else, so it lifts a fail and an error alike.
	if in.TDDAccepted {
		return "", false
	}
	if in.TDDDecisionOpen != "" {
		return "the test-first check did not pass (TDD verdict: " + in.TDDVerdict + ") and decision " +
			in.TDDDecisionOpen + " is open — relaunch the phase from a clean branch, accept it as is, " +
			"or turn the check off for this phase", true
	}
	switch in.TDDVerdict {
	case "":
		// Never a dead end: the daemon's missing-verdict sweep (phaserun
		// TDDSweep) runs the check on its own once the run's work is finished,
		// and the phase view offers the action that runs it now.
		return "this phase asked for the test-first check (TDD: " + in.TDDMode +
			") and carries no verdict yet — the daemon re-runs it on its own within 10 minutes once the run's work " +
			"is finished, or run it now with \"Check test-first\"", true
	case TDDVerdictError:
		// Named rather than left to the default, because the operator's move is
		// different: nothing is wrong with the branch, something stopped the check,
		// and the reason for that is in epic_phases.tdd_detail.
		return "the test-first check could not run — see the phase's TDD detail for what stopped it; " +
			"the phase is held because nothing confirms the tests came first", true
	default:
		return "the test-first check did not pass (TDD verdict: " + in.TDDVerdict +
			") — see the phase's TDD detail for which check failed, on which files, and what the suite printed", true
	}
}

// criteriaMet is the pre-existing derivation, inlined here so this package stays
// leaf-level. phasediag.CriteriaMet remains the exported name other callers use;
// the two must agree, and a test pins that.
func criteriaMet(done, total int) bool { return total > 0 && done >= total }

// CriteriaMetForDisplay is criteriaMet, exported for callers that need the same
// "has this phase's work landed?" answer WITHOUT running the whole gate — an
// advisory blocker, for instance, that should only speak about finished work.
func CriteriaMetForDisplay(done, total int) bool { return criteriaMet(done, total) }

// DependencyCriteriaMet is the criteria half of DependencySatisfied: every
// criterion a run can close is ticked, and what is left open is only `[MANUAL]`
// hand checks (D-3). An open `[LAND]` still counts against it — the dependency's
// code is not merged, and that wait is the point of the class. Zero criteria is
// unprovable, as in criteriaMet.
//
// Exported for the diagnosis (phasediag), which reports a dependency as
// incomplete by the same rule the phase runner admits on, so the dashboard
// never shows "waiting on phase N" while a run would start.
func DependencyCriteriaMet(done, manualOpen, total int) bool {
	if manualOpen < 0 {
		manualOpen = 0
	}
	return total > 0 && done+manualOpen >= total
}

// DependencySatisfied answers "may a dependent phase START on top of this one?"
// — the dependency gate, not the completion gate.
//
// It is Check with two differences, both deliberate:
//
//   - open `[MANUAL]` criteria do not hold it (D-3). A hand check such as "look
//     at it in production" is done by a human after the code shipped; holding
//     the next phase back on it stalled whole plan chains for days over work
//     that was finished. An open `[LAND]` does hold it: the merge is what puts
//     the dependency's code under its dependents (or the run stacks on the
//     unmerged branch — phaserun's deps-unmerged handles that, not this gate).
//   - the closure conditions never apply: a predecessor's unwritten Completion
//     Report is paperwork, and the DAG must not stall on paperwork.
//
// Everything else — the owed verdict, the review hold, an open review decision,
// a legacy board task — is Check's own rule, applied unchanged. A graded FAIL
// therefore still satisfies (decision D5), and a missing or inconclusive grade
// on a dispatched phase still does not.
//
// A skipped phase whose operator released its dependents (D-5 `release`)
// satisfies them outright: it will never be done, and the operator said the
// work on top of it does not need it. A skipped phase whose dependents were not
// released (`skip-too` skips them with it) falls through to the rule above.
func DependencySatisfied(in Input) bool {
	if in.LegacyDone || in.SkipReleased {
		return true
	}
	if !DependencyCriteriaMet(in.CriteriaDone, in.ManualOpen, in.CriteriaTotal) {
		return false
	}
	// The hand checks count as met for the rest of the gate.
	in.CriteriaDone = in.CriteriaTotal
	in.ClosureRequired = false
	// A landed phase cannot be re-verified; its inconclusive verdict is closed by
	// the operator's acceptance. Without this the dependents of every landed,
	// inconclusive phase wait forever (accept is the only action left to them).
	if in.VerifyAccepted && in.VerifyVerdict == VerdictInconclusive {
		in.VerifyVerdict = VerdictPass
	}
	return Check(in).Complete()
}

// Check runs the gate.
func Check(in Input) Result {
	if in.LegacyDone {
		return Result{State: StateComplete}
	}

	var reasons []string

	if !criteriaMet(in.CriteriaDone, in.CriteriaTotal) {
		if in.CriteriaTotal == 0 {
			reasons = append(reasons,
				"this phase has no acceptance-criteria checkboxes, so its completion cannot be proven")
		} else {
			reasons = append(reasons, fmt.Sprintf("%d of %d acceptance criteria are ticked",
				in.CriteriaDone, in.CriteriaTotal))
		}
		return Result{State: StateIncomplete, Reasons: reasons}
	}

	// ONE gate, several reasons. The verification condition and the closure
	// conditions are collected together rather than short-circuiting, so the
	// operator sees everything standing between this phase and done in one
	// answer instead of fixing one thing and being refused for the next.
	verificationUnmet := false
	if in.VerificationOwed() {
		switch in.VerifyVerdict {
		case "":
			verificationUnmet = true
			reasons = append(reasons,
				"this phase asked to be verified (verify: "+in.VerifyMode+
					") and carries no verdict — the grade never landed, so the ticked criteria are unconfirmed; "+
					"the daemon grades a recently finished run on its own within 10 minutes, or run it now with \"Verify again\"")
		case VerdictInconclusive:
			// An operator-accepted inconclusive verdict is closed: the phase
			// landed (it can no longer be re-verified) and the operator
			// recorded why the work stands. Holding it as unverified hid the
			// phase's landed state and report forever (bloomblum 13.12.2026).
			if in.VerifyAccepted {
				break
			}
			verificationUnmet = true
			reasons = append(reasons,
				"verification could not conclude, so the ticked criteria are unconfirmed — "+
					"see the verify detail for whether the verifier ran at all")
		}
	}

	// The deterministic test-first check. Collected with the verification
	// condition rather than short-circuiting, for the reason given above: one
	// gate, every reason it has.
	//
	// It lands in StateUnverified, not a state of its own. The operator question
	// both answer is the same one — "the criteria are ticked and something still
	// says they are not confirmed" — and a fourth state would split that question
	// without changing the action.
	if why, unmet := in.tddUnmet(); unmet {
		verificationUnmet = true
		reasons = append(reasons, why)
	}

	// D20: a review that stopped early is incomplete, never passed — the ticked
	// criteria are as unconfirmed as with no verdict at all.
	switch {
	case in.reviewHeld():
		verificationUnmet = true
		reason := ReviewHoldReason(in.ReviewHold)
		if id := strings.TrimSpace(in.ReviewDecisionOpen); id != "" {
			reason += " (decision " + id + " is open)"
		}
		reasons = append(reasons, reason)
	case strings.TrimSpace(in.ReviewDecisionOpen) != "" && !in.LegacyReview:
		verificationUnmet = true
		reasons = append(reasons, ReviewIncomplete+": review decision "+strings.TrimSpace(in.ReviewDecisionOpen)+
			" is open — the review did not settle on its own; repeat the review or accept it as is")
	}

	// The report is owed by a phase the daemon RAN — see Input.Ran.
	//
	// A recorded lesson is deliberately NOT a condition here, and that is a
	// reversal of this gate's first shape, made against data: lessons live in
	// retro_lessons, fed from a task's phases/09-retrospective.md, and across 80
	// plans in the live store exactly ONE had an entry. Gating completion on it
	// marked 79 plans unfinished — it was not measuring a fleet that skips
	// lessons, it was measuring a convention the fleet does not use. It also
	// inverts the order of work: a retrospective is written after the work is
	// done, so requiring it to call the work done can never be satisfied in
	// sequence. The lesson survives as an advisory blocker on the phase
	// (phasediag) and as a measurable (advisor.Closure) — visible, not blocking.
	if in.ClosureRequired && in.Ran {
		if why := reportProblem(in.CompletionReport); why != "" {
			reasons = append(reasons, why)
		}
	}

	if len(reasons) > 0 {
		state := StateUnreported
		if verificationUnmet {
			state = StateUnverified
		}
		return Result{State: state, Reasons: reasons}
	}
	return Result{State: StateComplete}
}

// substantiveReportRe is the "names something concrete" test: a path with an
// extension or a directory separator, a git SHA, or a PR/commit reference.
// Deliberately crude — see reportProblem.
var substantiveReportRe = regexp.MustCompile(
	`(?i)([\w./-]+\.(go|ts|tsx|js|jsx|py|sh|md|json|yaml|yml|sql|tf|rs|java|rb|css|html)\b|` +
		`[\w-]+/[\w./-]+|\b[0-9a-f]{7,40}\b|#\d+)`)

// minReportRunes is the length floor. "done" and "ok" are not reports; the
// floor is low enough that a genuine two-sentence report clears it easily.
const minReportRunes = 80

// placeholderReportRe catches the stub a template leaves behind and the words
// an agent reaches for when it has nothing to say.
var placeholderReportRe = regexp.MustCompile(
	`(?i)^\s*(tbd|todo|n/?a|none|pending|-{1,3}|_+|<[^>]*>|\(?to be (filled|written)[^)]*\)?|nothing to report|see (above|reply|below))\s*\.?\s*$`)

// reportProblem returns "" when the Completion Report passes, else the reason.
//
// It gates on SUBSTANCE, not presence: an empty section, whitespace, a template
// placeholder, or prose that names nothing concrete does not close a phase. The
// substance test is simply "does it name a file, a commit, or a PR" — a
// deliberately crude check, because a prose analyser here would be a
// hard-to-explain oracle that agents learn to game in more elaborate ways.
//
// KNOWN LIMIT, recorded rather than engineered around: a report can satisfy this
// by naming one file and saying nothing useful. That is not preventable at this
// layer and trying would cost more than it saves. What the gate buys is that the
// section can no longer be EMPTY, which is what made churn unmeasurable.
func reportProblem(report string) string {
	trimmed := strings.TrimSpace(report)
	if trimmed == "" {
		return "the phase doc's `## Completion Report` section is empty — " +
			"write what shipped, the files and commits, the verification output, and any deviation. " +
			"That section is the only summary the dashboard shows for this phase"
	}
	if placeholderReportRe.MatchString(trimmed) {
		return "the `## Completion Report` is a placeholder (" + firstWords(trimmed, 6) + ") — " +
			"a blocked phase still owes a real report describing how far it got and what stopped it"
	}
	if len([]rune(trimmed)) < minReportRunes {
		return fmt.Sprintf(
			"the `## Completion Report` is %d characters — too short to be a report of anything; "+
				"name what shipped and where", len([]rune(trimmed)))
	}
	if !substantiveReportRe.MatchString(trimmed) {
		return "the `## Completion Report` names nothing concrete — cite the files you changed, " +
			"the commits you made, or the PR, so the work can be found later"
	}
	return ""
}

// firstWords is a short echo of the offending text for the refusal message.
func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = f[:n]
	}
	return strings.Join(f, " ")
}

// ClosureGateEnabled reports the closure conditions' kill switch:
// SWARMERY_CLOSURE_GATE=0/false/off disables them. Default ON.
//
// The switch exists for one situation and is documented as such: plans already
// in flight when the gate shipped have phases that were closed under the old
// contract, and an operator who needs them to read as done while the reports are
// backfilled should be able to say so explicitly — rather than discovering the
// gate by having a finished plan reopen itself.
func ClosureGateEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(settings.Getenv("SWARMERY_CLOSURE_GATE"))) {
	case "0", "false", "off", "no":
		return false
	}
	return true
}
