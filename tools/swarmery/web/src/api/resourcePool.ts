// Typed client for the shared resource pool: GET /api/resource-pool (the pool
// at one instant) and the /api/resource-pool/settings routes (the values in
// force, one write, one reset, the change log, the machine's recommended
// preset). Go DTOs: internal/api/resource_pool_status.go and
// internal/api/resource_pool.go — those win over any plan text.
//
// The types live here, not in api/types.ts: nothing outside the Resources tab
// reads them.
//
// Every route — reads included — sits behind requireDashboardSession, so a
// read carries the session header too. apiFetch adds it on writes only, hence
// readInit() below.

import { t } from '@lingui/core/macro';
import { MOCK } from '../api';
import { SESSION_HEADER, apiFetch, getSession } from '../lib/dashboardSession';

/* ----- GET /api/resource-pool ----- */

export interface PoolLimits {
  maxSessions: number;
  workers: number;
  memMb: number;
  /** The workers rule is off: no worker count is enforced. */
  workersOff: boolean;
  /** The memory rule is off: no memory budget is enforced. */
  memOff: boolean;
}

/** The session cap: sessions have no measured "used". */
export interface PoolSessions {
  limit: number;
  reserved: number;
  free: number;
}

/** One countable resource: workers, or memory in MB. */
export interface PoolResource {
  limit: number;
  reserved: number;
  /** The sum of the holders' latest watchdog samples (0 when none is sampled). */
  used: number;
  free: number;
}

/** A pool share: test-worker processes and resident memory in MB. */
export interface PoolShare {
  workers: number;
  memMb: number;
}

/** A holder's latest process-tree sample. */
export interface PoolActual {
  procs: number;
  workers: number;
  rssMb: number;
  sampledAt: string;
}

/** One reservation, beside what its session actually uses. */
export interface PoolHolder {
  key: string;
  engine: string;
  id: number;
  /** Empty until the session has a uuid. */
  uuid: string;
  kind: string;
  workers: number;
  memMb: number;
  budgetWorkers: number;
  budgetMemMb: number;
  /** What a phase document asked for, when that differs from the share. */
  requested: PoolShare | null;
  /** Where the share came from (e.g. `phase-doc`); empty when unknown. */
  source: string;
  since: string;
  /** null until the watchdog has sampled the session. */
  actual: PoolActual | null;
}

/** An admission the pool turned away. */
export interface PoolRefusal {
  at: string;
  key: string;
  kind: string;
  resource: string;
  free: number;
  requested: number;
  /** The pressure hook's own reason ("machine busy (load 41/24)"); empty for
   * a sessions/workers/memory refusal. */
  detail?: string;
}

export interface ResourcePoolStatus {
  limits: PoolLimits;
  sessions: PoolSessions;
  workers: PoolResource;
  memory: PoolResource;
  /** A reserved sum is above its limit: new admissions are refused until runs finish. */
  overReserved: boolean;
  holders: PoolHolder[];
  /** Newest first. */
  refusals: PoolRefusal[];
  warnings: string[];
  /** Sessions running outside the pool; absent until the daemon reports them. */
  unpooled?: PoolHolder[];
}

/* ----- /api/resource-pool/settings ----- */

export type PoolSettingSource = 'stored' | 'env' | 'default';

export interface PoolMachine {
  numCPU: number;
  ramMb: number;
}

/** One setting: the value in force and where it comes from. */
export interface PoolSettingValue {
  key: string;
  effective: string;
  source: PoolSettingSource;
  /** The stored value; null when nothing is stored. */
  stored: string | null;
  /** The env variable that can set it. */
  envVar: string;
  min: string;
  max: string;
  unit: string;
}

export interface PoolSettings {
  machine: PoolMachine;
  values: PoolSettingValue[];
  warnings: string[];
}

/** One change-log row. A null stored value means "unset". */
export interface PoolSettingChange {
  id: number;
  key: string;
  oldValue: string | null;
  newValue: string | null;
  oldEffective: string;
  newEffective: string;
  origin: string;
  changedAt: string;
}

export interface PoolRecommended {
  /** The preset for this machine, key → value. */
  values: Record<string, string>;
  /** The preset keys whose value in force would change when it is applied. */
  differs: string[];
}

/** The `code` of a refused settings write. */
export type PoolSettingErrorCode =
  | 'setting-unknown'
  | 'setting-invalid'
  | 'setting-out-of-bounds'
  | 'setting-conflict';

interface PoolSettingRefusal {
  error: string;
  code: PoolSettingErrorCode;
  key: string;
  min: string;
  max: string;
  unit: string;
}

/** Thrown on a 422: the daemon refused a settings write; carries the key and its bounds. */
export class PoolSettingError extends Error {
  readonly key: string;
  readonly code: PoolSettingErrorCode;
  readonly error: string;
  readonly min: string;
  readonly max: string;
  readonly unit: string;
  constructor(body: PoolSettingRefusal) {
    super(body.error);
    this.name = 'PoolSettingError';
    this.key = body.key;
    this.code = body.code;
    this.error = body.error;
    this.min = body.min;
    this.max = body.max;
    this.unit = body.unit;
  }
}

/* ----- mocks (VITE_MOCK=1) ----- */

const MOCK_SETTINGS: PoolSettings = {
  machine: { numCPU: 10, ramMb: 32768 },
  values: [
    {
      key: 'sessions.max',
      effective: '6',
      source: 'stored',
      stored: '6',
      envVar: 'SWARMERY_MAX_SESSIONS',
      min: '1',
      max: '32',
      unit: '',
    },
    {
      key: 'pool.workers',
      effective: '8',
      source: 'env',
      stored: null,
      envVar: 'SWARMERY_POOL_WORKERS',
      min: '1',
      max: '10',
      unit: '',
    },
    {
      key: 'pool.mem_mb',
      effective: '16384',
      source: 'default',
      stored: null,
      envVar: 'SWARMERY_POOL_MEM_MB',
      min: '1024',
      max: '32768',
      unit: 'MB',
    },
  ],
  warnings: [],
};

const MOCK_STATUS: ResourcePoolStatus = {
  limits: { maxSessions: 6, workers: 8, memMb: 16384, workersOff: false, memOff: false },
  sessions: { limit: 6, reserved: 1, free: 5 },
  workers: { limit: 8, reserved: 2, used: 1, free: 6 },
  memory: { limit: 16384, reserved: 2048, used: 900, free: 14336 },
  overReserved: false,
  holders: [],
  refusals: [],
  warnings: [],
};

/** The mock row for key; an unknown key gets a blank row. */
function mockRow(key: string): PoolSettingValue {
  const row = MOCK_SETTINGS.values.find((v) => v.key === key);
  if (row !== undefined) return row;
  return { key, effective: '', source: 'default', stored: null, envVar: '', min: '', max: '', unit: '' };
}

/* ----- transport ----- */

const BASE = '/api/resource-pool';
const SETTINGS = `${BASE}/settings`;

/** A read's init: the session header, when the page has one. */
function readInit(): RequestInit | undefined {
  const token = getSession();
  return token === null ? undefined : { headers: { [SESSION_HEADER]: token } };
}

/** Throws the server's refusal: a 422 as PoolSettingError, anything else as Error. */
async function fail(res: Response, what: string): Promise<never> {
  const data = (await res.json().catch(() => ({}))) as Partial<PoolSettingRefusal>;
  if (res.status === 422 && data.code !== undefined) {
    throw new PoolSettingError({
      error: data.error ?? t`setting refused`,
      code: data.code,
      key: data.key ?? '',
      min: data.min ?? '',
      max: data.max ?? '',
      unit: data.unit ?? '',
    });
  }
  throw new Error(data.error ?? t`${what} failed: ${{ status: res.status }}`);
}

async function read<T>(path: string): Promise<T> {
  const init = readInit();
  const res = await (init === undefined ? apiFetch(path) : apiFetch(path, init));
  if (!res.ok) return fail(res, `GET ${path}`);
  return (await res.json()) as T;
}

async function write<T>(path: string, method: 'PUT' | 'POST' | 'DELETE', body?: unknown): Promise<T> {
  const init: RequestInit =
    body === undefined
      ? { method }
      : { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  const res = await apiFetch(path, init);
  if (!res.ok) return fail(res, `${method} ${path}`);
  return (await res.json()) as T;
}

/* ----- the seven calls ----- */

/** GET /api/resource-pool — limits, reservations, usage, holders, refusals. */
export async function fetchResourcePool(): Promise<ResourcePoolStatus> {
  if (MOCK) return MOCK_STATUS;
  return read<ResourcePoolStatus>(BASE);
}

/** GET /api/resource-pool/settings — every value with its source and bounds. */
export async function fetchPoolSettings(): Promise<PoolSettings> {
  if (MOCK) return MOCK_SETTINGS;
  return read<PoolSettings>(SETTINGS);
}

/** PUT /api/resource-pool/settings/{key} — store one value; 422 → PoolSettingError. */
export async function putPoolSetting(key: string, value: string): Promise<PoolSettingValue> {
  if (MOCK) {
    const row = mockRow(key);
    return { ...row, key, effective: value, source: 'stored', stored: value };
  }
  return write<PoolSettingValue>(`${SETTINGS}/${encodeURIComponent(key)}`, 'PUT', { value });
}

/** DELETE /api/resource-pool/settings/{key} — drop the stored value; env or default takes over. */
export async function deletePoolSetting(key: string): Promise<PoolSettingValue> {
  if (MOCK) {
    const row = mockRow(key);
    return { ...row, key, source: 'default', stored: null };
  }
  return write<PoolSettingValue>(`${SETTINGS}/${encodeURIComponent(key)}`, 'DELETE');
}

/** GET /api/resource-pool/settings/log?limit= — the change log, newest first. */
export async function fetchPoolSettingsLog(limit = 50): Promise<PoolSettingChange[]> {
  if (MOCK) return [];
  const body = await read<{ changes: PoolSettingChange[] }>(`${SETTINGS}/log?limit=${String(limit)}`);
  return body.changes;
}

/** GET /api/resource-pool/settings/recommended — the preset and what it would change. */
export async function fetchPoolRecommended(): Promise<PoolRecommended> {
  if (MOCK) return { values: { 'pool.workers': '8' }, differs: [] };
  return read<PoolRecommended>(`${SETTINGS}/recommended`);
}

/** POST /api/resource-pool/settings/recommended — store the preset; answers the settings payload. */
export async function applyPoolRecommended(): Promise<PoolSettings> {
  if (MOCK) return MOCK_SETTINGS;
  return write<PoolSettings>(`${SETTINGS}/recommended`, 'POST');
}
