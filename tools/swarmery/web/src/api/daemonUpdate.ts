// Typed client for /api/daemon/update: updating a daemon that was built from
// source. Go DTO: internal/api/daemon_update.go.
//
// Every route is behind requireDashboardSession, reads included, so the read
// goes through operatorRead (apiFetch adds the session on writes only).

import { MOCK } from '../api';
import { apiFetch, operatorRead } from '../lib/dashboardSession';

export interface DaemonUpdate {
  /** `unsupported`: this daemon is not the installed service. `release`: the
   * desktop app updates it. `own_code`: its code is not in main. */
  state: 'unsupported' | 'release' | 'unknown' | 'own_code' | 'up_to_date' | 'available';
  /** Commits in main that change the daemon, and the newest few subjects. */
  commits: number;
  subjects: string[];
  checkedAt: string | null;
  checkFailed: boolean;
  running: boolean;
  cause: 'network' | 'build' | 'restart' | null;
  logPath: string;
  /** Headless runs a restart now could interrupt. */
  activeRuns: number;
}

const BASE = '/api/daemon/update';

async function answer(path: string, request: Promise<Response>): Promise<DaemonUpdate> {
  const res = await request;
  if (!res.ok) throw new Error(`${path}: ${String(res.status)}`);
  return (await res.json()) as DaemonUpdate;
}

const MOCK_UPDATE: DaemonUpdate = {
  state: 'release',
  commits: 0,
  subjects: [],
  checkedAt: null,
  checkFailed: false,
  running: false,
  cause: null,
  logPath: '',
  activeRuns: 0,
};

/** GET — what is known now; reads nothing from the network. */
export async function fetchDaemonUpdate(): Promise<DaemonUpdate> {
  if (MOCK) return MOCK_UPDATE;
  return answer(BASE, operatorRead(BASE));
}

/** POST …/check — read main first. The first one takes a while: it clones. */
export async function checkDaemonUpdate(): Promise<DaemonUpdate> {
  if (MOCK) return MOCK_UPDATE;
  return answer(`${BASE}/check`, apiFetch(`${BASE}/check`, { method: 'POST' }));
}

/** POST — build main and restart the daemon on it. */
export async function startDaemonUpdate(): Promise<DaemonUpdate> {
  if (MOCK) return MOCK_UPDATE;
  return answer(BASE, apiFetch(BASE, { method: 'POST' }));
}
