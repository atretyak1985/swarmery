// Health → Resources (phase-3-resources-page): the pure half of the tab —
// every meter split, threshold, total and grouping is a function of one
// SystemResources payload, so it is unit-tested on plain objects, same as
// healthModel.ts.
//
// CPU shares do NOT share one scale: host.cpuBusyPct is already normalized to
// the machine's total capacity (0–100), but swarmery.*.cpuPct and
// OtherGroup.cpuPct are raw ps-style per-process sums (can exceed 100 on a
// multi-core box) — see internal/hoststat/sampler.go's sumCPUPct/NumCPU split.
// cpuMeter() divides the swarmery share by numCpu before comparing it with
// cpuBusyPct; the process table shows the raw per-core sum unchanged. Go
// DTOs: internal/api/system_resources.go win over this comment if they
// diverge.

import type { HistoryPoint, HostUsage, OtherGroup, SwarmeryStorage, SwarmeryUsage, SystemResources } from '../../api/systemResources';

export type MeterTone = 'ok' | 'amber' | 'red';

export interface MeterSplit {
  /** 0–100, how full the meter renders. */
  valuePct: number;
  swarmeryPct: number;
  otherPct: number;
  freePct: number;
  tone: MeterTone;
}

function clamp0(n: number): number {
  return Math.max(0, n);
}

/** load1 > NumCPU is amber, > 1.5 × NumCPU is red (design's CPU threshold). */
export function cpuTone(load1: number, numCpu: number): MeterTone {
  if (numCpu <= 0) return 'ok';
  if (load1 > numCpu * 1.5) return 'red';
  if (load1 > numCpu) return 'amber';
  return 'ok';
}

/** avail < 20 % is amber, < 10 % is red (design's RAM threshold); reused for disk free. */
export function freeTone(freePct: number): MeterTone {
  if (freePct < 10) return 'red';
  if (freePct < 20) return 'amber';
  return 'ok';
}

export function cpuMeter(host: HostUsage, swarmeryCpuPct: number): MeterSplit {
  const busy = host.cpuBusyPct;
  const swarmeryShare = clamp0(swarmeryCpuPct) / Math.max(host.numCpu, 1);
  const swarmeryPct = Math.min(swarmeryShare, busy);
  const otherPct = clamp0(busy - swarmeryPct);
  const freePct = clamp0(100 - busy);
  return { valuePct: busy, swarmeryPct, otherPct, freePct, tone: cpuTone(host.load[0], host.numCpu) };
}

export function ramMeter(host: HostUsage, swarmeryRssMb: number): MeterSplit {
  const { totalMb, usedMb, availMb } = host.ram;
  if (totalMb <= 0) return { valuePct: 0, swarmeryPct: 0, otherPct: 0, freePct: 100, tone: 'ok' };
  const usedPct = (usedMb / totalMb) * 100;
  const swarmeryPct = (Math.min(clamp0(swarmeryRssMb), usedMb) / totalMb) * 100;
  const otherPct = clamp0(usedPct - swarmeryPct);
  const freePct = (availMb / totalMb) * 100;
  return { valuePct: usedPct, swarmeryPct, otherPct, freePct, tone: freeTone(freePct) };
}

/** No per-process swap accounting: the whole used share reads as "other". */
export function swapMeter(host: HostUsage): MeterSplit {
  const { usedMb, totalMb } = host.swap;
  if (totalMb <= 0) return { valuePct: 0, swarmeryPct: 0, otherPct: 0, freePct: 100, tone: 'ok' };
  const usedPct = (usedMb / totalMb) * 100;
  const freePct = clamp0(100 - usedPct);
  return { valuePct: usedPct, swarmeryPct: 0, otherPct: usedPct, freePct, tone: usedPct > 0 ? 'amber' : 'ok' };
}

export function diskMeter(host: HostUsage, storage: SwarmeryStorage | null): MeterSplit {
  const { freeMb, totalMb } = host.disk;
  if (totalMb <= 0) return { valuePct: 0, swarmeryPct: 0, otherPct: 0, freePct: 100, tone: 'ok' };
  const usedMb = clamp0(totalMb - freeMb);
  const swarmeryMb = storage === null ? 0 : storage.dbMb + storage.walMb + storage.worktreesMb;
  const usedPct = (usedMb / totalMb) * 100;
  const swarmeryPct = (Math.min(swarmeryMb, usedMb) / totalMb) * 100;
  const otherPct = clamp0(usedPct - swarmeryPct);
  const freePct = (freeMb / totalMb) * 100;
  return { valuePct: usedPct, swarmeryPct, otherPct, freePct, tone: freeTone(freePct) };
}

/**
 * One row of the Swarmery breakdown table: the daemon, or one tracked
 * session. `label` is '' for the daemon row — its name is a fixed UI string,
 * not data, so the component supplies the translated "daemon" itself.
 */
export interface SwarmeryRow {
  key: string;
  label: string;
  uuid: string | null;
  cpuPct: number;
  rssMb: number;
  procs: number;
  workers: number;
}

export function swarmeryRows(s: SwarmeryUsage): SwarmeryRow[] {
  return [
    { key: 'daemon', label: '', uuid: null, cpuPct: s.daemon.cpuPct, rssMb: s.daemon.rssMb, procs: 1, workers: 0 },
    ...s.sessions.map((sess): SwarmeryRow => ({
      key: `session:${sess.uuid}`,
      label: sess.kind !== '' ? sess.kind : sess.uuid,
      uuid: sess.uuid,
      cpuPct: sess.cpuPct,
      rssMb: sess.rssMb,
      procs: sess.procs,
      workers: sess.workers,
    })),
  ];
}

export interface SwarmeryTotalsRow {
  cpuPct: number;
  rssMb: number;
  procs: number;
  workers: number;
}

/** The table's totals row: the server's own cpu/rss totals, procs/workers summed here. */
export function swarmeryTotals(s: SwarmeryUsage): SwarmeryTotalsRow {
  const procs = 1 + s.sessions.reduce((n, x) => n + x.procs, 0);
  const workers = s.sessions.reduce((n, x) => n + x.workers, 0);
  return { cpuPct: s.totals.cpuPct, rssMb: s.totals.rssMb, procs, workers };
}

/** At most this many other-process rows (design: "top 5"). */
export const MAX_OTHER_ROWS = 5;

export function topOther(other: readonly OtherGroup[]): OtherGroup[] {
  return [...other].sort((a, b) => b.cpuPct - a.cpuPct).slice(0, MAX_OTHER_ROWS);
}

/** The known-culprit basename the Spotlight hint looks for. */
const SPOTLIGHT_PREFIX = 'mdworker';

export function hasSpotlightHint(other: readonly OtherGroup[]): boolean {
  return other.some((g) => g.name.startsWith(SPOTLIGHT_PREFIX));
}

export type HistorySeriesKey = 'load1' | 'cpuBusyPct' | 'ramAvailMb' | 'swarmeryCpuPct' | 'swarmeryRssMb';

/** One series over the rolling history, oldest first — Sparkline's own order. */
export function historySeries(history: readonly HistoryPoint[], key: HistorySeriesKey): number[] {
  return history.map((p) => p[key]);
}

/** "23.5 %" — one decimal, the host payload's own precision. */
export function fmtPct1(v: number): string {
  return `${v.toFixed(1)} %`;
}

export function resourcesLoaded(r: SystemResources): {
  cpu: MeterSplit;
  ram: MeterSplit;
  swap: MeterSplit;
  disk: MeterSplit;
} {
  return {
    cpu: cpuMeter(r.host, r.swarmery.totals.cpuPct),
    ram: ramMeter(r.host, r.swarmery.totals.rssMb),
    swap: swapMeter(r.host),
    disk: diskMeter(r.host, r.swarmery.storage),
  };
}
