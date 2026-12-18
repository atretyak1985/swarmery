# Plan — Two explicit platform modes with a header toggle

**Started:** 2026-07-25 · **Status:** archived

- **task-id:** `2026-07-25-two-mode-nav-header-toggle`
- **repo / branch:** `tools/swarmery/web` on `feat/connectors-mcp-page` (build on current uncommitted tree)
- **build gate:** `cd tools/swarmery/web && npm run build` → `tsc --noEmit && vite build`, exit 0, zero type errors

## Objective
Add a header segmented control `[ Sessions | Projects ]` that switches between the two existing shells
(fleet `AppShell` `/…` ↔ project `WorkspaceShell` `/p/:slug/…`), remembering the last-visited project.
Rework each shell's sidebar to the confirmed per-mode item lists, add a global Settings page (`/settings`)
absorbing theme + notifications out of the header, and strip global concerns from per-project settings.
Mobile bottom nav follows the same per-mode lists by construction.

## Key architecture decisions (grounded in real files)
- **URL is the source of truth for mode** (`src/main.tsx` route table): `pathname.startsWith('/p/')` ⇒
  Project mode, else Session mode. The toggle is a NAV control (two links), not stored mode state, so
  "mode persists across reload" falls out of the URL for free. Only ONE new localStorage key is required:
  `swarmery.lastProject` (last opened slug).
- **Mode toggle = two React Router `NavLink`s in `<div role="group" aria-label="platform mode">`**, NOT a
  radiogroup. Per W3C ARIA APG, `aria-current="page"` is a *link* property; a radiogroup models a form value
  (that is `ThemePicker`'s ModeSegments idiom for choosing a theme, which is different). Active state tracks
  MODE (`startsWith('/p/')`), and `aria-current="page"` is set on the segment matching the current mode.
  Tab+Enter is the correct, sufficient keyboard interaction for a link group.
- **New component:** `src/components/ModeToggle.tsx` — rendered in BOTH headers (`App.tsx` session header
  and `workspace/WorkspaceShell.tsx` project header), placed BEFORE where the scope switcher sits in session
  mode. Reads `swarmery.lastProject` to compute the Projects target (`/p/:lastSlug`, else `/projects`).
- **Last-project persistence:** new `src/lib/lastProject.ts` (`loadLastProject()`/`saveLastProject(slug)`,
  key `swarmery.lastProject`, try/catch guard mirroring `src/lib/scope.tsx`). Writer: `WorkspaceShell` (or
  `ProjectContext`) on mount saves the resolved `:slug`. Reader: `ModeToggle`.
- **Notifications relocation without regression:** the `useBrowserNotifications(prefs)` hook in `AppShell`
  MUST stay mounted (it rides the shared WS to fire background notifications). Introduce a `NotifyPrefsContext`
  (new `src/lib/notifyPrefsContext.tsx` or colocated in App) providing `{prefs, setPrefs}`; `AppShell` owns
  the state + hook and provides the context; the new `/settings` page consumes it to render `<NotifySettings>`.
  Header instances of `ThemePicker` (popover) and `NotifySettings` are removed.
- **Theme relocation:** the new Settings "Appearance" section reuses the existing `ThemePickerPanel`
  (`src/theme/ThemePicker.tsx`); ProjectSettings drops its Appearance section. `ThemePickerPanel` export stays.
- **Session sidebar (`App.tsx` `sections`)** becomes: Overview (top, `label:null`) · Sessions · Approvals ·
  Routines · Analytics · Retro · System · Docs(conditional) · Settings(pinned bottom). REMOVE the old
  `Projects` item and the whole global `Tools` (Serena/Graphify/Architecture) section — routes stay in the
  router; only sidebar items go. Remove the now-dead `fetchTools` gating effect + `hasSerena/hasGraphify/
  hasArchitecture` state from `AppShell` (else unused-var TS errors + a pointless 60s poll).
- **Project sidebar (`ProjectWorkspaceLayout.tsx`)** gains a NEW top `Projects` item → `/projects` (returns to
  the fleet Projects list to pick another project; replaces the header dropdown removed in project mode).
  Order: Projects · Overview · Board · Planning · Plans · Playbooks · Sessions · Architecture · Memory ·
  Tools(Serena/Graphify, conditional, unchanged) · Retro · Analytics · System · Settings(project-scoped).
- **Settings pinned to the sidebar bottom** in session mode (mirror the project sidebar's `mt-auto` block).

## Phase sequencing table
| step | file(s) | depends on | parallelizable | summary |
|------|---------|-----------|----------------|---------|
| step-01 | `lib/lastProject.ts`, `components/ModeToggle.tsx` | — | yes (with 05) | Foundation: persistence + toggle component |
| step-02 | `App.tsx` (+ `lib/notifyPrefsContext.tsx`) | step-01 | no | Session header (mount toggle, remove theme/notify) + session sidebar rework + NotifyPrefs context |
| step-03 | `workspace/WorkspaceShell.tsx`, `workspace/ProjectWorkspaceLayout.tsx` (+ ProjectContext for lastProject write) | step-01 | after 01 | Project header (mount toggle) + project sidebar Projects item + write lastProject |
| step-04 | `pages/Settings.tsx`, `main.tsx` | step-02 (NotifyPrefs context) | after 02 | New global `/settings` page + route |
| step-05 | `pages/ProjectSettings.tsx` | — | yes (with 01) | Remove Appearance section from per-project settings |

**Critical path:** step-01 → step-02 → step-04. step-03 and step-05 branch off (03 after 01; 05 anytime).
Because there is a single executor (see ORCHESTRATION.md substrate note), steps run in order
01 → 02 → 03 → 04 → 05, with the build gate run after each and once more at the end.

## Cross-cutting risks (see phases/03.6-premortem.md for the scored table)
- Removing the `fetchTools` gating from AppShell must also remove its state/imports or TS strict fails.
- `useBrowserNotifications` must remain mounted — moving the UI must not unmount the hook.
- `NavLink to="/"` is active-by-prefix; the mode toggle must compute active from `startsWith('/p/')`, not
  rely on NavLink's default matching, or "Sessions" would look active while in project mode's sub-pages.
- ModeToggle in the WorkspaceShell header must not duplicate/replace the existing `← fleet` affordance
  confusingly — decision: the toggle REPLACES the `← fleet` text link (the "Sessions" segment IS the way
  back to fleet); keep the wordmark. Document in step-03.

## Definition of Done
- `npm run build` passes (tsc + vite), zero type errors.
- Toggle: `role="group"` + two NavLinks + `aria-current="page"` on the active-mode segment; Tab+Enter works.
- Both subtrees still mount; deep links resolve (`/sessions/:id`, `/p/:slug/board`, `/system/agents`, `/docs/:slug`).
- Mode + last-project persist across reload; Projects segment reopens `/p/:lastSlug` (or `/projects` if none).
- Session header: no ThemePicker popover, no NotifySettings; keeps ScopeSwitcher, HeaderSearch, UsagePopover,
  NewProjectButton, daemon dot, + the new ModeToggle.
- `/settings` page renders Appearance (ThemePickerPanel) + Notifications (NotifySettings) + Auto-approve
  (PermissionPresets, global or note) + Daemon/health + version/about.
- ProjectSettings no longer shows Appearance.
- Session sidebar + project sidebar match the confirmed lists; mobile nav reflects both by construction.
- Vendor-neutral; matches surrounding idioms (mono eyebrow labels, NavLink styling, glyphs).
