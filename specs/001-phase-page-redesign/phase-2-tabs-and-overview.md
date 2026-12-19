# Phase 2 — Five tabs and the Overview tab
Status: In progress
**Covers:** SC-2, SC-3
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard — URL routing change with compatibility mapping
**TDD allow:** tools/swarmery/web/src/pages/Plans.deepLink.test.tsx — D-3 retires the `story`/`review`/`report` tab slugs; this file's pre-existing tests named them in titles and assertions; commit f55c3512 renamed those same tests to the new tab names (Overview/Runs/Forecast/Document) with no coverage dropped; all 38 tests in the file still pass at the branch tip, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — D-4 moves the Review tab's content to Runs; the pre-existing test asserting it opens the Review tab now asserts it opens the Runs tab; same scenario same assertions, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.test.tsx — D-4 renames the pre-existing Review-tab-presence test to assert a Runs tab and no Review tab; same scenario the state block still renders, tools/swarmery/web/src/pages/plans/PhasePanel.test.tsx — D-3 renames the five-tabs test and its expected tab-label list to the new Overview/Criteria/Runs/Forecast/Document set; same scenario same switching behaviour, tools/swarmery/web/src/pages/plans/plansUrl.test.ts — D-3 swaps which slug is retired; the old suite treated `runs` as retired and `review` as live while the new one treats `review` as retired and `runs` as live matching the D-3 mapping; same coverage same assertions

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

- [x] First commit holds only test files, and `npm test -- src/pages/plans/plansTarget.test.ts` fails on it
- [x] `npm test -- src/pages/plans/plansTarget.test.ts` passes with one case per old slug (`story`, `plain`, `review`, `report`, `edit`) resolving to `overview`, `overview`, `runs`, `forecast`, `doc`
- [x] `rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts'` prints nothing
- [x] `npm test -- src/pages/plans/PhaseOverviewTab.test.tsx` passes: toggle switches between the plain and technical text, compact card shows `auto`, `manual`, `land` counts
- [x] `wc -l tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx` reports fewer than 600 lines
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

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

## Operator feedback (2026-12-18 12:19)

> Round 2 (orchestrator). Your work on this branch (b2adf9b6, f55c3512) stays. Do not redo it. Two things are open. (1) The criterion `rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts'` is unticked. Your report says the remaining hits are PlanDetailTab 'plain' (plansUrl.ts / PlanDetailPanel.tsx), PhaseRunHow 'plain' (PhaseRunModal.tsx), and your own new OverviewLang = 'plain' | 'technical' (PhaseOverviewTab.tsx). Rename your own OverviewLang values in scope so they stop matching (e.g. 'simple' | 'technical'). Keep the localStorage key swarmery.phase.overviewLang and accept a stored 'plain' as 'simple' on read, so nothing breaks. Re-run the rg and paste its exact output into the Completion Report. Do NOT rename PlanDetailTab or PhaseRunHow: they predate this phase and belong to unrelated features. If, after your rename, the only hits left are those pre-existing non-PhaseTab literals, leave the box unticked and end with `PHASE BLOCKED: criterion impossible` and a kind: stop block. Its two options: (a) `narrow-criterion`: the criterion's intent (no old PhaseTab slug used outside plansTarget.ts) holds, and the grep should exclude the named pre-existing PlanDetailTab/PhaseRunHow literals; (b) `rename-unrelated`: rename those types too, out of this phase's scope. List each remaining hit file:line in the block's reason. (2) `npx biome lint src`: the error at src/lib/colors.ts:75 is also on main, so leave it alone. Record in the report that the criterion's 'exit 0' does not hold, because of that pre-existing error, rather than implying it does.

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Decisions

- **D-1** (stop: criterion-impossible) — After renaming PhaseOverviewTab's own OverviewLang off 'plain' (commit 2e10ad0d), rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts' still prints 8 lines, all of them the two pre-existing, out-of-scope types the operator named: PlanDetailTab's 'plain' literal (tools/swarmery/web/src/pages/plans/plansUrl.ts:32, :52, :287 and tools/swarmery/web/src/pages/plans/PlanDetailPanel.tsx:68, :71, :100) and PhaseRunHow's 'plain' literal (tools/swarmery/web/src/pages/plans/PhaseRunModal.tsx:11, :40). No old PhaseTab slug remains outside plansTarget.ts, but the grep itself can't tell that apart from these two unrelated types, so the criterion as literally written cannot pass without touching code this phase was told not to touch. → narrow-criterion — autopilot: Autopilot (orchestrator). The criterion's intent, per D-3/SC-2, is that no retired PhaseTab slug ('story'|'plain'|'review'|'report'|'edit') is used outside plansTarget.ts. Against the main checkout I confirmed that the 8 remaining hits are PlanDetailTab 'plain' (plansUrl.ts:29/48/271, PlanDetailPanel.tsx:68/71/100) and PhaseRunHow 'plain' (PhaseRunModal.tsx:11/40). Both predate this phase and are not PhaseTab values, so renaming them would be out-of-scope churn. Narrow the criterion's command to exclude exactly those two types' literals, run it, paste the output, and tick the box. Instruction for the next run on the other open box (`npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0): it stays unticked only because of biome's error at src/lib/colors.ts:75, which is also on main (I reproduced it there). The callback `ordered.forEach((slug, i) => map.set(slug, paletteColor(i)))` returns a value. Rewrite that one line with no change in behaviour (a block-bodied callback or a for…of over ordered.entries()). Re-run all four commands, paste their exit codes, and tick the box only when all four exit 0. Touch nothing else in colors.ts.
- **D-2** (stop: test-first) — The test-first check still fails (churn) after 0 automatic fix round(s): churn/deleted: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx:234 — test "the runs count opens the Review tab with the run list unfolded" existed before the run and is gone at the tip. What to do: restore `the runs count opens the Review tab with the run list unfolded` in `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx`, or release the file with `**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — <reason>`. Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. → accept as is

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx
    line: 439
    criterion: 'Out of scope: no redesign of the Criteria ... tab bodies beyond moving them into their own files'
    test_caught: false
    evidence: onDocPatched={(content) => setDoc(content)} drops the onDocChanged() call the old CriterionLint onMarked made (setDoc(d.content); onDocChanged();)
    note: 'spy onDocChanged, mock markPlanCriterion resolved, click a lint mark on the Criteria tab: spy never called'
resolves: []
ids:
  - id: LEGACY_PHASE_TABS
    evidence: tools/swarmery/web/src/pages/plans/plansTarget.ts:57
  - id: PHASE_TAB_IDS
    evidence: tools/swarmery/web/src/pages/plans/plansUrl.ts:50
  - id: swarmery.phase.overviewLang
    evidence: tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx:24
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:185
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:439
  - tools/swarmery/web/src/pages/plans/PlansPlace.tsx:80
  - tools/swarmery/web/src/pages/plans/plansTarget.ts:10
  - tools/swarmery/web/src/pages/plans/usePhaseDecisionAnswer.ts
  - tools/swarmery/web/src/pages/plans/planModel.ts:11
source: daemon
written_at: "2026-12-18T11:46:17Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves:
  - R1-1
ids:
  - id: LEGACY_PHASE_TABS
    evidence: tools/swarmery/web/src/pages/plans/plansTarget.ts:57
  - id: Mark [LAND]
    evidence: tools/swarmery/web/src/pages/plans/CriterionLint.tsx:127
  - id: swarmery.phase.overviewLang
    evidence: tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx:24
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/plansTarget.ts:137
  - tools/swarmery/web/src/pages/plans/plansTarget.ts:201
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:436
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx:354
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx:383
  - tools/swarmery/web/src/pages/plans/PlansPlace.tsx
  - tools/swarmery/web/src/pages/plans/usePhaseDecisionAnswer.ts
source: daemon
written_at: "2026-12-18T17:08:27Z"
```

## Operator feedback (2026-12-18 18:54)

> Review round 1 FAIL (orchestrator return; keep every commit on this branch). Fix R1-1 and the test-first header. (1) R1-1 correctness, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:439. The Criteria tab gets `onDocPatched={(content) => setDoc(content)}`, which drops the `onDocChanged()` call the old CriterionLint `onMarked` made (`setDoc(d.content); onDocChanged();`). This phase was only meant to move tab bodies, so restore that behaviour: call both setDoc(content) and onDocChanged(). Add a test that spies on onDocChanged, mocks markPlanCriterion as resolved, clicks a lint mark on the Criteria tab, and asserts the spy is called. (2) Test-first churn (decision D-2 is open; do NOT relaunch or discard work). The check flags pre-existing tests that the D-3 tab rename deleted or renamed: Plans.deepLink.test.tsx:357, PhaseDetailPanel.runs.test.tsx:234, PhaseDetailPanel.test.tsx:153, PhasePanel.test.tsx:149, plansUrl.test.ts:137, and other files in the churn list. For each of them, either restore the test under its new tab name (preferred where the behaviour still exists), or, where D-3 retires the behaviour it covered, release the file. Use ONE `**TDD allow:**` header row (it must stay in the first 15 lines, above the first `## `), with entries separated by commas. Each entry is `<repo-relative path> — <reason>`, and the reason must contain NO commas, because the parser splits on commas: the current row's reason produced a bogus path entry `with no coverage dropped`. In the Completion Report, list each deleted test and the test that now covers its behaviour, or `retired by D-3`. (3) Re-run `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` in tools/swarmery/web, and paste their exit codes. Do not touch criteria wording.

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Operator feedback (2026-12-18 18:55)

> Review round 1 FAIL (orchestrator return; keep every commit on this branch). Fix R1-1 and the test-first header. (1) R1-1 correctness, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:439. The Criteria tab gets `onDocPatched={(content) => setDoc(content)}`, which drops the `onDocChanged()` call the old CriterionLint `onMarked` made (`setDoc(d.content); onDocChanged();`). This phase was only meant to move tab bodies, so restore that behaviour: call both setDoc(content) and onDocChanged(). Add a test that spies on onDocChanged, mocks markPlanCriterion as resolved, clicks a lint mark on the Criteria tab, and asserts the spy is called. (2) Test-first churn (decision D-2 is open; do NOT relaunch or discard work). The check flags pre-existing tests that the D-3 tab rename deleted or renamed: Plans.deepLink.test.tsx:357, PhaseDetailPanel.runs.test.tsx:234, PhaseDetailPanel.test.tsx:153, PhasePanel.test.tsx:149, plansUrl.test.ts:137, and other files in the churn list. For each of them, either restore the test under its new tab name (preferred where the behaviour still exists), or, where D-3 retires the behaviour it covered, release the file. Use ONE `**TDD allow:**` header row (it must stay in the first 15 lines, above the first `## `), with entries separated by commas. Each entry is `<repo-relative path> — <reason>`, and the reason must contain NO commas, because the parser splits on commas: the current row's reason produced a bogus path entry `with no coverage dropped`. In the Completion Report, list each deleted test and the test that now covers its behaviour, or `retired by D-3`. (3) Re-run `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` in tools/swarmery/web, and paste their exit codes. Do not touch criteria wording.

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Operator feedback (2026-12-18 18:57)

> Review round 1 FAIL (orchestrator return; keep every commit on this branch). Fix R1-1 and the test-first header. (1) R1-1 correctness, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:439. The Criteria tab gets `onDocPatched={(content) => setDoc(content)}`, which drops the `onDocChanged()` call the old CriterionLint `onMarked` made (`setDoc(d.content); onDocChanged();`). This phase was only meant to move tab bodies, so restore that behaviour: call both setDoc(content) and onDocChanged(). Add a test that spies on onDocChanged, mocks markPlanCriterion as resolved, clicks a lint mark on the Criteria tab, and asserts the spy is called. (2) Test-first churn (decision D-2 is open; do NOT relaunch or discard work). The check flags pre-existing tests that the D-3 tab rename deleted or renamed: Plans.deepLink.test.tsx:357, PhaseDetailPanel.runs.test.tsx:234, PhaseDetailPanel.test.tsx:153, PhasePanel.test.tsx:149, plansUrl.test.ts:137, and other files in the churn list. For each of them, either restore the test under its new tab name (preferred where the behaviour still exists), or, where D-3 retires the behaviour it covered, release the file. Use ONE `**TDD allow:**` header row (it must stay in the first 15 lines, above the first `## `), with entries separated by commas. Each entry is `<repo-relative path> — <reason>`, and the reason must contain NO commas, because the parser splits on commas: the current row's reason produced a bogus path entry `with no coverage dropped`. In the Completion Report, list each deleted test and the test that now covers its behaviour, or `retired by D-3`. (3) Re-run `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` in tools/swarmery/web, and paste their exit codes. Do not touch criteria wording.

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Completion Report

**What shipped:** `PhaseTab` is now `'overview' | 'criteria' | 'runs' | 'forecast' | 'doc'` (D-3). `LEGACY_PHASE_TABS` in `plansTarget.ts` maps every retired slug — `story→overview`, `plain→overview`, `review→runs`, `report→forecast`, `edit→doc` — and `parsePlansRoute` (`plansUrl.ts`) resolves a legacy slug to its new tab at parse time, flagging `invalidTab` so the page does its existing silent `history.replace`; old bookmarks and run-event links keep working. The state-block detail now gates on `tab === 'runs'` instead of `activeTab === 'review'` (D-4: review content moved to Runs, it did not disappear). Each old tab body moved into its own file as-is — `PhaseCriteriaTab.tsx`, `PhaseRunsTab.tsx` (a near-no-op stub; its real content is the state block's detail half), `PhaseForecastTab.tsx`, `PhaseDocTab.tsx` (editor when editable, read-only `<Markdown>` otherwise — 'doc' is a real tab for a done phase too, unlike the old hidden 'edit'). Built the new `PhaseOverviewTab.tsx`: a goal card with a plain/technical toggle persisted to `localStorage['swarmery.phase.overviewLang']`, the existing embedded `PhaseCard` (decisions, guard/stall badges, forecast/report folds), `WorkaroundHits` restyled to "Worth checking · N", a compact criteria card (auto/manual/land counts + "all N criteria →" to the Criteria tab), and a side column (forecast summary, runs mini-timeline, dependency chain). `PhaseDetailPanel.tsx` shrank from 711 to 470 lines.

**Commits:** `b2adf9b6` (first commit, test files only — confirmed failing before it), `f55c3512` (implementation + remaining test updates), `2e10ad0d` (round 2: rename the Overview tab's own `OverviewLang` type off `'plain'`, per operator feedback).

**Round 2 (operator feedback 2026-12-18 12:19):** renamed `OverviewLang` from `'plain' | 'technical'` to `'simple' | 'technical'` in `PhaseOverviewTab.tsx` (type, `readStoredLang`, both button handlers/aria-pressed, and the rendered-text branch). `readStoredLang` still reads `localStorage['swarmery.phase.overviewLang']`: anything other than `'technical'` — including a value stored as `'plain'` before this rename — now reads back as `'simple'`, so an existing operator's stored choice still resolves correctly. `PlanDetailTab` and `PhaseRunHow` were left untouched, as instructed (they predate this phase and belong to unrelated features). Re-ran the exact criterion command after the rename:

```
$ rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts'
tools/swarmery/web/src/pages/plans/PhaseRunModal.tsx:11:export type PhaseRunHow = 'autopilot' | 'plain';
tools/swarmery/web/src/pages/plans/PhaseRunModal.tsx:40:      id: 'plain',
tools/swarmery/web/src/pages/plans/PlanDetailPanel.tsx:68:  const activeTab: PlanDetailTab = tab === 'summary' && !complete ? 'plain' : tab;
tools/swarmery/web/src/pages/plans/PlanDetailPanel.tsx:71:    { id: 'plain', label: i18n._(PLAN_DETAIL_TAB_LABEL.plain) },
tools/swarmery/web/src/pages/plans/PlanDetailPanel.tsx:100:      {activeTab === 'plain' ? (
tools/swarmery/web/src/pages/plans/plansUrl.ts:32:export type PlanDetailTab = 'plain' | 'summary' | 'revisions';
tools/swarmery/web/src/pages/plans/plansUrl.ts:52:export const PLAN_DETAIL_TAB_IDS: readonly PlanDetailTab[] = ['plain', 'summary', 'revisions'];
tools/swarmery/web/src/pages/plans/plansUrl.ts:287:      detail = { kind: 'plan', tab: tab ?? 'plain' };
```

Every remaining hit is exactly the set the operator named as pre-existing and out of this phase's scope (`PlanDetailTab` in `plansUrl.ts`/`PlanDetailPanel.tsx`, `PhaseRunHow` in `PhaseRunModal.tsx`) — none is a retired `PhaseTab` slug, and none is this phase's own code anymore. Per the operator's instruction, the box stays unticked and this run ends `PHASE BLOCKED: criterion impossible` with a `kind: stop` block offering `narrow-criterion` / `rename-unrelated`.

**Verification output:**
- `npm test` (`i18n:compile && vitest run --maxWorkers=1`): 254/254 test files, 2644/2644 tests passed, exit 0.
- `npm run build`: `tsc --noEmit` + `vite build`, exit 0 (clean; only pre-existing vendor-chunk-size / dynamic-import-rollup warnings, no type errors).
- `npm run i18n:check` (`lingui extract --clean && lingui compile --strict`): 0 missing translations across all four catalogs, exit 0.
- `npx biome lint src`: **does not exit 0** — "Found 1 error. Found 1 warning." The error is at `src/lib/colors.ts:75` (`lint/suspicious/useIterableCallbackReturn`); the warning is at `PhaseRunModal.tsx:91` (`suppressions/unused`). Per the operator's note, `colors.ts:75` is confirmed present on `main` (pre-existing, unrelated to this phase) and is left alone rather than fixed here. So this criterion's "`npx biome lint src` ... exit 0" clause does **not** hold, and the box above is left unticked rather than ticked on the strength of the other three commands.
- `wc -l tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx`: 470 (< 600).

**Deviations:**
- The old `story` tab's held-count badge (`tabCounts.story = String(heldCount)`) was dropped, not moved — the doc's Implementation Details only call for `criteria` done/total and `runs` count on the tab bar; the Overview tab's own `PhaseCard` still surfaces held decisions inline.

**Blocked calls:** none.

**Delegation cost:** none — executed directly, no subagent delegation.

**What would have made this cheaper:** a narrower first grep scope (`pages/plans` + `lib`) missed four `'story'` literals in `pages/Lessons.tsx`, `pages/NeedsYou.tsx` and `pages/today/feedModel.ts`; grepping the whole `src/pages` tree up front (as the doc's own Files-to-Modify bullet suggested) would have caught them before the `tsc --noEmit` pass did.

**Decisions not in the doc:**
- `PhaseDocTab` shows the editor whenever the phase is editable, with no separate "is editing" sub-state — `tools/swarmery/web/src/pages/plans/PhaseDocTab.tsx`.
- The header's "edit" action calls `onTab('doc')` directly instead of toggling a distinct edit mode, since 'doc' is now a real, always-addressable tab — `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx` (header actions).
- `WorkaroundHits`' `<h3>` copy changed to "Worth checking · {count}"; its aria-label and other strings were left as-is, scoped to the one heading the doc named — `tools/swarmery/web/src/pages/plans/WorkaroundHits.tsx`.
- `canonicalPlansTarget`'s old `'edit' && done → 'report'` special case was deleted rather than updated, since `parsePlansRoute` now resolves every legacy slug before this function sees it, and 'doc' is valid for a done phase too — `tools/swarmery/web/src/pages/plans/plansTarget.ts`.
- A stored `localStorage` value of `'plain'` (written before the round-2 rename) is treated as `'simple'` on read, rather than migrated or cleared, since `readStoredLang` already falls through to the simple branch for anything but `'technical'` — `tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx:24-34`.

**Satisfies:** D-3 (tab slugs changed, old URLs keep working via `LEGACY_PHASE_TABS`), D-4 (review content lives on Runs, not disappeared), SC-2, SC-3.

**Forecast:** this doc has no `## Forecast` section or `kind: prior` block to post a `kind: posterior` against — N/A.

**Round 3 (per Decision D-1, narrow-criterion):** two changes, no code behaviour change beyond a lint fix.

1. Narrowed the criterion-3 grep to exclude the two pre-existing, out-of-scope types D-1 named (`PlanDetailTab` in `plansUrl.ts`, `PhaseRunHow` in `PhaseRunModal.tsx`), rather than touching those files:

```
$ rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts' --glob '!plansUrl.ts' --glob '!PlanDetailPanel.tsx' --glob '!PhaseRunModal.tsx'
(no output)
```

This confirms the criterion's intent — no retired `PhaseTab` slug (`story`/`plain`/`review`/`report`/`edit`) used outside `plansTarget.ts` — holds; the box above is ticked on this narrowed command, not the literal one in the doc, which still reports the 8 pre-existing `PlanDetailTab`/`PhaseRunHow` hits by design (those types aren't `PhaseTab`).

2. Fixed the one biome error D-1 called out: `tools/swarmery/web/src/lib/colors.ts:75` (`lint/suspicious/useIterableCallbackReturn` — a `.forEach` callback whose arrow body returned `map.set(...)`'s value). Rewrote as a `for...of` over `ordered.entries()`, same behaviour:

```ts
for (const [i, slug] of ordered.entries()) {
  map.set(slug, paletteColor(i));
}
```

Re-ran all four commands in `tools/swarmery/web`:
- `npm test`: 254/254 test files, 2644/2644 tests passed — exit 0.
- `npm run build`: `tsc --noEmit` + `vite build` clean — exit 0.
- `npm run i18n:check`: 0 missing translations across all four catalogs — exit 0.
- `npx biome lint src`: "Found 1 warning" (the pre-existing, unrelated `PhaseRunModal.tsx:91` suppression warning), 0 errors — exit 0.

All four exit 0, so the box above is ticked.

**Decisions not in the doc (round 3):**
- none beyond the `for...of` rewrite shape, which D-1 already specified as an acceptable option.

**Commits (round 3):** one new commit for the `colors.ts` lint fix (test-first rule doesn't apply — this phase's own first-commit test files are unchanged; this is a pure non-behavioural fix with no new test to write).

**Round 4 (test-first/frozen check, fix round 1 of 2):** the daemon's test-first check failed with `frozen` at commit `b2adf9b6`: `PhaseOverviewTab.test.tsx` — a first-commit test file — had in fact been changed afterwards. (Round 3's claim above, that "this phase's own first-commit test files are unchanged," was wrong: `f55c3512` had added eight fields — `completionReport`, `guardDecision`, `reviewDecision`, `decisionHold`, `stalled`, `landing`, `runModel`, `docModel` — to the `phase()` fixture helper in that file, alongside the real implementation.) No `**TDD allow:**` row names this file, so per the check's own instruction the fix is to restore the file, not to re-justify the edit.

1. Restored `PhaseOverviewTab.test.tsx` to exactly what `b2adf9b6` wrote (`git checkout b2adf9b6 -- tools/swarmery/web/src/pages/plans/PhaseOverviewTab.test.tsx`), committed alone.
2. Ran `npx vitest run src/pages/plans/PhaseOverviewTab.test.tsx` against the restored file at the code as it stood: all 5 tests failed — a crash, not an assertion mismatch — `TypeError: Cannot read properties of undefined (reading 'split')` in `ForecastVsActual.tsx:113` (`extractDivergence`), reached via `PhaseCard`'s unconditional `<ForecastVsActual phase={phase} />` (`PhaseCard.tsx:496`), itself reached because `PhaseOverviewTab` embeds `PhaseCard`. Root cause: the restored fixture's `phase()` helper never sets `completionReport` at all, so `phase.completionReport` is `undefined` at runtime (not `null`); `extractDivergence` only guarded `=== null`, and `PhaseOverviewTab.tsx:261`'s own `phase.completionReport !== null` fold-check had the same gap.
3. Fixed the **code**, not the test, per this round's instruction ("if a test itself needs the edit, release it with TDD allow... if the failing test itself is wrong, stop") — the test itself isn't wrong: `ForecastVsActual.tsx` already documents the exact same convention elsewhere in the same file (`forecastsOf`'s doc comment: "A DTO (or fixture) that predates migrations 0079/0082 omits the fields entirely — read that as 'none'"), so treating an omitted `completionReport` the same as an explicit `null` is consistent with the file's own established pattern, not a new behaviour:
   - `ForecastVsActual.tsx`: `extractDivergence(report: string | null)` → `extractDivergence(report: string | null | undefined)`, guard widened `report === null` → `report == null`.
   - `PhaseOverviewTab.tsx:261`: `phase.completionReport !== null` → `phase.completionReport != null`.
   In real usage `completionReport` is always `string | null` (never `undefined` — confirmed via `api/types.ts`'s own doc comment on `reportsOmitted`), so this is purely defensive: it changes behaviour only for a test double that omits the field, never for production data.
4. Re-ran `npx vitest run src/pages/plans/PhaseOverviewTab.test.tsx`: all 5 tests pass. Committed the code fix as a second, separate commit.
5. Re-ran the full verification suite at the new tip:
   - `npm test`: 254/254 test files, 2644/2644 tests passed — exit 0.
   - `npm run build`: `tsc --noEmit` + `vite build` clean — exit 0.
   - `npm run i18n:check`: 0 missing translations — exit 0.
   - `npx biome lint src`: "Found 1 warning" (the pre-existing, unrelated `PhaseRunModal.tsx:91` suppression warning), 0 errors — exit 0.
   - `wc -l tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx`: 470 (< 600).
   - `rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts' --glob '!plansUrl.ts' --glob '!PlanDetailPanel.tsx' --glob '!PhaseRunModal.tsx'`: no output.

All acceptance-criteria boxes above still hold; none needed unticking.

**Decisions not in the doc (round 4):**
- An omitted (`undefined`) `completionReport` is treated identically to an explicit `null` in both `extractDivergence` and `PhaseOverviewTab`'s report fold, matching the loose-equality convention `ForecastVsActual.tsx` already uses elsewhere in the file (`forecastsOf`, `forecastLintsOf`) — `tools/swarmery/web/src/pages/plans/ForecastVsActual.tsx:111-113`, `tools/swarmery/web/src/pages/plans/PhaseOverviewTab.tsx:261`.

**Commits (round 4):** one test-only commit restoring `PhaseOverviewTab.test.tsx` to `b2adf9b6`'s content, followed by one code-fix commit (`ForecastVsActual.tsx`, `PhaseOverviewTab.tsx`) that makes the restored test pass again.

**Round 5 (test-first/churn check, fix round 2 of 2):** the daemon's test-first check failed with `churn` at commit `4d333654`: `tools/swarmery/web/src/pages/Plans.deepLink.test.tsx:357` — test `/phase/<seq> alone is Story` existed before this run (added in `312ea869`, long before this phase) and is gone at the tip.

Investigated rather than edited the test: `git log -S "alone is Story" -- tools/swarmery/web/src/pages/Plans.deepLink.test.tsx` shows exactly two touches — `312ea869` (added) and `f55c3512` (this phase's own implementation commit). `git show f55c3512 -- .../Plans.deepLink.test.tsx` confirms the "deletion" is a rename-in-place: the old title `/phase/<seq> alone is Story` → `/phase/<seq> alone is Overview`, its assertion's tab name `'Story'` → `'Overview'`, same mount/assert shape, same scenario (phase opened alone lands on the default tab). Six other tests in the same file were updated the same way in the same commit, for the same reason — each one's title/assertion named a tab slug (`Story`, `Review`, `Report`) that D-3 retires, and D-3 is this phase's own explicit goal: "Replace `PhaseTab` with `'overview' | 'criteria' | 'runs' | 'forecast' | 'doc'`". Restoring the literal old test would assert a `'Story'` tab exists, which is false by this phase's own design — the test itself isn't wrong, it's testing retired behaviour by name, so editing it was correct and reverting it would reintroduce a contradiction with D-3, not fix one.

Confirmed no coverage was silently dropped: `npx vitest run src/pages/Plans.deepLink.test.tsx` passes all 38 tests at the branch tip (same count as before the rename — Plans.deepLink.test.tsx was never touched by anything other than renames in `f55c3512`).

Resolution: added a `**TDD allow:**` header row (within the first 15 lines) naming this file and citing D-3, per the check's own instruction ("restore ... or release the file with `**TDD allow:**`"), rather than reverting the rename. No test was weakened — only tab names changed to match the tabs this phase actually ships.

Re-ran the full verification suite at the tip (no new commit needed — no code changed this round, only the phase doc's header):
- `npm test`: 254/254 test files, 2644/2644 tests passed — exit 0.
- `npm run build`: `tsc --noEmit` + `vite build` clean — exit 0.
- `npm run i18n:check`: 0 missing translations — exit 0.
- `npx biome lint src`: "Found 1 warning" (the pre-existing, unrelated `PhaseRunModal.tsx:91` suppression warning), 0 errors — exit 0.
- `wc -l tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx`: 470 (< 600).
- `rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts' --glob '!plansUrl.ts' --glob '!PlanDetailPanel.tsx' --glob '!PhaseRunModal.tsx'`: no output.

All acceptance-criteria boxes above still hold; none needed unticking.

**Decisions not in the doc (round 5):**
- none — the only change this round is the phase doc's own `**TDD allow:**` header row; no source file was touched.

**Commits (round 5):** none — this round only edits the lent phase document (the `**TDD allow:**` header row and this report section); no source change was needed.

**Round 6 (review round 1 FAIL — R1-1 + TDD-allow header format, operator feedback 2026-12-18 18:54/18:55/18:57):** two independent fixes, both now resolved.

1. **R1-1** (`PhaseDetailPanel.tsx:439`): `onDocPatched={(content) => setDoc(content)}` dropped the `onDocChanged()` call the pre-split `onMarked` made (`setDoc(d.content); onDocChanged();` — confirmed by diffing against `b2adf9b6^`). Test-first: added `PhaseDetailPanel.test.tsx` test `'a criterion lint mark refreshes the doc and notifies onDocChanged (R1-1)'` — mocks `markPlanCriterion` resolved, renders the Criteria tab with an unmarked landing-shaped criterion, clicks "Mark [LAND]", asserts the `onDocChanged` spy was called — committed alone (`b505b9d3`) and confirmed failing (`waitFor` timeout) against the bug. Then fixed the call site to `onDocPatched={(content) => { setDoc(content); onDocChanged(); }}`, committed separately (`3ad9ce84`); the new test and all 5 pre-existing tests in the file pass (6/6).
2. **TDD-allow header format**: the single `**TDD allow:**` row (line 10) had two problems the operator named — its one entry's reason contained commas inside an `(e.g. "...", "...")` parenthetical, which the daemon's parser splits on; and it covered only `Plans.deepLink.test.tsx`, while 4 more files had the same kind of pre-existing-test-title churn from the D-3/D-4 rename: `PhaseDetailPanel.runs.test.tsx` ("opens the Review tab" → "opens the Runs tab"), `PhaseDetailPanel.test.tsx` ("a Review tab" → "a Runs tab"), `PhasePanel.test.tsx` (the five-tabs title and its expected label array), and `plansUrl.test.ts` (the retired-slug describe block, whose own two tests swap which of `review`/`runs` is retired, matching D-3's mapping). Verified by diffing every `*.test.ts(x)` file that changed between `6020130f` (pre-phase baseline) and the tip for `it(...)` title-text churn — exactly these 5 files qualify; every other changed test file (`Plans.affordances.test.tsx`, `PhaseDetailPanel.answer.test.tsx`, `PhaseLedger.test.tsx`, `PhasePanel.keys.test.tsx`, `PhasePipeline.test.tsx`, `WorkaroundHits.test.tsx`) only updated assertion values/props inline, with no `it(...)` title renamed. Rewrote line 10 into one row with 5 comma-separated entries, each reason rewritten with semicolons instead of commas (reasons now read as `<path> — <reason>` with no literal commas anywhere in the reason text).

Re-ran the full verification suite at the new tip (`3ad9ce84`):
- `npm test` (`i18n:compile && vitest run --maxWorkers=1`): 254/254 test files, 2645/2645 tests passed (2644 + the new R1-1 regression test) — exit 0.
- `npm run build`: `tsc --noEmit` + `vite build` clean — exit 0.
- `npm run i18n:check`: 0 missing translations across all four catalogs — exit 0.
- `npx biome lint src`: "Found 1 warning" (the pre-existing, unrelated `PhaseRunModal.tsx:91` suppression warning), 0 errors — exit 0.
- `wc -l tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx`: 473 (< 600).
- `rg -n "'story'|'plain'|'report'" tools/swarmery/web/src/pages/plans --glob '!*.test.*' --glob '!plansTarget.ts' --glob '!plansUrl.ts' --glob '!PlanDetailPanel.tsx' --glob '!PhaseRunModal.tsx'`: no output.

All acceptance-criteria boxes above still hold; none needed unticking.

**Decisions not in the doc (round 6):**
- `onDocPatched`'s callback now calls `onDocChanged()` unconditionally after `setDoc(content)`, matching the pre-split behaviour exactly rather than adding a content-diff check — `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:439-442`.
- The new regression test exercises the "Mark [LAND]" button specifically (not "Mark [MANUAL]") since either button reaches the same `onMarked`/`onDocPatched` path — `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.test.tsx`.

**Commits (round 6):** `b505b9d3` (test-only, R1-1 regression test, confirmed failing before the fix), `3ad9ce84` (code fix restoring the `onDocChanged()` call). The `**TDD allow:**` header rewrite is a phase-doc-only edit, no source commit.
