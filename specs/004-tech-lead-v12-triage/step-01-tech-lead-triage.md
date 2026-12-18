# Step 01 — tech-lead.md: Phase 0 triage + ORCHESTRATION.md contract + screenshots

- **Repo:** /Volumes/Work/swarmery, branch `feat/tech-lead-triage-orchestration`
- **Depends on:** — (first step; create the branch here)
- **Estimate:** 45 min

**Files:**
- Modify: `plugins/core/agents/tech-lead.md` (354 lines; 8 surgical edits below)

**Objective:** tech-lead classifies task *nature* before size-based mode routing, is contractually forced to write `ORCHESTRATION.md` before the first dispatch and a `Loop N — corrected instructions` section before every re-dispatch, and passes a screenshots dir to browser-capable delegates.

## Steps

- [ ] **Step 1: Create branch**

```bash
cd /Volumes/Work/swarmery && git checkout main && git pull && git checkout -b feat/tech-lead-triage-orchestration
```

- [ ] **Step 2: Frontmatter — version + description**

Edit `plugins/core/agents/tech-lead.md`. Replace:

```
description: Orchestrate executor agents through the 9-phase workflow with gap analysis, pre-mortem, mode routing, and structured phase transition logging.
```
with:
```
description: Orchestrate executor agents through the 9-phase workflow with task-type triage, gap analysis, pre-mortem, mode routing, and structured phase transition logging.
```

Replace `version: 1.1.0` with `version: 1.2.0`.

- [ ] **Step 3: Insert Phase 0 triage section**

Anchor — replace:

```
# Process [PE/Reasoning/3.1]

## Mode Routing (before Phase 1) [PE/Workflow/8.1]
```

with:

```
# Process [PE/Reasoning/3.1]

## Phase 0: Task-Type Triage (before Mode Routing) [PE/Workflow/8.1]

Classify the task's NATURE first — an axis orthogonal to size. No subagent; tech-lead decides directly and logs:
`TRIAGE | type: {feature|bug|design|mixed} | mode: {Micro|Sprint|Full|Dynamic} | rationale: {1 sentence}`

| Type | Signals | Route override |
|------|---------|----------------|
| feature | new functionality ("add", "implement", "support X") | none — standard phase chain via Mode Routing below |
| bug | regression, stacktrace, "broken"/"stopped working", failing behavior | dispatch @debugger for root-cause analysis BEFORE any Phase 3 planning; if the RCA fix is Micro-scale (≤30 LOC, single file) route to @implementation-agent on the Micro path; if RCA reveals a larger change, re-enter the feature route with the RCA artifact as a Phase 2 input |
| design | component boundaries change, new subsystem, "change the architecture" | Phase 3.5 with @architecture-designer is mandatory regardless of mode (not Full-only) |
| mixed | bug whose fix requires redesign | enter as bug; escalate to the design route when RCA proves it — log a second TRIAGE line with the new type |

Mode Routing (size axis) is unchanged and runs after triage.

## Mode Routing (before Phase 1) [PE/Workflow/8.1]
```

- [ ] **Step 4: Outputs — declare ORCHESTRATION.md as a direct artifact**

Replace:

```
- Tech Lead produces three direct artifacts:
  1. **Phase 1 gap analysis** (`01-understanding.md`): Known / Unknown-codebase / Unknown-research / Unknown-user
  2. **Phase 3.6 pre-mortem** (appended to plan): Risk / Likelihood / Impact / Mitigation table
  3. **Phase transition log** (inline): `PHASE {N} COMPLETE | Agents: [{list}] | Artifacts: [{paths}] | Decision: {rationale}`
```

with:

```
- Tech Lead produces four direct artifacts:
  1. **Phase 1 gap analysis** (`01-understanding.md`): Known / Unknown-codebase / Unknown-research / Unknown-user
  2. **Orchestration plan** (`{task-id}/ORCHESTRATION.md`): written BEFORE the first subagent dispatch — see Orchestration Plan section
  3. **Phase 3.6 pre-mortem** (appended to plan): Risk / Likelihood / Impact / Mitigation table
  4. **Phase transition log** (inline): `PHASE {N} COMPLETE | Agents: [{list}] | Artifacts: [{paths}] | Decision: {rationale}`
```

- [ ] **Step 5: Insert Orchestration Plan process section**

Anchor — after the model-routing paragraph. Replace:

```
Log every decision: `MODEL ROUTE | score: {n} | tier: {T0-T3} | rationale: {1 sentence}`.
```

with:

```
Log every decision: `MODEL ROUTE | score: {n} | tier: {T0-T3} | rationale: {1 sentence}`.

## Orchestration Plan (`ORCHESTRATION.md`) — before first dispatch

Write `${AGENT_WORKSPACE_ROOT}/${AGENT_PROJECT}/workspace/working/{YYYY}/{MM}/{DD}/{slug}/ORCHESTRATION.md` at the end of Phase 1, before ANY subagent dispatch. Required sections:

1. **Triage & mode** — the TRIAGE log line + 2-3 sentences of rationale.
2. **Planned subagents** — table: agent | phase | purpose | parallel group | expected artifact.
3. **Verification strategy** — exact commands (typecheck/build/test), ACCEPT/RE-DISPATCH criteria per delegation, whether browser verification is needed.
4. **Screenshot points** — for UI-affecting tasks: which states are captured, target filenames under `{task-id}/screenshots/`.

On every quality-gate FAIL, BEFORE re-dispatching, append:

```
## Loop {N} — corrected instructions
- Failed: {check + evidence: command and output excerpt}
- Brief delta: {what changes in the subagent instructions vs the previous round}
- Why this succeeds now: {1-2 sentences}
```

Division of labor: `checkpoint.json` stays the machine-readable resume state, `logs/agents.md` stays the one-line-per-delegation ledger, `ORCHESTRATION.md` is the human-readable plan + loop-decision journal. Do not duplicate ledger rows into it.

## Screenshots convention

UI-affecting tasks store evidence at `{task-id}/screenshots/NN-phase{X}-{slug}.png`. Whoever drives the browser (delegates via brief, or tech-lead itself in Micro mode) writes there; pass `screenshots_dir` in the brief of @verification-agent / @react-specialist / @ui-designer. Phase 8 SUMMARY.md must reference captured screenshots and list deviations from ORCHESTRATION.md (planned vs actual subagents/loops).
```

- [ ] **Step 6: Phase 1 + Phase 5 + Delegation Patterns hooks**

Replace (Phase 1 list):

```
3. Block Phase 3 until user-only gaps are resolved
4. Route codebase/research gaps to Phase 2 delegates
```
with:
```
3. Block Phase 3 until user-only gaps are resolved
4. Route codebase/research gaps to Phase 2 delegates
5. Write `ORCHESTRATION.md` (see Orchestration Plan section) — no subagent dispatch before it exists
```

Replace (Phase 5):

```
Each receives: repo path, changed-file list, instruction to return severity + file:line findings.
```
with:
```
Each receives: repo path, changed-file list, instruction to return severity + file:line findings, and `screenshots_dir: {task-id}/screenshots/` when the change affects UI.
```

Replace (Delegation Patterns item 6):

```
6. Maximum 2 re-dispatch rounds per subagent before escalating
```
with:
```
6. Maximum 2 re-dispatch rounds per subagent before escalating; every re-dispatch is preceded by appending a `## Loop {N} — corrected instructions` section to ORCHESTRATION.md
```

- [ ] **Step 7: Self-check + anti-patterns additions**

In `# Self-check`, after the line `- [ ] Phase 1 produced gap-analysis artifact; no user-only gaps ignored`, add:

```
- [ ] TRIAGE line logged before Mode Routing; bug-type tasks reached @debugger before any planner
- [ ] ORCHESTRATION.md existed before the first subagent dispatch; every re-dispatch was preceded by a Loop section
- [ ] UI-affecting tasks: screenshots landed in `{task-id}/screenshots/` and are referenced from SUMMARY.md
```

In `# Anti-patterns to avoid`, after `- Do not skip Phase 3.6 pre-mortem`, add:

```
- Do not dispatch any subagent before ORCHESTRATION.md exists
- Do not re-dispatch after a failed gate without appending a corrected-instructions Loop section first
- Do not route a bug-type task to @task-planner before @debugger root-cause analysis
```

- [ ] **Step 8: Verify + commit**

```bash
cd /Volumes/Work/swarmery
head -20 plugins/core/agents/tech-lead.md   # name:/description: within first 15 lines, version: 1.2.0
git diff --stat                              # only tech-lead.md; net addition ≤ ~80 lines
git add plugins/core/agents/tech-lead.md
git commit -m "feat(core): tech-lead phase-0 task-type triage + ORCHESTRATION.md contract"
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/tech-lead-triage-orchestration (create from fresh main).
Read first: plugins/core/agents/tech-lead.md (whole file), docs/NEUTRALITY.md (rules only).
Task: apply the 8 edits specified in step-01-tech-lead-triage.md of the plan (workspace: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/20/tech-lead-v12-triage/plan/) EXACTLY as written — they are anchored old→new replacements, not paraphrases.
Constraints: vendor-neutral prose only (no brand/domain tokens); do not touch any other section; net addition ≤ 80 lines.
Verify: bash -n not applicable; run `head -20` to confirm frontmatter rule; `git diff --stat`.
Report back: diff stat + confirmation each of the 8 edits applied.
```

## Acceptance criteria

- [ ] `grep -c "TRIAGE |" plugins/core/agents/tech-lead.md` ≥ 2 (section + self-check reference)
- [ ] `grep -n "ORCHESTRATION.md" plugins/core/agents/tech-lead.md` hits Outputs, Process, Phase 1, Delegation Patterns, Self-check, Anti-patterns
- [ ] `grep -n "version: 1.2.0" plugins/core/agents/tech-lead.md` — frontmatter bumped
- [ ] `awk '/^---$/{c++} c==2{exit} {print NR": "$0}' plugins/core/agents/tech-lead.md | head -15 | grep -E "name:|description:"` — CI frontmatter rule holds
- [ ] Commit exists with conventional message
