// Health → Resources (phase-3-resources-page): one screen for "is the machine
// starving, and is it us or someone else" — a host strip of four split
// meters, the Swarmery breakdown, the shared pool, the top outside processes
// (with a Spotlight hint) and a last-hour trend. All arithmetic lives in
// resourcesModel.ts; this file only renders it.
//
// Polled every POLL_MS while the tab is open, same shape as ResourcePoolPanel.

import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { type SystemResources, fetchSystemResources } from '../../api/systemResources';
import { ErrorBox, Loading } from '../../components/ui';
import { Sparkline } from '../../components/Sparkline';
import { PoolUsage, fmtMb } from '../settings/PoolUsage';
import {
  type MeterSplit,
  type MeterTone,
  type SwarmeryRow,
  fmtPct1,
  hasSpotlightHint,
  historySeries,
  resourcesLoaded,
  swarmeryRows,
  swarmeryTotals,
  topOther,
} from './resourcesModel';

export const POLL_MS = 10_000;

const TONE_BAR: Record<MeterTone, string> = {
  ok: 'bg-ink-faint',
  amber: 'bg-amber',
  red: 'bg-red',
};

/** One host-strip meter: a fill bar split Swarmery / other / free, with a text label. */
function Meter({
  label,
  split,
  valueLabel,
}: {
  label: string;
  split: MeterSplit;
  valueLabel: string;
}): JSX.Element {
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-baseline justify-between font-mono text-[11px] text-ink-dim">
        <span>{label}</span>
        <span className={split.tone !== 'ok' ? (split.tone === 'red' ? 'text-red' : 'text-amber') : undefined}>
          {valueLabel}
        </span>
      </div>
      <div
        role="meter"
        aria-label={label}
        aria-valuenow={Math.round(split.valuePct)}
        aria-valuemin={0}
        aria-valuemax={100}
        className="flex h-2 w-full overflow-hidden rounded-full bg-surface2"
      >
        <div className={`${TONE_BAR[split.tone]} h-full`} style={{ width: `${String(Math.min(100, split.swarmeryPct))}%` }} />
        <div className="h-full bg-ink-faint/40" style={{ width: `${String(Math.min(100, split.otherPct))}%` }} />
      </div>
      <div className="font-mono text-[10px] text-ink-faint">
        <Trans>swarmery {fmtPct1(split.swarmeryPct)} · other {fmtPct1(split.otherPct)} · free {fmtPct1(split.freePct)}</Trans>
      </div>
    </div>
  );
}

function HostStrip({ r }: { r: SystemResources }): JSX.Element {
  const { t } = useLingui();
  const { cpu, ram, swap, disk } = resourcesLoaded(r);
  const load5 = r.host.load[1].toFixed(2);
  const load15 = r.host.load[2].toFixed(2);
  return (
    <section aria-labelledby="resources-host-heading" className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <h3 id="resources-host-heading" className="sr-only">
        <Trans>Host</Trans>
      </h3>
      <Meter label={t`CPU`} split={cpu} valueLabel={t`load1 ${r.host.load[0].toFixed(2)} / ${String(r.host.numCpu)} · 5m ${load5} · 15m ${load15}`} />
      <Meter label={t`RAM`} split={ram} valueLabel={`${fmtMb(r.host.ram.usedMb)} / ${fmtMb(r.host.ram.totalMb)}`} />
      <Meter label={t`Swap`} split={swap} valueLabel={`${fmtMb(r.host.swap.usedMb)} / ${fmtMb(r.host.swap.totalMb)}`} />
      <Meter label={t`Disk free`} split={disk} valueLabel={fmtMb(r.host.disk.freeMb)} />
    </section>
  );
}

function SwarmeryBreakdown({ r }: { r: SystemResources }): JSX.Element {
  const { t } = useLingui();
  const rows = swarmeryRows(r.swarmery);
  const totals = swarmeryTotals(r.swarmery);
  const storage = r.swarmery.storage;
  const rowLabel = (row: SwarmeryRow): JSX.Element =>
    row.uuid === null ? (
      <span>{t`daemon`}</span>
    ) : (
      <Link to={`/sessions/${row.uuid}`} className="text-brand underline-offset-2 hover:underline">
        {row.label}
      </Link>
    );
  return (
    <section aria-labelledby="resources-swarmery-heading" className="mt-3">
      <h3 id="resources-swarmery-heading" className="mb-2 font-mono text-[10px] tracking-wide text-ink-faint uppercase">
        <Trans>Swarmery</Trans>
      </h3>
      <table className="w-full border-collapse font-mono text-[11px] text-ink">
        <caption className="sr-only">
          <Trans>What Swarmery itself is using</Trans>
        </caption>
        <thead>
          <tr className="border-b border-line text-left text-[10px] tracking-wide text-ink-faint uppercase">
            <th scope="col" className="py-1.5 pr-2 font-normal">
              <Trans>what</Trans>
            </th>
            <th scope="col" className="py-1.5 pr-2 text-right font-normal">
              <Trans>cpu</Trans>
            </th>
            <th scope="col" className="py-1.5 pr-2 text-right font-normal">
              <Trans>rss</Trans>
            </th>
            <th scope="col" className="py-1.5 pr-2 text-right font-normal">
              <Trans>procs</Trans>
            </th>
            <th scope="col" className="py-1.5 text-right font-normal">
              <Trans>workers</Trans>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.key} className="border-b border-line">
              <th scope="row" className="py-1.5 pr-2 text-left font-normal text-ink-dim">
                {rowLabel(row)}
              </th>
              <td className="py-1.5 pr-2 text-right tabular-nums">{fmtPct1(row.cpuPct)}</td>
              <td className="py-1.5 pr-2 text-right tabular-nums">{fmtMb(row.rssMb)}</td>
              <td className="py-1.5 pr-2 text-right tabular-nums">{String(row.procs)}</td>
              <td className="py-1.5 text-right tabular-nums">{String(row.workers)}</td>
            </tr>
          ))}
          {storage !== null && (
            <tr className="border-b border-line" data-testid="storage-row">
              <th scope="row" className="py-1.5 pr-2 text-left font-normal text-ink-dim">
                <Trans>db + wal + worktrees</Trans>
              </th>
              <td className="py-1.5 pr-2 text-right tabular-nums text-ink-faint">—</td>
              <td className="py-1.5 pr-2 text-right tabular-nums">
                {fmtMb(storage.dbMb + storage.walMb + storage.worktreesMb)}
              </td>
              <td className="py-1.5 pr-2 text-right tabular-nums text-ink-faint">—</td>
              <td className="py-1.5 text-right tabular-nums text-ink-faint">—</td>
            </tr>
          )}
          <tr data-testid="totals-row">
            <th scope="row" className="py-1.5 pr-2 text-left font-normal text-ink">
              <Trans>total</Trans>
            </th>
            <td className="py-1.5 pr-2 text-right tabular-nums">{fmtPct1(totals.cpuPct)}</td>
            <td className="py-1.5 pr-2 text-right tabular-nums">{fmtMb(totals.rssMb)}</td>
            <td className="py-1.5 pr-2 text-right tabular-nums">{String(totals.procs)}</td>
            <td className="py-1.5 text-right tabular-nums">{String(totals.workers)}</td>
          </tr>
        </tbody>
      </table>
    </section>
  );
}

function OtherProcesses({ r }: { r: SystemResources }): JSX.Element {
  const rows = topOther(r.other);
  const spotlight = hasSpotlightHint(r.other);
  return (
    <section aria-labelledby="resources-other-heading" className="mt-3">
      <h3 id="resources-other-heading" className="mb-2 font-mono text-[10px] tracking-wide text-ink-faint uppercase">
        <Trans>Other heavy processes</Trans>
      </h3>
      {spotlight && (
        <p className="mb-2 font-mono text-[11px] text-amber" role="status">
          <Trans>Spotlight is indexing — add ~/.swarmery/worktrees to Spotlight Privacy</Trans>
        </p>
      )}
      {rows.length === 0 ? (
        <p className="font-mono text-[11px] text-ink-faint">
          <Trans>nothing else is using meaningful CPU right now</Trans>
        </p>
      ) : (
        <table className="w-full border-collapse font-mono text-[11px] text-ink">
          <caption className="sr-only">
            <Trans>Top processes outside Swarmery</Trans>
          </caption>
          <thead>
            <tr className="border-b border-line text-left text-[10px] tracking-wide text-ink-faint uppercase">
              <th scope="col" className="py-1.5 pr-2 font-normal">
                <Trans>process</Trans>
              </th>
              <th scope="col" className="py-1.5 pr-2 text-right font-normal">
                <Trans>count</Trans>
              </th>
              <th scope="col" className="py-1.5 pr-2 text-right font-normal">
                <Trans>cpu</Trans>
              </th>
              <th scope="col" className="py-1.5 text-right font-normal">
                <Trans>rss</Trans>
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((g) => (
              <tr key={g.name} className="border-b border-line" data-testid={`other-${g.name}`}>
                <th scope="row" className="py-1.5 pr-2 text-left font-normal text-ink-dim">
                  {g.name}
                </th>
                <td className="py-1.5 pr-2 text-right tabular-nums">{String(g.count)}</td>
                <td className="py-1.5 pr-2 text-right tabular-nums">{fmtPct1(g.cpuPct)}</td>
                <td className="py-1.5 text-right tabular-nums">{fmtMb(g.rssMb)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

function LastHour({ r }: { r: SystemResources }): JSX.Element | null {
  if (r.history.length < 2) return null;
  const last = r.history.length - 1;
  return (
    <section aria-labelledby="resources-history-heading" className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <h3 id="resources-history-heading" className="sr-only">
        <Trans>Last hour</Trans>
      </h3>
      <div>
        <div className="font-mono text-[10px] text-ink-faint uppercase">
          <Trans>load1</Trans>
        </div>
        <Sparkline values={historySeries(r.history, 'load1')} highlight={last} />
      </div>
      <div>
        <div className="font-mono text-[10px] text-ink-faint uppercase">
          <Trans>RAM available</Trans>
        </div>
        <Sparkline values={historySeries(r.history, 'ramAvailMb')} highlight={last} />
      </div>
      <div>
        <div className="font-mono text-[10px] text-ink-faint uppercase">
          <Trans>swarmery cpu</Trans>
        </div>
        <Sparkline values={historySeries(r.history, 'swarmeryCpuPct')} highlight={last} />
      </div>
      <div>
        <div className="font-mono text-[10px] text-ink-faint uppercase">
          <Trans>swarmery rss</Trans>
        </div>
        <Sparkline values={historySeries(r.history, 'swarmeryRssMb')} highlight={last} />
      </div>
    </section>
  );
}

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

export function ResourcesTab(): JSX.Element {
  const { t } = useLingui();
  const [data, setData] = useState<SystemResources | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback((): void => {
    fetchSystemResources()
      .then((r) => {
        setData(r);
        setError(null);
      })
      .catch((e: unknown) => setError(errText(e)));
  }, []);

  useEffect(() => {
    load();
    const timer = setInterval(load, POLL_MS);
    return () => clearInterval(timer);
  }, [load]);

  if (error !== null && data === null) {
    return <ErrorBox message={error} onRetry={load} />;
  }
  if (data === null) {
    return <Loading label={t`loading resources…`} />;
  }

  return (
    <div className="flex flex-col gap-4">
      {error !== null && <ErrorBox message={error} onRetry={load} />}
      <HostStrip r={data} />
      <SwarmeryBreakdown r={data} />
      {data.swarmery.pool !== null && (
        <section aria-labelledby="resources-pool-heading" className="mt-1">
          <div className="mb-2 flex items-center justify-between">
            <h3 id="resources-pool-heading" className="font-mono text-[10px] tracking-wide text-ink-faint uppercase">
              <Trans>Pool</Trans>
            </h3>
            <Link to="/settings?tab=resources" className="font-mono text-[11px] text-brand underline-offset-2 hover:underline">
              <Trans>Change limits →</Trans>
            </Link>
          </div>
          <PoolUsage pool={data.swarmery.pool} />
        </section>
      )}
      <OtherProcesses r={data} />
      <LastHour r={data} />
    </div>
  );
}
