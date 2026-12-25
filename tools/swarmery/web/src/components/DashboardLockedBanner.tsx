// Global "dashboard locked" banner. The daemon takes a write from this page,
// and opens its live and terminal sockets, only with a dashboard session; when
// it refuses one (401 `dashboard_locked`, or a socket refused with no session
// to offer — lib/dashboardSession.ts), this says why and how to unlock: open
// the dashboard through `swarmery open` or the notch menu, which hands the
// page a one-shot unlock ticket. The Unlock button asks the daemon to do the
// former itself: an unlocked dashboard opens in a new tab of the default
// browser, and this tab picks the session up from the shared storage.
//
// Mounted under the header in both shells, like AccountReadyBanner. Renders
// nothing until the first refusal; dismissable, and the next refusal shows it
// again. The shown/dismissed state lives in lib/dashboardSession.ts, so it
// survives a switch between the shells.

import { Trans, useLingui } from '@lingui/react/macro';
import { useState, useSyncExternalStore } from 'react';
import {
  type UnlockRequestResult,
  dismissLockedNotice,
  isLockedNoticeShown,
  onDashboardLocked,
  requestUnlock,
} from '../lib/dashboardSession';

export function DashboardLockedBanner(): JSX.Element | null {
  const { t } = useLingui();
  const locked = useSyncExternalStore(onDashboardLocked, isLockedNoticeShown);
  const [asking, setAsking] = useState(false);
  const [result, setResult] = useState<UnlockRequestResult | null>(null);

  const unlock = (): void => {
    setAsking(true);
    setResult(null);
    void requestUnlock().then((r) => {
      setAsking(false);
      setResult(r);
    });
  };

  if (!locked) return null;
  return (
    <div
      role="alert"
      className="border-b border-brand/40 bg-brand-bg px-4 py-2.5 desk:px-6"
      data-testid="dashboard-locked-banner"
    >
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[11px]">
        <span className="font-semibold text-brand">
          <Trans>dashboard locked</Trans>
        </span>
        <span className="text-ink-2">
          <Trans>
            Changes and the terminal need an unlocked dashboard. Run{' '}
            <code className="text-ink">swarmery open</code> in a terminal, or choose{' '}
            <span className="text-ink">Open dashboard</span> in the notch menu.
          </Trans>
        </span>
        {result !== null && (
          <span role="status" className={result === 'failed' ? 'text-red' : 'text-ink-dim'}>
            {result === 'failed' ? (
              <Trans>
                The daemon could not open a browser. Run <code className="text-ink">swarmery open</code> yourself.
              </Trans>
            ) : (
              <Trans>An unlocked dashboard opened in a new tab of your default browser.</Trans>
            )}
          </span>
        )}
        <button
          type="button"
          onClick={unlock}
          disabled={asking}
          className="ml-auto min-h-6 rounded-md border border-brand bg-surface px-2.5 py-0.5 font-mono text-[11px] font-semibold text-brand transition-colors hover:bg-surface2 disabled:opacity-50"
        >
          {asking ? <Trans>opening…</Trans> : <Trans>Unlock</Trans>}
        </button>
        <button
          type="button"
          onClick={dismissLockedNotice}
          aria-label={t`Dismiss the dashboard locked notice`}
          className="min-h-6 rounded-md border border-line-strong px-2 py-0.5 font-mono text-[11px] text-ink-2 transition-colors hover:bg-surface2"
        >
          <Trans>dismiss</Trans>
        </button>
      </div>
    </div>
  );
}
