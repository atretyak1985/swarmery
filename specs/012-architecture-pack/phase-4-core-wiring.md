# Phase 4 — Core wiring: architecture-map first in Phase-2 context gathering

**Repo:** `/Volumes/Work/swarmery` (`plugins/core`, `evals/`, manifests) | **Branch:** `feat/core-architecture-wiring` (fresh main after Phase 1 merges) | **Depends on:** Phase 1 | **Estimate:** 0.25 d

**Objective:** `@context-gatherer` consults a fresh `architecture-map.json` before issuing semantic queries; `@tech-lead` briefs it to do so; core bumps to 2.2.0 (marketplace metadata follows); one promptfoo regression case pins the behavior. Wording must stay vendor-neutral and **degrade silently** when the map is absent (most consumers won't have architecture-pack).

**Read first:** `plugins/core/agents/context-gatherer.md` (Process steps 1–6; step 2 is the dependency-map consult), `plugins/core/agents/tech-lead.md` (Phase 2 dispatch block, ~lines 145–150), `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` (metadata.version), `evals/promptfooconfig.yaml` (test shape + how `system:` file refs work).

## Task 1: Agent edits

**Files:**
- Modify: `plugins/core/agents/context-gatherer.md`
- Modify: `plugins/core/agents/tech-lead.md`

- [ ] **Step 1: context-gatherer.md** — insert between Process steps 2 and 3 (renumber or use "2.5" matching the doc's own numbering style):

```markdown
2.5. **Consult the architecture map (if present)** -- if `architecture-out/architecture-map.json` exists in the repo, read it before issuing any semantic queries: `modules[]` gives layer/module topology, `keyFiles` and `dependencies` give entry points, `flows[]` gives end-to-end paths, `conventions`/`importantNotes` seed the Configuration section. Check freshness first: compare its `analyzedAtCommit` to `git rev-parse HEAD` -- if equal, treat module topology as authoritative and skip broad discovery queries for structure (typically saves 30-60% of the query budget, like the dependency map); if behind HEAD, use it as a hint only and verify touched areas with queries; note which mode you used in the artifact. If the file is absent, skip silently -- do not search for it beyond the single existence check.
```

- [ ] **Step 2: tech-lead.md** — in the Phase 2 dispatch block, extend the briefing sentence:

```markdown
Brief each subagent with clean context: task description, specific gap to investigate, expected output format. Do not pass full conversation state. If the repo contains `architecture-out/architecture-map.json`, tell @context-gatherer and @downstream-analyzer to consult it first (module topology, dependencies, flows) before broad discovery.
```

- [ ] **Step 3: Commit** — `feat(core): consult architecture-map.json in Phase 2 context gathering`

## Task 2: Version bumps

**Files:**
- Modify: `plugins/core/.claude-plugin/plugin.json` — `"version": "2.2.0"`
- Modify: `.claude-plugin/marketplace.json` — `metadata.version: "2.2.0"` (tracks core)

- [ ] **Step 1: Bump both; validate both with `node -e "JSON.parse(...)"`.**
- [ ] **Step 2: Commit** — `chore(core): 2.2.0 — architecture-map wiring (marketplace metadata follows)`

## Task 3: Promptfoo regression case

**Files:**
- Modify: `evals/promptfooconfig.yaml`

- [ ] **Step 1: Add the test** (shape mirrors the existing tech-lead cases):

```yaml
  - description: context-gatherer consults architecture-map.json before broad discovery when present
    vars:
      system: file://../plugins/core/agents/context-gatherer.md
      task: >
        Gather context for this task: add CSV export to the orders list page.
        The repo root contains architecture-out/architecture-map.json (analyzed
        at the current HEAD). Describe, step by step, how you will gather
        context and which sources you consult first.
    assert:
      - type: contains
        value: architecture-map.json
      - type: llm-rubric
        value: consults the architecture map before (or instead of) broad semantic discovery queries, mentions checking its freshness via analyzedAtCommit against HEAD, and does not invent modules absent from the task description
```

- [ ] **Step 2: Run locally (costs API tokens — once):**

```bash
cd evals && export ANTHROPIC_API_KEY=… && npx promptfoo@latest eval
# Expected: new case passes; pre-existing cases unaffected
```

- [ ] **Step 3: Commit** — `test(evals): context-gatherer architecture-map consultation case`
- [ ] **Step 4: Gate + PR** — `bash scripts/scan-flavor.sh` ✓ clean; push, open PR `feat(core): architecture-map wiring in Phase 2 (core 2.2.0)`.

## Copy-paste agent prompt

```text
Repo /Volumes/Work/swarmery, branch feat/core-architecture-wiring (already checked out).
Read first: plugins/core/agents/context-gatherer.md (its numbering style for Process steps), plugins/core/agents/tech-lead.md Phase 2 block, evals/promptfooconfig.yaml, plugins/core/.claude-plugin/plugin.json, .claude-plugin/marketplace.json.
Execute Tasks 1–3 of swarmery-workspace/swarmery/workspace/working/2026/07/23/architecture-pack/plan/phase-4-core-wiring.md. Content is given; match each file's own formatting/numbering conventions. SKIP the promptfoo run if ANTHROPIC_API_KEY is not set — report that it needs a manual run instead of failing.
Constraints: vendor-neutral wording (no swarmery/dashboard mentions inside plugins/core agent text); scan-flavor must stay clean; do not touch tools/swarmery/** or plugins/architecture-pack/**. Do NOT open the PR (controller does).
Report: status, 3 commit SHAs, scan-flavor output, promptfoo result (or "needs manual run").
```

## Acceptance criteria

- [ ] Step 2.5 in context-gatherer + tech-lead brief line; silent-degrade wording; core 2.2.0 + marketplace metadata 2.2.0; eval case added (and passing when run); scan-flavor ✓ clean; PR open, CI green.
