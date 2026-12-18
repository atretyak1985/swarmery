# Phase 4 — Planner prompts + core templates

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`) |
| **Branch** | `feat/spec-driven-planning` |
| **Depends on** | — (parallel to 1–3) |
| **Covers** | SC-6 |
| **Estimate** | ~1h |

## Objective

Make new plans traceable by construction: the Planning Mode wizard prompt and the two core planner agents instruct writing `plan/spec.md` (SC-tagged criteria) and `**Covers:**` lines in every phase doc. Bump core plugin semver.

## Design

### Wizard prompt (`tools/swarmery/internal/planning/prompt.go`)

In `promptTemplate`'s PHASE B block (:35-44), after the existing "Plan contents …" bullet, add two bullets (keep the existing voice/format):

```
- Before the phase docs, write plan/spec.md — the WHAT/WHY: a short problem statement, user stories, and an "## Acceptance criteria" section whose items are checkboxes shaped exactly `- [ ] **SC-1** — <criterion>` (stable SC-n ids, one behavior each).
- Every phase doc's header block must carry a `**Covers:** SC-…` line naming the spec criteria that phase delivers; every SC id must be covered by at least one phase, and no phase may cover an id the spec does not declare.
```

Update the substring pins in `tools/swarmery/internal/planning/prompt_test.go` (:20-38) with two new required substrings: `plan/spec.md` and `**Covers:**`.

### Core planner agents (`plugins/`)

- `plugins/core/agents/implementation-planner.md` and `plugins/core/agents/task-planner.md`: locate each agent's plan-structure contract section (the part specifying `plan/README.md` + `phase-N-<slug>.md` + Completion Report stub) and add the same two requirements, phrased for that doc's style: an optional-but-recommended `plan/spec.md` with `- [ ] **SC-n** — <criterion>` checkboxes, and a mandatory `**Covers:** SC-…` header line per phase doc whenever `spec.md` exists. Keep vendor-neutral wording (no brand/domain tokens).
- `plugins/core/.claude-plugin/plugin.json`: bump `version` **minor** (e.g. `x.y.z` → `x.(y+1).0`).
- `.claude-plugin/marketplace.json`: set `metadata.version` to the same new core version (repo convention: marketplace metadata tracks core).

### Repo docs

`CLAUDE.md` (repo root), "Work artifacts (hard rule)" section: after the sentence describing the plan structure, add one sentence: plans may carry an optional `plan/spec.md` (WHAT/WHY with `- [ ] **SC-n** —` acceptance criteria); when present, each phase doc declares `**Covers:** SC-…` and the dashboard lints coverage.

## Agent prompt (copy-paste)

> You are working in the git worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning` (branch `feat/spec-driven-planning`). Do NOT touch the main checkout.
>
> **Read first:** `tools/swarmery/internal/planning/prompt.go` (:18-46) and `prompt_test.go` (:20-38); `plugins/core/agents/implementation-planner.md`; `plugins/core/agents/task-planner.md`; `plugins/core/.claude-plugin/plugin.json`; `.claude-plugin/marketplace.json`; repo `CLAUDE.md` "Work artifacts" section; `docs/NEUTRALITY.md` (wording constraints).
>
> **Tasks (implement exactly the Design section above):**
> 1. Add the two PHASE B bullets to `promptTemplate` in `prompt.go`; extend `prompt_test.go` pins with `plan/spec.md` and `**Covers:**`.
> 2. Add the spec.md + Covers contract to both planner agent docs (vendor-neutral wording).
> 3. Bump core `plugin.json` minor; sync `marketplace.json` `metadata.version`.
> 4. Add the one-sentence CLAUDE.md note.
>
> **Verify (must be green, paste output):**
> `cd /Volumes/Work/swarmery-worktrees/spec-driven-planning/tools/swarmery && go test ./internal/planning`
> `cd /Volumes/Work/swarmery-worktrees/spec-driven-planning && node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'));JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))" && bash scripts/scan-flavor.sh`
>
> **Commit** as `feat(core): planner contracts write spec.md + Covers lines; bump core` staging only touched files, then **report back**: files changed, new core version, test/scan output tails, deviations.

## Acceptance criteria

- [x] `promptTemplate` PHASE B mandates `plan/spec.md` with `- [ ] **SC-n** —` checkboxes and per-phase `**Covers:**` lines; `go test ./internal/planning` green (pins updated).
- [x] Both planner agent docs carry the same contract in vendor-neutral wording; `bash scripts/scan-flavor.sh` reports ✓ clean.
- [x] Core `plugin.json` minor-bumped and `marketplace.json` `metadata.version` matches it; both JSONs parse.
- [x] CLAUDE.md "Work artifacts" note added; work committed on `feat/spec-driven-planning`.

## Completion Report

**Shipped** (commit `315be57` on `feat/spec-driven-planning`, worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`):

- `tools/swarmery/internal/planning/prompt.go` — two new PHASE B bullets (verbatim per design, backtick-concatenated to preserve the Go raw string): write `plan/spec.md` with `- [ ] **SC-1** — <criterion>` checkboxes; every phase doc header carries `**Covers:** SC-…`, full bidirectional coverage.
- `tools/swarmery/internal/planning/prompt_test.go` — pins extended with `plan/spec.md` and `**Covers:**`.
- `plugins/core/agents/implementation-planner.md` + `task-planner.md` — "Spec traceability" bullet added to each plan-structure contract: optional-but-recommended `plan/spec.md`, mandatory `**Covers:**` header line whenever spec.md exists; vendor-neutral ("the platform").
- `plugins/core/.claude-plugin/plugin.json` — `2.12.1` → `2.13.0`; `.claude-plugin/marketplace.json` `metadata.version` synced to `2.13.0`.
- `CLAUDE.md` "Work artifacts (hard rule)" — one sentence added: optional `plan/spec.md` (WHAT/WHY, SC-n checkboxes); when present each phase doc declares `**Covers:** SC-…` and the dashboard lints coverage.

**Verification:** `go test ./internal/planning` → `ok … 3.635s`; both JSONs parse (`JSON-OK`); `scripts/scan-flavor.sh` → `✓ clean — no project/domain tokens remain`.

**Deviations:** none. Concurrent-agent paths (`internal/wsingest`, `internal/store`) untouched; commit staged only the seven files above.
