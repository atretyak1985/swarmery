# Agents → skills: shrink the agent roster to roles that need isolation

**Started:** 2026-12-16 · **Status:** active

## In plain words

This plan addresses how AI coding "agents" (isolated helper sessions with their own tools and knowledge) are organized in this toolset. Many of these agents were really just domain knowledge wrapped in an isolated session — but a two-month usage analysis showed that isolation was often wasted: the useful knowledge frequently never reached the actual working session, especially for a class of automated runs that don't invoke agents at all. So most of that knowledge sat unused in places the real work never touched.

When the plan is complete, only agents that genuinely need a separate, isolated session (because they require restricted tools, independent/blind execution, read-only checking, or running many things in parallel) will remain as agents. Everything else — mostly specialized domain knowledge for particular technical areas — will be converted into "skills," a lighter mechanism that gets pulled directly into whatever session is doing the work, including the automated runs that previously missed it entirely.

The work is split into: tightening up one place where two parts of the system describe the same roles by hand (to catch drift between them), converting the specialized domain agents into skills, converting a second group of general-purpose but lightly-used agents into skills, and separately digging into which part of the system is responsible for the single largest cost driver before changing anything about it.

Open risks: converting things to skills could break hidden references scattered across tests, documentation, and usage tracking; external users who reference the old agents directly could see things break; a skill might fail to activate if its description isn't specific enough; and some historical usage-tracking data will be lost for anything renamed or removed.

**Task:** `2026-12-16-agents-to-skills` · workspace dir `swarmery/workspace/working/2026/12/16/agents-to-skills/`
**Evidence:** `../research/agent-usage.md` (daemon DB, events 2026-10-17 … 2026-12-16, ~2 months)

## Objective

Keep agent files only where a separate context buys something real (tool limits, read-only review,
blind test writing, parallel fan-out, a controller persona), and move pure domain knowledge into skills,
so the knowledge reaches the session that actually writes the code — including daemon phase runs,
which pass no `--agent` today and therefore never see any domain agent.

The plan orchestration model does NOT change: the controller (`claude -p --agent tech-lead` + `run-plan`)
keeps handing every phase to its own daemon phase run (`planrun.ModeOrchestrate`). Those are separate
sessions, not Agent-tool subagents, and they are the reason runs are isolated, resumable and multi-repo.

## What the data says (2 months)

| Signal | Number |
|---|---|
| Subagent dispatches | 926, of which built-ins 432 (`general-purpose` 360) |
| Plugin agents used as subagents | implementation-agent 156, code-reviewer 151, security-auditor 44, tech-lead 36, ui-developer 34; debugger/planner/researcher/test-writer/architect 1–16 each |
| Main-thread `--agent` (plan runs) | tech-lead 53, implementation-agent 16 |
| Skill invocations recorded | 220 (run-plan 79, workspace-plans 21); slash-invoked skills are not recorded, so this undercounts |
| Subagent cost | ≈ $2 950 of $10 940 total; general-purpose + implementation-agent ≈ $2 086 |
| Never-run agents | 20 of 34 registered — every uav/web/infra/iot pack agent, core:system-improver, core:test-runner (+ project-local agents of other consumer projects, out of scope here) |

## Architecture decisions

- **AD-1 Keep as agents** (isolation or tool limits are the point): `code-reviewer` (read-only),
  `verification-agent`, `test-writer` (blind brief), `security-auditor` (no write tools), `researcher`
  (fan-out), `implementation-agent` (worktree leaf executor), `tech-lead` (controller persona via `--agent`).
- **AD-2 Domain specialists become skills.** 11 pack agents (`plugins/{uav,web,infra,iot}-pack/agents/*.md`)
  → `plugins/<pack>/skills/<name>/SKILL.md`, knowledge only; persona, model and tool frontmatter dropped.
  `design-pack/design-implementer` and `jira-pack/jira-task-runner` stay agents (multi-step workflows
  with their own tool needs; jira-task-runner is the only agent board cards reference).
- **AD-3 Low-use core generalists become skills**: `architect`, `debugger`, `planner`, `ui-developer`,
  `system-improver`, `test-runner`. Where isolation is still wanted, use `context: fork` + `agent:` in the
  skill frontmatter (Claude Code skills docs) instead of a separate agent file.
- **AD-4 One source of truth for daemon-restated contracts.** `tools/swarmery/internal/phaserun/roles.go`
  and `review.go` restate implementation-agent / code-reviewer / verification-agent by hand. Add a drift
  check so an edit to one side fails CI until the other side is reviewed.
- **AD-5 Measure before touching general-purpose.** It is the largest single spender, but its callers
  (interactive sessions, graphify fan-out, tech-lead ad-hoc dispatch) are not attributed yet.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Contract drift check | `phase-1-contract-drift-check.md` | — |
| 2 | Pack specialists → skills | `phase-2-pack-specialists-to-skills.md` | — |
| 3 | Core generalists → skills | `phase-3-core-generalists-to-skills.md` | 2 |
| 4 | Attribute general-purpose spend | `phase-4-attribute-general-purpose.md` | — |

Critical path: 2 → 3. Phases 1 and 4 are independent and can run in parallel with 2.

## Risks

- **Hidden references.** Agents are wired into evals (`evals/`), `validate-agent-refs.sh`, docgen counts,
  `internal/lessons` confounders (`phaserun.SpawnedRoles`), `agentsync`/`improve` and docs. Each phase
  greps for every name it removes and updates or deletes the reference.
- **Consumers with `@<pack>:<agent>` in their own `.claude/`** break on update. Mitigation: major-bump
  the affected packs and list the renames in each pack's CHANGELOG entry.
- **Skill auto-trigger misses.** A skill fires on its description; a vague one never loads. Each converted
  skill gets a `description` that names concrete triggers, plus one promptfoo routing case where an eval
  for the old agent existed.
- **Analytics continuity.** The dashboard's agent analytics lose history for removed names; acceptable,
  note it in the phase report.

## Definition of Done

- Agent roster = AD-1 list + design-implementer + jira-task-runner; every other former agent exists as a skill.
- `scripts/scan-flavor.sh`, `scripts/validate-agent-refs.sh`, `scripts/docgen/apply-counts.sh --check`,
  `scripts/docgen/check-coverage.sh`, `scripts/tests/*.test.sh` all green; `tools/swarmery` `make test` green.
- Contract drift check runs in swarmery CI.
- Phase 4 report states which callers produce general-purpose spend and recommends a follow-up (or none).
