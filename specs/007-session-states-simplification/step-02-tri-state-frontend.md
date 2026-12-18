# Step 02 — Tri-state model + Stop button in the web UI

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/swarmery-session-tri-state` · **Depends on:** step 01 (`/stop` endpoint) · **Estimate:** 3–4 h

## Objective

One shared helper derives **running / stuck / done** from existing DTO fields; SessionCard chips speak that language (`working · <age>` / `stuck · quiet <duration>` / `done`); the misleading `stale` ProcBadge kind disappears; a Stop button (graceful, → completed) joins Kill.

## Read first

- `tools/swarmery/web/src/components/SessionCard.tsx` — `CANVAS_TONE`/`CANVAS_LABEL`/`CANVAS_CHIP_STYLE`/`RowDot`/`RowChip`/`chipSuffix` (lines 23-88) and both render paths (stacked card + flat row)
- `tools/swarmery/web/src/components/KillButton.tsx` — `killSlotKind` + confirm-flow pattern to mirror
- `tools/swarmery/web/src/components/ProcBadge.tsx` — `stale` kind to remove
- `tools/swarmery/web/src/api.ts:440-453` — `killSession` (pattern for `stopSession`)
- `tools/swarmery/web/src/lib/format.ts:61` — `fmtSpan(startIso, endIso|null)` (null end = "until now")

## Steps

- [ ] **1. Create the helper** — new file `tools/swarmery/web/src/lib/sessionState.ts`:

```ts
import { useEffect, useState } from 'react';
import type { Session } from '../api/types';

/** Simplified visible state: the whole UI speaks only these three. */
export type SessionState = 'running' | 'stuck' | 'done';

/** Quiet time after which an alive-but-silent session counts as stuck.
 * Matches the server's idle→completed threshold (ingest.DefaultThresholds: 30 min). */
export const STUCK_AFTER_MS = 30 * 60_000;

const ALIVE = new Set(['running', 'orphaned']);

/**
 * Collapse status × procState × quiet-time into the tri-state.
 * INVARIANT this leans on: `endedAt` is "last transcript activity" — ingest
 * advances it on every batch (internal/ingest/ingest.go), even for live rows —
 * so `nowMs - endedAt` is how long the session has been silent.
 */
export function sessionState(s: Session, nowMs: number): SessionState {
  if (s.status === 'completed' || s.status === 'killed') return 'done';
  if (s.status === 'active' || s.status === 'waiting_approval') return 'running';
  // idle — decide by quiet time + process liveness
  const quiet = nowMs - Date.parse(s.endedAt ?? s.startedAt);
  if (quiet < STUCK_AFTER_MS) return 'running';
  return s.procState != null && ALIVE.has(s.procState) ? 'stuck' : 'done';
}

/** Re-render tick so `stuck` appears without a WS event at the 30-min boundary. */
export function useNowMs(intervalMs = 30_000): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => window.clearInterval(id);
  }, [intervalMs]);
  return now;
}
```

- [ ] **2. Verify types compile**

Run: `cd tools/swarmery/web && npx tsc --noEmit`
Expected: clean (helper compiles against `Session` from `api/types`).

- [ ] **3. API client** — `tools/swarmery/web/src/api.ts`, directly below `killSession`:

```ts
/** POST /api/sessions/{id}/stop — graceful SIGTERM; the session is recorded
 * as 'completed' (not 'killed'). Works even when no PID is known. */
export async function stopSession(id: number): Promise<void> {
  if (MOCK) return; // no-op in mock mode
  const res = await fetch(`/api/sessions/${String(id)}/stop`, { method: 'POST' });
  if (!res.ok) {
    const data = await res.json().catch(() => ({})) as { error?: string };
    throw new Error(data.error ?? `stop failed: ${String(res.status)}`);
  }
}
```

- [ ] **4. StopButton** — new file `tools/swarmery/web/src/components/StopButton.tsx` (mirrors KillButton's confirm flow; amber accent, not red):

```tsx
import { useState, type MouseEvent } from 'react';
import { stopSession } from '../api';
import type { Session } from '../api/types';

/**
 * Graceful stop: SIGTERM (server escalates to SIGKILL after the grace period)
 * and the row is recorded as 'completed', not 'killed'. Unlike Kill it needs
 * no PID — a zombie row can always be closed out.
 */
export function StopButton({ session }: { session: Session }): JSX.Element {
  const [confirming, setConfirming] = useState(false);
  const [stopping, setStopping] = useState(false);

  const halt = (e: MouseEvent): void => { e.stopPropagation(); };

  const doStop = async (): Promise<void> => {
    setStopping(true);
    setConfirming(false);
    try {
      await stopSession(session.id);
    } catch (err) {
      console.error('stop failed', err);
    } finally {
      setStopping(false);
    }
  };

  if (confirming) {
    const label = session.gitBranch ?? session.sessionUuid.slice(0, 8);
    return (
      <span className="flex items-center gap-1.5" onClick={halt}>
        <span className="font-mono text-[10.5px] text-ink-dim">Stop {label} and mark done?</span>
        <button
          type="button"
          disabled={stopping}
          onClick={(e) => { halt(e); void doStop(); }}
          className="rounded border border-amber/50 bg-amber/10 px-2 py-0.5 font-mono text-[10.5px] font-medium text-amber transition-colors hover:bg-amber/20 disabled:opacity-50"
        >
          {stopping ? 'stopping…' : 'Confirm'}
        </button>
        <button
          type="button"
          onClick={(e) => { halt(e); setConfirming(false); }}
          className="font-mono text-[10.5px] text-ink-dim hover:text-ink"
        >
          Cancel
        </button>
      </span>
    );
  }

  return (
    <button
      type="button"
      onClick={(e) => { halt(e); setConfirming(true); }}
      className="rounded border border-ink-dim/30 px-2 py-0.5 font-mono text-[10.5px] font-medium text-ink-dim transition-colors hover:border-amber/40 hover:text-amber"
    >
      Stop
    </button>
  );
}
```

- [ ] **5. SessionCard rework** — `tools/swarmery/web/src/components/SessionCard.tsx`:

Replace the status-keyed tone maps (lines 27-61) with state-derived ones. Keep `waiting` as a display nuance of `running` (hiding a mid-approval session would be a regression — same reasoning as the existing comment):

```ts
import { sessionState, type SessionState } from '../lib/sessionState';

type CanvasTone = 'active' | 'waiting' | 'stuck' | 'error' | 'done';

/** Tri-state → tone; waiting_approval and killed stay visible as nuances. */
function toneOf(s: Session, nowMs: number): CanvasTone {
  if (s.status === 'waiting_approval') return 'waiting';
  const state: SessionState = sessionState(s, nowMs);
  if (state === 'running') return 'active';
  if (state === 'stuck') return 'stuck';
  return s.status === 'killed' ? 'error' : 'done';
}

const CANVAS_LABEL: Record<CanvasTone, string> = {
  active: 'working',
  waiting: 'waiting',
  stuck: 'stuck',
  error: 'killed',
  done: 'done',
};

const CANVAS_CHIP_STYLE: Record<CanvasTone, string> = {
  active: 'border-green/40 text-green',
  waiting: 'border-amber/40 text-amber',
  stuck: 'border-amber/40 text-amber',
  error: 'border-red/40 text-red',
  done: 'border-line-strong text-ink-dim',
};
```

Chip suffix: stuck shows **quiet time**, not session age (this kills the misleading `working · 17 h 32 min`):

```ts
function chipSuffix(session: Session, tone: CanvasTone): string {
  if (tone === 'stuck') {
    return `quiet ${fmtSpan(session.endedAt ?? session.startedAt, null)}`;
  }
  return fmtSpan(session.startedAt, session.endedAt);
}
```

Wire-up inside the component: `const nowMs = useNowMs();` then `const tone = toneOf(session, nowMs);` and pass `tone` everywhere `CANVAS_TONE[session.status]` / `NOW_STATUSES.has(...)` was used (`RowDot`, `RowChip`, chip style, `liveNow` becomes `tone === 'active' || tone === 'waiting'`). `RowChip` renders `label · suffix` for `active | stuck | error` tones. Update `CARD_BORDERS` lookup to key off tone: `active` → green hairline, `waiting`/`stuck` → amber.

Action slot (where `KillButton` renders today): 

```tsx
{tone === 'stuck' && killSlotKind(session) === 'killable'
  ? <KillButton session={session} />
  : (tone === 'active' || tone === 'waiting' || tone === 'stuck')
    ? <StopButton session={session} />
    : <KillButton session={session} /> /* keeps the existing 'exited' tag for done rows */}
```

- [ ] **6. ProcBadge** — `tools/swarmery/web/src/components/ProcBadge.tsx`: delete the `stale` kind — remove `'stale'` from `BadgeKind`, the `if (session.status === 'idle' && session.procState === 'running') return 'stale';` line, and its style entry. `orphaned`/`dead` badges stay.

- [ ] **7. Typecheck + build**

Run: `cd tools/swarmery/web && npm run build`
Expected: `tsc --noEmit` clean, vite build succeeds.

- [ ] **8. Manual verification against the live daemon**

Run `make dev` (or rebuild), open http://localhost:7777/sessions and confirm:
- an actively-typing session → green `working · <age>`;
- an open-but-quiet-30-min terminal → amber `stuck · quiet <duration>` with Kill;
- Stop on a running session → row flips to `done` without reload;
- no yellow `stale` badges anywhere.

- [ ] **9. Commit**

```bash
git add tools/swarmery/web/src/lib/sessionState.ts tools/swarmery/web/src/components/StopButton.tsx \
  tools/swarmery/web/src/components/SessionCard.tsx tools/swarmery/web/src/components/ProcBadge.tsx \
  tools/swarmery/web/src/api.ts
git commit -m "feat(swarmery-web): tri-state session model (running/stuck/done) + graceful Stop"
```

## Copy-paste agent prompt

```
Repo /Volumes/Work/swarmery, branch feat/swarmery-session-tri-state (step-01 already on it).

Read first: tools/swarmery/web/src/components/SessionCard.tsx (whole file),
KillButton.tsx, ProcBadge.tsx, api.ts:440-453, lib/format.ts:61.

Task: implement the 9 checkbox steps in
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/21/session-states-simplification/plan/step-02-tri-state-frontend.md
— exact code for the new files is in the doc; SessionCard edits must keep both
render paths (stacked card AND flat row) consistent.

Verify: cd tools/swarmery/web && npm run build (tsc clean + vite ok), then the
manual checklist in step 8 against localhost:7777.
Report back: build output tail, what each of the 4 manual checks showed, commit hash.
```

## Acceptance criteria

- [ ] `npm run build` green (strict tsc)
- [ ] Grep proof the old model is gone: `grep -rn "stale" web/src/components/ProcBadge.tsx` → no `stale` kind; `grep -n "CANVAS_TONE" web/src/components/SessionCard.tsx` → no status-keyed map
- [ ] All 4 manual checks in step 8 pass on :7777
- [ ] Stop on a PID-less zombie session succeeds (row → done) — the case old Kill 409'd on
