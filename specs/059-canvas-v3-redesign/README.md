# Canvas v3 — from data tables to the operator loop

**Started:** 2026-09-27 · **Status:** archived

## Objective

Re-express the Canvas v3 concept (Claude Design project `16447697-0ec4-4c7c-b94e-5da4f49e5b4b`,
file `Canvas v3.dc.html`) in the `tools/swarmery/web` SPA. The concept is an information-architecture
change, not a restyle: 22 nav items across two sidebars collapse into **9 places in one sidebar**
(Today · Inbox · Sessions · Plans · Health · Learning · Knowledge · System · Settings), every
human decision lands in **one Inbox**, places carry **tabs with counts**, detail opens in a
**drawer** over its list, each place has a **sticky status strip** (what this is · what waits ·
what changed), and code vocabulary is translated in the UI (surprise index → off-plan, shadow/active
→ watching/acting, …).

Ground truth (git-ignored, regenerable):
- export: `/Volumes/Work/swarmery/.design-verify/source/canvas-v3/index.html` (sha1 `f3eb2953…`,
  byte-identical to `/Volumes/Work/swarmery/Swarmery v3 Concept.html`); decoded sources in `unpacked/`
- tokens: `/Volumes/Work/swarmery/.design-verify/tokens/canvas-v3/tokens.{json,md}` — 1440x900, 813
  elements, 34 colours, fonts JetBrains Mono / Inter / Fraunces

Artboards: `1a` loop map + nav · `1b` Inbox · `1c` forecast vs actual · `1d` phase card ·
`1e` Learning → classifier · `1f` Proof · `2a` consolidation map · `2b` one sidebar + Inbox split-pane ·
`2c` Health · `2d` phase drawer.

## Operator decisions (2026-09-27)

- **D1 — navigation is 2a/2b**, not 1a: Today · Inbox · Sessions · Plans | *Improve:* Health ·
  Learning · Knowledge | System · Settings, project switcher on top, ⌘K at the bottom.
- **D2 — Proof ships as an empty state** that explains when data will appear; no backend work in
  this plan (no endpoint pairs a decision with its measured effect today).
- **D3 — Inbox aggregates client-side** from six existing fetchers; no `/api/inbox` endpoint.
- **D4 — slices, each within `design.budget.maxFiles` (12)**, each with its own approved file list
  and its own pixel diff (crop of the artboard vs a 1440x900 screenshot of the route).

## Architecture decisions grounded in the code

- Routing stays `react-router-dom` `createBrowserRouter` with two trees — fleet `/…`
  (`src/App.tsx` shell) and project `/p/:slug/…` (`src/workspace/WorkspaceShell.tsx` →
  `src/workspace/ProjectWorkspaceLayout.tsx`) — defined in `src/main.tsx:138-305`. The redesign
  does **not** merge the trees; one `Sidebar` renders in both and resolves hrefs by scope.
- The Sessions/Projects switch (`src/components/ModeToggle.tsx`) is replaced by the project switcher
  (`src/workspace/ProjectSwitcher.tsx`) with an "All projects" state; scope comes from `useScope()`
  (`src/lib/scope.tsx`). Project-only places (Plans, Knowledge) **dim, not disappear**, under All
  projects and navigate to the last project (`src/lib/lastProject.ts`) or `/projects`.
- Nav badges: today four in `App.tsx` (sessions, approvals, retro, system) and none in the project
  rail. After: **one** badge on Inbox (pending approvals + proposed recommendations until S3 widens it
  to all six sources) and a green live dot on Sessions.
- ⌘K moves from `App.tsx:105` into the shared sidebar so both shells get it
  (`src/components/CommandPalette.tsx`).
- Data layer is plain `fetchX()` in `src/api.ts` / `src/api/*.ts` + WS `useLiveUpdates`
  (`src/lib/ws.ts`) — there is no React Query; new code follows that idiom.
- Tokens: `src/index.css` `@theme` already carries every Canvas v3 colour except one border step →
  new `--color-line-stronger` (global: every `data-palette` × light/dark block). Font link in
  `web/index.html` gains JetBrains Mono 600 and Inter 400 italic.
- New shared primitives (S2) replace the ad-hoc copies: tabs (`src/pages/system/SectionTabs.tsx`,
  `src/pages/Plans.tsx:2524`), drawer (`src/pages/planning/HistoryDrawer.tsx`), split pane (none).
- Old URLs keep working: each slice that replaces a page redirects its old path to the new place+tab.

## Phase sequencing

| # | Phase | Doc | Depends on | Artboards |
|---|---|---|---|---|
| 1 | Shell — one sidebar, switcher, 9 places, ⌘K both shells | `phase-1-shell.md` | — | 2a, 2b |
| 2 | Shared primitives — Tabs, Drawer, SplitPane, StatusStrip | `phase-2-primitives.md` | — | 2b, 2c, 2d |
| 3 | Inbox — six decision kinds, one card anatomy, split-pane, j/k/e/x | `phase-3-inbox.md` | 1, 2 | 1b, 2b |
| 4 | Today — loop map, waiting on you, live now | `phase-4-today.md` | 1, 3 | 1a |
| 5 | Health — Analytics + Retro as tabs, one range, status strip | `phase-5-health.md` | 2 | 2c |
| 6 | Learning — Lessons · Classifier · Forecast honesty · Proof (empty state) | `phase-6-learning.md` | 2 | 1e, 1f |
| 7 | Plans — tabs, phase drawer, phase card, forecast-vs-actual story | `phase-7-plans.md` | 2 | 1c, 1d, 2d |
| 8 | Knowledge + System + Settings consolidation | `phase-8-knowledge-system.md` | 1, 2 | 2a |

Critical path: 1 → 3 → 4. Phases 5, 6, 7 parallelise after 2; 8 after 1+2.

## Cross-cutting risks

- `src/pages/Plans.tsx` is 3.5k lines; phase 7 must extract, not grow it.
- Parallel sessions commit in this checkout — every phase runs in its own worktree/branch.
- Never run `npx prettier` in `web/` (formatter is biome; prettier breaks the glossary drift test).
- Light mode + five palettes: every new colour use goes through tokens, checked in light and dark.
- The export's copy is illustrative (orders-api, $48); diffs measure layout/type, not content.

## Definition of Done

- All 8 phases' criteria ticked, each with its Completion Report filled.
- Per phase: `npm run lint`, `npx tsc --noEmit`, `npm run build` green in `tools/swarmery/web`;
  pixel diff side-by-side + `diffPercent` recorded for its artboard(s).
- No route 404s: every pre-redesign URL resolves (directly or by redirect).
- Sidebar carries exactly 9 places + ⌘K; exactly one numeric badge (Inbox).

## Definition-of-Done results (2026-09-28, top of stack `feat/canvas-v3-knowledge-system`, live daemon `:7777`)

The whole stack was checked with a cold visit per URL (headless Chromium, 1440x900).

**Criteria ticked.** Phases 1–7 are fully ticked. Phase 8 is ticked except `plan/SUMMARY.md`: the harness blocks a subagent from writing it, so the text is drafted in the orchestrator's final report.

**Build gates.** Per-phase lint, tsc and build are green. The top of the stack runs `npx vitest run src/pages src/components src/lib` → 37 files, 299 tests passed.

**Every pre-redesign URL resolves:**

| Old URL | Lands on |
|---|---|
| `/approvals` | `/inbox?tab=approvals` |
| `/analytics` | `/health?tab=cost` |
| `/retro` | `/health?tab=agents` |
| `/decisions` | `/learning?tab=classifier` |
| `/lessons` | `/learning?tab=lessons` |
| `/routines` | `/system/routines` |
| `/system` | `/system/agents` |
| `/docs`, `/docs/concepts` | render, no redirect |
| `/projects` | `/settings?tab=projects` |
| `/settings` | Appearance |
| `/serena`, `/graphify`, `/architecture` (fleet) | render, no redirect |
| `/system/toolkit` | `/system/skills` |
| `/p/swarmery/planning` | `plans?tab=new` |
| `/p/swarmery/board` | `plans?tab=board` |
| `/p/swarmery/playbooks` | `plans?tab=playbooks` |
| `/p/swarmery/approvals` | `inbox?tab=approvals` |
| `/p/swarmery/analytics` | `health?tab=cost` |
| `/p/swarmery/retro` | `health?tab=agents` |
| `/p/swarmery/{architecture,memory,serena,graphify}` | `knowledge?tab=<same>` |
| `/p/swarmery/settings` | unchanged |

In every case the right tab is selected.

**Errors.** There were 0 console or page errors, except one 409 on fleet `/architecture` from that page's own fetch. That route is untouched by the stack.

**Sidebar.** On both `/` and `/p/swarmery` it shows exactly 9 places (Today · Inbox · Sessions · Plans · Health · Learning · Knowledge · System · Settings) plus ⌘K. It has exactly one numeric badge, on Inbox: 70 for the fleet and 39 for the project.

**Mobile.** At 390 px there is 0 px of horizontal overflow.

**PRs, in merge order.** #395 (phases 1+2) → #396 (3) → #397 (4) → #398 (5) → #401 (6) → #403 (7) → #404 (8). See `merge-checklist.md`.
