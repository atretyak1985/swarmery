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
| `system-improver` | `system-improver` skill until 4.3, removed in 4.4 | its input was a digest only the control plane built, and the control plane no longer builds it |
| `debugger` | `debugger` skill | inline — loaded by whoever is already editing the code |
| `ui-developer` | `ui-developer` skill | inline — loaded by whoever is already building the UI |
| `test-runner` | folded into the `testing` skill | inline — the skill's run/report contract, including the `VERDICT:` line |

If your project depends on a removed agent by name, pin the old definition
project-locally: copy it from the 3.44.0 tag into your `.claude/agents/` —
project-local components override plugin ones by design.

## Invoking a fork-mode skill vs. an agent

`planner` and `architect` declare `context: fork` in
their `SKILL.md` frontmatter: invoking the skill runs it in an isolated
subagent context automatically, the same way `@planner`/`@architect`
used to. The brief you give it must be self-contained —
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
to use it" section) were updated to name the replacement skill.

**`jira-pack`'s automated delivery pipeline was rerouted, not just its
prose.** `jira-task-runner.md`, `jira-delivery/SKILL.md`,
`jira-escalation/SKILL.md`, `jira-config/SKILL.md`, `jira-triage/SKILL.md`
and `README.md` dispatched `@debugger` and `@planner` directly as part of
the automated, budget-gated delivery pipeline — a real behavioral
dependency on the removed agents, not a doc reference. This is now:

- A reproduced defect, or a `class: change` red test that turns out to need
  root-cause diagnosis, routes to `@implementation-agent` instructed (via the
  materialized step file) to load the `debugger` skill
  (`Skill(skill: "core:debugger")`) before touching any code — `debugger` is
  inline knowledge now, not a separate agent with its own enforcement, so
  `jira.budget.maxAttempts`/`maxFiles` is `jira-delivery`'s own external gate
  for that dispatch, the same as every other.
- `jira-escalation`'s "too-large" path invokes the `planner` skill via the
  Skill tool (`Skill(skill: "core:planner")`); the skill's own `context:
  fork` frontmatter forks it into an isolated general-purpose session,
  mirroring exactly what dispatching a separate `@planner` agent used to do.
- The `jira.budget` defaults (`maxFiles: 5`, `maxAttempts: 3`) are no longer
  described as matching a separate agent's own enforced stop conditions —
  they are sized around the scope the `debugger` skill's method implies, and
  `jira-delivery`/`jira-triage` are the sole enforcement now.

`jira-pack`'s `plugin.json` was bumped `0.7.1` → `0.8.0` for this routing
change.
