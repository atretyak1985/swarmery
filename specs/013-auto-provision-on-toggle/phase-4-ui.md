# Phase 4 — UI: provision progress on the Architecture page

**Repo:** `/Volumes/Work/swarmery/tools/swarmery/web` | **Branch:** `feat/auto-provision-on-toggle` | **Depends on:** Phase 3 (DTO shape) | **Estimate:** 0.5 d

**Objective:** While a provision job is active, the Architecture page shows a progress pill (state + last line) and settle-polls until it finishes; on `failed` it shows the error; on `done`/`skipped` the existing `hasMap` iframe renders. Reuses the Serena settle-poll idiom — no WS changes.

**Read first:** `web/src/pages/Architecture.tsx` (current page), `web/src/pages/Serena.tsx` (`SETTLE_POLL_MS`, `pollUntilSettled` polling loop + state pill classes), `web/src/api/types.ts` (`ArchitectureProject`), `web/src/mock/data.ts`.

## Task 1: Types + mock

**Files:** Modify `web/src/api/types.ts`, `web/src/mock/data.ts`

- [ ] **Step 1: Types.** Add next to `ArchitectureProject`:

```ts
export interface ProvisionState {
  state: 'pending' | 'installing' | 'generating' | 'installed' | 'done' | 'skipped' | 'failed';
  lastLine: string;
  error: string;
}
```
Add `provision: ProvisionState | null;` to `ArchitectureProject`.

- [ ] **Step 2: Mock.** In `mock/data.ts` set `provision: null` on existing architecture mock entries, and add one entry with `provision: { state: 'generating', lastLine: 'running architecture-map', error: '' }` and `hasMap: false` so the progress UI is visible in mock mode.
- [ ] **Step 3:** `npm run build` green (tsc). Commit: `feat(swarmery): ProvisionState type + mock`

## Task 2: Progress rendering + settle-poll

**Files:** Modify `web/src/pages/Architecture.tsx`

- [ ] **Step 1: Add active-state polling.** Define, near the top of the module:

```tsx
const ACTIVE_STATES = new Set(['pending', 'installing', 'generating']);
const POLL_MS = 3_000;
```
In the component, after `const projects = ...` and `const project = ...`, add an effect that re-fetches while any project has an active provision (mirror Serena's interval-until-settled; keep the existing `aliveRef` guard):

```tsx
useEffect(() => {
  const active = projects.some((p) => p.provision && ACTIVE_STATES.has(p.provision.state));
  if (!active) return;
  const t = setInterval(load, POLL_MS);
  return () => clearInterval(t);
}, [projects, load]);
```

- [ ] **Step 2: Render the pill + body branch.** In the selected-project block, before the `project.hasMap ? <iframe> : <Empty>` decision, show provision status when present. Replace the info-row/body region so it reads:
  - if `project.provision && ACTIVE_STATES.has(project.provision.state)` → a pill (reuse Serena's pill classes) showing the state + `lastLine`, e.g. `⟳ generating — running architecture-map`, and NO iframe/empty yet.
  - else if `project.provision?.state === 'failed'` → an `ErrorBox`-style block with `project.provision.error` and a hint ("toggle the pack off/on to retry, or run /architecture-map manually").
  - else fall through to the existing `hasMap ? iframe : empty` logic.

```tsx
{project.provision && ACTIVE_STATES.has(project.provision.state) ? (
  <div className="mt-3">
    <span className="font-mono text-[12px] text-amber">
      ⟳ {project.provision.state}
      {project.provision.lastLine ? ` — ${project.provision.lastLine}` : ''}
    </span>
  </div>
) : project.provision?.state === 'failed' ? (
  <div className="mt-3">
    <ErrorBox message={project.provision.error || 'provision failed'} onRetry={load} />
  </div>
) : project.hasMap ? (
  <div className="mt-3">
    <iframe
      key={project.id}
      src={project.mapPath}
      title="Architecture map"
      className="h-[calc(100vh-180px)] w-full rounded-xl border border-line bg-surface"
    />
  </div>
) : (
  <div className="mt-3">
    <Empty>no map yet — enabling architecture-pack generates it automatically</Empty>
  </div>
)}
```

(Use the repo's real token classes — check `text-amber`/`ErrorBox` usage in `Serena.tsx`; adapt class names, not the branching.)

- [ ] **Step 3:** `npm run build` green; eyeball in mock mode (`npm run dev` or the mock flag) that the generating pill shows and a failed job shows the error. Commit: `feat(swarmery): architecture page shows provision progress + polls until settled`

## Task 3: Manual verification note

- [ ] **Step 1:** After the branch is built + the daemon installed (deploy step, human-gated), the end-to-end check: toggle `architecture-pack` OFF then ON for a small project in the dashboard → the Architecture page shows `installing` → `generating` → the map renders, with no terminal steps. This is the DoD acceptance and is run at deploy time, not in CI.

## Acceptance criteria

- [ ] `ProvisionState` type + mock entry; `npm run build` (tsc) green.
- [ ] Active job → progress pill + 3s polling until settled; `failed` → error block; `done`/`skipped` → existing map/empty behavior.
- [ ] No changes to the WS bus; polling only.
