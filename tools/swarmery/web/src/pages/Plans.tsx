// Plans (Swarmery v4 handoff §6): a workspace plan IS an epic. The list column
// (plans/PlanList) holds every plan of the project in groups, the detail column a
// plan: its header (plans/PlanHeader), then the phases. Plan lifecycle (Pause /
// Resume / Archive / Restore) is a file operation on the daemon side, and any plan
// doc opens for EDITING inline — the workspace folder becomes invisible
// infrastructure (read, edit, track from the platform; files stay the storage).
//
// A detail REPLACES the phase list, under the plan header — plan docs and
// completion reports get the whole column instead of a 360px rail. The "← all
// phases" control (or Escape) sits ABOVE the panel, not inside its header,
// where it used to get lost against the panel's own identity block.
//
// The parts live under pages/plans/: PlanList, EpicDetail (a plan on screen),
// PhaseLedger, PhaseDetailPanel, PlanDetailPanel, PlanSessions. This file owns what
// has to outlive a plan switch: the URL as the selection, the loaded epics and the
// run handlers.
//
// Running work: a phase runs headlessly from its own doc (the phase-run
// mechanism), and the WHOLE plan can be handed to one agent instead — "run
// plan" in the header opens an inline agent + mode picker and POSTs
// /api/epics/{taskId}/run. That run drives core's `run-plan` skill; its progress
// shows up as the phase docs' checkboxes ticking, not as per-phase run chips, so
// per-phase Run buttons stand down while it owns the docs.
//
// Legacy chip: phases that were activated into a board task before the
// plan↔board decoupling (interactive-planning-v2 phase 4) still show the
// "activated · <column>" chip from the DTO's boardTaskExternalId/boardColumn
// fields. No new activations can be created; the Board page is exclusively for
// tasks created on the board. Phase runs are handled by the phase-run mechanism
// (phase 5).
//
// Liveness: the epic list refetches on the board's `task_updated` WS signal
// (column moves on legacy-linked board tasks) AND on `plan_updated` (checkbox
// flips, lifecycle transitions, plan rescans) so progress ticks without a reload.
import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate, useNavigationType, useParams } from 'react-router-dom';
import { cancelEpicPhaseRun, cancelEpicPlanRun, epicLifecycle, fetchEpics, resolvePlanAlias, runEpicPhase, runEpicPlan, type EpicLifecycleAction, type PhaseRunBranchError } from '../api';
import type { Epic, PlanRunMode, WSMessage } from '../api/types';
import { PlanBranchDirtyModal, type PlanBranchDirty } from '../components/PlanBranchDirtyModal';
import { PlanUncommittedModal, type PlanUncommitted } from '../components/PlanUncommittedModal';
import { PhaseWorktreeStaleModal } from '../components/PhaseWorktreeStaleModal';
import type { StaleWorktree } from '../api/types';
import { tabParamHref } from '../components/Tabs';
import { PlaceLayout } from '../components/place/PlaceLayout';
import { QualityGatesBanner } from '../components/quality/QualityGatesBanner';
import { Empty, ErrorBox, Loading } from '../components/ui';
import { useHealth } from '../lib/health';
import { useDocumentTitle } from '../lib/useDocumentTitle';
import { useProjectVcs } from '../lib/useProjectVcs';
import { useLiveUpdates } from '../lib/ws';
import { useProjectWorkspace } from '../workspace/ProjectContext';
import { carryReports } from './plans/carryReports';
import { EpicDetail } from './plans/EpicDetail';
import { PhaseRunModal } from './plans/PhaseRunModal';
import { PHASE_RUN_EFFORT_KEY, PHASE_RUN_MODEL_KEY, type PhaseRunEffort, type PhaseRunModel, readStoredPhaseRunEffort, readStoredPhaseRunModel } from './plans/PhaseRunPickers';
import { PlanList } from './plans/PlanList';
import { canonicalPlansTarget, FILTER_LABEL, planFilterOf, plansTitle, revisionNotFound, staleNotice, type DetailSel, type DetailTarget, type EpicFilter } from './plans/plansTarget';
import { parsePlansRoute, planOpenDetail, plansHref, sameHref, type PlansRouteParams, type PlansTarget } from './plans/plansUrl';
import { LandSignInContext } from './plans/LandFailure';
import { useReverify } from './plans/useReverify';
import { useAcceptVerify } from './plans/useAcceptVerify';

export function Plans(): JSX.Element {
  const { t, i18n } = useLingui();
  // The quality gates' kill switch, for the banner over the plans.
  const { health } = useHealth();
  const { slug, project, projectId, loading: projLoading } = useProjectWorkspace();
  // The project's code host, fetched once per plan page (cached 60s by the
  // daemon): its `terms` label every landing control in the Review tab.
  const { vcs } = useProjectVcs(projectId);
  // A refused land offers this host's sign-in in place (LandFailure).
  const landSignIn = useMemo(() => (projectId === null || vcs === null ? null : { projectId, vcs }), [projectId, vcs]);
  // The loaded epics, stamped with the project they belong to. Plans is not
  // remounted when /p/:slug changes and projectId follows the slug at once, so
  // until the new project's fetch lands the rows are the PREVIOUS project's — and
  // no URL may be judged against them (a correction would rewrite the new URL,
  // and on Back the old entry). `epics` is therefore null until they match.
  const [loaded, setLoaded] = useState<{ projectId: number | null; rows: Epic[] } | null>(null);
  const epics = loaded !== null && loaded.projectId === projectId ? loaded.rows : null;
  // The project the latest fetch was for: a slower fetch for a project we have
  // since left must not land over it.
  const fetchingFor = useRef<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyLifecycle, setBusyLifecycle] = useState(false);

  // The URL IS the selection (plans-deep-links phase 1): the plan by externalId,
  // the filter, the open phase (by seq) or plan-details tab, and the revision.
  // Nothing here is useState any more — every operator click is a push
  // navigation and every automatic correction a replace (see `go` / `correct`).
  const params = useParams<keyof PlansRouteParams>();
  // Where only one pane fits (PlaceLayout `solo`): the list, until a plan is picked.
  // Not in the URL: `/plans` corrects itself to the first plan, and a link to a plan
  // must open that plan.
  const [listFirst, setListFirst] = useState(params.plan === undefined);
  const location = useLocation();
  const navigate = useNavigate();
  const route = useMemo(
    () =>
      parsePlansRoute(
        {
          plan: params.plan,
          seq: params.seq,
          phaseTab: params.phaseTab,
          planTab: params.planTab,
          revId: params.revId,
          '*': params['*'],
        },
        location.search,
      ),
    [params.plan, params.seq, params.phaseTab, params.planTab, params.revId, params['*'], location.search],
  );
  const urlEpic = useMemo(
    () => (route.plan !== null ? ((epics ?? []).find((e) => e.externalId === route.plan) ?? null) : null),
    [epics, route.plan],
  );
  // A named plan decides its own filter (a lifecycle move to Archived keeps the
  // URL on the plan and the filter follows); otherwise `?status=`, default Active.
  const filter: EpicFilter = urlEpic !== null ? planFilterOf(urlEpic) : (route.status ?? 'active');
  const selected = urlEpic?.taskId ?? null; // taskId — everything keyed by it keeps working
  const detailTarget: DetailTarget | null =
    route.detail === null
      ? null
      : route.detail.kind === 'phase'
        ? { kind: 'phase', seq: route.detail.seq, tab: route.detail.tab }
        : route.detail.kind === 'files'
          ? { kind: 'files', path: route.detail.path }
          : { kind: 'plan', tab: route.detail.tab };
  const urlRevId = route.detail?.kind === 'plan' ? (route.detail.revId ?? null) : null;

  const here = `${location.pathname}${location.search}`;
  // The sidebar's Plans link lands on the bare address: back to the list.
  useEffect(() => {
    if (route.plan === null) setListFirst(true);
  }, [route.plan, location.key]);
  /** An operator click: one history entry — none when it names where we are
   * (react-router 7 would otherwise push a duplicate of the same location). */
  const go = useCallback(
    (t: PlansTarget): void => {
      const href = plansHref(slug, t, location.search);
      if (!sameHref(href, here)) navigate(href);
    },
    [slug, location.search, here, navigate],
  );
  /** An automatic correction: replace, and only when it changes something, so
   * it can neither add a Back step nor loop. A stale link's correction carries
   * the notice naming what was not found (SC-8) in the history state. */
  const correct = useCallback(
    (t: PlansTarget, notice: string | null = null): void => {
      const href = plansHref(slug, t, location.search);
      if (sameHref(href, here)) return;
      navigate(href, notice !== null ? { replace: true, state: { plansNotice: notice } } : { replace: true });
    },
    [slug, location.search, here, navigate],
  );

  // The stale-link notice. Held here, not read from `location.state` on each
  // render: a follow-up replace (another correction, ScopeProvider's ?scope=
  // rewrite) carries no state and must not drop it. It clears on the next PUSH —
  // an operator click — and on Back/Forward to an entry that carries none.
  const navType = useNavigationType();
  const stateNotice = (location.state as { plansNotice?: unknown } | null)?.plansNotice;
  const [notice, setNotice] = useState<string | null>(
    typeof stateNotice === 'string' ? stateNotice : null,
  );
  useEffect(() => {
    if (typeof stateNotice === 'string') setNotice(stateNotice);
    else if (navType !== 'REPLACE') setNotice(null);
  }, [stateNotice, navType]);

  // The plan whose completion reports the page renders: the one the URL names.
  // Every other plan's reports are left out of the list — they were ~65% of a
  // multi-megabyte response re-fetched on every plan or task event.
  const reportsFor = route.plan;
  // What the next fetch asks for. Written by the effect below before it calls
  // reload, so a reload fired by a WS frame or the poll asks the same thing.
  const fetchKey = useRef<{ projectId: number | null; reportsFor: string | null }>({
    projectId,
    reportsFor,
  });
  // At most one list fetch in flight. Signals that arrive meanwhile (a burst of
  // task_updated frames, the 5s poll, a selection change) collapse into ONE
  // trailing fetch with the latest key. Before this every signal started its own
  // fetch, and a slow daemon stacked a dozen of them over each other.
  const inFlight = useRef(false);
  const fetchAgain = useRef(false);

  const reload = useCallback(function run(): void {
    if (inFlight.current) {
      fetchAgain.current = true;
      return;
    }
    const { projectId: pid, reportsFor: plan } = fetchKey.current;
    fetchingFor.current = pid;
    if (pid === null) {
      setLoaded({ projectId: null, rows: [] });
      return;
    }
    inFlight.current = true;
    fetchEpics(pid, { reportsFor: plan === null ? [] : [plan] })
      .then((rows) => {
        if (fetchingFor.current !== pid) return;
        setLoaded((prev) => ({
          projectId: pid,
          rows: carryReports(prev !== null && prev.projectId === pid ? prev.rows : null, rows),
        }));
        setError(null);
      })
      .catch((e: unknown) => {
        if (fetchingFor.current !== pid) return;
        setError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => {
        inFlight.current = false;
        if (fetchAgain.current) {
          fetchAgain.current = false;
          run();
        }
      });
  }, []);

  useEffect(() => {
    fetchKey.current = { projectId, reportsFor };
    reload();
  }, [projectId, reportsFor, reload]);

  // A board task changing (activation, a move to done) can change a phase's
  // gate, and plan_updated fires on checkbox flips / lifecycle transitions —
  // refetch the epics on either signal for this project.
  const onMessage = useCallback(
    (msg: WSMessage): void => {
      if (msg.type !== 'task_updated' && msg.type !== 'plan_updated') return;
      if (projectId !== null && msg.payload.projectId !== projectId) return;
      reload();
    },
    [projectId, reload],
  );
  useLiveUpdates(onMessage, reload);

  // Reconcile net while any visible phase run (or re-verification) is live:
  // plan_updated covers the run edges and the verdict stamp, this 5s poll covers
  // a missed frame mid-run. Cleared when none run.
  const anyRunning = useMemo(
    () =>
      (epics ?? []).some(
        (e) =>
          e.planRun?.runState === 'running' ||
          e.phases.some((p) => p.runState === 'running' || p.verifyRunning === true),
      ),
    [epics],
  );
  useEffect(() => {
    if (!anyRunning) return;
    // A hidden tab skips the safety-net poll; plan_updated frames still refresh it.
    const id = setInterval(() => {
      if (document.visibilityState !== 'hidden') reload();
    }, 5000);
    return () => {
      clearInterval(id);
    };
  }, [anyRunning, reload]);

  const filtered = useMemo(
    () => (epics ?? []).filter((e) => planFilterOf(e) === filter),
    [epics, filter],
  );

  // Machine corrections, all replace (a correction is not a step): `/plans` →
  // the first plan of its filter (an EMPTY filter stays put, empty state);
  // `?task=`/`?plan=` [&phase=][&tab=revisions] → the canonical externalId path
  // (the numeric hand-off is permanent — PlanningMode, PlanRunCard and old
  // bookmarks use it); an unknown plan / phase → the nearest valid level; an
  // unavailable or malformed tab → the tab its panel falls back to. Only once
  // THIS project's epics have loaded (`epics` is null while the rows are another
  // project's — see `loaded`): [] also means "project not resolved yet" on a cold
  // visit, and ScopeProvider is still rewriting ?scope= then (main.tsx
  // ProjectTabRedirect). Idempotent: `correct` no-ops when nothing changes.
  // A plan link minted before `swarmery migrate-plans` moved the plan carries
  // its old id (yyyy-mm-dd-slug). The daemon answers /api/tasks/<old id> with
  // the plan's canonical externalId (task_aliases), and the correction below
  // replaces the address with it — phase and tab kept, no stale-link notice.
  // Asked once per unknown id; a miss falls back as any unknown plan does.
  const unknownPlan =
    epics !== null && epics.length > 0 && route.plan !== null && !epics.some((e) => e.externalId === route.plan)
      ? route.plan
      : null;
  const [alias, setAlias] = useState<{ from: string; to: string | null } | null>(null);
  useEffect(() => {
    if (unknownPlan === null || alias?.from === unknownPlan) return;
    let live = true;
    void resolvePlanAlias(unknownPlan).then((to) => {
      if (live) setAlias({ from: unknownPlan, to });
    });
    return () => {
      live = false;
    };
  }, [unknownPlan, alias]);

  useEffect(() => {
    if (epics === null || epics.length === 0) return;
    if (unknownPlan !== null) {
      if (alias?.from !== unknownPlan) return; // the alias lookup is still out
      const to = alias.to;
      if (to !== null && to !== unknownPlan && epics.some((e) => e.externalId === to)) {
        correct(canonicalPlansTarget({ ...route, plan: to }, epics).target);
        return;
      }
    }
    // A plan / phase / legacy id the link named and this project does not have
    // rides this replace as a notice (SC-8). A canonicalised tab (malformed, or
    // unavailable on this plan / phase) is expected and stays silent.
    const { target, missing } = canonicalPlansTarget(route, epics);
    correct(target, staleNotice(missing, location.search));
  }, [epics, route, correct, location.search, unknownPlan, alias]);

  const activeEpic = useMemo(
    () => (selected !== null ? (filtered.find((e) => e.taskId === selected) ?? null) : null),
    [filtered, selected],
  );

  // The browser tab names what is open (SC-11), most specific first.
  useDocumentTitle(plansTitle(activeEpic, detailTarget, project?.name ?? slug));

  const lifecycle = (epic: Epic, action: EpicLifecycleAction): void => {
    if (
      action === 'archive' &&
      !window.confirm(t`Archive this plan? The task folder moves to the archive/ zone.`)
    )
      return;
    setBusyLifecycle(true);
    setActionError(null);
    epicLifecycle(epic.taskId, action)
      .then(() => reload())
      .catch((e: unknown) => {
        setActionError(e instanceof Error ? e.message : String(e));
        // A 409 usually means the UI acted on stale state — refresh to reconcile.
        reload();
      })
      .finally(() => setBusyLifecycle(false));
  };

  // Phase-run controls (interactive-planning-v2 phase 6), lifted here so the
  // phase rail can offer Retry on a failed run. The server re-checks every
  // gate; the client-side disable is a courtesy, and a 409 body (unmet deps,
  // already running) surfaces in the inline error strip in EpicDetail.
  const [runBusy, setRunBusy] = useState<number | null>(null); // phase id
  // Keyed by the plan the failure belongs to. A bare string here was rendered under
  // whichever epic happened to be selected, so one plan's acquire error appeared to
  // afflict every plan in the workspace — and survived switching between them.
  // forcePhaseId is set only for the one refusal `force` overrides
  // (`blocked-unchanged`): the phase the strip's "Run anyway" re-runs.
  // branches is set only for `deps-unmerged`: the diverged dependency branches
  // the strip offers to open a change request for.
  // unmerged is set for `plan-unmerged`, whichever run was refused: the strip
  // then offers to merge the plan's PR instead of printing the refusal.
  const [runMsg, setRunMsg] = useState<{
    taskId: number;
    text: string;
    forcePhaseId: number | null;
    branches: string[];
    unmerged?: boolean;
  } | null>(null);
  const failRunMsg = useCallback(
    (taskId: number) =>
      (e: unknown): void =>
        setRunMsg({
          taskId,
          text: e instanceof Error ? e.message : String(e),
          forcePhaseId: null,
          branches: [],
          unmerged: e instanceof Error && (e as PhaseRunBranchError).code === 'plan-unmerged',
        }),
    [],
  );
  // Which model the next phase run starts with. Lives HERE, with startRun, so the
  // places that can start one — the phase row's Run button, the detail panel's
  // Retry and the state block's run/retry action — cannot disagree about it.
  const [phaseRunModel, setPhaseRunModel] = useState<PhaseRunModel>(readStoredPhaseRunModel);
  // The effort twin, owned here for the same reason: the three places that can
  // start a run must not disagree about how hard it thinks either.
  const [phaseRunEffort, setPhaseRunEffort] = useState<PhaseRunEffort>(readStoredPhaseRunEffort);

  // The cannot-stack 409 over a leftover worktree (plan 098): not a message to
  // read but a choice (continue from that work or start from scratch), so it
  // gets a modal; `retry` replays the refused run once the daemon resolved it.
  const [staleRun, setStaleRun] = useState<{
    taskId: number;
    phaseId: number;
    worktree: StaleWorktree;
    retry: () => void;
  } | null>(null);

  const startRun = useCallback(
    (taskId: number, phaseId: number, force = false): void => {
      setRunBusy(phaseId);
      setRunMsg(null);
      try {
        localStorage.setItem(PHASE_RUN_MODEL_KEY, phaseRunModel);
        localStorage.setItem(PHASE_RUN_EFFORT_KEY, phaseRunEffort);
      } catch {
        // storage unavailable — the choices still apply to this run
      }
      // `default` means send no key at all: undefined, not ''. For both, that is
      // what hands the decision to the phase doc's own header line.
      runEpicPhase(
        taskId,
        phaseId,
        phaseRunModel === 'default' ? undefined : phaseRunModel,
        phaseRunEffort === 'default' ? undefined : phaseRunEffort,
        force,
      )
        .then(() => reload())
        .catch((e: unknown) => {
          failRunMsg(taskId)(e);
          // Keyed off the 409's `code`, never off which fields arrived: a
          // presence sniff silently re-classifies every future case that
          // happens to carry `branch`.
          const code = e instanceof Error ? (e as PhaseRunBranchError).code : undefined;
          // The refusal `force` overrides: the strip offers to run it anyway.
          if (code === 'blocked-unchanged' && e instanceof Error)
            setRunMsg({ taskId, text: e.message, forcePhaseId: phaseId, branches: [] });
          // Stranded dependency work: the strip offers "Open <change>" per branch.
          if (code === 'deps-unmerged' && e instanceof Error)
            setRunMsg({ taskId, text: e.message, forcePhaseId: null, branches: (e as PhaseRunBranchError).branches ?? [] });
          // A leftover worktree with its facts: the modal resolves it, then the
          // same run is started again. Without them (an older daemon) the strip's
          // message is all there is.
          const worktree = e instanceof Error ? (e as PhaseRunBranchError).worktree : undefined;
          if (code === 'cannot-stack' && worktree !== undefined)
            setStaleRun({ taskId, phaseId, worktree, retry: () => startRunRef.current(taskId, phaseId, force) });
        })
        .finally(() => setRunBusy(null));
    },
    [reload, failRunMsg, phaseRunModel, phaseRunEffort],
  );
  // The modal's retry calls the CURRENT startRun, which is defined in terms of
  // itself only through this ref.
  const startRunRef = useRef(startRun);
  startRunRef.current = startRun;
  // The strip's "Run anyway" for the plan on screen, or null when its refusal is
  // not the one `force` overrides.
  const forceRunFor = (taskId: number): (() => void) | null => {
    if (runMsg === null || runMsg.taskId !== taskId) return null;
    const phaseId = runMsg.forcePhaseId;
    return phaseId === null ? null : () => startRun(taskId, phaseId, true);
  };
  const cancelRun = useCallback(
    (taskId: number, phaseId: number): void => {
      setRunBusy(phaseId);
      setRunMsg(null);
      cancelEpicPhaseRun(taskId, phaseId)
        .then(() => reload())
        .catch(failRunMsg(taskId))
        .finally(() => setRunBusy(null));
    },
    [reload, failRunMsg],
  );

  // "Verify again": grade a finished phase's run branch with the read-only
  // verifier, no executor. One hook for every site that offers it (row, detail
  // panel, diagnosis modal); a refusal lands in the same strip as a run's.
  const clearRunMsg = useCallback((): void => setRunMsg(null), []);
  const refuseReverify = useCallback((taskId: number, e: unknown): void => failRunMsg(taskId)(e), [failRunMsg]);
  const reverify = useReverify({ onStart: clearRunMsg, onAccepted: reload, onRefused: refuseReverify });
  // "Accept without verdict": accept an inconclusive grade with a reason, no
  // re-grade. Same error strip; a 409 (not inconclusive / already accepted) says why.
  const acceptVerify = useAcceptVerify({ onStart: clearRunMsg, onAccepted: reload, onRefused: refuseReverify });

  // Whole-plan runs: one agent driving core's run-plan skill over every phase.
  // Same error strip as phase runs — the server re-checks every gate and its
  // 409 body (a phase run holds the docs, plan not active, already complete)
  // says which one bit.
  const [planRunBusy, setPlanRunBusy] = useState(false);
  // The branch-holds-commits 409, once it has happened. That refusal is not a
  // message to read — it is a decision (merge the commits or destroy them), so it
  // gets a modal instead of the error strip. The agent/mode of the refused call
  // ride along so "Run plan again" replays it exactly rather than re-deriving it.
  const [planDirty, setPlanDirty] = useState<{
    dirty: PlanBranchDirty;
    taskId: number;
    agent: string;
    mode: PlanRunMode;
  } | null>(null);

  // The plan-is-not-committed 409: the plan's files are not in git, so no phase
  // run could read them. A modal for the same reason as the dirty branch — it
  // names what to commit — and `retry` replays the refused start.
  const [planUncommitted, setPlanUncommitted] = useState<{
    uncommitted: PlanUncommitted;
    retry: () => void;
  } | null>(null);
  const showUncommitted = useCallback((e: unknown, retry: () => void): void => {
    const err = e as PhaseRunBranchError;
    if (e instanceof Error && err.code === 'plan-uncommitted')
      setPlanUncommitted({
        uncommitted: { planDir: err.planDir ?? '', files: err.files ?? [], message: e.message },
        retry,
      });
  }, []);

  const startPlanRun = useCallback(
    (taskId: number, agent: string, mode: PlanRunMode): void => {
      setPlanRunBusy(true);
      setRunMsg(null);
      runEpicPlan(taskId, { agent, mode })
        .then(() => reload())
        .catch((e: unknown) => {
          failRunMsg(taskId)(e);
          showUncommitted(e, () => startPlanRun(taskId, agent, mode));
          // Keyed off the 409's `code`, never off which fields arrived: a
          // presence sniff silently re-classifies every future case that
          // happens to carry `branch`. The fields stay display data.
          const branchErr = e as PhaseRunBranchError;
          if (e instanceof Error && branchErr.code === 'branch-dirty')
            setPlanDirty({
              dirty: {
                branch: branchErr.branch ?? '',
                commitsAhead: branchErr.commitsAhead ?? 0,
                base: branchErr.base ?? '',
                message: e.message,
              },
              taskId,
              agent,
              mode,
            });
        })
        .finally(() => setPlanRunBusy(false));
    },
    [reload, failRunMsg, showUncommitted],
  );
  // Starting a phase asks how first (PhaseRunModal): on autopilot — an
  // orchestration of that one phase — or plainly.
  const [phaseAsk, setPhaseAsk] = useState<{ taskId: number; phaseId: number; name: string } | null>(null);
  const startPhaseAutopilot = useCallback(
    (taskId: number, phaseId: number): void => {
      setRunBusy(phaseId);
      setRunMsg(null);
      runEpicPlan(taskId, {
        mode: 'autopilot',
        phaseId,
        ...(phaseRunModel === 'default' ? {} : { model: phaseRunModel }),
        ...(phaseRunEffort === 'default' ? {} : { effort: phaseRunEffort }),
      })
        .then(() => reload())
        .catch((e: unknown) => {
          failRunMsg(taskId)(e);
          showUncommitted(e, () => startPhaseAutopilot(taskId, phaseId));
        })
        .finally(() => setRunBusy(null));
    },
    [reload, failRunMsg, showUncommitted, phaseRunModel, phaseRunEffort],
  );
  const cancelPlanRun = useCallback(
    (taskId: number): void => {
      setPlanRunBusy(true);
      setRunMsg(null);
      cancelEpicPlanRun(taskId)
        .then(() => reload())
        .catch(failRunMsg(taskId))
        .finally(() => setPlanRunBusy(false));
    },
    [reload, failRunMsg],
  );

  if (projLoading) return <Loading label={t`workspace…`} />;
  if (project === null) {
    return (
      <div className="px-4 py-8 desk:px-8">
        <Empty>
          <Trans>unknown project — pick one from the switcher</Trans>
        </Empty>
      </div>
    );
  }
  if (error !== null) {
    return (
      <div className="px-4 py-6 desk:px-8">
        <ErrorBox message={error} onRetry={reload} />
      </div>
    );
  }
  if (epics === null) return <Loading label={t`epics…`} />;

  // Resolve the selection against the CURRENT epic — a refetch can drop the
  // referenced phase (plan rescan), in which case the panel closes itself and
  // the phase list comes back.
  const filterLabel = i18n._(FILTER_LABEL[filter]);
  let detail: DetailSel | null = null;
  if (activeEpic !== null && detailTarget !== null) {
    if (detailTarget.kind === 'plan') {
      detail = { kind: 'plan', tab: detailTarget.tab };
    } else if (detailTarget.kind === 'files') {
      detail = { kind: 'files', path: detailTarget.path };
    } else {
      const p = activeEpic.phases.find((x) => x.seq === detailTarget.seq);
      detail = p !== undefined ? { kind: 'phase', phase: p, tab: detailTarget.tab } : null;
    }
  }

  const openDetails = (): void => {
    if (activeEpic !== null) go({ plan: activeEpic.externalId, detail: planOpenDetail('plan') });
  };
  const newPlanHref = `/p/${encodeURIComponent(slug)}/plans${tabParamHref(location.search, 'tab', 'new', 'plans')}`;

  return (
    <LandSignInContext.Provider value={landSignIn}>
      <PlaceLayout
        solo
        narrow={activeEpic === null || (listFirst && detail === null) ? 'list' : 'detail'}
        // Two stacked islands, only once a plan is open (D-17): EpicDetail builds
        // its own fixed header band and scrolling content band, 8px apart, so the
        // one island PlaceLayout would otherwise draw around this whole pane has
        // to stand down. The empty "select an epic" state keeps that single
        // island — there is nothing here to split in two.
        bareDetail={activeEpic !== null}
        list={
          <PlanList
            epics={epics}
            filter={filter}
            onFilter={(status) => go({ plan: null, status })}
            selectedTaskId={selected}
            // A row is a real link (Cmd-click opens a new tab). The selected one links
            // to where we are, so re-clicking it keeps its open details — except
            // from a phase page, where the plan's row is the way to all its phases.
            hrefOf={(e) =>
              e.taskId === selected && route.detail?.kind !== 'phase'
                ? here
                : plansHref(slug, { plan: e.externalId }, location.search)
            }
            onOpen={() => setListFirst(false)}
            onStep={(e) => go({ plan: e.externalId })}
            onPrimary={openDetails}
            onNew={() => navigate(newPlanHref)}
          />
        }
        detail={
          // No padding above: the plan's and the phase's bands start at the column's top.
          <>
            {/* The quality gates' kill switch is off: every phase runs at level off. */}
            <QualityGatesBanner qualityGates={health?.qualityGates} />
            {actionError !== null && (
              <div
                role="alert"
                className="mx-4 my-3 flex items-center gap-2 rounded-lg border border-red/40 bg-red/10 px-3 py-1.5 font-mono text-[11px] text-red desk:mx-7"
              >
                <span className="min-w-0 flex-1">{actionError}</span>
                <button type="button" onClick={() => setActionError(null)} aria-label={t`dismiss`} className="text-red/70">
                  ×
                </button>
              </div>
            )}
            {/* A stale link's notice (SC-8): the actionError strip's shape, in amber —
                the page did land somewhere valid, nothing failed. */}
            {notice !== null && (
              <div
                role="status"
                className="mx-4 my-3 flex items-center gap-2 rounded-lg border border-amber/40 bg-amber/10 px-3 py-1.5 font-mono text-[11px] text-amber desk:mx-7"
              >
                <span className="min-w-0 flex-1">{notice}</span>
                <button type="button" onClick={() => setNotice(null)} aria-label={t`dismiss notice`} className="text-amber/70">
                  ×
                </button>
              </div>
            )}
            {activeEpic === null ? (
              epics.length === 0 ? null : (
                <div className="px-4 pt-[22px] pb-10 desk:px-7">
                  <Empty>
                    {filtered.length === 0 ? <Trans>no {filterLabel} plans</Trans> : <Trans>select an epic</Trans>}
                  </Empty>
                </div>
              )
            ) : (
            <EpicDetail
              epic={activeEpic}
              detail={detail}
              busyLifecycle={busyLifecycle}
              onLifecycle={lifecycle}
              onDocChanged={reload}
              onShowList={() => {
                setListFirst(true);
                go({ plan: activeEpic.externalId });
              }}
              onOpenPhase={(seq, tab) => go({ plan: activeEpic.externalId, detail: { kind: 'phase', seq, tab } })}
              onOpenPlan={(tab) => go({ plan: activeEpic.externalId, detail: planOpenDetail(tab) })}
              onMode={(mode) =>
                go(
                  mode === 'files'
                    ? { plan: activeEpic.externalId, detail: { kind: 'files', path: null } }
                    : { plan: activeEpic.externalId },
                )
              }
              onFilePath={(path) => {
                const target: PlansTarget = { plan: activeEpic.externalId, detail: { kind: 'files', path } };
                // Filling in a files URL that names no file (the stored tab
                // back, a first visit's README) is a correction, not a step.
                if (detailTarget?.kind === 'files' && detailTarget.path === null) correct(target);
                else go(target);
              }}
              onCloseDetail={() => go({ plan: activeEpic.externalId })}
              phaseHref={(seq, tab) =>
                plansHref(slug, { plan: activeEpic.externalId, detail: { kind: 'phase', seq, tab } }, location.search)
              }
              planHref={(tab) =>
                plansHref(slug, { plan: activeEpic.externalId, detail: planOpenDetail(tab) }, location.search)
              }
              revId={urlRevId}
              onOpenRevision={(revId) =>
                go({ plan: activeEpic.externalId, detail: { kind: 'plan', tab: 'revisions', revId } })
              }
              onRevisionMissing={() => {
                // The revision the link named is not this plan's (SC-8).
                correct(
                  { plan: activeEpic.externalId, detail: { kind: 'plan', tab: 'revisions' } },
                  urlRevId !== null ? revisionNotFound(urlRevId) : null,
                );
              }}
              runBusy={runBusy}
              runMsg={runMsg !== null && runMsg.taskId === activeEpic.taskId ? runMsg.text : null}
              runBranches={runMsg !== null && runMsg.taskId === activeEpic.taskId ? runMsg.branches : []}
              runUnmerged={runMsg !== null && runMsg.taskId === activeEpic.taskId && runMsg.unmerged === true}
              onPlanMerged={() => {
                setRunMsg(null);
                reload();
              }}
              onForceRun={forceRunFor(activeEpic.taskId)}
              onRun={(phaseId) => {
                // A plan run in flight already drives the phases: its orchestrator
                // answers for them, so the phase starts as it always did.
                if (activeEpic.planRun?.runState === 'running') {
                  startRun(activeEpic.taskId, phaseId);
                  return;
                }
                const name = activeEpic.phases.find((p) => p.id === phaseId)?.name ?? '';
                setPhaseAsk({ taskId: activeEpic.taskId, phaseId, name });
              }}
              onCancelRun={(phaseId) => cancelRun(activeEpic.taskId, phaseId)}
              reverify={reverify}
              onReverify={(phaseId) => reverify.start(activeEpic.taskId, phaseId)}
              acceptVerify={{
                busy: acceptVerify.busy,
                start: (phaseId, reason) => acceptVerify.start(activeEpic.taskId, phaseId, reason),
              }}
              phaseRunModel={phaseRunModel}
              phaseRunEffort={phaseRunEffort}
              planRunBusy={planRunBusy}
              onRunPlan={(agent, mode) => startPlanRun(activeEpic.taskId, agent, mode)}
              onCancelPlanRun={() => cancelPlanRun(activeEpic.taskId)}
              terms={vcs?.terms ?? null}
            />
            )}
          </>
        }
      />

      {/* The plan run refused to start because its branch still holds commits.
          Not an error strip: the user has to choose between merging that work and
          destroying it, and the modal is where both choices live. */}
      {phaseAsk !== null && (
        <PhaseRunModal
          phaseName={phaseAsk.name}
          phase={epics?.find((e) => e.taskId === phaseAsk.taskId)?.phases.find((p) => p.id === phaseAsk.phaseId)}
          model={phaseRunModel}
          onModel={setPhaseRunModel}
          effort={phaseRunEffort}
          onEffort={setPhaseRunEffort}
          disabled={runBusy !== null}
          onClose={() => setPhaseAsk(null)}
          onRun={(how) => {
            const { taskId, phaseId } = phaseAsk;
            setPhaseAsk(null);
            if (how === 'autopilot') startPhaseAutopilot(taskId, phaseId);
            else startRun(taskId, phaseId);
          }}
        />
      )}
      {staleRun !== null && (
        <PhaseWorktreeStaleModal
          taskId={staleRun.taskId}
          phaseId={staleRun.phaseId}
          phaseName={
            epics?.find((e) => e.taskId === staleRun.taskId)?.phases.find((p) => p.id === staleRun.phaseId)?.name ?? ''
          }
          worktree={staleRun.worktree}
          onClose={() => setStaleRun(null)}
          onResolved={() => {
            const { retry } = staleRun;
            setStaleRun(null);
            retry();
          }}
        />
      )}
      {planUncommitted !== null && (
        <PlanUncommittedModal
          uncommitted={planUncommitted.uncommitted}
          onClose={() => setPlanUncommitted(null)}
          onRetry={() => {
            const { retry } = planUncommitted;
            setPlanUncommitted(null);
            retry();
          }}
        />
      )}
      {planDirty !== null && (
        <PlanBranchDirtyModal
          taskId={planDirty.taskId}
          dirty={planDirty.dirty}
          onClose={() => setPlanDirty(null)}
          onRetry={() => startPlanRun(planDirty.taskId, planDirty.agent, planDirty.mode)}
        />
      )}
    </LandSignInContext.Provider>
  );
}
