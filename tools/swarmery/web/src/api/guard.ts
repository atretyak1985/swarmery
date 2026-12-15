// Typed client for guard decisions (verify-not-trust phase 4): a phase run that
// touched protected paths raises a phase decision the operator answers —
// allow the paths into scope (they join the guard block's `allow:` list) or
// reject. Go: internal/api/phase_decision_answer.go → phaserun.AnswerGuardDecision.

import { MOCK } from '../api';
import type { EpicPhase, GuardSummary, PhaseDecisionRerun } from './types';
import { apiFetch } from '../lib/dashboardSession';

/** The guard decision options (Go phaserun.GuardOptions). */
export type GuardOption = 'allow-add-to-scope' | 'reject';

/** The rerun half of an answer's body, or null when the body carries none. */
function rerunOf(body: unknown): PhaseDecisionRerun | null {
  if (typeof body !== 'object' || body === null || !('rerun' in body)) return null;
  const r = (body as { rerun: unknown }).rerun;
  if (typeof r !== 'object' || r === null || typeof (r as { started?: unknown }).started !== 'boolean') return null;
  return r as PhaseDecisionRerun;
}

/**
 * POST /api/epics/{taskId}/phases/{phaseId}/decisions/{decisionId} — answers the
 * decision. With `rerun` (D-1 "answer and rerun") the daemon starts the phase's
 * run once the answer is recorded, when a run is what the answer leaves next, and
 * resolves to what that did ({started, sessionUuid?, code?, message?}); without
 * it, or from a daemon that predates rerun, it resolves to null. Throws with the
 * server's `error` on any non-2xx (400 unknown option, 404 unknown decision, 409
 * already answered or the phase is running).
 */
export async function answerGuardDecision(
  taskId: number,
  phaseId: number,
  decisionId: string,
  option: string,
  note: string,
  rerun = false,
  paths: readonly string[] = [],
): Promise<PhaseDecisionRerun | null> {
  if (MOCK) return rerun ? { started: true } : null;
  const path = `/api/epics/${String(taskId)}/phases/${String(phaseId)}/decisions/${encodeURIComponent(decisionId)}`;
  const res = await apiFetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    // The flag is sent only when asked, so a plain answer's body stays the one
    // every daemon has always accepted.
    // `paths` likewise only when there are some (allow on a pathless stop).
    body: JSON.stringify({
      option,
      note,
      ...(rerun ? { rerun: true } : {}),
      ...(paths.length > 0 ? { paths } : {}),
    }),
  });
  if (!res.ok) {
    const body = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(body.error ?? `POST ${path} → ${String(res.status)}`);
  }
  if (!rerun) return null;
  return rerunOf(await res.json().catch(() => null));
}

/** answerGuardDecision under its general name: the endpoint answers every
 *  per-phase decision — guard (allow / reject) and review (repeat-review /
 *  accept-as-is, verify-not-trust phase 9) alike. */
export const answerPhaseDecision = answerGuardDecision;

/** The guard check a phase shows: its open decision's (the one the operator must
 *  act on), else its latest review's. */
export function phaseGuard(phase: Pick<EpicPhase, 'guardDecision' | 'reviews'>): GuardSummary | null {
  return phase.guardDecision?.guard ?? phase.reviews?.[0]?.guard ?? null;
}

/** What a guard check found, as the badge shows it. */
export interface GuardFindings {
  changed: string[];
  blocked: number;
  docCopyMismatch: boolean;
  unreadable: boolean;
}

/** The findings of a guard check; null when there are none (or no check). */
export function guardFindings(guard: GuardSummary | null | undefined): GuardFindings | null {
  if (guard == null) return null;
  const f: GuardFindings = {
    changed: guard.protectedChanged ?? [],
    blocked: guard.guardBlocksTotal ?? guard.guardBlocks?.length ?? 0,
    docCopyMismatch: guard.docCopyMismatch === true,
    unreadable: guard.parseError != null,
  };
  return f.changed.length > 0 || f.blocked > 0 || f.docCopyMismatch || f.unreadable ? f : null;
}
