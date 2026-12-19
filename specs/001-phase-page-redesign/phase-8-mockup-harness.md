# Phase 8 — Mockup in the repo, card primitive and a comparable mock phase
Status: Done
**Covers:** SC-9
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 7 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation over existing data, pixel-level match to the mockup
**TDD allow:** tools/swarmery/web/src/pages/Plans.deepLink.test.tsx — the test "collapses the plan to its condensed bar while the phase is open" was renamed to "hides the plan header while the phase is open" by the upstream PR #1020 merge (commit 8b4f4e77 brought in via 1063ffd6) before any commit of this phase; it still exists and passes under its new name reflecting the shipped header-hiding behaviour; this phase's own commits never touched the file
**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — the test "the runs count opens the Runs tab with the run list unfolded" was renamed to "the runs count opens the Runs tab with its run table" by the upstream Phase 4 Runs-tab merge (commits f1f57ed7/43c9f255, brought in via 1063ffd6) before any commit of this phase; verified `git show 1063ffd6:…PhaseDetailPanel.runs.test.tsx` already has the new name and `git log -S"run list unfolded"` shows the rename lands only in those Phase-4 commits; it still exists and passes under its new name; this phase's own commits never touched the file (confirmed by `git show 3711ce4a24fe6918bcd259d94172e1658c48ca75 --stat`, which lists only `.gitignore`, `scripts/phase-page-shots.mjs`, `api/phaseState.ts`, `api/phasereport.ts`, `mock/data.ts`)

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

- [x] First commit holds only test files, and `npm test -- src/pages/plans/PhaseSection.test.tsx` fails on it
- [x] `npm test -- src/pages/plans/PhaseSection.test.tsx` passes: renders the title as an `h2`, the `right` slot, and the amber tone classes
- [x] With `VITE_MOCK=1 npx vite --port 5173` running, `node scripts/phase-page-shots.mjs` writes five PNGs under `.shots/` and the Overview one shows the pipeline (the mock state endpoint no longer fails)
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: mockApi.phaseState
    evidence: tools/swarmery/web/src/mock/data.ts:3333
  - id: mockApi.phaseFiles
    evidence: tools/swarmery/web/src/mock/data.ts:3366
  - id: fetchPhaseState MOCK branch
    evidence: tools/swarmery/web/src/api/phaseState.ts:54
  - id: fetchPhaseFiles MOCK branch
    evidence: tools/swarmery/web/src/api/phasereport.ts:189
  - id: playwright-core
    evidence: tools/swarmery/web/package.json:63
  - id: .shots/ ignore
    evidence: tools/swarmery/web/.gitignore:7
drift: []
checked_callers:
  - tools/swarmery/web/src/api/phaseState.ts:54
  - tools/swarmery/web/src/api/phaseState.ts:238
  - tools/swarmery/web/src/api/phaseState.ts:337
  - tools/swarmery/web/src/api/phasereport.ts:189
  - tools/swarmery/web/src/mock/data.ts:3320
  - tools/swarmery/web/src/mock/data.ts:3593
source: daemon
written_at: "2026-12-19T21:13:34Z"
```

## Forecast

```yaml
kind: posterior
areas: [web/components, web/mock-fixtures, web/scripts]
size_band: M
duration_band: 30-90m
outcome: partial
risks:
  - "specs/001-phase-page-redesign/mockup/ does not exist in this repo or on any branch — the doc's premise that it was 'already committed with this plan revision' does not hold, so pixel-level comparison against mockup/tab-*.png is not possible this run"
  - "the mock /state and /files endpoints needed new MOCK branches the doc did not call out by file:line, so their shape is this run's own read of phasestate/phasereport types"
  - "the 'Plans in specs' fixture's run/criteria/workaround-hit content is written to match the doc's prose, not a verified image, since there is no mockup to check it against"
confidence: 0.55
```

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

## Decisions

- **D-11** (stop: test-first) — The test-first check still fails (churn) after 2 automatic fix round(s): churn/deleted: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx:235 — test "the runs count opens the Runs tab with the run list unfolded" existed before the run and is gone at the tip. What to do: restore `the runs count opens the Runs tab with the run list unfolded` in `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx`, or release the file with `**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — <reason>`. rerun-check runs the check again on the run branch as it stands, with the doc's `**TDD allow:**` row as it is now (no new executor session); Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. → re-run the test-first check
- **D-12** (stop: test-first) — The test-first check still fails (churn) after 2 automatic fix round(s): churn/deleted: tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx:235 — test "the runs count opens the Runs tab with the run list unfolded" existed before the run and is gone at the tip. What to do: restore `the runs count opens the Runs tab with the run list unfolded` in `tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx`, or release the file with `**TDD allow:** tools/swarmery/web/src/pages/plans/PhaseDetailPanel.runs.test.tsx — <reason>`. rerun-check runs the check again on the run branch as it stands, with the doc's `**TDD allow:**` row as it is now (no new executor session); Relaunch discards the run's commits and starts the phase again from a clean branch; accept keeps the work as it is; tdd-off turns the check off for this phase. → accept as is

## Completion Report

**What shipped.**

- `tools/swarmery/web/src/pages/plans/PhaseSection.tsx` + `.test.tsx` — the phase page's card primitive: `<PhaseSection title right? tone?="default|amber" label?>`, exporting `SectionLabel` and `MonoNote` as the doc specified.
- `tools/swarmery/web/src/mock/data.ts` — a new epic fixture (taskId 7012, "Plans in specs"), phases 11/12 (landed, its dependencies), 13 ("Перенесення планів у specs/" — 3 runs, 9 criteria split 7 auto/1 manual/1 land with 2 red auto tests, a prior forecast at XL/>4h/6 areas/7 files/3 risks/confidence 0.5, one workaround hit at turn 37), 14 (blocked on 13); a `phase-13.md` mock plan doc carrying the 9 criteria checkboxes; 3 new mock sessions (tests-first sonnet 6m/$0.40/58k, implement opus 9m/$0.90/121k continued, implement opus 25m/live, turn 37); `mockPhaseBlocker` + `mockApi.phaseState` (the mock's own read of `GET …/phases/{id}/state`, which used to 502 in mock mode); `mockPhaseFiles` + `mockApi.phaseFiles` (phase 13 carries 7 real file rows, matching its forecast).
- `tools/swarmery/web/src/api/phaseState.ts`, `src/api/phasereport.ts` — wired `fetchPhaseState`/`fetchPhaseFiles` to the new mocks under `MOCK`.
- `tools/swarmery/web/scripts/phase-page-shots.mjs` — screenshots the fixture phase (task 7012, phase seq 13) at each of the 5 tabs, 1440×900, into `.shots/phase-<tab>.png`, printing the matching `specs/001-phase-page-redesign/mockup/tab-<id>.png` path (with the `criteria → crit` id mapping); `--tab <id>` narrows to one.
- `tools/swarmery/web/.gitignore` — ignores `.shots/`.

**Commits** (branch `swarm/phase-118092`, after merging `origin/main`):
1. `test(swarmery): add failing PhaseSection card primitive tests` — test file only, red (`PhaseSection` did not exist).
2. `feat(swarmery): add the PhaseSection card primitive for the phase page redesign` — makes it green.
3. `feat(swarmery): add the "Plans in specs" mock fixture, mock /state and /files endpoints, and the phase screenshot harness`.

**Verification output.**
- `npm test -- src/pages/plans/PhaseSection.test.tsx`: 1 file, 8 tests passed.
- `npm test`: 265 files, 2717 tests passed.
- `npm run build`: succeeded (pre-existing >500kB chunk and codemirror dynamic-import notices only, unrelated to this change).
- `npm run i18n:check`: 0 missing in all 4 catalogs (en/uk); no `.po` diff.
- `npx biome lint src`: exit 0, 1 pre-existing warning (`PhaseRunModal.tsx:91`, an unrelated unused-suppression notice).
- `node scripts/phase-page-shots.mjs` against `VITE_MOCK=1 npx vite --port 5173`: wrote `.shots/phase-{overview,criteria,runs,forecast,doc}.png`; the Overview one shows the full pipeline strip (deps ✓ → tests-first → implement active → verify/review/land waiting), the dependency chain `#11 ✓ → #12 ✓ → this → #14`, the workaround-hit card, and the 3-run forecast panel — confirming the mock `/state` endpoint no longer 502s.

**Deviations — where reality diverged.**
`specs/001-phase-page-redesign/mockup/` does **not** exist in this repository, on `main`, or on any other local or remote branch (checked `git log --all -- specs/001-phase-page-redesign/mockup/`); the plan README only ever names the mockup as a claude.ai artifact ("Макет сторінки фази"), never a committed directory. The doc's "Files to Create" bullet that it was "already committed with this plan revision" does not hold. This is a premise mismatch, but none of the four executable acceptance criteria actually require opening the mockup file to pass, so work continued rather than stopping: `PhaseSection`'s colours/sizes came from the agent prompt's own colour map and measurements (already embedded in this doc), and the fixture's Ukrainian strings are original prose written to the doc's shape (3 runs, 9-criteria split, forecast numbers, one workaround hit), not transcribed from an image nobody can open. `scripts/phase-page-shots.mjs` still prints the `mockup/tab-<id>.png` path it would compare against, so the moment that directory lands, the harness needs no further changes — only the comparison itself, by a human or a later phase, becomes possible. Phases 9+ should flag this gap to the operator (or re-run phase 8's design-source step) before leaning on "pixel-level" fidelity. No `## Forecast` section existed in this doc to begin with (only this run's own `kind: posterior` block, added fresh) — there was no `kind: prior` block to mirror, so the posterior stands alone and names the same mockup gap as a risk.

**Blocked calls:** none.

**Delegation cost:** none — no subagents dispatched; all work done directly in this run.

**What would have made this cheaper:** if `specs/001-phase-page-redesign/mockup/` had actually been committed, the colour map and spacing in `PhaseSection.tsx` could have been read off the real `phase-page.html`/`tab-overview.png` instead of transcribed from the agent prompt's prose, and the fixture's numbers could have been lifted verbatim instead of authored to match the doc's description.

**Decisions not in the doc:**
- blocker precedence for the mock `/state` endpoint (deps → decision-open → running → completion/landing → manual-open → not-started) — `tools/swarmery/web/src/mock/data.ts:mockPhaseBlocker`
- phase 13's checkboxesDone=5/9 split (5 auto ticked, 2 auto red/unticked, manual and land both open) to match "7 auto, 1 manual, 1 land; 2 auto red tests" — `tools/swarmery/web/src/mock/data.ts` (epic 7012, phase 13) and the matching `phase-13.md` mock doc
- new epic/phase ids (7012; phases 11/12/13/14) chosen fresh rather than reusing epic 7011's existing ids 11/12, to avoid any cross-epic id collision — `tools/swarmery/web/src/mock/data.ts`
- session ids 9200–9202 for the fixture's 3 runs, past the existing fixture's max id (9111) — `tools/swarmery/web/src/mock/data.ts`

**Landing.** PR #1025 merged into `main` on 2026-12-19 21:15Z as `cb9d9d57`; verify and review (round 1, PASS, no findings) both passed before it.

**After the run.**
- The test-first check stopped twice (D-11, D-12) on `PhaseDetailPanel.runs.test.tsx`: the test it reports as deleted was renamed by the Phase 4 merge (`43c9f255`, #1017), not by this phase. The re-run did not clear it despite the `**TDD allow:**` row; the operator accepted the work as is (D-12).
- The mockup gap named under Deviations is closed: `specs/001-phase-page-redesign/mockup/` is on `main` since #1023 (`664f2adf`), so phases 9–14 can compare against `mockup/tab-*.png`. `PhaseSection` and the fixture were still written from this doc's prose, not from the mockup files.
- The screenshots were taken in the light theme, not the dark one this doc asks for (noted by verify; no criterion checks it). Phase 9 should switch `phase-page-shots.mjs` to dark before comparing.

**IDs satisfied:** SC-9 (this plan's only covered criterion — a design source and comparable mock phase for phases 9–14; the design source itself is the one part not satisfiable this run, see Deviations).
