// The notch companion's switch on Settings → This machine. No row at all on a
// machine without the notch, or while its state cannot be read.

import { useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import { type NotchStatus, fetchNotch, setNotchEnabled } from '../../api/notch';
import type { PageToggle } from '../../components/place/PageDetail';

export function useNotchToggle(): PageToggle[] {
  const { t } = useLingui();
  const [status, setStatus] = useState<NotchStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let disposed = false;
    fetchNotch()
      .then((next) => {
        if (!disposed) setStatus(next);
      })
      .catch(() => undefined);
    return () => {
      disposed = true;
    };
  }, []);

  const change = useCallback((next: boolean) => {
    setBusy(true);
    setFailed(false);
    setNotchEnabled(next)
      .then(setStatus)
      .catch(() => {
        setFailed(true);
        // The switch may have half happened: show what is true now.
        return fetchNotch().then(setStatus);
      })
      .catch(() => undefined)
      .finally(() => setBusy(false));
  }, []);

  if (status === null || !status.installed) return [];
  return [
    {
      key: 'notch',
      label: t`Notch widget`,
      hint: failed
        ? t`the notch could not be switched — try again`
        : t`The tab at the edge of the screen that opens when something needs you. Off stops it now and keeps it off after a restart.`,
      // A notch closed with its own Quit reads as off, so one click brings it back.
      on: status.enabled && status.running,
      disabled: busy,
      onChange: change,
    },
  ];
}
