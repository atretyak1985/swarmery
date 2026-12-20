# Phase 11 — Criteria tab as one card with legend, counted filters and evidence rows
Status: Done
**Covers:** SC-12
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 9 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup

## In plain words

Вкладка «Критерії» вже групує критерії, але виглядає не так, як у макеті: немає рамки й заголовка зі станом, немає легенди кольорів, фільтри без лічильників, а в групах немає підказки, хто перевіряє. Ця фаза доводить вкладку до макета без зміни того, як ставиться галочка.

## Goal

Make `PhaseCriteriaTab.tsx` look exactly like `mockup/tab-crit.png`.

## Out of scope

- Ticking, lint, restore and land actions keep their behaviour.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx` — everything inside one `PhaseSection` «Критерії приймання» with right note «D з N · <verifier status>» («верифікатор ще не запускався» / «перевірено HH:MM»); segmented bar 8px, one segment per criterion, gap 4px; legend row (■ blue «тест написано, ще червоний», ■ grey «не почато», ■ green «перевірено»); filter chips with counts on every chip («усі 9», «автоматичні 7», «ручні 1», «злиття 1»), selected = `bg-line-strong border-ink-dim`; each group: header row (mono uppercase name, count `d/t`, hint ink-dim right), then rows: checkbox 18px (blue border when red test), text 14px ink, command on its own line mono 12px in a `bg-surface2` chip, evidence 12px ink-dim, tag at the right (`авто` grey, `ручний` brand, `злиття` blue).
- Modify `PhaseCriteriaTab.test.tsx`, locales.

## Implementation Details

Reuse `criteriaModel.ts` from phase 3 for split/evidence; only the layout changes.

Design source: `specs/001-phase-page-redesign/mockup/` (see its README). The mockup's inline styles are the spec for sizes, gaps and colours; the colour map is in the agent prompt below.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so every earlier phase of this plan is in.
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-12), this doc, and specs/001-phase-page-redesign/mockup/README.md.
DESIGN SOURCE: specs/001-phase-page-redesign/mockup/ — open phase-page.html?tab=crit (file://, no network) and read tab-crit.png. Match block order, headings, card shape, typography and colours exactly; take numbers from the real phase. Colour map: #0e0f12 bg · #131519 surface · #1a1c22 surface2 · #23262e line · #30343d line-strong · #ece7df ink · #c9cdd4 ink-2 · #8b8f99 ink-dim · #5c616b ink-faint · #e8a13a brand · #58c08a green · #e5675f red · #6fa8dc blue. Card = PhaseSection (phase 8). Before you finish, run `node tools/swarmery/web/scripts/phase-page-shots.mjs --tab crit` and put the app screenshot next to mockup/tab-crit.png; list every visible difference you did not fix in the Completion Report.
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

- [x] First commit holds only test files, and `npm test -- src/pages/plans/PhaseCriteriaTab.test.tsx` fails on it
- [x] `npm test -- src/pages/plans/PhaseCriteriaTab.test.tsx` passes: heading «Критерії приймання» with the status note, the legend, every filter chip carries its count, each group header carries count and hint
- [x] Existing tick cases in `PhaseDetailPanel.test.tsx` pass unchanged
- [x] `node scripts/phase-page-shots.mjs --tab criteria` matches `mockup/tab-crit.png`; remaining differences listed in the Completion Report
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseCriteriaTab.tsx` only.

## Notes

Mockup: `mockup/phase-page.html?tab=crit` and `mockup/tab-crit.png`. Added 2026-12-19 after the operator found the shipped page did not match the mockup (blocks, grouping, tabs).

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

- **D-17** (stop: criterion-impossible) — PhaseCriteriaTab.tsx and its test suite already fully implement this phase's goal on main (merged PRs #1047 and #1052, both titled this phase's exact title); npm test for PhaseCriteriaTab.test.tsx and PhaseDetailPanel.test.tsx both pass as-is, so a TDD first-commit-must-fail cannot be produced without reverting already-merged work. → close-as-already-shipped
- **D-18** (stop: test-first) — The test-first check failed (tests-only): the run made no commits, so there is no first commit holding only tests. No further commit can change this. What to do: commit the phase's tests first, on their own, so they fail; then the code in later commits until they pass. Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. The phase ran below strict: raise-quality raises it to strict and relaunches it from a clean branch (the run's commits are discarded). → accept as is — The work shipped to main via PRs #1047 and #1052; the operator confirmed the plan is done (2026-12-20).

## Completion Report

Shipped in PR #1047 and its follow-up PR #1052 (merged as `b72edaf`, branch `swarm/phase-118555`). The doc stayed unticked on main apart from [LAND]; the boxes were ticked on 2026-12-20 from the evidence below, during the plan close-out.

What shipped: `PhaseCriteriaTab.tsx` as one `PhaseSection` «Критерії приймання» with the «D з N · <verifier status>» note, an 8px bar with one segment per criterion, the three-colour legend, counted filter chips, group headers with count and hint, rows with an 18px checkbox, command chip, evidence and an `авто` / `ручний` / `злиття` tag. PR #1052 adds that a failed or inconclusive verdict shows as its own status, not as «verified».

Commits: `bd7c473f` test-only first commit (TDD), `e8079a79` the card, `f5f285f5` and `1798704d` restore the original «three headings» spec, `1374e6b5` the verdict-status fix, `b6b05fe7` merge of main.

Verification (2026-12-20): the tick cases in `PhaseDetailPanel.test.tsx` pass unchanged; full `npm test` 2809/2809, `npm run build`, `npm run i18n:check`, `npx biome lint src` all clean. Screenshot: `mockup/compare/criteria.png`.

Remaining differences: listed in `mockup/compare/README.md` («Criteria»).

Blocked calls: none. Decisions not in the doc: none beyond the PRs.
