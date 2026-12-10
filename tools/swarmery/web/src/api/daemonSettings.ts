// Typed client for the daemon settings (Settings → This machine → Daemon):
// GET /api/settings/daemon (every SWARMERY_* key the daemon reads, its value in
// force and where it comes from), one write (PUT) and one reset (DELETE) per
// key, the change log, and the read-only catalogue of project- and phase-scope
// settings (GET /api/settings/catalog). Go DTOs: internal/api/daemon_settings.go
// — that file wins over any plan text.
//
// Every route — reads included — sits behind requireDashboardSession, so a read
// carries the session header too; apiFetch adds it on writes only, hence
// readInit() below (the same shape as api/resourcePool.ts).

import { t } from '@lingui/core/macro';
import { MOCK } from '../api';
import { SESSION_HEADER, apiFetch, getSession } from '../lib/dashboardSession';
import type { PoolSettingChange } from './resourcePool';

/** Where a daemon setting's value in force comes from. */
export type DaemonSettingSource = 'stored' | 'env' | 'default';

/** When a written value takes effect: on its next read, or after a restart. */
export type DaemonSettingReload = 'live' | 'restart';

/** One registered SWARMERY_* key. A secret's effective is "" and stored null. */
export interface DaemonSetting {
  env: string;
  /** The registry group (internal/settings/spec.go Groups()). */
  group: string;
  /** string | int | float | bool | duration | enum | list. */
  type: string;
  /** The accepted values when type is enum; [] otherwise. */
  enum: string[];
  description: string;
  effective: string;
  source: DaemonSettingSource;
  /** The stored value; null when nothing is stored (and always for a secret). */
  stored: string | null;
  /** The environment variable is set in the daemon's environment. */
  envSet: boolean;
  editable: boolean;
  secret: boolean;
  /** The key has a value in force (the only thing a secret reveals). */
  set: boolean;
  reload: DaemonSettingReload;
  /** A restart key was written after start-up; the daemon still runs the old value. */
  pendingRestart: boolean;
  /** The pool key that owns this env variable (edited on Resources); "" otherwise. */
  poolKey: string;
}

export interface DaemonSettings {
  values: DaemonSetting[];
  warnings: string[];
}

/** One change-log row; the same wire shape as the pool's log. */
export type DaemonSettingChange = PoolSettingChange;

/** One project- or phase-scope setting. Read-only: no value is served here. */
export interface SettingCatalogEntry {
  key: string;
  group: string;
  type: string;
  enum: string[];
  description: string;
  default: string;
  /** `project-settings#<key>` or `plan-format#header-rows`. */
  link: string;
}

export interface SettingsCatalog {
  project: SettingCatalogEntry[];
  phase: SettingCatalogEntry[];
  warnings: string[];
}

/** The `code` of a refused write (internal/api/daemon_settings.go). */
export type DaemonSettingErrorCode =
  | 'setting_unknown'
  | 'setting_not_editable'
  | 'setting_owned_by_pool'
  | 'setting_invalid';

interface DaemonSettingRefusal {
  error: string;
  code: DaemonSettingErrorCode;
  key: string;
}

/** Thrown when the daemon refuses a write with a code; carries the key. */
export class DaemonSettingError extends Error {
  readonly key: string;
  readonly code: DaemonSettingErrorCode;
  constructor(body: DaemonSettingRefusal) {
    super(body.error);
    this.name = 'DaemonSettingError';
    this.key = body.key;
    this.code = body.code;
  }
}

/* ----- mocks (VITE_MOCK=1) ----- */

const MOCK_SETTINGS: DaemonSettings = {
  values: [
    {
      env: 'SWARMERY_QUALITY_GATES',
      group: 'verification',
      type: 'bool',
      enum: [],
      description: 'Kill switch for the proportional quality gates.',
      effective: 'on',
      source: 'default',
      stored: null,
      envSet: false,
      editable: true,
      secret: false,
      set: true,
      reload: 'live',
      pendingRestart: false,
      poolKey: '',
    },
  ],
  warnings: [],
};

/* ----- transport ----- */

const DAEMON = '/api/settings/daemon';
const CATALOG = '/api/settings/catalog';

function readInit(): RequestInit | undefined {
  const token = getSession();
  return token === null ? undefined : { headers: { [SESSION_HEADER]: token } };
}

/** Throws the server's refusal: one with a code as DaemonSettingError, anything else as Error. */
async function fail(res: Response, what: string): Promise<never> {
  const data = (await res.json().catch(() => ({}))) as Partial<DaemonSettingRefusal>;
  if (data.code !== undefined) {
    throw new DaemonSettingError({ error: data.error ?? t`setting refused`, code: data.code, key: data.key ?? '' });
  }
  throw new Error(data.error ?? t`${what} failed: ${{ status: res.status }}`);
}

async function read<T>(path: string): Promise<T> {
  const init = readInit();
  const res = await (init === undefined ? apiFetch(path) : apiFetch(path, init));
  if (!res.ok) return fail(res, `GET ${path}`);
  return (await res.json()) as T;
}

async function write<T>(path: string, method: 'PUT' | 'DELETE', body?: unknown): Promise<T> {
  const init: RequestInit =
    body === undefined
      ? { method }
      : { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  const res = await apiFetch(path, init);
  if (!res.ok) return fail(res, `${method} ${path}`);
  return (await res.json()) as T;
}

/* ----- the five calls ----- */

/** GET /api/settings/daemon — every daemon key with its value in force and source. */
export async function fetchDaemonSettings(): Promise<DaemonSettings> {
  if (MOCK) return MOCK_SETTINGS;
  return read<DaemonSettings>(DAEMON);
}

/** PUT /api/settings/daemon/{env} — store one value; answers the row. */
export async function putDaemonSetting(env: string, value: string): Promise<DaemonSetting> {
  if (MOCK) {
    const row = MOCK_SETTINGS.values.find((v) => v.env === env) ?? (MOCK_SETTINGS.values[0] as DaemonSetting);
    return { ...row, env, effective: value, source: 'stored', stored: value };
  }
  return write<DaemonSetting>(`${DAEMON}/${encodeURIComponent(env)}`, 'PUT', { value });
}

/** DELETE /api/settings/daemon/{env} — drop the stored value; env or default takes over. */
export async function deleteDaemonSetting(env: string): Promise<DaemonSetting> {
  if (MOCK) {
    const row = MOCK_SETTINGS.values.find((v) => v.env === env) ?? (MOCK_SETTINGS.values[0] as DaemonSetting);
    return { ...row, env, source: 'default', stored: null };
  }
  return write<DaemonSetting>(`${DAEMON}/${encodeURIComponent(env)}`, 'DELETE');
}

/** GET /api/settings/daemon/log?limit= — the change log, newest first. */
export async function fetchDaemonSettingsLog(limit = 50): Promise<DaemonSettingChange[]> {
  if (MOCK) return [];
  const body = await read<{ changes: DaemonSettingChange[] }>(`${DAEMON}/log?limit=${String(limit)}`);
  return body.changes;
}

/** GET /api/settings/catalog — the project- and phase-scope settings, read-only. */
export async function fetchSettingsCatalog(): Promise<SettingsCatalog> {
  if (MOCK) return { project: [], phase: [], warnings: [] };
  return read<SettingsCatalog>(CATALOG);
}
