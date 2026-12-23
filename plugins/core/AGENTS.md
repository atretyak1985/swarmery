# Core agents — roster and metadata registry

Core 3.0.0 consolidated the roster from 42 overconstrained agents (~94k words)
to 13 judgment-style agents (2026-09 audit remediation). Core 4.0.0 moved six
of those 13 — the generalists that are not in the roster below — to skills
(`plugins/core/skills/`); see "Where the six generalists went" below. Agent
frontmatter is limited to fields Claude Code actually consumes (`name`,
`description`, `model`, `effort`, `tools`, `disallowedTools`, `skills`,
`memory`, `isolation`, `maxTurns`, `color`, plus the docgen `docs:`
provenance block). Ownership/lifecycle metadata lives here, not in
frontmatter.

`permissionMode` was removed everywhere: Claude Code ignores it on plugin
subagents, so it never had runtime effect. Consumers grant allowances via
`permissions.allow` in their project `.claude/settings.json` — see
`overlays/example/settings.snippet.json`.

## Roster (7)

| Agent | Class | Model | Role in one line |
|---|---|---|---|
| tech-lead | orchestrator | opus | Understand → route by size → independent review gate → close with summary |
| researcher | no-edit | sonnet | Tech evaluation, impact analysis, context synthesis with citations |
| implementation-agent | executor | opus | Leaf code execution (step_file) or plan-execution orchestration (task_dir) |
| test-writer | executor | sonnet | Behavior-pinning tests in the project's stack |
| code-reviewer | read-only | opus | Multi-lens review (correctness, silent failures, contracts, plan, quality), VERDICT line |
| security-auditor | read-only | opus | OWASP + STRIDE with attack paths, VERDICT line |
| verification-agent | no-edit | haiku | Deterministic checks (build/type/lint/test), VERDICT line |

## Where the six generalists went (3.x → 4.0)

Core kept only the agents in the roster above; the rest are judgment-style
skills now — lighter-weight capabilities pulled in on demand instead of
standalone agents that competed with the roster above for "which tool do I
reach for".

| Former agent | Now | Mode |
|---|---|---|
| planner | `planner` skill | `context: fork` — self-contained planning task |
| architect | `architect` skill | `context: fork` — self-contained design task |
| system-improver | removed in 4.4 | its input was a digest only the control plane built, and the control plane no longer builds it |
| debugger | `debugger` skill | inline — loaded by whoever is already editing the code |
| ui-developer | `ui-developer` skill | inline — loaded by whoever is already building the UI |
| test-runner | folded into the `testing` skill | inline — the skill's run/report contract |

A consumer that depended on one of these as an agent can pin the old
definition project-locally (`.claude/agents/<name>.md`) — project-local
components override plugin ones by design.

**Two restricted classes, named honestly.** `code-reviewer` and
`security-auditor` are **read-only**: no write tools and no `Bash` at all, so
they cannot mutate state even by accident. They review from what they are given
(the diff file the orchestrator wrote) plus the tree via Read/Glob/Grep, and
defer any build/test/scanner run to `@verification-agent` or the caller.

`researcher` and `verification-agent` are **no-edit**, not read-only: no
write tools, but `Bash` is unscoped, because running suites and builds is
their job. An unscoped `Bash` is a write channel, so "no-edit" is the honest
label. `tools:` cannot express scoping — it takes exact tool names, `mcp__*`
patterns, or `Agent(...)`, and the scoped `Bash(git diff:*)` form only works
in `permissions.allow`. A consumer who wants a hard boundary rather than a
prompt-level one scopes or denies `Bash` in their own project settings; a
validator rule fails the build if the scoped form ever appears in `tools:`.

The other three agents (tech-lead, implementation-agent, test-writer) declare
no `tools:` and inherit the session's full set. Verdict-emitting agents end
with the platform grammar `VERDICT: PASS | FAIL | INCONCLUSIVE` (the only
grammar `tools/swarmery/internal/verify` parses).

## Where the removed 34 went (2.x → 3.0 mapping)

| Removed agent | Now |
|---|---|
| full-stack-feature | @tech-lead (routing judgment) |
| prompting-agent | @planner (executor prompts are part of the plan) |
| task-planner, implementation-planner, task-decomposer | @planner |
| architecture-designer, api-designer, database-designer | @architect |
| migration-agent, migration-helper | @architect (design/safety) + @implementation-agent (execution); checklist in `migration-check` skill |
| tech-researcher, context-gatherer, downstream-analyzer | @researcher (context breadth → built-in Explore) |
| react-specialist, ui-designer | @ui-developer |
| build-error-resolver, ci-incident-responder, performance-monitor, performance-optimizer | @debugger |
| quality-checker, code-auditor, plan-reviewer, contract-validator, silent-failure-hunter | @code-reviewer |
| summary-generator, task-documenter, post-task-completion, retrospective-agent | `session-closeout` skill |
| guardrail-checker | `guardrails` skill (APPROVED/REJECTED contract preserved) |
| commit-message | `git-commit` skill |
| pr-generator | `pr-generator` skill |
| sprint-review | `sprint-review` skill |
| founder-reality-check | `founder-reality-check` skill |
| sre-orchestrator | `sre-operations` skill |

A consumer that depended on a removed agent name can pin the old definition
project-locally (`.claude/agents/<name>.md`) — project-local components
override plugin ones by design.

## Metadata

| Agent | Owner | Since |
|---|---|---|
| tech-lead | platform-team | 1.0 (rewritten 3.0) |
| implementation-agent | platform-team | 1.0 (rewritten 3.0) |
| security-auditor | platform-team | 1.0 (rewritten 3.0) |
| verification-agent | platform-team | 1.0 (rewritten 3.0) |
| test-writer | platform-team | 1.0 (rewritten 3.0) |
| code-reviewer | platform-team | 3.0 |
| researcher | platform-team | 3.0 |
