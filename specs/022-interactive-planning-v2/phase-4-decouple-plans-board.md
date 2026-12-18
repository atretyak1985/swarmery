# Phase 4 — Decouple Plans↔Board

Status: Done

Repo: `/Volumes/Work/swarmery` · Branch: `feat/interactive-planning-v2`
Depends on: — (parallelizable with 2–3; touches disjoint files)
Estimate: 0.5 day
Files touched: `tools/swarmery/internal/api/epics.go`, `internal/api/routes.go`,
`internal/api/epics_test.go`, `web/src/pages/Plans.tsx` (and its EpicDetail
component, wherever `activateEpicPhase` is called), `web/src/api.ts`,
`web/src/api/types.ts`

## Objective

Remove every path that turns a plan phase into a board task. Board becomes
exclusively for tasks created on the board. Legacy `activated_board_task_id`
links remain readable (historical chips), but no new writes ever happen.

## Design

### 1. Backend removal — `internal/api/epics.go`

- Delete the `activateEpicPhase` handler (`epics.go:274` onward — the whole
  `POST /api/epics/{taskId}/phases/{phaseId}/activate` block) and its route
  registration in `routes.go`. Delete its tests in `epics_test.go`; add a test
  asserting the route now 404s (method not registered).
- KEEP the read side untouched: the epic list query
  (`epics.go:187-190` — `LEFT JOIN tasks bt ON bt.id = e.activated_board_task_id`)
  and the DTO fields `ActivatedAt` / board external-id / boardColumn stay, so
  historical activations still render on Plans.
- Grep for other write paths to `activated_board_task_id` (`rg -n
  "activated_board_task_id" tools/swarmery --type go`) — after this phase the only
  remaining writes must be inside wsingest's column copying if any (read-only
  expected). If a dispatcher/verify code path special-cases activated phases,
  leave read-only logic intact.

### 2. Frontend removal — Plans page

- In `web/src/pages/Plans.tsx` / its `EpicDetail` component: remove the per-phase
  "Activate" button and the `activateEpicPhase(...)` call (explorer notes place it
  around EpicDetail lines 461–472), the `PhaseAlreadyActivatedError` handling, and
  the dependency-gate tooltip tied to activation. Keep rendering the legacy chip
  (board external-id + column) for phases where `boardTaskExternalId != null`.
- Remove `activateEpicPhase` from `web/src/api.ts` and any now-unused types
  (`PhaseAlreadyActivatedError`) — but keep `boardTaskExternalId`/`boardColumn`
  fields on `EpicPhase` (still served, still rendered for legacy rows).
- `web/src/pages/PlanningMode.tsx` is NOT touched here (phase 3 removes its
  button). If phase 3 has not landed yet when this phase runs, leave PlanningMode
  alone regardless — no conflict.

### 3. What explicitly does NOT change

- `internal/api/tasks_board.go`, Board.tsx, dispatcher, verify — untouched.
- `epic_phases` table schema — untouched here (phase 1's migration adds run
  columns; phase 5 uses them).
- Plans lifecycle (pause/archive), doc editing, checkbox ingest — untouched.

## Copy-paste agent prompt

```
You are implementing Phase 4 of "Interactive Planning v2" in /Volumes/Work/swarmery.
Branch feat/interactive-planning-v2 (create off dev if it doesn't exist yet — this phase has no dependency on phases 1-3).

READ FIRST:
1. /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/spec.md (Part 2)
2. This phase doc — Design is the contract.
3. tools/swarmery/internal/api/epics.go (whole file) and epics_test.go
4. tools/swarmery/internal/api/routes.go (epics route block)
5. tools/swarmery/web/src/pages/Plans.tsx and the EpicDetail component it uses (find the Activate button + activateEpicPhase call)

TASKS (one conventional commit per task):
1. Backend: delete the activateEpicPhase handler + route + its tests; add a test that POST /api/epics/{taskId}/phases/{phaseId}/activate returns 404. Keep the read-side JOIN + DTO fields intact (Design §1). Run: cd tools/swarmery && make test.
2. Frontend: remove the Activate button/flow from Plans (Design §2), keep legacy chips rendering. Remove dead api.ts fn + types. Run: cd tools/swarmery/web && npm run build (clean).
3. Sweep: rg -n "activate" tools/swarmery/web/src tools/swarmery/internal/api --ignore-case — confirm no remaining plan→board activation path (report the hits and why each is fine, e.g. epic lifecycle 'archive' is unrelated).

DO NOT: touch PlanningMode.tsx, Board.tsx, tasks_board.go, dispatch, migrations, or the epic_phases schema.

TICK CONTRACT (live progress — do this DURING the work, not at the end): the dashboard renders this doc's checkboxes live. The moment you START this phase (before task 1), add a line `Status: In progress` directly under the H1 of this doc — the dashboard flags the phase as in-progress from that moment; remove or leave the line once every checkbox is ticked (all-ticked = done). The moment a numbered task's verification passes, edit /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/plan/phase-4-decouple-plans-board.md and flip every acceptance-criteria checkbox that task satisfies from "- [ ]" to "- [x]". One edit per completed task, immediately after its verification passes — never batched at the end.

REPORT BACK: commits, make test + npm run build output tails, the sweep results, and confirmation that a legacy-activated phase still shows its board chip (mock or live screenshot).
```

## Acceptance criteria

- [x] `POST /api/epics/{taskId}/phases/{phaseId}/activate` no longer exists (404, covered by a test); handler + old tests deleted
- [x] Epic list DTO still carries `activatedAt`/`boardTaskExternalId`/`boardColumn`; a legacy-activated phase renders its chip on Plans
- [x] Plans UI has no Activate button/flow; `activateEpicPhase` gone from `web/src/api.ts`
- [x] `rg` sweep shows zero remaining plan→board write paths
- [x] `make test` green; `npm run build` clean; Board page and dispatcher untouched (git diff shows no changes there)

## Completion Report

Every plan→board path removed: the activate endpoint + handler + tests deleted (404 covered by
`TestActivateRouteGone`), the Plans Activate button/flow and `activateEpicPhase` client fn
removed. Legacy `activated · column` chips still render from the read-side JOIN.

- Commits: `0f6b05b` (backend removal), `d9eff9e` (UI removal), `8346e25` (test restore/fix)
- Verification: `rg` sweep shows zero remaining plan→board write paths; `make test` green;
  `npm run build` clean; Board/dispatcher untouched
- Deviations: none
