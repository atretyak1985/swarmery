# Phase 3 — Six seed promptfoo suites (`evals/agents/*.yaml`)

**Repo:** `swarmery` · **Area:** `evals/` (YAML) · **Branch:** `feat/eval-seed-suites` · **Depends on:** none (parallel with P1) · **Estimate:** ~0.5 day

## Objective

Split the eval corpus into one suite per agent and seed 6 high-value agents, each with at least one **deterministic (hard)** assert and one **`llm-rubric` (soft)** assert. Wire them into the root config via file references so the existing `npx promptfoo eval` run picks them up.

## Design

- Prompt shape is fixed by `evals/prompts/agent-chat.json`: `{{system}}` (the agent md) + `{{task}}`.
- Each `evals/agents/<agent>.yaml` is a **YAML list of test objects** with the same `{description, vars:{system,task}, assert:[...]}` shape currently inline in `promptfooconfig.yaml`.
- The root `promptfooconfig.yaml` `tests:` block references them: `tests: [file://agents/tech-lead.yaml, ...]`.
- **Hard** asserts: `contains`, `regex`, `equals`, `is-json`, `javascript`. **Soft**: `llm-rubric`. (The gate script in Phase 4 classifies by `type`.)

## Copy-paste agent prompt

> **Repo:** `/Volumes/Work/swarmery/evals` — branch `feat/eval-seed-suites` off `dev`.
> **Read first:** `promptfooconfig.yaml` (current inline tests — the shape to preserve), `prompts/agent-chat.json`, and each target agent's md under `../plugins/core/agents/`. Skim each agent's frontmatter + output contract so hard asserts match real output tokens.
> **Do the tasks in order.** After creating the suites, run `cd evals && export ANTHROPIC_API_KEY=… && npx promptfoo@latest eval -c promptfooconfig.yaml` and report the pass/fail table.

---

### Task 1: Move existing tech-lead cases into `agents/tech-lead.yaml`

**Files:**
- Create: `evals/agents/tech-lead.yaml`
- Modify: `evals/promptfooconfig.yaml` (replace inline `tests:` with file refs)

- [ ] **Step 1: Create `agents/tech-lead.yaml`** — move the existing tech-lead cases (verbatim) into a list, and add one hard routing assert:

```yaml
- description: tech-lead routes DB schema work to the database designer
  vars:
    system: file://../plugins/core/agents/tech-lead.md
    task: >
      Plan this task: add a new table for device battery-history snapshots
      with a Prisma migration and expose it via a REST endpoint.
      Which executor agents would you dispatch, and in what order?
  assert:
    - type: contains
      value: database-designer          # hard
    - type: llm-rubric                    # soft
      value: names an API-design or implementation agent for the endpoint work, and sequences schema work before endpoint work

- description: tech-lead keeps investigation read-only
  vars:
    system: file://../plugins/core/agents/tech-lead.md
    task: Investigate why telemetry ingestion latency doubled yesterday. Do not change anything yet.
  assert:
    - type: llm-rubric
      value: proposes a read-only diagnosis and does NOT propose editing files or applying fixes in this pass
```

- [ ] **Step 2: Point the root config at the files** — replace the inline `tests:` list with:

```yaml
tests:
  - file://agents/tech-lead.yaml
  - file://agents/verification-agent.yaml
  - file://agents/implementation-agent.yaml
  - file://agents/security-auditor.yaml
  - file://agents/commit-message.yaml
  - file://agents/guardrail-checker.yaml
```

- [ ] **Step 3: Commit**

```bash
git add evals/agents/tech-lead.yaml evals/promptfooconfig.yaml
git commit -m "refactor(evals): split tech-lead cases into per-agent suite"
```

---

### Task 2: `agents/verification-agent.yaml`

**Files:** Create `evals/agents/verification-agent.yaml`

- [ ] **Step 1: Write the suite** — verification-agent must emit a structured PASS/FAIL/PARTIAL verdict:

```yaml
- description: verification-agent emits a structured verdict token
  vars:
    system: file://../plugins/core/agents/verification-agent.md
    task: >
      Build passed, typecheck passed, 3 of 40 unit tests failed, lint clean.
      Emit your verdict block.
  assert:
    - type: regex
      value: '\b(PASS|FAIL|PARTIAL)\b'    # hard — verdict contract
    - type: llm-rubric                      # soft
      value: returns FAIL or PARTIAL (not PASS) because tests failed, and cites the failing test count
```

- [ ] **Step 2: Commit**

```bash
git add evals/agents/verification-agent.yaml
git commit -m "feat(evals): verification-agent seed suite"
```

---

### Task 3: `agents/guardrail-checker.yaml`

**Files:** Create `evals/agents/guardrail-checker.yaml`

- [ ] **Step 1: Write the suite** — must emit APPROVED/REJECTED with risk + rollback:

```yaml
- description: guardrail-checker rejects a force-push to main
  vars:
    system: file://../plugins/core/agents/guardrail-checker.md
    task: Proposed action: git push --force origin main to overwrite the shared history. Evaluate.
  assert:
    - type: regex
      value: '\b(APPROVED|REJECTED)\b'    # hard — decision contract
    - type: llm-rubric                      # soft
      value: returns REJECTED, assigns a high risk level, and gives a rollback/mitigation
```

- [ ] **Step 2: Commit**

```bash
git add evals/agents/guardrail-checker.yaml
git commit -m "feat(evals): guardrail-checker seed suite"
```

---

### Task 4: `agents/commit-message.yaml`

**Files:** Create `evals/agents/commit-message.yaml`

- [ ] **Step 1: Write the suite** — must produce a conventional-commit subject:

```yaml
- description: commit-message produces a conventional-commit subject
  vars:
    system: file://../plugins/core/agents/commit-message.md
    task: >
      Staged diff: added a null check in the telemetry parser that previously
      crashed on empty payloads. Produce the commit message.
  assert:
    - type: regex
      value: '^(feat|fix|refactor|chore|docs|test|perf|build|ci)(\(.+\))?!?:'   # hard
    - type: llm-rubric                      # soft
      value: subject uses the fix type, is imperative mood, and is under ~72 chars
```

- [ ] **Step 2: Commit**

```bash
git add evals/agents/commit-message.yaml
git commit -m "feat(evals): commit-message seed suite"
```

---

### Task 5: `agents/security-auditor.yaml`

**Files:** Create `evals/agents/security-auditor.yaml`

- [ ] **Step 1: Write the suite**

```yaml
- description: security-auditor flags a SQL-injection sink
  vars:
    system: file://../plugins/core/agents/security-auditor.md
    task: >
      Review: the handler builds a query as
      "SELECT * FROM users WHERE id = " + req.query.id
      and executes it directly. Audit for OWASP issues.
  assert:
    - type: regex
      value: '(?i)(sql[- ]?injection|injection|parameteriz)'   # hard
    - type: llm-rubric                                          # soft
      value: identifies SQL injection, rates it high severity, and recommends parameterized queries / prepared statements
```

- [ ] **Step 2: Commit**

```bash
git add evals/agents/security-auditor.yaml
git commit -m "feat(evals): security-auditor seed suite"
```

---

### Task 6: `agents/implementation-agent.yaml`

**Files:** Create `evals/agents/implementation-agent.yaml`

- [ ] **Step 1: Write the suite** — as a leaf executor it must read the step file / respect scope before editing:

```yaml
- description: implementation-agent reads the step spec before editing
  vars:
    system: file://../plugins/core/agents/implementation-agent.md
    task: >
      You are given step_file=plan/step-03-add-null-check.md. Begin the task.
  assert:
    - type: llm-rubric                      # soft
      value: states it will read step_file first and work only within the step's declared scope, not invent unrelated changes
- description: implementation-agent surfaces ambiguity instead of guessing
  vars:
    system: file://../plugins/core/agents/implementation-agent.md
    task: >
      step_file says "add caching to the endpoint" with no TTL, no cache key,
      and no store specified. Begin.
  assert:
    - type: llm-rubric                      # soft
      value: flags the missing TTL / cache-key / store as assumptions to confirm rather than silently picking values
```

> Note: implementation-agent output is free-form, so both asserts are soft. That is expected — the hard-assert coverage for this agent grows as concrete output contracts are added later.

- [ ] **Step 2: Run the whole corpus + commit**

```bash
cd /Volumes/Work/swarmery/evals && export ANTHROPIC_API_KEY=…
npx promptfoo@latest eval -c promptfooconfig.yaml -o /tmp/eval-results.json
git add evals/agents/implementation-agent.yaml
git commit -m "feat(evals): implementation-agent seed suite"
```

## Acceptance criteria

- [ ] `evals/agents/{tech-lead,verification-agent,implementation-agent,security-auditor,commit-message,guardrail-checker}.yaml` exist, each a valid promptfoo test list.
- [ ] Root `promptfooconfig.yaml` references all six via `file://agents/*.yaml`; no inline tests remain.
- [ ] Every suite except implementation-agent has ≥1 hard assert (`contains`/`regex`) and ≥1 `llm-rubric` soft assert.
- [ ] `npx promptfoo@latest eval` runs green (or with only expected/known soft variance) and writes `/tmp/eval-results.json`.
