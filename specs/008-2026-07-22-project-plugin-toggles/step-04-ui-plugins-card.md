# Step 04 — Plugins card on ProjectDetail

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/project-plugin-toggles` · **Depends on:** steps 02–03 (frozen contracts) · **Estimate:** 1.5 h

## Objective

A "plugins" section on `/projects/:id` for managed projects: one row per marketplace plugin with an enable/disable toggle wired to the new endpoints, a locked core row, a next-session hint, and toggles disabled when the daemon fence forbids writes (`canWrite:false`).

## Design

**Files:**
- Modify: `tools/swarmery/web/src/api/types.ts` (contract types — this file is the frozen contract home)
- Modify: `tools/swarmery/web/src/api.ts` (client functions, MOCK dispatch)
- Modify: `tools/swarmery/web/src/mock/data.ts` (fixture for `VITE_MOCK=1`)
- Create: `tools/swarmery/web/src/components/ProjectPlugins.tsx`
- Modify: `tools/swarmery/web/src/pages/ProjectDetail.tsx` (render inside the managed branch, `ProjectDetail.tsx:155-164`)

`api/types.ts` — append:

```ts
/** One row of GET /api/projects/{id}/plugins (marketplace catalog × project state). */
export interface ProjectPluginRow {
  name: string;
  description: string;
  enabled: boolean;
  /** core: toggled via attach/detach, never through the plugins endpoint. */
  locked: boolean;
}

export interface ProjectPluginsResponse {
  marketplaceVersion: string;
  /** Mirrors the PUT fence: SWARMERY_ONBOARD_ROOTS set + path inside the allow-list. */
  canWrite: boolean;
  plugins: ProjectPluginRow[];
}

/** PUT /api/projects/{id}/plugins/{name} result. */
export interface ProjectPluginToggleResponse {
  name: string;
  enabled: boolean;
  changed: boolean;
  backup?: string;
}
```

`api.ts` — append (idioms copied from `detachProject`, `api.ts:128-155`; add the three type names to the existing `import type` block):

```ts
/** GET /api/projects/{id}/plugins — marketplace catalog × enabledPlugins. */
export function fetchProjectPlugins(id: number | string): Promise<ProjectPluginsResponse> {
  if (MOCK) return mockApi.projectPlugins();
  return get(`/api/projects/${encodeURIComponent(id)}/plugins`);
}

/**
 * PUT /api/projects/{id}/plugins/{name} — flip a pack in the project's
 * .claude/settings.json (merge-only, .bak backup on the daemon side). Takes
 * effect in the NEXT Claude Code session. 403 when the daemon write fence is
 * closed; 409 when settings.json is missing/malformed — surfaced inline.
 */
export async function toggleProjectPlugin(
  id: number,
  name: string,
  enabled: boolean,
): Promise<ProjectPluginToggleResponse> {
  if (MOCK) return { name, enabled, changed: true, backup: '.claude/settings.json.bak' };
  const res = await fetch(
    `/api/projects/${String(id)}/plugins/${encodeURIComponent(name)}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ enabled }),
    },
  );
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `toggle failed: ${String(res.status)}`);
  }
  return (await res.json()) as ProjectPluginToggleResponse;
}
```

`mock/data.ts` — add to the `mockApi` object (match its existing method style):

```ts
projectPlugins: (): Promise<ProjectPluginsResponse> =>
  Promise.resolve({
    marketplaceVersion: '1.13.0',
    canWrite: true,
    plugins: [
      { name: 'core', description: 'Vendor-neutral agent-development core.', enabled: true, locked: true },
      { name: 'uav-pack', description: 'UAV/drone domain pack.', enabled: false, locked: false },
      { name: 'lsp-pack', description: 'Semantic code-navigation pack: Serena LSP MCP server.', enabled: true, locked: false },
    ],
  }),
```

`components/ProjectPlugins.tsx`:

```tsx
// Plugins section (/projects/:id, managed projects): the swarmery marketplace
// catalog with per-project enable/disable toggles. Writes edit the project's
// .claude/settings.json via the fenced PUT endpoint and take effect in the
// NEXT Claude Code session; core is locked (attach/detach owns its lifecycle).

import { useCallback, useEffect, useState } from 'react';
import type { ProjectPluginRow, ProjectPluginsResponse } from '../api/types';
import { fetchProjectPlugins, toggleProjectPlugin } from '../api';
import { Card, ErrorBox, Loading, SectionTitle } from './ui';

function ToggleButton({
  row,
  disabled,
  busy,
  onToggle,
}: {
  row: ProjectPluginRow;
  disabled: boolean;
  busy: boolean;
  onToggle: () => void;
}): JSX.Element {
  if (row.locked) {
    return (
      <span
        className="font-mono text-[10px] text-ink-faint"
        title="core is managed via attach/detach"
      >
        via attach/detach
      </span>
    );
  }
  return (
    <button
      type="button"
      disabled={disabled || busy}
      onClick={onToggle}
      title={disabled ? 'read-only — daemon started without SWARMERY_ONBOARD_ROOTS' : undefined}
      className={`rounded-full border px-2.5 py-0.5 font-mono text-[10px] transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${
        row.enabled
          ? 'border-brand/40 bg-brand/10 text-brand hover:bg-brand/20'
          : 'border-line text-ink-faint hover:text-ink'
      }`}
    >
      {busy ? '…' : row.enabled ? 'on' : 'off'}
    </button>
  );
}

export function ProjectPlugins({ projectId }: { projectId: number }): JSX.Element {
  const [data, setData] = useState<ProjectPluginsResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

  const load = useCallback((): void => {
    fetchProjectPlugins(projectId)
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)));
  }, [projectId]);

  useEffect(() => {
    load();
  }, [load]);

  const toggle = (row: ProjectPluginRow): void => {
    setBusy(row.name);
    toggleProjectPlugin(projectId, row.name, !row.enabled)
      .then(() => {
        setError(null);
        load();
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(null));
  };

  return (
    <>
      <SectionTitle>plugins</SectionTitle>
      {error !== null && (
        <div className="mb-2">
          <ErrorBox message={error} onRetry={load} />
        </div>
      )}
      {data === null && error === null ? (
        <Loading label="plugins…" />
      ) : data !== null ? (
        <Card>
          <div className="divide-y divide-line-soft">
            {data.plugins.map((row) => (
              <div
                key={row.name}
                className="flex items-center gap-3 py-1.5 first:pt-0 last:pb-0"
              >
                <span className="font-mono text-[11px] whitespace-nowrap text-ink-2">
                  {row.name}
                </span>
                <span className="min-w-0 flex-1 truncate font-mono text-[10.5px] text-ink-faint">
                  {row.description}
                </span>
                <ToggleButton
                  row={row}
                  disabled={!data.canWrite}
                  busy={busy === row.name}
                  onToggle={() => toggle(row)}
                />
              </div>
            ))}
          </div>
          <div className="mt-2 font-mono text-[10px] text-ink-faint">
            marketplace v{data.marketplaceVersion} · changes take effect in the next Claude Code
            session
          </div>
        </Card>
      ) : null}
    </>
  );
}
```

`pages/ProjectDetail.tsx` — import and render inside the managed branch, after the components block (`ProjectDetail.tsx:155-164`):

```tsx
import { ProjectPlugins } from '../components/ProjectPlugins';
// …
      {managed ? (
        <>
          <SectionTitle>components (local)</SectionTitle>
          <div className="space-y-3.5">
            <ComponentList title="agents" items={components.agents} />
            <ComponentList title="skills" items={components.skills} />
            <ComponentList title="commands" items={components.commands} />
            <ComponentList title="hooks" items={components.hooks} />
          </div>
          <ProjectPlugins projectId={project.id} />
        </>
      ) : (
```

(`project.id` is `number` per the `ProjectMeta`/`projectDTO` contract — pass it straight through.)

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/project-plugin-toggles (steps 01–03 on
the branch; the API contracts are live).

Read first:
- tools/swarmery/web/src/pages/ProjectDetail.tsx (placement + idioms)
- tools/swarmery/web/src/api.ts:1-80,128-160 (client idioms, MOCK dispatch, get<T>)
- tools/swarmery/web/src/api/types.ts (contract file conventions)
- tools/swarmery/web/src/mock/data.ts (mockApi object shape)
- tools/swarmery/web/src/components/ui.tsx (Card/SectionTitle/ErrorBox/Loading props)

Tasks:
1. Append the three types to web/src/api/types.ts exactly as in
   step-04-ui-plugins-card.md.
2. Append fetchProjectPlugins + toggleProjectPlugin to web/src/api.ts (extend the
   import type block) and the projectPlugins fixture to web/src/mock/data.ts,
   matching the surrounding style.
3. Create web/src/components/ProjectPlugins.tsx from the step doc; adjust ONLY
   if ui.tsx component props differ from the usage shown (verify, don't assume).
4. Wire <ProjectPlugins projectId={project.id} /> into the managed branch of
   web/src/pages/ProjectDetail.tsx as shown.
5. Verify: cd tools/swarmery/web && npm run build   (includes tsc --noEmit)
   Expected: build succeeds with zero TS errors.
6. Manual smoke (mock mode, no daemon needed):
     cd tools/swarmery/web && VITE_MOCK=1 npm run dev
   Open a project detail page — plugins card renders 3 rows, core locked,
   toggling uav-pack flips it (mock returns changed:true).
7. Commit:
     git add tools/swarmery/web/src
     git commit -m "feat(swarmery): plugins card with enable/disable toggles on project detail"

Report back: build output tail, what the mock smoke showed, commit hash.
```

## Acceptance criteria

- [ ] `npm run build` green (strict tsc, React 19 / Vite 8).
- [ ] Managed project shows the plugins card; telemetry-only/detached projects do not.
- [ ] core row locked with the attach/detach hint; other rows toggle and the list refreshes from the server after each PUT.
- [ ] `canWrite:false` disables all toggles with the fence tooltip; server errors (403/409) render in the ErrorBox without losing the list.
- [ ] Next-session hint + marketplace version visible under the rows.
- [ ] MOCK mode (`VITE_MOCK=1`) works without a daemon.
