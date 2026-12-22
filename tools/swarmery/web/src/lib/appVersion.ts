// The version of the desktop app the page runs in. It is numbered apart from the
// daemon's (lib/health.ts), so wherever a version is shown, both are named.

import { useEffect, useState } from 'react';
import { desktopUpdateStatus, isDesktop } from './desktopBridge';

/**
 * `undefined` in a browser and until the app has answered; `null` in an app too
 * old to say. Read once: updating the app restarts it and loads the page again.
 */
export function useAppVersion(): string | null | undefined {
  const [version, setVersion] = useState<string | null | undefined>(undefined);

  useEffect(() => {
    if (!isDesktop()) return undefined;
    let disposed = false;
    void desktopUpdateStatus().then((status) => {
      if (!disposed) setVersion(status?.app.version ?? null);
    });
    return () => {
      disposed = true;
    };
  }, []);

  return version;
}
