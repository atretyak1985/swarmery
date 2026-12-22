package phasestate

// headline.go derives the short operator-facing presentation of an open
// decision (SC-3): a templated question, the evidence chips backing it, and
// which option — if any — the rule table judges safe to take without reading
// the agent's own explanation. Every part is a deterministic template over
// facts Derive already holds; nothing here makes a model call, and nothing
// here changes what Derive decides blocks the phase.
//
// headline() over-fits the mockup's own copy on purpose: a decision card that
// reads like the English agent paragraph it replaces would not be the point
// of SC-3. HeadlineKey is the closed-vocabulary id behind each template, for
// an SPA that wants to render its own translation instead of trusting the
// computed sentence (an older daemon, or a trigger this table does not cover).

import (
	"fmt"
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/mdfence"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasediag"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
)

// Headline template ids.
const (
	HeadlineKeyChurn               = "decision.headline.churn"
	HeadlineKeyCriterionImpossible = "decision.headline.criterionImpossible"
	HeadlineKeyOutOfScope          = "decision.headline.outOfScope"
	HeadlineKeyProtectedPath       = "decision.headline.protectedPath"
	HeadlineKeyAccessError         = "decision.headline.accessError"
	HeadlineKeyBudget              = "decision.headline.budget"
	HeadlineKeyReview              = "decision.headline.review"
	HeadlineKeyPlan                = "decision.headline.plan"
	// HeadlineKeyGeneric is every decision the table below has no template
	// for: Headline falls back to the decision's own Question.
	HeadlineKeyGeneric = "decision.headline.generic"
)

// headline renders d's short question and the template id behind it. d must
// not be nil.
func headline(d *Decision) (text, key string) {
	switch {
	case d.Churn != nil:
		if d.Churn.RenamedByPhase != "" {
			return fmt.Sprintf("Тест перейменувала %s, а не ця. Зняти позначку?", d.Churn.RenamedByPhase), HeadlineKeyChurn
		}
		return "Тест змінила інша фаза — зняти позначку?", HeadlineKeyChurn
	case d.accessMissing():
		return "Потрібен доступ, якого демон не має — що перевірити?", HeadlineKeyAccessError
	case d.Trigger == mdfence.StopTriggerCriterionImpossible:
		return "Критерій неможливий — що робити далі?", HeadlineKeyCriterionImpossible
	case d.Trigger == mdfence.StopTriggerOutOfScope:
		return "Зміна виходить за межі фази — дозволити?", HeadlineKeyOutOfScope
	case d.Trigger == mdfence.StopTriggerProtectedPath:
		return "Потрібно чіпати захищений шлях — дозволити?", HeadlineKeyProtectedPath
	case d.Trigger == mdfence.StopTriggerBudget:
		return "Запуск дійшов до межі витрат — продовжити?", HeadlineKeyBudget
	case d.Source == DecisionSourceReview:
		return "Рев'ю саме не дійшло згоди — повторити чи прийняти?", HeadlineKeyReview
	case d.Source == DecisionSourcePlan:
		return "Фаза залежить від рішення плану — відповісти?", HeadlineKeyPlan
	default:
		return d.Question, HeadlineKeyGeneric
	}
}

// evidence lists the chips backing f.Decision's headline, in the fixed order
// the mockup card shows them: PR, commit, merge, file, check. Each is omitted
// when its own fact is unknown; nil when f.Decision is nil.
func evidence(f Facts) []Evidence {
	d := f.Decision
	if d == nil {
		return nil
	}
	var out []Evidence
	if f.PRNumber > 0 {
		out = append(out, Evidence{Kind: EvidenceKindPR, Label: fmt.Sprintf("PR #%d", f.PRNumber), Href: f.PRURL})
	}
	if c := d.Churn; c != nil {
		if c.FileCommit != "" {
			out = append(out, Evidence{Kind: EvidenceKindCommit, Label: "коміт " + shortSHA(c.FileCommit)})
		}
		if c.MergeCommit != "" {
			out = append(out, Evidence{Kind: EvidenceKindMerge, Label: "злиття " + shortSHA(c.MergeCommit)})
		}
		if c.File != "" {
			out = append(out, Evidence{Kind: EvidenceKindFile, Label: c.File})
		}
	}
	if f.VerifyVerdict == "pass" {
		out = append(out, Evidence{Kind: EvidenceKindCheck, Label: "тест проходить"})
	}
	return out
}

// shortSHA is sha's first 8 characters, the length the mockup's chips use —
// sha itself when it is already that short or shorter.
func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

// recommendOptions marks, among f.Decision.Options, the one answer the rule
// table judges safe without reading the agent's own explanation. Deliberately
// narrow — an ambiguous case recommends nothing rather than guess (Risks: a
// wrong recommendation misleads):
//
//   - test-first churn where the run's own commits are confirmed NOT to touch
//     the flagged file recommends accept (phaserun.TDDOptionAccept);
//   - criterion-impossible raised while the phase is waiting on an unmerged
//     dependency recommends the option that reruns the check (an id or label
//     containing "rerun", the daemon's own vocabulary for that answer);
//   - every other case recommends nothing.
func recommendOptions(f Facts) {
	d := f.Decision
	if d == nil || len(d.Options) == 0 {
		return
	}
	switch {
	case d.Churn != nil && d.Churn.OwnCommitsTouch != nil && !*d.Churn.OwnCommitsTouch:
		markRecommended(d.Options, func(o Option) bool { return o.ID == phaserun.TDDOptionAccept })
	case d.Trigger == mdfence.StopTriggerCriterionImpossible && hasUnmergedDep(f.Deps):
		markRecommended(d.Options, func(o Option) bool {
			return strings.Contains(strings.ToLower(o.ID), "rerun") || strings.Contains(strings.ToLower(o.Label), "rerun")
		})
	}
}

// hasUnmergedDep reports whether deps names a dependency the phase is waiting
// on to merge.
func hasUnmergedDep(deps []Dep) bool {
	for _, dep := range deps {
		if dep.Kind == phasediag.KindDepUnmerged {
			return true
		}
	}
	return false
}

// markRecommended marks the FIRST option match selects, so an ambiguous table
// (two options both matching) never recommends more than one answer.
func markRecommended(opts []Option, match func(Option) bool) {
	for i := range opts {
		if match(opts[i]) {
			opts[i].Recommended = true
			return
		}
	}
}
