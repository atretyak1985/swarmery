// The phase's state block (plan phase 5): why it is stuck and the one next
// action — above every tab — and, on the Review tab only, what the agent did
// last and how the checks ended. Replaces
// three things that used to disagree — the Runs tab, the Review tab, and the
// "why it did not move" diagnosis window — with the one answer
// GET …/phases/{id}/state already derives (Go internal/phasestate).
//
// The next action is PhaseNextAction (plan phase 9): for every blocker code
// exactly one primary control — an enabled action, or a named wait with a link
// to what it waits on — the same control the phase ledger's row offers. Beside
// it, never instead of it, the secondary ways out: "Delete branch" on a
// branch-conflict (DELETE …/phases/{id}/branch — the daemon never models a
// delete action), "Find PR" while the work is pushed or in review (POST
// …/landing/refresh, SC-20), and "Skip phase" (POST …/skip) in every state
// but running, done and skipped. An answer's rerun that did not start says why
// in one line under the controls. Run branches stranded under a phase id no
// row has any more are listed under it (OrphanBranches).

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { deletePhaseRunBranch } from '../../api';
import type { EpicPhase, PhaseDecisionRerun, PhaseVerifyVerdict, ProviderTerms, Session } from '../../api/types';
import { usePhaseState } from '../../api/phaseState';
import { Loading } from '../../components/ui';
import { fmtAgo } from '../../lib/format';
import { useSessionHref } from '../../lib/sessionHref';
import { NEUTRAL_TERMS } from './landingModel';
import { OrphanBranches } from './OrphanBranches';
import { phaseRuns } from './phaseLedgerModel';
import { RunRow, runSpan } from './PhaseLedger';
import { FindPrButton, PhaseNextAction } from './PhaseNextAction';
import { blockerShortLabel, blockerTitle, isRunNote, paramNum, paramStr, rerunText } from './phaseStateCopy';
import { ImplicitDecisions } from './ImplicitDecisions';
import { ReviewFindings } from './ReviewFindings';
import { SkipPhaseButton } from './SkipPhaseButton';
import { PHASE_ANSWER_ID } from './usePhaseDecisionAnswer';
import { DOT, Row, type RowTone } from './ReviewStateLedger';
import { CheckTestFirstButton } from './CheckTestFirstButton';
import { TddVerdict } from './TddVerdict';
import { type VerifyAcceptance, VerifyVerdictChip } from './VerifyVerdictChip';
import { QualitySourceChip } from '../../components/quality/QualitySourceChip';
import { useProjectWorkspace } from '../../workspace/ProjectContext';

/** Where "Skip phase" is offered: not while it runs, and not once settled. */
const NO_SKIP: ReadonlySet<string> = new Set(['running', 'done', 'skipped']);

/** Blocker codes the slim line (off the Review tab) covers when the daemon
 *  offers no action of its own: the phase has not begun, or it waits on
 *  another phase's own work — neither is "stuck" the way the boxed block means
 *  it. A running phase has its own slim line further down. */
const SLIM_CODES: ReadonlySet<string> = new Set(['not-started', 'deps']);

/** Where "Find PR" is offered: the work is pushed, or a change request is open. */
const FIND_PR: ReadonlySet<string> = new Set(['not-pushed', 'pr-open']);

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

function verdictStatus(v: PhaseVerifyVerdict | '', detail: string, accepted: VerifyAcceptance | null = null): JSX.Element {
  return <VerifyVerdictChip verdict={v === '' ? null : v} detail={detail === '' ? null : detail} accepted={accepted} />;
}

/** The `D-n` a `**Quality:**` row cites (`strict — operator, D-12`), or null. */
export function qualityDecisionId(header: string): string | null {
  return /\bD-\d+\b/.exec(header)?.[0] ?? null;
}

/** Whether the phase has a quality level worth a row: anything but off with
 *  source default (or never stamped) — so a project without a `quality` block
 *  looks exactly as it did before the gates existed. */
export function showsQualityRow(phase: Pick<EpicPhase, 'qualityLevel' | 'qualitySource'>): boolean {
  const level = phase.qualityLevel ?? '';
  const source = phase.qualitySource ?? '';
  return !((level === '' || level === 'off') && (source === '' || source === 'default'));
}

/** The Quality row's status: the level, where it came from, and the decision
 *  the doc's Quality row cites when it cites one. */
function QualityStatus({
  phase,
  decisionHref,
}: {
  phase: EpicPhase;
  decisionHref: ((id: string) => string) | null;
}): JSX.Element {
  const level = phase.qualityLevel === '' || phase.qualityLevel === undefined ? 'off' : phase.qualityLevel;
  const band = (phase.forecasts ?? []).find((f) => f.kind === 'prior')?.sizeBand ?? null;
  const decision = qualityDecisionId(phase.qualityHeader ?? '');
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5">
      <span className="font-mono text-[11.5px] font-semibold text-ink">{level}</span>
      <QualitySourceChip source={phase.qualitySource === undefined || phase.qualitySource === '' ? 'default' : phase.qualitySource} band={band} />
      {decision !== null &&
        (decisionHref !== null ? (
          <Link to={decisionHref(decision)} className="font-mono text-[10.5px] text-brand hover:underline">
            {decision}
          </Link>
        ) : (
          <span className="font-mono text-[10.5px] text-ink-dim">{decision}</span>
        ))}
    </span>
  );
}

const TEST_WRITER_TONE: Record<string, RowTone> = { running: 'neutral', done: 'success', failed: 'danger' };

/** The operator's acceptance of an inconclusive verify grade, from the phase. */
function verifyAcceptance(phase: Pick<EpicPhase, 'verifyAcceptedAt' | 'verifyAcceptReason'>): VerifyAcceptance | null {
  const at = phase.verifyAcceptedAt ?? '';
  return at === '' ? null : { at, reason: phase.verifyAcceptReason ?? '' };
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
  /** The "N runs" list under What the agent did: open or folded. Left out, the
   *  list folds and unfolds on its own. */
  runsOpen?: boolean;
  onRunsOpenChange?: (open: boolean) => void;
  /** Fires the phase's existing run/retry flow (the header's run button). */
  onRun: () => void;
  /** The header's run gate (a whole-plan run, an inactive plan): Run waits too. */
  runDisabled?: boolean;
  /** The phase/plan data outside `/state` (doc, landing, review blocks) —
   *  refetch it too after anything this block changes. */
  onDocChanged: () => void;
  /** Another phase of the plan by seq — a dependency's link. */
  phaseHref?: ((seq: number) => string) | null;
  /** The plan's phases, so a dependency offers its own action. */
  planPhases?: readonly EpicPhase[];
  /** Start another phase's run (a dependency's Run). */
  onRunPhase?: ((phaseId: number) => void) | null;
  /** The plan's decision-table row of a `D-n` — where the Quality row's cited
   *  decision links. null: the id is shown without a link. */
  decisionHref?: ((id: string) => string) | null;
  /** false: only the "why it is stuck" head, the part every tab needs (its
   *  answer controls are where "answer it" lands), and nothing at all once the
   *  phase is done — the header's state line says that already. true (the
   *  Review tab): the head plus what the agent did, the checks and the review
   *  findings. */
  detail?: boolean;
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
  runsOpen,
  onRunsOpenChange,
  onRun,
  runDisabled = false,
  onDocChanged,
  phaseHref = null,
  planPhases = [],
  onRunPhase = null,
  decisionHref = null,
  detail = true,
}: PhaseStateBlockProps): JSX.Element | null {
  const { t } = useLingui();
  const { slug } = useProjectWorkspace();
  const sessionHref = useSessionHref();
  const { state, loading, error, refetch } = usePhaseState(taskId, phaseId);
  // An answer's rerun that did not start, said once under the controls — kept
  // here because the answer moves the state on and unmounts the form.
  const [rerun, setRerun] = useState<{ phaseId: number; text: string } | null>(null);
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

  const { blocker, others, story, checks } = state;
  // A done phase has no action to offer (PhaseNextAction returns none), so off
  // the Review tab the head would only repeat the header.
  if (!detail && blocker.code === 'done') return null;
  const tone = BLOCKER_TONE[blocker.code] ?? 'neutral';
  const runs = phaseRuns(sessions, phase.id);
  const lastRun = runs.at(-1);
  const hasReviewDetail =
    (phase.reviewBlocks?.length ?? 0) > 0 || phase.legacyReview === true || (phase.reviewHold ?? '') !== '' || phase.reviewDecision != null;

  const nextControl = (
    <PhaseNextAction
      taskId={taskId}
      phase={phase}
      state={state}
      terms={terms}
      onRun={onRun}
      runDisabled={runDisabled}
      onChanged={changed}
      onRerun={(r: PhaseDecisionRerun | null) => {
        const text = r === null ? null : rerunText(r);
        setRerun(text === null ? null : { phaseId, text });
      }}
      phaseHref={phaseHref}
      planPhases={planPhases}
      onRunPhase={onRunPhase}
    />
  );
  const rerunNote = rerun !== null && rerun.phaseId === phaseId ? rerun.text : null;

  // A phase that is not yet started, or waiting on another phase's own work,
  // is not "stuck": off the Review tab it gets one thin status line (title,
  // age) instead of the boxed "why it is stuck" block every tab would
  // otherwise open with — but only while the daemon offers no action of its
  // own (`state.next === null`). Anything it DOES offer still belongs in the
  // boxed block, where the control lives.
  if (!detail && state.next === null && others.length === 0 && rerunNote === null && SLIM_CODES.has(blocker.code)) {
    return (
      <section
        aria-label={t`phase state`}
        data-testid="state-slim"
        className="mb-5 flex flex-wrap items-center gap-x-2.5 gap-y-1 border-b border-line pb-3"
      >
        <span className={`font-bold ${DOT[tone]}`} aria-hidden="true">
          ●
        </span>
        <span className="text-[13px] text-ink">{blockerTitle(blocker, t2)}</span>
        {blocker.since !== undefined && blocker.since !== '' && (
          <span className="font-mono text-[10.5px] text-ink-faint">{t`since ${fmtAgo(blocker.since)}`}</span>
        )}
      </section>
    );
  }

  // branch-conflict's "work you don't want" secondary path — never routed
  // through `next` (the daemon only ever offers push-pr/retry for it), so it
  // renders alongside whatever next offers, not instead of it.
  // phase 13: a FAIL names the command that failed it, its exit code and the
  // tail of its output (verify.FailDetail) — shown under the blocker, not
  // just the bare "Verification failed" title.
  const verifyFailedCommand = blocker.code === 'verify-failed' ? paramStr(blocker.params, 'failedCommand') : null;
  const verifyFailedExitCode = blocker.code === 'verify-failed' ? paramNum(blocker.params, 'exitCode') : null;
  const verifyFailedTail = blocker.code === 'verify-failed' ? paramStr(blocker.params, 'outputTail') : null;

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

  // A phase whose agent is simply at work is not stuck: off the Review tab it
  // gets one thin status line (title, age, live-run link) instead of the boxed
  // "why it is stuck" block, which every tab would otherwise open with.
  if (!detail && blocker.code === 'running' && others.length === 0 && rerunNote === null) {
    return (
      <section
        aria-label={t`phase state`}
        data-testid="state-running"
        className="mb-5 flex flex-wrap items-center gap-x-2.5 gap-y-1 border-b border-line pb-3"
      >
        <span className={`font-bold ${DOT[tone]} motion-safe:animate-pulse`} aria-hidden="true">
          ●
        </span>
        <span className="text-[13px] text-ink">{blockerTitle(blocker, t2)}</span>
        {blocker.since !== undefined && blocker.since !== '' && (
          <span className="font-mono text-[10.5px] text-ink-faint">{t`since ${fmtAgo(blocker.since)}`}</span>
        )}
        {phase.runSessionUuid != null && (
          <span id={PHASE_ANSWER_ID} className="ml-auto">
            <Link to={sessionHref(phase.runSessionUuid)} className="font-mono text-[11px] text-brand hover:underline">
              {t`open the live run →`}
            </Link>
          </span>
        )}
      </section>
    );
  }

  return (
    <section aria-label={t`phase state`} className="mb-5 space-y-4 rounded-lg border border-line-strong bg-surface px-3 py-3">
      <div data-testid="state-why" className={`rounded-md border border-l-[3px] px-3 py-2.5 ${BLOCKER_SURFACE[tone]}`}>
        <h3 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">
          {blocker.code === 'running' ? <Trans>Now</Trans> : <Trans>Why it is stuck</Trans>}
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
        {/* The banner and the head's "answer it" scroll here and focus the first
            control (focusPhaseAnswer). */}
        <div id={PHASE_ANSWER_ID} className="mt-2 flex flex-wrap items-center gap-2 empty:hidden">
          {nextControl}
          {deleteBranchControl}
          {FIND_PR.has(blocker.code) && <FindPrButton taskId={taskId} phaseId={phaseId} terms={terms} onFound={changed} />}
          {/* A TDD-on phase whose check never ran: the one action that gets it
              a verdict (POST …/tdd-check). Renders nothing unless the server
              says the phase can be checked (canCheckTDD). */}
          <CheckTestFirstButton taskId={taskId} phase={phase} onChecked={changed} />
          {!NO_SKIP.has(blocker.code) && <SkipPhaseButton taskId={taskId} phaseId={phaseId} onSkipped={changed} />}
        </div>
        {rerunNote !== null && (
          <p role="status" className="mt-1.5 font-mono text-[11px] text-amber">
            {rerunNote}
          </p>
        )}
        {verifyFailedCommand !== null && (
          <div
            data-testid="verify-failed-command"
            className="mt-1.5 rounded border border-line bg-surface-2 px-2 py-1.5 font-mono text-[11px] text-ink-2"
          >
            <div>
              <Trans>failed:</Trans> <span className="text-ink">{verifyFailedCommand}</span>
              {verifyFailedExitCode !== null && (
                <span className="text-ink-faint">
                  {' '}
                  <Trans>(exit {verifyFailedExitCode})</Trans>
                </span>
              )}
            </div>
            {verifyFailedTail !== null && verifyFailedTail !== '' && (
              <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap text-ink-faint">{verifyFailedTail}</pre>
            )}
          </div>
        )}
      </div>

      {detail && (
      <>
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
            <details
              id="phase-runs"
              className="group"
              open={runsOpen}
              onToggle={
                onRunsOpenChange === undefined
                  ? undefined
                  : (e) => {
                    onRunsOpenChange(e.currentTarget.open);
                  }
              }
            >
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
          {/* The phase's quality level first: it decides which of the checks
              below ran at all. Absent at off/default — no `quality` anywhere. */}
          {showsQualityRow(phase) && (
            <Row
              label={t`Quality`}
              tone="neutral"
              status={<QualityStatus phase={phase} decisionHref={decisionHref} />}
              testId="state-quality"
            />
          )}
          {phase.qualityLevel === 'strict' && phase.testWriter != null && (
            <Row
              label={t`test-writer`}
              tone={TEST_WRITER_TONE[phase.testWriter.state] ?? 'neutral'}
              status={
                <span className="font-mono text-[11.5px]">
                  {t`test-writer`} · {phase.testWriter.state}
                  {phase.testWriter.commit !== '' && ` · ${phase.testWriter.commit.slice(0, 7)}`}
                </span>
              }
              detail={phase.testWriter.reason}
              testId="state-test-writer"
            />
          )}
          <Row
            label={t`Verify`}
            tone={
              checks.verifyVerdict === 'inconclusive' && verifyAcceptance(phase) !== null
                ? 'neutral'
                : VERDICT_TONE[checks.verifyVerdict]
            }
            status={verdictStatus(checks.verifyVerdict, checks.verifyDetail, verifyAcceptance(phase))}
            testId="state-verify"
          />
          <Row
            label={t`Review`}
            tone={VERDICT_TONE[checks.reviewVerdict]}
            status={verdictStatus(checks.reviewVerdict, '')}
            detail={checks.reviewFindings > 0 ? plural(checks.reviewFindings, { one: '# open finding', few: '# open findings', many: '# open findings', other: '# open findings' }) : ''}
            link={hasReviewDetail ? { onClick: () => onChecksOpenChange(!checksOpen), text: checksOpen ? t`hide ↑` : t`details →` } : null}
            testId="state-review"
          />
        </div>
        {/* The deterministic test-first check, under the two graded rows and not
            beside them: it is a block, not a chip, because what to do about a
            failure is decided by which check failed, on which files, at which
            commit — see TddVerdict. Renders nothing for a phase that did not
            ask for it, which is every phase until an author opts in. */}
        {phase.tddMode === 'on' && (
          <div className="mt-1.5">
            <TddVerdict
              mode={phase.tddMode}
              verdict={phase.tddVerdict ?? null}
              detail={phase.tddDetail ?? null}
              needsYouHref={slug !== '' ? `/p/${encodeURIComponent(slug)}/needs-you` : null}
            />
          </div>
        )}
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
        {/* What the doc left open and the change settled: the executor's
            declared list beside the reviewer's undeclared finds (quality ≥
            standard). Advice only — it never holds the phase. */}
        {((phase.declaredDecisions?.length ?? 0) > 0 || (phase.undeclaredDecisions?.length ?? 0) > 0) && (
          <div className="mt-2">
            <ImplicitDecisions declared={phase.declaredDecisions ?? []} undeclared={phase.undeclaredDecisions ?? []} />
          </div>
        )}
      </div>

      <OrphanBranches taskId={taskId} phaseId={phaseId} />
      </>
      )}
    </section>
  );
}
