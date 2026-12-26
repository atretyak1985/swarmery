// Typed client + hook for the one answer per phase (Go internal/phasestate):
//
//   GET  /api/epics/{taskId}/phases/{phaseId}/state  → 200 PhaseState
//   POST /api/epics/{taskId}/phases/{phaseId}/close  → 200 PhaseState
//   POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/needs/{index}
//        → 200 (the decision row; refetch the state after it)
//
// usePhaseState fetches on mount and on every taskId/phaseId change, and
// refetches on a `plan_updated` frame for this plan (the payload carries no
// phaseId, so every frame for the plan refetches — same granularity
// TerminalBadge's useTerminalSessions already uses) or a socket reconnect.
// `refetch` lets a caller force one after its own write (an answered
// decision, a land, a close) without waiting for the next WS frame.

import { t } from '@lingui/core/macro';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { MOCK } from '../api';
import { apiFetch } from '../lib/dashboardSession';
import { useLiveUpdates } from '../lib/ws';
import { mockApi } from '../mock/data';
import type { PhaseSkipDependents, PhaseSkipRef, PhaseState, PhaseStateDep } from './types';

/** Thrown on a non-2xx close: the server's `error` + `code`, and whatever
 *  extra fields that code carries (branch/base/detail/blocker/state), kept
 *  as a loose bag rather than one field per code. */
export class PhaseCloseError extends Error {
  readonly status: number;
  readonly code: string | undefined;
  readonly fields: Record<string, unknown>;

  constructor(status: number, body: Record<string, unknown>, fallback: string) {
    const msg = typeof body.error === 'string' ? body.error : fallback;
    super(msg);
    this.name = 'PhaseCloseError';
    this.status = status;
    this.code = typeof body.code === 'string' ? body.code : undefined;
    const { error: _error, code: _code, ...fields } = body;
    this.fields = fields;
  }
}

/** A thin shape check on the 200 body — this is a system boundary (an HTTP
 *  response), and an unmatched fetch stub in an unrelated test answering with
 *  its own catch-all body (commonly `[]`, valid for a list endpoint but not
 *  this one) must surface as a load error, not an uncaught `undefined.code`
 *  three components downstream. */
function isPhaseState(v: unknown): v is PhaseState {
  return typeof v === 'object' && v !== null && 'blocker' in v && 'story' in v && 'checks' in v;
}

/** GET /api/epics/{taskId}/phases/{phaseId}/state. Throws Error on a non-2xx
 *  (404 unknown phase) or an OK body that is not a PhaseState. */
export async function fetchPhaseState(taskId: number, phaseId: number): Promise<PhaseState> {
  if (MOCK) return mockApi.phaseState(taskId, phaseId);
  const path = `/api/epics/${String(taskId)}/phases/${String(phaseId)}/state`;
  const res = await apiFetch(path);
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? t`phase state failed (${{ status: res.status }})`);
  }
  const body = (await res.json()) as unknown;
  if (!isPhaseState(body)) throw new Error(t`phase state came back in an unexpected shape`);
  return body;
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/close — the `close-phase` action:
 * deletes the run branch and settles the phase as merged. Throws
 * PhaseCloseError: 409 (`already-running`, `not-landed`, `not-closable`,
 * `remote-branch-exists`, `close-not-settled`), 503 (phase runs not attached).
 *
 * With `as`, closes it as landed through the merged change request it names
 * instead: 400 (not a number or a link into this repository), 409
 * (`change-not-read`, `change-not-merged`, `change-other-base`,
 * `branch-not-landed` — confirm with `dropBranch`).
 */
export async function closePhase(
  taskId: number,
  phaseId: number,
  as?: { changeRequest: string; dropBranch?: boolean },
): Promise<PhaseState> {
  const path = `/api/epics/${String(taskId)}/phases/${String(phaseId)}/close`;
  const res = await apiFetch(
    path,
    as === undefined
      ? { method: 'POST' }
      : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(as) },
  );
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as Record<string, unknown>;
    throw new PhaseCloseError(res.status, body, t`close failed (${{ status: res.status }})`);
  }
  return (await res.json()) as PhaseState;
}

/** Thrown on a non-2xx need mark: the server's `error` + `code`
 *  (`note-required`, `note-too-long`, `need-not-found`, `decision-closed`,
 *  `phase-running`). */
export class MarkNeedError extends Error {
  readonly status: number;
  readonly code: string | undefined;

  constructor(status: number, body: { error?: unknown; code?: unknown }, fallback: string) {
    super(typeof body.error === 'string' && body.error !== '' ? body.error : fallback);
    this.name = 'MarkNeedError';
    this.status = status;
    this.code = typeof body.code === 'string' ? body.code : undefined;
  }
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId}/needs/{index}
 * {note?} — the operator marks one need of an access-error stop done (an
 * operator-check needs the note: what they saw). Idempotent on a need already
 * done; the mark that closes the last need answers the stop access-restored and
 * `retry` becomes the phase's next action. The response is the decision row, not
 * a PhaseState, so the caller refetches the state (the daemon also publishes
 * `plan_updated`). Throws MarkNeedError: 400 `note-required`/`note-too-long`,
 * 404 `need-not-found`, 409 `decision-closed`/`phase-running`.
 */
export async function markNeed(taskId: number, phaseId: number, decisionId: string, index: number, note?: string): Promise<void> {
  const path = `/api/epics/${String(taskId)}/phases/${String(phaseId)}/decisions/${encodeURIComponent(decisionId)}/needs/${String(index)}`;
  const res = await apiFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(note === undefined ? {} : { note }),
  });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: unknown; code?: unknown };
    throw new MarkNeedError(res.status, body, t`marking the step failed (${{ status: res.status }})`);
  }
}

/** A `deps` blocker's dependencies (phasestate.Dep objects). An older daemon
 *  sent a bare list of seqs or names: each becomes a dependency with only its
 *  seq (or its name), and no link or action of its own. */
export function depsOf(params: Record<string, unknown> | undefined): PhaseStateDep[] {
  const raw = params?.deps;
  if (!Array.isArray(raw)) return [];
  return raw.flatMap((d: unknown): PhaseStateDep[] => {
    if (typeof d === 'number') return [{ kind: '', summary: '', seq: d, name: '', code: '', next: '' }];
    if (typeof d === 'string') return d === '' ? [] : [{ kind: '', summary: d, seq: 0, name: d, code: '', next: '' }];
    if (typeof d !== 'object' || d === null) return [];
    const o = d as Partial<PhaseStateDep>;
    return [
      {
        kind: typeof o.kind === 'string' ? o.kind : '',
        summary: typeof o.summary === 'string' ? o.summary : '',
        ...(typeof o.branch === 'string' && o.branch !== '' ? { branch: o.branch } : {}),
        ...(typeof o.commitsAhead === 'number' ? { commitsAhead: o.commitsAhead } : {}),
        ...(typeof o.phaseId === 'number' && o.phaseId > 0 ? { phaseId: o.phaseId } : {}),
        seq: typeof o.seq === 'number' ? o.seq : 0,
        name: typeof o.name === 'string' ? o.name : '',
        code: typeof o.code === 'string' ? o.code : '',
        next: typeof o.next === 'string' ? o.next : '',
      },
    ];
  });
}

/** Thrown on a non-2xx skip or reopen of a skipped phase: the server's `error`
 *  and `code` (`reason-required`, `reason-too-long`, `bad-dependents`,
 *  `phase-running`, `dependents-required`), and — on `dependents-required` —
 *  the direct dependents the D-5 question is about. A 404 with no code is a
 *  daemon without the skip route (`unavailable`). */
export class PhaseSkipError extends Error {
  readonly status: number;
  readonly code: string | undefined;
  readonly dependents: PhaseSkipRef[];

  constructor(status: number, body: { error?: unknown; code?: unknown; dependents?: unknown }, fallback: string) {
    super(typeof body.error === 'string' && body.error !== '' ? body.error : fallback);
    this.name = 'PhaseSkipError';
    this.status = status;
    this.code = typeof body.code === 'string' ? body.code : undefined;
    this.dependents = Array.isArray(body.dependents) ? (body.dependents as PhaseSkipRef[]) : [];
  }

  /** The daemon has no skip route (phase 8 of the block-resolution plan not
   *  merged yet): the control hides itself rather than fail on every click. */
  get unavailable(): boolean {
    return this.status === 404;
  }
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/skip {reason, dependents?} — skip a
 * phase the plan no longer needs: its doc says `Status: Skipped` and its state
 * becomes the single `skipped` blocker. A phase with dependents needs the D-5
 * answer (`release` | `skip-too`); without it the daemon answers 409
 * `dependents-required` listing them. Throws PhaseSkipError.
 */
export async function skipPhase(
  taskId: number,
  phaseId: number,
  body: { reason: string; dependents?: PhaseSkipDependents },
): Promise<void> {
  const path = `/api/epics/${String(taskId)}/phases/${String(phaseId)}/skip`;
  const res = await apiFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: unknown; code?: unknown; dependents?: unknown };
    throw new PhaseSkipError(res.status, data, t`skip failed (${{ status: res.status }})`);
  }
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/reopen {reason} on a skipped phase —
 * puts it back to Pending (only the reason applies to a skipped phase; a defect
 * reopen's criteria/caughtBy do not). Throws PhaseSkipError.
 */
export async function reopenSkippedPhase(taskId: number, phaseId: number, reason: string): Promise<void> {
  const path = `/api/epics/${String(taskId)}/phases/${String(phaseId)}/reopen`;
  const res = await apiFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ reason }),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: unknown; code?: unknown };
    throw new PhaseSkipError(res.status, data, t`reopen failed (${{ status: res.status }})`);
  }
}

export interface PhaseStateResult {
  state: PhaseState | null;
  loading: boolean;
  error: string | null;
  /** Re-fetch now — after an action this hook did not itself cause (a POST
   *  elsewhere on the page, a stale-error retry). */
  refetch: () => void;
}

/** The phase's one answer, kept fresh. A response for a phase the caller has
 *  since left (↑/↓ step navigation while a fetch was in flight) is dropped. */
export function usePhaseState(taskId: number, phaseId: number): PhaseStateResult {
  const [result, setResult] = useState<{ phaseId: number; state: PhaseState | null; error: string | null }>({
    phaseId,
    state: null,
    error: null,
  });
  const [loading, setLoading] = useState(true);
  const latest = useRef<{ phaseId: number; seq: number }>({ phaseId, seq: 0 });

  const load = useCallback((): void => {
    const seq = latest.current.phaseId === phaseId ? latest.current.seq + 1 : 1;
    latest.current = { phaseId, seq };
    setLoading(true);
    fetchPhaseState(taskId, phaseId)
      .then((state) => {
        if (latest.current.phaseId !== phaseId || latest.current.seq !== seq) return;
        setResult({ phaseId, state, error: null });
      })
      .catch((e: unknown) => {
        if (latest.current.phaseId !== phaseId || latest.current.seq !== seq) return;
        setResult({ phaseId, state: null, error: e instanceof Error ? e.message : String(e) });
      })
      .finally(() => {
        if (latest.current.phaseId === phaseId && latest.current.seq === seq) setLoading(false);
      });
  }, [taskId, phaseId]);

  useEffect(() => {
    load();
  }, [load]);

  useLiveUpdates(
    (msg) => {
      if (msg.type === 'plan_updated' && msg.payload.taskId === taskId) load();
    },
    load,
  );

  const current = result.phaseId === phaseId;
  return {
    state: current ? result.state : null,
    loading: current && loading,
    error: current ? result.error : null,
    refetch: load,
  };
}

/** How many /state reads the ledger keeps in flight at once: each one asks git
 *  (the per-phase endpoint folds the repository's half in), so a ten-phase plan
 *  must not fork ten diagnoses at once. */
export const LEDGER_STATE_CONCURRENCY = 3;

/** A burst of `plan_updated` frames (a run ticks, settles, gets reviewed) is
 *  folded into one re-read of the whole ledger, this long after the last one. */
export const LEDGER_STATE_DEBOUNCE_MS = 800;

export interface PhaseStatesResult {
  /** The phases whose state has loaded; a phase that failed to load is absent,
   *  so its row falls back to what the epic DTO alone can say. */
  states: ReadonlyMap<number, PhaseState>;
  /** Re-read one phase's state (after this row's own action), or every one. */
  refetch: (phaseId?: number) => void;
}

/**
 * The one state of each listed phase, for the plan's phase ledger — the same
 * answer each phase's state block reads, so a row offers the block's action.
 * Bounded (LEDGER_STATE_CONCURRENCY reads at once) and coalesced (a burst of
 * `plan_updated` frames for this plan re-reads once, LEDGER_STATE_DEBOUNCE_MS
 * after the last). A state already shown stays until its fresh one arrives, so
 * a re-read never blanks a row; a response older than the newest read of the
 * same phase is dropped.
 */
export function usePhaseStates(taskId: number, phaseIds: readonly number[]): PhaseStatesResult {
  const [byId, setById] = useState<{ taskId: number; states: ReadonlyMap<number, PhaseState> }>({
    taskId,
    states: new Map(),
  });
  const key = phaseIds.join(',');
  const ids = useRef<readonly number[]>(phaseIds);
  ids.current = phaseIds;
  const seqs = useRef(new Map<number, number>());
  const mounted = useRef(true);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      if (timer.current !== null) clearTimeout(timer.current);
    };
  }, []);

  const load = useCallback(
    (which: readonly number[]): void => {
      const queue = [...which];
      const put = (id: number, seq: number, st: PhaseState | null): void => {
        if (!mounted.current || seqs.current.get(id) !== seq) return;
        setById((prev) => {
          const base = prev.taskId === taskId ? prev.states : new Map<number, PhaseState>();
          if (st === null && !base.has(id)) return prev.taskId === taskId ? prev : { taskId, states: base };
          const next = new Map(base);
          if (st === null) next.delete(id);
          else next.set(id, st);
          return { taskId, states: next };
        });
      };
      const worker = async (): Promise<void> => {
        for (let id = queue.shift(); id !== undefined; id = queue.shift()) {
          const seq = (seqs.current.get(id) ?? 0) + 1;
          seqs.current.set(id, seq);
          try {
            put(id, seq, await fetchPhaseState(taskId, id));
          } catch {
            put(id, seq, null);
          }
        }
      };
      const n = Math.min(LEDGER_STATE_CONCURRENCY, queue.length);
      for (let i = 0; i < n; i++) void worker();
    },
    [taskId],
  );

  // `key` stands for the id list's contents: a new array with the same ids
  // (every parent render) must not re-read the whole ledger.
  useEffect(() => {
    load(ids.current);
  }, [load, key]);

  const loadAllSoon = (): void => {
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      timer.current = null;
      load(ids.current);
    }, LEDGER_STATE_DEBOUNCE_MS);
  };
  useLiveUpdates(
    (msg) => {
      if (msg.type === 'plan_updated' && msg.payload.taskId === taskId) loadAllSoon();
    },
    loadAllSoon,
  );

  const refetch = useCallback(
    (phaseId?: number): void => {
      load(phaseId === undefined ? ids.current : [phaseId]);
    },
    [load],
  );
  // Only the phases still asked for: one that left the list (it went `done` while
  // a re-run of it started) is never re-read, so its last answer — often `run` —
  // would otherwise outlive it and offer a Run the daemon refuses as running.
  const states = useMemo((): ReadonlyMap<number, PhaseState> => {
    if (byId.taskId !== taskId) return new Map();
    const wanted = new Set(key === '' ? [] : key.split(',').map(Number));
    if ([...byId.states.keys()].every((id) => wanted.has(id))) return byId.states;
    return new Map([...byId.states].filter(([id]) => wanted.has(id)));
  }, [byId, taskId, key]);
  return { states, refetch };
}
