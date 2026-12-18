# Phase page redesign: pipeline, five tabs, visual criteria, runs and forecast
**Started:** 2026-12-18 · **Status:** active

## In plain words

Сторінка однієї фази зараз показує багато правильних даних, але читати її важко: великий блок «Чому застрягло» стоїть на кожній вкладці, навіть коли нічого не застрягло, прогноз виглядає як сирий список, а запуски сховані в згорнутому рядку. Після цього плану вгорі сторінки буде смуга конвеєра (залежності, тести спершу, реалізація, перевірка, рев'ю, злиття), з якої одразу видно, на якому кроці фаза і чи чекає вона на вас. Вкладок стане п'ять: Огляд, Критерії, Запуски, Прогноз і факт, Документ, і кожна покаже свої дані графічно: смуги прогресу, хронологію запусків, порівняння прогнозу з фактом. Роботу розбито на шість кроків, по одному на кожну частину сторінки, плюс фінальна перевірка. Головний ризик полягає в тому, що старі посилання на вкладки мають і далі відкриватися.

## Objective

Rebuild the phase detail page (`tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx` and friends) around the approved mockup (claude.ai artifact "Макет сторінки фази"): a phase pipeline strip under the header, five tabs (`overview`, `criteria`, `runs`, `forecast`, `doc`) replacing today's six (`story`, `plain`, `criteria`, `review`, `report`, `edit`), and visual forms for criteria, runs and forecast-vs-actual. Everything the current page can do (answer a decision, tick a criterion, land, reopen, edit the doc, see review findings) stays reachable.

## Architecture decisions

- **D-1 — The pipeline is derived on the client.** A pure function `phasePipeline(phase, state)` in `tools/swarmery/web/src/pages/plans/phasePipelineModel.ts` maps `EpicPhase` + `PhaseState` (`api/types.ts`: `blocker`, `checks`, `story`) to six steps (`deps`, `tests-first`, `implement`, `verify`, `review`, `land`), each `done | active | blocked | waiting | skipped | off`. No new endpoint: every input is already on `GET …/phases/{id}/state` and the epic DTO.
- **D-2 — The boxed state block shows only when the operator has something to do.** `PhaseStateBlock.tsx` keeps its controls; the strip replaces its head whenever `state.next` is null and the blocker is `running`, `not-started` or `deps` (extends the running-only slim line shipped in PR 1007).
- **D-3 — Tab slugs change, old URLs keep working.** `PhaseTab` in `PhasePanel.tsx` becomes `'overview' | 'criteria' | 'runs' | 'forecast' | 'doc'`; `plansTarget.ts` maps `story|plain → overview`, `review → runs`, `report → forecast`, `edit → doc` when parsing a URL, so bookmarks and links in run events still land.
- **D-4 — Review content moves, not disappears.** The review ledger (`ReviewStateLedger.tsx`, `ReviewFindings.tsx`, `ImplicitDecisions.tsx`) renders on the Runs tab under the run it belongs to; the pipeline's `review` step links there.
- **D-5 — One new read endpoint, over data the daemon already records.** `GET /api/epics/{taskId}/phases/{phaseId}/files` returns the files the phase's latest run changed: the stored `internal/actuals` row (git numstat of the run branch vs its pinned start point) when the run has ended, and `actuals.Recorder.Compute` on demand while a run is live. Implemented in `tools/swarmery/internal/api/epics_phase_files.go`; no schema change.
- **D-6 — No new chart library.** Bars, segments and the timeline are plain elements with Tailwind classes, as the mockup does; `lib/markdown.tsx` renders doc text with `softWrap`.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Phase pipeline strip | `phase-1-pipeline-strip.md` | — |
| 2 | Five tabs and the Overview tab | `phase-2-tabs-and-overview.md` | 1 |
| 3 | Criteria tab | `phase-3-criteria-tab.md` | 2 |
| 4 | Runs tab | `phase-4-runs-tab.md` | 2 |
| 5 | Forecast and actual tab | `phase-5-forecast-tab.md` | 2 |
| 6 | Document tab | `phase-6-document-tab.md` | 2 |
| 7 | Quality gate | `phase-7-quality-gate.md` | 3, 4, 5, 6 |

Critical path: 1 → 2 → 5 → 7 (phase 5 is the only one with a backend part). Phases 3, 4, 5 and 6 touch different components and can run in parallel after 2.

## Risks

- Old tab URLs (`?tab=story`, `/review`) in run events and notifications stop resolving: covered by D-3 and an explicit test in phase 2.
- `PhaseDetailPanel.tsx` (711 lines) is edited by phases 2–6: each phase moves its tab body into its own file first (`PhaseOverviewTab.tsx`, `PhaseCriteriaTab.tsx`, …) to keep merges small.
- i18n: every new string needs a `uk` translation or `src/i18n/literals.test.ts` fails.
- A live run whose branch cannot be diffed (worktree gone): the endpoint returns `files: null` with `reason`, and the tab says "not measured" instead of guessing.

## Definition of Done

- All seven phases done; `cd tools/swarmery && make build && make test` and `cd tools/swarmery/web && npm test` green.
- A running, a blocked, a waiting-on-deps and a done phase each render the pipeline with the right active step (component tests in phase 1).
- Every old tab slug opens the matching new tab (test in phase 2).
- [MANUAL] the operator opens three real phases on the local dashboard and confirms the page matches the mockup's structure.

## Constitution check

- C-1 Vendor neutrality — дотримано: only `tools/swarmery/**` changes, outside `plugins/**`.
- C-2 Graduation rule — дотримано: no plugin components added or moved.
- C-3 Template resolution — дотримано: no templates involved.
- C-4 Plugin semver — дотримано: no plugin changes, so no bump.
- C-5 Operator gates — дотримано: each phase lands through a PR the operator merges.
- C-6 Plans in specs/ — дотримано: this plan lives in `specs/001-phase-page-redesign/`.

## Artifacts

- `spec.md` — SC-1…SC-8.
- Mockup: claude.ai artifact "Макет сторінки фази" (five artboards, one per tab).
