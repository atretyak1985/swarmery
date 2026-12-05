// The one block above a phase's tabs (plan phase 5): why it is stuck, the one
// next action, what the agent did last, and how the checks ended. Replaces
// three things that used to disagree — the Runs tab, the Review tab, and the
// "why it did not move" diagnosis window — with the one answer
// GET …/phases/{id}/state already derives (Go internal/phasestate).
//
// A decision-open blocker renders its question and one button per option
// right here (no modal — picking an option IS the confirmation); every other
// confirmable action (run, retry, push-pr, open-pr, close-phase) opens
// PhaseActionModal. merge-pr is a link off the dashboard, manual-tick just
// switches to the Criteria tab, and wait is a disabled control naming what it
// waits on next to it, not only by color.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { answerPhaseDecision } from '../../api/guard';
import type { EpicPhase, PhaseStateOption, PhaseVerifyVerdict, ProviderTerms, Session } from '../../api/types';
import { usePhaseState } from '../../api/phaseState';
import { Loading } from '../../components/ui';
import { fmtAgo } from '../../lib/format';
import { safeHref } from '../../lib/safeHref';
import { useSessionHref } from '../../lib/sessionHref';
import { isConfirmableAction, PhaseActionModal } from './PhaseActionModal';
import { NEUTRAL_TERMS } from './landingModel';
import { phaseRuns } from './phaseLedgerModel';
import { RunRow, runSpan } from './PhaseLedger';
import {
  actionLabel,
  blockerShortLabel,
  blockerTitle,
  isRunNote,
  optionConsequence,
  optionLabel,
  paramStr,
  waitText,
} from './phaseStateCopy';
import type { PhaseDetailTab } from './plansTarget';
import { ReviewFindings } from './ReviewFindings';
import { DOT, Row, type RowTone } from './ReviewStateLedger';
import { VerifyVerdictChip } from './VerifyVerdictChip';

const BLOCKER_TONE: Record<string, RowTone> = {
  done: 'success',
  'verify-failed': 'danger',
  'branch-conflict': 'danger',
  'decision-open': 'warn',
  'manual-open': 'warn',
  'not-pushed': 'warn',
};

const VERDICT_TONE: Record<PhaseVerifyVerdict | '', RowTone> = {
  pass: 'success',
  fail: 'danger',
  inconclusive: 'warn',
  '': 'neutral',
};

function verdictStatus(v: PhaseVerifyVerdict | '', detail: string): JSX.Element {
  return <VerifyVerdictChip verdict={v === '' ? null : v} detail={detail === '' ? null : detail} />;
}

/** The decision's question and one button per option — answering IS the
 *  confirmation, so this never opens a modal. */
function DecisionAnswer({
  taskId,
  phaseId,
  decisionId,
  options,
  onAnswered,
}: {
  taskId: number;
  phaseId: number;
  decisionId: string;
  options: readonly PhaseStateOption[];
  onAnswered: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const answer = (optionId: string): void => {
    setBusy(optionId);
    setError(null);
    answerPhaseDecision(taskId, phaseId, decisionId, optionId, '')
      .then(() => onAnswered())
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(null));
  };
  return (
    <div className="mt-2 flex flex-wrap items-center gap-1.5">
      {options.map((o) => {
        const consequence = optionConsequence(o);
        return (
          <button
            key={o.id}
            type="button"
            disabled={busy !== null}
            onClick={() => answer(o.id)}
            data-tip={consequence ?? undefined}
            className="rounded border border-line bg-surface px-2.5 py-1 font-mono text-[11px] text-ink-2 hover:border-brand/60 focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50"
          >
            {busy === o.id ? t`answering…` : optionLabel(o)}
          </button>
        );
      })}
      {error !== null && (
        <p role="alert" className="w-full font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}

export interface PhaseStateBlockProps {
  taskId: number;
  phaseId: number;
  phase: EpicPhase;
  sessions: readonly Session[] | null;
  now: number;
  terms: ProviderTerms | null;
  checksOpen: boolean;
  onChecksOpenChange: (open: boolean) => void;
  onTab: (tab: PhaseDetailTab) => void;
  /** Fires the phase's existing run/retry flow (the header's run button). */
  onRun: () => void;
  /** The phase/plan data outside `/state` (doc, landing, review blocks) —
   *  refetch it too after anything this block changes. */
  onDocChanged: () => void;
}

export function PhaseStateBlock({
  taskId,
  phaseId,
  phase,
  sessions,
  now,
  terms,
  checksOpen,
  onChecksOpenChange,
  onTab,
  onRun,
  onDocChanged,
}: PhaseStateBlockProps): JSX.Element {
  const { t } = useLingui();
  const sessionHref = useSessionHref();
  const { state, loading, error, refetch } = usePhaseState(taskId, phaseId);
  const [actionOpen, setActionOpen] = useState(false);
  const t2 = terms ?? NEUTRAL_TERMS;
  const changed = (): void => {
    refetch();
    onDocChanged();
  };

  if (loading && state === null) return <Loading label={t`state…`} />;
  if (state === null) {
    return (
      <div role="alert" className="rounded-lg border border-red/40 bg-red/10 px-2.5 py-2 font-mono text-[11px] text-red">
        {error ?? t`state failed to load`}{' '}
        <button type="button" onClick={refetch} className="underline hover:no-underline">
          {t`retry`}
        </button>
      </div>
    );
  }

  const { blocker, next, others, story, checks } = state;
  const tone = BLOCKER_TONE[blocker.code] ?? 'neutral';
  const decisionId = blocker.code === 'decision-open' ? paramStr(blocker.params, 'decisionId') : null;
  const runs = phaseRuns(sessions, phase.id);
  const lastRun = runs.at(-1);
  const hasReviewDetail =
    (phase.reviewBlocks?.length ?? 0) > 0 || phase.legacyReview === true || (phase.reviewHold ?? '') !== '' || phase.reviewDecision != null;

  const nextControl = ((): JSX.Element | null => {
    if (decisionId !== null) {
      return (
        <DecisionAnswer taskId={taskId} phaseId={phaseId} decisionId={decisionId} options={next?.options ?? []} onAnswered={changed} />
      );
    }
    if (next === null) return null;
    if (next.id === 'wait') {
      return (
        <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-ink-dim">
          <button type="button" disabled aria-disabled className="cursor-default rounded border border-line px-2.5 py-1 opacity-50">
            {actionLabel(next.id, t2)}
          </button>
          {next.waitingFor !== undefined && <span>{waitText(next.waitingFor.code)}</span>}
        </span>
      );
    }
    if (next.id === 'merge-pr') {
      const href = safeHref(next.href);
      return (
        <span className="inline-flex items-center gap-1.5">
          <a
            href={href ?? undefined}
            target="_blank"
            rel="noreferrer"
            aria-disabled={!next.enabled}
            className={`rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:underline ${next.enabled ? '' : 'opacity-60'}`}
          >
            {actionLabel(next.id, t2)} ↗
          </a>
          {!next.enabled && next.waitingFor !== undefined && (
            <span className="font-mono text-[11px] text-ink-dim">{waitText(next.waitingFor.code)}</span>
          )}
        </span>
      );
    }
    if (next.id === 'manual-tick') {
      return (
        <button type="button" onClick={() => onTab('criteria')} className="rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand">
          {actionLabel(next.id, t2)}
        </button>
      );
    }
    if (isConfirmableAction(next.id)) {
      return (
        <span className="inline-flex items-center gap-1.5">
          <button
            type="button"
            disabled={!next.enabled}
            aria-disabled={!next.enabled}
            onClick={() => setActionOpen(true)}
            className="cursor-pointer rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand disabled:cursor-default disabled:opacity-50"
          >
            {actionLabel(next.id, t2)}
          </button>
          {!next.enabled && next.waitingFor !== undefined && (
            <span className="font-mono text-[11px] text-ink-dim">{waitText(next.waitingFor.code)}</span>
          )}
        </span>
      );
    }
    return null;
  })();

  return (
    <section aria-label={t`phase state`} className="mb-5 space-y-4 rounded-lg border border-line bg-surface/40 px-3 py-3">
      <div>
        <h3 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">
          <Trans>Why it is stuck</Trans>
        </h3>
        <div className="mt-1 flex flex-wrap items-center gap-2">
          <span className={`font-bold ${DOT[tone]}`} aria-hidden="true">
            ●
          </span>
          <span className="text-[13.5px] text-ink">{blockerTitle(blocker, t2)}</span>
          {blocker.since !== undefined && blocker.since !== '' && (
            <span className="font-mono text-[10.5px] text-ink-faint">{t`since ${fmtAgo(blocker.since)}`}</span>
          )}
          {others.map((o) => (
            <span key={o.code} className="rounded border border-line px-1.5 py-px font-mono text-[10px] text-ink-faint">
              {blockerShortLabel(o.code)}
            </span>
          ))}
        </div>
        {nextControl !== null && <div className="mt-2">{nextControl}</div>}
      </div>

      <div>
        <h3 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">
          <Trans>What the agent did</Trans>
        </h3>
        <div className="mt-1 space-y-1 text-[12.5px] text-ink-2">
          <div>
            {story.criteriaBefore !== null ? `${String(story.criteriaBefore)} → ` : ''}
            {story.criteriaAfter}/{story.criteriaTotal} <Trans>criteria</Trans>
            {lastRun !== undefined && <span className="ml-1.5 text-ink-faint">· {runSpan(lastRun, now)}</span>}
          </div>
          {story.guardBlocks > 0 && (
            <div className="font-mono text-[11px] text-amber">
              {plural(story.guardBlocks, { one: '# guard refusal', few: '# guard refusals', many: '# guard refusals', other: '# guard refusals' })}
            </div>
          )}
          {story.agentMessage !== null && (
            <blockquote className="border-l-2 border-line pl-2 text-ink-dim italic">
              <Link to={sessionHref(story.agentMessage.sessionUuid)} className="not-italic hover:text-brand">
                “{story.agentMessage.text}
                {story.agentMessage.truncated ? '…' : ''}”
              </Link>
            </blockquote>
          )}
          {phase.runState === 'failed' &&
            phase.runError !== null &&
            (isRunNote(phase.runError) ? (
              <div className="font-mono text-[11px] text-ink-faint">{phase.runError}</div>
            ) : (
              <div className="rounded-md border border-red/40 bg-red/10 px-2 py-1.5 font-mono text-[11px] break-words text-red">{phase.runError}</div>
            ))}
          {runs.length > 0 && (
            <details className="group">
              <summary className="cursor-pointer list-none font-mono text-[11px] text-ink-faint hover:text-brand [&::-webkit-details-marker]:hidden">
                {plural(runs.length, { one: '# run ▸', few: '# runs ▸', many: '# runs ▸', other: '# runs ▸' })}
              </summary>
              <ul className="m-0 mt-1 list-none space-y-1 p-0">
                {runs.map((r) => (
                  <RunRow key={r.sessionUuid} run={r} now={now} />
                ))}
              </ul>
            </details>
          )}
        </div>
      </div>

      <div>
        <h3 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">
          <Trans>Checks</Trans>
        </h3>
        <div className="mt-1">
          <Row label={t`Verify`} tone={VERDICT_TONE[checks.verifyVerdict]} status={verdictStatus(checks.verifyVerdict, checks.verifyDetail)} testId="state-verify" />
          <Row
            label={t`Review`}
            tone={VERDICT_TONE[checks.reviewVerdict]}
            status={verdictStatus(checks.reviewVerdict, '')}
            detail={checks.reviewFindings > 0 ? plural(checks.reviewFindings, { one: '# open finding', few: '# open findings', many: '# open findings', other: '# open findings' }) : ''}
            link={hasReviewDetail ? { onClick: () => onChecksOpenChange(!checksOpen), text: checksOpen ? t`hide ↑` : t`details →` } : null}
            testId="state-review"
          />
        </div>
        {checksOpen && hasReviewDetail && (
          <div className="mt-2">
            <ReviewFindings
              blocks={phase.reviewBlocks ?? []}
              legacy={phase.legacyReview === true}
              hold={phase.reviewHold ?? ''}
              decision={phase.reviewDecision ?? null}
              onAnswered={changed}
            />
          </div>
        )}
      </div>

      {actionOpen && next !== null && isConfirmableAction(next.id) && (
        <PhaseActionModal
          actionId={next.id}
          taskId={taskId}
          phaseId={phaseId}
          terms={terms}
          onRun={onRun}
          onClose={() => setActionOpen(false)}
          onChanged={changed}
        />
      )}
    </section>
  );
}
