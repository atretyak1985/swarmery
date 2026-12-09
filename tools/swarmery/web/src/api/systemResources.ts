// Typed client for GET /api/system/resources (phase-2-host-metrics-api): how
// much of the machine Swarmery itself uses right now, and how much is free.
// Go DTOs: internal/api/system_resources.go — that wins over any plan text.
//
// Behind requireDashboardSession like every /api/resource-pool route: the
// read carries the session header, same as resourcePool.ts.

import { MOCK } from '../api';
import { SESSION_HEADER, apiFetch, getSession } from '../lib/dashboardSession';
import type { ResourcePoolStatus } from './resourcePool';

export interface HostLoad {
  0: number;
  1: number;
  2: number;
}

export interface HostRAM {
  totalMb: number;
  availMb: number;
  usedMb: number;
}

export interface HostSwap {
  usedMb: number;
  totalMb: number;
}

export interface HostDisk {
  freeMb: number;
  totalMb: number;
}

export interface HostUsage {
  numCpu: number;
  /** [load1, load5, load15]. */
  load: [number, number, number];
  cpuBusyPct: number;
  ram: HostRAM;
  swap: HostSwap;
  disk: HostDisk;
}

export interface DaemonUsage {
  cpuPct: number;
  rssMb: number;
}

/** One tracked session's process tree. kind is "" when the pool does not know it. */
export interface SessionUsage {
  uuid: string;
  kind: string;
  cpuPct: number;
  rssMb: number;
  procs: number;
  workers: number;
}

export interface SwarmeryTotals {
  cpuPct: number;
  rssMb: number;
}

export interface SwarmeryStorage {
  dbMb: number;
  walMb: number;
  worktreesMb: number;
  /** "" until the worktrees walk has run at least once. */
  worktreesSampledAt: string;
}

export interface SwarmeryUsage {
  daemon: DaemonUsage;
  sessions: SessionUsage[];
  totals: SwarmeryTotals;
  /** null until the storage sizer is attached. */
  storage: SwarmeryStorage | null;
  /** null until the run pool is attached. */
  pool: ResourcePoolStatus | null;
}

/** Everything on the host that is neither the daemon nor a tracked session, grouped by command basename. */
export interface OtherGroup {
  name: string;
  count: number;
  cpuPct: number;
  rssMb: number;
}

/** One point of the rolling 1h trend (10s ticks, up to 360 points). */
export interface HistoryPoint {
  at: string;
  load1: number;
  cpuBusyPct: number;
  ramAvailMb: number;
  swarmeryCpuPct: number;
  swarmeryRssMb: number;
}

export interface SystemResources {
  host: HostUsage;
  swarmery: SwarmeryUsage;
  /** Top 5 by CPU%. */
  other: OtherGroup[];
  /** Oldest first. */
  history: HistoryPoint[];
}

const PATH = '/api/system/resources';

const MOCK_RESOURCES: SystemResources = {
  host: {
    numCpu: 10,
    load: [1.2, 1.5, 1.4],
    cpuBusyPct: 23.5,
    ram: { totalMb: 32768, availMb: 18000, usedMb: 14768 },
    swap: { usedMb: 0, totalMb: 2048 },
    disk: { freeMb: 200_000, totalMb: 500_000 },
  },
  swarmery: {
    daemon: { cpuPct: 4.2, rssMb: 180 },
    sessions: [],
    totals: { cpuPct: 4.2, rssMb: 180 },
    storage: { dbMb: 120, walMb: 2, worktreesMb: 900, worktreesSampledAt: '' },
    pool: null,
  },
  other: [],
  history: [],
};

/** A read's init: the session header, when the page has one (every /api/system/resources read is fenced). */
function readInit(): RequestInit | undefined {
  const token = getSession();
  return token === null ? undefined : { headers: { [SESSION_HEADER]: token } };
}

/** GET /api/system/resources — host-wide and Swarmery-wide usage, plus a 1h history. */
export async function fetchSystemResources(): Promise<SystemResources> {
  if (MOCK) return MOCK_RESOURCES;
  const init = readInit();
  const res = await (init === undefined ? apiFetch(PATH) : apiFetch(PATH, init));
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `GET ${PATH} failed: ${String(res.status)}`);
  }
  return (await res.json()) as SystemResources;
}
