# Phase 8 — Mockup in the repo, card primitive and a comparable mock phase
Status: Pending
**Covers:** SC-9
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 7 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup

## In plain words

Минулого разу агенти не бачили макета: він лежав тільки на claude.ai, тому кожна вкладка вийшла «за змістом», але не за виглядом. Ця фаза кладе макет у сам план (теку `mockup/` з HTML і скріншотами), додає один спільний компонент картки, з якого складаються всі блоки макета, і готує в режимі демо фазу з тими самими даними, що в макеті. Тоді наступні фази можуть зробити скріншот своєї вкладки і покласти його поруч зі скріншотом макета.

## Goal

Give phases 9–14 a design source they can open, one card component that matches the mockup, and a mock phase whose screenshots are comparable to `mockup/tab-*.png`.

## Out of scope

- No visible change to the real phase page yet (phase 9 onward).
- No new runtime dependency: the screenshot script uses the Playwright already in the dev environment.

## Files to Create / Files to Modify

- `specs/001-phase-page-redesign/mockup/` — already committed with this plan revision (HTML, runtime.js, PNGs); this phase only reads it.
- Create `tools/swarmery/web/src/pages/plans/PhaseSection.tsx` + `PhaseSection.test.tsx` — `<PhaseSection title right? tone?="default|amber" label?>`: `rounded-xl border border-line bg-surface px-[22px] py-5 flex flex-col gap-3`; header row `flex justify-between items-baseline`, `h2` 16px semibold ink; `right` slot (link/button/mono note); `tone="amber"` = `bg-[#1f1a12] border-[#5a4421]` with the mono uppercase amber label (the mockup's «Варто перевірити»). Also export `SectionLabel` (mono 11px, tracking 0.14em, uppercase, ink-2) and `MonoNote` (mono 12px ink-dim).
- Modify `tools/swarmery/web/src/mock/data.ts` — a plan fixture "Plans in specs" with phase 13 «Перенесення планів у specs/» carrying the mockup's data: 3 runs (#1 tests-first sonnet 6 min $0.40 58k, #2 implement opus 9 min $0.90 121k continued, #3 implement opus 25 min live turn 37), 9 criteria (7 auto, 1 manual, 1 land; 2 auto red tests), a prior forecast (XL, >4h, 6 areas, 7 files, 3 risks, confidence 0.5), one workaround hit (skip, turn 37), deps #11 ✓ #12 ✓ → #14; and a mock for `GET /api/epics/{taskId}/phases/{phaseId}/state` (today the mock answers 502, so the pipeline never renders in mock mode) and for `…/files`.
- Create `tools/swarmery/web/scripts/phase-page-shots.mjs` — starts nothing itself; expects `VITE_MOCK=1 npx vite --port 5173` running, opens the fixture phase per tab at 1440×900 dark theme, writes `tools/swarmery/web/.shots/phase-<tab>.png` (gitignored) and prints the path of the matching `mockup/tab-<tab>.png`. `--tab <id>` limits it to one tab.
- Modify `tools/swarmery/web/.gitignore` — `.shots/`.

## Implementation Details

The mockup tab ids are `overview, crit, runs, forecast, doc`; the app ids are `overview, criteria, runs, forecast, doc` — the script maps `criteria → crit` when it names the mockup file. PhaseSection is presentational only. The fixture uses the mockup's Ukrainian strings verbatim as data (phase name, criteria text, risks) so the side-by-side screenshots read the same.

Design source: `specs/001-phase-page-redesign/mockup/` (see its README). The mockup's inline styles are the spec for sizes, gaps and colours; the colour map is in the agent prompt below.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) so every earlier phase of this plan is in.
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-9), this doc, and specs/001-phase-page-redesign/mockup/README.md.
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

Phase 7.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/plans/PhaseSection.test.tsx` fails on it
- [ ] `npm test -- src/pages/plans/PhaseSection.test.tsx` passes: renders the title as an `h2`, the `right` slot, and the amber tone classes
- [ ] With `VITE_MOCK=1 npx vite --port 5173` running, `node scripts/phase-page-shots.mjs` writes five PNGs under `.shots/` and the Overview one shows the pipeline (the mock state endpoint no longer fails)
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: new files plus `mock/data.ts`; the real page is untouched.
- The mock fixture drifts from the API types: it is typed against `api/types.ts`, so `npm run build` catches it.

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
