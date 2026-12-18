# Design: tech-lead v1.2 — task-type triage, orchestration plan artifact, workspace screenshots

- **Task-id:** 2026-07-20-tech-lead-v12-triage
- **Date:** 2026-07-20
- **Status:** Approved by user (interactive brainstorm, 2026-07-20)
- **Target repo:** /Volumes/Work/swarmery (marketplace repo)

## Problem

`plugins/core/agents/tech-lead.md` (v1.1.0) orchestrates by **size** only (Micro/Sprint/Full/Dynamic mode routing) and always drives the 9-phase pipeline. Three gaps against the desired orchestrator behavior:

1. **No task-nature triage.** A bug report enters the same Phase 2→3 planning pipeline as a feature; `@debugger` is only reached as Phase 4/5 *failure recovery*. An architecture change only gets `@architecture-designer` if the task happens to be Full mode.
2. **No upfront orchestration plan.** The workspace gets `checkpoint.json` (machine state) and `logs/agents.md` (post-hoc delegation rows), but no human-readable document written *before* the first dispatch stating: which subagents will run, in what order, how results will be verified, and — critically — no recorded "corrected instructions" when a quality-gate failure forces a re-dispatch loop.
3. **No screenshot convention.** `browser-verification` skill exists, but screenshots are not required to land in the task workspace dir or be referenced from `SUMMARY.md`.

## Decision 1 — Phase 0: task-type triage (new, before Mode Routing)

Tech-lead classifies the task itself (no subagent) on an axis **orthogonal** to size:

| Type | Signals | Route |
|---|---|---|
| `feature` | new functionality, "add/implement" | Existing path: Phase 2 trio → `@task-planner` (<1w) / `@implementation-planner` (>1w or >3 phases) |
| `bug` | "broken", regression, stacktrace, "не працює" | `@debugger` FIRST (root-cause analysis before any planning). If RCA fix is Micro-scale (≤30 LOC) → Micro path with `@implementation-agent`. If RCA reveals larger change → re-enter `feature` route with the RCA artifact as Phase 2 input |
| `design` | component boundary changes, new subsystem, "change architecture" | Force Phase 3.5 with `@architecture-designer` regardless of mode (today 3.5 is Full-only) |
| `mixed` | bug whose fix requires redesign | Enter as `bug`; escalate to `design` route when RCA proves it |

Log line (mirrors existing `MODEL ROUTE` convention):
`TRIAGE | type: {feature|bug|design|mixed} | mode: {Micro|Sprint|Full|Dynamic} | rationale: {1 sentence}`

Mode routing (size axis) stays untouched and runs after triage.

## Decision 2 — `ORCHESTRATION.md` artifact (new, mandatory)

Written to `${AGENT_WORKSPACE_ROOT}/${AGENT_PROJECT}/workspace/working/{YYYY}/{MM}/{DD}/{slug}/ORCHESTRATION.md` **before the first subagent dispatch**. Required sections:

1. **Triage & mode** — verdict + rationale (copies the TRIAGE log line).
2. **Planned subagents** — table: agent | phase | purpose | parallel-group | expected artifact.
3. **Verification strategy** — exact commands (typecheck/build/test), ACCEPT/RE-DISPATCH criteria per delegation, whether browser verification is needed.
4. **Screenshot points** — for UI-affecting tasks: which states get captured, target filenames.
5. **`## Loop N — corrected instructions`** (appended per quality-gate failure, BEFORE the re-dispatch): what failed (evidence: command + output excerpt), what changes in the subagent brief, why the corrected instructions should succeed. Re-dispatching without this section is an anti-pattern.

Relationship to existing artifacts: `checkpoint.json` remains the machine-readable resume state; `logs/agents.md` remains the per-delegation ledger; `ORCHESTRATION.md` is the human-readable plan + decision journal. No duplication of content: agents.md rows stay one-line, orchestration loop sections carry the reasoning.

## Decision 3 — Screenshot convention (new)

- Location: `{task-id}/screenshots/NN-phase{X}-{slug}.png` inside the task workspace dir.
- Producers: whichever agent drives the browser (`@verification-agent`, `@react-specialist`, `@ui-designer`, or tech-lead itself in Micro mode) receives the target dir in its brief.
- `SUMMARY.md` (Phase 8, `@summary-generator`) MUST reference captured screenshots and list deviations from `ORCHESTRATION.md` (planned vs actual subagents/loops).

## What does NOT change

- The verify→fail→`@debugger`→Phase 4→re-gate loop (recovery table row "Phase 5 FAIL").
- Max 2 re-dispatch rounds per subagent, then user escalation.
- Delegation depth = 1; parallel groups (Phase 2 trio, Phase 5 quartet, 8+9 pair); model routing ladder.
- `workspace/plans/` frozen-history rule; task dir layout otherwise.

## Files touched (real paths)

| File | Change |
|---|---|
| `plugins/core/agents/tech-lead.md` | Add Phase 0 triage section + routing table; add ORCHESTRATION.md contract (Outputs + Process + Self-check + Anti-patterns); add screenshot rule; version 1.1.0 → 1.2.0 |
| `plugins/core/agents/verification-agent.md` | Accept optional `screenshots_dir` input; save browser evidence there |
| `plugins/core/agents/summary-generator.md` | SUMMARY.md must reference screenshots + orchestration-plan deviations |
| `plugins/core/.claude-plugin/plugin.json` | Minor semver bump |
| `.claude-plugin/marketplace.json` | `metadata.version` tracks core version |
| `evals/` (promptfoo config) | New golden test: bug-shaped input → tech-lead routes to `@debugger` first, not `@task-planner`; feature input → planner; triage log line format |

## Verification (Definition of Done)

- `bash scripts/scan-flavor.sh` → "✓ clean" (new prose must stay vendor-neutral; use `<mainApp>`-style placeholders).
- Agent frontmatter check: `name:`/`description:` within first 15 lines (CI rule) — unchanged but re-verified.
- JSON manifests parse (`node -e "JSON.parse(...)"`).
- Live session smoke: `claude --plugin-dir plugins/core`, prompt `@tech-lead` with a toy bug → observe `TRIAGE | type: bug` and ORCHESTRATION.md creation in workspace.
- promptfoo eval for the triage cases passes (run manually; not in CI).

## Risks

- **Prompt bloat:** tech-lead.md is already 354 lines; additions must be compact (~60-80 lines net) or routing quality degrades. Mitigation: fold triage into existing Mode Routing section, reuse log-line conventions.
- **Eval flakiness:** LLM-judged routing tests can flap. Mitigation: use `contains`/`regex` assertions on the `TRIAGE |` log line per repo convention.
- **Consumer drift:** installed sessions run from plugin cache. Mitigation: semver bump + `/plugin update`; local testing only via `--plugin-dir`.
