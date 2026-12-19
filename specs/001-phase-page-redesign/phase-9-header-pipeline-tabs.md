# Phase 9 — Header, pipeline card and tabs as in the mockup
Status: Pending
**Covers:** SC-10
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 8 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup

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

- [ ] First commit holds only test files, and `npm test -- src/pages/plans/PhasePanel.test.tsx` fails on it
- [ ] `npm test -- src/pages/plans/PhasePanel.test.tsx` passes: the title is an `h1`, the actions render before the tablist in DOM order, and no `NumbersStrip` is in the header
- [ ] `npm test -- src/pages/plans/PhasePipeline.test.tsx` passes: the pipeline renders with the heading «Конвеєр фази» (uk) and the spent/runs/forecast note, and six skeleton steps while state is null
- [ ] `npm test -- src/pages/plans/PhaseDetailPanel.test.tsx` passes: no model picker is in the page body; the run dialog contains the model and effort pickers
- [ ] `node scripts/phase-page-shots.mjs --tab overview` output above the tab body matches `mockup/tab-overview.png` (header, pipeline card, tab bar); remaining differences listed in the Completion Report
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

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

## Completion Report
