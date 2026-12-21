// The Overview side column's «Запуски» and «Залежності» cards (mockup
// artboard "Огляд"): the phase's runs as bars on one time axis, and the
// dependency chain as chips with a line on what this phase unblocks.

import { useLingui } from '@lingui/react/macro';
import { useMemo } from 'react';
import type { Epic, EpicPhase, Session } from '../../api/types';
import { TruncatedText } from '../../components/TruncatedText';
import { fmtCost, fmtTime } from '../../lib/format';
import type { PhaseTab } from './PhasePanel';
import { runSpan } from './PhaseLedger';
import { phaseRuns } from './phaseLedgerModel';
import { runLabel } from './runLabel';
import { timeline, type RunTimelineTone } from './runsTimelineModel';
import { PhaseSection } from './PhaseSection';
import { computeResolvedSeqs } from './planModel';

const BAR_TONE: Record<RunTimelineTone, string> = {
  first: 'bg-blue',
  done: 'bg-green',
  continued: 'bg-ink-faint',
  failed: 'bg-red',
  running: 'bg-green',
};

function isToday(ms: number, now: number): boolean {
  return new Date(ms).toDateString() === new Date(now).toDateString();
}

export function RunsCard({
  sessions,
  phase,
  now,
  onTab,
}: {
  sessions: readonly Session[] | null;
  phase: EpicPhase;
  now: number;
  onTab: (tab: PhaseTab) => void;
}): JSX.Element | null {
  const { t, i18n } = useLingui();
  const runs = phaseRuns(sessions, phase.id);
  if (runs.length === 0) return null;

  const segs = timeline(runs, now);
  const from = Math.min(...runs.map((r) => Date.parse(r.startedAt)));
  const to = Math.max(...runs.map((r) => (r.endedAt === null ? now : Date.parse(r.endedAt))));
  const width = Math.max(1, to - from);
  const live = runs.some((r) => r.endedAt === null);
  const startLabel = isToday(from, now) ? t`today, ${fmtTime(from)}` : fmtTime(from);
  const range = `${startLabel} → ${live ? t`now` : fmtTime(to)}`;

  const status = (r: Session): string | null => {
    if (r.endedAt === null) return t`running`;
    if (r.outcome === 'success') return '✓';
    if (r.outcome === 'fail') return '✗';
    return r.outcome === 'abandoned' ? t`abandoned` : null;
  };

  return (
    <PhaseSection
      title={t`Runs`}
      right={<span className="font-mono text-[12px] text-ink-dim">{range}</span>}
    >
      <ol className="flex flex-col gap-3">
        {segs.map((seg, i) => {
          const run = runs[i];
          if (run === undefined) return null;
          const st = status(run);
          const meta = [runSpan(run, now), ...(run.costUsd == null ? [] : [fmtCost(run.costUsd)]), ...(st === null ? [] : [st])].join(' · ');
          return (
            <li key={seg.sessionUuid} data-run-tone={seg.tone} className="flex flex-col gap-1.5">
              <div className="flex min-w-0 items-baseline justify-between gap-3 font-mono text-[13px]">
                <span className="flex min-w-0 items-baseline gap-1.5 text-ink">
                  <span className="shrink-0 font-semibold">#{i + 1}</span>
                  <TruncatedText text={runLabel(run, i18n)} className="text-ink-2" />
                </span>
                <span className="shrink-0 text-[12px] text-ink-dim">{meta}</span>
              </div>
              <span aria-hidden="true" className="relative block h-[8px] w-full overflow-hidden rounded-full bg-surface2">
                <span
                  className={`absolute inset-y-0 min-w-[4px] rounded-full ${BAR_TONE[seg.tone]}`}
                  style={{ left: `${String(seg.leftPct)}%`, width: `${String(seg.widthPct)}%` }}
                />
              </span>
            </li>
          );
        })}
      </ol>
      <div aria-hidden="true" className="flex justify-between font-mono text-[11.5px] text-ink-faint">
        <span>{fmtTime(from)}</span>
        <span>{fmtTime(from + width / 2)}</span>
        <span>{fmtTime(to)}</span>
      </div>
      <button
        type="button"
        onClick={() => onTab('runs')}
        className="self-start font-mono text-[11px] text-ink-faint transition-colors hover:text-brand"
      >
        {t`see all runs →`}
      </button>
    </PhaseSection>
  );
}

const CHIP = 'inline-flex items-center rounded-lg border px-3 py-1 font-mono text-[13px]';

export function DependenciesCard({ epic, phase }: { epic: Epic; phase: EpicPhase }): JSX.Element | null {
  const { t } = useLingui();
  const resolvedSeqs = useMemo(() => computeResolvedSeqs(epic.phases), [epic.phases]);
  const at = epic.phases.findIndex((p) => p.seq === phase.seq);
  const next = at >= 0 ? epic.phases[at + 1] : undefined;
  if (phase.dependsOn.length === 0 && next === undefined) return null;
  const nextResolved = next !== undefined && resolvedSeqs.has(next.seq);
  const unblocks = next !== undefined && !nextResolved && next.dependsOn.includes(phase.seq);
  const thisSeq = phase.seq;
  return (
    <PhaseSection title={t`Dependencies`}>
      <div className="flex flex-wrap items-center gap-2">
        {phase.dependsOn.map((seq) => {
          const done = resolvedSeqs.has(seq);
          return (
            <span key={seq} className="inline-flex items-center gap-2">
              <span
                data-dep-state={done ? 'done' : 'open'}
                className={`${CHIP} ${done ? 'border-green/50 text-green' : 'border-line-strong text-ink-dim'}`}
              >
                #{seq} {done ? '✓' : '·'}
              </span>
              <span aria-hidden="true" className="text-ink-faint">→</span>
            </span>
          );
        })}
        <span data-dep-state="this" className={`${CHIP} border-brand font-semibold text-ink`}>
          {t`#${thisSeq} this phase`}
        </span>
        {next !== undefined && (
          <>
            <span aria-hidden="true" className="text-ink-faint">→</span>
            <span
              data-dep-state={nextResolved ? 'done' : 'waits'}
              className={`${CHIP} ${nextResolved ? 'border-green/50 text-green' : 'border-line-strong text-ink-dim'}`}
            >
              {nextResolved ? `#${String(next.seq)} ✓` : t`#${next.seq} waits`}
            </span>
          </>
        )}
      </div>
      {unblocks && next !== undefined && (
        <p className="text-[13.5px] leading-[1.5] text-ink-dim">
          {t`Phase ${next.seq} starts as soon as this one lands.`}
        </p>
      )}
    </PhaseSection>
  );
}
