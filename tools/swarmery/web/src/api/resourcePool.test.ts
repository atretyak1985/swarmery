// The resource-pool client: each of the seven calls hits its method and path,
// a read carries the session header (every /api/resource-pool route is fenced,
// reads included), a 422 becomes PoolSettingError with the key and its bounds,
// and 401/403 become a plain Error carrying the server's message.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SESSION_HEADER, SESSION_STORAGE_KEY, resetDashboardSessionForTests } from '../lib/dashboardSession';
import {
  PoolSettingError,
  applyPoolRecommended,
  deletePoolSetting,
  fetchPoolRecommended,
  fetchPoolSettings,
  fetchPoolSettingsLog,
  fetchResourcePool,
  putPoolSetting,
} from './resourcePool';

const fetchMock = vi.fn<(input: string, init?: RequestInit) => Promise<Response>>();

function reply(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

function call(i = 0): { url: string; method: string; headers: Headers; body: unknown } {
  const [url, init] = fetchMock.mock.calls[i] ?? [];
  return {
    url: url ?? '',
    method: init?.method ?? 'GET',
    headers: new Headers(init?.headers),
    body: init?.body,
  };
}

beforeEach(() => {
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
  window.localStorage.setItem(SESSION_STORAGE_KEY, 'sess-pool');
});
afterEach(() => {
  vi.unstubAllGlobals();
  window.localStorage.clear();
  resetDashboardSessionForTests();
});

describe('resource pool api', () => {
  it('fetchResourcePool: GET /api/resource-pool with the session header', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { overReserved: false, holders: [], refusals: [] }));
    await expect(fetchResourcePool()).resolves.toMatchObject({ overReserved: false });
    expect(call().url).toBe('/api/resource-pool');
    expect(call().method).toBe('GET');
    expect(call().headers.get(SESSION_HEADER)).toBe('sess-pool');
  });

  it('fetchPoolSettings: GET /api/resource-pool/settings', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { machine: { numCPU: 8, ramMb: 16384 }, values: [], warnings: [] }));
    await expect(fetchPoolSettings()).resolves.toMatchObject({ machine: { numCPU: 8 } });
    expect(call().url).toBe('/api/resource-pool/settings');
    expect(call().method).toBe('GET');
    expect(call().headers.get(SESSION_HEADER)).toBe('sess-pool');
  });

  it('putPoolSetting: PUT the key with {"value": "<string>"}', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { key: 'pool.workers', effective: '4', source: 'stored' }));
    await expect(putPoolSetting('pool.workers', '4')).resolves.toMatchObject({ effective: '4' });
    expect(call().url).toBe('/api/resource-pool/settings/pool.workers');
    expect(call().method).toBe('PUT');
    expect(call().body).toBe(JSON.stringify({ value: '4' }));
    expect(call().headers.get(SESSION_HEADER)).toBe('sess-pool');
  });

  it('deletePoolSetting: DELETE the key', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { key: 'pool.mem_mb', source: 'default' }));
    await expect(deletePoolSetting('pool.mem_mb')).resolves.toMatchObject({ source: 'default' });
    expect(call().url).toBe('/api/resource-pool/settings/pool.mem_mb');
    expect(call().method).toBe('DELETE');
  });

  it('fetchPoolSettingsLog: GET the log with a limit, unwraps changes', async () => {
    fetchMock.mockResolvedValue(reply(200, { changes: [{ id: 1, key: 'pool.workers' }] }));
    await expect(fetchPoolSettingsLog()).resolves.toEqual([{ id: 1, key: 'pool.workers' }]);
    expect(call().url).toBe('/api/resource-pool/settings/log?limit=50');
    fetchMock.mockResolvedValueOnce(reply(200, { changes: [] }));
    await fetchPoolSettingsLog(5);
    expect(call(1).url).toBe('/api/resource-pool/settings/log?limit=5');
    expect(call(1).method).toBe('GET');
  });

  it('fetchPoolRecommended: GET …/recommended', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { values: { 'pool.workers': '6' }, differs: ['pool.workers'] }));
    await expect(fetchPoolRecommended()).resolves.toEqual({
      values: { 'pool.workers': '6' },
      differs: ['pool.workers'],
    });
    expect(call().url).toBe('/api/resource-pool/settings/recommended');
    expect(call().method).toBe('GET');
  });

  it('applyPoolRecommended: POST …/recommended', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { machine: { numCPU: 8, ramMb: 1 }, values: [], warnings: [] }));
    await expect(applyPoolRecommended()).resolves.toMatchObject({ values: [] });
    expect(call().url).toBe('/api/resource-pool/settings/recommended');
    expect(call().method).toBe('POST');
    expect(call().headers.get(SESSION_HEADER)).toBe('sess-pool');
  });

  it('a 422 becomes PoolSettingError with the key and its bounds', async () => {
    fetchMock.mockResolvedValueOnce(
      reply(422, {
        error: 'pool.workers: 99 out of range [1, 10]',
        code: 'setting-out-of-bounds',
        key: 'pool.workers',
        min: '1',
        max: '10',
        unit: 'workers',
      }),
    );
    const err = await putPoolSetting('pool.workers', '99').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(PoolSettingError);
    const pe = err as PoolSettingError;
    expect(pe.key).toBe('pool.workers');
    expect(pe.code).toBe('setting-out-of-bounds');
    expect(pe.min).toBe('1');
    expect(pe.max).toBe('10');
    expect(pe.unit).toBe('workers');
    expect(pe.message).toBe('pool.workers: 99 out of range [1, 10]');
  });

  it('401 dashboard_locked and 403 operator_only throw a plain Error with the server message', async () => {
    fetchMock.mockResolvedValueOnce(reply(401, { error: 'the dashboard is locked', code: 'dashboard_locked' }));
    const locked = await fetchResourcePool().catch((e: unknown) => e);
    expect(locked).toBeInstanceOf(Error);
    expect(locked).not.toBeInstanceOf(PoolSettingError);
    expect((locked as Error).message).toBe('the dashboard is locked');

    fetchMock.mockResolvedValueOnce(reply(403, { error: 'operator only', code: 'operator_only' }));
    const forbidden = await putPoolSetting('pool.workers', '2').catch((e: unknown) => e);
    expect(forbidden).not.toBeInstanceOf(PoolSettingError);
    expect((forbidden as Error).message).toBe('operator only');
  });

  it('a read without a session sends no header', async () => {
    window.localStorage.clear();
    resetDashboardSessionForTests();
    fetchMock.mockResolvedValueOnce(reply(200, { changes: [] }));
    await fetchPoolSettingsLog();
    expect(call().headers.get(SESSION_HEADER)).toBeNull();
  });
});
