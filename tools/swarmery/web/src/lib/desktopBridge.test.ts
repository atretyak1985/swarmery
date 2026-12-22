// Plan 097-desktop-app, phase 3 (SC-5, SC-7, SC-8): the bridge is a no-op in a
// browser, sends only checked messages inside the app, never carries a secret,
// and is the one file in src/ that names the shell's global.

import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  desktopCloseNotification,
  desktopDashboardLocked,
  desktopNotify,
  desktopOverlayTitlebar,
  desktopSetLocale,
  desktopUpdate,
  desktopUpdateStatus,
  isAppRoute,
  isDesktop,
  NAVIGATE_EVENT,
  onDesktopNavigate,
  onDesktopUpdates,
  UPDATES_EVENT,
  TITLEBAR_CLASS,
} from './desktopBridge';

type Listener = (e: { payload: unknown }) => void;

function installShell() {
  const invoke = vi.fn(async () => undefined);
  const listeners = new Map<string, Listener>();
  const unlisten = vi.fn();
  const listen = vi.fn(async (event: string, cb: Listener) => {
    listeners.set(event, cb);
    return unlisten;
  });
  (window as unknown as Record<string, unknown>).__TAURI__ = { core: { invoke }, event: { listen } };
  return { invoke, listen, listeners, unlisten };
}

afterEach(() => {
  delete (window as unknown as Record<string, unknown>).__TAURI__;
});

describe('in a browser', () => {
  it('has no update status', async () => {
    expect(await desktopUpdateStatus()).toBeNull();
    expect(() => {
      desktopUpdate('app');
      onDesktopUpdates(() => {})();
    }).not.toThrow();
  });

  it('is not the desktop app and every call is a no-op', () => {
    expect(isDesktop()).toBe(false);
    expect(desktopNotify({ tag: 'approval:1', title: 't', body: '', route: '/needs-you' })).toBe(false);
    expect(() => {
      desktopCloseNotification('approval:1');
      desktopDashboardLocked();
      desktopSetLocale('uk');
    }).not.toThrow();
    const stop = onDesktopNavigate(() => {});
    expect(typeof stop).toBe('function');
    stop();
  });
});

describe('inside the app', () => {
  let shell: ReturnType<typeof installShell>;
  beforeEach(() => {
    shell = installShell();
  });

  it('detects the shell', () => {
    expect(isDesktop()).toBe(true);
  });

  it('sends a checked notification', () => {
    expect(
      desktopNotify({ tag: 'approval:42', title: 'Approval needed: Bash', body: 'request #42', route: '/needs-you?tab=approvals' }),
    ).toBe(true);
    expect(shell.invoke).toHaveBeenCalledWith('notify', {
      tag: 'approval:42',
      title: 'Approval needed: Bash',
      body: 'request #42',
      route: '/needs-you?tab=approvals',
    });
  });

  it('refuses what the shell would refuse', () => {
    expect(desktopNotify({ tag: 'bad tag', title: 't', body: '', route: '/' })).toBe(false);
    expect(desktopNotify({ tag: 'a', title: '', body: '', route: '/' })).toBe(false);
    expect(desktopNotify({ tag: 'a', title: 't', body: '', route: '//evil.example' })).toBe(false);
    expect(desktopNotify({ tag: 'a', title: 't', body: '', route: 'https://evil.example' })).toBe(false);
    desktopSetLocale('de');
    desktopCloseNotification('x y');
    expect(shell.invoke).not.toHaveBeenCalled();
  });

  it('clips title and body to the contract limits', () => {
    desktopNotify({ tag: 'a', title: 'x'.repeat(300), body: 'y'.repeat(900), route: '/' });
    const args = shell.invoke.mock.calls[0]?.[1] as { title: string; body: string };
    expect(args.title).toHaveLength(200);
    expect(args.body).toHaveLength(500);
  });

  it('sends the lock signal, the locale and a close with no secret in any payload', () => {
    desktopDashboardLocked();
    desktopSetLocale('uk');
    desktopCloseNotification('approval:42');
    expect(shell.invoke.mock.calls.map((c) => c[0])).toEqual(['dashboard_locked', 'set_locale', 'close_notification']);
    // SC-7: no ticket, session or link token crosses the bridge.
    for (const call of shell.invoke.mock.calls) {
      const text = JSON.stringify(call);
      expect(text).not.toMatch(/swarmery-unlock|ticket|session|token/i);
    }
  });

  it('asks for updates without passing the shell any argument', async () => {
    await desktopUpdateStatus();
    await desktopUpdateStatus(true);
    desktopUpdate('app');
    desktopUpdate('daemon');
    expect(shell.invoke.mock.calls.map((c) => c.filter((a) => a !== undefined))).toEqual([
      ['update_status'],
      ['update_check'],
      ['update_app'],
      ['update_daemon'],
    ]);
  });

  it('reads an app that does not know the update commands as "no status"', async () => {
    shell.invoke.mockRejectedValueOnce(new Error('command update_status not found'));
    expect(await desktopUpdateStatus()).toBeNull();
  });

  it('reports update changes until unsubscribed', async () => {
    const onChange = vi.fn();
    const stop = onDesktopUpdates(onChange);
    await vi.waitFor(() => expect(shell.listeners.has(UPDATES_EVENT)).toBe(true));
    shell.listeners.get(UPDATES_EVENT)!({ payload: null });
    expect(onChange).toHaveBeenCalledTimes(1);
    await Promise.resolve();
    stop();
    expect(shell.unlisten).toHaveBeenCalled();
  });

  it('follows navigate events to in-app routes only', async () => {
    const go = vi.fn();
    const stop = onDesktopNavigate(go);
    await vi.waitFor(() => expect(shell.listeners.has(NAVIGATE_EVENT)).toBe(true));
    const fire = shell.listeners.get(NAVIGATE_EVENT)!;
    fire({ payload: { route: '/needs-you' } });
    fire({ payload: { route: 'https://evil.example' } });
    fire({ payload: { route: '//evil.example' } });
    fire({ payload: null });
    expect(go.mock.calls).toEqual([['/needs-you']]);
    await Promise.resolve();
    stop();
    expect(shell.unlisten).toHaveBeenCalled();
  });
});

describe('title bar', () => {
  const root = document.documentElement;
  afterEach(() => root.classList.remove(TITLEBAR_CLASS));

  it('keeps the layout in a browser', async () => {
    await desktopOverlayTitlebar();
    expect(root.classList.contains(TITLEBAR_CLASS)).toBe(false);
  });

  it('makes room for the window buttons only when the shell overlaid the bar', async () => {
    const { invoke } = installShell();
    invoke.mockResolvedValueOnce(false as never);
    await desktopOverlayTitlebar();
    expect(root.classList.contains(TITLEBAR_CLASS)).toBe(false);
    invoke.mockRejectedValueOnce(new Error('command overlay_titlebar not found'));
    await desktopOverlayTitlebar();
    expect(root.classList.contains(TITLEBAR_CLASS)).toBe(false);
    invoke.mockResolvedValueOnce(true as never);
    await desktopOverlayTitlebar();
    expect(invoke).toHaveBeenLastCalledWith('overlay_titlebar');
    expect(root.classList.contains(TITLEBAR_CLASS)).toBe(true);
  });
});

describe('isAppRoute', () => {
  it('matches the shell rule', () => {
    expect(isAppRoute('/')).toBe(true);
    expect(isAppRoute('/sessions/12')).toBe(true);
    expect(isAppRoute('/needs-you?tab=approvals')).toBe(true);
    expect(isAppRoute('')).toBe(false);
    expect(isAppRoute('needs-you')).toBe(false);
    expect(isAppRoute('//x')).toBe(false);
    expect(isAppRoute('/\\x')).toBe(false);
    expect(isAppRoute('/a://b')).toBe(false);
    expect(isAppRoute('/a\nb')).toBe(false);
    expect(isAppRoute(`/${'a'.repeat(512)}`)).toBe(false);
  });
});

describe('source scan', () => {
  const SRC = join(dirname(fileURLToPath(import.meta.url)), '..');
  const SOURCE = /\.(ts|tsx|js|jsx|mjs)$/;
  const TEST = /\.test\.[jt]sx?$/;
  function files(dir: string): string[] {
    return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
      const p = join(dir, e.name);
      if (e.isDirectory()) return files(p);
      return SOURCE.test(e.name) && !TEST.test(e.name) ? [p] : [];
    });
  }

  it('only lib/desktopBridge.ts names the shell global', () => {
    const offenders = files(SRC)
      .map((f) => relative(SRC, f).split(sep).join('/'))
      .filter((rel) => rel !== 'lib/desktopBridge.ts')
      .filter((rel) => /__TAURI|@tauri-apps/.test(readFileSync(join(SRC, rel), 'utf8')));
    expect(offenders).toEqual([]);
  });
});
