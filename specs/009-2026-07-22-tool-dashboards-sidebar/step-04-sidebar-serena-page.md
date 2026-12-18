# Step 04 — Sidebar items + Serena page

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/tool-dashboards` · **Depends on:** steps 02–03 contracts · **Estimate:** 2 h

## Objective

Conditional «serena» sidebar item (desktop + mobile nav) and a `/serena` page: dropdown of lsp-pack projects, status pill, start/stop button, same-origin iframe of the dashboard, honest not-running/unavailable states. Also lands the shared `/api/tools` client + types that step 05 reuses.

## Design

**Files:**
- Modify: `tools/swarmery/web/src/api/types.ts` — append (shared with step 05):

```ts
/** GET /api/tools — sidebar feed for daemon-managed tool dashboards. */
export interface ToolsSerenaProject {
  id: number;
  slug: string;
  name: string | null;
  state: 'stopped' | 'starting' | 'running' | 'failed';
  dashboardPath: string;
  startedAt: string | null;
  logTail: string[];
  error: string;
}

export interface ToolsGraphifyProject {
  id: number;
  slug: string;
  name: string | null;
  hasViz: boolean;
  hasGraph: boolean;
  builtAt: string | null;
  vizPath: string;
}

export interface ToolsResponse {
  serena: { available: boolean; projects: ToolsSerenaProject[] };
  graphify: { projects: ToolsGraphifyProject[] };
}
```

- Modify: `tools/swarmery/web/src/api.ts` — `fetchTools(): Promise<ToolsResponse>` (GET `/api/tools`, MOCK → `mockApi.tools()`), `serenaStart(id: number)` / `serenaStop(id: number)` (POST, non-OK throws server `{error}` — copy the `toggleProjectPlugin` idiom).
- Modify: `tools/swarmery/web/src/mock/data.ts` — `tools()` fixture: serena available, one project stopped + one running; graphify: one with viz, one `hasViz:false`.
- Create: `tools/swarmery/web/src/pages/Serena.tsx` — the page (below).
- Modify: `tools/swarmery/web/src/App.tsx` — routes + nav. Read how `items` is built; extend it so «serena» (glyph `◎`, label `serena`) and «graphify» (glyph `⬡`, label `graphify`) appear ONLY when the corresponding `/api/tools` list is non-empty. App already polls `/api/health` — add a `fetchTools` load on mount (and 60s interval alongside health if a pattern exists; otherwise once on mount) and thread the two booleans into `items`. Register `<Route path="/serena" element={<Serena />} />` (step 05 adds `/graphify`).

`Serena.tsx` behavior (follow ProjectPlugins.tsx idioms — aliveRef guard, ErrorBox, strict TS):
- Load `fetchTools`; project dropdown over `serena.projects` (label `name ?? slug`), selection in `useState` defaulting to the first `running` project else first entry; keep selection across reloads by id.
- Status row: state pill (`stopped` ink-faint / `starting` amber / `running` green / `failed` red), `startedAt` via `fmtAgo` when present, error text when failed, collapsible `logTail` (`<details>` with mono 10px lines) when not running.
- Button: `start` when stopped/failed, `stop` when starting/running; busy state; on success poll `fetchTools` every 2s until state settles (`running`/`stopped`/`failed`), max 30s.
- Iframe only when `state === 'running'`: `<iframe src={project.dashboardPath} title="Serena dashboard" className="h-[calc(100vh-220px)] w-full rounded-xl border border-line bg-surface" />`.
- Empty states: `serena.available === false` → dashed box «serena binary not found on this machine»; no projects → «no projects with lsp-pack enabled — enable it in a project's plugins card».

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, branch feat/tool-dashboards (steps 01-03 on branch;
API contracts live). Work only inside tools/swarmery/web.

Read first:
- tools/swarmery/web/src/App.tsx (items/nav/routes/health polling — integrate, don't restructure)
- tools/swarmery/web/src/components/ProjectPlugins.tsx (aliveRef, error, styling idioms)
- tools/swarmery/web/src/api.ts + api/types.ts + mock/data.ts (client/type/mock conventions)

Tasks: implement step-04-sidebar-serena-page.md exactly (types → api fns → mock →
Serena.tsx → App.tsx nav+route). Then:
  cd tools/swarmery/web && npm run build   # zero TS errors required
Commit only your touched files:
  git commit -m "feat(swarmery): serena sidebar item + daemon-managed dashboard page"

Report: status, build tail, files, commit hash, how nav conditionality was wired.
```

## Acceptance criteria

- [ ] `npm run build` green; nav items appear/disappear with `/api/tools` content (mock verifies both states).
- [ ] Start/stop drives the fenced endpoints with inline errors; poll settles states without leaking timers (cleanup on unmount).
- [ ] Iframe only for running state, via same-origin `dashboardPath`.
- [ ] Types/client/mock shared cleanly for step 05 (no graphify UI yet beyond the nav stub gated off `graphify.projects`).
