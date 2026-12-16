# Migrating to core 4.0

Core 4.0 is a breaking release: six of the 13 agents core 3.0 shipped —
`architect`, `debugger`, `planner`, `ui-developer`, `system-improver`, and
`test-runner` — are no longer agents. Core now ships exactly the seven agents
its README decision AD-1 names. Consumers adopt via `/plugin update` as usual.

## Why

Core's own documented scope names a specific, smaller set of specialist
agents; the six removed generalists were redundant with that design and
created confusion about which tool to reach for — some were full standing
agents for work that is really a lighter-weight, on-demand capability (design
or planning), others were really knowledge that should assist whoever is
already working on the code (debugging, UI work) rather than a separate
persona to delegate to.

## Removed agents and where their work went

| 3.x agent | 4.0 home | Mode |
|---|---|---|
| `planner` | `planner` skill | `context: fork` — forks into an isolated, self-contained planning task |
| `architect` | `architect` skill | `context: fork` — forks into an isolated, self-contained design task |
| `system-improver` | `system-improver` skill | `context: fork` — forks into an isolated, self-contained diagnosis task |
| `debugger` | `debugger` skill | inline — loaded by whoever is already editing the code |
| `ui-developer` | `ui-developer` skill | inline — loaded by whoever is already building the UI |
| `test-runner` | folded into the `testing` skill | inline — the skill's run/report contract, including the `VERDICT:` line |

If your project depends on a removed agent by name, pin the old definition
project-locally: copy it from the 3.44.0 tag into your `.claude/agents/` —
project-local components override plugin ones by design.

## Invoking a fork-mode skill vs. an agent

`planner`, `architect`, and `system-improver` declare `context: fork` in
their `SKILL.md` frontmatter: invoking the skill runs it in an isolated
subagent context automatically, the same way `@planner`/`@architect`/
`@system-improver` used to. The brief you give it must be self-contained —
the fork starts with nothing else, the same as before. The only capability
lost is pinning `model:`/`effort:` directly on the dispatch; each skill's
`SKILL.md` names the model/effort it reasons best at, for when you need to
dispatch the fork explicitly through the `Agent` tool instead.

`debugger` and `ui-developer` no longer fork at all: load them into the
session already reading or editing the code (an implementation executor,
`@tech-lead` while triaging, or your own session) rather than dispatching a
separate agent.

## Routing changes

`@tech-lead`'s routing table no longer names a removed agent: a bug routes to
`@implementation-agent` with the `debugger` skill loaded; medium work invokes
the `planner` skill; large/codebase-wide work invokes the `architect` skill;
running tests routes to `@verification-agent` (the `testing` skill's
run/report contract). `run-plan` and its resources were updated the same way.

## Contract changes

- **No functional change to the plan format.** `plan/README.md` sequencing,
  `phase-N-<slug>.md`, checkbox ticks, `## Completion Report` — all unchanged,
  still documented by the `workspace-plans` skill.
- **`testing`'s run/report contract** now includes the `VERDICT: PASS | FAIL
  | INCONCLUSIVE` grammar `test-runner` used to emit — the `tools/swarmery`
  verify parser is unaffected.
- **Frontmatter.** The three fork-mode skills carry `context: fork` and
  `agent: general-purpose` — new frontmatter keys for core, not agent-only
  ones repurposed; they do not appear on any agent file.

## Domain packs

Low-risk prose mentions (`@core:<name>` in a pack agent's "Related"/"When not
to use it" section) were updated to name the replacement skill. **`jira-pack`
is not yet updated**: `jira-task-runner.md`, `jira-delivery/SKILL.md`, and
`jira-escalation/SKILL.md` dispatch `@debugger` and `@planner` directly as
part of their automated delivery pipeline (budget-sized stop conditions,
delegation tables). That is a behavioral dependency on the removed agents,
not a doc reference, and needs its own phase to redesign the dispatch (route
through `@implementation-agent` + the `debugger` skill, and the forked
`planner` skill) and re-verify jira-pack's own tests before bumping its
`plugin.json` semver.
