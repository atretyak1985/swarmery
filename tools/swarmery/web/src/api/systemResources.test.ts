// fetchSystemResources: GET /api/system/resources with the session header
// (the route is fenced, reads included, like every /api/resource-pool
// route), decodes the payload, and a non-2xx becomes a plain Error carrying
// the server's message.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SESSION_HEADER, SESSION_STORAGE_KEY, resetDashboardSessionForTests } from '../lib/dashboardSession';
import { fetchSystemResources } from './systemResources';

const fetchMock = vi.fn<(input: string, init?: RequestInit) => Promise<Response>>();

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

function call(i = 0): { url: string; method: string; headers: Headers } {
  const [url, init] = fetchMock.mock.calls[i] ?? [];
  return { url: url ?? '', method: init?.method ?? 'GET', headers: new Headers(init?.headers) };
}

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  window.localStorage.setItem(SESSION_STORAGE_KEY, 'sess-resources');
});
afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  resetDashboardSessionForTests();
});

const SAMPLE_BODY = {
  host: {
    numCpu: 16,
    load: [42.8, 34.5, 29.7],
    cpuBusyPct: 87.1,
    ram: { totalMb: 49152, availMb: 26000, usedMb: 23152 },
    swap: { usedMb: 0, totalMb: 2048 },
    disk: { freeMb: 100_000, totalMb: 500_000 },
  },
  swarmery: {
    daemon: { cpuPct: 14, rssMb: 228 },
    sessions: [{ uuid: 'u-phase', kind: 'phase', cpuPct: 3.1, rssMb: 310, procs: 4, workers: 0 }],
    totals: { cpuPct: 17.1, rssMb: 538 },
    storage: { dbMb: 3492, walMb: 27, worktreesMb: 18234, worktreesSampledAt: '2026-12-09T12:00:00Z' },
    pool: null,
  },
  other: [{ name: 'mdworker_shared', count: 6, cpuPct: 40.2, rssMb: 160 }],
  history: [],
};

describe('system resources api', () => {
  it('fetchSystemResources: GET /api/system/resources with the session header', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, SAMPLE_BODY));
    await expect(fetchSystemResources()).resolves.toEqual(SAMPLE_BODY);
    expect(call().url).toBe('/api/system/resources');
    expect(call().method).toBe('GET');
    expect(call().headers.get(SESSION_HEADER)).toBe('sess-resources');
  });

  it('a read without a session sends no session header', async () => {
    window.localStorage.clear();
    resetDashboardSessionForTests();
    fetchMock.mockResolvedValueOnce(reply(200, SAMPLE_BODY));
    await fetchSystemResources();
    expect(call().headers.get(SESSION_HEADER)).toBeNull();
  });

  it('503 (sampler not attached yet) becomes a plain Error with the server message', async () => {
    fetchMock.mockResolvedValueOnce(reply(503, { error: 'host metrics sampler not attached' }));
    const err = await fetchSystemResources().catch((e: unknown) => e);
    expect(err).toBeInstanceOf(Error);
    expect((err as Error).message).toBe('host metrics sampler not attached');
  });

  it('401 dashboard_locked becomes a plain Error with the server message', async () => {
    fetchMock.mockResolvedValueOnce(reply(401, { error: 'the dashboard is locked', code: 'dashboard_locked' }));
    const err = await fetchSystemResources().catch((e: unknown) => e);
    expect(err).toBeInstanceOf(Error);
    expect((err as Error).message).toBe('the dashboard is locked');
  });
});
