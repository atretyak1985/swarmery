# Phase 14 — Document tab: contents card, article card, criteria as a link
Status: Done
**Covers:** SC-15
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 9 · **Estimate:** S
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup

## In plain words

Вкладка «Документ» майже як треба, але без рамок, без назви файлу і часу зміни в змісті, а розділ критеріїв показує сирі «[x]» замість посилання на вкладку «Критерії». Ця фаза доводить її до макета.

## Goal

Make `PhaseDocTab.tsx` match `mockup/tab-doc.png`.

## Out of scope

- The editor itself is unchanged.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/plans/PhaseDocTab.tsx` — `nav` card (`flex-[1_1_220px]`, surface, rounded-xl) «Зміст» with one link per section and a note at right (e.g. criteria «0/9», prompt «64 рядки»), and at the bottom the file name and «змінено X тому» mono ink-faint; `article` card (`flex-[3_1_560px]`): top row meta «Covers: … · Depends on: …» mono + «редагувати» button; `h2` 18px per section; the acceptance-criteria section rendered as one button «N критеріїв, D виконано · відкрити вкладку →» (no raw `[x]` list); the prompt as `<details>` with summary «показати промпт · N рядків»; an empty Completion Report as a dashed box with the mockup sentence.
- Modify `PhaseDocTab.test.tsx`, locales.

## Implementation Details

Section split stays in the existing helper; only the criteria section and the cards are new.

Design source: `specs/001-phase-page-redesign/mockup/` (see its README). The mockup's inline styles are the spec for sizes, gaps and colours; the colour map is in the agent prompt below.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so every earlier phase of this plan is in.
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-15), this doc, and specs/001-phase-page-redesign/mockup/README.md.
DESIGN SOURCE: specs/001-phase-page-redesign/mockup/ — open phase-page.html?tab=doc (file://, no network) and read tab-doc.png. Match block order, headings, card shape, typography and colours exactly; take numbers from the real phase. Colour map: #0e0f12 bg · #131519 surface · #1a1c22 surface2 · #23262e line · #30343d line-strong · #ece7df ink · #c9cdd4 ink-2 · #8b8f99 ink-dim · #5c616b ink-faint · #e8a13a brand · #58c08a green · #e5675f red · #6fa8dc blue. Card = PhaseSection (phase 8). Before you finish, run `node tools/swarmery/web/scripts/phase-page-shots.mjs --tab doc` and put the app screenshot next to mockup/tab-doc.png; list every visible difference you did not fix in the Completion Report.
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

- [x] First commit holds only test files, and `npm test -- src/pages/plans/PhaseDocTab.test.tsx` fails on it
- [x] `npm test -- src/pages/plans/PhaseDocTab.test.tsx` passes: the contents card names the doc file and its age, the criteria section is one button that opens the Criteria tab, no `[x]` text is rendered, the prompt summary carries its line count
- [x] `node scripts/phase-page-shots.mjs --tab doc` matches `mockup/tab-doc.png`; remaining differences listed in the Completion Report
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: `PhaseDocTab.tsx` only.

## Notes

Mockup: `mockup/phase-page.html?tab=doc` and `mockup/tab-doc.png`. Added 2026-12-19 after the operator found the shipped page did not match the mockup (blocks, grouping, tabs).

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

Shipped in PR #1046 (merged as `6605845`, branch `swarm/phase-118558`). The doc stayed unticked on main; the boxes were ticked on 2026-12-20 from the evidence below, during the plan close-out.

What shipped: `PhaseDocTab.tsx` as a «Зміст» nav card (one link per section with its note, file name and age at the bottom) and an article card (Covers / Depends on row, «редагувати», 18px `h2` per section, acceptance criteria as one counted button that opens the Criteria tab, the prompt as `<details>` «показати промпт · N рядків», an empty Completion Report as a dashed box).

Commits: `4eeda71b` test-only first commit (TDD), `b984b339` the cards.

Fixed later, in the design gate (phase 15, commit `c76cd7e`): the section markers matched exact case, so a doc headed «Acceptance criteria» (older docs, the mock fixture) still rendered the raw `[x]` list. They now match case-blind; a test covers it.

Verification (2026-12-20): `npm test -- src/pages/plans/PhaseDocTab.test.tsx` 9/9; full `npm test` 2809/2809, `npm run build`, `npm run i18n:check`, `npx biome lint src` clean. Screenshot: `mockup/compare/doc.png`.

Remaining differences: listed in `mockup/compare/README.md` («Document»).

Blocked calls: none. Decisions not in the doc: none beyond the PR.
