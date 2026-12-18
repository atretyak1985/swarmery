# step-05 — ProjectSettings cleanup (remove global Appearance)

- **repo/branch:** tools/swarmery/web @ feat/connectors-mcp-page
- **depends on:** none (independent; but the global Settings page (step-04) should exist so theme control
  isn't orphaned — coordinate ordering so appearance is reachable somewhere at all times)
- **estimate:** 15m · **files:** `src/pages/ProjectSettings.tsx`

## Objective
Remove app-global concerns (theme/Appearance) from the per-project settings page, leaving only
project-scoped settings (plugins, actions, permission presets).

## Design
In `src/pages/ProjectSettings.tsx`:
1. Remove the `ThemePickerPanel` import (`import { ThemePickerPanel } from '../theme/ThemePicker';`).
2. Remove the Appearance block:
```tsx
{/* Appearance (mode + palette) — app-global, surfaced here … */}
<SectionTitle>appearance</SectionTitle>
<ThemePickerPanel />
```
3. Leave everything else (project path, marketplace, `ProjectPlugins`, `ProjectActions`, `PermissionPresets`)
   intact. `SectionTitle` is still used by the plugins branch, so keep that import.
4. Scan for any OTHER app-global toggle in this file — currently only Appearance qualifies. Permission
   presets are dispatch/approval settings scoped to the project → KEEP.

## Acceptance criteria
- [ ] `ThemePickerPanel` import removed from `ProjectSettings.tsx`.
- [ ] Appearance `SectionTitle` + `<ThemePickerPanel />` removed.
- [ ] Project path, marketplace line, plugins, actions, permission presets all still render.
- [ ] No unused imports remain (strict TS).
- [ ] `npm run build` passes (tsc + vite), zero type errors.
