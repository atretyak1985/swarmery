// The state of a source-built daemon's update (api/daemonUpdate.ts), and the
// wait for its restart: the new daemon serves a new page, so once /api/health
// reports another build the page loads again.

import { useCallback, useEffect, useState } from 'react';
import { fetchHealth } from '../../api';
import { type DaemonUpdate, checkDaemonUpdate, fetchDaemonUpdate, startDaemonUpdate } from '../../api/daemonUpdate';

const POLL_MS = 3_000;
/** Opening the page reads main again when the last look is older than this. */
const STALE_MS = 60 * 60 * 1_000;

/** Whether this daemon is one that updates from source at all. */
export function fromSource(update: DaemonUpdate | null): update is DaemonUpdate {
  return update !== null && update.state !== 'unsupported' && update.state !== 'release';
}

function isStale(update: DaemonUpdate): boolean {
  return update.checkedAt === null || Date.now() - Date.parse(update.checkedAt) > STALE_MS;
}

export function useSourceUpdate(reload: () => void): {
  update: DaemonUpdate | null;
  loaded: boolean;
  /** The state could not be read: a locked dashboard, or no answer. */
  failed: boolean;
  checking: boolean;
  load: () => void;
  check: () => void;
  start: () => void;
} {
  const [update, setUpdate] = useState<DaemonUpdate | null>(null);
  const [loaded, setLoaded] = useState(false);
  const [failed, setFailed] = useState(false);
  const [checking, setChecking] = useState(false);

  const check = useCallback(() => {
    setChecking(true);
    checkDaemonUpdate()
      .then(setUpdate)
      .catch(() => setUpdate((prev) => (prev === null ? prev : { ...prev, checkFailed: true })))
      .finally(() => setChecking(false));
  }, []);

  const load = useCallback(() => {
    fetchDaemonUpdate()
      .then((next) => {
        setFailed(false);
        setUpdate(next);
        if (fromSource(next) && !next.running && isStale(next)) check();
      })
      .catch(() => setFailed(true))
      .finally(() => setLoaded(true));
  }, [check]);
  useEffect(load, [load]);

  const running = update?.running ?? false;
  useEffect(() => {
    if (!running) return undefined;
    let disposed = false;
    let before: string | null = null;
    const poll = async (): Promise<void> => {
      try {
        const { build = '' } = await fetchHealth();
        if (disposed) return;
        before ??= build;
        if (build !== before) {
          reload();
          return;
        }
        const next = await fetchDaemonUpdate();
        if (!disposed) setUpdate(next);
      } catch {
        // The daemon is restarting: ask again.
      }
    };
    void poll();
    const timer = setInterval(() => void poll(), POLL_MS);
    return () => {
      disposed = true;
      clearInterval(timer);
    };
  }, [running, reload]);

  const start = useCallback(() => {
    // A refusal means the state moved on: show the current one.
    startDaemonUpdate()
      .catch(() => fetchDaemonUpdate())
      .then(setUpdate)
      .catch(() => undefined);
  }, []);

  return { update, loaded, failed, checking, load, check, start };
}
