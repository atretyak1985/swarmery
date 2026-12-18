# Design: implementation-agent v1.1 — dual-mode (leaf + plan-execution)

- **Task-id:** 2026-07-21-implementation-agent-dual-mode
- **Status:** Approved by user (interactive, 2026-07-21)
- **Repo:** /Volumes/Work/swarmery, branch `feat/implementation-agent-plan-execution` off main (PR #65 merged — tech-lead v1.2 / ORCHESTRATION.md convention available on main)

## Problem

`plugins/core/agents/implementation-agent.md` (v1.0.0) is a Phase 4 leaf: it writes code itself for ONE step_file handed over by @tech-lead and explicitly "cannot spawn subagents". There is no agent that takes a ready workspace plan (`<task-dir>/plan/README.md` + `step-NN-*.md` with copy-paste Agent prompts and Acceptance criteria) and executes it step by step: dispatch per-step subagent → verify vs step doc → loop with corrected prompt → SUMMARY → archive. The user wants implementation-agent itself to do this.

## Decision — dual mode by input shape (falsifiable)

| Input | Mode | Behavior |
|---|---|---|
| `step_file` (single step doc) — how orchestrators dispatch it | **Leaf** | Today's behavior, unchanged: implement code itself, no subagents |
| `task_dir` (dir containing `plan/README.md` + `plan/step-NN-*.md`), direct user invocation | **Plan-execution** | Orchestrate step-by-step plan execution (loop below) |

Anti-nesting guard: orchestrators must never pass `task_dir` (one-sentence rule added to tech-lead.md); if implementation-agent receives `task_dir` while running as a subagent, it refuses and returns to the dispatcher. Delegation depth stays 1: in plan-execution mode implementation-agent IS the dispatch point and its executors are leaves.

## Plan-execution loop

1. Read `plan/README.md` (sequencing table, dependencies) + all step docs; task-id = dir name convention `yyyy-mm-dd-<slug>` (leaf dir name may be the slug alone — resolve id as `YYYY-MM-DD-<leafname>` from the dir path).
2. Write `{task-dir}/ORCHESTRATION.md` BEFORE the first dispatch (v1.2 convention, adapted sections: plan overview, planned subagents per step, verification strategy, screenshot points for UI steps).
3. Per step, in README order: extract the step doc's copy-paste agent prompt section ("Copy-paste agent prompt" / "Agent prompt"); dispatch the agent NAMED in the step doc, else a general-purpose executor, with that prompt verbatim + report-back format.
4. On return: run the step's verification commands; check EVERY Acceptance criteria checkbox against reality (not the subagent's claims).
5. Criteria unmet → append `## Loop {N} — corrected instructions` (v1.2 template: Failed / Brief delta / Why this succeeds now) to ORCHESTRATION.md, re-dispatch with the corrected prompt. Max 3 loops per step, then escalate to the user.
6. Criteria met → tick the checkboxes in the step doc, proceed to the next step respecting depends-on.
7. After all steps: write `SUMMARY.md` into the task dir (result, per-step agents/loops, deviations, follow-ups) → archive: `bash "${CLAUDE_PLUGIN_ROOT}/bin/agent-work.sh" complete <task-id>` (existing CLI: README→done + move to `workspace/archive/YYYY/MM/DD/`). Never archive with unmet criteria or skipped steps.

## Files touched

| File | Change |
|---|---|
| `plugins/core/agents/implementation-agent.md` | Dual-mode: mode-selection rule, `task_dir` input, Plan-execution process section, scoped "cannot spawn subagents (leaf mode)", self-check + anti-patterns + failure-mode additions; maxTurns 40→120; version 1.0.0→1.1.0 |
| `plugins/core/agents/tech-lead.md` | One sentence in Delegation Patterns: dispatch @implementation-agent with a single `step_file` only, never `task_dir`; version 1.2.0→1.2.1 |
| `plugins/core/.claude-plugin/plugin.json` + `.claude-plugin/marketplace.json` | core 1.10.0→1.11.0 |
| `evals/promptfooconfig.yaml` | 2 golden tests: task_dir → describes ORCHESTRATION.md + per-step dispatch + criteria loop + archive; step_file → no subagents |

## Verification / DoD

- `scan-flavor.sh` ✓ clean; JSON/YAML parse; frontmatter rule holds; clean tree
- Live headless smoke (`claude -p --plugin-dir plugins/core`): invoke @implementation-agent with a real task_dir containing a tiny 1-step plan; observe ORCHESTRATION.md before dispatch, subagent dispatch with the step's prompt, criteria check, SUMMARY, archive move
- promptfoo cases committed (run manual — needs ANTHROPIC_API_KEY)
- PR opened

## Risks

- Mode confusion: model enters plan-execution when tech-lead passes a step_file → mitigated by input-shape rule + anti-pattern + eval case + tech-lead guard sentence.
- maxTurns: 120 chosen for ~6-step plans with loops (each step ≈ dispatch+verify ≈ 4-6 turns, loops ×3 worst case).
- agent-work.sh env: `complete` needs AGENT_WORKSPACE_ROOT/AGENT_PROJECT — resolved from `.claude/project.json` at runtime per repo convention; failure to resolve = report, don't improvise paths.
