// "app 0.1.1 · daemon v0.2.3+41157a8" in the desktop app, the daemon alone in a
// browser: a bare number does not say which of the two it belongs to.

import { useLingui } from '@lingui/react/macro';
import type { HealthResponse } from '../api/types';
import { useAppVersion } from '../lib/appVersion';
import { versionLabel, versionTitle } from '../lib/health';

export function VersionLabel({
  health,
  className = '',
  stacked = false,
}: {
  health: HealthResponse;
  className?: string;
  /** One version per line: the sidebar is too narrow for both. */
  stacked?: boolean;
}): JSX.Element {
  const { t } = useLingui();
  const app = useAppVersion();
  const daemon = versionLabel(health);
  const line = stacked ? 'block truncate' : '';
  return (
    <span className={className} title={versionTitle(health)}>
      {typeof app === 'string' && (
        <>
          <span className={line}>{t`app ${app}`}</span>
          {!stacked && ' · '}
        </>
      )}
      <span className={line}>{t`daemon ${daemon}`}</span>
    </span>
  );
}
