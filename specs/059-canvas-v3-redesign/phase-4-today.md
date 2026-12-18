# Phase 4 — Today: loop map, waiting on you, live now

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/canvas-v3-today` (from `main` after phases 1 and 3 merged) · **Depends on:** 1, 3 · **Estimate:** M (3–5 h)
**Artboards:** 1a (loop map + waiting on you + live now; the 1a sidebar is superseded by 2b per D1)

## Objective

Make the home (`/` fleet, `/p/:slug` project) answer "what do I do now": a header clock line, "The loop,
this week" — five stage cards Plan → Run → Measure → Learn → Change, each with one number, one sentence
and a link to its place (amber when something there waits on the operator) — then "Waiting on you" (top 3
Inbox items) and "Live now" (running sessions). The existing command deck stays reachable below the fold.

## Design

Paths relative to `tools/swarmery/web/src/`. **Files: 9** (budget 12).

| # | File | New/Mod |
|---|---|---|
| 1 | `pages/today/loopModel.ts` | new |
| 2 | `pages/today/loopModel.test.ts` | new |
| 3 | `pages/today/LoopMap.tsx` | new |
| 4 | `pages/today/WaitingOnYou.tsx` | new |
| 5 | `pages/today/LiveNow.tsx` | new |
| 6 | `pages/today/Today.tsx` | new |
| 7 | `pages/today/Today.test.tsx` | new |
| 8 | `main.tsx` | mod |
| 9 | `lib/offPlan.ts` | new (identical in phase 7) |

- `pages/today/loopModel.ts` — pure:
  ```ts
  export type StageId = 'plan'|'run'|'measure'|'learn'|'change';
  export interface Stage { id: StageId; n: number; unit: string; sentence: string; href: string; linkLabel: string; waiting: boolean; }
  export interface LoopInputs { epics: Epic[]; liveSessions: number; pendingApprovals: number; stoppedPhases: number;
    scoredRuns: number; farOffPlan: number; classifierCalls: number; classifierChecked: number;
    lessonCandidates: number; advisorFindings: number; retirements: number;
    verifiedChanges: number; gatheringProof: number; }
  export function buildLoop(i: LoopInputs, slug: string | null): Stage[];
  ```
  Sentences follow 1a verbatim in shape ("12 phases carry a forecast — what the planner expects before
  anything runs."; "3 landed far from the plan. The classifier labelled 1 434 sessions — none checked by you
  yet."; "Nothing changes until you say so."). Zero-data stages use the teaching empty state (artboard-1
  principle 6), e.g. "Appears after the first finished phase run." — never "0 · n/a".
  Links: Plan → Plans (`/p/:slug/plans`, fleet: last project via `lib/lastProject.ts` or `/projects`),
  Run → Sessions, Measure → Health (`nav.ts` href — `/analytics` until phase 5 repoints it), Learn → Inbox,
  Change → Learning `?tab=proof` (nav.ts Learning href + `?tab=proof`).
- **Inputs (existing fetchers only):** `fetchEpics(projectId?)` (`api.ts:2119`) → active plans, phases with
  `forecasts.length>0`, phases whose `surprise` was computed in the last 7 days (`surprise.computedAt`),
  `farOffPlan` = those whose `offPlanBand(index) !== 'on plan'`, `stoppedPhases` = `runOutcome==='noop'`; `fetchSessions` (`api.ts:475`) for
  live sessions; `fetchApprovals('pending', scope)`; `fetchDecisions()` (`api/decisions.ts:116`) →
  Σ`calls`, Σ`withTruth`; `useInboxItems` (phase 3, `pages/inbox/useInboxItems.ts`) → candidates / advisor /
  retirements counts; `fetchRecommendations('verified')` → `verifiedChanges`,
  `fetchRecommendations('accepted,adopted')` → `gatheringProof`.
- `lib/offPlan.ts` — the one place the surprise → words mapping lives. Today the bands are bare literals in
  `surpriseCls` (`pages/Plans.tsx:332-336`: <0.3 green, <0.6 amber, else red). Phase 7 creates the
  **byte-identical** file (identical add/add merges cleanly), so copy this verbatim:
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
- `pages/today/LoopMap.tsx` — 5-column grid (collapses to 1 column below `desk`), each card: mono
  "1 · Plan" label, big `font-display` number + unit, sentence, "Plans →" link; `waiting` → amber border
  (`border-amber/…` token) and amber part of the sentence; footer line "data flows → and the loop closes
  when Change lowers next week's Measure".
- `pages/today/WaitingOnYou.tsx` — heading "Waiting on you" + "Inbox · N →"; first 3 of
  `sortItems(items)` from phase 3 as rows (sentence · age · one small action: "approve" for approvals
  → `resolveApproval(id,'approve')`, "review" → `/inbox?tab=<kind>`).
- `pages/today/LiveNow.tsx` — running sessions: title, age, "project · working · $cost"; plan phase runs
  (`runState==='running'`) show "Task n/m · model"; click → session detail via `lib/sessionHref.ts`.
- `pages/today/Today.tsx` — eyebrow line "Saturday · Jul 25 · 12:05 · <scope>" (reuse the clock idiom of
  `EyebrowClock`, `pages/Overview.tsx:98`, copied not imported), `LoopMap`, then a two-column row
  WaitingOnYou | LiveNow, then a divider "Today in detail" and the existing `<Overview />` (fleet) or
  `<ProjectOverview />` (project) unchanged — no feature of the old home is lost.
- `main.tsx`: fleet `{ index: true, element: <Today /> }`; project index `ws(<Today />)`. `Overview` and
  `ProjectOverview` stay imported (Today renders them).

## Agent prompt

```
Repo: /Volumes/Work/swarmery. Create an isolated worktree on branch feat/canvas-v3-today off main (phases 1 and 3
must be merged — src/pages/inbox/useInboxItems.ts and src/lib/nav.ts must exist; if not, STOP and report).
WT = the worktree root. Web app: WT/tools/swarmery/web.
Read first: WT/CLAUDE.md; src/pages/Overview.tsx (header comment, EyebrowClock 98, Overview 989);
src/pages/ProjectOverview.tsx; src/pages/Plans.tsx 327-420 (surpriseCls bands, SurpriseChip); src/api/types.ts EpicPhase
(~3417) + PhaseSurprise (~3583) + Epic (~3693); src/api.ts fetchEpics 2119, fetchSessions 475, fetchRecommendations 832;
src/api/decisions.ts; src/pages/inbox/{inboxModel,useInboxItems}.ts; src/lib/{nav,lastProject,sessionHref}.ts;
/Volumes/Work/swarmery/.design-verify/tokens/canvas-v3/tokens.md; this doc's Design section (the spec).
Tasks:
1. lib/offPlan.ts verbatim from the Design section; loopModel.ts + loopModel.test.ts (numbers, sentences, empty-state sentences, waiting flags, hrefs per scope).
2. LoopMap.tsx.
3. WaitingOnYou.tsx (top 3 Inbox items) and LiveNow.tsx.
4. Today.tsx composing the above plus the old Overview/ProjectOverview under "Today in detail"; Today.test.tsx
   (5 stages render, amber on a stage with waiting items, empty-state sentence when epics=[]).
5. main.tsx index routes → Today in both trees.
Do NOT: add endpoints; delete or rewrite Overview.tsx / ProjectOverview.tsx; write a surprise threshold outside lib/offPlan.ts; run
npx prettier; touch files outside the 9 listed — if you must, stop and report.
Tests are dev-only: npm i --no-save vitest jsdom @testing-library/react @testing-library/dom @testing-library/user-event;
each test file starts with `// @vitest-environment jsdom`.
Verify (each a separate call, cwd WT/tools/swarmery/web):
  npm run lint
  npx tsc --noEmit
  npx vitest run src/pages/today
  npm run build
Pixel diff (evidence, not a gate): if /Volumes/Work/swarmery/.design-verify/source/canvas-v3/unpacked/artboard-1a.html
does not exist, copy _template.html in that dir to artboard-1a.html and add before </head> a <style> with:
  .dv-turn{display:none;padding:0;border:0} .dv-turn:has([id="1a"]){display:block}
  .dv-turn:has([id="1a"]) > :not(.dv-opts){display:none} .dv-opt:not([id="1a"]){display:none}
  [id="1a"] > .dv-olabel{display:none}
Start `VITE_MOCK=1 npm run dev` in the background, then run
  node /Users/dev/.claude/plugins/cache/swarmery/design-pack/0.4.0/scripts/screenshot-diff.mjs --design /Volumes/Work/swarmery/.design-verify/source/canvas-v3/unpacked/artboard-1a.html --url http://localhost:5173/ --viewport 1440x900 --out /Volumes/Work/swarmery/.design-verify/report/canvas-v3-1a
Read report.json regions per the design-verify skill; stop the dev server.
TICK CONTRACT: the moment a task's verification passes, edit THIS phase doc (the path your execution contract names)
and flip each satisfied `- [ ]` to `- [x]` — one edit per task, never batched. After reading the code and before your
first edit, add a `kind: posterior` yaml block beside the prior under ## Forecast.
Report: when the last box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output,
diffPercent + side-by-side.png path, deviations ("Where reality diverged" if the posterior missed), and the three
mandatory fields — Blocked calls, Delegation cost, What would have made this cheaper — each written out even when
empty, worded exactly as /Users/dev/.claude/plugins/cache/swarmery/core/3.5.0/skills/workspace-plans/resources/plan-format.md specifies.
```

## Acceptance criteria

- [x] `npx vitest run src/pages/today/loopModel.test.ts` passes: 5 stages in order plan→change, empty-state sentence when inputs are zero, `waiting` true for run (pending approvals) and learn (candidates)
- [x] `lib/offPlan.ts` matches the Design block byte-for-byte and `loopModel.ts` has no numeric surprise literal (`grep -n "0\.[36]" src/pages/today/loopModel.ts` empty)
- [x] `/` and `/p/<slug>` render Today: LoopMap, WaitingOnYou (≤3 rows + "Inbox · N →"), LiveNow (`Today.test.tsx` passes)
- [x] The old command deck still renders under "Today in detail" on both routes
- [x] No new endpoint: `git diff main -- tools/swarmery/web/src/api.ts tools/swarmery/web/src/api` is empty
- [x] `npm run lint`, `npx tsc --noEmit`, `npm run build` green; diff within the 9 listed files
- [x] Pixel diff vs 1a recorded (`diffPercent` + `side-by-side.png` path)

## Forecast

```yaml
kind: prior
written_at: 2026-09-27T23:30:00Z
areas: [tools/swarmery/web/src/pages/today, tools/swarmery/web/src/main.tsx]
files: [tools/swarmery/web/src/pages/today/*, tools/swarmery/web/src/main.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["fleet-wide fetchEpics without projectId may be heavy on a big DB", "lib/offPlan.ts must stay byte-identical to phase 7's copy"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-09-27T23:55:00Z
areas: [tools/swarmery/web/src/pages/today, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib]
files: [tools/swarmery/web/src/pages/today/*, tools/swarmery/web/src/main.tsx, tools/swarmery/web/src/lib/offPlan.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["ProjectOverview is lazy in main.tsx — a static import from Today would pull it into the fleet bundle, so Today takes the deck as a prop", "Inbox counts reuse useInboxItems(scope) — one fetch shared by LoopMap and WaitingOnYou"]
confidence: 0.7
```

## Completion Report

**What shipped** (worktree `/Volumes/Work/swarmery-wt/canvas-v3-today`, branch `feat/canvas-v3-today`, stacked on `feat/canvas-v3-inbox`; uncommitted — the operator commits). 9 files, all from the approved list:
- `lib/offPlan.ts` — byte-identical to the Design block (diff exit 0).
- `pages/today/loopModel.ts` (+ `.test.ts`) — `buildLoop(inputs, slug, lastProject)` → 5 stages with number, unit, sentence, amber `alert` tail, href, link label, `waiting`; `epicCounts(epics, now)` → scored / far-off-plan / stopped phases in the last 7 days, banded through `offPlanBand` only. Hrefs come from `lib/nav.ts` `resolvePlaceHref` (Plans falls back to the last project or `/projects`; Change = Learning href + `?tab=proof`).
- `pages/today/LoopMap.tsx`, `WaitingOnYou.tsx`, `LiveNow.tsx`, `Today.tsx` (+ `Today.test.tsx`).
- `main.tsx` — fleet index `<Today detail={<Overview />} />`, project index `ws(<Today detail={ws(<ProjectOverview />)} />)`.

**Commits:** none (no git writes, by instruction).

**Verification** (cwd `tools/swarmery/web`, final run after the last edit):
- `npm run lint` → `Checked 248 files in 93ms. No fixes applied.`
- `npx tsc --noEmit` → exit 0, no output
- `npx vitest run src/pages/today src/pages/inbox src/components src/lib` → `Test Files 19 passed (19) · Tests 144 passed (144)`
- `npm run build` → `✓ built in 499ms`
- `git diff main -- src/api.ts src/api` → empty; `grep -n "0\.[36]" src/pages/today/loopModel.ts` → empty.

**Pixel diff (evidence, not a gate):** dark theme (`swarmery.theme`=`dark`), 1a stage grid cropped from `_template.html` against the live `[data-testid=loop-map]` grid at the same 876px width, in the design-pack runtime's own Chromium. `diffPercent 6.59` (threshold 0.5, `pass: false`, `sizeMismatch: null`), side-by-side `/Volumes/Work/swarmery/.design-verify/report/canvas-v3-1a/side-by-side.png`. All 5 regions are the text blocks of the five cards (34/19/18/17/12 %): the copy differs because the mock data differs from 1a's illustrative numbers. Also the implementation's grid is 208.6px high against the design's 222px, because its sentences are shorter. Geometry, borders, the amber waiting treatment and the typography scale line up in the side-by-side.

**Deviations**
- `Today` takes the old deck as a `detail` prop instead of importing it. `main.tsx` lazy-loads `ProjectOverview`, and a static import would pull it into the fleet bundle.
- `buildLoop` gained an optional third argument `lastProject` so the fleet Plans link resolves like the sidebar does. `Stage` gained `step`, `title` and `alert` so the amber part of a sentence is data rather than markup.
- Run's number stays green while approvals wait, as in 1a. Only the sentence tail turns amber, while the card border turns amber through `waiting`.
- The Run sentence for a noop phase reads "N phase(s) stopped with nothing done." The data does not carry 1a's "another agent already had it" cause.

**Where reality diverged:** the posterior held; `lib/offPlan.ts` joined the areas (already listed in the file table).

**Blocked calls:** none
**Delegation cost:** none — single executor run, no sub-agents
**What would have made this cheaper:** a ready `artboard-1a.html` crop page (like 1b/2b) and a reusable dark-theme crop script in the design-pack runtime. The crop/diff harness had to be written inline.
