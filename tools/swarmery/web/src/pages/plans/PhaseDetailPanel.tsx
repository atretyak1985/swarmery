// One phase's page, in place of the plan: its blocker, its name, its
// actions, and the five tabs' bodies. PhasePanel is the shell around them;
// each tab's own body lives in its own file (plan phase 2) —
// PhaseOverviewTab, PhaseCriteriaTab, PhaseRunsTab, PhaseForecastTab,
// PhaseDocTab — this file only owns what every tab shares: the header's
// state, the doc fetch and the checkbox toggle.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { togglePlanCheckbox } from '../../api';
import type { DecisionHoldRef, Epic, EpicPhase, PlanRevision, ProviderTerms, Session } from '../../api/types';
import { BlockerBanner } from '../../components/place/DetailHeader';
import { actionClass } from '../../components/place/PageDetail';
import type { NumberItem } from '../../components/place/NumbersStrip';
import { fmtAgo, fmtElapsed } from '../../lib/format';
import { safeHref } from '../../lib/safeHref';
import { useSessionHref } from '../../lib/sessionHref';
import { useProjectWorkspace } from '../../workspace/ProjectContext';
import { forecastsOf } from './ForecastVsActual';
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
import { AcceptVerifyButton, isUnresolvedOutcome, ReverifyButton } from './phaseChips';
import { PhaseForecastTab } from './PhaseForecastTab';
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
import { restoredCriteria } from './CriterionRestoredMark';
import { PhaseCriteriaTab } from './PhaseCriteriaTab';
import { PhaseDocTab } from './PhaseDocTab';
import { PhaseForecastTab } from './PhaseForecastTab';
import { PhaseOverviewTab } from './PhaseOverviewTab';
import { PhaseRunsTab } from './PhaseRunsTab';
import { type Check, extractChecks } from './planDetailShell';
import { computeResolvedSeqs, fmtSpent, phaseAnswerTab, phaseNeedsYou, phaseStatus } from './planModel';
import type { PhaseDetailTab } from './plansTarget';
import { focusPhaseAnswer } from './usePhaseDecisionAnswer';
import { usePlanDoc } from './usePlanDoc';
import { reverifyAction, type Reverify } from './useReverify';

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
  /** The project's code-host vocabulary for the Runs tab (null until loaded). */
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
  // always on screen; the block's detail half only on the Runs tab).
  const { state: pipelineState } = usePhaseState(epic.taskId, phase.id);
  // The run's restored criteria (a `criteria_tampered` event): the list marks
  // each one, its tooltip the executor's text.
  const restored = useMemo(() => restoredCriteria(phase.runEvents ?? []), [phase.runEvents]);
  // A done phase retires editing (the doc is the record of shipped work) — the
  // Document tab reads it instead (PhaseDocTab).
  const editable = status !== 'done';
  const at = epic.phases.findIndex((p) => p.seq === phase.seq);
  const prev = epic.phases[at - 1];
  const next = epic.phases[at + 1];
  const [busyLine, setBusyLine] = useState<number | null>(null);
  const [toggleErr, setToggleErr] = useState<string | null>(null);
  const [checksOpen, setChecksOpen] = useState(false);
  const [runsOpen, setRunsOpen] = useState(false);
  // The header's runs count opens the list it counts: the Runs tab, where the
  // state block carries the run list, unfolded and scrolled into view.
  const openRuns = (): void => {
    setRunsOpen(true);
    onTab('runs');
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
  const tabCounts: Partial<Record<PhaseDetailTab, string>> = {
    ...(total > 0 ? { criteria: `${String(done)}/${String(total)}` } : {}),
    ...(runs.length > 0 ? { runs: String(runs.length) } : {}),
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
        <button type="button" onClick={() => onTab('doc')} aria-pressed={tab === 'doc'} className={actionClass(undefined)}>
          <Trans>edit</Trans>
        </button>
      )}
    </>
  );

  return (
    <PhasePanel
      epic={epic}
      phase={phase}
      tab={tab}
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
        phaseHref={phaseHref === undefined ? null : (seq) => phaseHref(seq, 'overview')}
        planPhases={epic.phases}
        onRunPhase={onRunPhase ?? null}
        decisionHref={decisionHref ?? null}
        detail={tab === 'runs'}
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
      {tab === 'doc' ? (
        <PhaseDocTab
          taskId={epic.taskId}
          docRelPath={phase.docRelPath}
          docUpdatedAt={phase.docUpdatedAt}
          doc={doc}
          editable={editable}
          onSaved={onDocChanged}
          onTab={onTab}
        />
      ) : tab === 'runs' ? (
        <PhaseRunsTab />
      ) : tab === 'forecast' ? (
        <PhaseForecastTab taskId={epic.taskId} phase={phase} doc={doc} reportsPending={epic.reportsOmitted === true} />
      ) : tab === 'criteria' ? (
        <PhaseCriteriaTab
          epic={epic}
          phase={phase}
          doc={doc}
          checks={checks}
          busyLine={busyLine}
          toggleErr={toggleErr}
          onToggle={toggle}
          restored={restored}
          terms={terms}
          onOpenRuns={() => {
            setChecksOpen(true);
            onTab('runs');
          }}
          onDocChanged={onDocChanged}
          onDocPatched={(content) => {
            setDoc(content);
            onDocChanged();
          }}
        />
      ) : (
        <PhaseOverviewTab
          epic={epic}
          phase={phase}
          doc={doc}
          checks={checks}
          sessions={sessions}
          now={now}
          onTab={onTab}
          terms={terms}
          decisionHref={(d) => decisionTurnHref(projectSlug, d)}
          onAnswer={goAnswer}
        />
      )}
    </PhasePanel>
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
