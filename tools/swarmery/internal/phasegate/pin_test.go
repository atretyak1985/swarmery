package phasegate

// Compile-time pin of the gate's contract (decision D2 of the phase-landing plan:
// the landing lifecycle lives BESIDE completion, and phasegate is not touched).
//
// Landing a phase — pushing its branch, opening a change request — must never
// become a completion condition by accident. Any change to Input or Result breaks
// the build HERE, in review, where the change has to be argued for, instead of
// silently widening the gate.
//
// Two pins, because each catches what the other cannot:
//   - the keyed literals name every field, so a removed or renamed field fails;
//   - the conversions to an anonymous struct demand IDENTICAL field sets (names,
//     types, order), so an ADDED field fails too — a keyed literal alone would
//     happily leave a new field at its zero value.
//
// If this file stops compiling, the gate's contract changed: update the pin in the
// same change, and say in its review why completion now depends on something new.
//
// Dispatched (2026-10-19) narrows the gate rather than widening it: a missing
// verdict is held against a phase only when the daemon started it, the one path
// on which a verifier can run. See Input.Dispatched.
//
// ReviewHold / ReviewAccepted / ReviewDecisionOpen / LegacyReview (2026-10-22, verify-not-trust phase
// 9, D20) widen it on purpose: a review that stopped early is «incomplete», never
// «passed», so a phase whose latest review round is `complete: false` is held as
// unverified until the operator repeats the review or accepts it as is. D21
// legacy phases are excluded. This is a review fact, not a landing one — D2's
// separation from the landing lifecycle stands.
//
// ManualOpen (2026-12-06, D-3) does not touch Check at all: only
// DependencySatisfied reads it, so open [MANUAL] hand checks stop holding a
// DEPENDENT back while a phase with one open still reads incomplete. An open
// [LAND] is not counted, so landing still gates a dependent exactly as before.
//
// SkipReleased (2026-12-06, D-5 `release`) likewise touches only
// DependencySatisfied: a skipped phase whose operator released its dependents
// lets them start. Check never reads it — a skipped phase is not complete.
//
// TDDAccepted / TDDDecisionOpen (2026-12-08) are the operator's answer to the
// test-first decision, the counterpart of ReviewAccepted / ReviewDecisionOpen:
// `accept` is the one way a failed TDD verdict stops holding, and an open
// decision is named in the hold. Read only where the check is owed (TDDOwed), so
// a phase that never opted in is untouched.
//
// VerifyAccepted (2026-12-12) likewise touches only DependencySatisfied. A
// landed phase can no longer be re-verified (the daemon answers 409 "landed —
// accept the verdict instead"), so an accepted inconclusive verdict releases
// its dependents; Check still reads the phase as unverified.

var _ = Input{
	CriteriaDone:       0,
	CriteriaTotal:      0,
	ManualOpen:         0,
	SkipReleased:       false,
	VerifyMode:         "",
	VerifyVerdict:      "",
	VerifyAccepted:     false,
	LegacyDone:         false,
	CompletionReport:   "",
	Ran:                false,
	Dispatched:         false,
	ClosureRequired:    false,
	ReviewHold:         "",
	ReviewAccepted:     false,
	ReviewDecisionOpen: "",
	LegacyReview:       false,
	TDDMode:            "",
	TDDVerdict:         "",
	TDDAccepted:        false,
	TDDDecisionOpen:    "",
}

var _ = Result{
	State:   "",
	Reasons: nil,
}

var _ = struct {
	CriteriaDone       int
	CriteriaTotal      int
	ManualOpen         int
	SkipReleased       bool
	VerifyMode         string
	VerifyVerdict      string
	VerifyAccepted     bool
	LegacyDone         bool
	CompletionReport   string
	Ran                bool
	Dispatched         bool
	ClosureRequired    bool
	ReviewHold         string
	ReviewAccepted     bool
	ReviewDecisionOpen string
	LegacyReview       bool
	TDDMode            string
	TDDVerdict         string
	TDDAccepted        bool
	TDDDecisionOpen    string
}(Input{})

var _ = struct {
	State   string
	Reasons []string
}(Result{})
