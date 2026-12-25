// The Overview side column's «Запуски» and «Залежності» cards (mockup
// artboard "Огляд"): the phase's runs as bars on one time axis, and the
// phases before and after it.

import { useLingui } from '@lingui/react/macro';
import { type ReactNode, useMemo } from 'react';
import type { Epic, EpicPhase, Session } from '../../api/types';
import { TruncatedText } from '../../components/TruncatedText';
import { fmtCost } from '../../lib/format';
import { compactSpan } from '../../lib/sessionsView';
import type { PhaseTab } from './PhasePanel';
import { phaseRuns } from './phaseLedgerModel';
import { runLabel } from './runLabel';
import { timeline, type RunTimelineTone } from './runsTimelineModel';
import { FactRow, PhaseSection, SECTION_LINK } from './PhaseSection';
import { computeResolvedSeqs } from './planModel';

const BAR_TONE: Record<RunTimelineTone, string> = {
  first: 'bg-ink-dim',
  done: 'bg-ink-dim',
  continued: 'bg-ink-dim',
  failed: 'bg-red',
  running: 'bg-green',
};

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
  const count = String(runs.length);

  return (
    <PhaseSection
      title={t`Runs`}
      right={
        <button type="button" onClick={() => onTab('runs')} className={SECTION_LINK}>
          {t({ message: `all ${count} →`, context: 'the link to all runs' })}
        </button>
      }
    >
      <ol className="flex flex-col gap-2.5">
        {segs.map((seg, i) => {
          const run = runs[i];
          if (run === undefined) return null;
          const end = run.endedAt === null ? now : Date.parse(run.endedAt);
          const meta = [
            compactSpan(end - Date.parse(run.startedAt)),
            ...(run.costUsd == null ? [] : [fmtCost(run.costUsd)]),
            ...(run.outcome === 'fail' ? [t`failed`] : run.outcome === 'abandoned' ? [t`abandoned`] : []),
          ].join(' · ');
          return (
            <li key={seg.sessionUuid} data-run-tone={seg.tone} className="flex flex-col gap-1">
              <div className="flex min-w-0 items-baseline justify-between gap-2 text-[12px] leading-4">
                <TruncatedText text={`${String(i + 1)} · ${runLabel(run, i18n)}`} className="text-ink-2" />
                <span className="shrink-0 text-ink-dim">{meta}</span>
              </div>
              <span aria-hidden="true" className="relative block h-1 w-full overflow-hidden rounded-[2px] bg-line">
                <span
                  className={`absolute inset-y-0 min-w-[4px] rounded-[2px] ${BAR_TONE[seg.tone]}`}
                  style={{ left: `${String(seg.leftPct)}%`, width: `${String(seg.widthPct)}%` }}
                />
              </span>
            </li>
          );
        })}
      </ol>
    </PhaseSection>
  );
}

export function DependenciesCard({ epic, phase }: { epic: Epic; phase: EpicPhase }): JSX.Element | null {
  const { t } = useLingui();
  const resolvedSeqs = useMemo(() => computeResolvedSeqs(epic.phases), [epic.phases]);
  const waiting = epic.phases.filter((p) => p.dependsOn.includes(phase.seq));
  if (phase.dependsOn.length === 0 && waiting.length === 0) return null;
  const list = (seqs: readonly number[]): ReactNode =>
    seqs.map((seq, i) => {
      const done = resolvedSeqs.has(seq);
      return (
        <span key={seq} data-dep-state={done ? 'done' : 'open'}>
          {i > 0 && ' · '}
          <span className="whitespace-nowrap">
            #{seq}
            {done && ' ✓'}
          </span>
        </span>
      );
    });
  return (
    <PhaseSection title={t`Dependencies`}>
      {phase.dependsOn.length > 0 && <FactRow name={t`After`}>{list(phase.dependsOn)}</FactRow>}
      {waiting.length > 0 && <FactRow name={t`Waiting for this one`}>{list(waiting.map((p) => p.seq))}</FactRow>}
    </PhaseSection>
  );
}
