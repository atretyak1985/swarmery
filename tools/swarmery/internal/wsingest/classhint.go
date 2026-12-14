// Criterion class HINTS: what an unmarked acceptance criterion's WORDING says
// about who can close it. The marker (`[LAND]` / `[MANUAL]`, classes.go) is what
// the doc declares; the hint is a guess from the label, used where no marker was
// written — the baseline report's noop split (internal/phasereport) and the phase
// run's auto-[LAND] pass (internal/phaserun/autoland.go, decision D-4).
//
// One pair of patterns for both, so "the report says this noop was a landing
// step" and "the run marked this criterion [LAND]" are the same judgement.

package wsingest

import "regexp"

// landHintRe / manualHintRe: a label that names a landing step (the run cannot
// push or open a PR) or a step only a person can take. Go's \b is ASCII-only, so
// the Cyrillic words get a Unicode letter boundary instead.
var (
	landHintRe   = regexp.MustCompile(`(?i)\b(push|pull request|PR|merge|gh pr)\b`)
	manualHintRe = regexp.MustCompile(`(?i)(?:\b(?:production|manually|console)\b|(?:^|[^\p{L}\p{N}_])(?:прод|вручну)(?:$|[^\p{L}\p{N}_]))`)
)

// autoLandVeto names wording that makes a landing-worded criterion a human's
// job after all: "PR description includes screenshots" says PR, but the
// screenshots are a person's to take and judge, so marking it [LAND] would
// close a review step with a merge. The run's auto-[LAND] pass never marks a
// label this matches; ClassHint itself still reports LAND for it.
var autoLandVeto = regexp.MustCompile(`(?i)(?:screenshot|design|скріншот|дизайн)`)

// operatorRe names wording that puts a criterion in the operator's hands for a
// reason ClassHint does not cover: money (a paid or billable call), access (an
// API key, credentials), a person's eyes or hands (a screenshot, a physical
// device) or material only the operator supplies (translation files). Read ONLY
// by the plan lint LintOperatorUnmarked — it is too broad for ClassHint, whose
// answer the run's auto-[LAND] pass and the baseline report act on.
var operatorRe = regexp.MustCompile(`(?i)(?:paid|billable|API key|credential|ключ API|облікові|screenshot|скріншот|` +
	`physical device|фізичн|translation files|файли перекладу|оператор надає|operator provides)`)

// OperatorWorded reports whether text names a step that needs the operator's
// money, access, eyes or material (operatorRe). Pure.
func OperatorWorded(text string) bool { return operatorRe.MatchString(text) }

// IsOperatorCriterion reports whether a criterion's label (as the doc writes
// it, marker included) is the operator's to close: a `[MANUAL]` or `[LAND]`
// marker, or operator wording (OperatorWorded: a screenshot, money, access,
// material only the operator supplies). Pure.
func IsOperatorCriterion(text string) bool {
	return criterionClass(text) != "" || OperatorWorded(text)
}

// OperatorOnlyOpen reports a phase whose open criteria a headless run cannot
// close (AD-6): at least one is open, every open one is IsOperatorCriterion,
// and at least one of them is operator-WORDED and unmarked — a doc whose open
// criteria are only [MANUAL] is ErrManualOnly's case, and one with only [LAND]
// open is the landing flow's. open lists every open criterion, marker kept, in
// document order. Pure.
func OperatorOnlyOpen(doc string) (open []string, ok bool) {
	worded := false
	for _, c := range ListCriteria(doc) {
		if c.Done {
			continue
		}
		label := c.Label
		if c.Class != "" {
			label = "[" + c.Class + "] " + label
		}
		if !IsOperatorCriterion(label) {
			return nil, false
		}
		if c.Class == "" {
			worded = true
		}
		open = append(open, label)
	}
	if !worded {
		return nil, false
	}
	return open, true
}

// LandWorded reports whether text names a landing step (push, PR, merge).
// ClassHint's raw half, for callers that weigh many texts at once (the baseline
// report reads a whole transcript, where both halves may match).
func LandWorded(text string) bool { return landHintRe.MatchString(text) }

// ManualWorded reports whether text names a step only a person can take
// (production, a console, by hand). ClassHint's other raw half.
func ManualWorded(text string) bool { return manualHintRe.MatchString(text) }

// ClassHint guesses a criterion's class from its label: ClassManual when it
// names a manual step (production, a console, by hand — a person is the stronger
// claim, so it wins when both match), ClassLand when it names a landing step
// (push, PR, merge), "" otherwise. Pure.
func ClassHint(label string) string {
	switch {
	case ManualWorded(label):
		return ClassManual
	case LandWorded(label):
		return ClassLand
	}
	return ""
}

// AutoLandable reports whether the run may mark label [LAND] on its own: it is
// landing-worded (ClassHint is ClassLand) and carries none of autoLandVeto's
// human-judgement words. Pure.
func AutoLandable(label string) bool {
	return ClassHint(label) == ClassLand && !autoLandVeto.MatchString(label)
}
