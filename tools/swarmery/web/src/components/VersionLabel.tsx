// "app 0.1.1 · daemon v0.2.3+41157a8" in the desktop app, the daemon alone in a
// browser: a bare number does not say which of the two it belongs to.

import { useLingui } from '@lingui/react/macro';
import type { HealthResponse } from '../api/types';
import { useAppVersion } from '../lib/appVersion';
import { versionLabel, versionTitle } from '../lib/health';

export function VersionLabel({
  health,
  className = '',
}: {
  health: HealthResponse;
  className?: string;
}): JSX.Element {
  const { t } = useLingui();
  const app = useAppVersion();
  const daemon = versionLabel(health);
  return (
    <span className={className} title={versionTitle(health)}>
      {typeof app === 'string' && (
        <>
          <span>{t`app ${app}`}</span>
          {' · '}
        </>
      )}
      <span>{t`daemon ${daemon}`}</span>
    </span>
  );
}
