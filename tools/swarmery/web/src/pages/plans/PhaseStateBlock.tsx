// The one block above a phase's tabs (plan phase 5): why it is stuck, the one
// next action, what the agent did last, and how the checks ended. Replaces
// three things that used to disagree — the Runs tab, the Review tab, and the
// "why it did not move" diagnosis window — with the one answer
// GET …/phases/{id}/state already derives (Go internal/phasestate).
//
// A decision-open blocker renders its question as the reason and the options as
// a choice under a "Pick an answer" prompt, each with what it does to the
// branch, a note (an agent-declared stop's own answer), and one submit — right
// here, no modal: answering IS the confirmation (usePhaseDecisionAnswer, the
// same form Needs you answers with). Or — a plan
// decision, which carries no options — a link to its planning turn; every
// other confirmable action (run, retry, push-pr, open-pr, close-phase) opens
// PhaseActionModal. merge-pr is a link off the dashboard, manual-tick just
// switches to the Criteria tab, and wait is a disabled control naming what it
// waits on next to it, not only by color. branch-conflict additionally always
// offers "Delete branch" (DELETE …/phases/{id}/branch) next to whatever next
// offers, since the daemon never models a delete action. Run branches stranded
// under a phase id no row has any more are listed under it (OrphanBranches).
// An access-missing blocker (restore-access) renders RestoreAccessPanel: the
// steps a human does themself, each marked on its own, with Retry disabled and
// the steps left named until the daemon hands back `retry` (plan phase 8).

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { deletePhaseRunBranch } from '../../api';
import { answerPhaseDecision } from '../../api/guard';
import type { EpicPhase, PhaseStateOption, PhaseVerifyVerdict, ProviderTerms, Session } from '../../api/types';
import { usePhaseState } from '../../api/phaseState';
import { DecisionCard } from '../../components/place/DecisionCard';
import { Loading } from '../../components/ui';
import { fmtAgo } from '../../lib/format';
import { safeHref } from '../../lib/safeHref';
import { useSessionHref } from '../../lib/sessionHref';
import { isConfirmableAction, PhaseActionModal } from './PhaseActionModal';
import { isSameOriginPath } from './PhaseCard';
import { NEUTRAL_TERMS } from './landingModel';
import { OrphanBranches } from './OrphanBranches';
import { phaseRuns } from './phaseLedgerModel';
import { RunRow, runSpan } from './PhaseLedger';
import { RestoreAccessPanel } from './RestoreAccessPanel';
import {
  actionLabel,
  blockerShortLabel,
  blockerTitle,
  isRunNote,
  paramNum,
  paramStr,
  waitText,
} from './phaseStateCopy';
import type { PhaseDetailTab } from './plansTarget';
import { ReviewFindings } from './ReviewFindings';
import { DECISION_NOTE_MAX, isStopDecision, PHASE_ANSWER_ID, usePhaseDecisionAnswer } from './usePhaseDecisionAnswer';
import { DOT, Row, type RowTone } from './ReviewStateLedger';
import { VerifyVerdictChip } from './VerifyVerdictChip';

const BLOCKER_TONE: Record<string, RowTone> = {
  done: 'success',
  'verify-failed': 'danger',
  'branch-conflict': 'danger',
  'access-missing': 'warn',
  'decision-open': 'warn',
  'manual-open': 'warn',
  'not-pushed': 'warn',
};

/** The "why it is stuck" panel's surface: a tinted fill and a left accent bar
 *  in the blocker's tone, so the headline answer reads as the block's focus
 *  rather than one more section of equal weight. Literal class strings so
 *  Tailwind's scanner sees every one. */
const BLOCKER_SURFACE: Record<RowTone, string> = {
  success: 'border-green/30 border-l-green bg-green/[0.06]',
  danger: 'border-red/30 border-l-red bg-red/[0.07]',
  warn: 'border-amber/30 border-l-amber bg-amber/[0.07]',
  neutral: 'border-line-strong border-l-ink-faint bg-surface2',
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

/** The decision as a choice: a prompt, its options with what each does to the
 *  branch, a note (an agent-declared stop's own answer goes there), and one
 *  submit. Picking IS the confirmation, so this never opens a modal. The form is
 *  usePhaseDecisionAnswer's, the same one Needs you answers with. */
function DecisionAnswer({
  taskId,
  phaseId,
  decisionId,
  options,
  allowOwn,
  trigger,
  onAnswered,
}: {
  taskId: number;
  phaseId: number;
  decisionId: string;
  options: readonly PhaseStateOption[];
  /** An agent-declared stop: offer an answer of the operator's own. */
  allowOwn: boolean;
  /** The stop's trigger, beside the decision id. */
  trigger: string | null;
  onAnswered: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const form = usePhaseDecisionAnswer(options, allowOwn);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submit = (): void => {
    const payload = form.payload;
    if (payload === null) return;
    setBusy(true);
    setError(null);
    answerPhaseDecision(taskId, phaseId, decisionId, payload.option, payload.note)
      .then(() => onAnswered())
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };
  return (
    <div className="w-full [&>div:first-child]:mt-0">
      <DecisionCard
        gate
        kind={decisionId}
        {...(trigger === null ? {} : { meta: trigger })}
        title={t`Pick an answer`}
        options={form.choices}
        picked={form.picked}
        onPick={form.pick}
        note={{ value: form.note, onChange: form.setNote, placeholder: form.notePlaceholder, maxLength: DECISION_NOTE_MAX }}
        primary={{ label: t`Answer`, onClick: submit, disabled: busy || form.payload === null }}
        primaryKey={false}
      />
      {error !== null && (
        <p role="alert" className="mt-1.5 font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}

/** Discard a branch-conflict blocker's dirty run branch outright — the "work
 *  you don't want" path the retired RunOutcomeModal offered alongside
 *  push-pr/retry (DELETE …/phases/{id}/branch). Always available next to
 *  whatever `next` the blocker carries, not routed through it: the daemon
 *  never offers a "delete" action id, so without this the control had no
 *  caller left anywhere in the UI. */
function DeleteBranchAction({
  taskId,
  phaseId,
  branch,
  commitsAhead,
  base,
  onDeleted,
}: {
  taskId: number;
  phaseId: number;
  branch: string;
  commitsAhead: number;
  base: string | null;
  onDeleted: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const doDelete = (): void => {
    setBusy(true);
    setError(null);
    deletePhaseRunBranch(taskId, phaseId)
      .then(() => {
        setConfirming(false);
        onDeleted();
      })
      .catch((e: unknown) => {
        // Same race PhaseActionModal guards against: a 409 here usually means
        // the branch moved under it (landed, or deleted already) — refetch so
        // the block reflects what is actually true now, not just the error.
        setError(e instanceof Error ? e.message : String(e));
        onDeleted();
      })
      .finally(() => setBusy(false));
  };

  if (confirming) {
    const commitsText =
      commitsAhead > 0
        ? plural(commitsAhead, {
            one: '# commit will be lost.',
            few: '# commits will be lost.',
            many: '# commits will be lost.',
            other: '# commits will be lost.',
          })
        : t`Its commits will be lost.`;
    return (
      <span className="inline-flex flex-wrap items-center gap-1.5">
        <span className="font-mono text-[10.5px] text-ink-dim">
          {t`Delete ${branch}?`} {commitsText}
        </span>
        <button
          type="button"
          disabled={busy}
          onClick={doDelete}
          className="rounded border border-red/40 bg-red/10 px-2.5 py-1 font-mono text-[11px] font-semibold text-red hover:bg-red/20 disabled:opacity-50"
        >
          {busy ? t`deleting…` : t`Delete permanently`}
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={() => setConfirming(false)}
          className="font-mono text-[11px] text-ink-dim hover:text-ink disabled:opacity-50"
        >
          {t`Cancel`}
        </button>
        {error !== null && (
          <p role="alert" className="w-full font-mono text-[10.5px] text-red">
            {error}
          </p>
        )}
      </span>
    );
  }

  return (
    <button
      type="button"
      onClick={() => setConfirming(true)}
      data-tip={base !== null ? t`delete ${branch} so a retry can recreate it from ${base}` : t`delete ${branch} so a retry can recreate it`}
      className="rounded border border-red/40 bg-red/5 px-2.5 py-1 font-mono text-[11px] text-red hover:bg-red/10"
    >
      {t`Delete branch`}
    </button>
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
  const accessDecisionId = blocker.code === 'access-missing' ? paramStr(blocker.params, 'decisionId') : null;
  const ownAnswer = isStopDecision(blocker);
  const trigger = paramStr(blocker.params, 'trigger');
  const runs = phaseRuns(sessions, phase.id);
  const lastRun = runs.at(-1);
  const hasReviewDetail =
    (phase.reviewBlocks?.length ?? 0) > 0 || phase.legacyReview === true || (phase.reviewHold ?? '') !== '' || phase.reviewDecision != null;

  const nextControl = ((): JSX.Element | null => {
    if (accessDecisionId !== null && next?.id === 'restore-access') {
      const options = next.options ?? [];
      return (
        <RestoreAccessPanel
          taskId={taskId}
          phaseId={phaseId}
          decisionId={accessDecisionId}
          reason={paramStr(blocker.params, 'question')}
          needs={next.needs ?? []}
          terms={terms}
          answerOtherwise={
            options.length > 0 ? (
              <DecisionAnswer
                taskId={taskId}
                phaseId={phaseId}
                decisionId={accessDecisionId}
                options={options}
                allowOwn={ownAnswer}
                trigger={trigger}
                onAnswered={changed}
              />
            ) : null
          }
          onChanged={changed}
        />
      );
    }
    if (decisionId !== null) {
      const options = next?.options ?? [];
      if (options.length > 0) {
        return (
          <DecisionAnswer
            key={decisionId}
            taskId={taskId}
            phaseId={phaseId}
            decisionId={decisionId}
            options={options}
            allowOwn={ownAnswer}
            trigger={trigger}
            onAnswered={changed}
          />
        );
      }
      // A plan decision carries no inline options — it is taken on its
      // planning turn, not answered here. `href` is a same-origin dashboard
      // path (phasegate.PlanningTurnLink), never an absolute URL, so safeHref
      // (which rejects relative paths) would always say no link — this is
      // the same same-origin check PhaseCard's DecisionHoldNote uses for the
      // identical href.
      if (next?.href !== undefined && isSameOriginPath(next.href)) {
        return (
          <a href={next.href} className="rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:underline">
            {t`Answer on the planning page`} →
          </a>
        );
      }
      return null;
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

  // branch-conflict's "work you don't want" secondary path — never routed
  // through `next` (the daemon only ever offers push-pr/retry for it), so it
  // renders alongside whatever next offers, not instead of it.
  const branchToDelete = blocker.code === 'branch-conflict' ? paramStr(blocker.params, 'branch') : null;
  const deleteBranchControl =
    branchToDelete !== null ? (
      <DeleteBranchAction
        taskId={taskId}
        phaseId={phaseId}
        branch={branchToDelete}
        commitsAhead={paramNum(blocker.params, 'commitsAhead') ?? 0}
        base={paramStr(blocker.params, 'base')}
        onDeleted={changed}
      />
    ) : null;

  return (
    <section aria-label={t`phase state`} className="mb-5 space-y-4 rounded-lg border border-line-strong bg-surface px-3 py-3">
      <div data-testid="state-why" className={`rounded-md border border-l-[3px] px-3 py-2.5 ${BLOCKER_SURFACE[tone]}`}>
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
        {(nextControl !== null || deleteBranchControl !== null) && (
          // The banner and the head's "answer it" scroll here and focus the first
          // control (focusPhaseAnswer).
          <div id={PHASE_ANSWER_ID} className="mt-2 flex flex-wrap items-center gap-2">
            {nextControl}
            {deleteBranchControl}
          </div>
        )}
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

      <OrphanBranches taskId={taskId} phaseId={phaseId} />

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
