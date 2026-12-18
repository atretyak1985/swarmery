# step-04 — Global Settings page + route

- **repo/branch:** tools/swarmery/web @ feat/connectors-mcp-page
- **depends on:** step-02 (NotifyPrefsContext) · **estimate:** 75m
- **files:** NEW `src/pages/Settings.tsx`, `src/main.tsx`

## Objective
Add a `/settings` route (session subtree) rendering a global settings page with: Appearance (reuse
`ThemePickerPanel`), Notifications (reuse `NotifySettings`, wired to `NotifyPrefsContext`), Auto-approve
prefs, and Daemon/health + about (version).

## Design
### `src/pages/Settings.tsx`
Reuse existing building blocks. Match the page chrome idiom used by `ProjectSettings.tsx` / hub pages
(`SectionTitle`, `font-display` heading, mono eyebrow). Reuse:
- `ThemePickerPanel` from `../theme/ThemePicker` (Appearance).
- `NotifySettings` from `../components/NotifySettings` + `useNotifyPrefs` from `../lib/notifyPrefsContext`
  (Notifications). Pass `prefs` + `onChange={setPrefs}`.
- `useHealth` + `shortVersion` from `../lib/health` (Daemon/health + version/about).
- Auto-approve: **RESOLVED in pre-mortem** — `PermissionPresets` signature is `{ projectId: number }`
  (verified), so it CANNOT render globally. Do NOT mount it here. Render the `auto-approve` SectionTitle
  followed by a short explanatory note that auto-approve presets are configured per project, e.g. a
  `rounded-xl border border-dashed border-line` note like ProjectSettings' plugins-empty state:
  "Auto-approve presets are configured per project — open a project's Settings to set them." No global
  auto-approve store exists in v1.

Skeleton:
```tsx
import { NotifySettings } from '../components/NotifySettings';
import { ThemePickerPanel } from '../theme/ThemePicker';
import { useNotifyPrefs } from '../lib/notifyPrefsContext';
import { useHealth, shortVersion } from '../lib/health';
import { SectionTitle } from '../components/ui';

export function Settings(): JSX.Element {
  const { prefs, setPrefs } = useNotifyPrefs();
  const { health, unreachable } = useHealth();
  return (
    <div className="px-4 pt-5 pb-10 desk:px-8 desk:pt-7">
      <span className="font-display text-[20px] font-medium tracking-[-0.01em] text-ink">settings</span>

      <SectionTitle>appearance</SectionTitle>
      <ThemePickerPanel />

      <SectionTitle>notifications</SectionTitle>
      {/* NotifySettings is a popover trigger; render it inline here as the control. */}
      <NotifySettings prefs={prefs} onChange={setPrefs} />

      {/* Auto-approve — PermissionPresets requires a projectId, so it is per-project only. */}
      <SectionTitle>auto-approve</SectionTitle>
      <div className="rounded-xl border border-dashed border-line px-3.5 py-4 font-mono text-[11.5px] text-ink-dim">
        auto-approve presets are configured per project — open a project's Settings to set them
      </div>

      <SectionTitle>daemon</SectionTitle>
      <div className="rounded-xl border border-line bg-surface p-3 font-mono text-[11.5px] text-ink-dim">
        {unreachable ? 'daemon unreachable' : 'daemon healthy'}
        {health !== null ? ` · ${shortVersion(health.version)}` : ''}
      </div>
    </div>
  );
}
```
Note: `NotifySettings` today is a popover button ("alerts"). Rendering it inline is acceptable (it still
works as a control). If a flatter inline layout is preferred, that is a polish item; v1 may reuse as-is.

### `main.tsx`
Add the route to the SESSION subtree (children of `<App/>`), e.g. after `retro` / near the other simple
routes. `Settings` is light (no heavy deps) → a plain import is fine, but a lazy import matches the file's
pattern for non-critical pages. Either is acceptable; plain import keeps it simple:
```tsx
import { Settings } from './pages/Settings';
// …
{ path: 'settings', element: <Settings /> },
```
(Place inside the `path: '/'` children array only — NOT the `/p/:slug` subtree; project settings stays at
`/p/:slug/settings`.)

## Acceptance criteria
- [ ] `src/pages/Settings.tsx` exists, exports `Settings`, renders Appearance + Notifications + Auto-approve + Daemon/about sections.
- [ ] `/settings` route added to the session subtree in `main.tsx` (not the project subtree).
- [ ] Notifications section reads/writes prefs via `useNotifyPrefs` (same state as the mounted hook) — toggling persists (`swarmery.notify-prefs`).
- [ ] Appearance section changes theme live (reuses `ThemePickerPanel` → `useTheme` provider).
- [ ] Auto-approve section renders correctly per `PermissionPresets`' real signature (global or explanatory note).
- [ ] `npm run build` passes (tsc + vite), zero type errors.
