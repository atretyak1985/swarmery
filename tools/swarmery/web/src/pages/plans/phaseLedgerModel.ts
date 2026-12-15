// What one line of the phase ledger says (handoff §6): glyph, stage, the note under
// the name, the cost and the runs. Pure, and built only from what the daemon sends.
// A phase has no cost field and its forecast has no dollars (plan D-5), so its cost
// is the sum of the sessions the daemon grouped under it, and its runs are those
// same sessions.

import { plural, t } from '@lingui/core/macro';
import type { EpicPhase, Session, SessionStatus } from '../../api/types';
import type { GlyphState } from '../../components/place/StateGlyph';
import { offPlanBand, type OffPlanBand } from '../../lib/offPlan';
import { isUnresolvedOutcome, outcomeChipLabel } from './phaseChips';
import { phaseNeedsYou, type PhaseStatus } from './planModel';

export type PhaseStage = 'landed' | 'review' | 'exec' | 'decision' | 'manual' | 'none';

/** A decision holds the phase: a guard stop, a review, or a planning decision. */
export function heldByDecision(p: EpicPhase): boolean {
  return p.decisionHold != null || p.guardDecision != null || p.reviewDecision != null;
}

/** A report that opens by declaring the phase blocked: "**Blocked — …**",
 * "**Status: PHASE BLOCKED — …**", "Заблоковано: …". Only the first line counts —
 * a report that ships work and mentions a blocker further down is not a refusal. */
const BLOCKED_REPORT_RE = /\bblocked\b|заблоковано/i;

/** The executor refused the phase on purpose and wrote why in its Completion
 * Report, and nobody has touched the doc since the run ended.
 *
 * A retry re-runs the SAME doc, so it reaches the same refusal: offering "↻ retry"
 * here sends the operator round a loop that spends a run per lap. The ledger shows
 * the reason instead. An edit to the doc after the run (the operator fixing what
 * the report names) brings the retry back — the doc's mtime against the run's end
 * is the signal, because the executor writes its report before the run ends. */
export function executorBlocked(p: EpicPhase): boolean {
  if (p.runOutcome !== 'noop') return false;
  const first = (p.completionReport ?? '').split('\n').find((l) => l.trim() !== '') ?? '';
  if (!BLOCKED_REPORT_RE.test(first)) return false;
  if (p.docUpdatedAt !== null && p.runEndedAt !== null) {
    return new Date(p.docUpdatedAt).getTime() <= new Date(p.runEndedAt).getTime();
  }
  return true;
}

/** Where the phase is. What waits on the operator outranks everything, because a
 * done phase can still hold an open review decision. */
export function phaseStage(p: EpicPhase, status: PhaseStatus): PhaseStage {
  if (heldByDecision(p)) return 'decision';
  if (phaseNeedsYou(p)) return 'manual';
  if (status === 'done') return 'landed';
  // A merged phase has landed whatever the gate says about its verdict — the
  // stage comes from landing first, same as a phase still moving through
  // pr_open (phase 11: a phase stuck on an unaccepted inconclusive verdict
  // must never fall through to 'exec' and render as "Not started").
  if (
    p.verifyRunning === true ||
    p.landing?.state === 'pushed' ||
    p.landing?.state === 'pr_open' ||
    p.landing?.state === 'merged'
  ) {
    return 'review';
  }
  if (
    p.runState === 'running' ||
    p.executorState === 'running' ||
    status === 'in_progress' ||
    status === 'unverified' ||
    status === 'unreported'
  ) {
    return 'exec';
  }
  return 'none';
}

export function stageLabel(stage: PhaseStage): string {
  switch (stage) {
    case 'landed':
      return t`landed`;
    case 'review':
      return t`review`;
    case 'exec':
      return t`exec`;
    case 'decision':
      return t`decision`;
    case 'manual':
      return t`manual`;
    case 'none':
      return '—';
  }
}

export function phaseGlyph(p: EpicPhase, status: PhaseStatus): GlyphState {
  if (phaseNeedsYou(p)) return 'needs';
  if (p.runState === 'running' || p.verifyRunning === true || p.executorState === 'running') return 'working';
  if (status === 'done') return 'done';
  // Its stage reads review: the run ended, and the work is still moving through
  // landing — including a merge whose verdict the gate has not settled yet
  // (phase 11): that phase has landed and must never read 'pending'.
  if (p.landing?.state === 'pushed' || p.landing?.state === 'pr_open' || p.landing?.state === 'merged') return 'working';
  if (p.runState === 'failed' || p.runOutcome === 'failed') return 'failed';
  if (p.runState === 'blocked' || p.executorState === 'blocked') return 'stopped';
  return 'pending';
}

/** The one line under the phase's name. */
export function phaseNote(
  p: EpicPhase,
  status: PhaseStatus,
  depsUnmet: readonly number[],
  elapsed: string,
  /** The host's word for a change request ("PR"); null until it loads. */
  changeShort: string | null,
): string {
  // A skipped phase has left the plan: it waits on nothing.
  if (p.docStatus === 'skipped') return t`skipped`;
  const guard = p.guardDecision ?? null;
  if (guard !== null) {
    const id = guard.decisionId;
    const trigger = guard.trigger ?? '';
    return trigger === '' ? t`guard stopped the run · ${id}` : t`guard stopped the run · ${id} · ${trigger}`;
  }
  const review = p.reviewDecision ?? null;
  if (review !== null) {
    const id = review.decisionId;
    return t`the review waits on you · ${id}`;
  }
  const held = p.decisionHold?.decisions[0]?.decisionId;
  if (held !== undefined) return t`waits on decision ${held}`;
  if (phaseNeedsYou(p)) {
    const manual = p.manualOpen;
    return plural(manual, {
      one: '# criterion [MANUAL] — only you can close it',
      few: '# criteria [MANUAL] — only you can close them',
      many: '# criteria [MANUAL] — only you can close them',
      other: '# criteria [MANUAL] — only you can close them',
    });
  }
  if (p.runState === 'running') return elapsed === '' ? t`running` : t`running · ${elapsed}`;
  if (p.verifyRunning === true) return t`verifying`;
  if (p.executorState === 'running') {
    const done = String(p.checkboxesDone);
    const total = String(p.checkboxesTotal);
    return t`the plan run is on it · ${done} of ${total} criteria`;
  }
  if (p.executorState === 'blocked') return t`blocked · the reason is in the phase doc's Status line`;
  if (status === 'done') {
    const number = p.landing?.prNumber ?? null;
    const change = changeShort === null ? `#${String(number)}` : `${changeShort} #${String(number)}`;
    const landed = number === null ? t`landed` : t`landed · ${change}`;
    const back = p.reopens?.length ?? 0;
    if (back === 0) return landed;
    const again = plural(back, {
      one: 'came back once',
      few: 'came back # times',
      many: 'came back # times',
      other: 'came back # times',
    });
    return `${landed} · ${again}`;
  }
  // Before the run outcome: with every criterion ticked, a run that ticked nothing
  // is not "no progress" — what is missing is the verdict or the report.
  if (status === 'unverified')
    return p.verifyVerdict === 'inconclusive' ? t`verification could not conclude` : t`the verification never landed`;
  if (status === 'unreported') return t`no completion report`;
  if (isUnresolvedOutcome(p.runOutcome)) return outcomeChipLabel(p, p.runOutcome);
  if (depsUnmet.length > 0) {
    const deps = depsUnmet.join(', ');
    return t`starts when ${deps} lands`;
  }
  if (status === 'in_progress') {
    const done = String(p.checkboxesDone);
    return plural(p.checkboxesTotal, {
      one: `${done} of # criterion`,
      few: `${done} of # criteria`,
      many: `${done} of # criteria`,
      other: `${done} of # criteria`,
    });
  }
  return t`not started`;
}

/** The phase header's state sentence (D-16): a dot and a lead word in the state's
 * colour, then the ledger's own note. Held by the phase's glyph, same as the list
 * row, so the header can never disagree with the ledger about where a phase stands. */
export function phaseStateLine(
  p: EpicPhase,
  status: PhaseStatus,
  depsUnmet: readonly number[],
  note: string,
): { state: GlyphState; lead: string; rest: string } {
  const state = phaseGlyph(p, status);
  if (state === 'needs') {
    if (heldByDecision(p)) {
      return {
        state,
        lead: p.guardDecision != null ? t`Stopped by the guard` : t`Waiting for your decision`,
        rest: t`${note}. The run is paused until you answer.`,
      };
    }
    return { state, lead: t`Waiting for your check`, rest: t`every automatic criterion is green; ${note}.` };
  }
  if (state === 'working') {
    return { state, lead: phaseStage(p, status) === 'review' ? t`In review` : t`Executing`, rest: `${note}.` };
  }
  if (state === 'done') return { state, lead: t`Landed`, rest: `${note}.` };
  if (state === 'failed') return { state, lead: t`Failed`, rest: `${note}.` };
  if (state === 'stopped') return { state, lead: t`Stopped`, rest: `${note}.` };
  return {
    state,
    lead: t`Not started`,
    rest: depsUnmet.length > 0 ? `${note}.` : status === 'pending' ? t`ready to run.` : `${note}.`,
  };
}

/** The sessions the daemon grouped under this phase, oldest first. */
export function phaseRuns(sessions: readonly Session[] | null, phaseId: number): Session[] {
  return (sessions ?? [])
    .filter((s) => s.planGroup?.role === 'phase' && s.planGroup.phaseId === phaseId)
    .sort((a, b) => a.startedAt.localeCompare(b.startedAt));
}

/** What the phase's runs cost, or null while none of them is priced. */
export function phaseCost(runs: readonly Session[]): number | null {
  const priced = runs.flatMap((s) => (s.costUsd == null ? [] : [s.costUsd]));
  return priced.length === 0 ? null : priced.reduce((sum, c) => sum + c, 0);
}

/** The bar's tone: a verdict only where the daemon has one (off-plan band), and
 * neutral otherwise, because no dollar forecast exists to compare with. */
export function phaseCostBand(p: EpicPhase): OffPlanBand | null {
  return p.surprise == null ? null : offPlanBand(p.surprise.index);
}

const SESSION_GLYPH: Record<SessionStatus, GlyphState> = {
  active: 'working',
  waiting_approval: 'needs',
  awaiting_reply: 'needs',
  idle: 'pending',
  completed: 'done',
  killed: 'stopped',
};

export function sessionGlyph(status: SessionStatus): GlyphState {
  return SESSION_GLYPH[status];
}
