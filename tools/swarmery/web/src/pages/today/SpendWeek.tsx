// "Spend · 7 days" (handoff §3): seven bars ending today, today in the accent,
// each under its own day's sum, and the week's total at the head. The series is the overview stats' trailing one, so
// it needs no endpoint of its own. The design's "forecast $210" is left out: there
// is no dollar forecast to read (plan D-5).

import { useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { fetchStatsOverview } from '../../api';
import type { StatsSeriesPoint } from '../../api/types';
import { fmtCost, fmtDateTime, isoDay } from '../../lib/format';
import { SectionHead } from './panel';

const DAYS = 7;
/** The tallest bar; the rest of the chart's 60px is the day's sum above it. */
const BAR_PX = 42;

const dayCost = (p: StatsSeriesPoint): number => p.cost_usd ?? 0;

/** The week reads in whole dollars; a day keeps its cents. */
const wholeDollars = (n: number | null | undefined): string => (n == null ? '—' : `$${String(Math.round(n))}`);

export function SpendWeek({ slug }: { slug: string | null }): JSX.Element {
  const { t } = useLingui();
  const [series, setSeries] = useState<StatsSeriesPoint[] | null>(null);

  useEffect(() => {
    let live = true;
    fetchStatsOverview(isoDay(), slug ?? undefined)
      .then((s) => {
        if (live) setSeries(s.series.slice(-DAYS));
      })
      .catch(() => {
        if (live) setSeries(null);
      });
    return () => {
      live = false;
    };
  }, [slug]);

  const days = series ?? [];
  const total = series === null ? null : days.reduce((sum, p) => sum + dayCost(p), 0);
  const top = Math.max(...days.map(dayCost), 0);
  return (
    <section data-testid="spend-week" className="mt-7 min-w-0">
      <SectionHead label={t`Spend · 7 days`}>
        <span className="font-mono text-[11px] leading-[normal] text-ink-dim">{wholeDollars(total)}</span>
      </SectionHead>
      {days.length > 0 && (
        <>
          <div className="mt-2 flex h-[60px] items-end gap-1">
            {days.map((p, i) => (
              <div key={p.day} data-tip={fmtCost(p.cost_usd)} className="flex min-w-0 flex-1 flex-col items-center">
                <span className="font-mono text-[11px] leading-[normal] whitespace-nowrap text-ink-dim">
                  {wholeDollars(p.cost_usd)}
                </span>
                <span
                  aria-hidden="true"
                  style={{ height: `${String(top > 0 ? Math.round((dayCost(p) / top) * BAR_PX) : 0)}px` }}
                  className={`mt-0.5 min-h-px w-full rounded-t-[2px] ${i === days.length - 1 ? 'bg-amber' : 'bg-line-strong'}`}
                />
              </div>
            ))}
          </div>
          <div className="mt-1 flex gap-1 text-center font-mono text-[11px] leading-[normal] text-ink-faint">
            {days.map((p, i) => (
              <span key={p.day} className="min-w-0 flex-1">
                {i === days.length - 1 ? t`today` : fmtDateTime(`${p.day}T12:00:00`, { weekday: 'short' })}
              </span>
            ))}
          </div>
        </>
      )}
    </section>
  );
}
