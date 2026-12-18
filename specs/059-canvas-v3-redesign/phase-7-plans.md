# Phase 7 — Plans: tabs, phase drawer, phase card, forecast-vs-actual story

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/canvas-v3-plans` (from `main` after phase 2 merged) · **Depends on:** 2 · **Estimate:** L (6–10 h)
**Artboards:** 1c (forecast vs actual as a story), 1d (phase card), 2d (phase drawer over the plan list)

## Objective

`/p/:slug/plans` becomes the Plans place with tabs **New plan · Plans · Board · Playbooks** (absorbing
`/planning`, `/board`, `/playbooks`). Inside Plans, a phase opens in the phase-2 `Drawer` over the phase list
(tabs **Story · Criteria · Runs · Report · Edit**, ↑/↓ next phase) instead of the inline detail panel; the
selected phase's state reads as one 1d card (one sentence, one primary action, details folded); and
"Forecast vs actual" is told as 1c's story — *expected → happened → why → what follows* — with the numeric
vector and weights behind "▸ show the score breakdown". `pages/Plans.tsx` (3565 lines) must **shrink**:
this phase extracts into `pages/plans/*`, it never grows the file.

## Design

Paths relative to `tools/swarmery/web/src/`. **Files: 12** (budget 12 — at the limit).

| # | File | New/Mod |
|---|---|---|
| 1 | `pages/plans/PlansPlace.tsx` | new |
| 2 | `pages/plans/ForecastVsActual.tsx` | new (moved code) |
| 3 | `pages/plans/forecastStory.ts` | new |
| 4 | `pages/plans/forecastStory.test.ts` | new |
| 5 | `pages/plans/ForecastStory.tsx` | new |
| 6 | `pages/plans/PhaseCard.tsx` | new |
| 7 | `pages/plans/PhaseDrawer.tsx` | new |
| 8 | `pages/plans/PhaseDrawer.test.tsx` | new |
| 9 | `pages/Plans.tsx` | mod (shrinks) |
| 10 | `main.tsx` | mod |
| 11 | `lib/glossary.ts` | mod (UI_TERMS if absent) |
| 12 | `lib/offPlan.ts` | new (byte-identical to phase 4's) |

- **Move, verbatim first, then adapt** (`pages/Plans.tsx` line numbers on `main` today): `surpriseLabel` 327,
  `surpriseCls` 332, `SurpriseChip` 343, `ForecastVsActual` 408-536, `ForecastColumn` 2578, `ForecastSection`
  2625-2650 → `pages/plans/ForecastVsActual.tsx` (exported); Plans.tsx imports them. `surpriseCls` switches to
  `offPlanBand` from `lib/offPlan.ts` (same 0.3 / 0.6 bands) and `SurpriseChip`'s label reads
  "off-plan 0.41 · <band>" instead of "surprise 0.41 · …".
- `lib/offPlan.ts` — create **byte-identical** to phase 4's copy (identical add/add merges cleanly):
  ```ts
  /** Surprise index → the UI's words (Canvas v3: "off-plan"). Bands mirror surpriseCls in Plans. */
  export type OffPlanBand = 'on plan' | 'off plan' | 'far off plan';
  export const OFF_PLAN_AT = 0.3;
  export const FAR_OFF_PLAN_AT = 0.6;
  export function offPlanBand(index: number): OffPlanBand {
    if (index >= FAR_OFF_PLAN_AT) return 'far off plan';
    if (index >= OFF_PLAN_AT) return 'off plan';
    return 'on plan';
  }
  ```
- `pages/plans/forecastStory.ts` — pure, from `EpicPhase` (`forecasts`, `surprise: PhaseSurprise|null`,
  `runOutcome`, `runError`, `completionReport`, `checkboxesDone/Total`, `runCheckboxesBefore`; types at
  `api/types.ts` ~3417-3640):
  ```ts
  export interface ForecastStory { band: OffPlanBand; headline: string; expected: string; happened: string;
    why: string | null; next: string; }
  export function forecastStory(p: EpicPhase): ForecastStory | null; // null when surprise === null
  ```
  headline from bands, e.g. "Planned as a large phase, it ended in 30 seconds doing nothing." (size L→XS, outcome
  noop); expected = prior/posterior size + duration + outcome + confidence in words ("The planner was 55 % sure —
  after reading the code it added four more areas (…)" from `surprise.revision.areasAdded`); happened = actual
  duration, "no code touched" when `actualAreas` is `[]`, "the diff was not measured" when `null`, criteria ticked;
  why = first sentence of the Completion Report's "Where reality diverged" paragraph or `runError`, else null;
  next = "No lesson was proposed: the report has no Where reality diverged paragraph." when that paragraph is
  missing. Vocabulary from `UI_TERMS` (prior → "planner's guess", posterior → "after reading the code").
- `pages/plans/ForecastStory.tsx` — 1c "Стало" layout: band chip (▲ far off plan) + "off-plan 0.41 · nothing gates
  on this", headline, four labelled rows (expected / happened / why / what follows), then two `<details>`:
  "▸ show the score breakdown" (renders the moved `ForecastVsActual`) and "▸ planner's guess vs after reading
  the code" (renders `ForecastSection`).
- `pages/plans/PhaseCard.tsx` — 1d: mono header "Phase 3 · 6/8 · opus" + band chip, title, one-sentence state
  (from `forecastStory().headline` or run state), one primary action (the existing Retry / cancel handlers passed
  in as props), secondaries, meta line "ran 30 s · 0 of 8 criteria (0 before) · edited 36 s ago", folded
  "▸ forecast vs actual" and "▸ agent's full report". Shown at the top of the drawer's Story tab.
- `pages/plans/PhaseDrawer.tsx` — `PhaseDrawer({ epic, phase, tab, onTab, onPrev, onNext, onClose, children })`:
  phase-2 `Drawer` (width 640) with subtitle "Phase 3 of 4 · 6/8 criteria · opus", phase-2 `Tabs` over
  `'story'|'criteria'|'runs'|'report'|'edit'`, ↑/↓ via `onPrev/onNext`. The body is rendered by Plans.tsx's
  existing `PhaseDetailPanel` (`Plans.tsx:2833`), whose `PhaseDetailTab` type (`Plans.tsx:914`, today
  `'phase'|'summary'|'forecast'|'edit'`) becomes `'story'|'criteria'|'runs'|'report'|'edit'`: story = PhaseCard +
  ForecastStory; criteria = the checks list (was 'phase'); runs = run state, run events, diagnosis; report =
  `PhaseSummary` (was 'summary'); edit unchanged. `PHASE_TABS` (`Plans.tsx:3079`) follows.
- `pages/Plans.tsx` — opening a phase sets `detailTarget` as today but renders `PhaseDrawer` over the list
  instead of replacing it; deep link `?phase=<seq>` opens the drawer (consumed like `?task=`, `Plans.tsx:1010-1049`).
  Plan-level detail (plan/spec/summary/revisions/edit) stays inline. Target: `wc -l` ≤ 3300.
- `pages/plans/PlansPlace.tsx` — `useTabParam('tab', ['new','plans','board','playbooks'], 'plans')` + `Tabs`;
  bodies `<PlanningMode />`, `<Plans />`, `<Board />`, `<Playbooks />` (all lazy, as in `main.tsx`).
- `main.tsx` — `/p/:slug/plans` → `ws(<PlansPlace />)`; `planning` → `<Navigate to="../plans?tab=new" replace />`,
  `board` → `../plans?tab=board`, `playbooks` → `../plans?tab=playbooks`. **Preserve query strings** on the
  planning redirect (PlanningMode consumes `?idea=`): use a tiny inline element in main.tsx that reads
  `useLocation().search` and appends it. nav.ts needs no change (Plans href is already `/p/:slug/plans`).
- `lib/glossary.ts` — append the `UI_TERMS` block from phase-3's Design section byte-for-byte if absent (never a
  `term:` key; drift test `internal/docsfs/glossary_drift_test.go`).

## Agent prompt

```
Repo: /Volumes/Work/swarmery. Create an isolated worktree on branch feat/canvas-v3-plans off main (phase 2 must be
merged: src/components/{Drawer,Tabs}.tsx exist — if not, STOP and report). WT = the worktree root.
Web app: WT/tools/swarmery/web.
Read first: WT/CLAUDE.md; src/pages/Plans.tsx lines 1-120, 320-540, 900-1100, 2500-2660, 2833-3140 (read the whole
file once before moving anything); the three existing tests src/pages/Plans.*.test.tsx; src/api/types.ts 3417-3720;
src/components/{Drawer,Tabs}.tsx; src/pages/PlanningMode.tsx (?idea= handling); src/main.tsx; src/lib/glossary.ts;
artboards 1c, 1d, 2d text in /Volumes/Work/swarmery/.design-verify/source/canvas-v3/unpacked/_template.html;
/Volumes/Work/swarmery/.design-verify/tokens/canvas-v3/tokens.md; this doc's Design section (the spec) and
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/09/27/canvas-v3-redesign/plan/phase-3-inbox.md
(the UI_TERMS block only).
Tasks:
1. lib/offPlan.ts verbatim; move surprise/forecast code into pages/plans/ForecastVsActual.tsx; existing Plans tests
   still pass (commit this move alone first).
2. forecastStory.ts + forecastStory.test.ts (noop-in-30s case, unmeasured diff, missing "Where reality diverged").
3. ForecastStory.tsx and PhaseCard.tsx; UI_TERMS if absent.
4. PhaseDrawer.tsx; retab PhaseDetailPanel to story/criteria/runs/report/edit; Plans renders the drawer over the
   list; ?phase=<seq> deep link. PhaseDrawer.test.tsx (Esc closes, ↑/↓ calls onPrev/onNext, tab switch).
5. PlansPlace.tsx + main.tsx routes/redirects (query string preserved on planning).
Do NOT: grow Plans.tsx; change api/*.ts or phase-run/lifecycle behaviour; remove any tab content (only re-home it);
run npx prettier; touch files outside the 12 listed — the phase is at its budget; stop and report instead.
Tests are dev-only: npm i --no-save vitest jsdom @testing-library/react @testing-library/dom @testing-library/user-event;
each test file starts with `// @vitest-environment jsdom`.
Verify (each a separate call; cwd WT/tools/swarmery/web unless noted):
  npm run lint
  npx tsc --noEmit
  npx vitest run src/pages/plans src/pages/Plans.phaseDocModel.test.tsx src/pages/Plans.phaseRunModel.test.tsx src/pages/Plans.sessionScope.test.tsx
  npm run build
  wc -l src/pages/Plans.tsx
  go test ./internal/docsfs        (cwd WT/tools/swarmery)
Pixel diff (evidence, not a gate): for id in 1c, 1d, 2d, if
/Volumes/Work/swarmery/.design-verify/source/canvas-v3/unpacked/artboard-<id>.html does not exist, copy _template.html in
that dir to it and add before </head> a <style> with (shown for 2d; substitute the id):
  .dv-turn{display:none;padding:0;border:0} .dv-turn:has([id="2d"]){display:block}
  .dv-turn:has([id="2d"]) > :not(.dv-opts){display:none} .dv-opt:not([id="2d"]){display:none}
  [id="2d"] > .dv-olabel{display:none}
Start `VITE_MOCK=1 npm run dev` in the background, pick a mock project slug and a plan with a scored phase, then run
screenshot-diff for each id against http://localhost:5173/p/<slug>/plans?task=<taskId>&phase=<seq>:
  node /Users/dev/.claude/plugins/cache/swarmery/design-pack/0.4.0/scripts/screenshot-diff.mjs --design /Volumes/Work/swarmery/.design-verify/source/canvas-v3/unpacked/artboard-2d.html --url "http://localhost:5173/p/<slug>/plans?task=<taskId>&phase=<seq>" --viewport 1440x900 --out /Volumes/Work/swarmery/.design-verify/report/canvas-v3-2d
(the same with 1c and 1d → report/canvas-v3-1c, report/canvas-v3-1d). Read report.json regions per the
design-verify skill; stop the dev server.
TICK CONTRACT: the moment a task's verification passes, edit THIS phase doc (the path your execution contract names)
and flip each satisfied `- [ ]` to `- [x]` — one edit per task, never batched. After reading the code and before your
first edit, add a `kind: posterior` yaml block beside the prior under ## Forecast.
Report: when the last box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output,
Plans.tsx line count before/after, diffPercent + side-by-side.png paths, deviations ("Where reality diverged" if the
posterior missed), and the three mandatory fields — Blocked calls, Delegation cost, What would have made this cheaper —
each written out even when empty, worded exactly as
/Users/dev/.claude/plugins/cache/swarmery/core/3.5.0/skills/workspace-plans/resources/plan-format.md specifies.
```

## Acceptance criteria

- [x] Surprise/forecast code lives in `pages/plans/ForecastVsActual.tsx`; `grep -n "function ForecastVsActual\|function SurpriseChip" src/pages/Plans.tsx` is empty; the three existing `Plans.*.test.tsx` suites pass
- [x] `lib/offPlan.ts` matches the Design block byte-for-byte; no `0.3`/`0.6` surprise literal remains in `pages/plans/`
- [x] `npx vitest run src/pages/plans/forecastStory.test.ts` passes (noop-in-30s headline, unmeasured diff wording, missing-paragraph "what follows")
- [x] Opening a phase shows `PhaseDrawer` over the still-visible phase list with tabs Story · Criteria · Runs · Report · Edit; `PhaseDrawer.test.tsx` passes (Esc, ↑/↓, tabs)
- [x] `?phase=<seq>` opens the drawer on load
- [x] Story tab shows `PhaseCard` + `ForecastStory` with the breakdown folded under "▸ show the score breakdown"
- [x] `/p/<slug>/plans` shows tabs New plan · Plans · Board · Playbooks; `/p/<slug>/planning?idea=x` → `plans?tab=new&idea=x`, `board` → `?tab=board`, `playbooks` → `?tab=playbooks`
- [x] `wc -l src/pages/Plans.tsx` ≤ 3300 (was 3565)
- [x] `npm run lint`, `npx tsc --noEmit`, `npm run build`, `go test ./internal/docsfs` green; diff within the 12 listed files
- [x] Pixel diffs vs 1c, 1d and 2d recorded (`diffPercent` + `side-by-side.png` path each)

## Forecast

```yaml
kind: prior
written_at: 2026-09-27T23:30:00Z
areas: [tools/swarmery/web/src/pages/Plans.tsx, tools/swarmery/web/src/pages/plans, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib]
files: [tools/swarmery/web/src/pages/Plans.tsx, tools/swarmery/web/src/pages/plans/*, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib/offPlan.ts, tools/swarmery/web/src/lib/glossary.ts]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["PhaseDetailPanel depends on many Plans.tsx-local helpers, so retabbing inside the file is the only in-budget route", "the ?task= deep-link reset effect races the new ?phase= link", "12-file budget leaves no slack"]
confidence: 0.5
```

## Completion Report

**What shipped**: commit `d2ffc32d` on `feat/canvas-v3-plans`, stacked on `feat/canvas-v3-learning`, as one commit. The prompt's "commit the move alone first" was not followed, because executors make no git writes.
- Part A: `lib/offPlan.ts` + `UI_TERMS` already present, so imported rather than recreated. Surprise/forecast code moved into `pages/plans/ForecastVsActual.tsx` (chip reads "off-plan 0.41 · <band>"). Added `forecastStoryModel.ts` + its test, `ForecastStory.tsx` (1c) and `PhaseCard.tsx` (1d).
- Part B: `pages/plans/PhaseDrawer.tsx` wraps the phase-2 `Drawer` (640) and `Tabs`. It shows the subtitle "Phase n of m · d/t criteria · model" and the tabs Story · Criteria d/t · Runs · Report · Edit; Edit is hidden on a done phase. ↑/↓ steps between phases.
- `PhaseDetailPanel` in Plans.tsx now has these tabs: story = PhaseCard + ForecastStory (plus ForecastSection when unscored); criteria = checks + doc; runs = status/run/model/verify/surprise/dependency chips, the session link, the applied-revision note, runError and Run/Retry/Cancel; report = PhaseSummary; edit = unchanged.
- The drawer opens over the still-visible PhaseList. Plan-level detail stays inline.
- `?task=<id>&phase=<seq>` opens the drawer on the Story tab.
- `pages/plans/PlansPlace.tsx` has the tabs New plan · Plans · Board · Playbooks (`useTabParam`, each body lazy). In `main.tsx`, `/p/:slug/plans` → PlansPlace. `planning`, `board` and `playbooks` go through `ProjectPlansRedirect`, which waits for scope like ProjectHealthRedirect and keeps the query.
- Plans.tsx: 3565 on base → 3284 after part A → **3259** now.

**Verification** (cwd web unless noted): `npm run lint` → "Checked 266 files … No fixes applied." · `npx tsc --noEmit` → exit 0 · `npx vitest run src/pages/plans src/pages/Plans.{phaseDocModel,phaseRunModel,sessionScope}.test.tsx src/lib` → 10 files, **105/105 passed** · `npm run build` → "✓ built" · `wc -l src/pages/Plans.tsx` → 3259 · `go test ./internal/docsfs` (cwd tools/swarmery) → ok.
- Plans.*.test.tsx: 31 tests were failing on base, fixed by the guard (s == null, plus absent forecasts/forecastLints read as []).
- Live (VITE_MOCK): `/p/swarmery/plans?task=7010&phase=2` → dialog open. The redirects land as follows: `planning?idea=x` → `plans?tab=new` (idea consumed by PlanningMode); `board` → `?tab=board`; `playbooks` → `?tab=playbooks`. The tabs show New plan · Plans · Board · Playbooks.

**Pixel diffs** (one pass, dark theme, artboard crop vs live element, `screenshot-diff.mjs` 0.4.0; evidence, not a gate). In all three, the mock phase ("Dispatcher", partial, 0.64) is different data from the design's bidding phase, so text regions dominate:
- 1c: 54.51% (sizeMismatch 590x497 vs 595x228). `/Volumes/Work/swarmery/.design-verify/report/canvas-v3-1c/side-by-side.png`
- 1d: 31.84% (sizeMismatch 602x352 vs 602x249). `/Volumes/Work/swarmery/.design-verify/report/canvas-v3-1d/side-by-side.png`
- 2d: 47.19% (sizeMismatch 561x561 miniature vs 640x900 full-height drawer). `/Volumes/Work/swarmery/.design-verify/report/canvas-v3-2d/side-by-side.png`. Structurally the same: subtitle, title, esc, tab row with the Criteria count, the Story state and expected/happened/next.
- Remaining differences: the design puts the actions in the drawer footer, while the build has PhaseCard's primary action in the Story body. The design's Story also shows no boxed card.

**Orchestrator re-verification + live :7777:**
- lint: 266 files clean. build ✓. vitest over plans, the Plans.* suites, learning, health, today, inbox, components and lib: 28 files, 222 tests passed.
- Cold visits, 0 errors on each:
  - `/p/swarmery/plans`: tabs New plan · Plans* · Board · Playbooks.
  - `?task=480&phase=10`: the drawer opens on Story over the list. PhaseCard shows "Planned as an extra-small phase, it ended in 32 seconds doing nothing." with Retry run, and the ForecastStory rows and folded details render.
  - `planning`, `board` and `playbooks` land on the right tab.
- Orchestrator fix in `main.tsx` (`ProjectPlansRedirect`): it now snapshots the first-render query with `useState`, because a later `search` has already lost `?idea=` to the scope rewrite.
- The textarea is NOT seeded on a cold `?idea=` visit. This is pre-existing: `/p/swarmery/planning?idea=x` on `feat/canvas-v3-today` also ends with an empty box after the URL churns through `?scope=`. The in-app Board → Plan hand-off (warm scope) was not browser-checked.
- Seen on real data: the "why" row renders raw markdown (`**R-nruhf2**`) from the Completion Report. This is a follow-up.

**Deviations / where reality diverged**
- Renamed `forecastStory.ts` → `forecastStoryModel.ts` (and its test) because of a case collision with `ForecastStory.tsx` on macOS (TS1149). The orchestrator approved it; the file count is unchanged.
- `Plans.sessionScope.test.tsx`: `backToPhases()` now clicks the drawer's `close` button, because the inline "all phases" back control only exists for plan detail now. This is an allowed stale-assertion edit.
- The deep-link effect in Plans.tsx now waits for a non-empty `epics`. On a cold visit, `projectId === null` makes `epics = []`, which consumed `?task=` before the plan list loaded. The ?task= links already on base had this bug, and it surfaced here.
- The `PHASE_TABS` list moved to `PhaseDrawer.tsx`, and Plans.tsx's `PhaseDetailTab` is now an alias of its `PhaseTab`.
- No `kind: posterior` Forecast block was written before part A's first edit. This was missed, and it was not backfilled.

**Blocked calls**: none (no tool call refused). The first live capture timed out because of the cold-visit deep-link bug above; I fixed it and captured again.
**Delegation cost**: | agent | wall-clock | cost |
|---|---|---|
| design-pack:design-implementer part A | ~8 min | not reported |
| design-pack:design-implementer part B (resumed once after the 50-turn cap) | ~10 min | not reported |
**What would have made this cheaper**: A mock epic whose scored phase uses the artboard's own data (bidding-mode phase, noop in 30 s) would make the 1c/1d/2d diffs measure layout instead of text differences.
