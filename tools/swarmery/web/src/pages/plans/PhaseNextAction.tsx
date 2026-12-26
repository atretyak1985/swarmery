// A phase's ONE next action, from its state (Go internal/phasestate) — the
// control the state block shows above the tabs AND the phase ledger shows in a
// row's action column, so the two never offer different things (plan phase 9,
// SC-18/SC-19). Each blocker code renders exactly one primary element, marked
// `data-primary`: an enabled action ("action"), or a named wait with a link to
// what it waits on ("wait").
//
//   running         wait "the agent is working" + the live run's session
//   access-missing  RestoreAccessPanel (the steps only a human can do)
//   decision-open   the options as a choice; "Answer and rerun", "Only answer"
//                   beside it — a plan decision links to its planning turn
//   deps            DepsList: each dependency's link and its own action
//   verify-failed / not-started   Run / Retry, one click
//   branch-conflict Push and open a PR / Retry
//   already-landed  Close phase (confirmed: it deletes the branch)
//   not-pushed      Push and open a PR — one land {action:"pr"} (SC-11)
//   pr-open         Merge ↗; CI pending a wait on the PR; CI failure "Return to
//                   the agent" (confirmed); closed Push and open a PR again,
//                   with "Merged as another PR" beside it — or that form
//                   alone once the run branch is gone (landed-as)
//   manual-open     ManualChecklist — the [MANUAL] criteria, ticked here
//   skipped         Reopen the phase
//   done            nothing
//
// `compact` is the ledger's pill: the controls that need room (an answer form,
// the access steps, the checklist, a reopen reason) become a toggle, and the
// row renders PhaseAnswerPanel under itself — the answer unfolds in place, no
// navigation, no side panel.

import { AllowPathsField } from './AllowPathsField';
import { useLingui } from '@lingui/react/macro';
import { type ReactNode, useState } from 'react';
import { Link } from 'react-router-dom';
import { LandError, landPhase, refreshPhaseLanding } from '../../api';
import { answerPhaseDecision } from '../../api/guard';
import { depsOf, usePhaseState } from '../../api/phaseState';
import type {
  EpicPhase,
  PhaseDecisionRerun,
  PhaseState,
  PhaseStateDep,
  PhaseStateOption,
  ProviderTerms,
} from '../../api/types';
import { DecisionCard } from '../../components/place/DecisionCard';
import { Chevron } from '../../components/Chevron';
import { safeHref } from '../../lib/safeHref';
import { useSessionHref } from '../../lib/sessionHref';
import { CreateFollowUpPanel } from './CreateFollowUpPanel';
import { DepsList } from './DepsList';
import { LandedAsPanel } from './LandedAsPanel';
import { LandFailure, findMissSentence, unblockText } from './LandFailure';
import { ManualChecklist } from './ManualChecklist';
import { MergeCheck } from './MergeCheck';
import { type ConfirmableActionId, landRequestOf, PhaseActionModal } from './PhaseActionModal';
import { isSameOriginPath } from './PhaseCard';
import { NEUTRAL_TERMS } from './landingModel';
import { actionLabel, compactActionLabel, paramStr, waitText } from './phaseStateCopy';
import { RestoreAccessPanel } from './RestoreAccessPanel';
import { ReopenSkippedAction } from './SkipPhaseButton';
import { DECISION_NOTE_MAX, isStopDecision, usePhaseDecisionAnswer } from './usePhaseDecisionAnswer';

const BTN =
  'cursor-pointer rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:bg-brand/10 disabled:cursor-default disabled:opacity-50';
const BTN_QUIET =
  'rounded border border-line px-2.5 py-1 font-mono text-[11px] text-ink-dim hover:border-brand/60 hover:text-ink disabled:cursor-default disabled:opacity-50';
/** The ledger's action, words and not a box (PhaseLedger's ACTION). */
const LINE =
  'inline-flex min-h-6 cursor-pointer items-center gap-1 bg-transparent p-0 text-[13px] leading-[normal] font-medium whitespace-nowrap underline-offset-2 transition-colors hover:underline disabled:cursor-not-allowed disabled:opacity-50';
/** What the operator may do next. */
export const PILL = `${LINE} text-ink`;
/** What waits on the operator: a decision, a check, an access. */
const LINE_ANSWER = `${LINE} text-amber`;
const WAIT_NOTE = 'font-mono text-[11px] text-ink-dim';

function errMessage(e: unknown, terms: ProviderTerms | null): string {
  if (e instanceof LandError) return unblockText(e, terms);
  return e instanceof Error ? e.message : String(e);
}

/** What a compact row unfolds under itself; null when its action fits the pill. */
export type AnswerPanelKind = 'decision' | 'access' | 'manual' | 'reopen' | 'followup' | 'landedAs';

export function answerPanelKind(state: PhaseState): AnswerPanelKind | null {
  const { blocker, next } = state;
  if (blocker.code === 'skipped') return 'reopen';
  if (next === null) return null;
  if (blocker.code === 'access-missing' && next.id === 'restore-access') return 'access';
  if (next.id === 'answer-decision' && (next.options?.length ?? 0) > 0) return 'decision';
  if (next.id === 'manual-tick') return 'manual';
  if (next.id === 'create-follow-up') return 'followup';
  if (next.id === 'landed-as') return 'landedAs';
  return null;
}

/** The decision as a choice: a prompt, its options with what each does, a note
 *  (an agent-declared stop's own answer goes there), and two submits — answer
 *  and start the run it unblocks (`rerun`, D-1), or only record the answer.
 *  Picking IS the confirmation, so this never opens a modal. The form is
 *  usePhaseDecisionAnswer's, the same one Needs you answers with. */
export function DecisionAnswer({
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
  /** The answer is recorded; `rerun` is what the rerun did (null: none asked). */
  onAnswered: (rerun: PhaseDecisionRerun | null) => void;
}): JSX.Element {
  const { t } = useLingui();
  const form = usePhaseDecisionAnswer(options, allowOwn);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const submit = (rerun: boolean): void => {
    const payload = form.payload;
    if (payload === null) return;
    setBusy(true);
    setError(null);
    // paths ride along only for an allow on a pathless stop, so every other
    // answer keeps its exact call.
    (payload.paths.length > 0
      ? answerPhaseDecision(taskId, phaseId, decisionId, payload.option, payload.note, rerun, payload.paths)
      : answerPhaseDecision(taskId, phaseId, decisionId, payload.option, payload.note, rerun)
    )
      .then((r) => onAnswered(r))
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };
  const off = busy || form.payload === null;
  return (
    <div data-primary="action" className="w-full [&>div:first-child]:mt-0">
      <DecisionCard
        gate
        kind={decisionId}
        {...(trigger === null ? {} : { meta: trigger })}
        title={t`Pick an answer`}
        options={form.choices}
        picked={form.picked}
        onPick={form.pick}
        note={{ value: form.note, onChange: form.setNote, placeholder: form.notePlaceholder, maxLength: DECISION_NOTE_MAX }}
        primary={{ label: t`Answer and rerun`, onClick: () => submit(true), disabled: off }}
        primaryKey={false}
        secondary={{ label: t`Only answer`, onClick: () => submit(false), disabled: off }}
        secondaryKey={false}
      />
      <AllowPathsField form={form} />
      {error !== null && (
        <p role="alert" className="mt-1.5 font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}

/** "Find PR" (SC-20): ask the code host now for the run branch's change request
 *  (POST …/landing/refresh) — the impatient click beside the daemon's poller,
 *  which also records a PR opened by hand on the host. */
export function FindPrButton({
  taskId,
  phaseId,
  terms,
  onFound,
}: {
  taskId: number;
  phaseId: number;
  terms: ProviderTerms | null;
  onFound: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const changeShort = (terms ?? NEUTRAL_TERMS).changeShort;
  const find = (): void => {
    setBusy(true);
    setErr(null);
    refreshPhaseLanding(taskId, phaseId)
      .then(() => onFound())
      .catch((e: unknown) => setErr(e))
      .finally(() => setBusy(false));
  };
  const miss = err === null ? null : findMissSentence(err, terms);
  return (
    <>
      <button
        type="button"
        disabled={busy}
        onClick={find}
        data-tip={t`ask the code host now for this branch's ${changeShort}`}
        className={BTN_QUIET}
      >
        {busy ? t`looking…` : t`Find ${changeShort}`}
      </button>
      {err !== null &&
        (miss !== null ? (
          <p role="status" className="w-full font-mono text-[10.5px] text-ink-dim">
            {miss}
          </p>
        ) : (
          <div className="w-full">
            <LandFailure err={err} terms={terms} fix={{ taskId, phaseId, retry: find }} />
          </div>
        ))}
    </>
  );
}

export interface PhaseNextActionProps {
  taskId: number;
  phase: EpicPhase;
  state: PhaseState;
  terms: ProviderTerms | null;
  /** Start this phase's run (the page's run flow); null renders run/retry as a
   *  link to the phase, where its run lives (a dependency's row). */
  onRun: (() => void) | null;
  runDisabled?: boolean;
  /** Re-read the state (and the page) after anything this control changed. */
  onChanged: () => void;
  /** The answer's rerun outcome, for the caller's one line under the control. */
  onRerun?: (rerun: PhaseDecisionRerun | null) => void;
  /** Another phase of the plan, by seq; null names a dependency without a link. */
  phaseHref: ((seq: number) => string) | null;
  /** The plan's phases: a dependency's own action needs its row. */
  planPhases?: readonly EpicPhase[];
  /** Start another phase's run (a dependency's Run). */
  onRunPhase?: ((phaseId: number) => void) | null;
  /** The ledger's pill: forms become a toggle (`open`/`onToggle`). */
  compact?: boolean;
  open?: boolean;
  onToggle?: () => void;
  /** Inside a DepsList: a deps wait is a link, never another list. */
  nested?: boolean;
}

export function PhaseNextAction(props: PhaseNextActionProps): JSX.Element | null {
  const { taskId, phase, state, terms, onRun, runDisabled = false, onChanged, phaseHref, compact = false } = props;
  const { t } = useLingui();
  const sessionHref = useSessionHref();
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>(null);
  const [confirm, setConfirm] = useState<ConfirmableActionId | null>(null);
  const [namingOther, setNamingOther] = useState(false);
  const t2 = terms ?? NEUTRAL_TERMS;
  const { blocker, next } = state;
  const label = (id: string): string => (compact ? compactActionLabel(id, t2) : actionLabel(id, t2));
  const btn = compact ? PILL : BTN;
  const panel = answerPanelKind(state);

  // One click for every action that only moves the phase on.
  const land = (id: ConfirmableActionId): void => {
    const req = landRequestOf(id);
    if (req === null) return;
    setBusy(true);
    setErr(null);
    landPhase(taskId, phase.id, req)
      .then(() => onChanged())
      .catch((e: unknown) => {
        // A refusal usually means the state moved under the click (the branch
        // landed, the run started): show why AND re-read what is true now.
        setErr(e);
        onChanged();
      })
      .finally(() => setBusy(false));
  };

  const toggle = (text: string): JSX.Element => (
    <button
      type="button"
      data-primary="action"
      aria-expanded={props.open === true}
      onClick={(e) => {
        e.stopPropagation();
        props.onToggle?.();
      }}
      className={blocker.code === 'skipped' ? PILL : LINE_ANSWER}
    >
      {text} <Chevron open={props.open === true} className="" />
    </button>
  );

  const wait = (text: string, link: ReactNode, control: ReactNode = null): JSX.Element => (
    <span data-primary="wait" className="inline-flex flex-wrap items-center gap-1.5">
      {control}
      <span className={WAIT_NOTE}>{text}</span>
      {link}
    </span>
  );

  const sessionLink = (text: string): ReactNode =>
    phase.runSessionUuid === null ? null : (
      <Link to={sessionHref(phase.runSessionUuid)} onClick={(e) => e.stopPropagation()} className="font-mono text-[11px] text-brand hover:underline">
        {text}
      </Link>
    );

  const primary = ((): ReactNode => {
    if (blocker.code === 'done') return null;
    if (blocker.code === 'running') {
      if (compact) {
        return phase.runSessionUuid === null ? (
          <span data-primary="wait" className={WAIT_NOTE}>
            {t`working…`}
          </span>
        ) : (
          <Link
            data-primary="wait"
            to={sessionHref(phase.runSessionUuid)}
            onClick={(e) => e.stopPropagation()}
            data-tip={t`the agent is working — open its live run`}
            className={PILL}
          >
            {t`Watch live`} →
          </Link>
        );
      }
      return wait(t`The agent is working.`, sessionLink(t`open the live run →`));
    }
    if (blocker.code === 'skipped') {
      if (compact) return toggle(t`reopen`);
      return <ReopenSkippedAction taskId={taskId} phaseId={phase.id} onReopened={onChanged} />;
    }
    if (blocker.code === 'deps') {
      const deps = depsOf(blocker.params);
      if (compact || props.nested === true || deps.length === 0) {
        const first = deps[0];
        const text = first === undefined ? t`waits on other phases` : t`waits on #${String(first.seq)}`;
        const to = first !== undefined && first.seq > 0 && phaseHref !== null ? phaseHref(first.seq) : null;
        // The ledger's note already says which phase it waits for.
        if (compact) return null;
        return to === null ? (
          <span data-primary="wait" className={WAIT_NOTE}>
            {text}
          </span>
        ) : (
          <Link data-primary="wait" to={to} onClick={(e) => e.stopPropagation()} className={`${WAIT_NOTE} text-ink hover:underline`}>
            {text} →
          </Link>
        );
      }
      return (
        <DepsList
          deps={deps}
          phaseHref={phaseHref}
          renderAction={(dep) => (
            <DepAction
              taskId={taskId}
              dep={dep}
              terms={terms}
              phaseHref={phaseHref}
              planPhases={props.planPhases ?? []}
              onRunPhase={props.onRunPhase ?? null}
              onChanged={onChanged}
            />
          )}
        />
      );
    }
    if (next === null) return null;

    if (blocker.code === 'access-missing' && next.id === 'restore-access') {
      if (compact) return toggle(label('restore-access'));
      return <AnswerPanel kind="access" {...props} />;
    }
    if (next.id === 'answer-decision') {
      if (panel === 'decision') {
        if (compact) return toggle(label('answer-decision'));
        return <AnswerPanel kind="decision" {...props} />;
      }
      // A plan decision carries no inline options — it is taken on its
      // planning turn. `href` is a same-origin dashboard path
      // (phasegate.PlanningTurnLink), never an absolute URL, so safeHref
      // (which rejects relative paths) would always say no link.
      if (next.href !== undefined && isSameOriginPath(next.href)) {
        return (
          <a data-primary="action" href={next.href} onClick={(e) => e.stopPropagation()} className={btn}>
            {compact ? t`answer in planning` : t`Answer in planning`} →
          </a>
        );
      }
      return null;
    }
    if (next.id === 'manual-tick') {
      if (compact) return toggle(label('manual-tick'));
      return <AnswerPanel kind="manual" {...props} />;
    }
    if (next.id === 'create-follow-up') {
      if (compact) return toggle(label('create-follow-up'));
      return <AnswerPanel kind="followup" {...props} />;
    }
    if (next.id === 'landed-as' && next.enabled) {
      if (compact) return toggle(label('landed-as'));
      return <AnswerPanel kind="landedAs" {...props} />;
    }
    if (next.id === 'merge-pr') {
      const href = safeHref(next.href);
      // Beside the merge control (never in the ledger's pill): read the change
      // request now, and again when the operator comes back from the host — a
      // merge done there otherwise waits for the daemon's next poll.
      const check = compact ? null : <MergeCheck taskId={taskId} phaseId={phase.id} onChanged={onChanged} />;
      if (next.enabled && href !== null) {
        const link = (
          <a data-primary="action" href={href} target="_blank" rel="noreferrer" onClick={(e) => e.stopPropagation()} className={btn}>
            {label('merge-pr')} ↗
          </a>
        );
        return check === null ? (
          link
        ) : (
          <span className="inline-flex flex-wrap items-center gap-1.5">
            {link}
            {check}
          </span>
        );
      }
      // Not mergeable yet: a real disabled button, never an `<a aria-disabled>`
      // (which still navigates), and the wait names what it waits on — the
      // change request's checks, linked.
      const prLink =
        href === null ? null : (
          <a href={href} target="_blank" rel="noreferrer" onClick={(e) => e.stopPropagation()} className="font-mono text-[11px] text-brand hover:underline">
            {t`open the ${t2.changeShort} ↗`}
          </a>
        );
      if (compact) {
        return href === null ? (
          <span data-primary="wait" className={WAIT_NOTE}>
            {t`checks running`}
          </span>
        ) : (
          <a data-primary="wait" href={href} target="_blank" rel="noreferrer" onClick={(e) => e.stopPropagation()} className={PILL}>
            {t`checks running ↗`}
          </a>
        );
      }
      return wait(
        next.waitingFor !== undefined ? waitText(next.waitingFor.code) : t`waiting`,
        <>
          {prLink}
          {check}
        </>,
        <button type="button" disabled className={BTN}>
          {label('merge-pr')}
        </button>,
      );
    }
    if (next.id === 'wait') {
      const text = next.waitingFor !== undefined ? waitText(next.waitingFor.code) : t`waiting`;
      return compact ? (
        <span data-primary="wait" className={WAIT_NOTE}>
          {text}
        </span>
      ) : (
        wait(text, sessionLink(t`open the last run →`))
      );
    }
    if (!next.enabled) {
      // An action the daemon holds back (the last run is still settling): the
      // control is there, disabled, with what it waits on named beside it.
      const text = next.waitingFor !== undefined ? waitText(next.waitingFor.code) : t`waiting`;
      if (compact) {
        return (
          <span data-primary="wait" className={WAIT_NOTE} data-tip={text}>
            {text}
          </span>
        );
      }
      return wait(
        text,
        sessionLink(t`open the last run →`),
        <button type="button" disabled className={BTN}>
          {label(next.id)}
        </button>,
      );
    }
    switch (next.id) {
      case 'run':
      case 'retry':
        if (onRun === null) {
          return phaseHref === null ? null : (
            <Link data-primary="action" to={phaseHref(phase.seq)} className={btn}>
              {label(next.id)} →
            </Link>
          );
        }
        return (
          <button
            type="button"
            data-primary="action"
            disabled={runDisabled || phase.operatorOnly === true}
            title={phase.operatorOnly === true ? phase.operatorOnlyReason : undefined}
            onClick={(e) => {
              e.stopPropagation();
              onRun();
            }}
            className={btn}
          >
            {label(next.id)}
          </button>
        );
      case 'push-pr':
      case 'open-pr':
        return (
          <button
            type="button"
            data-primary="action"
            disabled={busy}
            onClick={(e) => {
              e.stopPropagation();
              land(next.id as ConfirmableActionId);
            }}
            className={btn}
          >
            {busy ? t`pushing…` : label(next.id)}
          </button>
        );
      case 'return-ci':
      case 'close-phase':
        // The two that cannot simply be redone: close deletes the run branch,
        // return-ci starts the agent again on red checks — both say so first.
        return (
          <button
            type="button"
            data-primary="action"
            onClick={(e) => {
              e.stopPropagation();
              setConfirm(next.id as ConfirmableActionId);
            }}
            data-tip={next.id === 'return-ci' ? t`the ${t2.changeShort}'s checks failed` : undefined}
            className={btn}
          >
            {label(next.id)}
          </button>
        );
      default:
        return null;
    }
  })();

  if (primary === null) return null;
  // A change request closed because its work went in through another one: beside
  // opening a new one, the operator may name the one that was merged.
  const closedPr = !compact && blocker.code === 'pr-open' && next?.id === 'push-pr' && paramStr(blocker.params, 'state') === 'closed';
  return (
    <>
      {primary}
      {closedPr && (
        <button type="button" aria-expanded={namingOther} onClick={() => setNamingOther((v) => !v)} className={BTN_QUIET}>
          {actionLabel('landed-as', t2)}
        </button>
      )}
      {closedPr && namingOther && <LandedAsPanel taskId={taskId} phaseId={phase.id} terms={terms} onChanged={onChanged} />}
      {err !== null &&
        (compact ? (
          <span role="alert" className="block max-w-[140px] truncate font-mono text-[10px] text-red" title={errMessage(err, terms)}>
            {errMessage(err, terms)}
          </span>
        ) : (
          <div className="w-full">
            <LandFailure err={err} terms={terms} fix={{ taskId, phaseId: phase.id, retry: () => land('push-pr') }} />
          </div>
        ))}
      {confirm !== null && (
        <PhaseActionModal
          actionId={confirm}
          taskId={taskId}
          phaseId={phase.id}
          terms={terms}
          onRun={() => onRun?.()}
          onClose={() => setConfirm(null)}
          onChanged={onChanged}
        />
      )}
    </>
  );
}

/** The control a compact row unfolds under itself, or — on the state block —
 *  the inline form itself: the decision's answer, the access steps, the
 *  [MANUAL] checklist, or a skipped phase's reopen. */
export function PhaseAnswerPanel(props: PhaseNextActionProps): JSX.Element | null {
  const kind = answerPanelKind(props.state);
  return kind === null ? null : <AnswerPanel kind={kind} {...props} />;
}

function AnswerPanel({ kind, ...props }: PhaseNextActionProps & { kind: AnswerPanelKind }): JSX.Element | null {
  const { taskId, phase, state, terms, onChanged, onRerun } = props;
  const { blocker, next } = state;
  const answered = (rerun: PhaseDecisionRerun | null): void => {
    onRerun?.(rerun);
    onChanged();
  };
  const allowOwn = isStopDecision(blocker);
  const trigger = paramStr(blocker.params, 'trigger');
  switch (kind) {
    case 'reopen':
      return <ReopenSkippedAction taskId={taskId} phaseId={phase.id} startOpen={props.compact === true} onReopened={onChanged} />;
    case 'manual':
      return (
        <div data-primary="action" className="w-full">
          <ManualChecklist taskId={taskId} phaseId={phase.id} path={phase.docRelPath} version={phase.docUpdatedAt} onChanged={onChanged} />
        </div>
      );
    case 'followup':
      return (
        <div data-primary="action" className="w-full">
          <CreateFollowUpPanel taskId={taskId} phaseId={phase.id} path={phase.docRelPath} version={phase.docUpdatedAt} onChanged={onChanged} />
        </div>
      );
    case 'landedAs':
      return (
        <div data-primary="action" className="w-full">
          <LandedAsPanel taskId={taskId} phaseId={phase.id} terms={terms} onChanged={onChanged} />
        </div>
      );
    case 'decision': {
      const decisionId = paramStr(blocker.params, 'decisionId');
      if (decisionId === null || next === null) return null;
      return (
        <DecisionAnswer
          key={decisionId}
          taskId={taskId}
          phaseId={phase.id}
          decisionId={decisionId}
          options={next.options ?? []}
          allowOwn={allowOwn}
          trigger={trigger}
          onAnswered={answered}
        />
      );
    }
    case 'access': {
      const decisionId = paramStr(blocker.params, 'decisionId');
      if (decisionId === null || next === null) return null;
      const options = next.options ?? [];
      return (
        <div data-primary="action" className="w-full">
          <RestoreAccessPanel
            taskId={taskId}
            phaseId={phase.id}
            decisionId={decisionId}
            reason={paramStr(blocker.params, 'question')}
            needs={next.needs ?? []}
            terms={terms}
            answerOtherwise={
              options.length > 0 ? (
                <DecisionAnswer
                  taskId={taskId}
                  phaseId={phase.id}
                  decisionId={decisionId}
                  options={options}
                  allowOwn={allowOwn}
                  trigger={trigger}
                  onAnswered={answered}
                />
              ) : null
            }
            onChanged={onChanged}
          />
        </div>
      );
    }
  }
}

/** A dependency's own action, beside its name in DepsList: that phase's state,
 *  read on its own (depth 1 — its own dependencies are a link, not a list),
 *  and its one action in the compact form, unfolding under the dependency. */
function DepAction({
  taskId,
  dep,
  terms,
  phaseHref,
  planPhases,
  onRunPhase,
  onChanged,
}: {
  taskId: number;
  dep: PhaseStateDep;
  terms: ProviderTerms | null;
  phaseHref: ((seq: number) => string) | null;
  planPhases: readonly EpicPhase[];
  onRunPhase: ((phaseId: number) => void) | null;
  onChanged: () => void;
}): JSX.Element | null {
  const depPhase = dep.phaseId === undefined ? undefined : planPhases.find((p) => p.id === dep.phaseId);
  if (depPhase === undefined) return null;
  return (
    <DepActionFor
      taskId={taskId}
      phase={depPhase}
      terms={terms}
      phaseHref={phaseHref}
      onRunPhase={onRunPhase}
      onChanged={onChanged}
    />
  );
}

function DepActionFor({
  taskId,
  phase,
  terms,
  phaseHref,
  onRunPhase,
  onChanged,
}: {
  taskId: number;
  phase: EpicPhase;
  terms: ProviderTerms | null;
  phaseHref: ((seq: number) => string) | null;
  onRunPhase: ((phaseId: number) => void) | null;
  onChanged: () => void;
}): JSX.Element | null {
  const { state, refetch } = usePhaseState(taskId, phase.id);
  const [open, setOpen] = useState(false);
  if (state === null) return null;
  const changed = (): void => {
    refetch();
    onChanged();
  };
  const shared: PhaseNextActionProps = {
    taskId,
    phase,
    state,
    terms,
    onRun: onRunPhase === null ? null : () => onRunPhase(phase.id),
    onChanged: changed,
    phaseHref,
    compact: true,
    nested: true,
    open,
    onToggle: () => setOpen((v) => !v),
  };
  return (
    <>
      <PhaseNextAction {...shared} />
      {open && (
        <div className="w-full">
          <PhaseAnswerPanel {...shared} />
        </div>
      )}
    </>
  );
}
