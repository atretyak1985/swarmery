# Phase 10 — Overview tab built block by block
Status: Done
**Covers:** SC-11
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 9 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup

## In plain words

Вкладка «Огляд» зараз має інші блоки, ніж у макеті: замість картки «Критерії приймання» з трьома групами там проста смужка з цифрами, посередині стоїть стара картка фази з рішеннями, а права колонка складається з дрібних підписів без рамок. Після цієї фази зліва будуть три картки макета: «Що робить ця фаза», «Варто перевірити» і «Критерії приймання». Справа три картки: «Прогноз і факт» зі смугами тривалості та впевненості, зонами й ризиками, «Запуски» з міні-хронологією і «Залежності» з ланцюжком фаз і реченням про наступну.

## Goal

Rebuild `PhaseOverviewTab.tsx` so its blocks, their order and their inner layout are those of `mockup/tab-overview.png`.

## Out of scope

- No new endpoint: everything comes from the epic DTO, `checks`, sessions and `…/files`.
- Decisions and the stop answer stay in `PhaseStateBlock` (phase 9 places it above the tab body).

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx` — two columns `flex flex-wrap gap-5`: main `flex-[1_1_520px]`, aside `flex-[1_1_340px]` (not 280px).
- Main column, in order: (1) `PhaseSection` «Що робить ця фаза», toggle «простими словами / технічно» as a segmented control in the header right, text 15px/1.65 ink-2, SC chips (`SC-n <short>` from the doc **Covers:** line + spec) under it; (2) `PhaseSection tone="amber"` «Варто перевірити · N» with right note «місця, де агент щось обійшов», each hit = tag `kind · хід N` + plain explanation + the agent quote in italic ink-dim (from `phase.workaroundHits`), hidden when N = 0; (3) `PhaseSection` «Критерії приймання» with right link «усі N критеріїв →», a segmented bar with ONE segment per criterion (green ticked, blue red-test-written, grey open — reuse `criteriaModel`/`segmentTone` from phase 3), and three group tiles in a 3-column grid (label mono uppercase, big `done/total` 20px semibold, hint 12.5px ink-dim: «перевіряє верифікатор» / «позначаєте лише ви» / «закривається під час злиття»); (4) when `## Completion Report` is filled, `PhaseSection` «Що зроблено» with the report rendered (moved from the Forecast tab's `PhaseSummary`).
- Remove the embedded `PhaseCard` from the overview (its meta line «ran · criteria · edited» is now in the pipeline note; its decisions list is in `PhaseStateBlock`).
- Aside, in order: (a) `PhaseSection` «Прогноз і факт»: duration row «тривалість — X із <band>» + bar (elapsed / upper bound of the band, green) + scale «0 … прогноз 4h · розмір XL»; confidence row «впевненість прогнозу 0.50» + 10 segments (brand filled = round(conf×10)); zones «зони · змінено K з N» with chips (green border when changed, from forecast.areas vs actual areas); «ризики з прогнозу» bullet list; (b) `PhaseSection` «Запуски» with right note «сьогодні, HH:MM → зараз»: one row per run (`#n role` mono + `X хв · $Y · outcome` right) and a bar positioned on a shared time axis, ticks at start/middle/end; (c) `PhaseSection` «Залежності»: chips `#n ✓` (green border) → `#n ця фаза` (brand border) → `#n чекає`, then a sentence «Фаза N почнеться, щойно ця зіллється в main.» (or «Остання фаза плану.»).
- Create `tools/swarmery/web/src/pages/plans/overviewModel.ts` + test — `durationBar(phase, runs, now)`, `confidenceSegments(conf)`, `zoneChips(forecast, actualAreas)`, `runRows(runs, now)` (shared with phase 12's timeline: positions in % of the span).
- Modify `PhaseOverviewTab.test.tsx`, locales `en/uk plans.po`.

## Implementation Details

Run role label (`#1 тести спершу`, `#2 реалізація`, `верифікатор`, `рев'ю`): derive in one helper `runRole(session, phase)` in `overviewModel.ts` from what the daemon records about the run (the TDD test-writer run, executor continuation, verifier/review fix round); when nothing says, `#n запуск`. Phase 12 reuses it.

Design source: `specs/001-phase-page-redesign/mockup/` (see its README). The mockup's inline styles are the spec for sizes, gaps and colours; the colour map is in the agent prompt below.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so every earlier phase of this plan is in.
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-11), this doc, and specs/001-phase-page-redesign/mockup/README.md.
DESIGN SOURCE: specs/001-phase-page-redesign/mockup/ — open phase-page.html?tab=overview (file://, no network) and read tab-overview.png. Match block order, headings, card shape, typography and colours exactly; take numbers from the real phase. Colour map: #0e0f12 bg · #131519 surface · #1a1c22 surface2 · #23262e line · #30343d line-strong · #ece7df ink · #c9cdd4 ink-2 · #8b8f99 ink-dim · #5c616b ink-faint · #e8a13a brand · #58c08a green · #e5675f red · #6fa8dc blue. Card = PhaseSection (phase 8). Before you finish, run `node tools/swarmery/web/scripts/phase-page-shots.mjs --tab overview` and put the app screenshot next to mockup/tab-overview.png; list every visible difference you did not fix in the Completion Report.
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

Phase 9.

## Acceptance Criteria

- [x] First commit holds only test files, and `npm test -- src/pages/plans/overviewModel.test.ts` fails on it
- [x] `npm test -- src/pages/plans/overviewModel.test.ts` passes: duration bar 34 min of `>4h` is 14 %, confidence 0.5 gives 5 filled of 10, zones 2 changed of 6
- [x] `npm test -- src/pages/plans/PhaseOverviewTab.test.tsx` passes: main-column headings in order «Що робить ця фаза», «Варто перевірити · 1», «Критерії приймання»; aside headings «Прогноз і факт», «Запуски», «Залежності»; nine criterion segments; three group tiles; no embedded PhaseCard
- [x] `node scripts/phase-page-shots.mjs --tab overview` matches `mockup/tab-overview.png` block for block; remaining differences listed in the Completion Report
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseOverviewTab.tsx` and a new model file.
- A phase with no forecast or no runs: each aside card says so in one line («прогнозу немає», «ще не запускалась») instead of disappearing, so the layout does not jump.

## Notes

Mockup: `mockup/phase-page.html?tab=overview` and `mockup/tab-overview.png`. Added 2026-12-19 after the operator found the shipped page did not match the mockup (blocks, grouping, tabs).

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

Shipped in PR #1053 (merged into main as `5f21209`, branch `swarm/phase-118554`). The daemon run left this doc unticked on main; the boxes were ticked on 2026-12-20 from the evidence below, during the plan close-out (branch `claude/project-thread-95s618`).

What shipped: `PhaseOverviewTab.tsx` rebuilt to `mockup/tab-overview.png` — main column «Що робить ця фаза» (plain/technical toggle, SC chips), amber «Варто перевірити · N», «Критерії приймання» (one segment per criterion, three group tiles), «Що зроблено» when the Completion Report is filled; aside «Прогноз і факт», «Запуски», «Залежності». New `overviewModel.ts` (+ test): `durationBar`, `confidenceSegments`, `zoneChips`, `runRole`, `runRows`. The embedded `PhaseCard` is gone.

Commits (PR #1053): `ca984d54` test-only first commit (TDD), `0e37f442` the rebuild, `acf3d85d` restores a test block the test-first check flagged, `898dc0a1` merge of main.

Verification (2026-12-20, `tools/swarmery/web`, after the plan's last phase): `npm test` 273 files / 2809 tests passed; `npm run build` ✓; `npm run i18n:check` 0 missing in all four uk catalogs; `npx biome lint src` no findings. Screenshot: `specs/001-phase-page-redesign/mockup/compare/overview.png`.

Fixed later, in the design gate (phase 15, commit `944b403`): run bars took brand amber for every run (now blue / grey / green by run tone, as the mockup), and «зони · змінено» read only a scored run's areas, so a live run showed 0 of 6 while the Forecast tab showed 2 — both tabs now use `forecastFilesModel.areasTouched`.

Remaining differences: listed in `mockup/compare/README.md` («Overview»).

Blocked calls: none. Decisions not in the doc: none beyond the PR.
