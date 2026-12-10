// Settings → This machine → Daemon (settings registry, Phase 4): every
// SWARMERY_* key the daemon reads, grouped as the registry groups them
// (internal/settings/spec.go Groups()), collapsed until opened, with a search
// over env name and description and a "changed from default only" filter.
//
// Each row shows the value in force, where it comes from (stored / env /
// default — the shared SourceChip) and when a write takes effect (live /
// restart). Editable keys get an inline editor checked by type before the PUT;
// locked keys say "set via environment only" and why (AD-3); a secret shows
// set / unset and nothing else; a pool-owned key links to Resources, where it
// is edited. A restart key written since start-up raises a banner with the
// command — there is no restart button (D-3). Below: the change log, and the
// read-only catalogue of project- and phase-scope settings.

import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useId, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  type DaemonSetting,
  type DaemonSettingChange,
  type DaemonSettings as DaemonSettingsPayload,
  type SettingCatalogEntry,
  type SettingsCatalog,
  deleteDaemonSetting,
  fetchDaemonSettings,
  fetchDaemonSettingsLog,
  fetchSettingsCatalog,
  putDaemonSetting,
} from '../../api/daemonSettings';
import { PoolChangeLog } from '../../pages/settings/PoolChangeLog';
import { SourceChip, type SourceTone } from './SourceChip';

/** The registry's group order (internal/settings/spec.go Groups()). */
const GROUP_ORDER = [
  'runs',
  'models & effort', // i18n-ignore: the registry's wire value, labelled by useGroupLabel
  'permissions',
  'verification',
  'learning',
  'notifications',
  'paths',
  'network',
  'retention',
  'resources',
] as const;

/** Keys listed first in their group, with a line that says what they do. */
const PINNED = 'SWARMERY_QUALITY_GATES';

/** Where a project- or phase-scope setting is edited. */
const PROJECT_SETTINGS_HREF = '/settings?tab=projects';
const PLAN_FORMAT_HREF = '/docs/settings';
const RESOURCES_HREF = '/settings?tab=resources';

/** The service restart, per platform (tools/swarmery/Makefile `install`). Shell, never translated. */
// i18n-ignore
const RESTART_LAUNCHD = 'launchctl kickstart -k gui/$(id -u)/com.swarmery.daemon';
// i18n-ignore
const RESTART_SYSTEMD = 'systemctl --user restart swarmery.service';

const BUTTON =
  'rounded-md border border-line-strong px-2.5 py-1 font-mono text-[11px] text-ink hover:border-brand hover:text-brand disabled:cursor-not-allowed disabled:opacity-45 disabled:hover:border-line-strong disabled:hover:text-ink';
const CHIP = 'shrink-0 rounded-full border border-line px-2 py-px font-mono text-[10px] whitespace-nowrap text-ink-faint';
const FIELD = 'rounded-md border border-line-strong bg-transparent px-2 py-1 font-mono text-[11px] text-ink';

const GO_DURATION = /^(\d+(\.\d+)?(ns|us|µs|ms|s|m|h))+$/;

/** A key differs from its default when anything — a stored value or the env — sets it. */
function changed(v: DaemonSetting): boolean {
  return v.source !== 'default';
}

function groupRank(group: string): number {
  const i = (GROUP_ORDER as readonly string[]).indexOf(group);
  return i === -1 ? GROUP_ORDER.length : i;
}

function byPinnedThenEnv(a: DaemonSetting, b: DaemonSetting): number {
  if (a.env === PINNED) return -1;
  if (b.env === PINNED) return 1;
  return a.env.localeCompare(b.env);
}

function matches(v: DaemonSetting, q: string): boolean {
  if (q === '') return true;
  return v.env.toLowerCase().includes(q) || v.description.toLowerCase().includes(q);
}

function useGroupLabel(): (group: string) => string {
  const { t } = useLingui();
  return (group: string): string => {
    switch (group) {
      case 'runs':
        return t`runs`;
      case 'models & effort': // i18n-ignore: wire value
        return t`models & effort`;
      case 'permissions':
        return t`permissions`;
      case 'verification':
        return t`verification`;
      case 'learning':
        return t`learning`;
      case 'notifications':
        return t`notifications`;
      case 'paths':
        return t`paths`;
      case 'network':
        return t`network`;
      case 'retention':
        return t`retention`;
      case 'resources':
        return t`resources`;
      default:
        return group;
    }
  };
}

/** The reason a value does not parse as its type, or null when it does. */
function useValidate(): (v: DaemonSetting, raw: string) => string | null {
  const { t } = useLingui();
  return (v: DaemonSetting, raw: string): string | null => {
    const s = raw.trim();
    if (s === '') return t`a value is required — use Reset to drop the stored one`;
    const off = s.toLowerCase() === 'off';
    switch (v.type) {
      case 'int':
        return off || /^-?\d+$/.test(s) ? null : t`must be a whole number`;
      case 'float':
        return off || (/^-?\d+(\.\d+)?$/.test(s) && Number.isFinite(Number(s))) ? null : t`must be a number`;
      case 'duration':
        return off || s === '0' || GO_DURATION.test(s) ? null : t`must be a duration such as 90s or 15m`;
      case 'bool':
        return ['on', 'off', '1', '0', 'true', 'false', 'yes', 'no'].includes(s.toLowerCase())
          ? null
          : t`must be on or off`;
      case 'enum':
        return off || v.enum.includes(s) ? null : t`must be one of: ${v.enum.join(', ')}`;
      default:
        return null;
    }
  };
}

function SettingSource({ value }: { value: DaemonSetting }): JSX.Element {
  const { t } = useLingui();
  const tone: SourceTone = value.source === 'stored' ? 'set' : value.source === 'env' ? 'inherited' : 'default';
  const label = value.source === 'stored' ? t`stored` : value.source === 'env' ? t`env` : t`default`;
  const title =
    value.source === 'stored'
      ? t`stored by the dashboard; overrides the environment`
      : value.source === 'env'
        ? t`from the daemon's environment`
        : t`the built-in default`;
  return (
    <SourceChip source={value.source} tone={tone} title={title}>
      {label}
    </SourceChip>
  );
}

function ReloadChip({ value }: { value: DaemonSetting }): JSX.Element {
  const { t } = useLingui();
  return (
    <span
      className={CHIP}
      data-reload={value.reload}
      title={value.reload === 'live' ? t`takes effect on its next read` : t`takes effect after a daemon restart`}
    >
      {value.reload === 'live' ? t`live` : t`restart`}
    </span>
  );
}

/** The value in force; a secret shows only whether it is set. */
function Effective({ value }: { value: DaemonSetting }): JSX.Element {
  const { t } = useLingui();
  if (value.secret) {
    return (
      <span data-testid="secret-state" className="font-mono text-[11px] text-ink-dim">
        {value.set ? t`set` : t`unset`}
      </span>
    );
  }
  return (
    <span className="font-mono text-[11px] break-all text-ink-dim">{value.effective === '' ? '—' : value.effective}</span>
  );
}

/** Why a key cannot be edited here, for the locked marker's tooltip. */
function useLockReason(): (v: DaemonSetting) => string {
  const { t } = useLingui();
  return (v: DaemonSetting): string =>
    v.secret
      ? t`A secret's value never leaves the daemon: set it in the daemon's environment.`
      : t`Binaries, paths, trust and credentials are set through the daemon's environment only, so a dashboard session cannot change what the daemon runs, where it writes or whom it trusts.`;
}

function Editor({
  value,
  inputId,
  onSaved,
}: {
  value: DaemonSetting;
  inputId: string;
  onSaved: (row: DaemonSetting) => void;
}): JSX.Element {
  const { t } = useLingui();
  const validate = useValidate();
  const choices = value.type === 'bool' ? ['on', 'off'] : value.type === 'enum' ? value.enum : null;
  const initial =
    choices !== null && !choices.includes(value.effective) && value.effective === ''
      ? (choices[0] ?? '')
      : value.effective;
  const [draft, setDraft] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const invalid = validate(value, draft);
  const hintId = `${inputId}-hint`;

  const run = (op: () => Promise<DaemonSetting>): void => {
    setBusy(true);
    setError(null);
    op()
      .then(onSaved)
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };

  const options = choices !== null && value.effective !== '' && !choices.includes(value.effective)
    ? [value.effective, ...choices]
    : choices;

  return (
    <div className="flex flex-col items-end gap-1">
      <form
        className="flex items-center gap-1.5"
        onSubmit={(e) => {
          e.preventDefault();
          if (invalid !== null) return;
          run(() => putDaemonSetting(value.env, draft.trim()));
        }}
      >
        {options !== null ? (
          <select
            id={inputId}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            className={FIELD}
            aria-describedby={invalid !== null || error !== null ? hintId : undefined}
          >
            {options.map((o) => (
              <option key={o} value={o}>
                {o}
              </option>
            ))}
          </select>
        ) : (
          <input
            id={inputId}
            type="text"
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            aria-invalid={invalid !== null || error !== null}
            aria-describedby={invalid !== null || error !== null ? hintId : undefined}
            className={`${FIELD} w-40`}
          />
        )}
        <button type="submit" className={BUTTON} disabled={busy || invalid !== null}>
          {t`Save`}
        </button>
        {value.source === 'stored' && (
          <button
            type="button"
            className={BUTTON}
            disabled={busy}
            onClick={() => run(() => deleteDaemonSetting(value.env))}
          >
            {t`Reset`}
          </button>
        )}
      </form>
      {(invalid !== null || error !== null) && (
        <div id={hintId} role={error !== null ? 'alert' : undefined} className="font-mono text-[11px] text-amber">
          {error ?? invalid}
        </div>
      )}
    </div>
  );
}

function DaemonRow({ value, onSaved }: { value: DaemonSetting; onSaved: (row: DaemonSetting) => void }): JSX.Element {
  const { t } = useLingui();
  const lockReason = useLockReason();
  const inputId = `daemon-setting-input-${value.env}`;
  const pool = value.poolKey !== '';
  const editable = value.editable && !value.secret && !pool;

  return (
    <div className="border-b border-line px-3 py-2 last:border-b-0" data-testid={`daemon-setting-${value.env}`}>
      <div className="flex flex-wrap items-start gap-x-3 gap-y-1">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            {editable ? (
              <label htmlFor={inputId} className="font-mono text-[11px] text-ink">
                {value.env}
              </label>
            ) : (
              <span className="font-mono text-[11px] text-ink">{value.env}</span>
            )}
            <span className="font-mono text-[10px] text-ink-faint">{value.type}</span>
            <Effective value={value} />
            <SettingSource value={value} />
            <ReloadChip value={value} />
            {value.pendingRestart && (
              <span className="shrink-0 rounded-full border border-amber/50 px-2 py-px font-mono text-[10px] text-amber">
                {t`pending restart`}
              </span>
            )}
          </div>
          {value.env === PINNED && (
            <div className="font-mono text-[11px] text-amber">{t`turns every quality gate off for all projects`}</div>
          )}
          {value.description !== '' && <div className="text-[12px] text-ink-dim">{value.description}</div>}
        </div>
        <div className="ml-auto">
          {pool ? (
            <Link to={RESOURCES_HREF} className="font-mono text-[11px] text-brand hover:underline">
              {t`edit on Resources`}
            </Link>
          ) : editable ? (
            <Editor value={value} inputId={inputId} onSaved={onSaved} />
          ) : (
            <span className="font-mono text-[11px] text-ink-faint" title={lockReason(value)}>
              <span aria-hidden="true">🔒 </span>
              {t`set via environment only`}
            </span>
          )}
        </div>
      </div>
    </div>
  );
}

function Group({
  group,
  rows,
  open,
  onToggle,
  onSaved,
}: {
  group: string;
  rows: DaemonSetting[];
  open: boolean;
  onToggle: () => void;
  onSaved: (row: DaemonSetting) => void;
}): JSX.Element {
  const label = useGroupLabel();
  const bodyId = useId();
  return (
    <div
      data-testid="daemon-settings-group"
      data-group={group}
      className="overflow-hidden rounded-xl border border-line bg-surface"
    >
      <button
        type="button"
        aria-expanded={open}
        aria-controls={bodyId}
        onClick={onToggle}
        className="flex w-full items-center gap-2 px-3 py-2 text-left font-mono text-[11px] text-ink hover:text-brand"
      >
        <span>{label(group)}</span>{' '}
        <span className="text-ink-faint">{rows.length}</span>
        <span aria-hidden="true" className="ml-auto text-ink-faint">
          {open ? '▾' : '▸'}
        </span>
      </button>
      {open && (
        <div id={bodyId} className="border-t border-line">
          {rows.map((v) => (
            // Keyed by the value in force: a row whose value changed starts fresh.
            <DaemonRow key={`${v.env}|${v.effective}|${v.source}`} value={v} onSaved={onSaved} />
          ))}
        </div>
      )}
    </div>
  );
}

function RestartBanner({ pending }: { pending: DaemonSetting[] }): JSX.Element {
  const names = pending.map((v) => v.env).join(', ');
  return (
    <div
      role="status"
      data-testid="daemon-restart-banner"
      className="flex flex-col gap-1 rounded-lg border border-amber/50 px-3 py-2 font-mono text-[11px] text-ink"
    >
      <div className="text-amber">
        <Trans>restart the daemon to apply the values written since it started:</Trans>
      </div>
      <div>{names}</div>
      <div className="flex flex-col gap-0.5 text-ink-dim">
        <span>
          <Trans>macOS (launchd):</Trans> <code className="text-ink">{RESTART_LAUNCHD}</code>
        </span>
        <span>
          <Trans>Linux (systemd):</Trans> <code className="text-ink">{RESTART_SYSTEMD}</code>
        </span>
      </div>
    </div>
  );
}

function ChangeLog({ changes }: { changes: DaemonSettingChange[] }): JSX.Element {
  const { t } = useLingui();
  const [open, setOpen] = useState(false);
  const bodyId = useId();
  return (
    <div className="flex flex-col gap-2">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={bodyId}
        onClick={() => setOpen((o) => !o)}
        className={`${BUTTON} self-start`}
      >
        {open ? t`hide change log (${changes.length})` : t`show change log (${changes.length})`}
      </button>
      {open && (
        <div id={bodyId}>
          <PoolChangeLog changes={changes} />
        </div>
      )}
    </div>
  );
}

function CatalogRow({ entry, scope }: { entry: SettingCatalogEntry; scope: 'project' | 'phase' }): JSX.Element {
  const { t } = useLingui();
  const project = scope === 'project';
  return (
    <tr className="border-b border-line last:border-b-0">
      <td className="px-3 py-1.5 align-top">
        <code>{entry.key}</code>
      </td>
      <td className="px-3 py-1.5 align-top text-ink-faint">{project ? t`project` : t`phase`}</td>
      <td className="px-3 py-1.5 align-top text-ink-faint">{entry.type}</td>
      <td className="px-3 py-1.5 align-top text-ink-faint">{entry.default === '' ? '—' : entry.default}</td>
      <td className="px-3 py-1.5 align-top font-sans text-[12px] text-ink-dim">{entry.description}</td>
      <td className="px-3 py-1.5 align-top">
        <Link to={project ? PROJECT_SETTINGS_HREF : PLAN_FORMAT_HREF} className="text-brand hover:underline">
          {project ? t`Project settings` : t`plan-format docs`}
        </Link>
      </td>
    </tr>
  );
}

function CatalogBlock({ catalog, error }: { catalog: SettingsCatalog | null; error: string | null }): JSX.Element {
  const { t } = useLingui();
  const TH = 'px-3 py-1.5 text-left font-normal text-ink-faint';
  return (
    <section data-testid="settings-catalog" className="flex flex-col gap-2" aria-label={t`Project and phase settings`}>
      <div className="font-mono text-[10px] tracking-[0.12em] text-ink-faint uppercase">{t`Project and phase settings`}</div>
      <p className="font-mono text-[11px] text-ink-dim">{t`override order: default → machine → project → phase`}</p>
      <p className="text-[12px] text-ink-dim">
        {t`Read-only here: a project's settings are edited in its Project settings, a phase's in its plan document's header rows.`}
      </p>
      {error !== null && (
        <div role="alert" className="font-mono text-[11px] text-amber">
          {error}
        </div>
      )}
      {catalog !== null && catalog.warnings.length > 0 && (
        <ul className="flex flex-col gap-1 font-mono text-[11px] text-amber">
          {catalog.warnings.map((w) => (
            <li key={w}>{w}</li>
          ))}
        </ul>
      )}
      {catalog !== null && catalog.project.length + catalog.phase.length > 0 && (
        <div className="overflow-x-auto rounded-xl border border-line bg-surface">
          <table className="w-full border-collapse font-mono text-[11px] text-ink">
            <thead>
              <tr className="border-b border-line text-[10px] tracking-wide uppercase">
                <th scope="col" className={TH}>
                  {t`key`}
                </th>
                <th scope="col" className={TH}>
                  {t`scope`}
                </th>
                <th scope="col" className={TH}>
                  {t`type`}
                </th>
                <th scope="col" className={TH}>
                  {t`default`}
                </th>
                <th scope="col" className={TH}>
                  {t`description`}
                </th>
                <th scope="col" className={TH}>
                  {t`edited in`}
                </th>
              </tr>
            </thead>
            <tbody>
              {catalog.project.map((e) => (
                <CatalogRow key={`project:${e.key}`} entry={e} scope="project" />
              ))}
              {catalog.phase.map((e) => (
                <CatalogRow key={`phase:${e.key}`} entry={e} scope="phase" />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

const errText = (e: unknown): string => (e instanceof Error ? e.message : String(e));

export function DaemonSettings(): JSX.Element {
  const { t } = useLingui();
  const [data, setData] = useState<DaemonSettingsPayload | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [log, setLog] = useState<DaemonSettingChange[]>([]);
  const [catalog, setCatalog] = useState<SettingsCatalog | null>(null);
  const [catalogError, setCatalogError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [changedOnly, setChangedOnly] = useState(false);
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());

  const loadLog = useCallback((): void => {
    fetchDaemonSettingsLog()
      .then(setLog)
      .catch(() => undefined);
  }, []);

  useEffect(() => {
    let live = true;
    fetchDaemonSettings()
      .then((d) => {
        if (!live) return;
        setData(d);
        // On by default when anything is changed: those are the rows worth reading first.
        setChangedOnly(d.values.some(changed));
      })
      .catch((e: unknown) => {
        if (live) setError(errText(e));
      });
    fetchSettingsCatalog()
      .then((c) => {
        if (live) setCatalog(c);
      })
      .catch((e: unknown) => {
        if (live) setCatalogError(errText(e));
      });
    loadLog();
    return () => {
      live = false;
    };
  }, [loadLog]);

  const onSaved = useCallback(
    (row: DaemonSetting): void => {
      setData((d) => (d === null ? d : { ...d, values: d.values.map((v) => (v.env === row.env ? row : v)) }));
      loadLog();
    },
    [loadLog],
  );

  const q = query.trim().toLowerCase();
  const groups = useMemo(() => {
    if (data === null) return [];
    const by = new Map<string, DaemonSetting[]>();
    for (const v of data.values) {
      if (changedOnly && !changed(v)) continue;
      if (!matches(v, q)) continue;
      const list = by.get(v.group) ?? [];
      list.push(v);
      by.set(v.group, list);
    }
    return [...by.entries()]
      .sort(([a], [b]) => groupRank(a) - groupRank(b) || a.localeCompare(b))
      .map(([group, rows]) => ({ group, rows: rows.sort(byPinnedThenEnv) }));
  }, [data, changedOnly, q]);

  const toggle = (group: string): void =>
    setOpen((prev) => {
      const next = new Set(prev);
      if (next.has(group)) next.delete(group);
      else next.add(group);
      return next;
    });

  const pending = data?.values.filter((v) => v.pendingRestart) ?? [];

  return (
    <div className="flex flex-col gap-3">
      {error !== null && (
        <div role="alert" className="font-mono text-[11px] text-amber">
          {t`daemon settings unavailable: ${error}`}
        </div>
      )}
      {data === null && error === null && <div className="font-mono text-[11px] text-ink-faint">{t`loading…`}</div>}
      {data !== null && (
        <>
          {pending.length > 0 && <RestartBanner pending={pending} />}
          {data.warnings.length > 0 && (
            <ul className="flex flex-col gap-1 font-mono text-[11px] text-amber">
              {data.warnings.map((w) => (
                <li key={w}>{w}</li>
              ))}
            </ul>
          )}
          <div className="flex flex-wrap items-center gap-3">
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              aria-label={t`search daemon settings`}
              placeholder={t`search by env name or description`}
              className={`${FIELD} w-72`}
            />
            <label className="flex items-center gap-1.5 font-mono text-[11px] text-ink-dim">
              <input type="checkbox" checked={changedOnly} onChange={(e) => setChangedOnly(e.target.checked)} />
              {t`changed from default only`}
            </label>
          </div>
          {groups.length === 0 ? (
            <div className="font-mono text-[11px] text-ink-faint">{t`no setting matches`}</div>
          ) : (
            <div className="flex flex-col gap-2">
              {groups.map(({ group, rows }) => (
                <Group
                  key={group}
                  group={group}
                  rows={rows}
                  // A search opens every group that still has a match.
                  open={q !== '' || open.has(group)}
                  onToggle={() => toggle(group)}
                  onSaved={onSaved}
                />
              ))}
            </div>
          )}
          <ChangeLog changes={log} />
        </>
      )}
      <CatalogBlock catalog={catalog} error={catalogError} />
    </div>
  );
}
