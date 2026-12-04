// Resources tab (Settings → Resources): everything the shared resource pool
// knows, on one page — the pool at one instant (PoolUsage), the settings that
// size it (PoolSettingsEditor) and their change log (PoolChangeLog).
//
// Refresh: the pool status is polled every POLL_MS while the tab is mounted;
// settings, the log and the preset are read on mount and again after a write
// only. No WebSocket event drives this tab.

import { Trans } from '@lingui/react/macro';
import { useCallback, useEffect, useState, type ReactNode } from 'react';
import {
  type PoolRecommended,
  type PoolSettingChange,
  type PoolSettings,
  type ResourcePoolStatus,
  fetchPoolRecommended,
  fetchPoolSettings,
  fetchPoolSettingsLog,
  fetchResourcePool,
} from '../../api/resourcePool';
import { ErrorBox } from '../../components/ui';
import { PoolChangeLog } from './PoolChangeLog';
import { PoolSettingsEditor } from './PoolSettingsEditor';
import { PoolUsage } from './PoolUsage';

/** How often the pool status is re-read while the tab is open. */
export const POLL_MS = 5_000;

/** Rows of the change log read at once. */
const LOG_LIMIT = 50;

function Heading({ children }: { children: ReactNode }): JSX.Element {
  return (
    <h3 className="mt-[18px] mb-2 font-mono text-[10px] leading-[normal] font-normal tracking-[0.12em] text-ink-faint uppercase">
      {children}
    </h3>
  );
}

function Loading({ children }: { children: ReactNode }): JSX.Element {
  return (
    <div className="rounded-xl border border-line bg-surface px-3.5 py-4 font-mono text-[11.5px] text-ink-dim">
      {children}
    </div>
  );
}

/** A fetch's state: the last good value and the last error, kept apart so a
 * failed poll does not blank what was already on screen. */
interface Loaded<T> {
  data: T | null;
  error: string | null;
}

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

export function ResourcePoolPanel(): JSX.Element {
  const [pool, setPool] = useState<Loaded<ResourcePoolStatus>>({ data: null, error: null });
  const [settings, setSettings] = useState<Loaded<PoolSettings>>({ data: null, error: null });
  const [log, setLog] = useState<Loaded<PoolSettingChange[]>>({ data: null, error: null });
  const [recommended, setRecommended] = useState<PoolRecommended | null>(null);

  const loadPool = useCallback(async (): Promise<void> => {
    try {
      const data = await fetchResourcePool();
      setPool({ data, error: null });
    } catch (e) {
      setPool((prev) => ({ data: prev.data, error: errText(e) }));
    }
  }, []);

  const loadSettings = useCallback(async (): Promise<void> => {
    await Promise.all([
      fetchPoolSettings()
        .then((data) => setSettings({ data, error: null }))
        .catch((e: unknown) => setSettings((prev) => ({ data: prev.data, error: errText(e) }))),
      fetchPoolSettingsLog(LOG_LIMIT)
        .then((data) => setLog({ data, error: null }))
        .catch((e: unknown) => setLog((prev) => ({ data: prev.data, error: errText(e) }))),
      // The preset only gates a button: when it cannot be read the button stays disabled.
      fetchPoolRecommended()
        .then(setRecommended)
        .catch(() => setRecommended(null)),
    ]);
  }, []);

  /** After a write: settings, the log, the preset and the pool all move. */
  const refetchAll = useCallback(async (): Promise<void> => {
    await Promise.all([loadSettings(), loadPool()]);
  }, [loadSettings, loadPool]);

  useEffect(() => {
    void loadSettings();
    void loadPool();
    const timer = setInterval(() => void loadPool(), POLL_MS);
    return () => clearInterval(timer);
  }, [loadPool, loadSettings]);

  return (
    <div className="flex flex-col">
      <Heading>
        <Trans>pool</Trans>
      </Heading>
      {pool.error !== null && <ErrorBox message={pool.error} onRetry={() => void loadPool()} />}
      {pool.data !== null ? (
        <PoolUsage pool={pool.data} />
      ) : (
        pool.error === null && (
          <Loading>
            <Trans>loading the pool…</Trans>
          </Loading>
        )
      )}

      <Heading>
        <Trans>settings</Trans>
      </Heading>
      {settings.error !== null && <ErrorBox message={settings.error} onRetry={() => void loadSettings()} />}
      {settings.data !== null ? (
        <PoolSettingsEditor settings={settings.data} recommended={recommended} onChanged={refetchAll} />
      ) : (
        settings.error === null && (
          <Loading>
            <Trans>loading the settings…</Trans>
          </Loading>
        )
      )}

      <Heading>
        <Trans>history</Trans>
      </Heading>
      {log.error !== null && <ErrorBox message={log.error} onRetry={() => void loadSettings()} />}
      {log.data !== null && <PoolChangeLog changes={log.data} />}
    </div>
  );
}
