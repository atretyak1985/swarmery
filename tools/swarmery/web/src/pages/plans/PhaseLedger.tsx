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

import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { usePhaseStates } from '../../api/phaseState';
import type { Epic, EpicPhase, PhaseState, ProviderTerms, Session, TerminalSession } from '../../api/types';
import { StateGlyph } from '../../components/place/StateGlyph';
import type { OffPlanBand } from '../../lib/offPlan';
import { fmtElapsed } from '../../lib/format';
import { useSessionHref } from '../../lib/sessionHref';
import { modelShortName } from '../../lib/sessionModelChip';
import { compactSpan } from '../../lib/sessionsView';
import { isUnresolvedOutcome } from './phaseChips';
import {
  executorBlocked,
  heldByDecision,
  phaseCost,
  phaseCostBand,
  phaseGlyph,
  phaseNote,
  phaseRuns,
  phaseStage,
  sessionGlyph,
  stageLabel,
  type PhaseStage,
} from './phaseLedgerModel';
import { fmtSpent, phaseAnswerTab, phaseNeedsYou, phasesLanded, phaseStatus, type PhaseStatus } from './planModel';
import { answerPanelKind, PhaseAnswerPanel, PhaseNextAction, type PhaseNextActionProps } from './PhaseNextAction';
import { rerunText } from './phaseStateCopy';
import type { PhaseDetailTab } from './plansTarget';
import { TerminalBadge } from './TerminalBadge';
import { reverifyAction, type Reverify } from './useReverify';
import type { AcceptVerifyControl } from './useAcceptVerify';
import { AcceptVerifyButton } from './phaseChips';

/** Below `desk` the stage and the cost drop out: the note still says where it is.
 * Every line is its own grid, so no column may size to its content: an `auto` action
 * column grew on the one line with a wide pill and pushed that line's stage, cost and
 * criteria off the header. 140px holds the widest pill, uk "позначити критерії" (137px). */
const GRID =
  'grid grid-cols-[18px_24px_minmax(0,1fr)_auto] gap-[10px] desk:grid-cols-[18px_24px_minmax(0,1fr)_72px_56px_64px_140px]';

const PILL =
  'inline-flex items-center rounded-md border px-2 py-[3px] font-mono text-[11px] leading-[normal] whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-50';

export const STAGE_TONE: Record<PhaseStage, string> = {
  decision: 'text-brand',
  manual: 'text-brand',
  review: 'text-green',
  landed: 'text-ink-faint',
  exec: 'text-ink-faint',
  none: 'text-ink-faint',
};

const BAND_FILL: Record<OffPlanBand, string> = {
  'on plan': 'bg-green',
  'off plan': 'bg-amber', // i18n-ignore — band key
  'far off plan': 'bg-red', // i18n-ignore — band key
};

function StageLabel({ stage }: { stage: PhaseStage }): JSX.Element {
  return (
    <span className={`hidden font-mono text-[11px] leading-[normal] desk:block ${STAGE_TONE[stage]}`}>
      {stageLabel(stage)}
    </span>
  );
}

/** The cost and a bar of its share against the plan's costliest phase. No tick: a
 * forecast in dollars does not exist (plan D-5). */
function CostCell({ cost, maxCost, band }: { cost: number | null; maxCost: number; band: OffPlanBand | null }): JSX.Element {
  const width = cost === null || maxCost === 0 ? 0 : Math.round((cost / maxCost) * 100);
  return (
    <div className="hidden flex-col gap-[3px] desk:flex">
      <span className="font-mono text-[11px] leading-[normal] text-ink-dim">{cost === null ? '—' : fmtSpent(cost)}</span>
      <span className="relative block h-1 overflow-hidden rounded-[2px] bg-line">
        <span
          className={`absolute top-0 left-0 h-full ${band === null ? 'bg-ink-faint' : BAND_FILL[band]}`}
          style={{ width: `${String(width)}%` }}
        />
      </span>
    </div>
  );
}

/** Past this many criteria one dash per criterion gets too thin to read, so the bar
 * turns into three proportional runs in the same order. */
const MAX_DASHES = 12;

type CriterionMark = 'ticked' | 'manual' | 'open';

const MARK_FILL: Record<CriterionMark, string> = {
  ticked: 'bg-green',
  manual: 'bg-brand',
  open: 'bg-line',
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

/** Ticked of all acceptance criteria, over a dash per criterion: green ticked, brand
 * for a `[MANUAL]` one that waits on a person, dim still open. The count is green once
 * every one is ticked and brand while a `[MANUAL]` one waits. A link to the phase's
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
    return <span className="hidden font-mono text-[11px] leading-[normal] text-ink-faint desk:block">—</span>;
  }
  const tone = done >= total ? 'text-green' : manualOpen > 0 ? 'text-brand' : 'text-ink-dim';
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
      className="group hidden flex-col gap-[3px] desk:flex"
    >
      <span
        className={`font-mono text-[11px] leading-[normal] whitespace-nowrap underline-offset-2 group-hover:underline ${tone}`}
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
  onCancelRun: (phaseId: number) => void;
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
  const { runBusy, planRunning, onRun, onCancelRun, reverify, onReverify } = controls;
  const stop = (e: { stopPropagation: () => void }): void => e.stopPropagation();
  if (phaseNeedsYou(phase)) {
    // A decision is answered in the phase's own details, on the tab that holds
    // its form (Review for a guard stop or a review decision, Story for a plan
    // decision's planning-turn link) — never the queue.
    return heldByDecision(phase) ? (
      <Link
        to={phaseHref(phase.seq, phaseAnswerTab(phase))}
        onClick={stop}
        className={`${PILL} border-brand/60 bg-brand-bg text-brand hover:border-brand`}
      >
        <Trans>answer</Trans>
      </Link>
    ) : (
      <Link
        to={phaseHref(phase.seq, 'criteria')}
        onClick={stop}
        className={`${PILL} border-brand/60 bg-brand-bg text-brand hover:border-brand`}
      >
        <Trans>tick criteria</Trans>
      </Link>
    );
  }
  if (phase.runState === 'running') {
    return (
      <button
        type="button"
        disabled={runBusy !== null}
        onClick={(e) => {
          stop(e);
          onCancelRun(phase.id);
        }}
        className={`${PILL} border-red/50 text-red hover:bg-red/10`}
      >
        {runBusy === phase.id ? '…' : <Trans>stop</Trans>}
      </button>
    );
  }
  if (status === 'done') {
    return (
      <Link
        to={phaseHref(phase.seq, 'report')}
        onClick={stop}
        data-tip={t`what was done — the executor's Completion Report and execution record`}
        className="font-mono text-[11px] leading-[normal] whitespace-nowrap text-green underline-offset-2 hover:underline"
      >
        <Trans>✓ report</Trans>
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
        className={`${PILL} border-brand/60 text-brand hover:bg-brand-bg`}
      >
        {again.label}
      </button>
    );
  }
  if (status === 'unreported') {
    return (
      <Link
        to={phaseHref(phase.seq, 'report')}
        onClick={stop}
        data-tip={t`the work is confirmed; the phase doc's Completion Report is empty`}
        className={`${PILL} border-brand/60 text-brand hover:bg-brand-bg`}
      >
        <Trans>write report</Trans>
      </Link>
    );
  }
  if (!active || depsUnmet.length > 0) return null;
  if (executorBlocked(phase)) {
    return (
      <Link
        to={phaseHref(phase.seq, 'report')}
        onClick={stop}
        data-tip={t`the executor stopped on purpose and wrote why in the Completion Report — a retry of the same doc stops again; fix what it names in the doc and the retry comes back`}
        className={`${PILL} border-amber/40 bg-amber/10 text-amber hover:border-amber`}
      >
        <Trans>blocked · why</Trans>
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
      className={`${PILL} border-brand/60 text-brand hover:bg-brand-bg`}
    >
      {runBusy === phase.id ? '…' : retry ? <Trans>↻ retry</Trans> : <Trans>▶ run</Trans>}
    </button>
  );
}

/** A line's action from its state: the state block's own control, compact; a live
 *  run keeps its stop beside the wait. */
function StateAction({
  props,
  controls,
}: {
  props: PhaseNextActionProps;
  controls: LedgerRunControls;
}): JSX.Element {
  const { t } = useLingui();
  const running = props.state.blocker.code === 'running';
  return (
    <span className="flex flex-col items-end gap-0.5">
      <span className="flex items-center gap-1">
        <PhaseNextAction {...props} />
        {running && (
          <button
            type="button"
            aria-label={t`stop`}
            data-tip={t`stop this phase's run`}
            disabled={controls.runBusy !== null}
            onClick={() => controls.onCancelRun(props.phase.id)}
            className={`${PILL} border-red/50 text-red hover:bg-red/10`}
          >
            {controls.runBusy === props.phase.id ? '…' : '■'}
          </button>
        )}
      </span>
    </span>
  );
}

/** Which phases this one waits for: a landed one in green, an open one faint. */
function DependsOn({ deps, resolvedSeqs }: { deps: readonly number[]; resolvedSeqs: Set<number> }): JSX.Element {
  const { t } = useLingui();
  return (
    <span className="flex shrink-0 items-baseline gap-1 font-mono text-[10.5px] leading-[normal] whitespace-nowrap text-ink-faint">
      <Trans>depends on</Trans>
      {deps.map((dep) => (
        <span
          key={dep}
          className={resolvedSeqs.has(dep) ? 'text-green' : 'text-ink-dim'}
          data-tip={resolvedSeqs.has(dep) ? t`dependency resolved` : t`dependency pending`}
        >
          #{dep}
        </span>
      ))}
    </span>
  );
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
  const { t } = useLingui();
  const navigate = useNavigate();

  const costs = epic.phases.map((p) => phaseCost(phaseRuns(sessions, p.id)));
  const maxCost = Math.max(0, ...costs.flatMap((c) => (c === null ? [] : [c])));

  const total = epic.phases.length;
  const landed = phasesLanded(epic, resolvedSeqs);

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
    <div>
      <div className="flex items-baseline gap-2 font-mono text-[10px] leading-[normal] text-ink-faint">
        <span className="tracking-[0.12em] uppercase">
          <Trans>Phases</Trans>
        </span>
        <span>{t`${total} · ${landed} landed`}</span>
      </div>
      <div
        className={`${GRID} mt-2.5 border-b border-line pb-1.5 font-mono text-[10px] leading-[normal] tracking-[0.1em] text-ink-faint uppercase`}
      >
        <span />
        <span>#</span>
        <span>
          <Trans>phase</Trans>
        </span>
        <span className="hidden desk:block">
          <Trans>stage</Trans>
        </span>
        <span className="hidden desk:block">
          <Trans>cost</Trans>
        </span>
        <span className="hidden desk:block">
          <Trans>criteria</Trans>
        </span>
        <span className="text-right">
          <Trans>action</Trans>
        </span>
      </div>
      <ol>
        {epic.phases.map((p, i) => {
          const status = phaseStatus(p, resolvedSeqs);
          const depsUnmet = p.dependsOn.filter((seq) => !resolvedSeqs.has(seq));
          const pending = status === 'pending' || status === 'blocked';
          const elapsed = p.runStartedAt === null ? '' : fmtElapsed(p.runStartedAt, now);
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
                  phaseHref: (to) => phaseHref(to, 'story'),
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
                onClick={() => navigate(phaseHref(p.seq, 'story'))}
                className={`${GRID} cursor-pointer items-center border-b border-line py-[10px] transition-colors hover:bg-surface2`}
              >
                <StateGlyph state={phaseGlyph(p, status)} size={12} />
                <span className="font-mono text-[11px] leading-[normal] text-ink-faint">{seq}</span>
                <div className="min-w-0">
                  <div className="flex min-w-0 items-baseline gap-2">
                    <Link
                      to={phaseHref(p.seq, 'story')}
                      onClick={(e) => e.stopPropagation()}
                      title={t`open phase`}
                      className={`min-w-0 text-[13px] leading-[1.35] font-medium text-pretty transition-colors hover:text-brand ${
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
                  <div className="mt-0.5 flex min-w-0 items-baseline gap-2">
                    <span
                      className={`min-w-0 truncate text-[12px] leading-[normal] ${phaseNeedsYou(p) ? 'text-brand' : 'text-ink-dim'}`}
                    >
                      {phaseNote(p, status, depsUnmet, elapsed, terms?.changeShort ?? null)}
                    </span>
                    {p.dependsOn.length > 0 && <DependsOn deps={p.dependsOn} resolvedSeqs={resolvedSeqs} />}
                  </div>
                </div>
                <StageLabel stage={phaseStage(p, status)} />
                <CostCell cost={costs[i] ?? null} maxCost={maxCost} band={phaseCostBand(p)} />
                <CriteriaCell phase={p} href={phaseHref(p.seq, 'criteria')} />
                {/* The action is a control of its own: using it does not open the phase. */}
                <span className="flex items-center justify-end gap-1" onClick={(e) => e.stopPropagation()}>
                  <AcceptVerifyButton phase={p} accept={controls.acceptVerify} size="row" />
                  {actionProps !== null ? (
                    <StateAction props={actionProps} controls={controls} />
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
                <div data-testid="ledger-answer" className="border-b border-line py-3 pr-1 pl-[52px]">
                  <PhaseAnswerPanel {...actionProps} />
                </div>
              )}
              {rowNote !== undefined && (
                <p role="status" className="border-b border-line py-1.5 pl-[52px] font-mono text-[11px] text-amber">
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
