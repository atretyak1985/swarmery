// Settings → Updates: the versions of the desktop app and of the daemon, and a
// button for each when there is something newer.
//
// Releases are installed by the desktop app, which asks for confirmation in its
// own dialog. A daemon built from source updates itself from main
// (api/daemonUpdate.ts), in a browser as well, and is confirmed here.

import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import type { DaemonUpdate } from '../../api/daemonUpdate';
import { type PageAction, PageDetail, type PageKv } from '../../components/place/PageDetail';
import {
  type DesktopUpdateStatus,
  desktopUpdate,
  desktopUpdateStatus,
  isDesktop,
  onDesktopUpdates,
  type UpdateCause,
} from '../../lib/desktopBridge';
import { ConfirmDialog } from '../../components/ui';
import { useHealth, versionLabel } from '../../lib/health';
import { fromSource, useSourceUpdate } from './useSourceUpdate';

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

function reloadPage(): void {
  window.location.reload();
}

export function UpdatesDetail({ reload = reloadPage }: { reload?: () => void }): JSX.Element {
  const { t, i18n } = useLingui();
  const shell = useUpdateStatus();
  const source = useSourceUpdate(reload);
  const { health } = useHealth();
  const [confirming, setConfirming] = useState(false);
  const frame = { kind: t`settings`, meta: t`updates`, title: t`Updates` };

  const desktop = isDesktop();
  const src = fromSource(source.update) ? source.update : null;
  const status = shell.status;

  if (!source.loaded || (desktop && !shell.loaded)) return <PageDetail {...frame} lead={t`reading versions…`} />;
  const appTooOld = t`This version of the desktop app cannot update itself. Download the latest one from the releases page.`;
  if (source.failed && status === null) {
    return (
      <PageDetail
        {...frame}
        lead={t`The update status could not be read. If the dashboard is locked, unlock it and try again.`}
        actions={[{ key: 'retry', label: t`retry`, onClick: source.load }]}
      />
    );
  }
  if (src === null && status === null) {
    return (
      <PageDetail
        {...frame}
        lead={desktop ? appTooOld : t`Updates are installed from the Swarmery desktop app.`}
      />
    );
  }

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

  const sourceCauseText = (cause: NonNullable<DaemonUpdate['cause']>, log: string): string => {
    switch (cause) {
      case 'network':
        return t`The new code could not be downloaded, so nothing changed. Details: ${log}`;
      case 'build':
        return t`The new version did not install, and the daemon keeps running as it was. Details: ${log}`;
      case 'restart':
        return t`The new version was installed, but the daemon did not restart. Details: ${log}`;
    }
  };

  const version = (current: string, latest: string | null): Pick<PageKv, 'v' | 'tone'> =>
    latest === null
      ? { v: current === '' ? '—' : current }
      : { v: `${current} → ${latest}`, tone: 'brand' };

  const commits = src?.state === 'available' ? src.commits : 0;
  const daemonVersion = src !== null && health !== null ? versionLabel(health) : (status?.daemon.version ?? '');
  const busy = src?.running === true || (status !== null && status.busy !== null);
  const checking = shell.checking || source.checking;
  const checked = src !== null ? src.checkedAt : (status?.checkedAt ?? null);
  const checkedAt =
    checked === null ? '—' : new Date(checked).toLocaleString(i18n.locale, { dateStyle: 'medium', timeStyle: 'short' });

  const leadText = (): string | null => {
    if (src?.running === true) {
      return t`Updating the daemon: it builds the new version, then restarts. This takes a few minutes, and the page reloads by itself.`;
    }
    if (status?.busy === 'daemon') return t`Updating the daemon…`;
    if (status?.busy === 'app') {
      const { progress } = status;
      return progress === null ? t`Updating the app…` : t`Updating the app… ${progress}%`;
    }
    if (commits > 0 || (status !== null && (status.app.latest !== null || status.daemon.latest !== null))) {
      return t`A new version is available.`;
    }
    const known = src !== null ? src.state === 'up_to_date' && !src.checkFailed : status?.daemon.state !== 'unknown';
    if (!known || status?.checkFailed === true) return null;
    if (status?.daemon.state === 'source' && src === null) return t`Everything that updates from releases is up to date.`;
    return t`Everything is up to date.`;
  };

  const actions: PageAction[] = [];
  if (src !== null && commits > 0) {
    actions.push({
      key: 'source',
      label: t`Update daemon (new commits: ${commits})`,
      tone: 'brand',
      disabled: busy,
      onClick: () => setConfirming(true),
    });
  }
  if (status !== null && status.daemon.latest !== null) {
    actions.push({
      key: 'daemon',
      label: t`Update daemon to ${status.daemon.latest}`,
      tone: 'brand',
      disabled: busy,
      onClick: () => desktopUpdate('daemon'),
    });
  }
  if (status !== null && status.app.latest !== null) {
    actions.push({
      key: 'app',
      label:
        status.app.action === 'open'
          ? t`Open the ${status.app.latest} release page`
          : t`Update app to ${status.app.latest}`,
      tone: 'brand',
      disabled: busy,
      onClick: () => desktopUpdate('app'),
    });
  }
  actions.push({
    key: 'check',
    label: checking ? t`checking…` : t`Check now`,
    disabled: checking || busy,
    onClick: () => {
      if (status !== null) shell.check();
      if (src !== null) source.check();
    },
  });

  const paras: string[] = [];
  if (status !== null && status.error !== null) paras.push(causeText(status.error.cause));
  if (src !== null && src.cause !== null) paras.push(sourceCauseText(src.cause, src.logPath));
  if (status?.checkFailed === true) paras.push(t`The releases list could not be read from GitHub.`);
  if (src?.checkFailed === true) paras.push(t`The newest code could not be read from GitHub.`);
  if (desktop && status === null) paras.push(appTooOld);
  if (src?.state === 'own_code') {
    paras.push(
      t`This daemon runs code that is not in main, so updating it from here would drop that code. Update it in its checkout: git pull, then make install.`,
    );
  } else if (src === null && status?.daemon.state === 'source') {
    paras.push(
      t`This daemon was built from source, so a release would replace it with other code. Update it in its checkout: git pull, then make install.`,
    );
  }

  return (
    <>
      <PageDetail
        {...frame}
        lead={leadText()}
        kv={[
          ...(status !== null ? [{ k: t`desktop app`, ...version(status.app.version, status.app.latest) }] : []),
          { k: t`daemon`, ...version(daemonVersion, status?.daemon.latest ?? null) },
          { k: t`last checked`, v: checkedAt },
        ]}
        paras={paras}
        {...(commits > 0 && src !== null
          ? {
              rowsTitle: t`new in main`,
              rows: src.subjects.map((subject, i) => ({ key: String(i), glyph: '·', label: subject })),
            }
          : {})}
        actions={actions}
      />
      <ConfirmDialog
        open={confirming}
        title={t`Update the daemon?`}
        confirmLabel={t`Update and restart`}
        onConfirm={() => {
          setConfirming(false);
          source.start();
        }}
        onCancel={() => setConfirming(false)}
      >
        <p>
          <Trans>
            The daemon is rebuilt from main and restarts. The restart closes terminals opened in the dashboard and can
            interrupt agents. Your checkout is not touched.
          </Trans>
        </p>
        {src !== null && src.activeRuns > 0 && (
          <p className="mt-2 text-amber">{t`Agent runs working now: ${src.activeRuns}. Better to wait for them.`}</p>
        )}
      </ConfirmDialog>
    </>
  );
}
