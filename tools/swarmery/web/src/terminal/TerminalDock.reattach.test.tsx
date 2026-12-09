// Dock terminal reattach UI (terminal-dock-webstorm phase 5): a tab's hello
// frame is saved as its ptyId; closing a tab with × ends the PTY on the
// server (DELETE), but a plain unmount (reload, remount) never does; the
// "Background terminals" menu lists PTYs no open tab already owns; the
// too-many overlay shows the live session list and lets the operator close
// one from there.

import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen } from '../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DockTermSession } from '../api/types';
import type { TermStatus } from './XTerm';
import type { TermCloseKind } from './closeReason';

type OnStatus = (s: TermStatus, closed?: TermCloseKind) => void;
interface Mount {
  id: string;
  ptyId: string | undefined;
  onStatus: OnStatus;
  onHello: (id: string) => void;
}
const mounts: Mount[] = [];

vi.mock('./XTerm', async () => {
  const { forwardRef, useEffect, useImperativeHandle } = await import('react');
  return {
    XTerm: forwardRef<
      unknown,
      { cwd?: string; ptyId?: string; onStatus?: OnStatus; onHello?: (id: string) => void }
    >(function FakeXTerm({ cwd, ptyId, onStatus, onHello }, ref) {
      useImperativeHandle(ref, () => ({ clear: () => undefined, fit: () => undefined, send: () => undefined }));
      useEffect(() => {
        if (onStatus && onHello) mounts.push({ id: cwd ?? '', ptyId, onStatus, onHello });
        // eslint-disable-next-line react-hooks/exhaustive-deps
      }, []);
      return <div data-testid="xterm" />;
    }),
  };
});

const apiMock = vi.hoisted(() => ({
  listDockTermSessions: vi.fn<(cwdPrefix: string) => Promise<DockTermSession[]>>(),
  deleteDockTermSession: vi.fn<(id: string) => Promise<void>>(),
}));
vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  listDockTermSessions: apiMock.listDockTermSessions,
  deleteDockTermSession: apiMock.deleteDockTermSession,
}));

import { TerminalDock, type DockState, type TermTab } from './TerminalDock';
import { migrateDock } from './layout';

const PROJECT = '/tmp/project';

function dockWith(tabs: Partial<TermTab>[]): DockState {
  return migrateDock({
    open: true,
    tabs: tabs.map((t, i) => ({ id: `t${i + 1}`, label: `shell ${i + 1}`, cwd: PROJECT, ...t })),
    activeId: tabs.length > 0 ? 't1' : null,
  });
}

function StatefulDock({ initial }: { initial: DockState }): JSX.Element {
  const [state, setState] = useState(initial);
  return (
    <>
      <TerminalDock projectSlug="proj" projectPath={PROJECT} state={state} onChange={setState} />
      <span data-testid="tab-count">{state.tabs.length}</span>
      <span data-testid="pty-ids">{state.tabs.map((t) => t.ptyId ?? '-').join(',')}</span>
    </>
  );
}

/**
 * Waits until the (lazy-loaded) fake XTerm has run its mount effect, not just
 * rendered: its div can reach the DOM — which is all findByTestId waits for —
 * before React flushes the passive effect that records the mount. On a loaded
 * CI runner that gap let `mounts[0]?.onHello(...)` hit an empty array and
 * silently do nothing.
 */
async function xtermMounted(count = 1): Promise<void> {
  await screen.findByTestId('xterm');
  await vi.waitFor(() => expect(mounts.length).toBeGreaterThanOrEqual(count));
}

beforeEach(() => {
  mounts.length = 0;
  apiMock.listDockTermSessions.mockReset().mockResolvedValue([]);
  apiMock.deleteDockTermSession.mockReset().mockResolvedValue(undefined);
});
afterEach(cleanup);

describe('hello saves ptyId on the tab', () => {
  it('stores the id onto the dock state once the hello frame names it', async () => {
    render(<StatefulDock initial={dockWith([{}])} />);
    await xtermMounted();
    expect(screen.getByTestId('pty-ids').textContent).toBe('-');

    act(() => mounts[0]?.onHello('pty-1'));
    expect(screen.getByTestId('pty-ids').textContent).toBe('pty-1');
  });
});

describe('a restored tab reattaches rather than starting a new PTY', () => {
  it('passes the saved ptyId straight to XTerm on mount', async () => {
    render(<StatefulDock initial={dockWith([{ ptyId: 'pty-9' }])} />);
    await xtermMounted();
    expect(mounts[0]?.ptyId).toBe('pty-9');
  });
});

describe('closing a tab (×)', () => {
  it('deletes the PTY on the server, then removes the tab', async () => {
    render(<StatefulDock initial={dockWith([{ ptyId: 'pty-1' }])} />);
    await xtermMounted();

    fireEvent.click(screen.getByRole('button', { name: 'close shell 1' }));

    expect(apiMock.deleteDockTermSession).toHaveBeenCalledWith('pty-1');
    expect(screen.getByTestId('tab-count').textContent).toBe('0');
  });

  it('never deletes a tab that has not received a hello yet', async () => {
    render(<StatefulDock initial={dockWith([{}])} />);
    await xtermMounted();

    fireEvent.click(screen.getByRole('button', { name: 'close shell 1' }));
    expect(apiMock.deleteDockTermSession).not.toHaveBeenCalled();
  });

  it('a plain unmount (reload/navigation) never calls DELETE', async () => {
    const { unmount } = render(<StatefulDock initial={dockWith([{ ptyId: 'pty-1' }])} />);
    await xtermMounted();

    unmount();
    expect(apiMock.deleteDockTermSession).not.toHaveBeenCalled();
  });
});

describe('background terminals', () => {
  const SESSIONS: DockTermSession[] = [
    { id: 'pty-open', cwd: '/tmp/project', startedAt: '2026-01-01T00:00:00Z', attached: true },
    {
      id: 'pty-bg',
      cwd: '/tmp/project/sub',
      label: 'worker',
      foreground: 'claude',
      startedAt: '2026-01-01T00:00:00Z',
      attached: false,
      detachedAt: new Date(Date.now() - 5 * 60_000).toISOString(),
    },
  ];

  it('lists only the PTYs no open tab already owns, with Attach and Close', async () => {
    apiMock.listDockTermSessions.mockResolvedValue(SESSIONS);
    render(<StatefulDock initial={dockWith([{ ptyId: 'pty-open' }])} />);
    await xtermMounted();
    await vi.waitFor(() => expect(apiMock.listDockTermSessions).toHaveBeenCalledWith(PROJECT));

    fireEvent.click(screen.getByRole('button', { name: 'background terminals' }));
    const list = await screen.findByRole('list');
    expect(list.textContent).toContain('worker');
    expect(list.textContent).not.toContain('pty-open');

    fireEvent.click(screen.getByRole('button', { name: 'attach to worker' }));
    expect(screen.getByTestId('tab-count').textContent).toBe('2');
    expect(screen.getByTestId('pty-ids').textContent).toContain('pty-bg');
  });

  it('closes a background terminal without touching any open tab', async () => {
    apiMock.listDockTermSessions.mockResolvedValue(SESSIONS);
    render(<StatefulDock initial={dockWith([{ ptyId: 'pty-open' }])} />);
    await xtermMounted();
    await vi.waitFor(() => expect(apiMock.listDockTermSessions).toHaveBeenCalled());

    fireEvent.click(screen.getByRole('button', { name: 'background terminals' }));
    await screen.findByRole('list');
    fireEvent.click(screen.getByRole('button', { name: 'close worker' }));

    expect(apiMock.deleteDockTermSession).toHaveBeenCalledWith('pty-bg');
    expect(screen.getByTestId('tab-count').textContent).toBe('1');
  });
});

describe('too-many overlay', () => {
  it('renders the live session list and closes one from a Close button', async () => {
    const FULL: DockTermSession[] = Array.from({ length: 5 }, (_, i) => ({
      id: `pty-${i}`,
      cwd: `/tmp/project/${i}`,
      startedAt: '2026-01-01T00:00:00Z',
      attached: true,
    }));
    apiMock.listDockTermSessions.mockResolvedValue(FULL);
    render(<StatefulDock initial={dockWith([{}])} />);
    await xtermMounted();

    act(() => mounts[0]?.onStatus('closed', 'too-many'));
    expect(screen.getByRole('status').textContent).toContain('Too many terminals are open');

    const list = await screen.findByRole('list');
    expect(list.querySelectorAll('li')).toHaveLength(5);

    // None of these fixture sessions carries a label or foreground, so every
    // row shows the generic "shell" fallback — close the first one. They are
    // all attached (in use), so Close takes a confirming second click.
    fireEvent.click(screen.getAllByRole('button', { name: 'close shell' })[0]);
    expect(apiMock.deleteDockTermSession).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'confirm close shell' }));
    expect(apiMock.deleteDockTermSession).toHaveBeenCalledWith('pty-0');

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await vi.waitFor(() => expect(mounts).toHaveLength(2));
  });

  // The cap is daemon-wide: when OTHER projects hold the slots, a list
  // filtered to this project would say "no terminals" and leave nothing to
  // close (live verification S5, 2026-12-01).
  const DAEMON_WIDE: DockTermSession[] = [
    {
      id: 'pty-own-bg',
      cwd: PROJECT,
      label: 'mine',
      startedAt: '2026-01-01T00:00:00Z',
      attached: false,
      detachedAt: new Date(Date.now() - 60_000).toISOString(),
      project: 'proj',
      projectPath: PROJECT,
    },
    ...['alpha', 'alpha', 'beta', 'beta'].map((name, i) => ({
      id: `pty-${name}-${i}`,
      cwd: `/tmp/${name}`,
      label: `${name}-${i}`,
      startedAt: '2026-01-01T00:00:00Z',
      attached: true,
      project: name,
      projectPath: `/tmp/${name}`,
    })),
  ];

  it('lists every project’s sessions, each labelled with its project', async () => {
    apiMock.listDockTermSessions.mockImplementation(async (prefix) => (prefix === '' ? DAEMON_WIDE : []));
    render(<StatefulDock initial={dockWith([{}])} />);
    await xtermMounted();

    act(() => mounts[0]?.onStatus('closed', 'too-many'));
    await vi.waitFor(() => expect(apiMock.listDockTermSessions).toHaveBeenCalledWith(''));
    const rows = await vi.waitFor(() => {
      const items = screen.getByRole('list').querySelectorAll('li');
      expect(items).toHaveLength(5);
      return items;
    });
    const projects = Array.from(rows).map((li) => li.querySelector('[data-testid="term-session-project"]')?.textContent);
    expect(projects.map((p) => p?.replace(/\s·\s*$/, ''))).toEqual(['proj', 'alpha', 'alpha', 'beta', 'beta']);

    // Another project's slot can be freed from here (it is in use: two clicks).
    fireEvent.click(screen.getByRole('button', { name: 'close beta-3' }));
    fireEvent.click(screen.getByRole('button', { name: 'confirm close beta-3' }));
    expect(apiMock.deleteDockTermSession).toHaveBeenCalledWith('pty-beta-3');
  });

  it('offers Attach only for this project’s PTYs, never another project’s', async () => {
    apiMock.listDockTermSessions.mockImplementation(async (prefix) => (prefix === '' ? DAEMON_WIDE : []));
    render(<StatefulDock initial={dockWith([{}])} />);
    await xtermMounted();

    act(() => mounts[0]?.onStatus('closed', 'too-many'));
    await screen.findByRole('button', { name: 'attach to mine' });
    expect(screen.queryByRole('button', { name: 'attach to alpha-1' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'attach to beta-3' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'attach to mine' }));
    expect(screen.getByTestId('tab-count').textContent).toBe('2');
    expect(screen.getByTestId('pty-ids').textContent).toContain('pty-own-bg');
  });

  it('refetches the list after a Close, so a row never stays stale', async () => {
    const stale: DockTermSession[] = [
      {
        id: 'pty-a',
        cwd: '/tmp/alpha',
        label: 'taken',
        startedAt: '2026-01-01T00:00:00Z',
        attached: false,
        detachedAt: new Date(Date.now() - 60_000).toISOString(),
        project: 'alpha',
        projectPath: '/tmp/alpha',
      },
      {
        id: 'pty-b',
        cwd: '/tmp/beta',
        label: 'victim',
        startedAt: '2026-01-01T00:00:00Z',
        attached: true,
        project: 'beta',
        projectPath: '/tmp/beta',
      },
    ];
    // After the Close: pty-b is gone, and pty-a was reattached from another tab.
    const fresh: DockTermSession[] = [{ ...stale[0], attached: true, detachedAt: undefined }];
    apiMock.listDockTermSessions.mockImplementation(async (prefix) => (prefix === '' ? stale : []));
    render(<StatefulDock initial={dockWith([{}])} />);
    await xtermMounted();

    act(() => mounts[0]?.onStatus('closed', 'too-many'));
    await vi.waitFor(() => expect(screen.getByRole('list').textContent).toContain('detached'));

    apiMock.listDockTermSessions.mockImplementation(async (prefix) => (prefix === '' ? fresh : []));
    const callsBefore = apiMock.listDockTermSessions.mock.calls.length;
    fireEvent.click(screen.getByRole('button', { name: 'close victim' }));
    fireEvent.click(screen.getByRole('button', { name: 'confirm close victim' }));

    await vi.waitFor(() => expect(apiMock.listDockTermSessions.mock.calls.length).toBeGreaterThan(callsBefore));
    await vi.waitFor(() => {
      const list = screen.getByRole('list');
      expect(list.querySelectorAll('li')).toHaveLength(1);
      expect(list.textContent).not.toContain('detached');
    });
  });
});

describe('too-many overlay: row state and a safe Close', () => {
  const MIXED: DockTermSession[] = [
    { id: 'pty-here', cwd: PROJECT, label: 'here', startedAt: '2026-01-01T00:00:00Z', attached: true, project: 'proj', projectPath: PROJECT },
    { id: 'pty-used', cwd: '/tmp/alpha', label: 'used', startedAt: '2026-01-01T00:00:00Z', attached: true, project: 'alpha', projectPath: '/tmp/alpha' },
    {
      id: 'pty-idle',
      cwd: '/tmp/beta',
      label: 'idle',
      startedAt: '2026-01-01T00:00:00Z',
      attached: false,
      detachedAt: new Date(Date.now() - 2 * 60_000).toISOString(),
      closesAt: new Date(Date.now() + 13 * 60_000).toISOString(),
      project: 'beta',
      projectPath: '/tmp/beta',
    },
  ];

  /** The overlay's row for a given label, by its visible text. */
  function rowFor(label: string): HTMLElement {
    const li = Array.from(screen.getByRole('list').querySelectorAll('li')).find((el) => el.textContent?.includes(label));
    if (li === undefined) throw new Error(`no row for ${label}`);
    return li as HTMLElement;
  }

  async function openOverlay(): Promise<void> {
    apiMock.listDockTermSessions.mockImplementation(async (prefix) => (prefix === '' ? MIXED : []));
    // t1 (the shown tab) hit the cap; t2 holds pty-here (open in this dock).
    render(<StatefulDock initial={dockWith([{}, { ptyId: 'pty-here' }])} />);
    await vi.waitFor(() => expect(mounts).toHaveLength(2));
    act(() => mounts[0]?.onStatus('closed', 'too-many'));
    await vi.waitFor(() => expect(screen.getByRole('list').querySelectorAll('li')).toHaveLength(3));
  }

  it('labels every row: open in this dock, in use, or detached with its countdown', async () => {
    await openOverlay();
    const state = (label: string): string | null | undefined =>
      rowFor(label).querySelector('[data-testid="term-session-state"]')?.textContent;
    expect(state('here')).toContain('open in this dock');
    expect(state('used')).toContain('in use');
    expect(state('idle')).toContain('detached 2 min ago');
    expect(state('idle')).toContain('closes in 13 min');
  });

  it('closing a row someone is using takes two clicks; a detached row closes in one', async () => {
    await openOverlay();

    fireEvent.click(screen.getByRole('button', { name: 'close used' }));
    expect(apiMock.deleteDockTermSession).not.toHaveBeenCalled();
    const confirm = screen.getByRole('button', { name: 'confirm close used' });
    expect(confirm.textContent).toBe('Close? Yes');
    fireEvent.click(confirm);
    expect(apiMock.deleteDockTermSession).toHaveBeenCalledWith('pty-used');

    // A row open in this very dock is in use too.
    fireEvent.click(screen.getByRole('button', { name: 'close here' }));
    expect(apiMock.deleteDockTermSession).not.toHaveBeenCalledWith('pty-here');
    // Leaving the armed button disarms it.
    fireEvent.blur(screen.getByRole('button', { name: 'confirm close here' }));
    expect(screen.getByRole('button', { name: 'close here' }).textContent).toBe('Close');

    fireEvent.click(screen.getByRole('button', { name: 'close idle' }));
    expect(apiMock.deleteDockTermSession).toHaveBeenCalledWith('pty-idle');
  });

  it('a re-opened overlay shows "loading", never the previous overlay’s rows', async () => {
    await openOverlay();
    expect(rowFor('used')).toBeDefined();

    // "Try again" closes the overlay; the next cap hit opens a new one whose
    // fetch has not landed yet.
    let release: (list: DockTermSession[]) => void = () => undefined;
    apiMock.listDockTermSessions.mockImplementation((prefix) =>
      prefix === '' ? new Promise<DockTermSession[]>((r) => (release = r)) : Promise.resolve([]),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await vi.waitFor(() => expect(mounts).toHaveLength(3));
    act(() => mounts[2]?.onStatus('closed', 'too-many'));

    expect(screen.getByText('Loading terminals…')).toBeDefined();
    expect(screen.queryByRole('list')).toBeNull();

    await act(async () => release([MIXED[2]]));
    await vi.waitFor(() => expect(screen.getByRole('list').querySelectorAll('li')).toHaveLength(1));
  });
});

describe('closed-by-operator', () => {
  it('an attached tab whose PTY was closed from the dashboard says so', async () => {
    render(<StatefulDock initial={dockWith([{ ptyId: 'pty-1' }])} />);
    await xtermMounted();
    act(() => mounts[0]?.onStatus('closed', 'closed-by-operator'));
    expect(screen.getByRole('status').textContent).toContain('This terminal was closed from the dashboard.');
  });
});

describe('attached-elsewhere takes over without a fresh PTY', () => {
  it('shows "Take over here" and remounts without re-arming the shell', async () => {
    render(<StatefulDock initial={dockWith([{ ptyId: 'pty-1', run: 'claude' }])} />);
    await xtermMounted();

    act(() => mounts[0]?.onStatus('closed', 'attached-elsewhere'));
    expect(screen.getByRole('status').textContent).toContain('reattached from another tab or window');

    fireEvent.click(screen.getByRole('button', { name: 'Take over here' }));
    expect(apiMock.deleteDockTermSession).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(mounts).toHaveLength(2));
    expect(mounts[1]?.ptyId).toBe('pty-1');
  });
});
