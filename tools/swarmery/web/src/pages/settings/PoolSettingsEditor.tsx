// The pool settings editor (Settings → Resources): one row per value the daemon
// reports — whatever `values[]` holds, in its order — with where the value in
// force comes from, its bounds on this machine, a Save (PUT) and, for a stored
// value only, a Reset (DELETE). A refused write is shown on its own row and
// leaves every other row as it was. Above the rows, the recommended preset.

import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import {
  PoolSettingError,
  type PoolRecommended,
  type PoolSettings,
  type PoolSettingSource,
  type PoolSettingValue,
  applyPoolRecommended,
  deletePoolSetting,
  putPoolSetting,
} from '../../api/resourcePool';
import { Card, fmtMb } from './PoolUsage';

const BUTTON =
  'rounded-md border border-line-strong px-2.5 py-1 font-mono text-[11px] text-ink hover:border-brand hover:text-brand disabled:cursor-not-allowed disabled:opacity-45 disabled:hover:border-line-strong disabled:hover:text-ink';

function badgeClass(source: PoolSettingSource): string {
  switch (source) {
    case 'stored':
      return 'border-brand/40 text-brand';
    case 'env':
      return 'border-line-strong text-ink-dim';
    default:
      return 'border-line text-ink-faint';
  }
}

function SourceBadge({ value }: { value: PoolSettingValue }): JSX.Element {
  const { t } = useLingui();
  const label =
    value.source === 'stored'
      ? t`stored`
      : value.source === 'env'
        ? t`env ${value.envVar}`
        : t`default`;
  return (
    <span
      data-testid="source-badge"
      data-source={value.source}
      className={`shrink-0 rounded-full border px-2 py-px font-mono text-[10px] whitespace-nowrap ${badgeClass(value.source)}`}
    >
      {label}
    </span>
  );
}

/** "1–10 workers": a value's bounds on this machine. */
function bounds(min: string, max: string, unit: string): string {
  const range = `${min}–${max}`;
  return unit === '' ? range : `${range} ${unit}`;
}

/** The message a refused write leaves on its row. */
function refusalText(err: unknown, key: string): string {
  if (err instanceof PoolSettingError) {
    const k = err.key !== '' ? err.key : key;
    if (err.min !== '' || err.max !== '') return `${k}: ${err.error} (${bounds(err.min, err.max, err.unit)})`;
    return `${k}: ${err.error}`;
  }
  return err instanceof Error ? err.message : String(err);
}

function SettingRow({ value, onChanged }: { value: PoolSettingValue; onChanged: () => Promise<void> }): JSX.Element {
  const { t } = useLingui();
  const [draft, setDraft] = useState(value.effective);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const inputId = `pool-setting-${value.key}`;

  const run = (op: () => Promise<unknown>): void => {
    setBusy(true);
    setError(null);
    op()
      .then(() => onChanged())
      .catch((e: unknown) => setError(refusalText(e, value.key)))
      .finally(() => setBusy(false));
  };

  return (
    <div className="border-b border-line px-3 py-2 last:border-b-0" data-testid={`setting-${value.key}`}>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <label htmlFor={inputId} className="font-mono text-[11px] text-ink">
          {value.key}
        </label>
        <span className="font-mono text-[11px] text-ink-dim">= {value.effective}</span>
        <SourceBadge value={value} />
        <span className="font-mono text-[10px] text-ink-faint">{bounds(value.min, value.max, value.unit)}</span>
        <form
          className="ml-auto flex items-center gap-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            run(() => putPoolSetting(value.key, draft.trim()));
          }}
        >
          <input
            id={inputId}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            aria-invalid={error !== null}
            className="w-28 rounded-md border border-line-strong bg-transparent px-2 py-1 font-mono text-[11px] text-ink"
          />
          <button type="submit" className={BUTTON} disabled={busy}>
            {t`Save`}
          </button>
          {value.source === 'stored' && (
            <button
              type="button"
              className={BUTTON}
              disabled={busy}
              onClick={() => run(() => deletePoolSetting(value.key))}
            >
              {t`Reset`}
            </button>
          )}
        </form>
      </div>
      {error !== null && (
        <div role="alert" className="mt-1 font-mono text-[11px] text-amber">
          {error}
        </div>
      )}
    </div>
  );
}

function PresetButton({
  settings,
  recommended,
  onChanged,
}: {
  settings: PoolSettings;
  recommended: PoolRecommended | null;
  onChanged: () => Promise<void>;
}): JSX.Element {
  const { t } = useLingui();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const differs = recommended?.differs ?? [];
  const current = (key: string): string => settings.values.find((v) => v.key === key)?.effective ?? '—';

  const apply = (): void => {
    setBusy(true);
    setError(null);
    applyPoolRecommended()
      .then(async () => {
        setConfirming(false);
        await onChanged();
      })
      .catch((e: unknown) => setError(refusalText(e, '')))
      .finally(() => setBusy(false));
  };

  return (
    <div className="flex flex-col gap-2 px-3 py-2">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className={BUTTON}
          disabled={differs.length === 0 || busy}
          onClick={() => setConfirming(true)}
        >
          {t`Apply recommended preset`}
        </button>
        {differs.length === 0 && (
          <span className="font-mono text-[10px] text-ink-faint">{t`every value already matches the preset`}</span>
        )}
      </div>
      {confirming && (
        <div
          role="group"
          aria-label={t`confirm the recommended preset`}
          className="rounded-lg border border-dashed border-line-strong px-3 py-2"
        >
          <div className="mb-1 font-mono text-[11px] text-ink-dim">
            <Trans>the preset changes these values:</Trans>
          </div>
          <ul className="mb-2 font-mono text-[11px] text-ink">
            {differs.map((k) => (
              <li key={k} data-testid="preset-diff">
                {k}: {current(k)} → {recommended?.values[k] ?? '—'}
              </li>
            ))}
          </ul>
          <div className="flex gap-1.5">
            <button type="button" className={BUTTON} disabled={busy} onClick={apply}>
              {t`Apply`}
            </button>
            <button type="button" className={BUTTON} disabled={busy} onClick={() => setConfirming(false)}>
              {t`Cancel`}
            </button>
          </div>
        </div>
      )}
      {error !== null && (
        <div role="alert" className="font-mono text-[11px] text-amber">
          {error}
        </div>
      )}
    </div>
  );
}

export function PoolSettingsEditor({
  settings,
  recommended,
  onChanged,
}: {
  settings: PoolSettings;
  recommended: PoolRecommended | null;
  onChanged: () => Promise<void>;
}): JSX.Element {
  const { t } = useLingui();
  const { numCPU, ramMb } = settings.machine;
  return (
    <div className="flex flex-col gap-3">
      <div className="font-mono text-[11px] text-ink-dim" data-testid="pool-machine">
        {t`this machine: ${numCPU} CPUs · ${fmtMb(ramMb)} RAM`}
      </div>
      {settings.warnings.length > 0 && (
        <ul className="flex flex-col gap-1 font-mono text-[11px] text-amber">
          {settings.warnings.map((w) => (
            <li key={w}>{w}</li>
          ))}
        </ul>
      )}
      <Card title={<Trans>recommended preset</Trans>}>
        <PresetButton settings={settings} recommended={recommended} onChanged={onChanged} />
      </Card>
      <Card title={<Trans>values</Trans>}>
        {settings.values.map((v) => (
          // Keyed by the value in force: a row whose value changed starts fresh,
          // every other row keeps its draft and its error.
          <SettingRow key={`${v.key}|${v.effective}|${v.source}`} value={v} onChanged={onChanged} />
        ))}
      </Card>
    </div>
  );
}
