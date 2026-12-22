// @vitest-environment jsdom
//
// Settings → Updates: which buttons each status offers, and that a source-built
// daemon is never offered a release.

import { act, cleanup, fireEvent, render, screen } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { DesktopUpdateStatus } from '../../lib/desktopBridge';
import { UpdatesDetail } from './UpdatesDetail';

const IDLE: DesktopUpdateStatus = {
  app: { version: '0.1.0', latest: null, action: 'none' },
  daemon: { version: '0.2.3', latest: null, state: 'up_to_date' },
  checkedAt: '2026-12-22T10:00:00Z',
  checkFailed: false,
  busy: null,
  progress: null,
  error: null,
};

function installShell(initial: DesktopUpdateStatus | null) {
  const state = { status: initial, onChange: (): void => undefined };
  const invoke = vi.fn(async (cmd: string) => (cmd === 'update_status' || cmd === 'update_check' ? state.status : undefined));
  const listen = vi.fn(async (_event: string, cb: (e: { payload: unknown }) => void) => {
    state.onChange = () => cb({ payload: null });
    return () => undefined;
  });
  (window as unknown as Record<string, unknown>).__TAURI__ = { core: { invoke }, event: { listen } };
  return { invoke, state };
}

function show(): void {
  render(
    <MemoryRouter>
      <UpdatesDetail />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  delete (window as unknown as Record<string, unknown>).__TAURI__;
});

describe('UpdatesDetail', () => {
  it('points a browser at the desktop app', () => {
    show();
    expect(screen.getByText(/installed from the Swarmery desktop app/)).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
  });

  it('says so when the app is too old to update itself', async () => {
    installShell(null);
    show();
    expect(await screen.findByText(/cannot update itself/)).toBeTruthy();
  });

  it('offers only a check when everything is current', async () => {
    const { invoke } = installShell(IDLE);
    show();
    expect(await screen.findByText(/is up to date/)).toBeTruthy();
    expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(['Check now']);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Check now' }));
    });
    expect(invoke.mock.calls.map((c) => c[0])).toContain('update_check');
  });

  it('offers each update and asks the shell for it', async () => {
    const { invoke } = installShell({
      ...IDLE,
      app: { version: '0.1.0', latest: '0.2.0', action: 'install' },
      daemon: { version: '0.2.3', latest: '0.2.4', state: 'available' },
    });
    show();
    fireEvent.click(await screen.findByRole('button', { name: 'Update daemon to 0.2.4' }));
    fireEvent.click(screen.getByRole('button', { name: 'Update app to 0.2.0' }));
    expect(invoke.mock.calls.map((c) => c[0])).toEqual(['update_status', 'update_daemon', 'update_app']);
    expect(screen.getByText('0.2.3 → 0.2.4')).toBeTruthy();
  });

  it('opens the release page when the app cannot install it', async () => {
    installShell({ ...IDLE, app: { version: '0.1.0', latest: '0.2.0', action: 'open' } });
    show();
    expect(await screen.findByRole('button', { name: 'Open the 0.2.0 release page' })).toBeTruthy();
  });

  it('explains a source-built daemon instead of offering a release', async () => {
    installShell({ ...IDLE, daemon: { version: '0.2.3-5-g41157a8', latest: null, state: 'source' } });
    show();
    expect(await screen.findByText(/built from source/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Update daemon/ })).toBeNull();
  });

  it('follows progress and then shows why it failed', async () => {
    const { state } = installShell({
      ...IDLE,
      app: { version: '0.1.0', latest: '0.2.0', action: 'install' },
      busy: 'app',
      progress: 40,
    });
    show();
    expect(await screen.findByText('Updating the app… 40%')).toBeTruthy();
    expect((screen.getByRole('button', { name: 'Update app to 0.2.0' }) as HTMLButtonElement).disabled).toBe(true);
    state.status = { ...IDLE, error: { part: 'app', cause: 'verification' } };
    await act(async () => state.onChange());
    expect(screen.getByText(/failed verification/)).toBeTruthy();
  });
});
