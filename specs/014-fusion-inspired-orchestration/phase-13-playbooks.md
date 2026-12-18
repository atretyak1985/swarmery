# Phase 13 — Playbooks (Selectable Workflows)

**Repo:** `/Volumes/Work/swarmery` (daemon + web)
**Branch:** `feat/playbooks` (from fresh `main`, after Phase 3; verify integration after Phase 6)
**Depends on:** Phase 1 (tasks), Phase 3 (dispatcher), Phase 6 (verify strictness knob)
**Estimate:** 1.5 d

## Objective

Fusion's "selectable workflows" adapted: a **playbook** is a named, markdown-defined execution recipe a task selects (Fusion screenshot: workflow pill on the board — Coding / Quick fix / Review-heavy…). Built-ins ship in the daemon; a project can override/duplicate them (structure read-only in UI, prompts editable via duplication — Fusion's own model, and our graduation rule). Dispatcher runs a playbook's stages sequentially in the task worktree. Visual authoring (drag-graph editor) stays a follow-up; this phase ships selection + a read-only stage visualization.

## Design

### Playbook format (markdown + frontmatter)

```markdown
---
name: review-heavy
description: Implement, then adversarially self-review before handing to verification.
model: ""            # optional --model override; empty = task/default
verify: strict       # strict | normal | off  → Phase 6 behavior
---
## Stage: implement
{task_prompt}

## Stage: self-review
Adversarially review the work just completed on this branch (diff vs {start_point}).
Judge on: completeness vs the contract, no collateral changes, honest commit messages.
Fix what you find. If nothing needs fixing, reply NO-OP: review clean.
```

Template vars: `{task_prompt}`, `{start_point}`, `{branch}`, `{task_id}`, `{file_scope}`. The Phase 3 execution-contract block is appended to EVERY stage regardless of playbook.

**Built-ins** (`internal/playbooks/builtin/*.md`, `go:embed`): `quick-fix` (1 stage, verify normal), `standard` (1 stage, verify normal — the default when `tasks.playbook` is NULL), `review-heavy` (2 stages as above, verify strict), `plan-first` (stage 1: produce a step plan as your reply, no edits; stage 2: implement following the stage-1 reply, which is injected as `{previous_stage_output}`).

**Project-local**: `<project>/.claude/playbooks/*.md` — same format; name collision → project wins (log a lint-style notice). Registry rescans lazily with mtime check.

### Daemon

| File | Responsibility |
|---|---|
| `internal/playbooks/registry.go` | Load embedded + project files, parse frontmatter + `## Stage:` sections, validate (≥1 stage, known verify value, template vars resolvable); `Get(projectID, name)`, `List(projectID)`. |
| `internal/playbooks/render.go` | Stage prompt rendering with the var map incl. `{previous_stage_output}` = last assistant text of the prior stage's session. |
| `internal/store/migrations/0031_task_playbook.sql` | `ALTER TABLE tasks ADD COLUMN playbook TEXT;` |
| `internal/dispatch/service.go` (modify) | Admission resolves the playbook (NULL → `standard`); runs stages sequentially in the same worktree — each stage a separate headless run with its own session UUID; ALL stage sessions linked via `task_sessions`; task card shows the latest. Stage N nonzero exit → stop, surface `dispatch_error='stage <name> failed'`. Playbook `verify` overrides the Phase 6 trigger (`off` → skip; `strict` → verifier prompt keeps behavioral-default-fail wording — it already does; the knob simply must be passed through). |
| `internal/api/playbooks.go` | `GET /api/playbooks?projectId=` (list with stages + source builtin/project); `POST /api/projects/{id}/playbooks/{name}/duplicate` → writes the builtin's markdown to `<project>/.claude/playbooks/<name>.md` (409 if exists). |

### Web

- **Selector**: playbook dropdown in QuickEntry (compact) + TaskDrawer (with description). Shown on TaskCard as a small chip when non-default.
- **Playbooks page** (`/p/:slug/playbooks`, sidebar entry): list (name, source badge builtin/project, verify chip) → detail: **read-only stage visualization** — horizontal stage chain (boxes + arrows, plain flex/SVG, no graph lib) with the rendered prompt preview per stage; **Duplicate to project** button (then a hint: "edit `<path>` — project files override built-ins"; editing UI itself arrives with the Memory-editor reuse or filesystem — out of scope here).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/playbooks off fresh main (Phases 1,3 merged; 6 if available). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-13-playbooks.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (format + built-ins are normative; write the four builtin .md files exactly to the spirit specced, full prose).
- tools/swarmery/internal/dispatch/service.go (admission + exit flow to extend), internal/verify/service.go trigger (knob pass-through) if present, internal/sysscan (frontmatter parsing helpers to reuse if any), web Board components (Phase 4).

Tasks:
1. internal/playbooks (registry, render, embedded builtins, validation) — tests: parse/validate matrix (no stages, bad verify, unknown var), project override collision, mtime rescan, previous_stage_output rendering.
2. Migration 0031; dispatcher multi-stage execution (stub Runner tests: 2-stage happy path linking two sessions, stage-1 failure stops, verify knob per playbook incl. off), API endpoints + duplicate (O_EXCL, 409).
3. UI: selector in QuickEntry/TaskDrawer + card chip; Playbooks page with stage chain visualization + duplicate; mocks.
4. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean. Manual e2e: run one review-heavy task on a scratch repo; confirm two sessions linked to the task and verification ran strict.

Report back: builtin texts as written, test matrix, e2e notes, deviations.
```

## Acceptance criteria

- [ ] Task with `review-heavy` runs two sequential sessions in one worktree, both linked; `plan-first` stage 2 receives stage 1's reply via `{previous_stage_output}` (assert in stub test).
- [ ] `quick-fix`/`standard`/NULL behave identically to pre-playbook dispatch except the verify knob.
- [ ] Project `.claude/playbooks/standard.md` overrides the builtin (registry test + live check).
- [ ] Duplicate writes the file once, 409 on repeat; Playbooks page renders stage chains + prompts read-only.
- [ ] Verify knob honored: `off` playbook → no verification run spawned (stub-asserted).
- [ ] `make test` + `npm run build` green; scan-flavor ✓ clean.
