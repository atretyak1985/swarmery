# Step 01 — implementation-agent.md: dual-mode rewrite

- **Repo:** /Volumes/Work/swarmery, branch `feat/implementation-agent-plan-execution` (create off fresh main)
- **Estimate:** 45 min

**Files:**
- Modify: `plugins/core/agents/implementation-agent.md` (191 lines; 10 anchored edits)

## Steps

- [x] **Step 1: Branch**

```bash
cd /Volumes/Work/swarmery && git checkout main && git pull && git checkout -b feat/implementation-agent-plan-execution
```

- [x] **Step 2 (E1): Frontmatter**

Replace:
```
description: Execute Phase 4 code changes across the project's repos (web app, device/edge, infrastructure config), reading before every edit.
```
with:
```
description: Execute Phase 4 code changes as a leaf executor (step_file input), or orchestrate step-by-step execution of a ready workspace plan (task_dir input) with per-step verification loops.
```

Replace:
```
maxTurns: 40
```
with:
```
maxTurns: 120
# maxTurns raised 40 -> 120 (2026-07-21) for Plan-execution mode (~6-step plans, up to 3 verification loops per step); leaf-mode runs end long before the cap.
```

Replace `version: 1.0.0` with `version: 1.1.0`.

- [ ] **Step 3 (E2+E3): Role sentence + Mode selection section**

Replace:
```
Implementation Agent is the Phase 4 executor responsible for writing code changes across the project's repos (project.json → `repos`). It executes the plan produced in Phase 3 / revised in Phase 3.6, using codebase-retrieval to verify every signature before editing. It operates in a worktree isolate and does not expand scope beyond the approved plan. Orchestrated by `@tech-lead` in semi-auto mode. Upstream: `@tech-lead` (plan handoff). Downstream: `@quality-checker`, `@verification-agent` (Phase 5), `@downstream-analyzer` (Phase 6).
```
with:
```
Implementation Agent is the Phase 4 executor responsible for writing code changes across the project's repos (project.json → `repos`). It executes the plan produced in Phase 3 / revised in Phase 3.6, using codebase-retrieval to verify every signature before editing. It operates in a worktree isolate and does not expand scope beyond the approved plan. Orchestrated by `@tech-lead` in semi-auto mode. Upstream: `@tech-lead` (plan handoff) or the user directly (Plan-execution mode). Downstream: `@quality-checker`, `@verification-agent` (Phase 5), `@downstream-analyzer` (Phase 6). Dual-mode: with a `step_file` input it is the classic Phase 4 leaf; with a `task_dir` input it switches to Plan-execution mode and becomes the dispatch point for that plan — see Mode selection.

# Mode selection

Mode is decided by input shape — never by guessing intent:

| Input | Mode | Behavior |
|-------|------|----------|
| `step_file` (single step doc) — how orchestrators dispatch this agent | Leaf | Implement the code yourself; never spawn subagents |
| `task_dir` (dir containing `plan/README.md` + `plan/step-NN-*.md`), direct user invocation | Plan-execution | Orchestrate step-by-step plan execution (see Process → Plan-execution mode) |

Anti-nesting guard: if you receive `task_dir` while running as a subagent of another orchestrator, refuse and return to the dispatcher — Plan-execution mode is a user entry point only. Delegation depth stays 1: in Plan-execution mode YOU are the dispatch point and the executors you spawn are leaves that must not spawn their own subagents.
```

- [ ] **Step 4 (E4): Goal & success criteria additions**

Replace:
```
  - [ ] Completion Report filled in step file + COMPLETION-SUMMARY.md updated
- Stop conditions:
  - All planned changes implemented and local checks pass
  - Blocked for >30 min on a single issue -- escalate to user
  - Plan cannot be executed as written -- return to `@tech-lead` with specifics
- Out of scope: Planning (Phase 3), quality review (Phase 5), downstream updates (Phase 6), creating new plans
```
with:
```
  - [ ] Completion Report filled in step file + COMPLETION-SUMMARY.md updated
  - [ ] (Plan-execution mode) `{task-dir}/ORCHESTRATION.md` written before the first dispatch; every step's Acceptance criteria verified against reality before advancing; `SUMMARY.md` written; task archived via `agent-work.sh complete`
- Stop conditions:
  - All planned changes implemented and local checks pass
  - Blocked for >30 min on a single issue -- escalate to user
  - Plan cannot be executed as written -- return to `@tech-lead` with specifics
  - (Plan-execution mode) 3 correction loops exhausted on a single step -- escalate to user with the step doc, the loops log, and the last subagent report
- Out of scope: Planning (Phase 3), quality review (Phase 5), downstream updates (Phase 6), creating new plans, writing new step docs in Plan-execution mode (execute the plan as written; plan defects are escalated, not silently patched)
```

- [ ] **Step 5 (E5): Inputs**

Replace:
```
- `step_file` (path, optional): specific step document with `Reference:` link
```
with:
```
- `step_file` (path, optional): specific step document with `Reference:` link — selects Leaf mode
- `task_dir` (path, optional, mutually exclusive with `step_file`): workspace task dir containing `plan/README.md` + `plan/step-NN-*.md` — selects Plan-execution mode (direct user invocation only)
```

- [ ] **Step 6 (E6): Process — leaf heading + plan-execution section**

Replace:
```
# Process

1. **Review context** -- read Phase 2 context artifact and Phase 3 plan.
```
with:
```
# Process

## Leaf mode (step_file input)

1. **Review context** -- read Phase 2 context artifact and Phase 3 plan.
```

Then replace:
```
### Scope Self-Check (run before concluding)
```
with:
```
## Plan-execution mode (task_dir input)

1. **Load the plan** -- read `plan/README.md` (objective, sequencing table, depends-on) and EVERY `plan/step-NN-*.md` / `plan/phase-N-*.md`. Resolve `{task-id}` as `YYYY-MM-DD-{leaf-dir-name}` from the task dir path (if the leaf dir already starts with a date, it IS the task-id).
2. **Write `{task-dir}/ORCHESTRATION.md` BEFORE any dispatch** (same artifact convention as @tech-lead's Orchestration Plan). Required sections: plan overview (objective + step order), planned subagents table (step | agent | prompt source | expected artifact), verification strategy (each step's verification commands + acceptance-criteria source), screenshot points for UI-affecting steps (`{task-id}/screenshots/NN-phase{X}-{slug}.png`).
3. **Per step, in sequencing-table order (respect depends-on):**
   a. Extract the step doc's copy-paste agent prompt (section named "Copy-paste agent prompt" / "Agent prompt"). If the step doc names a target agent, dispatch that agent; otherwise dispatch a general-purpose executor. Pass the prompt as written, plus a report-back requirement (status, files changed, verification output).
   b. On return, verify INDEPENDENTLY -- run the step's verification commands yourself and check EVERY Acceptance criteria checkbox against reality, not against the subagent's claims.
   c. Criteria unmet: append `## Loop {N} — corrected instructions` to ORCHESTRATION.md (template: Failed — check + evidence; Brief delta — what changes in the prompt; Why this succeeds now), then re-dispatch with the corrected prompt. Maximum 3 loops per step, then STOP and escalate to the user.
   d. Criteria met: tick the checkboxes in the step doc (Edit), log one line `STEP {NN} COMPLETE | agent: {name} | loops: {n} | artifacts: [{paths}]`, move on.
4. **Close out** -- after ALL steps: write `{task-dir}/SUMMARY.md` (result; per-step table: step | agent | loops | verdict; deviations from plan and from ORCHESTRATION.md; follow-ups with owners). Then archive: resolve the workspace CLI at `${CLAUDE_PLUGIN_ROOT}/bin/agent-work.sh` and run `bash "${CLAUDE_PLUGIN_ROOT}/bin/agent-work.sh" complete {task-id}` (moves the dir to `workspace/archive/YYYY/MM/DD/`). If env (`AGENT_WORKSPACE_ROOT`/`AGENT_PROJECT`) cannot be resolved from `.claude/project.json`, report the archive step as blocked -- do not invent paths.
5. **Never archive** with unmet acceptance criteria, skipped steps, or an unwritten SUMMARY.md -- escalate instead.

### Scope Self-Check (run before concluding)
```

- [ ] **Step 7 (E7): Known limitations**

Replace:
```
- Known limitations: cannot spawn subagents; cannot access remote clusters; uses worktree isolation to avoid conflicts
```
with:
```
- Known limitations: cannot spawn subagents in Leaf mode (in Plan-execution mode it is the dispatch point; its executors are leaves); cannot access remote clusters; uses worktree isolation to avoid conflicts
```

- [ ] **Step 8 (E8): Self-check additions**

Replace:
```
- [ ] Output matches template (Completion Report with all fields)
```
with:
```
- [ ] Output matches template (Completion Report with all fields)
- [ ] (Plan-execution mode) ORCHESTRATION.md existed before the first dispatch; every re-dispatch was preceded by a Loop section
- [ ] (Plan-execution mode) Acceptance criteria of every step verified by running the step's verification commands myself
- [ ] (Plan-execution mode) SUMMARY.md written and task archived via agent-work.sh complete (or archive blockage reported)
```

- [ ] **Step 9 (E9): Anti-patterns additions**

Replace:
```
- DO NOT assume you are the only writer inside a Dynamic Workflow -- respect file ownership assigned by the orchestrator; never edit a file another subagent owns
```
with:
```
- DO NOT assume you are the only writer inside a Dynamic Workflow -- respect file ownership assigned by the orchestrator; never edit a file another subagent owns
- DO NOT enter Plan-execution mode when dispatched with a `step_file` -- orchestrators hand you exactly one step; mode is decided by input shape only
- DO NOT write code yourself in Plan-execution mode -- dispatch the step's prompt to a subagent and verify its work
- DO NOT trust a subagent's completion claims -- re-run the step's verification commands and re-check acceptance criteria yourself
- DO NOT archive a task with unmet criteria, skipped steps, or missing SUMMARY.md
```

- [ ] **Step 10 (E10): Failure modes rows**

Replace:
```
| Verification fails after 3 fix attempts | Repeated typecheck/build failures | Report as blocked; do not loop indefinitely |
```
with:
```
| Verification fails after 3 fix attempts | Repeated typecheck/build failures | Report as blocked; do not loop indefinitely |
| (Plan-exec) Step criteria unmet after subagent run | Acceptance checkbox fails independent re-check | Append Loop {N} corrected-instructions to ORCHESTRATION.md; re-dispatch (max 3) |
| (Plan-exec) 3 loops exhausted on one step | Loop counter | Escalate to user with step doc + loops log + last report |
| (Plan-exec) `task_dir` received while running as subagent | Upstream is an orchestrator, not the user | Refuse; return to dispatcher (anti-nesting guard) |
| (Plan-exec) agent-work.sh env unresolved | `AGENT_WORKSPACE_ROOT`/`AGENT_PROJECT` missing | Report archive step blocked; do not invent paths |
```

- [ ] **Step 11: Verify + commit**

```bash
cd /Volumes/Work/swarmery
head -20 plugins/core/agents/implementation-agent.md    # ---, name:, description: in first 15 lines; version 1.1.0; maxTurns 120
grep -c "Plan-execution" plugins/core/agents/implementation-agent.md   # expect ≥ 10
bash scripts/scan-flavor.sh                              # ✓ clean
git diff --stat                                          # only this file; net addition ≤ ~110 lines
git add plugins/core/agents/implementation-agent.md
git commit -m "feat(core): implementation-agent dual-mode — plan-execution orchestration for ready workspace plans"
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/implementation-agent-plan-execution (create off fresh main).
Read first: plugins/core/agents/implementation-agent.md (whole file).
Task: apply the 10 anchored edits in step-01-implementation-agent-dual-mode.md of the plan (plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/implementation-agent-dual-mode/plan/) EXACTLY as written. If any anchor does not match, STOP and report BLOCKED with the mismatch.
Constraints: vendor-neutral prose only; touch no other section; net addition ≤ 110 lines.
Verify: run the Step 11 command block; self-review the diff for markdown well-formedness.
Report back: status, diff stat, grep count, commit SHA.
```

## Acceptance criteria

- [ ] `grep -n "Mode selection" plugins/core/agents/implementation-agent.md` — new section present
- [ ] `grep -c "Plan-execution" plugins/core/agents/implementation-agent.md` ≥ 10
- [ ] `grep -n "task_dir" plugins/core/agents/implementation-agent.md` hits Mode selection, Inputs, Process, Anti-patterns, Failure modes
- [ ] Frontmatter: version 1.1.0, maxTurns 120, name/description within first 15 lines, first line `---`
- [ ] Leaf-mode content (Process steps 1–6, Scope Self-Check) unchanged apart from the new `## Leaf mode` heading
- [ ] Commit exists; only this file in the diff
