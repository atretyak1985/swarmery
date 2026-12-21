// Plan 097-desktop-app, phase 3 (SC-6, SC-8, SC-18, SC-19, SC-20): how the
// dashboard uses the desktop bridge. Inside the app: notifications go to the
// shell (never Web Notifications), a resolved approval takes its notification
// down, a refused session sends `dashboard_locked` instead of raising the
// banner, a language switch reaches the shell. In a browser nothing changes.

import { act, render } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { WSMessage } from '../api/types';

let deliver: ((msg: WSMessage) => void) | null = null;
vi.mock('./ws', () => ({
  useLiveUpdates: (onMessage: (msg: WSMessage) => void) => {
    deliver = onMessage;
  },
}));

import {
  isLockedNoticeShown,
  reportSocketRefused,
  resetDashboardSessionForTests,
} from './dashboardSession';
import { permissionState, requestPermission, useBrowserNotifications, type NotifyPrefs } from './notifications';

type Listener = (e: { payload: unknown }) => void;
let invoke: ReturnType<typeof vi.fn>;
let listeners: Map<string, Listener>;

function installShell(): void {
  invoke = vi.fn(async () => undefined);
  listeners = new Map();
  const listen = vi.fn(async (event: string, cb: Listener) => {
    listeners.set(event, cb);
    return () => listeners.delete(event);
  });
  (window as unknown as Record<string, unknown>).__TAURI__ = { core: { invoke }, event: { listen } };
}

const ALL_ON: NotifyPrefs = { approvalRequested: true, sessionFinished: true, sessionError: true };

let path = '';
function Where(): null {
  path = useLocation().pathname + useLocation().search;
  return null;
}
function Harness({ prefs }: { prefs: NotifyPrefs }): JSX.Element {
  useBrowserNotifications(prefs);
  return <Where />;
}
function mount(prefs: NotifyPrefs = ALL_ON) {
  return render(
    <MemoryRouter initialEntries={['/']}>
      <Routes>
        <Route path="*" element={<Harness prefs={prefs} />} />
      </Routes>
    </MemoryRouter>,
  );
}

const approval = (status: string): WSMessage =>
  ({ type: 'permission_requested', payload: { id: 42, toolName: 'Bash', status } }) as unknown as WSMessage;

afterEach(() => {
  delete (window as unknown as Record<string, unknown>).__TAURI__;
  deliver = null;
  resetDashboardSessionForTests();
  vi.unstubAllGlobals();
});

describe('inside the desktop app', () => {
  beforeEach(installShell);

  it('sends an approval to the shell, not to Web Notifications', () => {
    const ctor = vi.fn();
    vi.stubGlobal('Notification', ctor);
    mount();
    act(() => deliver?.(approval('pending')));
    expect(ctor).not.toHaveBeenCalled();
    expect(invoke).toHaveBeenCalledWith('notify', {
      tag: 'approval:42',
      title: expect.stringContaining('Bash'),
      body: expect.any(String),
      route: '/needs-you?tab=approvals',
    });
  });

  it('respects the dashboard toggle (off → nothing)', () => {
    mount({ approvalRequested: false, sessionFinished: false, sessionError: false });
    act(() => deliver?.(approval('pending')));
    expect(invoke.mock.calls.filter((c) => c[0] === 'notify')).toEqual([]);
  });

  it('takes the approval notification down once resolved elsewhere', () => {
    mount();
    act(() => deliver?.({ type: 'permission_resolved', payload: { id: 42 } } as unknown as WSMessage));
    expect(invoke).toHaveBeenCalledWith('close_notification', { tag: 'approval:42' });
  });

  it('routes a finished session to its page', () => {
    mount();
    const s = (status: string) =>
      ({ type: 'session_updated', payload: { id: 9, status, projectSlug: 'p', projectName: 'P', title: null } }) as unknown as WSMessage;
    act(() => {
      deliver?.({ ...s('active'), type: 'session_started' } as WSMessage);
      deliver?.(s('completed'));
    });
    expect(invoke).toHaveBeenCalledWith('notify', expect.objectContaining({ tag: 'session:9', route: '/sessions/9' }));
  });

  it('follows a navigate event from the shell without a reload', async () => {
    mount();
    await vi.waitFor(() => expect(listeners.has('swarmery://navigate')).toBe(true));
    act(() => listeners.get('swarmery://navigate')?.({ payload: { route: '/needs-you?tab=approvals' } }));
    expect(path).toBe('/needs-you?tab=approvals');
  });

  it('treats permission as the shell’s', async () => {
    expect(permissionState()).toBe('granted');
    await expect(requestPermission()).resolves.toBe(true);
  });

  it('asks the shell to unlock instead of raising the banner (SC-6)', () => {
    reportSocketRefused(true);
    expect(isLockedNoticeShown()).toBe(false);
    expect(invoke).toHaveBeenCalledWith('dashboard_locked', undefined);
  });

  it('tells the shell the language the operator picks (SC-20)', async () => {
    const { setLocale } = await import('../i18n/locale');
    await setLocale('uk');
    expect(invoke).toHaveBeenCalledWith('set_locale', { locale: 'uk' });
    await setLocale('en');
  });
});

describe('in a browser (SC-8)', () => {
  it('raises the locked banner as before', () => {
    reportSocketRefused(true);
    expect(isLockedNoticeShown()).toBe(true);
  });

  it('fires a Web Notification for a hidden tab as before', () => {
    const instances: unknown[] = [];
    class FakeNotification {
      static permission = 'granted';
      onclick: (() => void) | null = null;
      onclose: (() => void) | null = null;
      constructor(...args: unknown[]) {
        instances.push(args);
      }
      close(): void {}
    }
    vi.stubGlobal('Notification', FakeNotification);
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    mount();
    act(() => deliver?.(approval('pending')));
    expect(instances).toHaveLength(1);
    hidden.mockRestore();
  });
});
