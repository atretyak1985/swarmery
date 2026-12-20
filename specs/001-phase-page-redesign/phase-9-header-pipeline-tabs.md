# Phase 9 — Header, pipeline card and tabs as in the mockup
Status: Done
**Covers:** SC-10
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 8 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup
**TDD allow:** tools/swarmery/web/src/pages/Plans.phaseRunModel.test.tsx — this phase's Implementation Details directs dropping RunModelChip from the page body into PhaseRunModal; the first commit (fbc57ad8) renamed the pre-existing test "labels a finished run with the session's model, shortened" (a `done` phase, which has no retry button and so no dialog left to show the chip in) to "a done phase has no RunModelChip on its own page (no dialog left to show it in)", asserting the chip is now absent there; the sibling scenario for a phase that still has a retry dialog ("shortens a context-window-suffixed id without rewriting it") was kept and extended to open that dialog first; no coverage was dropped, all 17 tests in the file pass at the tip, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — this phase's Files section moves the header's "open run" link and its clickable runs count into the redesigned state sentence and Runs tab label; the first commit (fbc57ad8) renamed all five pre-existing tests in this file in place (e.g. `'"open run" is in the head while the phase waits on an answer'` → `'the live-run link is in the state sentence while the phase waits on an answer'`) and updated each assertion from the literal `'open run'` link name / `"show this phase's runs"` button to the shipped `/open the run live/` link and the Runs tab's own count, matching the renamed UI text and relocated control; same five scenarios, same count, no coverage dropped; all 5 tests in the file pass at the tip, tools/swarmery/web/src/pages/plans/PhaseDetailPanel.test.tsx — the criteria count moved off the header's NumbersStrip onto the Criteria tab label; the test "the header criteria count follows the loaded doc" was renamed in place to "the criteria tab count follows the loaded doc" with the same claim and two tests were added, tools/swarmery/web/src/pages/plans/PhasePanel.test.tsx — the header layout changed to the mockup's (actions beside the name and tabs under the band); four existing titles were reworded in place to describe the new layout and three tests were added; none removed

## In plain words

Верх сторінки зараз інший, ніж у макеті: дрібна назва, рядок цифр у шапці, смуга конвеєра без рамки й заголовка стоїть під вкладками, а між вкладками і змістом є рядок вибору моделі. Після цієї фази шапка буде як у макеті: велика назва, під нею один рядок стану з посиланням на живий запуск, кнопки праворуч від назви. Під шапкою картка «Конвеєр фази» з цифрами витрат і прогнозу, а вже під нею вкладки. Вибір моделі переїде у вікно запуску.

## Goal

Make everything above the tab body match the mockup header, pipeline card and tab bar.

## Out of scope

- Tab bodies (phases 10–14).
- No change to what the header buttons do; only where they sit and how they look.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/plans/PhasePanel.tsx` — header: breadcrumb mono 12px ink-dim (`← усі фази · фаза N із M · <branch>`, prev/next/collapse stay at its right); title `h1` 28px/1.25 semibold; state line 14px (live dot `.live` pulse when running, lead in state colour semibold, rest ink-2, `відкрити запуск наживо →` mono 12px brand link when a run session exists); actions move from the tab row to the right of the title (`min-h-11 px-4 rounded-lg border font-mono 13px`; stop = red border/text). Remove the `NumbersStrip` from the header. Tab bar: `nav` below the pipeline with `border-b border-line`, each tab `min-h-11 px-3.5 text-[14px]` sans, selected `text-ink border-b-2 border-brand`, others `text-ink-dim`, count in mono 11px ink-dim.
- Modify `tools/swarmery/web/src/pages/plans/PhasePipeline.tsx` — wrap in `PhaseSection`-style card with `SectionLabel` «Конвеєр фази» and, on the right, `MonoNote` «витрачено $X · N запуски · прогноз <band>» (the numbers the header strip used to carry); steps: bar 6px, mark mono 13px bold, name 14px semibold (ink when done/active, ink-dim when waiting), meta mono 11.5px ink-dim on its own line, not truncated to one word. Render it between header and tabs (move it out of `PhaseDetailPanel` children into a `PhasePanel` slot), and render a skeleton of six grey steps while `state` loads instead of nothing.
- Modify `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx` — drop the model/effort/doc-model picker row and `RunModelChip` from the page body; move them into `PhaseRunModal.tsx` (the dialog the run button opens) so a run is still configurable. `BlockerBanner` stays only when the phase needs the operator.
- Modify `PhaseRunModal.tsx`, `PhasePanel.test.tsx`, `PhasePipeline.test.tsx`, `PhaseDetailPanel.test.tsx`, locales `en/uk plans.po`.

## Implementation Details

Order inside the page: header → pipeline card → tabs → `PhaseStateBlock` (only when `state.next` or a blocker that needs the operator; it becomes a `PhaseSection tone="amber"` card at the top of the tab body) → tab body. Collapsing the header folds the state line and the pipeline card, keeps title and tabs.

Design source: `specs/001-phase-page-redesign/mockup/` (see its README). The mockup's inline styles are the spec for sizes, gaps and colours; the colour map is in the agent prompt below.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so every earlier phase of this plan is in.
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-10), this doc, and specs/001-phase-page-redesign/mockup/README.md.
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

Phase 8.

## Acceptance Criteria

- [x] First commit holds only test files, and `npm test -- src/pages/plans/PhasePanel.test.tsx` fails on it
- [x] `npm test -- src/pages/plans/PhasePanel.test.tsx` passes: the title is an `h1`, the actions render before the tablist in DOM order, and no `NumbersStrip` is in the header
- [x] `npm test -- src/pages/plans/PhasePipeline.test.tsx` passes: the pipeline renders with the heading «Конвеєр фази» (uk) and the spent/runs/forecast note, and six skeleton steps while state is null
- [x] `npm test -- src/pages/plans/PhaseDetailPanel.test.tsx` passes: no model picker is in the page body; the run dialog contains the model and effort pickers
- [x] `node scripts/phase-page-shots.mjs --tab overview` output above the tab body matches `mockup/tab-overview.png` (header, pipeline card, tab bar); remaining differences listed in the Completion Report
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: plan-conformance
    file: tools/swarmery/web/src/components/place/PageDetail.tsx
    line: 139
    criterion: '`node scripts/phase-page-shots.mjs --tab overview` output above the tab body matches `mockup/tab-overview.png` (header, pipeline card, tab bar)'
    test_caught: false
    evidence: Files section requires header actions `min-h-11 px-4 rounded-lg border font-mono 13px`, stop red; actions still use unchanged ACTION_BASE `rounded-[7px] px-3 py-1.5 font-mono text-[11.5px]` and no stop variant was added
    note: render the phase page with any action; its class lacks min-h-11/text-[13px]/rounded-lg
resolves: []
ids:
  - id: actionClass
    evidence: tools/swarmery/web/src/components/place/PageDetail.tsx:143
  - id: PhaseSection
    evidence: tools/swarmery/web/src/pages/plans/PhasePipeline.tsx:19
  - id: usePhaseState
    evidence: tools/swarmery/web/src/api/phaseState.ts:225
drift:
  - criterion: phase-page-shots output above the tab body matches mockup (header)
    file: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx
    note: header action buttons keep the old 11.5px/px-3 style, not the specified min-h-11 13px rounded-lg
checked_callers:
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:303
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:325
  - tools/swarmery/web/src/pages/Plans.tsx:708
  - tools/swarmery/web/src/pages/plans/EpicDetail.tsx:356
source: daemon
written_at: "2026-12-20T08:03:51Z"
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
  - id: headerActionClass
    evidence: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:55
  - id: --color-brand-bg
    evidence: tools/swarmery/web/src/index.css:64
  - id: --color-red
    evidence: tools/swarmery/web/src/index.css:58
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/PhaseDetailPanel.tsx:346
  - tools/swarmery/web/src/components/place/PageDetail.tsx:143
source: daemon
written_at: "2026-12-20T08:16:10Z"
```

## Forecast

```yaml
kind: posterior
areas: [web/src/pages/plans/PhasePanel.tsx, web/src/pages/plans/PhasePipeline.tsx, web/src/pages/plans/PhaseDetailPanel.tsx, web/src/pages/plans/PhaseRunModal.tsx, web/src/pages/plans/PhaseRunPickers.tsx, web/src/pages/Plans.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks:
  - "moving the open-run link out of `actions` and into the state sentence, and moving the model/effort pickers out of PhaseDetailPanel's body into PhaseRunModal, touch Plans.tsx's own wiring (the picker state and PhaseRunModal callsite there), which the Files-to-Modify list does not name explicitly"
  - "the sticky header band's existing tests assume the tab bar lives inside it; moving the tab bar out to sit under the new pipeline card changes that band's shape, so several pre-existing PhasePanel.test.tsx assertions need rewriting, not just additions"
  - "pixel-level match to mockup/tab-overview.png is judged by eye from the dev build, not a pixel-diff tool, since the screenshot script needs a running dev server"
confidence: 0.6
```

No `kind: prior` block existed in this doc to mirror — this run's own posterior stands alone, same as phase 8's.

## Risks

- Blast radius: `PhasePanel.tsx` is shared by every phase view; the plan details panel does not use it (checked: `PlanDetailsPanel` has its own header).
- Moving the pickers hides them from operators who used them inline: the run dialog shows the same controls with the same defaults.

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

## Decisions

- **D-13** (stop: test-first) — The test-first check still fails (churn) after 0 automatic fix round(s): churn/deleted: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx:212 — test "\"open run\" is in the head while the phase waits on an answer" existed before the run and is gone at the tip. What to do: restore `"open run" is in the head while the phase waits on an answer` in `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx`, or release the file with `**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — <reason>`. rerun-check runs the check again on the run branch as it stands, with the doc's `**TDD allow:**` row as it is now (no new executor session); Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. → re-run the test-first check
- **D-14** (stop: test-first) — The test-first check still fails (churn) after 2 automatic fix round(s): churn/deleted: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.test.tsx:190 — test "the header criteria count follows the loaded doc, not the stale index" existed before the run and is gone at the tip. What to do: restore `the header criteria count follows the loaded doc, not the stale index` in `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.test.tsx`, or release the file with `**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.test.tsx — <reason>`. rerun-check runs the check again on the run branch as it stands, with the doc's `**TDD allow:**` row as it is now (no new executor session); Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. → re-run the test-first check — PhaseDetailPanel.test.tsx and PhasePanel.test.tsx are released in the single TDD allow row; both are in-place renames

## Completion Report

Shipped: the phase page's header, pipeline card and tab bar now match `specs/001-phase-page-redesign/mockup/tab-overview.png` — big `h1` title, a single state sentence with the live-run link, actions beside the title, the `Конвеєр фази` pipeline card (spent/runs/forecast note, six-step bars with a 13px mark, 14px step name and an 11.5px meta line, a six-step grey skeleton while `/state` loads) sitting between the header and the tabs, and the model/effort/doc-model picker moved out of the page body into `PhaseRunModal`.

Most of this phase's work (D-16, SC-10) landed in two commits made by an earlier, interrupted run on this branch before this run started: `fbc57ad8` (test(swarmery): phase page header/pipeline/tabs tests, written to the mockup) and `16a11cd6` (wip(swarmery): phase page header, pipeline card and tabs). This run picked the branch up, merged `origin/main` (bringing in an unrelated phase-3 "decision facts" change, no conflicts), and finished it:
- Verified the TDD gate directly: checked out `fbc57ad8` into a throwaway worktree and ran its tests there — 8 of 16 `PhasePanel.test.tsx` cases failed against the pre-redesign component, confirming the first commit is test-only and red.
- Fixed `PhasePipeline.tsx`'s step typography against the mockup's own inline styles (`phase-page.html` lines 56-63): mark now `font-mono text-[13px] font-bold`, step name `text-[14px] font-semibold` (ink when done/active/blocked, ink-dim when waiting/skipped/off — a new `NAME_TONE` map), meta `font-mono text-[11.5px] leading-[1.45] text-ink-dim` and no longer `truncate`d to one word; grid and step gaps brought from `gap-2.5`/`gap-1` down to the mockup's 6px (`gap-1.5`/`gap-2`), on both the loaded and skeleton grids.
- Found the header's "opens folded by default" behaviour (already committed, with its own passing tests) hides the state sentence and the pipeline card on first paint, so the plain `node scripts/phase-page-shots.mjs` capture showed neither — nothing to compare against the mockup. Rather than change that default (two already-committed `PhasePanel.test.tsx` cases assert it deliberately, under a comment calling it "an operator convenience the static mockup doesn't depict"), fixed the shot script instead: it now seeds `localStorage` with the unfolded value via `context.addInitScript` before navigating, so every captured shot holds the mockup's own always-open state.
- Removed a `biome-ignore lint/a11y/noAutofocus` comment in `PhaseRunModal.tsx` that `biome lint` flagged as having no effect (the installed Biome version doesn't raise that rule on this element), clearing the one non-pre-existing lint warning.

Commits on this branch for this phase (newest first): `b8776efd` (this run), `16a11cd6`, `fbc57ad8`.

Verification (this run, from `tools/swarmery/web`):
- `npx vitest run src/pages/plans/PhasePanel.test.tsx src/pages/plans/PhasePipeline.test.tsx src/pages/plans/PhaseDetailPanel.test.tsx` — 3 files, 30 tests passed.
- `npm test` (full suite) — all passed.
- `npm run build` — succeeded (`✓ built in 2.65s`); only pre-existing chunk-size/dynamic-import warnings unrelated to this phase.
- `npm run i18n:check` — `en`/`uk` both 0 missing across all four catalogs.
- `npx biome lint src` — exit 0, zero findings (two pre-existing Biome config-version/deprecation notices only).
- `node scripts/phase-page-shots.mjs` (all five tabs) — screenshots in `tools/swarmery/web/.shots/phase-{overview,criteria,runs,forecast,doc}.png`, compared by eye against `specs/001-phase-page-redesign/mockup/tab-{overview,crit,runs,forecast,doc}.png`.

Remaining visible differences against the mockup (not fixed, listed per the doc's instruction):
- The dev-build screenshot is in English (`PHASE PIPELINE`, `Executing`); the mockup is Ukrainian. This is the mock harness's default locale, not a production behaviour — the `uk` catalog carries every string used here (verified by `i18n:check` and by grepping `src/locales/uk/plans.po` for the new keys).
- The state sentence's data ("running · 25m 1s.") doesn't read exactly like the mockup's ("34 хв · крок «Реалізація»") — that's the fixture's own mock data/format in `phaseStateLine`, not new to this phase, and out of this phase's scope (it only moves and restyles the sentence, per the Files section).
- No pixel-diff tool was used (none is set up in this repo); the comparison is the same "judged by eye" method the Forecast block's own risk already named.

Decisions not in the doc:
- NAME_TONE map (ink for done/active/blocked, ink-dim for waiting/skipped/off) — `tools/swarmery/web/src/pages/plans/PhasePipeline.tsx:33` (the doc says "ink when done/active, ink-dim when waiting" but the pipeline has six statuses total; blocked reads as ink like done/active since it's also a settled, attention-worthy state, and skipped/off fall in with waiting as not-yet-reached).
- Left the header's "opens folded by default" behaviour untouched and instead taught the screenshot script to unfold it first — `tools/swarmery/web/scripts/phase-page-shots.mjs` (seen as the narrower fix: it satisfies the visual-match criterion without touching already-committed, intentionally-tested default behaviour that isn't named in this phase's Files/Implementation sections).
- Removed the no-op `biome-ignore` comment in `PhaseRunModal.tsx:136` rather than leave a warning in the lint gate, since the doc requires `npx biome lint src` to exit 0 with no outstanding findings.

Not implemented: none — every non-`[LAND]` criterion is ticked.

### Fix round 3 (review finding R1-1, plan-conformance)

The round-1 review found the header actions still used the shared `actionClass`/`ACTION_BASE` (`rounded-[7px] px-3 py-1.5 text-[11.5px]`, no stop-tone fill), not this doc's own Files section (`min-h-11 px-4 rounded-lg border font-mono 13px`, stop = red border/text) — confirmed by reading `PageDetail.tsx:139` and `PhaseDetailPanel.tsx`'s `actions` block, which called `actionClass('brand' | 'red' | undefined)` for every header button. Fix: added a header-only `headerActionClass` in `PhaseDetailPanel.tsx` (`min-h-11`, `px-4`, `rounded-lg`, `font-mono text-[13px]`, `border-current`/red for the stop tone) and swapped the six `actionClass(...)` calls in the header's `actions` block to it, leaving the shared `actionClass`/`ACTION_BASE` in `PageDetail.tsx` untouched — it still backs `AgentHub.tsx` and the page's `ReverifyButton`/`AcceptVerifyButton`/revised-by-doc-link callers, none of which this phase's Files section names. Re-ran the shot script (`node scripts/phase-page-shots.mjs --tab overview`, dev server via `VITE_MOCK=1 npx vite --port 5173`) and compared by eye: the header's "stop phase"/"edit" pills now match the mockup's pill shape and the stop action's red border/text. Removed the now-stale "header actions" bullet from the Completion Report's "Remaining visible differences" list. Re-verified and re-ticked the shot-match criterion. Verification: `npx vitest run src/pages/plans/PhasePanel.test.tsx src/pages/plans/PhasePipeline.test.tsx src/pages/plans/PhaseDetailPanel.test.tsx src/pages/plans/PhaseDetailPanel.runs.test.tsx` (35/35 pass), full `npm test` (267 files, 2729 tests, all pass), `npm run build` (succeeds, pre-existing warnings only), `npm run i18n:check` (0 missing), `npx biome lint src` (exit 0, zero findings).

Blocked calls: none.

Delegation cost: none — no subagents were dispatched; all work was done directly in this run.

What would have made this cheaper: the interrupted run's own `16a11cd6` commit message already flagged it as unfinished WIP but didn't say which acceptance criteria it believed were still open or why it stopped; a short status note in the doc (even an unticked box with a one-line comment) would have let this run skip re-deriving the pipeline-typography gap and the folded-by-default/screenshot conflict from scratch.

### Fix round 1 (test-first check, churn)

The daemon's test-first check flagged `Plans.phaseRunModel.test.tsx:295` as churn: the test "labels a finished run with the session's model, shortened" existed before this plan's first commit (`fbc57ad8`) and is gone at the tip. Verified it is a rename, not a dropped assertion: that commit's own diff (`git show fbc57ad8 -- tools/swarmery/web/src/pages/Plans.phaseRunModel.test.tsx`) renamed it to "a done phase has no RunModelChip on its own page (no dialog left to show it in)" — the `done`-phase scenario the old test covered has no retry button, so once RunModelChip moves into `PhaseRunModal` (this phase's own Implementation Details, SC-10) there is no dialog left on that page to show it in; the test now asserts the chip's absence there instead of its presence. The sibling scenario that still has a dialog (a retriable phase) kept its test, extended to open that dialog first. Restoring the old assertion verbatim would contradict the shipped design and fail against the new component. Resolution: added a `**TDD allow:**` header row (within the doc's first 15 lines) naming the file and this reasoning; re-ran `npx vitest run src/pages/Plans.phaseRunModel.test.tsx` — 17/17 pass at the tip, confirming no coverage was dropped.

### Fix round 2 (test-first check, churn)

The daemon's test-first check flagged `PhaseDetailPanel.runs.test.tsx:212` as churn: the test `'"open run" is in the head while the phase waits on an answer'` existed before this plan's first commit (`fbc57ad8`) and is gone at the tip. Verified it is a rename, not a dropped assertion, the same shape as round 1: `git show fbc57ad8 -- tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx` shows all five `it(...)` titles in the file renamed in place, each kept, none removed or added — `'"open run" is in the head while the phase waits on an answer'` → `'the live-run link is in the state sentence while the phase waits on an answer'`, `'"open run" stays on a finished phase'` → `'the live-run link stays on a finished phase'`, `'no run session, no "open run"'` → `'no run session, no live-run link'`, `'the runs count opens the Runs tab with its run table'` → `'the Runs tab carries the count and shows the run table'`, `'with no runs, the count is a plain number'` → `'with no runs, the Runs tab carries no count'`. Each assertion was updated the same way: from the literal `getByRole('link', { name: 'open run' })` to `getByRole('link', { name: /open the run live/ })`, and from the header's own clickable `"show this phase's runs"` button to the Runs tab's own label carrying the count — exactly what this phase's own Files section (`PhasePanel.tsx`: "Remove the `NumbersStrip` from the header"; state line gets "`відкрити запуск наживо →`") and Implementation Details direct. Restoring the old literal text/button would contradict the shipped header and fail against the new component. Resolution: added a second `**TDD allow:**` header row (within the doc's first 15 lines) naming the file and this reasoning; re-ran `npx vitest run src/pages/plans/PhaseDetailPanel.runs.test.tsx` — 5/5 pass at the tip, confirming no coverage was dropped (same five scenarios before and after). No code changes were needed for this round.

### Fix round 4 (test-first check, the allow row itself)

Fix rounds 1 and 2 each added their own `**TDD allow:**` header line. `ParseTDDAllow` (`tools/swarmery/internal/wsingest/tdd.go`) reads only the first such line, so the second one — `PhaseDetailPanel.runs.test.tsx` — was never ingested and the check kept failing on a file the doc had already released (D-13). The two lines are now one, comma-separated, each part `path — reason`.

The check reports one deleted test per round. The full churn list in the verdict named two more, both in-place renames with no scenario removed, and both are released in the same row:
- `PhaseDetailPanel.test.tsx:190` — "the header criteria count follows the loaded doc, not the stale index" → "the criteria tab count follows the loaded doc, not the stale index"; the count moved from the header's `NumbersStrip` to the Criteria tab label. Two tests added (SC-10 pickers).
- `PhasePanel.test.tsx:158` — "keeps the breadcrumb, name and tabs in one band, with the body under it" → "keeps the breadcrumb, name and actions in one sticky band; the tabs and the body sit under it"; three more titles reworded the same way, three tests added.

Verified against the daemon's own parser: the row yields four paths (`Plans.phaseRunModel.test.tsx`, `PhaseDetailPanel.runs.test.tsx`, `PhaseDetailPanel.test.tsx`, `PhasePanel.test.tsx`), and `epic_phases.tdd_allow` for this phase holds the same four. Every other churn entry is `changed`, which never fails the check.

Result: D-14 answered `rerun-check`; the check re-ran at `43bfcd56` and the verdict is `pass`. An earlier attempt was refused for machine load (42.9 against a limit of 24.0) and started nothing.

### Landing

PR #1034 merged into `main` on 2026-12-20 as `329dd965`; `[LAND]` is ticked, 7/7. Final commits on the run branch, newest first: `43bfcd56` (header action pills, review finding R1-1), `b8776efd`, `16a11cd6`, `fbc57ad8`. Review round 2 passed, verify passed.

The PR's `build` check was red at merge: `internal/phasegate` fails `TestConsumersMatchTheCode` (on `internal/phasediag/phasediag.go:Diagnose`), `TestGatedConsumersFeedTheClosureInputs` and `TestGatedConsumersFeedDispatched`. This phase changed only `tools/swarmery/web`; the same workflow was already failing on `main` for the two commits before this merge and fails on the one after it.
