# Phase 6 — Phase-run UI

Status: Done

Repo: `/Volumes/Work/swarmery` · Branch: `feat/interactive-planning-v2`
Depends on: phase 5 · Estimate: 0.5 day
Files touched: `tools/swarmery/web/src/pages/Plans.tsx` (+ its EpicDetail
component), `web/src/api.ts`, `web/src/api/types.ts`, `web/src/mock/data.ts`

## Objective

Surface phase runs on the Plans page: Run/Cancel per phase, live state chip,
session link, error tooltip. Progress remains the existing checkbox rollup
(wsingest) — no new progress UI.

## Design

### 1. Types — extend `EpicPhase` in `web/src/api/types.ts` (~line 1952)

```ts
export type PhaseRunState = 'idle' | 'running' | 'done' | 'failed';

export interface EpicPhase {
  // …existing fields unchanged (incl. legacy boardTaskExternalId/boardColumn)…
  runState: PhaseRunState;
  runSessionUuid: string | null;
  runStartedAt: string | null;
  runError: string | null;
}
```

### 2. API client — `web/src/api.ts`

```ts
export function runEpicPhase(taskId: number, phaseId: number): Promise<{ status: string; sessionUuid: string }>
export function cancelEpicPhaseRun(taskId: number, phaseId: number): Promise<{ status: string }>
```

POST to `/api/epics/{taskId}/phases/{phaseId}/run` and `…/run/cancel`; surface
409 bodies (unmet deps message) to the caller.

### 3. EpicDetail phase row (in `web/src/pages/Plans.tsx` / its EpicDetail)

Where the Activate button used to live (removed in phase 4):

- `runState === 'idle' | 'failed'` → **Run** button (label «Run phase»; for
  failed also show a retry-styled variant). Disabled with tooltip when the epic is
  not `active` or when deps are unmet client-side (any `dependsOn` seq whose
  sibling is neither `runState==='done'` nor fully checked nor legacy-done) — the
  server re-checks anyway; on 409 show the server message as a toast.
- `runState === 'running'` → spinner chip «Running · {elapsed}» (elapsed from
  `runStartedAt`, same timer idiom as PlanningMode) + **Cancel** button + link
  «session» → `/sessions/{runSessionUuid}` (route pattern used elsewhere for
  session links).
- `runState === 'done'` → green chip «Run done» next to the checkbox progress.
- `runState === 'failed'` → red chip «Failed» with `runError` in a title/tooltip.
- Legacy board chip (phase 4) still renders alongside when present.
- Live updates: the page already refetches on `plan_updated` + `task_updated`
  (`Plans.tsx:125-129` per explorer notes); phase-5's Notify emits `plan_updated`
  on run edges, so no new WS handling — just keep the refetch list as is and add
  a 5s interval refetch while any visible phase is `running` (reconcile net,
  cleared when none are).

### 4. Mock data — `web/src/mock/data.ts`

One epic with phases in all four run states (idle with unmet dep, running,
done, failed with error) for VITE_MOCK development.

## Copy-paste agent prompt

```
You are implementing Phase 6 of "Interactive Planning v2" in /Volumes/Work/swarmery.
Branch feat/interactive-planning-v2. Prereq: phase 5 merged — verify the epic list DTO in tools/swarmery/internal/api/epics.go includes runState/runSessionUuid/runStartedAt/runError; if not, STOP and report.

READ FIRST:
1. This phase doc — Design is the contract.
2. tools/swarmery/web/src/pages/Plans.tsx and its EpicDetail component (phase rows, where Activate was removed in phase 4)
3. tools/swarmery/web/src/api/types.ts (EpicPhase) and web/src/api.ts (fetch idiom)
4. tools/swarmery/web/src/pages/PlanningMode.tsx (elapsed-timer idiom to copy)

TASKS (one conventional commit per task):
1. Types + api client fns (Design §1–2); cd tools/swarmery/web && npx tsc --noEmit clean.
2. EpicDetail phase-row UI per Design §3 (Run/Cancel/chips/session link/dep tooltip + 5s reconcile interval while running).
3. Mock data per Design §4; verify all four states render under VITE_MOCK=true npm run dev (Playwright screenshot if available).
4. Verify: cd tools/swarmery/web && npm run build (clean); cd tools/swarmery && make build && make test.

DO NOT: touch Go code, Board.tsx, or PlanningMode.tsx beyond reading; no new npm deps.

TICK CONTRACT (live progress — do this DURING the work, not at the end): the dashboard renders this doc's checkboxes live. The moment you START this phase (before task 1), add a line `Status: In progress` directly under the H1 of this doc — the dashboard flags the phase as in-progress from that moment; remove or leave the line once every checkbox is ticked (all-ticked = done). The moment a numbered task's verification passes, edit /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/27/interactive-planning-v2/plan/phase-6-phase-run-ui.md and flip every acceptance-criteria checkbox that task satisfies from "- [ ]" to "- [x]". One edit per completed task, immediately after its verification passes — never batched at the end.

REPORT BACK: commits, npm run build tail, screenshots (mock) of the four run states.
```

## Acceptance criteria

- [x] `EpicPhase` type extended; `runEpicPhase`/`cancelEpicPhaseRun` client fns exist
- [x] Phase rows show Run (idle/failed), Running chip + elapsed + Cancel + session link (running), Run done chip (done), Failed chip with error tooltip (failed)
- [x] Client-side dep gate disables Run with a tooltip; server 409 message surfaced as toast
- [x] Live refresh works via existing plan_updated refetch + 5s reconcile while running
- [x] Mock mode renders all four states; `npm run build` clean; `make build && make test` green

## Completion Report

Plans page surfaces phase runs: `Run phase` (idle) / `Retry run` (failed) buttons behind a
client-side dependency gate with tooltip, `Running · elapsed` chip with ticking timer + session
link + Cancel, `Run done` chip, `Failed` chip with `runError` tooltip; server 409 reasons
surface in an inline error strip; 5s reconcile poll while any phase runs.

- Commits: `f67b147` (TS contract + four-state mock), `af99d43` (phase-row UI + reconcile)
- Verification: `npm run build` clean; `make build && make test` green (38 pkgs); all four run
  states verified rendering in a live browser (Playwright, VITE_MOCK=1 — note: `=true` does NOT
  enable mock), screenshot `phase6-four-run-states.png`
- Deviations: mock-state data was committed with task 1 (type change made it compile-mandatory)
