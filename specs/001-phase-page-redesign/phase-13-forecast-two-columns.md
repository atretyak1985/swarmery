# Phase 13 — Forecast tab: two columns, plan-vs-change files, risks and similar phases
Status: Pending
**Covers:** SC-14
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 10 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup

## In plain words

Вкладка «Прогноз і факт» зараз іде одним стовпцем: сирий прогноз з технічними попередженнями, таблиця англійськими словами і підсумок роботи. У макеті тут дві колонки: зліва таблиця «Що / Прогноз / Факт / Відхилення» людською мовою і картка «Файли: план проти змін», справа ризики з прогнозу зі станом і порівняння зі схожими фазами. Підсумок роботи переїжджає на «Огляд» (фаза 10).

## Goal

Make `PhaseForecastTab.tsx` match `mockup/tab-forecast.png`.

## Out of scope

- The files endpoint (phase 5) is unchanged.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/plans/PhaseForecastTab.tsx` — main column `flex-[1_1_520px]`: (1) the deviation table in the `.t` look, headers «Що / Прогноз (DD.MM) / Факт зараз / Відхилення», row labels «Розмір, Тривалість, Результат, Зони, Файли, Впевненість», plain actuals («ще не виміряно», «40 хв, іде», «2 змінено»), deviation as a coloured pill («після завершення» grey, «у межах»/«без сюрпризів» green, «1 поза планом» brand); (2) `PhaseSection` «Файли: план проти змін» with legend (● заплановано й змінено, ○ ще не чіпали, ◆ поза планом) and one mono row per file with its marker. Aside `flex-[1_1_340px]`: (3) `PhaseSection` «Ризики з прогнозу», one row per risk with a status at right («не перевірено» grey / «зачеплено» brand when a changed file matches a path in the risk text); (4) `PhaseSection` «Схожі фази раніше»: a sentence «N фази розміру X у цьому плані тривали …. Медіана …» and a dot strip on a 0…max scale with this phase marked.
- Move `ForecastSection` (raw prior + validation warnings) into a closed `<details>` «сирий прогноз і попередження» at the bottom; move `PhaseSummary` to the Overview (phase 10 renders it) — delete it here.
- Create `tools/swarmery/web/src/pages/plans/similarPhases.ts` + test — same size band, finished, from `epic.phases` forecasts and actual durations; null when fewer than 2.
- Modify `PhaseForecastTab.test.tsx`, locales.

## Implementation Details

No backend change.

Design source: `specs/001-phase-page-redesign/mockup/` (see its README). The mockup's inline styles are the spec for sizes, gaps and colours; the colour map is in the agent prompt below.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so every earlier phase of this plan is in.
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-14), this doc, and specs/001-phase-page-redesign/mockup/README.md.
DESIGN SOURCE: specs/001-phase-page-redesign/mockup/ — open phase-page.html?tab=forecast (file://, no network) and read tab-forecast.png. Match block order, headings, card shape, typography and colours exactly; take numbers from the real phase. Colour map: #0e0f12 bg · #131519 surface · #1a1c22 surface2 · #23262e line · #30343d line-strong · #ece7df ink · #c9cdd4 ink-2 · #8b8f99 ink-dim · #5c616b ink-faint · #e8a13a brand · #58c08a green · #e5675f red · #6fa8dc blue. Card = PhaseSection (phase 8). Before you finish, run `node tools/swarmery/web/scripts/phase-page-shots.mjs --tab forecast` and put the app screenshot next to mockup/tab-forecast.png; list every visible difference you did not fix in the Completion Report.
Tasks: do the Files / Implementation sections of this doc. Tests first, committed alone and failing.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output, the screenshot paths and the Completion Report.
```

## Dependencies

Phase 10.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/plans/similarPhases.test.ts` fails on it
- [ ] `npm test -- src/pages/plans/similarPhases.test.ts` passes: three XL phases of 2h10m, 3h40m, 5h05m give median 3h40m
- [ ] `npm test -- src/pages/plans/PhaseForecastTab.test.tsx` passes: table headers in Ukrainian with the forecast date, the files card with legend, the risks and similar-phases cards in the aside, the raw prior inside a closed details element, no PhaseSummary
- [ ] `node scripts/phase-page-shots.mjs --tab forecast` matches `mockup/tab-forecast.png`; remaining differences listed in the Completion Report
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseForecastTab.tsx` and a new model.
- The summary moves tabs: phase 10 lands first (dependency), so it is never shown nowhere.

## Notes

Mockup: `mockup/phase-page.html?tab=forecast` and `mockup/tab-forecast.png`. Added 2026-12-19 after the operator found the shipped page did not match the mockup (blocks, grouping, tabs).

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Completion Report
