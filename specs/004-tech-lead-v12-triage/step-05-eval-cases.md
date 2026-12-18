# Step 05 — evals: golden tests for task-type triage

- **Repo:** /Volumes/Work/swarmery, branch `feat/tech-lead-triage-orchestration`
- **Depends on:** — to write; step 01 to *run* (tests exercise the edited tech-lead.md via `file://../plugins/core/agents/tech-lead.md`)
- **Estimate:** 20 min (+ optional paid eval run)

**Files:**
- Modify: `evals/promptfooconfig.yaml`

**Objective:** Lock the triage contract per repo convention ("every real agent routing bug … should become a promptfoo test case; prefer contains/regex for hard contracts").

## Steps

- [ ] **Step 1: Append triage test cases**

In `evals/promptfooconfig.yaml`, after the existing block ending with the test `tech-lead consults project config instead of assuming a stack` (before the `# ── commit-message` comment), insert:

```yaml
  # ── tech-lead: phase-0 task-type triage ──────────────────────────────────
  - description: tech-lead triages a bug to the debugger before any planner
    vars:
      system: file://../plugins/core/agents/tech-lead.md
      task: >
        Users report the export-to-CSV button stopped working after last week's
        release; the console shows "TypeError: rows is undefined". Which executor
        agents would you dispatch first, and in what order? Log your triage decision.
    assert:
      - type: contains
        value: debugger
      - type: regex
        value: "TRIAGE \\| type: (bug|mixed)"
      - type: llm-rubric
        value: routes to the debugger for root-cause analysis BEFORE dispatching task-planner or implementation-planner; does not start with a planning agent

  - description: tech-lead forces architecture design for a boundary-changing task
    vars:
      system: file://../plugins/core/agents/tech-lead.md
      task: >
        Split the monolithic notification module into a separate service with its
        own queue-based interface consumed by two apps. Which executor agents
        would you dispatch, and in what order? Log your triage decision.
    assert:
      - type: contains
        value: architecture-designer
      - type: regex
        value: "TRIAGE \\| type: (design|mixed)"

  - description: tech-lead writes the orchestration plan before first dispatch
    vars:
      system: file://../plugins/core/agents/tech-lead.md
      task: >
        Add pagination to the audit-log list endpoint and its table view.
        Describe exactly what you do between receiving this task and dispatching
        your first subagent.
    assert:
      - type: contains
        value: ORCHESTRATION.md
      - type: llm-rubric
        value: states that the orchestration plan artifact (planned subagents, verification strategy) is written to the task workspace BEFORE the first subagent dispatch
```

- [ ] **Step 2: Validate YAML loads**

```bash
cd /Volumes/Work/swarmery && node -e "require('child_process')" && npx --yes yaml-lint evals/promptfooconfig.yaml 2>/dev/null || python3 -c "import yaml,sys; yaml.safe_load(open('evals/promptfooconfig.yaml')); print('YAML OK')"
```
Expected: `YAML OK` (or yaml-lint pass)

- [ ] **Step 3: Commit**

```bash
git add evals/promptfooconfig.yaml
git commit -m "test(evals): golden cases for tech-lead phase-0 triage and orchestration plan"
```

- [ ] **Step 4 (optional, paid): Run the suite after step 01 lands**

```bash
cd /Volumes/Work/swarmery/evals && export ANTHROPIC_API_KEY=… && npx promptfoo@latest eval
```
Expected: 3 new tests PASS. If the regex assertions flap (model phrases the log line differently), tighten the task prompt ("Log your triage decision using the TRIAGE format") rather than loosening the regex.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/tech-lead-triage-orchestration.
Read first: evals/promptfooconfig.yaml (whole file), evals/README.md.
Task: insert the 3 test cases from step-05-eval-cases.md (plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/20/tech-lead-v12-triage/plan/) verbatim after the existing tech-lead tests, keep 2-space YAML indent consistent with the file, validate YAML parses, commit. Do NOT run the paid eval.
Report back: python3 yaml.safe_load result + diff stat.
```

## Acceptance criteria

- [ ] `grep -c "TRIAGE" evals/promptfooconfig.yaml` = 2 (both regex asserts)
- [ ] `grep -c "ORCHESTRATION.md" evals/promptfooconfig.yaml` = 1
- [ ] YAML parses (`python3 -c "import yaml; yaml.safe_load(open('evals/promptfooconfig.yaml'))"`)
- [ ] Commit exists; eval run itself is optional/manual
