package planning

import "github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"

// The planner's half of proportional quality gates (phase 6): the project's
// `quality.level` is a default and a floor, not the only switch. The planner sees
// the risk in a request that the operator cannot see in advance, so it PROPOSES a
// level — one cheap interview question, only on a risk signal — and the operator
// decides. What it writes is the phase doc's `**Quality:**` header row
// (wsingest.ParseQuality), which internal/quality resolves at run start; a row
// below an explicit project floor is ignored there (D-7), and `off — operator`
// is the operator's own word, never the planner's.
//
// Two pieces per level: the rule that follows the PHASE A protocol (whether and
// how to ask), and the PHASE B bullet (what to write). Plan mode only — the
// revise prompt keeps its own contract.

// qualitySignals are the risk signals, judged by the planner from the repo and
// the request as it judges cost today — no model call computes them.
const qualitySignals = "a schema or data migration; auth, permissions or RBAC; payments or billing; data deletion; " +
	"a public API or contract change; a running plan sized L or XL; a computed blast radius of ≥ 10 callers " +
	"(the blast-radius step below)"

// qualityQuestionFormat is how the one quality question is shaped: the PHASE A
// interview format, single_select over the three levels, always cheap.
const qualityQuestionFormat = "Shape it like every interview question: " +
	`{"id":"quality-level","type":"single_select","question":"…","description":"…","options":[…],"costToChange":"cheap","costReason":"…","runningPlan":{…}}` +
	" with the options `off`, `standard` and `strict` (exactly those ids) followed by the protocol's Other option. " +
	`Mark ONE of the three "recommended":true and name, in its description, the signals that drove it ` +
	"(strict for a migration, auth, payments or data deletion; standard for the rest). " +
	"It is always cheap: a skipped question takes your recommended option."

// qualityDecisionCite is how the answer reaches the phase docs.
const qualityDecisionCite = "The answer becomes the README's `D-n` for that question, and every phase doc's `**Quality:**` row " +
	"cites it, e.g. `**Quality:** strict — D-3 (migration)`."

// qualityNeverOperatorOff: the one header value only the operator writes.
const qualityNeverOperatorOff = "never write `off — operator` — that is the operator's own word, not yours."

// qualityPrompt returns the rule appended after the PHASE A protocol and the
// PHASE B bullet for the project's level. set=false (no `quality` block) and an
// unrecognized level both render the no-block text.
func qualityPrompt(level quality.Level, set bool) (rule, row string) {
	if !set {
		level = ""
	}
	switch level {
	case quality.Off:
		return "QUALITY LEVEL. This project's `quality.level` is `off` — the operator's choice: never ask a quality question, " +
				"and write no `**Quality:**` rows in PHASE B.",
			"Quality level (project `off`): write no `**Quality:**` rows in any phase doc."
	case quality.Standard, quality.Strict:
		l := "`" + string(level) + "`"
		rule = "QUALITY LEVEL. This project's `quality.level` is " + l + " — a floor: every phase runs at least that strictly. " +
			"The operator has set it, so ask no quality question. A phase doc's `**Quality:**` row is never below " + l +
			" (the daemon ignores a row under the floor), and " + qualityNeverOperatorOff
		row = "Quality level (project floor " + l + "): "
		if level == quality.Standard {
			rule += " You may set an individual phase higher than the floor when its own risk warrants it — " + qualitySignals + "."
			row += "give a phase doc a `**Quality:**` row only to set it higher than the floor, with the reason " +
				"(`**Quality:** strict — migration`); "
		} else {
			row += "every phase already runs at strict, so a `**Quality:**` row adds nothing; "
		}
		return rule, row + "never write a value below " + l + "."
	case quality.Auto:
		return "QUALITY LEVEL. This project's `quality.level` is `auto`: you propose how hard the daemon checks each phase, and the operator decides. " +
				"During PHASE A, ask ONE quality question — at most once per plan — only when a risk signal is present in the request or the repo. " +
				"The risk signals, judged from the repository and the request as you judge cost (nothing extra to run): " + qualitySignals + ". " +
				qualityQuestionFormat + " Ask it only on a signal; otherwise ask no quality question and use `standard` for every phase, silently. " +
				qualityDecisionCite + " You may set one phase above the answer when its own signal warrants it, with the reason; " +
				qualityNeverOperatorOff + " The level is not the test-first check: `**TDD:**` stays a per-phase decision, as before.",
			"Quality level (project `auto`): every phase doc's header block carries a `**Quality:**` row on its own line beside `**TDD:**` — " +
				"the level (off | standard | strict) followed by ` — <reason>`, the reason citing the quality question's D-n or the signal that set it " +
				"(`**Quality:** strict — D-3 (migration)`; with no question asked, `**Quality:** standard — no risk signal`)."
	}
	return "QUALITY LEVEL. This project's .claude/project.json has no `quality` block. " +
			"Here, ask ONE quality question — at most once per plan — only when a STRONG risk signal is present: a schema or data migration; " +
			"auth, permissions or RBAC; payments or billing; data deletion. The other signals — a public API or contract change, " +
			"a running plan sized L or XL, a computed blast radius of ≥ 10 callers — do not justify the question on their own here. " +
			qualityQuestionFormat + " " + qualityDecisionCite + " " +
			"Otherwise ask no quality question, write no `**Quality:**` rows and behave as `off`.",
		"Quality level (no `quality` block): only when you asked the quality question, every phase doc carries a `**Quality:**` row " +
			"citing its D-n (`**Quality:** strict — D-3 (migration)`) — never below the answer, and " + qualityNeverOperatorOff +
			" Otherwise write no `**Quality:**` rows."
}
