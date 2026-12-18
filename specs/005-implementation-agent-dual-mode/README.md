# implementation-agent v1.1 Implementation Plan — dual-mode (leaf + plan-execution)

**Started:** 2026-07-21 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax for tracking.

- **Task-id:** 2026-07-21-implementation-agent-dual-mode
- **Spec:** [DESIGN.md](DESIGN.md) (approved 2026-07-21)
- **Repo:** /Volumes/Work/swarmery, branch `feat/implementation-agent-plan-execution` off fresh main

**Goal:** implementation-agent keeps its Phase 4 leaf role unchanged (input `step_file`) and gains a plan-execution mode (input `task_dir`): walk `plan/step-NN` docs in order, dispatch each step's copy-paste Agent prompt to the right subagent, verify against the step's Acceptance criteria, loop with corrected instructions (ORCHESTRATION.md `Loop N`, max 3/step), then SUMMARY.md and archive via `agent-work.sh complete`.

**Architecture:** prompt-markdown edits only + semver + evals. Mode selection is by input shape; anti-nesting guard on both sides (implementation-agent refuses `task_dir` as subagent; tech-lead forbidden to pass it).

## Phase sequencing

| Step | Doc | Files | Depends on | Parallelizable |
|---|---|---|---|---|
| 01 | step-01-implementation-agent-dual-mode.md | plugins/core/agents/implementation-agent.md | — (creates branch) | no (main edit) |
| 02 | step-02-tech-lead-guard-and-semver.md | tech-lead.md, plugin.json, marketplace.json | 01 (same branch) | no |
| 03 | step-03-eval-cases.md | evals/promptfooconfig.yaml | 01 (to run; write anytime) | with 02 |
| 04 | step-04-verify-smoke-pr.md | none (gates + smoke + PR) | 01–03 | no (tail) |

**Critical path:** 01 → 02 → 04.

## Risks

| Risk | Mitigation |
|---|---|
| Mode confusion (plan-exec triggered by orchestrator dispatch) | Input-shape rule stated 3× (mode table, anti-pattern, tech-lead guard) + eval case |
| Prompt bloat (file is 191 lines) | Net addition budget ≤ 110 lines; reuse v1.2 templates (Loop N) by reference |
| agent-work.sh `complete` env unresolved in smoke | Smoke runs with AGENT_WORKSPACE_ROOT/AGENT_PROJECT from repo's own .claude/project.json (self-hosting) |

## Definition of Done

- [ ] All step acceptance checkboxes checked
- [ ] `scan-flavor.sh` ✓ clean; JSON + YAML parse; frontmatter rule holds; clean tree
- [ ] Live smoke: tiny 1-step plan executed end-to-end by @implementation-agent in plan-execution mode (ORCHESTRATION.md → dispatch → criteria check → SUMMARY → archived dir exists under workspace/archive/)
- [ ] PR opened off `feat/implementation-agent-plan-execution`
