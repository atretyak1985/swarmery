# tech-lead v1.2 Implementation Plan — task-type triage, ORCHESTRATION.md, workspace screenshots

**Started:** 2026-07-20 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

- **Task-id:** 2026-07-20-tech-lead-v12-triage
- **Spec:** [DESIGN.md](DESIGN.md) (approved 2026-07-20)
- **Repo:** /Volumes/Work/swarmery, branch `feat/tech-lead-triage-orchestration` off `main`

**Goal:** Extend the `core:tech-lead` orchestrator so it (1) triages tasks by *nature* (feature/bug/design/mixed) before size-based mode routing, (2) writes a mandatory human-readable `ORCHESTRATION.md` plan into the task workspace before the first subagent dispatch and appends `Loop N — corrected instructions` before every re-dispatch, and (3) enforces a screenshot convention (`{task-id}/screenshots/`) wired through `@verification-agent` and `@summary-generator`.

**Architecture:** All changes are agent-prompt markdown edits in `plugins/core/agents/` plus semver bumps and promptfoo eval cases. No scripts, hooks, or Go code change. The verify→fail→debugger loop, re-dispatch cap (2), delegation depth=1, and parallel groups are untouched (DESIGN.md "What does NOT change").

**Tech Stack:** Claude Code agent markdown, JSON manifests, promptfoo evals, bash CI-equivalents (`scan-flavor.sh`).

## Key architecture decisions (real paths)

| Decision | Where |
|---|---|
| Triage is a prompt section inside tech-lead, not a new agent | `plugins/core/agents/tech-lead.md` — new "Phase 0" section before "Mode Routing" |
| `ORCHESTRATION.md` complements, never replaces, `checkpoint.json` (machine state) and `logs/agents.md` (ledger) | tech-lead Outputs + Delegation Patterns sections |
| Screenshot dir is passed via brief, produced by browser-capable delegates | `plugins/core/agents/verification-agent.md` (new optional input `screenshots_dir`) |
| SUMMARY.md must cite screenshots + orchestration deviations | `plugins/core/agents/summary-generator.md` |
| Behavior locked by golden tests, `contains`/`regex` over `llm-rubric` where possible | `evals/promptfooconfig.yaml` |
| Minor semver: core 1.9.1 → 1.10.0 | `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` metadata.version |

## Phase sequencing

| Step | Doc | Repo area | Depends on | Parallelizable |
|---|---|---|---|---|
| 01 | step-01-tech-lead-triage.md | plugins/core/agents/tech-lead.md | — | with 02, 03, 05 |
| 02 | step-02-verification-agent-screenshots.md | plugins/core/agents/verification-agent.md | — | with 01, 03, 05 |
| 03 | step-03-summary-generator-references.md | plugins/core/agents/summary-generator.md | — | with 01, 02, 05 |
| 04 | step-04-semver-bumps.md | plugin.json + marketplace.json | 01–03 committed | no |
| 05 | step-05-eval-cases.md | evals/promptfooconfig.yaml | — (written); 01 (to *run*) | with 01–03 |
| 06 | step-06-verify-and-pr.md | whole repo | 01–05 | no (critical path tail) |

**Critical path:** 01 → 04 → 06. Steps 02/03/05 hang off the same commit train but touch disjoint files.

## Cross-cutting risks

| Risk | Mitigation |
|---|---|
| Prompt bloat degrades tech-lead routing (file is 354 lines) | Net addition budget ≤ 80 lines; reuse existing log-line style (`TRIAGE \|` mirrors `MODEL ROUTE \|`) |
| Brand/domain tokens leak into core prose | Only neutral placeholders; step-06 gates on `scan-flavor.sh` "✓ clean" |
| Eval flakiness on LLM-judged routing | `contains: debugger` / `contains: architecture-designer` hard assertions; rubric only as secondary |
| Consumers keep running cached v1.9.1 | Semver bump + marketplace version; local testing only via `claude --plugin-dir plugins/core` |

## Definition of Done

- [ ] All acceptance checkboxes in step-01…step-06 checked
- [ ] `bash scripts/scan-flavor.sh` → "✓ clean"
- [ ] All touched JSON parses; agent frontmatter rule (name/description in first 15 lines, leading `---`) holds
- [ ] Live smoke (`claude --plugin-dir plugins/core`): bug-shaped prompt yields `TRIAGE | type: bug` + ORCHESTRATION.md created before first dispatch
- [ ] promptfoo triage cases pass (manual run, needs ANTHROPIC_API_KEY)
- [ ] PR opened from `feat/tech-lead-triage-orchestration` with conventional-commit history
