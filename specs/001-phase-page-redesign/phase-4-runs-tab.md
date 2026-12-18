# Phase 4 — Runs tab
Status: Pending
**Covers:** SC-5
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing session data

## In plain words

Зараз запуски фази сховані в згорнутому рядку «3 запуски», а результати рев'ю живуть на окремій вкладці. Після цієї фази на вкладці «Запуски» буде хронологія: кожен запуск як смуга на осі часу, а під нею таблиця з моделлю, тривалістю, вартістю, токенами, критеріями до і після та результатом. Зауваження рев'ю та рішення показуються під тим запуском, до якого вони належать.

## Goal

Rebuild `PhaseRunsTab.tsx` per mockup artboard "Запуски" from the sessions the page already loads (`phaseRuns(sessions, phase.id)` in `phaseLedgerModel.ts`), with the review ledger moved under its run (D-4).

## Out of scope

- No new endpoint; no per-minute activity histogram (needs event bucketing the API does not serve; noted as a follow-up).
- No change to review rounds or their decisions.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/plans/runsTimelineModel.ts` + `runsTimelineModel.test.ts` — `timeline(runs, now)` → per run `{ leftPct, widthPct, label, tone }` over `[first start, last end or now]`.
- Modify `tools/swarmery/web/src/pages/plans/PhaseRunsTab.tsx` + create `PhaseRunsTab.test.tsx` — timeline, a `<table>` (run, model, duration, cost, tokens, criteria before → after, outcome), and per run the `ReviewStateLedger` / `ReviewFindings` / `ImplicitDecisions` it owns.
- Modify `tools/swarmery/web/src/locales/{en,uk}/plans.po`.

## Implementation Details

Tone: tests-first run blue, implementation done green, continued grey, failed red, running green with a pulse (`motion-safe:animate-pulse`). Read cost, tokens and model from the `Session` fields `RunRow` in `PhaseLedger.tsx` already uses; reuse `runSpan`. Each table row links to the session page (`useSessionHref`).

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>.
Read first: this plan's README.md (D-4) and spec.md (SC-5), then pages/plans/{PhaseRunsTab,PhaseLedger,phaseLedgerModel,ReviewStateLedger,ReviewFindings}.tsx/ts.
Tasks:
  1. Tests first, committed alone and failing: runsTimelineModel.test.ts (three runs → positions sum within 0..100, a running run ends at now), PhaseRunsTab.test.tsx (table has one row per run; review findings render under the run with the matching session).
  2. Implement the model and the tab body.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 2.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/plans/runsTimelineModel.test.ts` fails on it
- [ ] `npm test -- src/pages/plans/runsTimelineModel.test.ts` passes: every `leftPct + widthPct` ≤ 100 and a running run's bar ends at 100
- [ ] `npm test -- src/pages/plans/PhaseRunsTab.test.tsx` passes: one `<tr>` per run in `<tbody>`, findings render inside the matching run's section
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseRunsTab.tsx` only; `ReviewStateLedger` and `ReviewFindings` are reused unchanged.
- A run whose session was pruned: row shows the run's own fields and no link.

## Notes

Mockup: artboard "Запуски". Follow-up (not in this plan): an activity histogram needs a bucketed tool-call count endpoint.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report
