# Phase 5 — Project-workspace rail (OPTIONAL, independently droppable)

Status: Done

Repo: `/Volumes/Work/swarmery-wt-approvals` · branch `feat/project-scoped-approvals`
(off `main` @ `d33072b`) · code under `tools/swarmery/`
Depends on: — (independent; reuses `pages/Approvals.tsx` unchanged, needs neither
Phase 1's `?project=` nor Phases 2-4's sidebar work)
Estimate: 1.5h (basis: one route registration + one nav-array entry, no new
component; confidence HIGH — smallest phase in the plan)

## Goal

Per D11, the core feature targets the fleet sidebar only. This phase is a fully
optional, independently droppable extension: surface Approvals inside the
project-workspace rail (`/p/:slug/*`) by registering a new route and nav item that
reuse the existing `Approvals` page component as-is. `Approvals.tsx` already scopes
itself via `useScope()`, and `ProjectContext`'s effect
(`web/src/workspace/ProjectContext.tsx:46-48`) already calls `setScope(slug)`
whenever they diverge — so mounting the unmodified page under `/p/:slug/approvals`
filters correctly with zero new scoping logic. **Do not start this phase before
Phases 1-4 are done and accepted; if deprioritized, skip it entirely — nothing else
in this plan depends on it.**

## Files to Create / Files to Modify

- Modify: `tools/swarmery/web/src/main.tsx` (add one route entry to the `/p/:slug`
  children array)
- Modify: `tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx` (add one
  `WorkspaceNavItem` to `BASE_NAV`)

## Implementation Details

**`main.tsx`** — `Approvals` is already imported at the top of the file (used by
the fleet route). Add one entry to the `/p/:slug` children array (`main.tsx:249-291`),
alongside the existing `sessions` entry, wrapped in the same `ws(...)` Suspense
helper every other project-scoped route uses:

```tsx
{ path: 'sessions', element: <Sessions /> },
{ path: 'approvals', element: ws(<Approvals />) },
```

**`ProjectWorkspaceLayout.tsx`** — add a nav const near the other single-item
consts (`SYSTEM_NAV`, `SETTINGS_NAV`, lines 91-92) and append it to `BASE_NAV`
(lines 74-82) rather than the bottom-pinned cluster, since Approvals is a primary
work destination, not settings/system:

```tsx
const BASE_NAV: WorkspaceNavItem[] = [
  { path: '', glyph: '◉', label: 'Overview' },
  { path: 'board', glyph: '▤', label: 'Board' },
  { path: 'planning', glyph: '✦', label: 'Planning' },
  { path: 'plans', glyph: '❐', label: 'Plans' },
  { path: 'playbooks', glyph: '▤', label: 'Playbooks' },
  { path: 'sessions', glyph: '❯', label: 'Sessions' },
  { path: 'approvals', glyph: '⧗', label: 'Approvals' },
  { path: 'architecture', glyph: '▦', label: 'Architecture' },
  { path: 'memory', glyph: '❖', label: 'Memory' },
];
```

(`⧗` matches the glyph already used for Approvals in the fleet sidebar,
`App.tsx:199`, for visual consistency across the two rails.) `WorkspaceNavItem`
has no badge slot (`path, glyph, label` only, `ProjectWorkspaceLayout.tsx:67-72`) —
this phase deliberately ships without a project-rail badge; adding one would
require extending the interface and is out of scope for this already-optional
phase. `WorkspaceLink` (used by both the desktop rail loop at `:182-184` and the
mobile tab strip at `:211`) picks up the new item automatically since both iterate
`BASE_NAV`.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery-wt-approvals (worktree, branch feat/project-scoped-approvals off main @ d33072b)
Work under: /Volumes/Work/swarmery-wt-approvals/tools/swarmery/web/src/

Read first:
- main.tsx lines 1-30 (imports, confirm Approvals is already imported) and 136-160, 243-291 (the fleet route's approvals entry and the /p/:slug children array + the ws() helper at line 107)
- workspace/ProjectWorkspaceLayout.tsx lines 1-100 (WorkspaceNavItem, BASE_NAV, the other single-item nav consts, the comment block at the top describing how wrapped fleet pages self-scope via ScopeContext)
- workspace/ProjectContext.tsx lines 40-50 (the setScope(slug) sync effect that makes this phase safe)
- pages/Approvals.tsx — confirm it needs NO changes; it already reads useScope() (added implicitly since Phase 2/4 work, or already present) for inScope filtering

Tasks:
1. In main.tsx, add `{ path: 'approvals', element: ws(<Approvals />) }` to the `/p/:slug` children array, placed after the existing `sessions` entry, exactly as shown in this phase doc.
2. In ProjectWorkspaceLayout.tsx, add `{ path: 'approvals', glyph: '⧗', label: 'Approvals' }` to BASE_NAV, placed after the `sessions` entry, exactly as shown in this phase doc.
3. Run `cd /Volumes/Work/swarmery-wt-approvals/tools/swarmery/web && npm run build` — must exit 0.
4. Using the mock dev server (VITE_MOCK=1) and Playwright/browser tools: navigate to /p/swarmery (or whichever mock project slug exists), confirm an "Approvals" nav item appears in both the desktop rail and the mobile tab strip, click it, confirm it lands on /p/swarmery/approvals showing ONLY that project's pending+history requests (the page's own useScope()-driven inScope filter should already narrow it — no new filtering code was added in this phase). Then navigate to the fleet /approvals directly and confirm it still shows every project unscoped — this phase must not change fleet-mode behavior.

Verification commands (run from /Volumes/Work/swarmery-wt-approvals/tools/swarmery):
- cd web && npm run build
- Browser verification per task 4 (Playwright MCP or the project's browser-verification skill).

TICK CONTRACT: This phase doc lives at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/10/project-scoped-approvals/plan/phase-5-project-rail-optional.md
— the platform renders its Status and checkboxes live. Before task 1, edit this doc's
`Status:` header line from `Pending` to `In progress`. The moment each numbered
task's verification passes, edit this doc again and flip that task's Acceptance
Criteria checkbox from `- [ ]` to `- [x]` — one edit per completed task, immediately,
never batched at the end. When the last checkbox is ticked, fill in this doc's
`## Completion Report` section (what shipped, files/commits touched, verification
output, any deviations). If this phase runs LAST (after Phase 4), also update
plan/SUMMARY.md's follow-ups line to note it landed; if Phase 4's SUMMARY.md
already marked this phase as deferred, update that line rather than leaving it stale.

Report back: paste the `npm run build` output and confirm the project-rail Approvals tab renders scoped correctly while fleet /approvals remains unscoped.
```

## Dependencies

None — independently droppable. Can run before, after, or never, relative to
Phases 1-4.

## Acceptance Criteria

- [x] `main.tsx` registers `{ path: 'approvals', element: ws(<Approvals />) }`
      under `/p/:slug`
- [x] `ProjectWorkspaceLayout.tsx`'s `BASE_NAV` includes an `Approvals` entry
- [x] `cd web && npm run build` exits 0
- [x] Browser check: `/p/<slug>/approvals` renders and shows only that project's
      requests, with zero changes to `pages/Approvals.tsx` itself
- [x] Browser check: fleet `/approvals` is unaffected (still unscoped by default)

## Notes

- Deliberately ships without a project-rail nav badge (no count) — `WorkspaceNavItem`
  has no badge slot, and adding one is a larger, separate change not justified for
  an already-optional phase.
- If dropped, no other phase's acceptance criteria or files are affected.

## Completion Report

**EXECUTED 2026-08-10** (initially dropped as optional; picked up on the user's explicit request the
same day). Commit `4360c8d` on `feat/project-scoped-approvals`, 2 files, +2 lines.

**What shipped:**
- `tools/swarmery/web/src/main.tsx` — `{ path: 'approvals', element: ws(<Approvals />) }` added to
  the `/p/:slug` children array, after the `sessions/:id` entry.
- `tools/swarmery/web/src/workspace/ProjectWorkspaceLayout.tsx` — `{ path: 'approvals', glyph: '⧗',
  label: 'Approvals' }` added to `BASE_NAV` after `sessions`.
- `pages/Approvals.tsx` untouched, exactly as designed — it self-scopes via `useScope()`, driven by
  `ProjectContext`'s `setScope(slug)` sync.

**Verification (all green):**
- `cd web && npm run build` → tsc --noEmit + vite, exit 0, ✓ built in 225ms.
- Mock browser check (VITE_MOCK=1, Playwright): `/p/swarmery/approvals` renders inside the workspace
  shell with the new ⧗ Approvals nav item; page showed only Swarmery data (0 pending, history limited
  to the Swarmery row). Pre-mortem R6 (workspace-shell composition risk) did not materialize — the
  `ws()` Suspense wrapper composed cleanly.
- Fleet `/approvals` re-checked: with scope cleared to "All projects" it showed all 3 pending across
  Swarmery + Example App and full multi-project history — fleet behavior unchanged. (Note: fleet page
  inherits a sticky scope after visiting `/p/:slug` — pre-existing ScopeContext behavior, not
  introduced by this phase.)
- Screenshot: `screenshots/05-phase5-project-rail-approvals.png`.

**Deviations:** none from the doc's design. As documented in Notes, the rail entry ships without a
pending-count badge (`WorkspaceNavItem` has no badge slot) — a separate follow-up if wanted.

