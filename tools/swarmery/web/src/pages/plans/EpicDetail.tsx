// A plan on screen: its header, then the phases or the plan's details. An open
// phase is a page of its own and takes the whole column. In Files mode the
// header stays and the plan's files (PlanFilesView) take the phases' island.
//
// Two islands from `desk` up (D-17): a fixed band on top — the full header — and
// a scrolling one under it holding everything else, 8px apart. A phase page has
// no band: the plan's header is hidden and the phase's island is the only one,
// its breadcrumb (and Escape) the way back. `Plans.tsx` strips the single
// island PlaceLayout would otherwise draw around this whole component
// (`bareDetail`), so these two can be their own. Below `desk` there is still one
// column: both divs drop their border, background and independent scroll and the
// content just flows.

import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { fetchRevisions, startRevision, type EpicLifecycleAction, type RevisionStartError } from '../../api';
import type { Epic, PlanRevision, PlanRunMode, ProviderTerms } from '../../api/types';
import { useProjectWorkspace } from '../../workspace/ProjectContext';
import { ReviseModal } from '../planning/ReviseModal';
import { DepsUnmergedActions } from './DepsUnmergedActions';
import { NEUTRAL_TERMS } from './landingModel';
import { useNow } from './phaseChips';
import { PhaseDetailPanel } from './PhaseDetailPanel';
import { PhaseLedger } from './PhaseLedger';
import { PhaseReopens } from './PhaseReopens';
import type { PhaseRunEffort, PhaseRunModel } from './PhaseRunPickers';
import { PlanDetailPanel } from './PlanDetailPanel';
import { PlanHeader } from './PlanHeader';
import { computeResolvedSeqs, phaseStatus, planComplete } from './planModel';
import { PlanSessions, usePlanSessions } from './PlanSessions';
import { DecisionTable, decisionAnchor } from './DecisionTable';
import { epicFilesSource } from './files/planFilesSource';
import { PlanFilesView } from './files/PlanFilesView';
import { SpecCoverage } from './PlanDetailPanel';
import type { DetailSel, PhaseDetailTab } from './plansTarget';
import { PLAN_DOC_FILE, type PlanOpenTarget, type PlanPageMode, planPageMode } from './plansUrl';
import { useTerminalSessions } from './TerminalBadge';
import type { Reverify } from './useReverify';
import { MergePlanPR } from './MergePlanPR';
import type { AcceptVerifyControl } from './useAcceptVerify';

export function EpicDetail({
  epic,
  detail,
  busyLifecycle,
  onLifecycle,
  onDocChanged,
  onShowList,
  onOpenPhase,
  onOpenPlan,
  onMode,
  onFilePath,
  onCloseDetail,
  phaseHref,
  planHref,
  revId,
  onOpenRevision,
  onRevisionMissing,
  runBusy,
  runMsg,
  runBranches,
  runUnmerged = false,
  onPlanMerged,
  onForceRun,
  onRun,
  onCancelRun,
  reverify,
  onReverify,
  acceptVerify = null,
  phaseRunModel,
  phaseRunEffort,
  planRunBusy,
  onRunPlan,
  onCancelPlanRun,
  terms,
}: {
  epic: Epic;
  detail: DetailSel | null;
  busyLifecycle: boolean;
  onLifecycle: (epic: Epic, action: EpicLifecycleAction) => void;
  /** A doc write (save or checkbox toggle) landed — refetch so the rollup follows. */
  onDocChanged: () => void;
  /** Back to the list of plans, where it does not fit beside the plan. */
  onShowList?: (() => void) | undefined;
  onOpenPhase: (seq: number, tab: PhaseDetailTab) => void;
  /** A details tab, or a plan-doc door (its file in Files mode). */
  onOpenPlan: (tab: PlanOpenTarget) => void;
  /** The header's «Phases | Files» switch. */
  onMode: (mode: PlanPageMode) => void;
  /** Files mode's active file changed (a tree click, a tab, a restore). */
  onFilePath: (path: string | null) => void;
  onCloseDetail: () => void;
  /** The URLs of a phase panel tab / a plan-details tab or door — what their links point at. */
  phaseHref: (seq: number, tab: PhaseDetailTab) => string;
  planHref: (tab: PlanOpenTarget) => string;
  /** The revision the URL names (`/details/revisions/<revId>`), or null. */
  revId: number | null;
  /** Open one revision on the Revisions tab (a push). */
  onOpenRevision: (revId: number) => void;
  /** The URL's revision is not among this plan's — correct to Revisions. */
  onRevisionMissing: () => void;
  runBusy: number | null;
  runMsg: string | null;
  /** A `deps-unmerged` refusal's diverged dependency branches; [] otherwise. */
  runBranches: string[];
  /** The refusal was `plan-unmerged`: the strip offers to merge the plan's PR. */
  runUnmerged?: boolean;
  /** The plan's PR was merged from this page. */
  onPlanMerged?: (() => void) | undefined;
  /** Re-run the refused phase with `force` — set only for a `blocked-unchanged`
   *  refusal, the one `force` overrides; null hides the action. */
  onForceRun: (() => void) | null;
  onRun: (phaseId: number) => void;
  onCancelRun: (phaseId: number) => void;
  /** "Verify again" — the page's one hook, shared by the list and the panel. */
  reverify: Reverify;
  onReverify: (phaseId: number) => void;
  /** "Accept without verdict" bound to this plan; shared by the list and the panel. */
  acceptVerify?: AcceptVerifyControl | null;
  /** The model every per-phase run on this plan starts with — owned by the page
   * so the list's Run and the plan header's own note agree; the phase page's own
   * picker now lives in the run dialog (PhaseRunModal), owned by Plans.tsx. */
  phaseRunModel: PhaseRunModel;
  /** How hard every per-phase run on this plan thinks — owned by the page for
   * the same reason the model is. */
  phaseRunEffort: PhaseRunEffort;
  planRunBusy: boolean;
  onRunPlan: (agent: string, mode: PlanRunMode) => void;
  onCancelPlanRun: () => void;
  /** The project's code-host vocabulary (GET /api/projects/{id}/vcs), null
   * until it loads — the state block then uses the terms its own response carries. */
  terms: ProviderTerms | null;
}): JSX.Element {
  const { t } = useLingui();
  const resolvedSeqs = useMemo(() => computeResolvedSeqs(epic.phases), [epic.phases]);
  const complete = planComplete(epic, resolvedSeqs);
  const now = useNow(1000);
  // Sessions with this plan (or one of its phases) open in a terminal.
  const terminalSessions = useTerminalSessions(epic.taskId);
  const planTerminal = useMemo(
    () => terminalSessions.filter((s) => s.phaseId === null),
    [terminalSessions],
  );
  const { sessions, error: sessionsErr } = usePlanSessions(epic);
  const phaseRunActive = epic.phases.some((p) => p.runState === 'running');
  // A plan run owns every phase doc for its duration — offering per-phase runs
  // next to it would invite two worktrees editing the same files.
  const planRunning = epic.planRun?.runState === 'running';

  // Plan revisions (plan-revision phase 4), fetched once per selected plan and
  // shared by the Revisions tab, its count badge, and the phase panels'
  // "revised — see Revisions" note. `null` while loading; a fetch failure (e.g.
  // 503 planning not attached) surfaces in the tab, not as a page error.
  const [revisions, setRevisions] = useState<PlanRevision[] | null>(null);
  const [revisionsErr, setRevisionsErr] = useState<string | null>(null);
  // Which plan `revisions` belongs to: this component is not keyed by plan, so
  // for one render after a plan switch the list is still the OLD plan's — and a
  // revId must never be judged against another plan's revisions.
  const [revisionsOf, setRevisionsOf] = useState<number | null>(null);
  // Reloads still out. While one is, the list may predate a revision the URL
  // already names (ReviseModal links to a just-staged one as it reloads), so
  // an unknown revId is not judged until they are all back.
  const [revisionsInFlight, setRevisionsInFlight] = useState(0);
  // The plan the latest reload was for: a slower fetch for a plan we have since
  // left must not land over the current plan's list (the epics fetch's guard).
  const revisionsFetchingFor = useRef<number | null>(null);
  const reloadRevisions = useCallback((): void => {
    const taskId = epic.taskId;
    revisionsFetchingFor.current = taskId;
    setRevisionsInFlight((n) => n + 1);
    fetchRevisions(taskId)
      .then((rs) => {
        if (revisionsFetchingFor.current !== taskId) return;
        setRevisions(rs);
        setRevisionsErr(null);
        setRevisionsOf(taskId);
      })
      .catch((e: unknown) => {
        if (revisionsFetchingFor.current !== taskId) return;
        setRevisions([]);
        setRevisionsErr(e instanceof Error ? e.message : String(e));
        setRevisionsOf(taskId);
      })
      .finally(() => setRevisionsInFlight((n) => n - 1));
  }, [epic.taskId]);
  useEffect(() => {
    setRevisions(null);
    setRevisionsErr(null);
    reloadRevisions();
  }, [reloadRevisions]);
  const stagedCount = useMemo(
    () => (revisions ?? []).filter((r) => r.status === 'staged').length,
    [revisions],
  );
  // A link to a revision this plan does not have → the Revisions tab (replace).
  // Judged only against THIS plan's loaded list; a failed fetch proves nothing.
  const revisionsReady =
    revisions !== null && revisionsOf === epic.taskId && revisionsErr === null && revisionsInFlight === 0;
  const revisionKnown = revId === null || (revisions ?? []).some((r) => r.id === revId);
  useEffect(() => {
    if (revisionsReady && !revisionKnown) onRevisionMissing();
  }, [revisionsReady, revisionKnown, onRevisionMissing]);

  // Revise-plan entry point: reason modal → POST → land on the planning page,
  // where the revise wizard interviews against this plan.
  const navigate = useNavigate();
  const { slug } = useProjectWorkspace();
  const [reviseOpen, setReviseOpen] = useState(false);
  const [reviseBusy, setReviseBusy] = useState(false);
  const [reviseErr, setReviseErr] = useState<string | null>(null);
  const [reviseOpenRevId, setReviseOpenRevId] = useState<number | null>(null);
  const submitRevise = (reason: string): void => {
    setReviseBusy(true);
    setReviseErr(null);
    setReviseOpenRevId(null);
    startRevision(epic.taskId, reason)
      .then(() => {
        navigate(`/p/${slug}/planning`);
      })
      .catch((e: unknown) => {
        setReviseErr(e instanceof Error ? e.message : String(e));
        const openId = (e as RevisionStartError).revisionId;
        if (typeof openId === 'number') setReviseOpenRevId(openId);
      })
      .finally(() => setReviseBusy(false));
  };

  // Escape backs out of the details — the same affordance the rail's ✕ had,
  // without stealing the key while the phase list is showing. Files mode is a
  // mode, not a detail: Escape there belongs to the editor and the tabs.
  const open = detail !== null && detail.kind !== 'files';
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape') onCloseDetail();
    };
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('keydown', onKey);
    };
  }, [open, onCloseDetail]);

  const onPhasePage = detail?.kind === 'phase';
  const mode = planPageMode(detail);
  const filesSource = useMemo(
    () => epicFilesSource(epic.taskId, { onSaved: onDocChanged }),
    [epic.taskId, onDocChanged],
  );
  // What sits over a plan doc in Files mode: the decision → phase → evidence
  // table over the README (absent from an older daemon's payload), the
  // coverage rail over the spec.
  const aboveFile = (path: string): JSX.Element | null =>
    path === PLAN_DOC_FILE.plan && epic.evidence !== undefined ? (
      <DecisionTable table={epic.evidence} />
    ) : path === PLAN_DOC_FILE.spec ? (
      <SpecCoverage epic={epic} />
    ) : null;

  const runStrip = runMsg !== null && runUnmerged ? (
    <div
      data-testid="run-plan-unmerged"
      className="mb-[18px] flex flex-wrap items-center gap-3 rounded-md border border-amber/50 px-2.5 py-2 text-[13px] text-ink"
    >
      <span>
        <Trans>This plan is still under review — merge its PR to run its phases.</Trans>
      </span>
      <MergePlanPR key={epic.taskId} taskId={epic.taskId} onMerged={onPlanMerged} />
    </div>
  ) : runMsg !== null && (
    <div
      data-testid="run-error"
      className="mb-[18px] flex items-start gap-2 rounded-md border border-red/40 bg-red/10 px-2.5 py-1.5 font-mono text-[10.5px] text-red"
    >
      <div className="min-w-0 flex-1">
        <span>{runMsg}</span>
        {runBranches.length > 0 && (
          <DepsUnmergedActions
            taskId={epic.taskId}
            phases={epic.phases}
            branches={runBranches}
            // A failed /vcs fetch must not hide the way out: neutral words.
            terms={terms ?? NEUTRAL_TERMS}
            onLanded={onDocChanged}
          />
        )}
      </div>
      {onForceRun !== null && (
        <button
          type="button"
          disabled={runBusy !== null}
          onClick={onForceRun}
          data-tip={t`run this phase again even though nothing has changed since it blocked`}
          className="shrink-0 rounded-md border border-red/40 px-2 py-0.5 font-mono text-[10.5px] text-red transition-colors hover:bg-red/10 disabled:cursor-not-allowed disabled:opacity-50"
        >
          <Trans>Run anyway</Trans>
        </button>
      )}
    </div>
  );

  return (
    <div className="desk:flex desk:min-h-0 desk:flex-1 desk:flex-col desk:gap-2">
      {/* The fixed island (D-17): the plan's header. Never scrolls. A phase page
          hides it and keeps the whole column for the phase. */}
      {!onPhasePage && (
      <div className="shrink-0 desk:overflow-hidden desk:rounded-xl desk:border desk:border-line desk:bg-bg">
        <PlanHeader
          epic={epic}
          resolvedSeqs={resolvedSeqs}
          complete={complete}
          now={now}
          terminal={planTerminal}
          busyLifecycle={busyLifecycle}
          onLifecycle={onLifecycle}
          planRunBusy={planRunBusy}
          phaseRunActive={phaseRunActive}
          onRunPlan={onRunPlan}
          onPlanMerged={onPlanMerged}
          onCancelPlanRun={onCancelPlanRun}
          onOpenPlan={onOpenPlan}
          onShowList={onShowList}
          mode={mode}
          onMode={onMode}
          stagedCount={stagedCount}
          reviseBusy={reviseBusy}
          onRevise={() => {
            setReviseErr(null);
            setReviseOpenRevId(null);
            setReviseOpen(true);
          }}
          phaseRunModel={phaseRunModel}
          phaseRunEffort={phaseRunEffort}
        />
      </div>
      )}

      {/* Files mode: the phases' island gives way to the plan's files — the
          open file and its tabs on the left, the tree on the right, each its
          own island scrolling on its own. */}
      {detail?.kind === 'files' ? (
        <div className="flex min-h-0 flex-col px-4 pt-[18px] pb-10 desk:flex-1 desk:p-0">
          {runStrip}
          <PlanFilesView
            source={filesSource}
            activePath={detail.path}
            onActivePathChange={onFilePath}
            renderAbove={aboveFile}
          />
        </div>
      ) : (
      /* The scrolling island: everything else. The phase's own header (inside
          PhaseDetailPanel → PhasePanel) is `sticky top-0` of THIS scroll, not
          chained to the fixed band above — the two islands never share one. */
      <div
        className={`min-h-0 px-4 pb-10 desk:flex-1 desk:overflow-y-auto desk:rounded-xl desk:border desk:border-line desk:bg-surface desk:px-7 ${
          onPhasePage ? '' : 'pt-[18px]'
        }`}
      >
        {/* Leaving the details is the first thing offered while they are open. */}
        {detail?.kind === 'plan' && (
          <div className="mb-[18px]">
            <BackToPhases onBack={onCloseDetail} />
          </div>
        )}

        {!onPhasePage && runStrip}

        {/* The plan's details open in place of the ledger; "← all phases" (or
            Escape) backs out to it. The sessions stay under either, and under a
            phase's Runs. */}
        <div className="min-w-0">
          {detail?.kind === 'phase' ? (
            <PhaseDetailPanel
              epic={epic}
              phase={detail.phase}
              tab={detail.tab}
              onTab={(t) => onOpenPhase(detail.phase.seq, t)}
              tabHref={(t) => phaseHref(detail.phase.seq, t)}
              onStep={(seq) => onOpenPhase(seq, detail.tab)}
              onBack={onCloseDetail}
              sessions={sessions}
              runBusy={runBusy}
              planRunning={planRunning}
              onRetry={() => onRun(detail.phase.id)}
              onCancelRun={() => onCancelRun(detail.phase.id)}
              reverify={reverify}
              onReverify={onReverify}
              acceptVerify={acceptVerify}
              onDocChanged={onDocChanged}
              revisions={revisions}
              onOpenRevisions={() => onOpenPlan('revisions')}
              terms={terms}
              now={now}
              phaseHref={phaseHref}
              onRunPhase={onRun}
              decisionHref={(id) => `${planHref('plan')}#${decisionAnchor(id)}`}
              notice={runStrip}
            />
          ) : detail?.kind === 'plan' ? (
            <PlanDetailPanel
              epic={epic}
              tab={detail.tab}
              onTab={onOpenPlan}
              tabHref={planHref}
              revisions={revisions}
              revisionsErr={revisionsErr}
              stagedCount={stagedCount}
              focusRevId={revisionKnown ? revId : null}
              onRevisionsChanged={() => {
                reloadRevisions();
                onDocChanged();
              }}
            />
          ) : (
            <PhaseLedger
              epic={epic}
              runBusy={runBusy}
              planRunning={planRunning}
              onRun={onRun}
              reverify={reverify}
              onReverify={onReverify}
              acceptVerify={acceptVerify}
              resolvedSeqs={resolvedSeqs}
              sessions={sessions}
              now={now}
              terminalSessions={terminalSessions}
              terms={terms}
              phaseHref={phaseHref}
            />
          )}
          {/* The plan's own session list: a phase's state block (plan phase 5)
              now carries its own runs, so this stays plan-level only. */}
          {!onPhasePage && <PlanSessions epic={epic} sessions={sessions} err={sessionsErr} />}
          {/* "Перевідкрити…" (D-31): always reachable on a phase page, below
              whichever tab is open — not gated to a tab the phase page no
              longer has. */}
          {detail?.kind === 'phase' && (
            <PhaseReopens
              taskId={epic.taskId}
              phaseId={detail.phase.id}
              reopens={detail.phase.reopens ?? []}
              canReopen={phaseStatus(detail.phase, resolvedSeqs) === 'done' && detail.phase.runState !== 'running'}
              onReopened={onDocChanged}
            />
          )}
        </div>
      </div>
      )}

      <ReviseModal
        open={reviseOpen}
        planTitle={epic.title}
        busy={reviseBusy}
        error={reviseErr}
        openRevisionId={reviseOpenRevId}
        onClose={() => setReviseOpen(false)}
        onSubmit={submitRevise}
        onOpenRevision={() => {
          setReviseOpen(false);
          reloadRevisions();
          // The 409 named the open revision — link straight to it.
          if (reviseOpenRevId !== null) onOpenRevision(reviseOpenRevId);
          else onOpenPlan('revisions');
        }}
      />
    </div>
  );
}

/** The back-out control. Lives in the plan's action row (first, ahead of "open
 * plan README" / lifecycle), not inside the detail panel's header where it used
 * to get lost against the panel's own identity block. Sized like its row
 * siblings, weighted like the lifecycle buttons so it still reads as the
 * primary way out. */
function BackToPhases({ onBack }: { onBack: () => void }): JSX.Element {
  const { t } = useLingui();
  return (
    <button
      type="button"
      onClick={onBack}
      data-tip={t`back to the phase list (Esc)`}
      className="inline-flex items-center gap-1.5 rounded-md border border-line-strong bg-surface2 px-2 py-1 font-mono text-[10.5px] text-ink transition-colors hover:bg-surface2/70 hover:text-brand focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand"
    >
      <span aria-hidden="true">←</span> <Trans>all phases</Trans>
    </button>
  );
}
