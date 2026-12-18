// One phase's page, in place of the plan: its blocker, its name, its
// actions, and the six tabs' bodies. PhasePanel is the shell around them.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { type ReactNode, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { togglePlanCheckbox } from '../../api';
import type { DecisionHoldRef, Epic, EpicPhase, PlanRevision, ProviderTerms, Session } from '../../api/types';
import { BlockerBanner } from '../../components/place/DetailHeader';
import { actionClass } from '../../components/place/PageDetail';
import type { NumberItem } from '../../components/place/NumbersStrip';
import { Loading } from '../../components/ui';
import { fmtAgo, fmtElapsed } from '../../lib/format';
import { InlineMarkdown, Markdown } from '../../lib/markdown';
import { safeHref } from '../../lib/safeHref';
import { useSessionHref } from '../../lib/sessionHref';
import { useProjectWorkspace } from '../../workspace/ProjectContext';
import { CriterionLint } from './CriterionLint';
import { ForecastStory } from './ForecastStory';
import { ForecastSection, forecastsOf, RailSection } from './ForecastVsActual';
import { LandCriterionAction } from './LandCriterionAction';
import { isLandingInFlight } from './landingModel';
import { runSpan, STAGE_TONE } from './PhaseLedger';
import {
  phaseCost,
  phaseNote,
  phaseRuns,
  phaseStage,
  phaseStateLine,
  heldByDecision,
  stageLabel,
} from './phaseLedgerModel';
import { PhaseCard } from './PhaseCard';
import { AcceptVerifyButton, isUnresolvedOutcome, ReverifyButton } from './phaseChips';
import type { AcceptVerifyControl } from './useAcceptVerify';
import { PhasePanel } from './PhasePanel';
import { PhasePipeline } from './PhasePipeline';
import { usePhaseState } from '../../api/phaseState';
import {
  DocModelChip,
  type PhaseRunEffort,
  PhaseRunEffortPicker,
  type PhaseRunModel,
  PhaseRunModelPicker,
  RunModelChip,
} from './PhaseRunPickers';
import { PhaseStateBlock } from './PhaseStateBlock';
import { CriterionRestoredMark, restoredCriteria } from './CriterionRestoredMark';
import { PlainSummary } from './PlainSummary';
import { type Check, DocEditor, extractChecks } from './planDetailShell';
import {
  computeResolvedSeqs,
  extractSection,
  fmtSpent,
  phaseAnswerTab,
  phaseGoal,
  phaseNeedsYou,
  phaseStatus,
} from './planModel';
import type { PhaseDetailTab } from './plansTarget';
import { focusPhaseAnswer } from './usePhaseDecisionAnswer';
import { usePlanDoc } from './usePlanDoc';
import { reverifyAction, type Reverify } from './useReverify';
import { WorkaroundHits } from './WorkaroundHits';
import { Chevron } from '../../components/Chevron';

type CriterionKind = 'auto' | 'manual' | 'land';

const KIND_CHIP: Record<CriterionKind, string> = {
  auto: 'rounded-full border-line-strong text-ink-faint',
  manual: 'rounded-[3px] border-brand text-brand',
  land: 'rounded-full border-blue text-blue',
};

const KIND_MARK = {
  manual: '[MANUAL]', // i18n-ignore — the doc's own marker
  land: '[LAND]', // i18n-ignore — the doc's own marker
} as const;

const KIND_TAG = /\[(MANUAL|LAND)\]/i;

/** The doc's `[MANUAL]`/`[LAND]` marker, and the criterion without it. */
function criterionParts(text: string): { kind: CriterionKind; text: string } {
  const tag = KIND_TAG.exec(text)?.[1]?.toUpperCase();
  const kind: CriterionKind = tag === 'MANUAL' ? 'manual' : tag === 'LAND' ? 'land' : 'auto';
  return { kind, text: text.replace(KIND_TAG, '').replace(/\s+/g, ' ').trim() };
}

/** Acceptance criteria, ticked in the doc (the box flips that exact line). `lint`
 * renders under a row (the class-marker hint) and `action` under it (the [LAND]
 * action) — beside the box, never instead of it. */
function ChecksList({
  checks,
  onToggle,
  busyLine,
  lint,
  action,
}: {
  checks: Check[];
  onToggle: (c: Check) => void;
  busyLine: number | null;
  lint: (c: Check) => ReactNode;
  action: (c: Check) => ReactNode;
}): JSX.Element {
  const { t } = useLingui();
  return (
    <ul className="m-0 list-none p-0">
      {checks.map((c) => {
        const { kind, text } = criterionParts(c.text);
        return (
          <li
            key={c.line}
            className="grid grid-cols-[18px_minmax(0,1fr)_auto] items-start gap-3 border-b border-line py-[9px]"
          >
            <button
              type="button"
              disabled={busyLine === c.line}
              aria-pressed={c.done}
              aria-label={text}
              onClick={() => onToggle(c)}
              data-tip={c.done ? t`un-tick this criterion in the doc` : t`tick this criterion in the doc`}
              className={`mt-px size-4 cursor-pointer rounded-[4px] border p-0 text-center font-mono text-[11px] leading-4 disabled:opacity-50 ${
                c.done
                  ? 'border-green bg-green-bg text-green'
                  : `bg-transparent text-transparent ${kind === 'manual' ? 'border-brand' : 'border-line-strong'}`
              }`}
            >
              <span aria-hidden="true">✓</span>
            </button>
            <div className="min-w-0">
              <div className={`text-[13px] leading-normal break-words ${c.done ? 'text-ink-dim' : 'text-ink'}`}>
                <InlineMarkdown text={text} />
              </div>
              {lint(c)}
              {action(c)}
            </div>
            <span
              className={`border px-[7px] py-px font-mono text-[10px] leading-[normal] font-bold whitespace-nowrap ${KIND_CHIP[kind]}`}
            >
              {kind === 'auto' ? t`auto` : KIND_MARK[kind]}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

/** One phase's page, tabbed: Story (what the phase is for and the PhaseCard's
 * holds and meta), Plain words (the doc's own section, else a generated one),
 * Criteria (interactive checks + the doc), Runs (its sessions, run state,
 * diagnosis, provenance), Review (what the agent did, Verify/Review/test-first
 * checks and the review findings — the detail half of PhaseStateBlock), Report (forecast against what happened, and what was
 * shipped), and Edit (raw markdown), reached by the `edit` action. */
export function PhaseDetailPanel({
  epic,
  phase,
  tab,
  onTab,
  tabHref,
  onStep,
  onBack,
  sessions,
  runBusy,
  planRunning,
  phaseRunModel,
  onPhaseRunModel,
  phaseRunEffort,
  onPhaseRunEffort,
  onRetry,
  onCancelRun,
  reverify,
  onReverify,
  acceptVerify = null,
  now,
  onDocChanged,
  revisions,
  onOpenRevisions,
  terms,
  phaseHref,
  onRunPhase,
  decisionHref,
}: {
  epic: Epic;
  phase: EpicPhase;
  tab: PhaseDetailTab;
  onTab: (tab: PhaseDetailTab) => void;
  /** Each panel tab's URL — makes the tabs real links. */
  tabHref?: ((tab: PhaseDetailTab) => string) | undefined;
  /** Open the neighbouring phase by seq (↑/↓), keeping the tab. */
  onStep: (seq: number) => void;
  /** Back to the plan. */
  onBack: () => void;
  /** The plan's sessions; null until they load. */
  sessions: readonly Session[] | null;
  runBusy: number | null;
  /** A whole-plan run owns the phase docs — per-phase runs stand down. */
  planRunning: boolean;
  phaseRunModel: PhaseRunModel;
  onPhaseRunModel: (m: PhaseRunModel) => void;
  phaseRunEffort: PhaseRunEffort;
  onPhaseRunEffort: (e: PhaseRunEffort) => void;
  onRetry: () => void;
  onCancelRun: () => void;
  reverify: Reverify;
  onReverify: (phaseId: number) => void;
  /** Accept an inconclusive grade without a re-grade (shown when `canAcceptVerify`). */
  acceptVerify?: AcceptVerifyControl | null;
  onDocChanged: () => void;
  /** The plan's revisions (fetched by EpicDetail) — feeds the "revised" note. */
  revisions: PlanRevision[] | null;
  /** Jump to the plan's Revisions tab. */
  onOpenRevisions: () => void;
  /** The project's code-host vocabulary for the Review tab (null until loaded). */
  terms: ProviderTerms | null;
  /** Another phase's page by seq and tab — a dependency's link in the state block. */
  phaseHref?: ((seq: number, tab: PhaseDetailTab) => string) | undefined;
  /** Start another phase's run — a dependency's own action in the state block. */
  onRunPhase?: ((phaseId: number) => void) | undefined;
  /** The plan decision-table row of a `D-n` (the Quality row's cited decision). */
  decisionHref?: ((id: string) => string) | undefined;
  /** The page's clock tick: run spans and the elapsed time follow it. */
  now: number;
}): JSX.Element {
  const { t, i18n } = useLingui();
  const { slug: projectSlug } = useProjectWorkspace();
  const resolvedSeqs = useMemo(() => computeResolvedSeqs(epic.phases), [epic.phases]);
  const sessionHref = useSessionHref();
  const status = phaseStatus(phase, resolvedSeqs);
  // `phaseStatus` reads the doc, `running` reads the process; only the second
  // may put the word `running` on screen.
  const running = phase.runState === 'running';
  const [doc, setDoc] = usePlanDoc(epic.taskId, phase.docRelPath, phase.docUpdatedAt);
  const checks = useMemo(() => (doc !== null ? extractChecks(doc) : null), [doc]);
  // The pipeline strip's own read of /state — PhaseStateBlock keeps its own,
  // because the two mount and unmount on different conditions (the strip is
  // always on screen; the block's detail half only on the Review tab).
  const { state: pipelineState } = usePhaseState(epic.taskId, phase.id);
  // The run's restored criteria (a `criteria_tampered` event): the list marks
  // each one, its tooltip the executor's text.
  const restored = useMemo(() => restoredCriteria(phase.runEvents ?? []), [phase.runEvents]);
  // A done phase retires its Edit tab (the doc is the record of shipped work); a
  // stale `edit` selection degrades to Report instead of a dead panel.
  const editable = status !== 'done';
  const activeTab: PhaseDetailTab = tab === 'edit' && !editable ? 'report' : tab;
  const at = epic.phases.findIndex((p) => p.seq === phase.seq);
  const prev = epic.phases[at - 1];
  const next = epic.phases[at + 1];
  const [busyLine, setBusyLine] = useState<number | null>(null);
  const [toggleErr, setToggleErr] = useState<string | null>(null);
  const [checksOpen, setChecksOpen] = useState(false);
  const [runsOpen, setRunsOpen] = useState(false);
  // The header's runs count opens the list it counts: the Review tab, where the
  // state block carries the run list, unfolded and scrolled into view.
  const openRuns = (): void => {
    setRunsOpen(true);
    onTab('review');
    requestAnimationFrame(() => {
      document.getElementById('phase-runs')?.scrollIntoView({ block: 'nearest' });
    });
  };

  // The newest APPLIED revision that touched this phase's doc (by its current
  // path or as a rename source) — the one-line provenance note on Runs.
  const appliedRevision = useMemo(() => {
    const hits = (revisions ?? []).filter(
      (r) =>
        r.status === 'applied' &&
        r.files.some((f) => f.docPath === phase.docRelPath || f.renameFrom === phase.docRelPath),
    );
    return hits.length > 0 ? hits[0] : undefined; // list arrives newest first
  }, [revisions, phase.docRelPath]);

  // Toggling a criterion PATCHes that exact source line; the response is the
  // fresh doc, and the page refetch keeps the rollup/list in step.
  const toggle = (c: Check): void => {
    setBusyLine(c.line);
    setToggleErr(null);
    togglePlanCheckbox(epic.taskId, phase.docRelPath, c.line, !c.done)
      .then((d) => {
        setDoc(d.content);
        onDocChanged();
      })
      .catch((e: unknown) => setToggleErr(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusyLine(null));
  };

  const depsUnmet = phase.dependsOn.filter((seq) => !resolvedSeqs.has(seq));
  const runDisabled =
    runBusy !== null || planRunning || epic.status !== 'active' || depsUnmet.length > 0;
  const waitingOn = depsUnmet.join(', ');
  const runTitle = planRunning
    ? t`a whole-plan run is executing this plan`
    : epic.status !== 'active'
      ? t`plan is not active`
      : depsUnmet.length > 0
        ? t`waiting on phase ${waitingOn}`
        : t`run this phase headlessly in an isolated worktree`;
  // A phase whose own work is finished and whose change request is open or
  // merged has nothing left to run: what remains is the merge (PhaseStateBlock
  // offers it) and the criteria landing closes. A run here would only re-cut
  // the branch the change request is built from.
  const landingInFlight = isLandingInFlight(phase);
  // The card's ONE primary action (1d): Cancel while live, Run/Retry until done.
  const primary = running
    ? { label: t`Cancel`, onClick: onCancelRun, disabled: runBusy !== null }
    : status !== 'done' && !landingInFlight
      ? {
          label:
            runBusy === phase.id ? '…' : isUnresolvedOutcome(phase.runOutcome) ? t`Retry run` : t`Run phase`,
          onClick: onRetry,
          disabled: runDisabled,
          tip: runTitle,
        }
      : null;
  // Beside the primary, never instead of it — and on a `done` (failed-verdict)
  // phase too, which has no primary at all.
  const again = reverifyAction(phase, reverify, onReverify, i18n);
  const revisedAgo =
    appliedRevision !== undefined ? fmtAgo(appliedRevision.decidedAt ?? appliedRevision.createdAt) : '';

  const runs = phaseRuns(sessions, phase.id);
  // The loaded doc is the truth the Criteria list shows; the index trails it by
  // a scan pass (a tick landed by hand, by a run, or by the land poller). Read
  // the counts from the doc once it is here so the header and the list never
  // disagree, and fall back to the index only until it loads.
  const done = checks !== null ? checks.filter((c) => c.done).length : phase.checkboxesDone;
  const total = checks !== null ? checks.length : phase.checkboxesTotal;

  // The header's own state sentence and numbers (D-16) — the same facts the
  // Runs tab's chips and the ledger row already carry, surfaced where every tab
  // can see them without switching to Runs.
  const cost = phaseCost(runs);
  const forecast = forecastsOf(phase).at(-1);
  const forecastBand =
    forecast === undefined ? '' : [forecast.sizeBand, forecast.durationBand].filter((b) => b !== '').join(' · ');
  const stats: NumberItem[] = [
    { label: t`spent`, value: cost === null ? '—' : fmtSpent(cost), tone: 'brand' },
    ...(forecastBand === '' ? [] : [{ label: t`forecast`, value: forecastBand, tone: 'faint' as const }]),
    {
      label: t`runs`,
      value: String(runs.length),
      ...(runs.length > 0 ? { onClick: openRuns, actionLabel: t`show this phase's runs` } : {}),
    },
    { label: t`criteria`, value: `${String(done)}/${String(total)}`, tone: total > 0 && done === total ? 'green' : 'default' },
    { label: t`duration`, value: runs.length === 0 ? '—' : runs.map((r) => runSpan(r, now)).join(' + ') },
  ];
  const elapsed = phase.runStartedAt === null ? '' : fmtElapsed(phase.runStartedAt, now);
  const note = phaseNote(phase, status, depsUnmet, elapsed, terms?.changeShort ?? null);
  const stateLine = phaseStateLine(phase, status, depsUnmet, note);

  const stage = phaseStage(phase, status);
  const needsYou = phaseNeedsYou(phase);
  const held = heldByDecision(phase);
  // What holds the phase is answered right here: a decision or a landing step in
  // the state block above every tab, a hand check on Criteria. So "answer it" never
  // links — a link to the tab the page is already on goes nowhere — it moves the
  // operator onto the control: the block's first answer control, scrolled into
  // view and focused, or the Criteria tab. (Needs you answers the same decision
  // inline too; neither place sends the operator back to the other.)
  // A hand check is ticked in the block too (ManualChecklist), so every "answer
  // it" lands on the block's control; the Criteria tab is the fallback while
  // the state is still loading.
  const answerTab = phaseAnswerTab(phase);
  const goAnswer = (): void => {
    if (!focusPhaseAnswer() && answerTab === 'criteria') onTab('criteria');
  };
  const manualOpen = phase.manualOpen;
  const blocker = !needsYou
    ? null
    : phase.guardDecision != null
      ? t`the guard stop waits on your answer`
      : held
        ? t`the phase waits on your answer`
        : plural(manualOpen, {
          one: '# manual check only you can close',
          few: '# manual checks only you can close',
          many: '# manual checks only you can close',
          other: '# manual checks only you can close',
        });
  const prUrl = phase.landing?.prUrl ?? null;
  const change = terms?.changeShort ?? '';
  const heldCount = (phase.decisionHold?.decisions.length ?? 0) + (phase.guardDecision != null ? 1 : 0);
  const tabCounts: Partial<Record<PhaseDetailTab, string>> = {
    ...(heldCount > 0 ? { story: String(heldCount) } : {}),
    ...(total > 0 ? { criteria: `${String(done)}/${String(total)}` } : {}),
  };
  // The phase's run session is one click away whatever else the header offers —
  // a run that waits on an answer, or a finished one, still has a session to read.
  const openRun =
    phase.runSessionUuid !== null ? (
      <Link to={sessionHref(phase.runSessionUuid)} className={actionClass(undefined)}>
        <Trans>open run</Trans>
      </Link>
    ) : null;
  const actions = (
    <>
      {openRun}
      {needsYou ? (
        held ? (
          <button type="button" onClick={goAnswer} className={actionClass('brand')}>
            <Trans>answer it</Trans>
          </button>
        ) : (
          <button type="button" onClick={goAnswer} className={actionClass('brand')}>
            <Trans>tick criteria</Trans>
          </button>
        )
      ) : running ? (
        <button type="button" disabled={runBusy !== null} onClick={onCancelRun} className={actionClass('red')}>
          <Trans>stop phase</Trans>
        </button>
      ) : status !== 'done' && primary !== null ? (
        <button
          type="button"
          disabled={primary.disabled}
          data-tip={'tip' in primary ? primary.tip : undefined}
          onClick={primary.onClick}
          className={actionClass('brand')}
        >
          {runBusy === phase.id ? '…' : isUnresolvedOutcome(phase.runOutcome) ? t`Retry run` : t`▶ run this phase now`}
        </button>
      ) : null}
      <ReverifyButton action={again} size="panel" />
      <AcceptVerifyButton phase={phase} accept={acceptVerify} size="panel" />
      {status === 'done' && prUrl !== null && safeHref(prUrl) !== null && (
        <a href={safeHref(prUrl) ?? undefined} target="_blank" rel="noreferrer" className={actionClass(undefined)}>
          <Trans>open {change} ↗</Trans>
        </a>
      )}
      {editable && (
        <button type="button" onClick={() => onTab('edit')} aria-pressed={activeTab === 'edit'} className={actionClass(undefined)}>
          <Trans>edit</Trans>
        </button>
      )}
    </>
  );
  const goal = doc === null ? null : phaseGoal(doc);
  const plainSection = doc === null ? null : extractSection(doc, 'In plain words'); // i18n-ignore — the doc's own heading

  return (
    <PhasePanel
      epic={epic}
      phase={phase}
      tab={activeTab}
      onTab={onTab}
      onPrev={prev !== undefined ? () => onStep(prev.seq) : undefined}
      onNext={next !== undefined ? () => onStep(next.seq) : undefined}
      onBack={onBack}
      stage={{ label: stageLabel(stage), tone: STAGE_TONE[stage] }}
      hrefFor={tabHref}
      banner={
        blocker !== null ? (
          <BlockerBanner
            onClick={goAnswer}
            lead={blocker}
            cta={answerTab === 'criteria' ? t`tick criteria →` : t`answer it →`}
          />
        ) : undefined
      }
      stateLine={stateLine}
      stats={stats}
      tabCounts={tabCounts}
      actions={actions}
    >
      {pipelineState !== null && (
        <PhasePipeline phase={phase} state={pipelineState} onTab={onTab} tabHref={tabHref === undefined ? undefined : (t) => tabHref(t)} />
      )}
      <PhaseStateBlock
        taskId={epic.taskId}
        phaseId={phase.id}
        phase={phase}
        sessions={sessions}
        now={now}
        terms={terms}
        checksOpen={checksOpen}
        onChecksOpenChange={setChecksOpen}
        runsOpen={runsOpen}
        onRunsOpenChange={setRunsOpen}
        onRun={onRetry}
        runDisabled={runDisabled}
        onDocChanged={onDocChanged}
        phaseHref={phaseHref === undefined ? null : (seq) => phaseHref(seq, 'story')}
        planPhases={epic.phases}
        onRunPhase={onRunPhase ?? null}
        decisionHref={decisionHref ?? null}
        detail={activeTab === 'review'}
      />
      <div className="mb-5 flex flex-wrap items-center gap-x-3 gap-y-1.5">
        {status !== 'done' && !running && !landingInFlight && (
          <>
            <PhaseRunModelPicker value={phaseRunModel} onChange={onPhaseRunModel} disabled={runBusy !== null || planRunning} />
            <PhaseRunEffortPicker value={phaseRunEffort} onChange={onPhaseRunEffort} disabled={runBusy !== null || planRunning} />
            <DocModelChip phase={phase} picked={phaseRunModel} />
          </>
        )}
        <RunModelChip phase={phase} />
      </div>
      {appliedRevision !== undefined && (
        <div className="mb-3 font-mono text-[10px] text-ink-faint">
          <Trans>
            this doc was changed by an applied revision {revisedAgo} —{' '}
            <button type="button" onClick={onOpenRevisions} className="text-brand hover:underline">
              see Revisions
            </button>
          </Trans>
        </div>
      )}
      {activeTab === 'edit' ? (
        <DocEditor
          taskId={epic.taskId}
          path={phase.docRelPath}
          version={phase.docUpdatedAt}
          onSaved={onDocChanged}
        />
      ) : activeTab === 'review' ? null : activeTab === 'report' ? (
        <div className="space-y-5">
          <ForecastStory phase={phase} />
          {phase.surprise == null && <ForecastSection phase={phase} />}
          <PhaseSummary taskId={epic.taskId} phase={phase} doc={doc} reportsPending={epic.reportsOmitted === true} />
        </div>
      ) : activeTab === 'plain' ? (
        doc === null ? (
          <Loading label={t`doc…`} />
        ) : plainSection !== null ? (
          <div className="max-w-[66ch] text-[15px] leading-[1.65] text-pretty text-ink">
            <Markdown text={plainSection} softWrap />
          </div>
        ) : (
          <PlainSummary taskId={epic.taskId} kind="phase" path={phase.docRelPath} version={phase.docUpdatedAt} />
        )
      ) : activeTab === 'story' ? (
        <div className="space-y-5">
          {goal !== null && (
            <div className="max-w-[70ch] text-[13.5px] leading-[1.65] text-pretty text-ink-2">
              <Markdown text={goal} softWrap />
            </div>
          )}
          <PhaseCard
            embedded
            phase={phase}
            {...(phase.completionReport !== null ? { report: <Markdown text={phase.completionReport} softWrap /> } : {})}
            terms={terms}
            decisionHref={(d) => decisionTurnHref(projectSlug, d)}
            stopHref={null}
            onAnswer={goAnswer}
          />
          <WorkaroundHits
            phaseId={phase.id}
            // A daemon older than migration 0120 sends neither field.
            hits={phase.workaroundHits ?? []}
            total={phase.workaroundTotal ?? 0}
          />
        </div>
      ) : (
        <>
          {toggleErr !== null && (
            <div
              role="alert"
              className="mb-4 rounded-md border border-red/40 bg-red/10 px-2.5 py-1.5 font-mono text-[10.5px] text-red"
            >
              {toggleErr}
            </div>
          )}
          <div>
            {checks === null ? (
              <Loading label={t`criteria…`} />
            ) : checks.length === 0 ? (
              <div className="font-mono text-[11.5px] text-ink-faint">
                <Trans>no checkboxes in this doc</Trans>
              </div>
            ) : (
              <ChecksList
                checks={checks}
                onToggle={toggle}
                busyLine={busyLine}
                lint={(c) => (
                  <>
                    <CriterionRestoredMark text={c.text} restored={restored} />
                    <CriterionLint
                      taskId={epic.taskId}
                      path={phase.docRelPath}
                      line={c.line}
                      text={c.text}
                      done={c.done}
                      // `checks` is derived from `doc`, so it is never null here.
                      docText={doc ?? ''}
                      onMarked={(d) => {
                        setDoc(d.content);
                        onDocChanged();
                      }}
                    />
                  </>
                )}
                action={(c) => (
                  <LandCriterionAction
                    epic={epic}
                    phase={phase}
                    text={c.text}
                    done={c.done}
                    terms={terms}
                    onOpenReview={() => {
                      setChecksOpen(true);
                      onTab('review');
                    }}
                    onDocChanged={onDocChanged}
                  />
                )}
              />
            )}
            <div className="mt-2.5 font-mono text-[10.5px] leading-[normal] text-ink-faint">
              <Trans>auto criteria are checked by the verifier · [MANUAL] only you can tick · [LAND] closes on landing</Trans>
            </div>
          </div>
          {doc !== null && (
            <details className="group mt-4">
              <summary className="cursor-pointer list-none font-mono text-[11px] text-ink-dim transition-colors hover:text-brand [&::-webkit-details-marker]:hidden">
                <Chevron open={false} className="mr-1.5 text-ink-dim group-open:rotate-90" />
                <Trans>doc</Trans>
              </summary>
              <div className="mt-2">
                <Markdown text={doc} softWrap />
              </div>
            </details>
          )}
        </>
      )}
    </PhasePanel>
  );
}

/** Summary tab of one phase: a prose account of WHAT WAS DONE — the Completion
 * Report the executor wrote plus the doc's `## Execution record` section.
 *
 * Acceptance criteria are deliberately NOT listed here: they are the phase's
 * contract, not its summary, and they already live (interactive, in full) on
 * the Phase tab. All this tab keeps of them is the one-line score, as context
 * for the narrative. A phase whose executor wrote no report says so plainly
 * instead of padding the tab with a re-run of the checklist. */
function PhaseSummary({
  taskId,
  phase,
  doc,
  reportsPending,
}: {
  taskId: number;
  phase: EpicPhase;
  doc: string | null;
  /** The list came without this plan's reports (they are fetched for the open
   * plan only) — null does not yet mean "none written". */
  reportsPending: boolean;
}): JSX.Element {
  const { t } = useLingui();
  const checks = useMemo(() => (doc !== null ? extractChecks(doc) : []), [doc]);
  const execRecord = useMemo(
    // i18n-ignore — the doc's own `## Execution record` heading, matched in the markdown
    () => (doc !== null ? extractSection(doc, 'Execution record') : null),
    [doc],
  );

  if (doc === null || reportsPending) return <Loading label={t`summary…`} />;

  const done = checks.filter((c) => c.done).length;
  const total = checks.length;
  const score = (
    <div className="mb-3 font-mono text-[10.5px] text-ink-faint">
      <Trans>
        {done}/{total} acceptance criteria met · full list on the Criteria tab
      </Trans>
    </div>
  );

  if (phase.completionReport === null && execRecord === null) {
    return (
      <>
        {checks.length > 0 && score}
        <div className="font-mono text-[11.5px] text-ink-faint">
          <Trans>
            no summary of the work written — the executor left neither a{' '}
            <span className="text-ink-dim">## Completion Report</span> nor an{' '}
            <span className="text-ink-dim">## Execution record</span> section in this phase doc
          </Trans>
        </div>
      </>
    );
  }

  return (
    <>
      {phase.completionReport !== null && (
        <RailSection label={t`in plain words`}>
          <PlainSummary taskId={taskId} kind="phase-report" path={phase.docRelPath} version={phase.docUpdatedAt} />
        </RailSection>
      )}
      {checks.length > 0 && score}
      {phase.completionReport !== null && (
        <RailSection label={t`what was done`}>
          <Markdown text={phase.completionReport} softWrap />
        </RailSection>
      )}
      {execRecord !== null && (
        <RailSection label={t`execution record`}>
          <Markdown text={execRecord} softWrap />
        </RailSection>
      )}
    </>
  );
}

/** The planning page, opened on the turn a decision came from (PlanningMode
 *  renders it inline from ?planningSession=&turn=). null for a decision born in
 *  the README, which has no interview turn to open. */
function decisionTurnHref(slug: string, d: DecisionHoldRef): string | null {
  if (d.planningSessionId === null) return null;
  const q = new URLSearchParams({
    tab: 'new',
    planningSession: String(d.planningSessionId),
    turn: String(d.seq),
  });
  return `/p/${encodeURIComponent(slug)}/plans?${q.toString()}#planning-turn-${String(d.seq)}`;
}
