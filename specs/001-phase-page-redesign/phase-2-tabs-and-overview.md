# Phase 2 — Five tabs and the Overview tab
Status: Pending
**Covers:** SC-2, SC-3
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard — URL routing change with compatibility mapping

## In plain words

Зараз у фази шість вкладок, і дві з них («Розповідь» і «Простими словами») показують одне й те саме різними словами. Після цієї фази вкладок буде п'ять: Огляд, Критерії, Запуски, Прогноз і факт, Документ. «Огляд» збирає мету фази з перемикачем «простими словами / технічно», короткий підсумок критеріїв, картку «варто перевірити» і бічну колонку з прогнозом, запусками й залежностями. Старі посилання на вкладки й далі відкриватимуться, просто на новому місці.

## Goal

Replace `PhaseTab` with `'overview' | 'criteria' | 'runs' | 'forecast' | 'doc'` (D-3), map every old slug to its new tab when a URL is parsed, and build the Overview tab. The other new tabs get their current content moved as-is (criteria list → `criteria`, review + runs → `runs`, report → `forecast`, editor + doc → `doc`); phases 3–6 redesign them.

## Out of scope

- No redesign of the Criteria, Runs, Forecast or Document tab bodies beyond moving them into their own files.
- No API or Go change.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/plans/PhasePanel.tsx` — `PhaseTab`, tab labels, counts (`criteria` done/total, `runs` count).
- Modify `tools/swarmery/web/src/pages/plans/plansTarget.ts` — `LEGACY_PHASE_TABS`: `story|plain → overview`, `review → runs`, `report → forecast`, `edit → doc`; `plansTarget.test.ts` cases.
- Modify `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx` — split each tab body into `PhaseOverviewTab.tsx`, `PhaseCriteriaTab.tsx`, `PhaseRunsTab.tsx`, `PhaseForecastTab.tsx`, `PhaseDocTab.tsx` (create); `phaseAnswerTab` callers use new slugs.
- Create `tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx` + `PhaseOverviewTab.test.tsx`.
- Modify every caller of the old slugs (`rg "'story'|'plain'|'review'|'report'|'edit'" tools/swarmery/web/src/pages/plans tools/swarmery/web/src/lib`).
- Modify `tools/swarmery/web/src/locales/{en,uk}/plans.po`.

## Implementation Details

Overview layout (mockup artboard "Огляд"): main column — goal card with a two-button toggle (plain words = the doc's `## In plain words` or `PlainSummary`; technical = the goal paragraph), `WorkaroundHits` restyled as "Варто перевірити · N", compact criteria card (segmented bar + three class counts + "усі N критеріїв →" switching to `criteria`); side column — forecast-vs-actual summary (duration bar, confidence segments, zones changed), runs mini-timeline, dependency chain (`#a ✓ → #b ✓ → this → #next`). Render doc text with `<Markdown softWrap>`. The toggle choice persists in `localStorage` key `swarmery.phase.overviewLang`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>.
Read first: CLAUDE.md, this plan's README.md (D-3, D-4) and spec.md (SC-2, SC-3), then
pages/plans/{PhasePanel,PhaseDetailPanel,plansTarget,PlainSummary,ForecastStory,ForecastVsActual,DepsList}.tsx/ts.
Tasks:
  1. Tests first, committed alone and failing: plansTarget.test.ts (each old slug → new tab), PhaseOverviewTab.test.tsx (toggle switches text; compact criteria counts; "усі N критеріїв" calls onTab('criteria')).
  2. Change PhaseTab, add the legacy map, move each tab body into its own file, build PhaseOverviewTab.
  3. Update every caller of the old slugs; translate new strings in uk.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 1 (the strip sits above the tabs this phase rebuilds).

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/plans/plansTarget.test.ts` fails on it
- [ ] `npm test -- src/pages/plans/plansTarget.test.ts` passes with one case per old slug (`story`, `plain`, `review`, `report`, `edit`) resolving to `overview`, `overview`, `runs`, `forecast`, `doc`
- [ ] `rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts'` prints nothing
- [ ] `npm test -- src/pages/plans/PhaseOverviewTab.test.tsx` passes: toggle switches between the plain and technical text, compact card shows `auto`, `manual`, `land` counts
- [ ] `wc -l tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx` reports fewer than 600 lines
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseTab` is imported by `PhaseDetailPanel.tsx`, `PlansPlace.tsx`, `plansTarget.ts`, `usePhaseDecisionAnswer.ts` and their tests (sources: rg `PhaseTab\b`).
- A link built with an old slug elsewhere (notch app, run events) — covered by the legacy map at parse time.

## Notes

Mockup: artboard "Огляд".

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
