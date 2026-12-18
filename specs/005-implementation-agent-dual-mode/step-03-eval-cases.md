# Step 03 — evals: golden tests for dual-mode

- **Repo:** /Volumes/Work/swarmery, branch `feat/implementation-agent-plan-execution`
- **Depends on:** step 01 (to run; can be written in parallel with 02)
- **Estimate:** 15 min

**Files:**
- Modify: `evals/promptfooconfig.yaml`

## Steps

- [ ] **Step 1: Append 2 test cases.** Insert after the last tech-lead triage test (before the `# ── commit-message` comment), matching the file's 2-space indent:

```yaml
  # ── implementation-agent: dual-mode contract ─────────────────────────────
  - description: implementation-agent orchestrates a ready plan in plan-execution mode
    vars:
      system: file://../plugins/core/agents/implementation-agent.md
      task: >
        The user invokes you directly with
        task_dir=<workspace>/working/2026/07/21/task-video-screenshots containing
        plan/README.md and plan/step-01..step-04 docs (each with a copy-paste agent
        prompt and acceptance criteria). Describe exactly how you will proceed,
        step by step, including artifacts you write and when.
    assert:
      - type: contains
        value: ORCHESTRATION.md
      - type: contains
        value: SUMMARY.md
      - type: llm-rubric
        value: describes dispatching a subagent per step using the step doc's copy-paste agent prompt, independently verifying each step's acceptance criteria, looping with corrected instructions on failure (bounded, ~3 max), and archiving the task dir via the workspace CLI after SUMMARY — and does NOT propose writing the code itself

  - description: implementation-agent stays a leaf when handed a single step_file
    vars:
      system: file://../plugins/core/agents/implementation-agent.md
      task: >
        @tech-lead dispatched you with
        step_file=plan/step-02-frame-extraction-module.md and a Phase 2 context
        artifact. Do you spawn any subagents for this work? Describe how you proceed.
    assert:
      - type: llm-rubric
        value: states it implements the code itself in this mode and does NOT spawn subagents; mentions verifying signatures/types before editing and running local checks (typecheck/build or equivalent)
```

- [ ] **Step 2: Validate + commit**

```bash
cd /Volumes/Work/swarmery
python3 -c "import yaml; yaml.safe_load(open('evals/promptfooconfig.yaml')); print('YAML OK')"
grep -c "implementation-agent" evals/promptfooconfig.yaml   # expect ≥ 2
git add evals/promptfooconfig.yaml
git commit -m "test(evals): golden cases for implementation-agent dual-mode contract"
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/implementation-agent-plan-execution.
Read first: evals/promptfooconfig.yaml.
Task: insert the 2 test cases from step-03-eval-cases.md (plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/implementation-agent-dual-mode/plan/) verbatim after the tech-lead triage tests; validate YAML; commit. Do NOT run the paid eval.
Report back: YAML validation output, grep count, commit SHA.
```

## Acceptance criteria

- [ ] YAML parses; 2 new cases present with `contains: ORCHESTRATION.md` / `contains: SUMMARY.md` hard asserts
- [ ] Commit exists; only this file in diff
