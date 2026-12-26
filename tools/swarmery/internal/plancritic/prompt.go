// Package plancritic asks a fresh, read-only session what is weakest in a plan
// the planning wizard has just written, parses its answer and stores it
// (plan 101, AD-1). The critic is told nothing about the interview the plan grew
// from (AD-3): BuildPrompt takes no wizard row, so interview text has no way in.
package plancritic

import (
	"fmt"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
)

// BuildPrompt is the critic's whole prompt: the plan dir and the project root it
// may read, the brief of the probe (specs/101-plan-critic/research.md) and the
// closing json block of AD-5. daemonPort feeds the daemon-API rule the reviewers
// carry too.
func BuildPrompt(root, planDir string, daemonPort int) string {
	return fmt.Sprintf(promptTemplate, planDir, root, verify.DaemonAPINotice(daemonPort))
}

const promptTemplate = "Another session wrote the plan in `%[1]s`, and the operator is about to approve it. " +
	"Your job is to find what is weakest in it. You did not write this plan and owe it no defence; " +
	"you were told nothing about the conversation it grew from, on purpose.\n" +
	`
Where to look:
- The plan: every file in ` + "`%[1]s`" + ` (README.md first, then spec.md, research.md and the rest).
- The code it is about: the project root ` + "`%[2]s`" + `. Read the files the plan cites and check its claims against them.
- Stay inside the project root. You have read tools only (Read, Grep, Glob); you change nothing.

What to report:
- Always the single weakest point.
- Up to four more, and only if each is worth changing the plan for. At most five points in total; fewer is better than padding.
- For each point: what is wrong; evidence as file:line references you actually read; the cost of leaving it as it is; the change you propose; your confidence (high, medium or low); and the plan file the change belongs to (relative to the plan dir, e.g. README.md).
- What you did not check, so nobody reads your silence as approval.
- Keep it under 500 words. Write the text in the language of the README's ` + "`## In plain words`" + ` section.

%[3]s

End your reply with exactly one fenced json block, and put nothing after it:

` + "```json" + `
{"points":[{"what":"","evidence":["path/to/file.go:123"],"cost":"","change":"","confidence":"high","file":"README.md"}],"not_checked":""}
` + "```" + `
`
