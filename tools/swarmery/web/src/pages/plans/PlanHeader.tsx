// The head of a plan (handoff §6), one band with the blocker banner over it when
// phases wait on the operator, and a notice when the plan is paused or archived.
// A crumb line, the title and one sentence on where the plan stands, beside the
// actions; then a bar of the phases, each segment coloured by its state and opening
// that phase. The goal, a legend and the metadata unfold from ⋯. One button runs, pauses or resumes,
// whichever the state calls for; what the design leaves out of that row goes behind ⋯.
//
// Forecast has no number here on purpose: phases carry only size and duration bands,
// no dollars, so the metadata says what the API does have (plan D-5, D-10), and what
// a run started now would use.
//
// A plan kept in the project's specs/ also says where it stands (SC-17) when the
// daemon's plan branch mode is on: only on this computer, sent for review (linking
// its PR), or in the default branch. A local plan git does not ignore offers to
// open its PR; a failed attempt shows why, and the same button retries. A plan
// under review cannot run, so "Merge plan PR" stands where "Run plan" will be.
//
// A plan in the default branch whose files the daemon changed since (SC-21) says
// how many of them wait for the record PR, links that PR once it is open, and
// offers "Send edits" to push them now instead of at the next automatic send.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link, useLocation } from 'react-router-dom';
import type { Epic, EpicPhase, PlanRecord, PlanRunMode, TerminalSession } from '../../api/types';
import { type EpicLifecycleAction, flushPlanRecord, openPlanPR } from '../../api';
import { BTN, BTN_MAIN } from '../../components/place/buttons';
import { BlockerBanner, CrumbBack, DetailHeader, NoticeBand } from '../../components/place/DetailHeader';
import { StateGlyph } from '../../components/place/StateGlyph';
import { useAnchoredLayer } from '../../components/useAnchoredLayer';
import { ageSpan } from '../../lib/sessionsView';
import { useProjectWorkspace } from '../../workspace/ProjectContext';
import { MergePlanPR } from './MergePlanPR';
import { PlanBar } from './PlanBar';
import { phaseRunEffortLine, phaseRunModelLine, type PhaseRunEffort, type PhaseRunModel } from './PhaseRunPickers';
import { PlanRunDialog, PlanRunLive } from './PlanRunControls';
import { TerminalBadge } from './TerminalBadge';
import {
  blockerDetail,
  fmtSpent,
  needYouCount,
  planBranch,
  planGoal,
  planLegend,
  planRunFailed,
  planSpent,
  planStateLine,
  planUpdatedAt,
  type PlanGlyph,
  segmentLabel,
  segmentState,
  segmentWord,
} from './planModel';
import { plansHref, type PlanOpenTarget, type PlanPageMode } from './plansUrl';
import { SegmentBar } from './SegmentBar';
import { SEGMENT_TONE } from './segmentTone';
import { usePlanDoc } from './usePlanDoc';

/** The lead words' colour: amber only where the plan waits on the operator. */
const PLAN_LEAD_TONE: Record<PlanGlyph, string> = {
  needs: 'text-amber',
  working: 'text-green',
  failed: 'text-red',
  done: 'text-ink',
  stopped: 'text-ink',
  pending: 'text-ink',
};

const HEADER_COLLAPSED_KEY = 'swarmery.planHeaderCollapsed';

/** Folded unless the operator unfolded it last time; folded too when storage
 * is unavailable (Safari private mode throws on access, not just on write). */
function readStoredCollapsed(): boolean {
  try {
    return localStorage.getItem(HEADER_COLLAPSED_KEY) !== '0';
  } catch {
    return true;
  }
}

interface MenuItem {
  label: string;
  hint: string;
  disabled?: boolean;
  onSelect: () => void;
}

/** `⋯` on a `rounded-xl` + `overflow-hidden` island (D-17) can no longer afford an
 * absolutely-positioned dropdown — the island clips it. `useAnchoredLayer`
 * measures the button and portals the panel to `document.body`, fixed, same as
 * `Explain`'s popover — so the island's own clipping never reaches it. */
function PlanMenu({ items }: { items: readonly MenuItem[] }): JSX.Element {
  const { t } = useLingui();
  const btnRef = useRef<HTMLButtonElement | null>(null);
  const { anchor, layerRef, openAt, close } = useAnchoredLayer('below');
  const open = anchor !== null;
  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent): void => {
      const target = e.target;
      if (!(target instanceof Node)) return;
      if (btnRef.current?.contains(target) === true) return;
      if (layerRef.current?.contains(target) === true) return;
      close();
    };
    // In capture, ahead of Esc backing out of the plan's open details.
    const onKey = (e: KeyboardEvent): void => {
      if (e.key !== 'Escape') return;
      e.stopPropagation();
      close();
    };
    document.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey, true);
    return () => {
      document.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey, true);
    };
  }, [open, close, layerRef]);
  const menu = !open
    ? null
    : createPortal(
        <div
          ref={layerRef}
          role="menu"
          aria-label={t`plan actions`}
          className="fixed z-30 flex min-w-[220px] flex-col rounded-lg border border-line-strong bg-surface p-1 opacity-0 shadow-[0_12px_30px_rgba(0,0,0,0.35)] transition-opacity duration-100"
        >
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              aria-label={item.label}
              disabled={item.disabled === true}
              onClick={() => {
                close();
                item.onSelect();
              }}
              className="cursor-pointer rounded-[6px] border-none bg-transparent px-[10px] py-[7px] text-left text-[13px] leading-[normal] text-ink hover:bg-surface2 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {item.label}
              <div className="text-[11px] text-ink-dim">{item.hint}</div>
            </button>
          ))}
        </div>,
        document.body,
      );
  return (
    <span className="relative inline-flex">
      <button
        ref={btnRef}
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={t`plan actions`}
        onClick={(e) => (open ? close() : openAt(e.currentTarget.getBoundingClientRect()))}
        className={BTN}
      >
        ⋯
      </button>
      {menu}
    </span>
  );
}

export interface PlanHeaderProps {
  epic: Epic;
  resolvedSeqs: Set<number>;
  complete: boolean;
  now: number;
  /** Sessions with this plan open in a terminal. */
  terminal: TerminalSession[];
  busyLifecycle: boolean;
  onLifecycle: (epic: Epic, action: EpicLifecycleAction) => void;
  planRunBusy: boolean;
  phaseRunActive: boolean;
  onRunPlan: (agent: string, mode: PlanRunMode) => void;
  /** The plan's PR was merged from here — refetch the plan. */
  onPlanMerged?: (() => void) | undefined;
  onCancelPlanRun: () => void;
  /** A details tab, or a plan-doc door (`plan`/`spec`/`edit` → that file in
   * Files mode). */
  onOpenPlan: (tab: PlanOpenTarget) => void;
  /** Which mode the plan page is in — the «Phases | Files» switch's state. */
  mode?: PlanPageMode;
  /** The switch; without it the header draws none. */
  onMode?: ((mode: PlanPageMode) => void) | undefined;
  /** Revisions waiting for a decision. */
  stagedCount: number;
  reviseBusy: boolean;
  onRevise: () => void;
  /** What a phase run started now uses, as the ledger's pickers hold it. */
  phaseRunModel: PhaseRunModel;
  phaseRunEffort: PhaseRunEffort;
  /** A phase is open under this header: it renders as the condensed PlanBar
   * instead (D-14), and `onBack` is then the bar's title's only job. */
  nested?: boolean;
  /** Nested only: the bar's title leads back to the phase list. */
  onBack?: () => void;
  /** Back to the list of plans, where it is not on screen beside the plan. */
  onShowList?: (() => void) | undefined;
}

/** The plan's phases counted by effective quality level, strictest first —
 *  "3 strict · 5 standard · 1 off" — skipping a level no phase is at. A phase
 *  that never ran under a level counts as off. null when every phase is off: a
 *  project without a `quality` block shows the header it always had. The level
 *  names are the config's own values, untranslated. */
export function planQualitySummary(phases: readonly Pick<EpicPhase, 'qualityLevel'>[]): string | null {
  const n = { strict: 0, standard: 0, off: 0 };
  for (const p of phases) {
    const l = p.qualityLevel;
    if (l === 'strict') n.strict++;
    else if (l === 'standard') n.standard++;
    else n.off++;
  }
  if (n.strict === 0 && n.standard === 0) return null;
  return (['strict', 'standard', 'off'] as const)
    .filter((k) => n[k] > 0)
    .map((k) => `${String(n[k])} ${k}`)
    .join(' · ');
}

export function PlanHeader({
  epic,
  resolvedSeqs,
  complete,
  now,
  terminal,
  busyLifecycle,
  onLifecycle,
  planRunBusy,
  phaseRunActive,
  onRunPlan,
  onPlanMerged,
  onCancelPlanRun,
  onOpenPlan,
  mode = 'phases',
  onMode,
  stagedCount,
  reviseBusy,
  onRevise,
  phaseRunModel,
  phaseRunEffort,
  nested = false,
  onBack,
  onShowList,
}: PlanHeaderProps): JSX.Element {
  const { t } = useLingui();
  const { slug } = useProjectWorkspace();
  const { search } = useLocation();
  const [dialogOpen, setDialogOpen] = useState(false);
  // Folded, the band keeps its title, actions and phase bar and gives the rest
  // of its height back to the phases. One choice for every plan, kept across visits.
  const [collapsed, setCollapsed] = useState(readStoredCollapsed);
  const toggleCollapsed = (): void => {
    const next = !collapsed;
    setCollapsed(next);
    try {
      localStorage.setItem(HEADER_COLLAPSED_KEY, next ? '1' : '0');
    } catch {
      // The choice then lasts for this visit only.
    }
  };
  const updated = planUpdatedAt(epic);
  const ago = updated === null ? null : ageSpan(now - new Date(updated).getTime());
  const card = epic.cardExternalId;
  const [readme] = usePlanDoc(epic.taskId, 'README.md', updated);
  const goal = readme ? planGoal(readme) : null;
  const branch = planBranch(epic);
  const run = epic.planRun;
  const planRunning = run?.runState === 'running';
  const running = planRunning || phaseRunActive;
  // Its phases are refused until the default branch has it (plan-unmerged).
  const underReview = epic.planState === 'pr-open' && epic.status === 'active';
  const runFailed = planRunFailed(epic, resolvedSeqs);
  const needs = needYouCount(epic);
  const spent = planSpent(epic);
  const segments = epic.phases.map((phase) => ({ phase, state: segmentState(phase, resolvedSeqs) }));
  const legend = planLegend(segments.map((s) => s.state));
  const quality = planQualitySummary(epic.phases);

  const lifecycle = (action: EpicLifecycleAction) => (): void => onLifecycle(epic, action);
  const menu: MenuItem[] = [];
  if (epic.status === 'active' && !running) {
    menu.push({
      label: t`Pause plan`,
      hint: t`nothing new starts until you resume`,
      disabled: busyLifecycle,
      onSelect: lifecycle('pause'),
    });
  }
  menu.push({
    label: t`Revise plan`,
    hint: running
      ? t`a run owns the plan docs — revise once it finishes`
      : t`interview against this plan and stage the changes as a reviewable diff`,
    disabled: reviseBusy || running,
    onSelect: onRevise,
  });
  menu.push({
    label: t`Edit phases`,
    hint: t`the README holds the phase table: reorder, rename by hand`,
    onSelect: () => onOpenPlan('edit'),
  });
  menu.push(
    epic.status === 'archived'
      ? {
          label: t`Unarchive`,
          hint: t`back in the list; runs and history stayed`,
          disabled: busyLifecycle,
          onSelect: lifecycle('restore'),
        }
      : {
          label: t`Archive plan`,
          hint: t`moves it to Archived; runs and history stay`,
          disabled: busyLifecycle,
          onSelect: lifecycle('archive'),
        },
  );

  menu.push({
    label: collapsed ? t`Show plan details` : t`Hide plan details`,
    hint: t`the goal, the legend, spec coverage and what a run uses`,
    onSelect: toggleCollapsed,
  });

  const line = planStateLine(epic, resolvedSeqs);
  const specCovered = epic.spec?.covered ?? 0;
  const specTotal = epic.spec?.total ?? 0;

  const banner = (
    <>
      {needs > 0 && (
        <BlockerBanner
          to={`/p/${encodeURIComponent(slug)}/needs-you`}
          lead={plural(needs, {
            one: '# phase waits on a decision from you',
            few: '# phases wait on a decision from you',
            many: '# phases wait on a decision from you',
            other: '# phases wait on a decision from you',
          })}
          detail={blockerDetail(legend)}
        />
      )}
      {/* Pausing only writes a status: it refuses new runs and stops none. */}
      {epic.status === 'paused' && (
        <NoticeBand>
          {running
            ? t`paused · the run in flight keeps going; nothing new starts after it`
            : t`paused · nothing new starts until you resume`}
        </NoticeBand>
      )}
      {epic.status === 'archived' && <NoticeBand>{t`archived · shown under Archived in the list; nothing runs`}</NoticeBand>}
    </>
  );

  if (nested) {
    const action = epic.status === 'archived' ? (
      <button type="button" disabled className={BTN}>
        {t`archived`}
      </button>
    ) : epic.status === 'paused' ? (
      <button type="button" disabled={busyLifecycle} onClick={lifecycle('resume')} className={BTN_MAIN}>
        {busyLifecycle ? '…' : t`▶ resume`}
      </button>
    ) : running ? (
      <button
        type="button"
        disabled={busyLifecycle}
        onClick={lifecycle('pause')}
        data-tip={t`stops new runs from starting; the run in flight keeps going`}
        className={BTN}
      >
        {busyLifecycle ? '…' : t`❚❚ pause`}
      </button>
    ) : underReview ? (
      <MergePlanPR key={epic.taskId} taskId={epic.taskId} onMerged={onPlanMerged} />
    ) : (
      !complete && (
        <button
          type="button"
          disabled={planRunBusy || epic.status !== 'active'}
          aria-expanded={dialogOpen}
          data-tip={
            epic.status !== 'active'
              ? t`plan is not active`
              : t`hand the whole plan to one agent, headlessly, in an isolated worktree`
          }
          onClick={() => setDialogOpen((v) => !v)}
          className={BTN_MAIN}
        >
          {planRunBusy ? '…' : runFailed ? t`▶ retry` : t`▶ run`}
        </button>
      )
    );
    return (
      <header className="contents">
        {banner}
        <PlanBar epic={epic} resolvedSeqs={resolvedSeqs} spent={spent} onBack={onBack ?? (() => undefined)} action={action} />
        {dialogOpen && (
          <div className="border-b border-line bg-surface2 px-4 pb-3 desk:px-7">
            <PlanRunDialog
              initialAgent={run?.agent ?? ''}
              initialMode="autopilot"
              onCancel={() => setDialogOpen(false)}
              onRun={(agent, mode) => {
                setDialogOpen(false);
                onRunPlan(agent, mode);
              }}
            />
          </div>
        )}
      </header>
    );
  }

  return (
    // `contents`: the band sticks against the whole plan, not this element.
    <header className="contents">
      <DetailHeader flush banner={banner}>
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[11px] leading-[normal] text-ink-dim">
              {onShowList !== undefined && <CrumbBack onClick={onShowList}>{t`Plans`}</CrumbBack>}
              <span className={`text-ink ${onShowList === undefined ? '' : 'hidden split:inline'}`}>{t`Plan`}</span>
              {branch !== null && <span className="min-w-0 truncate">{branch}</span>}
              {epic.planState !== undefined && (
                <>
                  <span aria-hidden="true">·</span>
                  <PlanStateLine epic={epic} />
                </>
              )}
              {(epic.planRecord?.pending.length ?? 0) > 0 && (
                <>
                  <span aria-hidden="true">·</span>
                  <PlanRecordLine epic={epic} />
                </>
              )}
              {ago !== null && (
                <>
                  <span aria-hidden="true">·</span>
                  <span>{t`updated ${ago} ago`}</span>
                </>
              )}
              {card !== null && (
                <>
                  <span aria-hidden="true">·</span>
                  <span>{t`board card ${card}`}</span>
                </>
              )}
              {quality !== null && (
                <>
                  <span aria-hidden="true">·</span>
                  <span
                    data-testid="plan-quality-summary"
                    data-tip={t`the phases' quality levels, as their last runs resolved them`}
                  >
                    {quality}
                  </span>
                </>
              )}
              {/* The chip is taller than this line and must not push the title down. */}
              <span className="-my-[2px] ml-auto flex items-center gap-2">
                <TerminalBadge sessions={terminal} scope="plan" />
              </span>
        </div>

        <div className="mt-1.5 flex flex-wrap items-start gap-x-4 gap-y-3">
          <div className="min-w-0 flex-[1_1_280px]">
            {/* The title opens the plan's details, as a phase's name opens the phase. */}
            <h2 className="m-0 text-[22px] leading-[1.3] font-semibold tracking-[-0.015em] text-balance text-ink">
              <button
                type="button"
                onClick={() => onOpenPlan('plan')}
                data-tip={t`open plan details`}
                className="text-left transition-colors hover:text-ink-2"
              >
                {epic.title}
              </button>
            </h2>
            {/* Where the plan stands, said once: the crumbs and the bar repeat none of it. */}
            <p data-testid="plan-state-line" className="m-0 mt-1 flex flex-wrap items-center gap-x-2 text-[13px] leading-[1.5]">
              <StateGlyph state={line.glyph} size={11} />
              {line.lead !== '' && <b className={`font-semibold ${PLAN_LEAD_TONE[line.glyph]}`}>{line.lead}</b>}
              <span className="text-ink-dim">{line.rest}</span>
            </p>
            {!collapsed && goal !== null && <p className="mt-1.5 max-w-[72ch] text-[13px] leading-[1.55] text-ink-dim">{goal}</p>}
          </div>

          <div className="flex flex-wrap items-center gap-2 pt-0.5">
            {onMode !== undefined && <ModeSwitch mode={mode} onMode={onMode} />}
            {epic.status === 'archived' ? (
              <button type="button" disabled className={BTN}>
                {t`archived`}
              </button>
            ) : epic.status === 'paused' ? (
              <button type="button" disabled={busyLifecycle} onClick={lifecycle('resume')} className={BTN_MAIN}>
                {busyLifecycle ? '…' : t`Resume plan`}
              </button>
            ) : running ? (
              <button
                type="button"
                disabled={busyLifecycle}
                onClick={lifecycle('pause')}
                data-tip={t`stops new runs from starting; the run in flight keeps going`}
                className={BTN}
              >
                {busyLifecycle ? '…' : t`Pause plan`}
              </button>
            ) : underReview ? (
              <MergePlanPR key={epic.taskId} taskId={epic.taskId} onMerged={onPlanMerged} />
            ) : (
              !complete && (
                <button
                  type="button"
                  disabled={planRunBusy || epic.status !== 'active'}
                  aria-expanded={dialogOpen}
                  data-tip={
                    epic.status !== 'active'
                      ? t`plan is not active`
                      : t`hand the whole plan to one agent, headlessly, in an isolated worktree`
                  }
                  onClick={() => setDialogOpen((v) => !v)}
                  className={BTN_MAIN}
                >
                  {planRunBusy ? '…' : runFailed ? t`Retry plan` : t`Run plan`}
                </button>
              )
            )}
            {complete && (
              <button
                type="button"
                onClick={() => onOpenPlan('summary')}
                data-tip={t`what was shipped — per-phase executed work`}
                className={BTN}
              >
                <Trans>What was shipped</Trans>
              </button>
            )}
            <PlanMenu items={menu} />
          </div>
        </div>

        {dialogOpen && (
          <PlanRunDialog
            initialAgent={run?.agent ?? ''}
            initialMode="autopilot"
            onCancel={() => setDialogOpen(false)}
            onRun={(agent, mode) => {
              setDialogOpen(false);
              onRunPlan(agent, mode);
            }}
          />
        )}

        {segments.length > 0 && (
          <div className={collapsed ? 'mt-3 pb-3.5' : 'mt-3'}>
            <div className="flex gap-[3px]">
              {segments.map(({ phase, state }) => {
                const seq = String(phase.seq);
                const name = phase.name;
                const word = segmentWord(state);
                return (
                  <Link
                    key={phase.seq}
                    to={plansHref(slug, { plan: epic.externalId, detail: { kind: 'phase', seq: phase.seq, tab: 'overview' } }, search)}
                    aria-label={t`phase ${seq} · ${name} · ${word}`}
                    data-tip={t`${seq} · ${name} · ${word}`}
                    data-state={state}
                    // The bar is 6px; the link around it is a pointer's height.
                    className="-my-2.5 flex min-w-0 flex-1 items-center py-2.5"
                  >
                    <SegmentBar phase={phase} state={state} className="h-1.5" />
                  </Link>
                );
              })}
            </div>
            {!collapsed && (
              <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 font-mono text-[11px] leading-[normal] text-ink-dim">
                {legend.map((entry) => (
                  <span key={entry.state}>
                    <span aria-hidden="true" className={SEGMENT_TONE[entry.state].text}>
                      ■
                    </span>{' '}
                    {segmentLabel(entry.state, entry.count)}
                  </span>
                ))}
              </div>
            )}
          </div>
        )}
        {collapsed && segments.length === 0 && <div className="pb-3" />}

        {!collapsed && (
          <>
            <div className="mt-3.5 flex flex-wrap gap-x-6 gap-y-1 border-t border-line py-2.5 font-mono text-[11px] leading-[normal] text-ink-dim">
              {/* An unknown spend is not $0. No forecast: no dollar figure exists for one. */}
              {spent !== null && (
                <span className="whitespace-nowrap">
                  <Trans>
                    <span className="text-ink">{fmtSpent(spent)}</span> spent
                  </Trans>
                </span>
              )}
              <span>{t`${epic.rollup.done}/${epic.rollup.total} criteria`}</span>
              <span data-tip={t`what a phase run started now uses`}>
                {phaseRunModelLine(phaseRunModel)} · {phaseRunEffortLine(phaseRunEffort)} · {t`worktree per phase`}
              </span>
              {epic.hasSpec && epic.spec !== null && (
                <button
                  type="button"
                  onClick={() => onOpenPlan('spec')}
                  data-tip={t`spec coverage — criteria covered by at least one phase`}
                  className={`p-0 hover:underline ${specCovered < specTotal ? 'text-amber' : 'text-green'}`}
                >
                  <Trans>
                    spec {specCovered}/{specTotal}
                  </Trans>
                </button>
              )}
            </div>

          </>
        )}
            {/* How the last whole-plan run ended short is history once every phase
                is done (the plan landed by per-phase runs): only a live run shows then. */}
            {run != null && (run.runState === 'running' || (!collapsed && !complete)) && (
              <div className="pb-3">
                <PlanRunLive run={run} taskId={epic.taskId} phases={epic.phases} now={now} busy={planRunBusy} onCancel={onCancelPlanRun} />
              </div>
            )}
            {stagedCount > 0 && (
              <button
                type="button"
                onClick={() => onOpenPlan('revisions')}
                className="mb-3 block font-mono text-[11px] leading-[normal] text-ink-dim transition-colors hover:text-ink"
              >
                {plural(stagedCount, {
                  one: '# revision staged · review →',
                  few: '# revisions staged · review →',
                  many: '# revisions staged · review →',
                  other: '# revisions staged · review →',
                })}
              </button>
            )}
      </DetailHeader>
    </header>
  );
}

/** Where a plan kept in specs/ stands, and — for a local plan git does not
 * ignore — the button that sends it for review. The error shown is the one the
 * button just got, else the daemon's record of the last failed attempt. */
function PlanStateLine({ epic }: { epic: Epic }): JSX.Element | null {
  const { t } = useLingui();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const state = epic.planState;
  if (state === undefined) return null;
  const pr = epic.planPr ?? null;
  const prNumber = pr?.number ?? null;
  const prBranch = pr?.branch ?? '';
  const error = failed ?? (state === 'local' ? (pr?.error ?? null) : null);
  const canOpen = state === 'local' && epic.planIgnored !== true;

  const open = (): void => {
    setBusy(true);
    setFailed(null);
    openPlanPR(epic.taskId)
      .catch((e: unknown) => setFailed(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };

  const chipTone =
    state === 'merged' ? 'border-green/45 text-green' : state === 'pr-open' ? 'border-brand/50 text-brand' : 'border-line-strong text-ink-dim';
  const chip =
    state === 'merged' ? (
      <span data-tip={t`the default branch holds this plan`}>{t`in main`}</span>
    ) : state === 'pr-open' ? (
      pr?.url ? (
        <a href={pr.url} target="_blank" rel="noreferrer" className="hover:underline" data-tip={t`open the plan's PR`}>
          {prNumber !== null ? t`plan PR open · #${prNumber}` : t`plan PR open`}
        </a>
      ) : (
        <span data-tip={prBranch !== '' ? t`under review on ${prBranch}` : undefined}>{t`plan PR open`}</span>
      )
    ) : (
      <span
        data-tip={
          epic.planIgnored === true
            ? t`git ignores this plan's dir: it stays on this computer`
            : t`only on this computer — its phases run from here until you open its PR`
        }
      >
        {t`local`}
      </span>
    );

  return (
    <span className="inline-flex items-center gap-1.5">
      <span data-testid="plan-state" className={`rounded-[4px] border px-1.5 py-px ${chipTone}`}>
        {chip}
      </span>
      {canOpen && (
        <button
          type="button"
          disabled={busy}
          onClick={open}
          data-tip={t`push the plan to its own branch and open its PR into the default branch`}
          className="rounded-[4px] border border-line-strong px-1.5 py-px text-ink-2 transition-colors hover:border-brand hover:text-brand disabled:cursor-not-allowed disabled:opacity-50"
        >
          {busy ? '…' : error !== null ? t`Retry plan PR` : t`Open plan PR`}
        </button>
      )}
      {error !== null && <span className="text-red">{t`plan PR failed: ${error}`}</span>}
    </span>
  );
}

/** A merged plan's edits waiting for their record PR: the count (a link to
 * the PR once it is open) and the button that sends them now. A send's answer
 * stands in for the epic's record until the epic itself is fetched again; the
 * error shown is the one the button just got, else the daemon's record of the
 * last failed send. */
function PlanRecordLine({ epic }: { epic: Epic }): JSX.Element | null {
  const { t } = useLingui();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<string | null>(null);
  const [sent, setSent] = useState<{ from: PlanRecord | null | undefined; record: PlanRecord } | null>(null);
  const record = sent !== null && sent.from === epic.planRecord ? sent.record : (epic.planRecord ?? null);
  const count = record?.pending.length ?? 0;
  if (record === null || count === 0) return null;
  const error = failed ?? record.error;

  const send = (): void => {
    const from = epic.planRecord;
    setBusy(true);
    setFailed(null);
    flushPlanRecord(epic.taskId)
      .then((r) => setSent({ from, record: r }))
      .catch((e: unknown) => setFailed(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };

  const label = plural(count, {
    one: 'Plan edits: # awaiting merge',
    few: 'Plan edits: # awaiting merge',
    many: 'Plan edits: # awaiting merge',
    other: 'Plan edits: # awaiting merge',
  });
  return (
    <span className="inline-flex items-center gap-1.5">
      <span data-testid="plan-record" className="rounded-[4px] border border-amber/50 px-1.5 py-px text-amber">
        {record.url ? (
          <a
            href={record.url}
            target="_blank"
            rel="noreferrer"
            className="hover:underline"
            data-tip={record.number !== null ? t`the record PR #${record.number} carries them into the default branch` : t`the record PR carries them into the default branch`}
          >
            {label}
          </a>
        ) : (
          <span data-tip={t`the daemon changed these files of the plan after it reached the default branch; they go out on the record branch`}>
            {label}
          </span>
        )}
      </span>
      <button
        type="button"
        disabled={busy}
        onClick={send}
        data-tip={t`commit the pending edits to the record branch, push it and open its PR`}
        className="rounded-[4px] border border-line-strong px-1.5 py-px text-ink-2 transition-colors hover:border-brand hover:text-brand disabled:cursor-not-allowed disabled:opacity-50"
      >
        {busy ? '…' : t`Send edits`}
      </button>
      {error !== null && <span className="text-red">{t`plan edits not sent: ${error}`}</span>}
    </span>
  );
}

/** The plan page's «Phases | Files» switch: two segments, the active one from
 * the URL (the page's mode). */
function ModeSwitch({ mode, onMode }: { mode: PlanPageMode; onMode: (mode: PlanPageMode) => void }): JSX.Element {
  const { t } = useLingui();
  const segments: { id: PlanPageMode; label: string; tip: string }[] = [
    { id: 'phases', label: t`Phases`, tip: t`the plan's phases and their runs` },
    { id: 'files', label: t`Files`, tip: t`every file of the plan, opened side by side` },
  ];
  return (
    <div role="tablist" aria-label={t`plan view`} className="inline-flex h-8 overflow-hidden rounded-lg border border-line-strong">
      {segments.map((s) => (
        <button
          key={s.id}
          type="button"
          role="tab"
          aria-selected={mode === s.id}
          data-tip={s.tip}
          onClick={() => onMode(s.id)}
          className={`px-3 text-[13px] leading-none font-medium transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand ${
            mode === s.id ? 'bg-surface2 text-ink' : 'bg-surface text-ink-dim hover:text-ink'
          }`}
        >
          {s.label}
        </button>
      ))}
    </div>
  );
}
