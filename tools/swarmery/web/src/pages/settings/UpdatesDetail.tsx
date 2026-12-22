// Settings → Updates: the versions of the desktop app and of the daemon, and a
// button for each when a newer release exists. The row is listed only inside the
// desktop app (Settings.tsx): the shell does the updating and asks for
// confirmation in its own dialog, so nothing here confirms again.

import { useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import { type PageAction, PageDetail, type PageKv } from '../../components/place/PageDetail';
import {
  type DesktopUpdateStatus,
  desktopUpdate,
  desktopUpdateStatus,
  isDesktop,
  onDesktopUpdates,
  type UpdateCause,
} from '../../lib/desktopBridge';

function useUpdateStatus(): { status: DesktopUpdateStatus | null; loaded: boolean; checking: boolean; check: () => void } {
  const [status, setStatus] = useState<DesktopUpdateStatus | null>(null);
  const [loaded, setLoaded] = useState(false);
  const [checking, setChecking] = useState(false);

  useEffect(() => {
    let disposed = false;
    const read = (): void => {
      void desktopUpdateStatus().then((next) => {
        if (disposed) return;
        setStatus(next);
        setLoaded(true);
      });
    };
    read();
    const stop = onDesktopUpdates(read);
    return () => {
      disposed = true;
      stop();
    };
  }, []);

  const check = useCallback(() => {
    setChecking(true);
    void desktopUpdateStatus(true).then((next) => {
      if (next !== null) setStatus(next);
      setChecking(false);
    });
  }, []);

  return { status, loaded, checking, check };
}

export function UpdatesDetail(): JSX.Element {
  const { t, i18n } = useLingui();
  const { status, loaded, checking, check } = useUpdateStatus();
  const frame = { kind: t`settings`, meta: t`updates`, title: t`Updates` };

  if (!isDesktop()) {
    return <PageDetail {...frame} lead={t`Updates are installed from the Swarmery desktop app.`} />;
  }
  if (!loaded) return <PageDetail {...frame} lead={t`reading versions…`} />;
  if (status === null) {
    return (
      <PageDetail
        {...frame}
        lead={t`This version of the desktop app cannot update itself. Download the latest one from the releases page.`}
      />
    );
  }

  const { app, daemon, busy, progress, error } = status;

  const causeText = (cause: UpdateCause): string => {
    switch (cause) {
      case 'network':
        return t`The release could not be downloaded. Check the internet connection and try again.`;
      case 'rate_limited':
        return t`GitHub is limiting requests. Wait a few minutes and try again.`;
      case 'verification':
        return t`The downloaded file failed verification, so nothing was installed.`;
      case 'no_systemd':
        return t`This WSL distribution runs without systemd, which the daemon's service needs.`;
      case 'service':
        return t`The daemon's service could not be registered. Run swarmery install in a terminal to see the error.`;
      case 'timeout':
        return t`The new daemon did not answer within a minute. Check it with swarmery status.`;
      case 'replace':
        return t`The new version could not be put in place. Move Swarmery to the Applications folder and try again.`;
    }
  };

  const version = (current: string, latest: string | null): Pick<PageKv, 'v' | 'tone'> =>
    latest === null
      ? { v: current === '' ? '—' : current }
      : { v: `${current} → ${latest}`, tone: 'brand' };

  const checkedAt =
    status.checkedAt === null
      ? '—'
      : new Date(status.checkedAt).toLocaleString(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' });

  const lead =
    busy === 'daemon'
      ? t`Updating the daemon…`
      : busy === 'app'
        ? progress === null
          ? t`Updating the app…`
          : t`Updating the app… ${progress}%`
        : app.latest !== null || daemon.latest !== null
          ? t`A new version is available.`
          : status.checkFailed || daemon.state === 'unknown'
            ? null
            : t`Everything that updates from releases is up to date.`;

  const actions: PageAction[] = [];
  if (daemon.latest !== null) {
    actions.push({
      key: 'daemon',
      label: t`Update daemon to ${daemon.latest}`,
      tone: 'brand',
      disabled: busy !== null,
      onClick: () => desktopUpdate('daemon'),
    });
  }
  if (app.latest !== null) {
    actions.push({
      key: 'app',
      label: app.action === 'open' ? t`Open the ${app.latest} release page` : t`Update app to ${app.latest}`,
      tone: 'brand',
      disabled: busy !== null,
      onClick: () => desktopUpdate('app'),
    });
  }
  actions.push({
    key: 'check',
    label: checking ? t`checking…` : t`Check now`,
    disabled: checking || busy !== null,
    onClick: check,
  });

  const paras: string[] = [];
  if (error !== null) paras.push(causeText(error.cause));
  if (status.checkFailed) paras.push(t`The releases list could not be read from GitHub.`);
  if (daemon.state === 'source') {
    paras.push(
      t`This daemon was built from source, so a release would replace it with other code. Update it in its checkout: git pull, then make install.`,
    );
  }

  return (
    <PageDetail
      {...frame}
      lead={lead}
      kv={[
        { k: t`desktop app`, ...version(app.version, app.latest) },
        { k: t`daemon`, ...version(daemon.version, daemon.latest) },
        { k: t`last checked`, v: checkedAt },
      ]}
      paras={paras}
      actions={actions}
    />
  );
}
