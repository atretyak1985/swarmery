// @vitest-environment jsdom
//
// Settings → Updates: which buttons each status offers, that a source-built
// daemon is never offered a release, and that it is rebuilt from main only after
// a confirmation, in a browser as well.

import { act, cleanup, fireEvent, render, screen } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchHealth } from '../../api';
import { type DaemonUpdate, checkDaemonUpdate, fetchDaemonUpdate, startDaemonUpdate } from '../../api/daemonUpdate';
import type { DesktopUpdateStatus } from '../../lib/desktopBridge';
import { UpdatesDetail } from './UpdatesDetail';

vi.mock('../../api', () => ({ MOCK: false, fetchHealth: vi.fn() }));
vi.mock('../../api/daemonUpdate', () => ({
  fetchDaemonUpdate: vi.fn(),
  checkDaemonUpdate: vi.fn(),
  startDaemonUpdate: vi.fn(),
}));

const SOURCE: DaemonUpdate = {
  state: 'up_to_date',
  commits: 0,
  subjects: [],
  checkedAt: new Date().toISOString(),
  checkFailed: false,
  running: false,
  cause: null,
  logPath: '/home/u/.swarmery/logs/update.log',
  activeRuns: 0,
};
const AVAILABLE: DaemonUpdate = { ...SOURCE, state: 'available', commits: 2, subjects: ['feat: one', 'fix: two'] };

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

function show(reload: () => void = () => undefined): void {
  render(
    <MemoryRouter>
      <UpdatesDetail reload={reload} />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(fetchDaemonUpdate).mockResolvedValue({ ...SOURCE, state: 'unsupported' });
  vi.mocked(fetchHealth).mockResolvedValue({ version: '0.2.3', build: '0.2.3-5-g41157a8' } as never);
});

afterEach(() => {
  cleanup();
  delete (window as unknown as Record<string, unknown>).__TAURI__;
});

describe('UpdatesDetail', () => {
  it('points a browser at the desktop app', async () => {
    show();
    expect(await screen.findByText(/installed from the Swarmery desktop app/)).toBeTruthy();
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

describe('a daemon built from source', () => {
  it('updates from a browser, after a confirmation', async () => {
    vi.mocked(fetchDaemonUpdate).mockResolvedValue({ ...AVAILABLE, activeRuns: 3 });
    vi.mocked(startDaemonUpdate).mockImplementation(async () => {
      vi.mocked(fetchDaemonUpdate).mockResolvedValue({ ...AVAILABLE, running: true });
      return { ...AVAILABLE, running: true };
    });
    show();
    const button = await screen.findByRole('button', { name: 'Update daemon (new commits: 2)' });
    expect(screen.getByText('feat: one')).toBeTruthy();
    expect(screen.getByText('v0.2.3+41157a8')).toBeTruthy();

    fireEvent.click(button);
    expect(screen.getByText(/Agent runs working now: 3/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'cancel' }));
    expect(startDaemonUpdate).not.toHaveBeenCalled();

    fireEvent.click(button);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Update and restart' }));
    });
    expect(startDaemonUpdate).toHaveBeenCalledTimes(1);
    expect(screen.getByText(/Updating the daemon: it builds/)).toBeTruthy();
    expect((screen.getByRole('button', { name: /^Update daemon/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('loads the page again once another build answers', async () => {
    vi.useFakeTimers();
    try {
      vi.mocked(fetchDaemonUpdate).mockResolvedValue({ ...AVAILABLE, running: true });
      const reload = vi.fn();
      show(reload);
      await act(async () => vi.advanceTimersByTimeAsync(3_100));
      expect(reload).not.toHaveBeenCalled();
      vi.mocked(fetchHealth).mockRejectedValue(new Error('restarting'));
      await act(async () => vi.advanceTimersByTimeAsync(3_000));
      expect(reload).not.toHaveBeenCalled();
      vi.mocked(fetchHealth).mockResolvedValue({ version: '0.2.3', build: '0.2.3-7-gaaaaaaa' } as never);
      await act(async () => vi.advanceTimersByTimeAsync(3_000));
      expect(reload).toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it('asks to unlock when the state cannot be read, and reads it again', async () => {
    vi.mocked(fetchDaemonUpdate).mockRejectedValueOnce(new Error('401')).mockResolvedValue(AVAILABLE);
    show();
    fireEvent.click(await screen.findByRole('button', { name: 'retry' }));
    expect(await screen.findByRole('button', { name: /^Update daemon/ })).toBeTruthy();
  });

  it('says why an update failed and where the log is', async () => {
    vi.mocked(fetchDaemonUpdate).mockResolvedValue({ ...AVAILABLE, cause: 'build' });
    show();
    expect(await screen.findByText(/keeps running as it was.*update\.log/)).toBeTruthy();
  });

  it('offers nothing when its code is not in main', async () => {
    vi.mocked(fetchDaemonUpdate).mockResolvedValue({ ...SOURCE, state: 'own_code' });
    show();
    expect(await screen.findByText(/would drop that code/)).toBeTruthy();
    expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(['Check now']);
  });

  it('reads main when the last look is old or never happened', async () => {
    vi.mocked(fetchDaemonUpdate).mockResolvedValue({ ...SOURCE, state: 'unknown', checkedAt: null });
    vi.mocked(checkDaemonUpdate).mockResolvedValue(AVAILABLE);
    show();
    expect(await screen.findByRole('button', { name: /^Update daemon/ })).toBeTruthy();
    expect(checkDaemonUpdate).toHaveBeenCalledTimes(1);
  });

  it('stands beside the app update inside the desktop app', async () => {
    installShell({
      ...IDLE,
      app: { version: '0.1.0', latest: '0.2.0', action: 'install' },
      daemon: { version: '0.2.3-5-g41157a8', latest: null, state: 'source' },
    });
    vi.mocked(fetchDaemonUpdate).mockResolvedValue(AVAILABLE);
    show();
    expect(await screen.findByRole('button', { name: 'Update app to 0.2.0' })).toBeTruthy();
    expect(screen.getByRole('button', { name: /^Update daemon/ })).toBeTruthy();
    expect(screen.queryByText(/a release would replace it/)).toBeNull();
  });
});
