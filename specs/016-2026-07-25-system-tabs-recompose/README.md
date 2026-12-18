# Plan — Collapse Agents/Toolkit/Hooks/Insights into one tabbed System page

**Started:** 2026-07-25 · **Status:** archived

- task-id: 2026-07-25-system-tabs-recompose · repo: /Volumes/Work/swarmery (tools/swarmery/web) · branch: current (no commit unless asked)
- mode: Sprint · estimate: ~1-3h · single repo · verify: `cd tools/swarmery/web && npm run build`

## Objective (grounded in code)
Reuse `AgentHub` + `SystemHub` verbatim behind a NEW outer 4-tab shell. One fleet sidebar item `System`
(replacing the four in `App.tsx`), routed at `/system` (already the CommandPalette/pageSearch target).
Workspace `System` item repointed `system-hub`→`system`. Old `/agents` + `/system-hub` routes stay for
deep-links.

## Architecture decisions
1. **Seam B — single `SystemShell` component** (`src/pages/SystemShell.tsx`): owns the outer tab bar
   (Agents / Toolkit / Hooks / Insights, styled like RoleNav `-mb-px border-b-2 border-brand`), derives the
   active tab from the first path segment after `/system`, and mounts `<AgentHub embedded routeBase=…>` or
   `<SystemHub embedded forceCategory=… routeBase=…>`. No child `<Route>`s — plain `navigate`.
2. **Backward-compatible props** on both hubs: `embedded?`, `routeBase?`, `scopeSlug?` (AgentHub) /
   `forceCategory?` (SystemHub). Absent ⇒ current behavior (standalone `/agents`, `/system-hub` unchanged).
   `embedded` suppresses each hub's own `<h1>` and SystemHub's standalone RoleNav.
3. **HubShell**: `title` becomes optional (skip `<h1>` when undefined); new `hideDetailWhenUnselected?` —
   when true AND nothing selected, render the roster FULL-WIDTH with no detail rail. Defaults preserve
   SystemHub/standalone-AgentHub behavior.
4. **Agents-tab scope control**: reuse `FiltersRow` (`pages/system/shared.tsx`) as HubShell `filters`;
   filter the roster CLIENT-SIDE by `AgentRosterRow.scope` (`'global'|'project'`). No API change.
5. **Route base `/system`** fleet + `/p/:slug/system` workspace. Old page `pages/System.tsx` left in tree
   but unrouted (create-agent affordance already exists via the Definition editor embedded in AgentHub).

## Steps (execute in order; each self-contained)
- step-01 — HubShell: optional title + `hideDetailWhenUnselected`.
- step-02 — AgentHub: `embedded`/`routeBase`/`scopeSlug` props + scope chips (FiltersRow) + client-side
  scope filter + pass `hideDetailWhenUnselected` when embedded.
- step-03 — SystemHub: `embedded`/`routeBase`/`forceCategory` props; suppress `<h1>`+standalone RoleNav
  when embedded; pin category from `forceCategory`.
- step-04 — NEW `SystemShell.tsx`: outer tab bar + tab→component mount + URL parse (fleet + workspace).
- step-05 — `main.tsx`: add `/system(/*)` + `/p/:slug/system(/*)` → SystemShell (lazy); remove old
  `System` import + `/system` legacy element.
- step-06 — `App.tsx`: collapse the four System-section items to one `{ to:'/system', label:'System',
  badge=insightCount }`.
- step-07 — `ProjectWorkspaceLayout.tsx`: `SYSTEM_NAV.path: 'system'`.
- step-08 — `pageSearch.tsx`: hide header search on `/system` and `/system/*` (return null).
- step-09 — build gate: `npm run build` clean; browser smoke (Phase 5).

## Definition of Done
- One System sidebar item (fleet desktop + mobile); four standalone gone.
- Tabs Agents/Toolkit/Hooks/Insights; active tab in URL; refresh-safe incl. Agents-no-selection full roster.
- Agents: scope control (all/global/project) + selection-gated detail rail.
- Toolkit/Hooks/Insights render existing content unchanged.
- `npm run build` (tsc --noEmit + vite) exits 0. Existing section functionality preserved. No commit/push.

## Explicit non-goals (scope guard)
- NOT enriching the Agents roster card with extra fields (path/origin/tasks30d/description) — the task
  says "reuse the roster as-is"; the richer card described in the brief is the DATA available, not a
  required layout change. Nav re-composition only. (Pre-mortem R5.)
- NOT removing the old `/agents` or `/system-hub` routes (deep-links + old-page link depend on them).
- NOT a server-side agent-origin scope filter (client-side on `scope` suffices).
