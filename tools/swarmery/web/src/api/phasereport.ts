// Typed client for the phase-run baseline (Go internal/phasereport, handler
// internal/api/phasereport.go) and the phase reopen ledger (phase_reopen.go).
// The report is bookkeeping, not statistics: every row comes back, however small.

import { t } from '@lingui/core/macro';
import { MOCK } from '../api';
import { apiFetch } from '../lib/dashboardSession';
import { mockApi } from '../mock/data';
import type { PhaseFiles, PhaseFindings, PhaseReopen, ReopenCaughtBy } from './types';

export interface PhaseRunsRow {
  /** Stable key — runs, runs_noop, noop_push_pr, reopens_operator, verifier_class:<c>, review_first_*,
   *  gates_* (reviewer vs verifier on the same tree), reopens_after_* … */
  key: string;
  label: string;
  n: number;
  /** Set on cost rows only. */
  costUsd?: number;
  /** Derived by a heuristic rather than read from a recorded fact. */
  estimated: boolean;
}

export interface PhaseRunsReport {
  /** Inclusive window edges, RFC3339 UTC. */
  from: string;
  to: string;
  rows: PhaseRunsRow[];
  /** Runs that ended in the window with no phase_actuals row — beside the rows, never in them. */
  fallbackRows: { n: number; byOutcome: Record<string, number> };
  notes: string[];
}

export const MOCK_PHASE_RUNS_REPORT: PhaseRunsReport = {
  from: '2026-09-10T00:00:00Z',
  to: '2026-10-09T23:59:59Z',
  rows: [
    { key: 'runs', label: 'phase runs', n: 91, estimated: false },
    { key: 'runs_completed', label: 'completed', n: 18, estimated: false },
    { key: 'runs_partial', label: 'partial', n: 23, estimated: false },
    { key: 'runs_noop', label: 'noop', n: 48, estimated: false },
    { key: 'runs_failed', label: 'failed', n: 2, estimated: false },
    { key: 'noop_push_pr', label: 'noop · waiting on push/PR', n: 16, estimated: true },
    { key: 'noop_manual', label: 'noop · waiting on a manual step', n: 6, estimated: true },
    { key: 'noop_repeat', label: 'noop repeat (same base as the noop before)', n: 15, estimated: false },
    { key: 'noop_cost', label: 'noop cost', n: 48, costUsd: 34.85, estimated: false },
    { key: 'reopens', label: 'reopened phases', n: 1, estimated: false },
    { key: 'reopens_operator', label: 'reopened · caught by operator', n: 1, estimated: false },
    { key: 'review_first', label: 'first reviews of a run', n: 12, estimated: false },
    { key: 'review_first_pass_clean', label: 'first reviews · pass with no findings', n: 7, estimated: false },
    { key: 'gates_paired', label: 'review + verifier on the same tree', n: 9, estimated: false },
    { key: 'gates_review_pass_verify_fail', label: 'same tree · review pass, verifier fail', n: 2, estimated: false },
    { key: 'reopens_after_both_pass', label: 'reopened · after review and verifier both passed', n: 1, estimated: false },
  ],
  fallbackRows: { n: 0, byOutcome: {} },
  notes: [],
};

/** GET /api/phaseruns/report?from=&to= — both YYYY-MM-DD, inclusive. */
export async function fetchPhaseRunsReport(from: string, to: string): Promise<PhaseRunsReport> {
  if (MOCK) return MOCK_PHASE_RUNS_REPORT;
  const params = new URLSearchParams({ from, to });
  const path = `/api/phaseruns/report?${params.toString()}`;
  const res = await apiFetch(path);
  if (!res.ok) throw new Error(await errorText(res, `GET ${path}`));
  return (await res.json()) as PhaseRunsReport;
}

export interface PhaseReopensResp {
  reopens: PhaseReopen[];
  /** The doc's ticked criteria, normalised exactly as the reopen matches them. */
  ticked: string[];
}

export interface PhaseReopenRequest {
  reason: string;
  fixUrl?: string;
  caughtBy: ReopenCaughtBy;
  criteria: string[];
}

function phasePath(taskId: number, phaseId: number, tail: string): string {
  return `/api/epics/${String(taskId)}/phases/${String(phaseId)}/${tail}`;
}

/** GET …/reopens — the phase's reopen history and its ticked criteria. */
export async function fetchPhaseReopens(taskId: number, phaseId: number): Promise<PhaseReopensResp> {
  // i18n-ignore — mock-only fixture criteria
  if (MOCK) return { reopens: [], ticked: ['POST creates a line item', 'DELETE removes it'] };
  const path = phasePath(taskId, phaseId, 'reopens');
  const res = await apiFetch(path);
  if (!res.ok) throw new Error(await errorText(res, `GET ${path}`));
  return (await res.json()) as PhaseReopensResp;
}

/** POST …/reopen — record the reopen and untick the named criteria. */
export async function reopenPhase(
  taskId: number,
  phaseId: number,
  body: PhaseReopenRequest,
): Promise<{ reopen: PhaseReopen; unticked: number }> {
  if (MOCK) {
    return {
      reopen: { id: 1, fixUrl: '', ...body, createdAt: new Date().toISOString() },
      unticked: body.criteria.length,
    };
  }
  const res = await apiFetch(phasePath(taskId, phaseId, 'reopen'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(await errorText(res, t`reopen failed`));
  return (await res.json()) as { reopen: PhaseReopen; unticked: number };
}

/** POST …/verify — grade the phase's run branch again, read-only. No executor
 *  runs; the verdict lands later through the plan's live refresh. A refusal
 *  (verify-off, already-running, plan-running, …) rejects with the server's
 *  own message. */
export async function reverifyPhase(taskId: number, phaseId: number): Promise<{ status: 'verifying' }> {
  if (MOCK) return { status: 'verifying' };
  const res = await apiFetch(phasePath(taskId, phaseId, 'verify'), { method: 'POST' });
  if (!res.ok) throw new Error(await errorText(res, t`verify again failed`));
  return (await res.json()) as { status: 'verifying' };
}

/** POST …/verify/accept — accept the phase's inconclusive verdict without a
 *  re-grade (verify-inconclusive-lifecycle). The verdict itself is unchanged; the
 *  server stamps when and why. 409 when the verdict is not inconclusive or was
 *  already accepted — its message is thrown as is. */
export async function acceptPhaseVerify(
  taskId: number,
  phaseId: number,
  reason: string,
): Promise<{ phaseId: number; verifyAcceptedAt: string; verifyAcceptReason: string }> {
  if (MOCK) return { phaseId, verifyAcceptedAt: new Date().toISOString(), verifyAcceptReason: reason };
  const res = await apiFetch(phasePath(taskId, phaseId, 'verify/accept'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ reason }),
  });
  if (!res.ok) throw new Error(await errorText(res, t`accept without verdict failed`));
  return (await res.json()) as { phaseId: number; verifyAcceptedAt: string; verifyAcceptReason: string };
}

/** POST …/follow-up — merged-before-verdict's own fix: move the named open
 *  criteria (positions in the Criteria tab's own order) into a new phase that
 *  depends on this one; this phase is marked done once it lands. A refusal
 *  (no criteria, an unknown index) throws the server's own message. */
export async function createPhaseFollowUp(
  taskId: number,
  phaseId: number,
  body: { criteria: number[]; reason?: string },
): Promise<{ seq: number; docPath: string; docName: string; moved: string[] }> {
  if (MOCK) return { seq: 0, docPath: '', docName: '', moved: [] };
  const res = await apiFetch(phasePath(taskId, phaseId, 'follow-up'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(await errorText(res, t`creating the follow-up phase failed`));
  return (await res.json()) as { seq: number; docPath: string; docName: string; moved: string[] };
}

/** "Check test-first" — POST …/phases/{id}/tdd-check: run the deterministic test-first
 *  check on a phase that carries no verdict, without a decision to answer (202). A refusal
 *  throws with the server's message (tdd-off, already-running, plan-running, …). */
export async function checkTestFirst(taskId: number, phaseId: number): Promise<{ started: true }> {
  if (MOCK) return { started: true };
  const res = await apiFetch(phasePath(taskId, phaseId, 'tdd-check'), { method: 'POST' });
  if (!res.ok) throw new Error(await errorText(res, t`the test-first check did not start`));
  return (await res.json()) as { started: true };
}

/** The server's `{error}` message when there is one, else `fallback: status`. */
async function errorText(res: Response, fallback: string): Promise<string> {
  try {
    const body = (await res.json()) as { error?: unknown };
    if (typeof body.error === 'string' && body.error !== '') return body.error;
  } catch {
    // not JSON — fall through
  }
  return `${fallback}: ${String(res.status)}`;
}

/** GET …/files — the files the phase's run actually changed (plan phase 5,
 *  D-5), for the Forecast and actual tab's files row. */
export async function fetchPhaseFiles(taskId: number, phaseId: number): Promise<PhaseFiles> {
  if (MOCK) return mockApi.phaseFiles(taskId, phaseId);
  const path = phasePath(taskId, phaseId, 'files');
  const res = await apiFetch(path);
  if (!res.ok) throw new Error(await errorText(res, `GET ${path}`));
  return (await res.json()) as PhaseFiles;
}

/** GET /api/epics/{taskId}/phases/{phaseId}/findings — the doc's review rounds
 *  as data (migration 0123). The epic payload carries the same rounds
 *  (`phase.reviewBlocks`); this is the per-phase read for consumers outside it. */
export async function fetchPhaseFindings(taskId: number, phaseId: number): Promise<PhaseFindings> {
  if (MOCK) return { legacyReview: false, blocks: [] };
  const path = phasePath(taskId, phaseId, 'findings');
  const res = await apiFetch(path);
  if (!res.ok) throw new Error(await errorText(res, `GET ${path}`));
  return (await res.json()) as PhaseFindings;
}
