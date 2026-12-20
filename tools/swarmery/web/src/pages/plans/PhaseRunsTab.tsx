// The Runs tab's own body (plan phase 4, SC-5, mockup artboard "Запуски"):
// each run as a bar on a timeline, and under it a table — model, duration,
// cost, tokens, criteria before → after, outcome — one row per run the daemon
// grouped under this phase (`phaseRuns`). The phase's review ledger —
// ReviewStateLedger / ReviewFindings / ImplicitDecisions — is phase-level data
// (no run-level link exists in the doc model, and this plan does not add one),
// so it renders under the run it most plausibly belongs to: the phase's own
// current run session (`phase.runSessionUuid`), falling back to the most
// recent run when that session was pruned or the phase never stamped one.

//
// Design round (plan 001 phase 12, mockup tab-runs.png): the timeline is its
// own card «Хронологія запусків» — one labelled track per run, a totals note
// and five time ticks; the table sits in a bordered card with a colour square
// and the run's role per row; and while a run is live a third card shows its
// tool-call activity, its last message and the files it changed so far.

import { Fragment, useCallback, useEffect, useState } from 'react';
import { Trans, useLingui } from '@lingui/react/macro';
import { Link, useNavigate } from 'react-router-dom';
import { fetchSession } from '../../api';
import { fetchPhaseFiles } from '../../api/phasereport';
import type { EpicPhase, Event, PhaseFile, ProviderTerms, Session, Turn, WSMessage } from '../../api/types';
import { fmtCost, fmtTime, fmtTokens } from '../../lib/format';
import { compactSpan } from '../../lib/sessionsView';
import { useLiveUpdates } from '../../lib/ws';
import { useSessionHref } from '../../lib/sessionHref';
import { modelShortName } from '../../lib/sessionModelChip';
import { ImplicitDecisions } from './ImplicitDecisions';
import { OrphanBranches } from './OrphanBranches';
import { phaseRuns } from './phaseLedgerModel';
import { isUnresolvedOutcome, RunCompletedChip, RunOutcomeChip } from './phaseChips';
import { runSpan } from './PhaseLedger';
import { fmtSpent } from './planModel';
import { ReviewFindings } from './ReviewFindings';
import { ReviewStateLedger } from './ReviewStateLedger';
import { activityBuckets, timeTicks } from './runActivity';
import { runRole } from './overviewModel';
import { PhaseSection } from './PhaseSection';
import { timeline, type RunTimelineSegment, type RunTimelineTone } from './runsTimelineModel';

const TONE_CLS: Record<RunTimelineTone, string> = {
  first: 'bg-blue',
  done: 'bg-green',
  continued: 'bg-ink-dim',
  failed: 'bg-red',
  running: 'bg-green',
};

/** The bar's label text colour: dark on the light fills, as the mockup. */
const TONE_TEXT: Record<RunTimelineTone, string> = {
  first: 'text-bg',
  done: 'text-bg',
  continued: 'text-bg',
  failed: 'text-bg',
  running: 'text-bg',
};

function runMs(run: Pick<Session, 'startedAt' | 'endedAt'>, now: number): number {
  const end = run.endedAt === null ? now : new Date(run.endedAt).getTime();
  return Math.max(0, end - new Date(run.startedAt).getTime());
}

/** «Хронологія запусків»: one 22px track per run, the bar placed on the
 *  shared axis (runsTimelineModel.timeline, the same positions the Overview's
 *  runs card draws), the run's length inside it, five ticks under the tracks. */
function TimelineCard({
  runs,
  segs,
  labels,
  now,
}: {
  runs: readonly Session[];
  segs: readonly RunTimelineSegment[];
  labels: readonly string[];
  now: number;
}): JSX.Element {
  const { t } = useLingui();
  const starts = runs.map((r) => new Date(r.startedAt).getTime());
  const ends = runs.map((r) => (r.endedAt === null ? now : new Date(r.endedAt).getTime()));
  const spanStart = Math.min(...starts);
  const spanEnd = Math.max(now, ...ends);
  const totalMs = runs.reduce((sum, r) => sum + runMs(r, now), 0);
  const priced = runs.flatMap((r) => (r.costUsd == null ? [] : [r.costUsd]));
  const cost = priced.length === 0 ? null : priced.reduce((a, b) => a + b, 0);
  const tokens = runs.reduce((sum, r) => sum + (r.tokens ?? 0), 0);
  const totals = t`${compactSpan(totalMs)} · ${fmtCost(cost)} · ${fmtTokens(tokens)} tokens`;

  return (
    <PhaseSection
      title={t`Run timeline`}
      right={
        <span data-testid="runs-totals" className="font-mono text-[12px] text-ink-dim">
          {totals}
        </span>
      }
    >
      <div className="grid grid-cols-[160px_1fr] items-center gap-x-4 gap-y-3.5">
        {runs.map((r, i) => {
          const seg = segs[i];
          const label = labels[i] ?? '';
          const live = r.endedAt === null;
          return (
            <Fragment key={r.sessionUuid}>
              <span data-testid="timeline-row" data-label={label} className="font-mono text-[12.5px] text-ink">
                {label}
              </span>
              <div className="relative h-[22px] rounded bg-surface2">
                {seg !== undefined && (
                  <span
                    title={seg.label}
                    className={`absolute top-0 flex h-full items-center overflow-hidden rounded px-2 font-mono text-[11px] font-semibold whitespace-nowrap ${TONE_CLS[seg.tone]} ${TONE_TEXT[seg.tone]}`}
                    style={{ left: `${String(seg.leftPct)}%`, width: `${String(seg.widthPct)}%` }}
                  >
                    {live ? t`${compactSpan(runMs(r, now))} · running` : compactSpan(runMs(r, now))}
                  </span>
                )}
              </div>
            </Fragment>
          );
        })}
        <span />
        <div className="flex justify-between font-mono text-[11px] text-ink-faint">
          {timeTicks(spanStart, spanEnd, 5).map((at, i) => (
            <span key={i} data-testid="timeline-tick">
              {fmtTime(at)}
            </span>
          ))}
        </div>
      </div>
    </PhaseSection>
  );
}

const SQUARE_CLS: Record<RunTimelineTone, string> = {
  first: 'bg-blue',
  done: 'bg-green',
  continued: 'bg-ink-dim',
  failed: 'bg-red',
  running: 'bg-green',
};

/** A row's result when the phase's own outcome chip does not speak for it. */
function RunResult({ tone, testFirst }: { tone: RunTimelineTone; testFirst: boolean }): JSX.Element {
  const { t } = useLingui();
  switch (tone) {
    case 'first':
      return <span className="text-green">{testFirst ? t`✓ tests red` : t`✓ done`}</span>;
    case 'done':
      return <span className="text-green">{t`✓ done`}</span>;
    case 'continued':
      return <span className="text-ink-2">{t`continued`}</span>;
    case 'failed':
      return <span className="text-red">{t`✗ stopped`}</span>;
    case 'running':
      return <span className="text-green">{t`● running`}</span>;
  }
}

/** «Запуск #N зараз»: the live run's tool calls per 2 minutes, its last
 *  assistant message, and the files the phase changed so far (live numstat).
 *  Refreshed by the session's own WS events — no timer of its own. */
function LiveRunCard({
  taskId,
  phaseId,
  run,
  index,
  now,
}: {
  taskId: number;
  phaseId: number;
  run: Session;
  index: number;
  now: number;
}): JSX.Element {
  const { t } = useLingui();
  const sessionHref = useSessionHref();
  const [events, setEvents] = useState<Pick<Event, 'ts' | 'type'>[]>([]);
  const [lastText, setLastText] = useState<string | null>(null);
  const [files, setFiles] = useState<PhaseFile[] | null>(null);

  const loadFiles = useCallback(() => {
    fetchPhaseFiles(taskId, phaseId)
      .then((res) => setFiles(Array.isArray(res?.files) ? res.files : null))
      .catch(() => setFiles(null));
  }, [taskId, phaseId]);

  useEffect(() => {
    let cancelled = false;
    fetchSession(run.sessionUuid)
      .then((detail) => {
        if (cancelled) return;
        // A session the daemon has not indexed yet answers as pending, with
        // no events or turns: the card then shows an empty histogram.
        const events: Event[] = 'events' in detail ? detail.events : [];
        const turns: Turn[] = 'turns' in detail ? detail.turns : [];
        setEvents(events);
        const said = turns.filter((x) => x.role === 'assistant' && (x.text ?? '').trim() !== '');
        setLastText(said.at(-1)?.text?.trim() ?? null);
      })
      .catch(() => {
        if (!cancelled) setEvents([]);
      });
    loadFiles();
    return () => {
      cancelled = true;
    };
  }, [run.sessionUuid, loadFiles]);

  useLiveUpdates(
    (msg: WSMessage) => {
      if (msg.type !== 'event_appended' || msg.payload.sessionId !== run.id) return;
      const ev = msg.payload.event;
      setEvents((prev) => [...prev, ev]);
      if (ev.type === 'file_change') loadFiles();
    },
    loadFiles,
  );

  const buckets = activityBuckets(events, run.startedAt, now);
  const peak = Math.max(1, ...buckets);
  const n = index + 1;

  return (
    <div data-testid="live-run-card">
      <PhaseSection
        title={t`Run #${n} now`}
        right={
          <Link to={sessionHref(run.sessionUuid)} className="font-mono text-[12px] text-brand hover:underline">
            {t`open the run live →`}
          </Link>
        }
      >
        <div className="flex flex-wrap gap-6">
          <div className="flex min-w-0 flex-[1_1_420px] flex-col gap-2">
            <span className="font-mono text-[12px] text-ink-dim">{t`activity · tool calls per 2 min`}</span>
            <div className="flex h-[72px] items-end gap-1">
              {buckets.map((count, i) => (
                <span
                  key={i}
                  data-testid="activity-bar"
                  title={String(count)}
                  className={`flex-1 rounded-sm ${i === buckets.length - 1 ? 'bg-green' : 'bg-green/45'}`}
                  style={{ height: `${String(Math.max(4, Math.round((count / peak) * 100)))}%` }}
                />
              ))}
            </div>
            <div className="flex justify-between font-mono text-[11px] text-ink-faint">
              <span>{fmtTime(run.startedAt)}</span>
              <span>{t`now`}</span>
            </div>
            {lastText !== null && (
              <p className="mt-1 text-[13.5px] text-ink-2 italic">“{lastText.length > 240 ? `${lastText.slice(0, 240)}…` : lastText}”</p>
            )}
          </div>
          <div className="flex min-w-0 flex-[1_1_340px] flex-col gap-2">
            <span className="font-mono text-[12px] text-ink-dim">
              {t`changed files · ${files === null ? '—' : String(files.length)}`}
            </span>
            {files !== null && files.length > 0 && (
              <ul className="flex flex-col gap-1.5">
                {files.map((f) => (
                  <li key={f.path} className="flex justify-between gap-3 font-mono text-[12px]">
                    <span className="truncate text-ink" title={f.path}>
                      {f.path}
                    </span>
                    <span className="shrink-0">
                      <span className="text-green">+{f.added}</span> <span className="text-red">-{f.removed}</span>
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      </PhaseSection>
    </div>
  );
}

/** The run the phase's review ledger belongs to: its stamped current run when
 *  that session is still among the loaded runs, else the most recent one. */
function ledgerOwner(runs: readonly Session[], runSessionUuid: string | null): string | null {
  if (runSessionUuid !== null && runs.some((r) => r.sessionUuid === runSessionUuid)) return runSessionUuid;
  return runs.at(-1)?.sessionUuid ?? null;
}

function hasReviewLedger(phase: EpicPhase): boolean {
  return (
    (phase.reviewBlocks?.length ?? 0) > 0 ||
    phase.legacyReview === true ||
    (phase.reviewHold ?? '') !== '' ||
    phase.reviewDecision != null ||
    (phase.declaredDecisions?.length ?? 0) > 0 ||
    (phase.undeclaredDecisions?.length ?? 0) > 0 ||
    phase.runBranch !== ''
  );
}

function OutcomeCell({ owner, phase, onOpen }: { owner: boolean; phase: EpicPhase; onOpen: () => void }): JSX.Element {
  if (!owner) return <span className="font-mono text-[10.5px] text-ink-faint">—</span>;
  if (isUnresolvedOutcome(phase.runOutcome)) {
    return <RunOutcomeChip phase={phase} outcome={phase.runOutcome} onOpen={onOpen} />;
  }
  if (phase.runOutcome === 'completed') return <RunCompletedChip phase={phase} />;
  return <span className="font-mono text-[10.5px] text-ink-faint">—</span>;
}

export interface PhaseRunsTabProps {
  taskId: number;
  phase: EpicPhase;
  sessions: readonly Session[] | null;
  now: number;
  terms: ProviderTerms | null;
  onDocChanged: () => void;
}

export function PhaseRunsTab({ taskId, phase, sessions, now, terms, onDocChanged }: PhaseRunsTabProps): JSX.Element {
  const { t } = useLingui();
  const sessionHref = useSessionHref();
  const navigate = useNavigate();
  const runs = phaseRuns(sessions, phase.id);

  if (runs.length === 0) {
    return (
      <div className="space-y-4">
        <p className="font-mono text-[11.5px] text-ink-faint">{t`this phase has not run yet`}</p>
        <OrphanBranches taskId={taskId} phaseId={phase.id} />
      </div>
    );
  }

  const segs = timeline(runs, now);
  const labels = runs.map((_, i) => runRole(i, phase));
  const owner = ledgerOwner(runs, phase.runSessionUuid);
  const showLedger = hasReviewLedger(phase);
  const liveAt = runs.findIndex((r) => r.endedAt === null);
  const live = liveAt >= 0 ? runs[liveAt] : undefined;
  const testFirst = phase.tddMode === 'on' && (phase.testWriter?.commit ?? '') !== '';

  return (
    <div id="phase-runs" className="space-y-5">
      <TimelineCard runs={runs} segs={segs} labels={labels} now={now} />
      <div className="overflow-hidden rounded-xl border border-line bg-surface">
      <table className="w-full border-collapse text-left text-[13.5px]">
        <thead>
          <tr className="border-b border-line font-mono text-[10.5px] tracking-[0.12em] text-ink-dim uppercase">
            <th className="px-4 py-3 font-normal">
              <Trans>run</Trans>
            </th>
            <th className="px-4 py-3 font-normal">
              <Trans>model</Trans>
            </th>
            <th className="px-4 py-3 font-normal">
              <Trans>duration</Trans>
            </th>
            <th className="px-4 py-3 font-normal">
              <Trans>cost</Trans>
            </th>
            <th className="px-4 py-3 font-normal">
              <Trans>tokens</Trans>
            </th>
            <th className="px-4 py-3 font-normal">
              <Trans>criteria</Trans>
            </th>
            <th className="px-4 py-3 font-normal">
              <Trans>outcome</Trans>
            </th>
          </tr>
        </thead>
        <tbody>
          {runs.map((r, i) => {
            const isOwner = r.sessionUuid === owner;
            const tone = segs[i]?.tone ?? 'continued';
            return (
              <Fragment key={r.sessionUuid}>
                <tr data-testid="run-row" className="border-t border-line">
                  <td className="px-4 py-3">
                    <Link
                      to={sessionHref(r.sessionUuid)}
                      title={r.title ?? r.sessionUuid}
                      className="inline-flex items-center gap-2.5 font-mono text-[12.5px] text-ink hover:text-brand hover:underline"
                    >
                      <span data-run-square="" aria-hidden="true" className={`size-2 rounded-[2px] ${SQUARE_CLS[tone]}`} />
                      {labels[i]}
                    </Link>
                  </td>
                  <td className="px-4 py-3 text-ink-2">
                    {r.model !== null ? modelShortName(r.model) : '—'}
                  </td>
                  <td className="px-4 py-3 text-ink-2">{runSpan(r, now)}</td>
                  <td className="px-4 py-3 text-ink-2">
                    {r.costUsd != null ? fmtSpent(r.costUsd) : '—'}
                  </td>
                  <td className="px-4 py-3 text-ink-2">
                    {r.tokens != null ? fmtTokens(r.tokens) : '—'}
                  </td>
                  <td className="px-4 py-3 text-ink-2">
                    {isOwner
                      ? `${phase.runCheckboxesBefore !== null ? `${String(phase.runCheckboxesBefore)} → ` : ''}${String(phase.checkboxesDone)}/${String(phase.checkboxesTotal)}`
                      : '—'}
                  </td>
                  <td className="px-4 py-3">
                    {isOwner && isUnresolvedOutcome(phase.runOutcome) ? (
                      <OutcomeCell owner={isOwner} phase={phase} onOpen={() => navigate(sessionHref(r.sessionUuid))} />
                    ) : (
                      <RunResult tone={tone} testFirst={testFirst && i === 0} />
                    )}
                  </td>
                </tr>
                {isOwner && showLedger && (
                  <tr>
                    <td colSpan={7} className="px-4 pb-4">
                      <div data-testid={`run-ledger-${r.sessionUuid}`} className="space-y-3 pt-1 pl-1">
                        {terms !== null && (
                          <ReviewStateLedger
                            taskId={taskId}
                            phaseId={phase.id}
                            runBranch={phase.runBranch}
                            landing={phase.landing ?? null}
                            terms={terms}
                            checkboxesDone={phase.checkboxesDone}
                            checkboxesTotal={phase.checkboxesTotal}
                            manualOpen={phase.manualOpen}
                            guard={null}
                            onRefreshed={onDocChanged}
                          />
                        )}
                        <ReviewFindings
                          blocks={phase.reviewBlocks ?? []}
                          legacy={phase.legacyReview === true}
                          hold={phase.reviewHold ?? ''}
                          decision={phase.reviewDecision ?? null}
                          onAnswered={onDocChanged}
                        />
                        <ImplicitDecisions
                          declared={phase.declaredDecisions ?? []}
                          undeclared={phase.undeclaredDecisions ?? []}
                        />
                      </div>
                    </td>
                  </tr>
                )}
              </Fragment>
            );
          })}
        </tbody>
      </table>
      </div>
      {live !== undefined && <LiveRunCard taskId={taskId} phaseId={phase.id} run={live} index={liveAt} now={now} />}
      <OrphanBranches taskId={taskId} phaseId={phase.id} />
    </div>
  );
}
