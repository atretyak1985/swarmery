// The phase ledger (handoff §6): one line per phase, in the design's grid, so a
// plan's state reads top to bottom. A line opens the phase's own page, where its runs,
// criteria and every action it offers live. The criteria column counts ticked of all
// acceptance criteria and links to them.
//
// The last column carries the one action the line needs now — THE SAME action the
// phase's state block offers (plan phase 9, SC-19): each open phase's state is read
// (usePhaseStates, bounded and coalesced) and rendered by PhaseNextAction in its
// compact form. An action that needs room — a decision's answer, the access steps,
// the [MANUAL] checklist, a reopen reason — unfolds under its own line, in place:
// answering never navigates. A line whose state has not loaded (or is done) keeps the
// epic DTO's own answer (LedgerAction): run or retry, stop, answer, tick, verify
// again, write the report, or the green link to a landed phase's report. A phase whose
// criteria are all ticked never offers a run: what it lacks is a verdict or a report,
// not work. What a run started now will use is on the plan's metadata line, above the
// ledger.

import { t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { usePhaseStates } from '../../api/phaseState';
import type { Epic, EpicPhase, PhaseState, ProviderTerms, Session, TerminalSession } from '../../api/types';
import { StateGlyph } from '../../components/place/StateGlyph';
import { SectionHead } from '../today/panel';
import { useSessionHref } from '../../lib/sessionHref';
import { modelShortName } from '../../lib/sessionModelChip';
import { compactSpan } from '../../lib/sessionsView';
import { isUnresolvedOutcome } from './phaseChips';
import {
  executorBlocked,
  heldByDecision,
  phaseCost,
  phaseGlyph,
  phaseNote,
  phaseRuns,
  sessionGlyph,
} from './phaseLedgerModel';
import { fmtSpent, phaseAnswerTab, phaseNeedsYou, phaseStatus, type PhaseStatus } from './planModel';
import { answerPanelKind, PhaseAnswerPanel, PhaseNextAction, type PhaseNextActionProps } from './PhaseNextAction';
import { rerunText } from './phaseStateCopy';
import type { PhaseDetailTab } from './plansTarget';
import { TerminalBadge } from './TerminalBadge';
import { reverifyAction, type Reverify } from './useReverify';
import type { AcceptVerifyControl } from './useAcceptVerify';
import { AcceptVerifyButton } from './phaseChips';

/** The ledger measures its own pane, not the window: the list beside it folds. In a
 * wide pane a line is glyph · # · name and note · criteria · cost · action; in a narrow
 * one the number and the cost drop out and the action goes under the note, so nothing
 * has to share a width it does not have. Each line is its own grid, so no column but
 * the name's may size to its content. */
const GRID =
  'grid grid-cols-[18px_minmax(0,1fr)_62px] gap-x-2.5 @min-[560px]:grid-cols-[18px_22px_minmax(0,1fr)_84px_40px_minmax(0,auto)] @min-[560px]:gap-x-3';

/** A line's action, words and not a box: a column of boxes outshouts the phases. Amber
 * only on what waits on the operator. */
const ACTION =
  'inline-flex min-h-6 cursor-pointer items-center gap-1 bg-transparent p-0 text-[13px] leading-[normal] font-medium whitespace-nowrap underline-offset-2 transition-colors hover:underline disabled:cursor-not-allowed disabled:opacity-50';
const ACTION_QUIET = `${ACTION} text-ink-dim hover:text-ink`;
const ACTION_GO = `${ACTION} text-ink`;
const ACTION_ANSWER = `${ACTION} text-amber`;

/** What the phase's runs cost; nothing while it has not cost anything. The bar against
 * the forecast lives on the phase's own Forecast tab. */
function CostCell({ cost }: { cost: number | null }): JSX.Element {
  return (
    <span className="hidden font-mono text-[11px] leading-[normal] text-ink @min-[560px]:block">
      {cost === null ? '' : fmtSpent(cost)}
    </span>
  );
}

/** Past this many criteria one dash per criterion gets too thin to read, so the bar
 * turns into three proportional runs in the same order. */
const MAX_DASHES = 12;

type CriterionMark = 'ticked' | 'manual' | 'open';

const MARK_FILL: Record<CriterionMark, string> = {
  ticked: 'bg-green',
  manual: 'bg-amber',
  open: 'bg-line-strong',
};

/** One mark per criterion, ticked first, then the `[MANUAL]` ones that wait on a
 * person, then the rest still open. */
export function criterionMarks(done: number, total: number, manualOpen: number): CriterionMark[] {
  // A phase from an older daemon may lack a count: treat it as none, never as NaN.
  const count = (n: number | undefined): number => (Number.isFinite(n) ? Math.max(0, Math.floor(n as number)) : 0);
  const all = count(total);
  const ticked = Math.min(count(done), all);
  const manual = Math.min(count(manualOpen), all - ticked);
  return [
    ...Array<CriterionMark>(ticked).fill('ticked'),
    ...Array<CriterionMark>(manual).fill('manual'),
    ...Array<CriterionMark>(all - ticked - manual).fill('open'),
  ];
}

function CriteriaBar({ marks }: { marks: readonly CriterionMark[] }): JSX.Element {
  if (marks.length <= MAX_DASHES) {
    return (
      <span data-testid="criteria-bar" aria-hidden="true" className="flex h-1 gap-[2px]">
        {marks.map((m, i) => (
          <span key={i} data-mark={m} className={`h-full flex-1 rounded-[1px] ${MARK_FILL[m]}`} />
        ))}
      </span>
    );
  }
  const runs = (['ticked', 'manual', 'open'] as const)
    .map((m) => ({ m, n: marks.filter((x) => x === m).length }))
    .filter((r) => r.n > 0);
  return (
    <span data-testid="criteria-bar" aria-hidden="true" className="flex h-1 gap-[2px]">
      {runs.map((r) => (
        <span key={r.m} data-mark={r.m} className={`h-full rounded-[1px] ${MARK_FILL[r.m]}`} style={{ flexGrow: r.n }} />
      ))}
    </span>
  );
}

/** Ticked of all acceptance criteria, over a dash per criterion: green ticked, amber
 * for a `[MANUAL]` one that waits on a person, dim still open. A link to the phase's
 * criteria tab. */
function CriteriaCell({
  phase,
  href,
}: {
  phase: EpicPhase;
  href: string;
}): JSX.Element {
  const { t } = useLingui();
  const { checkboxesDone: done, checkboxesTotal: total, manualOpen } = phase;
  if (total === 0) {
    return <span />;
  }
  const tip =
    manualOpen > 0
      ? t`${done} of ${total} criteria ticked · ${manualOpen} [MANUAL] wait on you`
      : t`${done} of ${total} criteria ticked`;
  return (
    <Link
      to={href}
      onClick={(e) => e.stopPropagation()}
      data-tip={tip}
      aria-label={tip}
      className="group flex flex-col gap-1.5 pt-0.5"
    >
      <span
        className="font-mono text-[11px] leading-[normal] whitespace-nowrap text-ink underline-offset-2 group-hover:underline"
      >
        {done}/{total}
      </span>
      <CriteriaBar marks={criterionMarks(done, total, manualOpen)} />
    </Link>
  );
}

export interface LedgerRunControls {
  /** The phase a run request is in flight for, or null. */
  runBusy: number | null;
  /** A whole-plan run owns the plan: no phase starts beside it. */
  planRunning: boolean;
  onRun: (phaseId: number) => void;
  /** Re-grade a finished phase with the read-only verifier (no executor runs). */
  reverify: Reverify;
  onReverify: (phaseId: number) => void;
  /** Accept an inconclusive grade without a re-grade; offered beside the row's
   *  action when the server says `canAcceptVerify`. Optional: absent, nothing is offered. */
  acceptVerify?: AcceptVerifyControl | null;
}

/** The one action a line needs now, or nothing when the phase can only wait. */
function LedgerAction({
  phase,
  status,
  depsUnmet,
  active,
  controls,
  phaseHref,
}: {
  phase: EpicPhase;
  status: PhaseStatus;
  depsUnmet: readonly number[];
  active: boolean;
  controls: LedgerRunControls;
  phaseHref: (seq: number, tab: PhaseDetailTab) => string;
}): JSX.Element | null {
  const { t, i18n } = useLingui();
  const sessionHref = useSessionHref();
  const { runBusy, planRunning, onRun, reverify, onReverify } = controls;
  const stop = (e: { stopPropagation: () => void }): void => e.stopPropagation();
  if (phaseNeedsYou(phase)) {
    // A decision is answered in the phase's own details, in the state block
    // that heads every tab — Overview, where `phaseAnswerTab` sends it — never
    // the queue.
    return heldByDecision(phase) ? (
      <Link
        to={phaseHref(phase.seq, phaseAnswerTab(phase))}
        onClick={stop}
        className={ACTION_ANSWER}
      >
        <Trans>Answer</Trans> →
      </Link>
    ) : (
      <Link
        to={phaseHref(phase.seq, 'criteria')}
        onClick={stop}
        className={ACTION_ANSWER}
      >
        <Trans>Tick criteria</Trans> →
      </Link>
    );
  }
  // Stopping is the phase page's: there the run it would end is in view.
  if (phase.runState === 'running') {
    return phase.runSessionUuid === null ? null : (
      <Link to={sessionHref(phase.runSessionUuid)} onClick={stop} className={ACTION_GO}>
        <Trans>Watch live</Trans> →
      </Link>
    );
  }
  if (status === 'done') {
    return (
      <Link
        to={phaseHref(phase.seq, 'forecast')}
        onClick={stop}
        data-tip={t`what was done — the executor's Completion Report and execution record`}
        className={ACTION_QUIET}
      >
        <Trans>Report</Trans> →
      </Link>
    );
  }
  // The criteria are all ticked: a run would redo finished work and tick nothing.
  // An unconfirmed phase needs the verifier again; an unreported one needs its
  // Completion Report written.
  if (status === 'unverified') {
    const again = reverifyAction(phase, reverify, onReverify, i18n);
    if (again === null) return null;
    return (
      <button
        type="button"
        disabled={again.disabled}
        data-tip={again.tip}
        onClick={(e) => {
          stop(e);
          again.onClick();
        }}
        className={ACTION_GO}
      >
        {again.label}
      </button>
    );
  }
  if (status === 'unreported') {
    return (
      <Link
        to={phaseHref(phase.seq, 'forecast')}
        onClick={stop}
        data-tip={t`the work is confirmed; the phase doc's Completion Report is empty`}
        className={ACTION_GO}
      >
        <Trans>Write the report</Trans> →
      </Link>
    );
  }
  if (!active || depsUnmet.length > 0) return null;
  if (executorBlocked(phase)) {
    return (
      <Link
        to={phaseHref(phase.seq, 'forecast')}
        onClick={stop}
        data-tip={t`the executor stopped on purpose and wrote why in the Completion Report — a retry of the same doc stops again; fix what it names in the doc and the retry comes back`}
        className={ACTION_ANSWER}
      >
        <Trans>Why it stopped</Trans> →
      </Link>
    );
  }
  const retry = isUnresolvedOutcome(phase.runOutcome);
  return (
    <button
      type="button"
      disabled={runBusy !== null || planRunning}
      data-tip={planRunning ? t`a whole-plan run is executing this plan` : t`run this phase headlessly in an isolated worktree`}
      onClick={(e) => {
        stop(e);
        onRun(phase.id);
      }}
      className={ACTION_GO}
    >
      {runBusy === phase.id ? '…' : retry ? <Trans>Retry</Trans> : <Trans>Run</Trans>}
    </button>
  );
}

/** `after #11 and #12`: the phases a line already past them came after. While one is
 * still open, the note itself says what the line waits for. */
function afterDeps(deps: readonly number[], locale: string): string {
  const list = new Intl.ListFormat(locale, { type: 'conjunction' }).format(deps.map((d) => `#${String(d)}`));
  return t`after ${list}`;
}

/** How long a run took, or has been going. */
export function runSpan(run: Session, now: number): string {
  const end = run.endedAt === null ? now : new Date(run.endedAt).getTime();
  return compactSpan(end - new Date(run.startedAt).getTime());
}

/** One run. `ruled` is the phase page's line: larger, with a hairline under it. */
export function RunRow({ run, now, ruled = false }: { run: Session; now: number; ruled?: boolean }): JSX.Element {
  const sessionHref = useSessionHref();
  const label = run.title ?? run.why ?? run.sessionUuid.slice(0, 8);
  const span = runSpan(run, now);
  return (
    <li>
      <Link
        to={sessionHref(run.sessionUuid)}
        className={`grid grid-cols-[18px_minmax(0,1fr)_auto] items-start gap-3 leading-[normal] transition-colors hover:text-brand ${
          ruled ? 'border-b border-line py-[9px]' : 'py-1.5'
        }`}
      >
        <StateGlyph state={sessionGlyph(run.status)} size={12} />
        <span className="min-w-0">
          <span className={`block truncate ${ruled ? 'text-[13px] font-medium text-ink' : 'text-[12.5px] text-ink-2'}`}>
            {label}
          </span>
          {run.model !== null && (
            <span className="mt-0.5 block font-mono text-[10.5px] text-ink-faint">{modelShortName(run.model)}</span>
          )}
        </span>
        <span className="text-right font-mono text-[10.5px] whitespace-nowrap text-ink-faint">
          {run.costUsd != null && <span className="text-ink-dim">{fmtSpent(run.costUsd)} · </span>}
          {span}
        </span>
      </Link>
    </li>
  );
}

export function PhaseLedger({
  epic,
  resolvedSeqs,
  sessions,
  terminalSessions,
  terms,
  phaseHref,
  now,
  ...controls
}: LedgerRunControls & {
  epic: Epic;
  resolvedSeqs: Set<number>;
  /** The plan's sessions; null until they load. */
  sessions: readonly Session[] | null;
  /** The plan's terminal sessions; a phase shows the ones that picked it. */
  terminalSessions: readonly TerminalSession[];
  /** The project's code-host vocabulary; null until it loads. */
  terms: ProviderTerms | null;
  phaseHref: (seq: number, tab: PhaseDetailTab) => string;
  now: number;
}): JSX.Element {
  const { t, i18n } = useLingui();
  const navigate = useNavigate();

  const costs = epic.phases.map((p) => phaseCost(phaseRuns(sessions, p.id)));
  const total = epic.phases.length;

  // The state of every phase that can still move — the one answer each row's
  // action comes from. A finished phase (or a plan that is not active) needs none.
  const open = epic.status === 'active' ? epic.phases.filter((p) => phaseStatus(p, resolvedSeqs) !== 'done') : [];
  const { states, refetch } = usePhaseStates(
    epic.taskId,
    open.map((p) => p.id),
  );
  // One line unfolded at a time: its answer, under it.
  const [unfolded, setUnfolded] = useState<number | null>(null);
  // An answer's rerun that did not start, one line under its row.
  const [notes, setNotes] = useState<ReadonlyMap<number, string>>(new Map());
  const note = (phaseId: number, text: string | null): void =>
    setNotes((prev) => {
      const next = new Map(prev);
      if (text === null) next.delete(phaseId);
      else next.set(phaseId, text);
      return next;
    });
  const rowState = (p: EpicPhase): PhaseState | null => {
    const st = states.get(p.id);
    return st !== undefined && st.blocker.code !== 'done' ? st : null;
  };

  return (
    <div className="@container">
      <SectionHead label={t`Phases · ${total}`} />
      <ol className="m-0 mt-2.5 list-none p-0">
        {epic.phases.map((p, i) => {
          const status = phaseStatus(p, resolvedSeqs);
          const depsUnmet = p.dependsOn.filter((seq) => !resolvedSeqs.has(seq));
          const pending = status === 'pending' || status === 'blocked';
          const elapsed = p.runStartedAt === null ? '' : compactSpan(now - Date.parse(p.runStartedAt));
          const seq = String(p.seq);
          const name = p.name;
          const st = rowState(p);
          const actionProps: PhaseNextActionProps | null =
            st === null
              ? null
              : {
                  taskId: epic.taskId,
                  phase: p,
                  state: st,
                  terms,
                  onRun: () => controls.onRun(p.id),
                  runDisabled: controls.runBusy !== null || controls.planRunning,
                  onChanged: () => refetch(p.id),
                  onRerun: (r) => note(p.id, r === null ? null : rerunText(r)),
                  phaseHref: (to) => phaseHref(to, 'overview'),
                  planPhases: epic.phases,
                  onRunPhase: controls.onRun,
                  compact: true,
                  open: unfolded === p.id,
                  onToggle: () => setUnfolded((cur) => (cur === p.id ? null : p.id)),
                };
          const rowNote = notes.get(p.id);
          return (
            <li key={p.id}>
              {/* The whole row opens the phase; the name is its link, for the keyboard and
                  a new tab. */}
              <div
                onClick={() => navigate(phaseHref(p.seq, 'overview'))}
                className={`${GRID} cursor-pointer items-start border-t border-line py-[11px] transition-colors hover:bg-surface2 @min-[560px]:items-center`}
              >
                <span className="pt-0.5 pl-[3px] @min-[560px]:pt-0">
                  <StateGlyph state={phaseGlyph(p, status)} size={12} />
                </span>
                <span className="hidden font-mono text-[11px] leading-[normal] text-ink-dim @min-[560px]:block">{seq}</span>
                <div className="min-w-0">
                  <div className="flex min-w-0 items-baseline gap-2">
                    <Link
                      to={phaseHref(p.seq, 'overview')}
                      onClick={(e) => e.stopPropagation()}
                      title={t`open phase`}
                      className={`min-w-0 text-[13px] leading-[1.35] font-medium text-pretty ${
                        pending ? 'text-ink-dim' : 'text-ink'
                      }`}
                    >
                      {name}
                    </Link>
                    {/* A live signal, and a control of its own: it does not open the phase. */}
                    <span className="shrink-0" onClick={(e) => e.stopPropagation()}>
                      <TerminalBadge sessions={terminalSessions.filter((s) => s.phaseId === String(p.id))} scope="phase" />
                    </span>
                  </div>
                  <div
                    className={`mt-0.5 text-[12px] leading-[1.4] @min-[560px]:truncate ${phaseNeedsYou(p) ? 'text-amber' : 'text-ink-dim'}`}
                  >
                    {[
                      phaseNote(p, status, depsUnmet, elapsed, terms?.changeShort ?? null),
                      ...(p.dependsOn.length > 0 && depsUnmet.length === 0 ? [afterDeps(p.dependsOn, i18n.locale)] : []),
                    ].join(' · ')}
                  </div>
                </div>
                <CriteriaCell phase={p} href={phaseHref(p.seq, 'criteria')} />
                <CostCell cost={costs[i] ?? null} />
                {/* The action is a control of its own: using it does not open the phase. */}
                <span
                  className="col-start-2 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 not-empty:mt-1.5 @min-[560px]:col-start-auto @min-[560px]:min-w-[104px] @min-[560px]:justify-end @min-[560px]:not-empty:mt-0"
                  onClick={(e) => e.stopPropagation()}
                >
                  <AcceptVerifyButton phase={p} accept={controls.acceptVerify} size="row" />
                  {actionProps !== null ? (
                    <PhaseNextAction {...actionProps} />
                  ) : (
                    <LedgerAction
                      phase={p}
                      status={status}
                      depsUnmet={depsUnmet}
                      active={epic.status === 'active'}
                      controls={controls}
                      phaseHref={phaseHref}
                    />
                  )}
                </span>
              </div>
              {actionProps !== null && unfolded === p.id && answerPanelKind(actionProps.state) !== null && (
                <div data-testid="ledger-answer" className="pb-4 pl-7 @min-[560px]:pl-16">
                  <PhaseAnswerPanel {...actionProps} />
                </div>
              )}
              {rowNote !== undefined && (
                <p role="status" className="pb-3 pl-7 @min-[560px]:pl-16 font-mono text-[11px] text-amber">
                  {rowNote}
                </p>
              )}
            </li>
          );
        })}
      </ol>
    </div>
  );
}
