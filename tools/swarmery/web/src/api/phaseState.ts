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
import { useCallback, useEffect, useRef, useState } from 'react';
import { apiFetch } from '../lib/dashboardSession';
import { useLiveUpdates } from '../lib/ws';
import type { PhaseState } from './types';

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
 */
export async function closePhase(taskId: number, phaseId: number): Promise<PhaseState> {
  const path = `/api/epics/${String(taskId)}/phases/${String(phaseId)}/close`;
  const res = await apiFetch(path, { method: 'POST' });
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
