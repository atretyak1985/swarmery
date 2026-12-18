# step-01 — ModeToggle component + lastProject persistence

- **repo/branch:** tools/swarmery/web @ feat/connectors-mcp-page
- **depends on:** none · **estimate:** 45m
- **files:** NEW `src/lib/lastProject.ts`, NEW `src/components/ModeToggle.tsx`

## Objective
Provide (a) a guarded localStorage helper for the last-visited project slug, and (b) the accessible
`[ Sessions | Projects ]` segmented header control, rendered in both shells' headers.

## Design
### `src/lib/lastProject.ts`
Mirror the `scope.tsx` try/catch idiom. Key `swarmery.lastProject`.
```ts
const KEY = 'swarmery.lastProject';
export function loadLastProject(): string | null {
  try {
    const v = window.localStorage.getItem(KEY);
    return v !== null && v !== '' ? v : null;
  } catch {
    return null;
  }
}
export function saveLastProject(slug: string): void {
  try {
    if (slug !== '') window.localStorage.setItem(KEY, slug);
  } catch {
    // storage disabled — ignore, in-memory nav still works this session
  }
}
```

### `src/components/ModeToggle.tsx`
Two `NavLink`s in a labeled group. Active state = MODE (`pathname.startsWith('/p/')`), NOT NavLink default
matching. `aria-current="page"` on the active-mode segment. Projects target = `/p/:lastSlug` or `/projects`.
Match the header control visual language (segmented pill like `ThemePicker`'s ModeSegments container, but
links). Use the existing token classes (`border-line-strong`, `bg-field`, `bg-surface2`, `text-brand`,
`text-ink-dim`, mono font sizing).
```tsx
import { NavLink, useLocation } from 'react-router-dom';
import { loadLastProject } from '../lib/lastProject';

export function ModeToggle(): JSX.Element {
  const { pathname } = useLocation();
  const projectMode = pathname.startsWith('/p/');
  const last = loadLastProject();
  const projectsTo = last !== null ? `/p/${last}` : '/projects';
  const seg = (active: boolean): string =>
    `flex items-center gap-1.5 rounded-[7px] px-2.5 py-1 font-mono text-[11px] font-semibold transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand ${
      active ? 'bg-surface2 text-ink' : 'text-ink-dim hover:text-ink'
    }`;
  return (
    <div
      role="group"
      aria-label="platform mode"
      className="flex shrink-0 gap-1 rounded-lg border border-line-strong bg-field p-0.5"
    >
      <NavLink
        to="/"
        aria-current={projectMode ? undefined : 'page'}
        className={() => seg(!projectMode)}
      >
        Sessions
      </NavLink>
      <NavLink
        to={projectsTo}
        aria-current={projectMode ? 'page' : undefined}
        className={() => seg(projectMode)}
      >
        Projects
      </NavLink>
    </div>
  );
}
```
Note: the `className` callback ignores NavLink's own `isActive` and uses the mode boolean, so "Sessions"
is not falsely active on `/sessions` and "Projects" is active across all `/p/:slug/*` sub-pages.

## Acceptance criteria
- [ ] `src/lib/lastProject.ts` exists with `loadLastProject`/`saveLastProject`, try/catch guarded, key `swarmery.lastProject`.
- [ ] `src/components/ModeToggle.tsx` exists, exports `ModeToggle`, renders `role="group"` + two `NavLink`s.
- [ ] Active-mode segment carries `aria-current="page"`; the other has it unset.
- [ ] Active styling derives from `pathname.startsWith('/p/')`, not NavLink default matching.
- [ ] Projects link points to `/p/:lastSlug` when a slug is stored, else `/projects`.
- [ ] `npm run build` still passes (component compiles; not yet mounted).
