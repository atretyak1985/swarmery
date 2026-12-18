# step-02 — Session header + sidebar rework + NotifyPrefs context

- **repo/branch:** tools/swarmery/web @ feat/connectors-mcp-page
- **depends on:** step-01 · **estimate:** 90m
- **files:** `src/App.tsx`, NEW `src/lib/notifyPrefsContext.tsx`

## Objective
In `AppShell`: mount `ModeToggle` in the header, remove `ThemePicker` popover + `NotifySettings` from the
header (KEEP the `useBrowserNotifications` hook + prefs state, expose via context for `/settings`), and
rework the sidebar `sections` to the confirmed session-mode list with Settings pinned bottom.

## Design
### NotifyPrefs context (`src/lib/notifyPrefsContext.tsx`)
```tsx
import { createContext, useContext } from 'react';
import { DEFAULT_PREFS, type NotifyPrefs } from './notifications';

interface NotifyPrefsValue {
  prefs: NotifyPrefs;
  setPrefs: (next: NotifyPrefs) => void;
}
export const NotifyPrefsContext = createContext<NotifyPrefsValue>({
  prefs: DEFAULT_PREFS,
  setPrefs: () => undefined,
});
export function useNotifyPrefs(): NotifyPrefsValue {
  return useContext(NotifyPrefsContext);
}
```

### `App.tsx` changes
1. **Imports:** remove `ThemePicker`, `NotifySettings` imports IF no longer referenced. Add `ModeToggle` from
   `./components/ModeToggle` and `NotifyPrefsContext` from `./lib/notifyPrefsContext`. Keep `loadPrefs`,
   `useBrowserNotifications`, `NotifyPrefs` (still used for the hook + context).
2. **Keep** `notifyPrefs` state + `useBrowserNotifications(notifyPrefs)` in `AppShell` (unchanged).
3. **Remove the dead tool-nav gating:** delete `hasSerena/hasGraphify/hasArchitecture` state + the
   `fetchTools()` polling `useEffect` + the `SERENA_NAV/GRAPHIFY_NAV/ARCHITECTURE_NAV` consts + the
   `fetchTools` import IF unused elsewhere in the file. (DOCS_NAV stays.)
4. **Header:** wrap the shell's return in `<NotifyPrefsContext.Provider value={{prefs: notifyPrefs, setPrefs: setNotifyPrefs}}>`.
   In the header, insert `<ModeToggle />` BEFORE `<ScopeSwitcher />`. Remove `<ThemePicker />` and the
   `<NotifySettings prefs=… onChange=… />` line. KEEP `<UsagePopover />`, `<NewProjectButton />`, daemon dot.
   The `!MOCK && (<span>…NewProjectButton…</span>)` block: keep `NewProjectButton`, drop `NotifySettings`
   from inside it.
5. **Sidebar `sections`** → replace with:
```ts
const sections: NavSection[] = [
  { label: null, items: [{ to: '/', glyph: '◉', label: 'Overview' }] },
  {
    label: 'Work',
    items: [
      { to: '/sessions', glyph: '❯', label: 'Sessions', ...badgeFor(sessionsToday) },
      { to: '/approvals', glyph: '⧗', label: 'Approvals',
        ...(pendingCount > 0 ? { badge: String(pendingCount), alert: true } : {}) },
      { to: '/routines', glyph: '⟳', label: 'Routines' },
    ],
  },
  {
    label: 'Insights',
    items: [
      { to: '/analytics', glyph: '▦', label: 'Analytics' },
      { to: '/retro', glyph: '↺', label: 'Retro', ...badgeFor(proposedRecs) },
    ],
  },
  {
    label: 'System',
    items: [
      { to: '/system', glyph: '☷', label: 'System', ...badgeFor(insightCount) },
      ...(hasDocs ? [DOCS_NAV] : []),
    ],
  },
];
```
   Note: `Command deck` label text becomes `Overview` (top item, still `to: '/'`). `Projects` item removed;
   whole `Tools` section removed.
6. **Settings pinned bottom:** the desktop sidebar currently maps `sections` in one flow. Add a Settings
   NavLink pinned to the bottom. Simplest approach matching the project sidebar idiom: after the
   `sections.filter(...).map(...)` block inside the `<nav>`, add a bottom-pinned block:
```tsx
<div className="mt-auto flex flex-col gap-0.5 pt-3">
  <NavLink to="/settings" className={/* same item className fn as the section items */}>
    <span className="w-[16px] shrink-0 text-center text-[16px] leading-none" aria-hidden="true">⚙</span>
    <span className="truncate text-[13.5px] font-medium">Settings</span>
  </NavLink>
</div>
```
   Extract the item `className` callback into a local `const navItemClass = ({isActive}) => …` to avoid
   duplicating the long class string between the section items and the Settings link (DRY).
7. **Mobile nav** = `sections.flatMap(s=>s.items)`. Append Settings so it appears on mobile too:
   `const items: NavItem[] = [...sections.flatMap(s=>s.items), { to: '/settings', glyph: '⚙', label: 'Settings' }];`
   Also add `<ModeToggle />` so mode is switchable on mobile — place it in the header (visible < desk).

## Acceptance criteria
- [ ] `src/lib/notifyPrefsContext.tsx` exists with `NotifyPrefsContext` + `useNotifyPrefs`.
- [ ] Header renders `<ModeToggle />` before `<ScopeSwitcher />`; no `ThemePicker`/`NotifySettings` in header.
- [ ] `AppShell` still mounts `useBrowserNotifications(notifyPrefs)`; the shell tree is wrapped in `NotifyPrefsContext.Provider`.
- [ ] Session sidebar shows exactly: Overview · Sessions · Approvals · Routines · Analytics · Retro · System · Docs(cond) · Settings(bottom). No Projects, no global Tools section.
- [ ] Settings pinned to sidebar bottom (`mt-auto`); item className shared (no duplicated class string).
- [ ] Mobile nav includes Settings; ModeToggle visible on mobile.
- [ ] No unused imports/vars (strict TS): `fetchTools`, tool-nav consts, ThemePicker/NotifySettings removed if unreferenced.
- [ ] `npm run build` passes (tsc + vite), zero type errors.
