# step-03 — Project header + sidebar Projects item + lastProject write

- **repo/branch:** tools/swarmery/web @ feat/connectors-mcp-page
- **depends on:** step-01 · **estimate:** 60m
- **files:** `src/workspace/WorkspaceShell.tsx`, `src/workspace/ProjectWorkspaceLayout.tsx`,
  `src/workspace/ProjectContext.tsx` (for the lastProject write)

## Objective
Mount `ModeToggle` in the project-mode header (replacing the `← fleet` text link — the "Sessions" segment
is now the way back to fleet), add a new top `Projects` item to the project sidebar (→ `/projects`), and
persist the current project as `swarmery.lastProject`.

## Design
### `WorkspaceShell.tsx`
- Import `ModeToggle` from `../components/ModeToggle`.
- Replace the `← fleet` `<Link to="/">` text link with `<ModeToggle />`. Keep the wordmark `<Link to="/">`.
  Keep `ThemeToggle` (legacy light/dark flip) — it is a quick affordance, harmless; theme control also lives
  in Settings. (If you prefer parity with session mode, you MAY remove `ThemeToggle` here too; default: keep,
  since project mode has no sidebar Settings-for-appearance and the quick flip is convenient. Note the choice.)
- Header order: wordmark · `<ModeToggle />` · (ml-auto) `ThemeToggle` · `UsagePopover` · daemon dot.

### `ProjectContext.tsx` — persist last project
- After the workspace resolves its `:slug` (where `slug`/`project` become available), call
  `saveLastProject(slug)` inside a `useEffect` keyed on `slug`. Import from `../lib/lastProject`.
  If ProjectContext already has an effect that runs on slug resolution, add the save there; otherwise add:
```tsx
useEffect(() => {
  if (slug !== '') saveLastProject(slug);
}, [slug]);
```
  Guard: only save a non-empty slug. (Verify the exact variable name for the resolved slug in ProjectContext;
  do NOT save a placeholder/loading value.)

### `ProjectWorkspaceLayout.tsx` — Projects sidebar item
- Add a new nav item that returns to the fleet Projects list. It is NOT a `/p/:slug/...` sub-route, so it
  cannot go through `WorkspaceLink` (which prefixes `/p/:slug/`). Render a dedicated `NavLink to="/projects"`
  as the FIRST sidebar entry, above `ProjectSwitcher` OR directly under it, styled like the other rail links.
  Recommended placement: a top item just under `ProjectSwitcher`, before `BASE_NAV`:
```tsx
<NavLink
  to="/projects"
  className={({ isActive }) =>
    `mt-3 flex h-[34px] items-center gap-3 rounded-[10px] border px-3 transition-colors ${
      isActive ? 'border-line-strong bg-surface2 text-brand'
               : 'border-transparent text-ink-dim hover:bg-surface2/50 hover:text-ink'
    }`
  }
>
  <span className="w-[16px] shrink-0 text-center text-[15px] leading-none" aria-hidden="true">▤</span>
  <span className="truncate text-[13px] font-medium">Projects</span>
</NavLink>
```
  (Glyph ▤ matches the old session Projects item.) Ensure the existing `mt-4` on the BASE_NAV block still
  yields correct spacing; adjust margins so the Projects link sits cleanly between switcher and BASE_NAV.
- **Mobile strip:** the mobile tab strip flattens `[...BASE_NAV, ...toolNav, ...INSIGHT_NAV, SYSTEM_NAV,
  SETTINGS_NAV]` through `WorkspaceLink`. Since Projects is a non-scoped link, add it as a dedicated compact
  `NavLink to="/projects"` at the FRONT of the mobile strip (not via WorkspaceLink), styled like the compact
  variant, so mobile project mode can also jump back to the Projects list.

## Acceptance criteria
- [ ] `WorkspaceShell` header renders `<ModeToggle />` (the `← fleet` text link is removed; wordmark kept).
- [ ] `ProjectContext` writes `swarmery.lastProject` = resolved slug on mount (non-empty only).
- [ ] Project sidebar shows a top `Projects` item linking to `/projects` (fleet list), above BASE_NAV.
- [ ] Mobile project strip includes a Projects entry linking to `/projects`.
- [ ] Existing project sub-tabs (Overview/Board/…/System/Settings) unchanged and still functional.
- [ ] `npm run build` passes (tsc + vite), zero type errors.
