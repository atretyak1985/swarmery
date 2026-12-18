# Phase 2 — Plans UI rework: detail drawer, status chips, lifecycle controls, live progress

- **Repo:** `/Volumes/Work/swarmery` — `tools/swarmery/web` (React 19 + TS strict + Tailwind 4)
- **Branch:** `feat/plans-lifecycle` (same branch, on top of Phase 1)
- **Depends on:** Phase 1 (new `plan_updated` WS message, `status` field values, lifecycle endpoint)
- **Estimate:** 1 d · confidence HIGH (all changes confined to `Plans.tsx`, `PlanDocDrawer.tsx`, `api.ts`, `types.ts`)

## Objective

Make the Plans page honest and interactive: every phase row is clickable (opens the doc in a preview drawer with interactive checkboxes), phases carry derived status chips (pending / in progress / done / blocked) instead of a bare Activate button, the plan header gets Pause / Resume / Archive / Restore controls plus a status badge, the epic list gets Active / Done / Archived filter tabs, phases are labeled uniformly `Phase N`, and progress updates live via the new `plan_updated` WS message.

## Design

### 1. Types — `web/src/api/types.ts`

- `WSMessageType` union (frozen contract, additive): add `'plan_updated'`.
- `WSMessage` discriminated union: add variant

```typescript
| { type: 'plan_updated'; payload: { taskId: number; projectId: number } }
```

- `Epic.status`: narrow from `string` to `'active' | 'paused' | 'done' | 'archived'` (Phase 1 normalized the server values; `tsc` then enforces exhaustive handling).

### 2. API client — `web/src/api.ts`

Next to `activateEpicPhase` (line ~1246), same fetch/error idiom as its neighbors:

```typescript
export type EpicLifecycleAction = 'pause' | 'resume' | 'archive' | 'restore';

export async function epicLifecycle(
  taskId: number,
  action: EpicLifecycleAction,
): Promise<{ status: Epic['status'] }> {
  const res = await fetch(`/api/epics/${String(taskId)}/lifecycle`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action }),
  });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? `lifecycle ${action} failed (${String(res.status)})`);
  }
  return (await res.json()) as { status: Epic['status'] };
}
```

### 3. Phase status derivation — `web/src/pages/Plans.tsx`

Pure helper (unit-testable, no new server field needed):

```typescript
type PhaseStatus = 'pending' | 'in_progress' | 'done' | 'blocked';

/** Derives a phase's display status from checkbox progress and the dependency gate. */
function phaseStatus(p: EpicPhase, resolvedSeqs: Set<number>): PhaseStatus {
  if (p.checkboxesTotal > 0 && p.checkboxesDone === p.checkboxesTotal) return 'done';
  if (p.dependsOn.some((seq) => !resolvedSeqs.has(seq))) return 'blocked';
  if (p.checkboxesDone > 0 || p.boardColumn === 'in_progress' || p.boardColumn === 'in_review')
    return 'in_progress';
  return 'pending';
}
```

Extend `isResolvedColumn`-based `resolvedSeqs` (Plans.tsx:197-203) so a phase also counts as resolved when its checkboxes are all done (file-driven completion without board activation):

```typescript
if (isResolvedColumn(p.boardColumn) || (p.checkboxesTotal > 0 && p.checkboxesDone === p.checkboxesTotal))
  s.add(p.seq);
```

Chip rendering in the phase row (replaces the bare `#{p.seq}` prefix): label `Phase {p.seq}`, plus one status chip with the app's existing chip idiom (mono 9-10px, bordered, colored: done → green, in_progress → brand, blocked → red/40, pending → ink-faint).

### 4. Row click → preview drawer — `Plans.tsx` + `web/src/workspace/PlanDocDrawer.tsx`

- `PlanDocDrawer` gets an optional `initialMode?: 'preview' | 'edit'` prop (default `'preview'`, current behavior starts in preview already — verify and keep; the prop exists so "edit doc" can jump straight to raw mode).
- The whole phase `<li>` body becomes clickable (`role="button"`, keyboard-accessible: `tabIndex={0}` + Enter/Space handler, `aria-label={`open Phase ${seq} doc`}`) → `onEditDoc(p.docRelPath, `Phase ${p.seq} — ${p.name}`, 'preview')`. The Activate and "edit doc" buttons `stopPropagation()`.
- "edit doc" passes `'edit'` as mode. `onEditDoc` signature gains the mode param; `editDoc` state gains `mode`.

### 5. Plan lifecycle controls + list filters — `Plans.tsx`

- Header (next to the rollup, `EpicDetail` lines 207-219): status badge (`active` → brand, `paused` → yellow, `done` → green, `archived` → ink-faint) + action buttons derived from status:
  - `active` → Pause, Archive
  - `paused` → Resume, Archive
  - `done` → Archive
  - `archived` → Restore
  - Archive asks `window.confirm('Archive this plan? The task folder moves to the archive/ zone.')`; others act immediately. All call `epicLifecycle(taskId, action).then(reload)`, errors land in the existing `actionError` banner, in-flight state disables the buttons (reuse the `busyPhase`-style pattern with a `busyLifecycle: boolean`).
- Epic list: three filter tabs above the list — `Active` (status `active` | `paused`), `Done`, `Archived` — default `Active`; counts in tab labels; selection resets to first epic of the filtered set when the current selection leaves the filter.
- Activate button visibility (rows): render only when `!activated && phaseStatus !== 'done' && (epic.status === 'active')`; the dependency gate keeps disabling it with the existing reason line. Paused/archived/done plans therefore show no Activate buttons at all.

### 6. Live updates — `Plans.tsx` `onMessage` (lines 58-66)

```typescript
if (msg.type !== 'task_updated' && msg.type !== 'plan_updated') return;
if (projectId !== null && msg.payload.projectId !== projectId) return;
reload();
```

(Both payloads carry `projectId`; the discriminated union makes this type-safe.)

### 7. Naming

All user-visible labels say `Phase N` (row prefix, drawer titles, aria-labels). No "step" strings remain in `Plans.tsx`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery (branch feat/plans-lifecycle — Phase 1 daemon work is already on it). Work only under tools/swarmery/web/src/.

Read first:
1. tools/swarmery/web/src/pages/Plans.tsx (whole file — you are reworking it)
2. tools/swarmery/web/src/workspace/PlanDocDrawer.tsx (drawer modes, onChanged refetch)
3. tools/swarmery/web/src/api.ts lines 1230-1310 (epic fetchers — copy their fetch/error idiom)
4. tools/swarmery/web/src/api/types.ts lines 1030-1050 and 1940-1995 (WSMessage union, Epic/EpicPhase)
5. tools/swarmery/web/src/lib/ws.ts (useLiveUpdates contract)
6. tools/swarmery/internal/api/epic_lifecycle.go + docs/ws-protocol.md from Phase 1 (server contract you are consuming)
7. The phase doc you were given — its design section is binding (names: phaseStatus, epicLifecycle, EpicLifecycleAction, initialMode).

Tasks (in order):
1. types.ts: add 'plan_updated' to WSMessageType + the WSMessage variant {taskId, projectId}; narrow Epic.status to 'active'|'paused'|'done'|'archived'.
2. api.ts: add epicLifecycle() per the design snippet.
3. Plans.tsx: phaseStatus() helper + resolvedSeqs extension per design; status chips + "Phase N" labels; clickable, keyboard-accessible phase rows opening the preview drawer; Activate visibility rule; header status badge + Pause/Resume/Archive/Restore with confirm-on-archive and busy state; Active/Done/Archived filter tabs with counts; onMessage handles plan_updated.
4. PlanDocDrawer.tsx: initialMode prop wired from the two call sites.
5. Keep Tailwind class idiom consistent with the file (mono chips, border-line, text-ink-*); keyboard a11y on the new clickable rows is required, not optional.

Verification (run from tools/swarmery/web/):
- npm run build          # includes tsc --noEmit — must be green
- Manual smoke against the live daemon (make dev in tools/swarmery/ if not running): open /p/-Volumes-Work-swarmery/plans and verify: row click opens preview drawer; ticking a checkbox in the drawer moves the row's progress bar without a page reload; tabs filter; Pause flips the badge and hides Activate buttons; Resume restores; Archive moves the plan to the Archived tab; Restore brings it back.

Report back: files touched, tsc/build output, a one-line result per manual smoke check. Then flip the acceptance-criteria checkboxes below to [x] in THIS phase doc for every criterion you verified.
```

## Acceptance criteria

- [x] `WSMessageType` includes `'plan_updated'` with the `{taskId, projectId}` payload variant; `Epic.status` is the 4-value union; `npm run build` (tsc strict) green
- [x] Clicking anywhere on a phase row (mouse or Enter/Space via keyboard) opens `PlanDocDrawer` in preview mode titled `Phase N — <name>`; "edit doc" opens raw edit mode
- [x] Every phase row shows exactly one status chip (pending / in progress / done / blocked) matching the `phaseStatus` rules, and rows are labeled `Phase N` (no `#N`, no "step" strings in `Plans.tsx`)
- [x] Activate renders only on non-done phases of `active` plans; a fully-checkbox-done dependency counts as resolved without board activation
- [x] Header shows the plan status badge and the correct action set per status; Archive asks for confirmation; actions refetch and surface errors in the existing banner <!-- browser pass on the deployed :7777 daemon post-make-install (2026-07-26, Playwright): Pause click → badge active→paused + Pause→Resume swap + Activate buttons hidden, README on disk = "Статус: paused"; Resume → back to active on screen and on disk; Archive click → confirm dialog "Archive this plan? The task folder moves to the archive/ zone.", cancel leaves plan untouched; 0 console errors -->
- [x] Epic list has Active / Done / Archived tabs with counts; archived plans appear only under Archived
- [x] Ticking a checkbox (drawer) or an agent editing a plan file reflects in progress bars without manual reload (via `plan_updated`), verified against the live daemon <!-- browser pass on the deployed :7777 daemon (2026-07-26, Playwright): file edit leg — perl tick on disk at 20:08:04 → header rollup 5/19→6/19 rendered within ~2 s, no reload; revert → back to 5/19 live; drawer leg — checkbox click in PlanDocDrawer → [x] written to the plan file + Acceptance (1/6) + header 6/19 live, untick reverts all three; net-zero on real data -->
