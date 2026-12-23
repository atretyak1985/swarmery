// @vitest-environment jsdom
//
// Link-mod remote control (mods-swarmery-link phase 4, SC-6). The claims:
//
//   1. Without `link`, or with link.controllable=false, Stop turn is disabled
//      and points at a reason; with controllable=true it is enabled.
//   2. Stop turn takes a confirm step: the first click calls no API.
//   3. The stop's state follows the link_command WS frames, including a frame
//      that beats the 202, and a refusal or an expiry shows its message.
//   4. The bulk bar renders the server's queued and skipped (with reasons),
//      refuses more than the server's 50 ids, and names hidden and
//      no-longer-polling selections.
//   5. The WS "frames may have been lost" callback (a reopen, or the 60 s
//      convergence tick) gives a stop up as unknown only once it outlived its
//      server lifetime (90 s); a younger one stays tracked and its later frames
//      still land.
//
// `npx vitest run src/components/SessionControls.test.tsx`.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LinkCommandNote, Session, SessionLink, WSMessage } from '../api/types';
import { act, cleanup, fireEvent, render, screen } from '../test/render';
import { BulkPromptBar } from './BulkPromptBar';
import { STOP_MAX_UNSETTLED_MS, SessionControls } from './SessionControls';

const api = vi.hoisted(() => ({
  stopLinkTurn: vi.fn(),
  bulkLinkPrompt: vi.fn(),
}));
vi.mock('../api', () => api);

// Capture the WS handler the watcher subscribes with.
const ws = vi.hoisted(() => ({
  handlers: new Set<(m: WSMessage) => void>(),
  reconnects: new Set<() => void>(),
}));
vi.mock('../lib/ws', async () => {
  const react = await import('react');
  return {
    useLiveUpdates: (onMessage: (m: WSMessage) => void, onReconnect: () => void): void => {
      react.useEffect(() => {
        ws.handlers.add(onMessage);
        ws.reconnects.add(onReconnect);
        return () => {
          ws.handlers.delete(onMessage);
          ws.reconnects.delete(onReconnect);
        };
      }, [onMessage, onReconnect]);
    },
  };
});

function reconnect(): void {
  act(() => {
    for (const h of ws.reconnects) h();
  });
}

const stateText = (): string | null => screen.getByTestId('command-state').textContent;

function emit(note: LinkCommandNote): void {
  act(() => {
    for (const h of ws.handlers) h({ type: 'link_command', payload: note });
  });
}

beforeEach(() => {
  api.stopLinkTurn.mockReset();
  api.bulkLinkPrompt.mockReset();
  ws.handlers.clear();
  ws.reconnects.clear();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function makeLink(over: Partial<SessionLink> = {}): SessionLink {
  return {
    status: 'working',
    seenAt: new Date().toISOString(),
    live: true,
    contextPct: 40,
    rateLimits: [],
    costUsd: 0.2,
    controllable: true,
    ...over,
  };
}

function makeSession(over: Partial<Session> = {}): Session {
  return {
    id: 7,
    projectId: 1,
    projectSlug: 'proj',
    projectName: 'proj',
    sessionUuid: 'uuid-7',
    model: 'claude-opus-5-5',
    gitBranch: 'main',
    cwd: '/work/proj',
    status: 'active',
    startedAt: new Date(Date.now() - 60_000).toISOString(),
    endedAt: null,
    title: 'steer me',
    source: 'both',
    ...over,
  } as Session;
}

const stopBtn = (): HTMLButtonElement => screen.getByRole('button', { name: 'Stop turn' });

async function sendStop(): Promise<void> {
  fireEvent.click(stopBtn());
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Confirm stop' }));
  });
}

describe('SessionControls availability', () => {
  it('is disabled with a reason when the session has no link', () => {
    render(<SessionControls session={makeSession({ link: null })} />);
    expect(stopBtn().disabled).toBe(true);
    const reasonId = stopBtn().getAttribute('aria-describedby');
    expect(reasonId).not.toBeNull();
    expect(document.getElementById(reasonId ?? '')?.textContent).toMatch(/No swarmery link mod/);
  });

  it('is disabled with a reason when the mod is not polling', () => {
    render(<SessionControls session={makeSession({ link: makeLink({ controllable: false }) })} />);
    expect(stopBtn().disabled).toBe(true);
    const reasonId = stopBtn().getAttribute('aria-describedby');
    expect(document.getElementById(reasonId ?? '')?.textContent).toMatch(/not polling for commands/);
  });

  it('is enabled when link.controllable', () => {
    render(<SessionControls session={makeSession({ link: makeLink() })} />);
    expect(stopBtn().disabled).toBe(false);
    expect(stopBtn().getAttribute('aria-describedby')).toBeNull();
  });
});

describe('Stop turn', () => {
  it('asks for confirmation before calling the API, then follows the WS state', async () => {
    let resolve: (v: { commandId: number }) => void = () => undefined;
    api.stopLinkTurn.mockReturnValue(new Promise((r) => (resolve = r)));
    render(<SessionControls session={makeSession({ link: makeLink() })} />);

    fireEvent.click(stopBtn());
    expect(api.stopLinkTurn).not.toHaveBeenCalled();
    expect(screen.getByText('Abort the running turn?')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Confirm stop' }));
    expect(api.stopLinkTurn).toHaveBeenCalledWith(7);
    expect(screen.getByTestId('command-state').textContent).toBe('Stop turn · sending…');

    // The mod was waiting: "delivered" arrives before the 202 does.
    emit({ sessionId: 7, commandId: 31, kind: 'stop', state: 'queued' });
    emit({ sessionId: 7, commandId: 31, kind: 'stop', state: 'delivered' });
    await act(async () => {
      resolve({ commandId: 31 });
    });
    expect(screen.getByTestId('command-state').textContent).toBe('Stop turn · delivered to the session');

    // Another session's frame is ignored; ours lands.
    emit({ sessionId: 8, commandId: 31, kind: 'stop', state: 'failed', message: 'nope' });
    expect(screen.getByTestId('command-state').textContent).toBe('Stop turn · delivered to the session');
    emit({ sessionId: 7, commandId: 31, kind: 'stop', state: 'done' });
    expect(screen.getByTestId('command-state').textContent).toBe('Stop turn · done');
    expect(stopBtn().disabled).toBe(false);
  });

  it('cancel leaves the API untouched', () => {
    render(<SessionControls session={makeSession({ link: makeLink() })} />);
    fireEvent.click(stopBtn());
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(api.stopLinkTurn).not.toHaveBeenCalled();
    expect(stopBtn()).toBeTruthy();
  });
});

describe('a stop that does not land', () => {
  it('shows the server refusal and an expiry', async () => {
    api.stopLinkTurn.mockRejectedValueOnce(new Error('session has no link'));
    render(<SessionControls session={makeSession({ link: makeLink() })} />);
    await sendStop();
    expect(stateText()).toBe('Stop turn · not sent: session has no link');

    api.stopLinkTurn.mockResolvedValueOnce({ commandId: 9 });
    await sendStop();
    emit({ sessionId: 7, commandId: 9, kind: 'stop', state: 'expired' });
    expect(stateText()).toBe('Stop turn · expired — the mod did not pick it up in time');
  });
});

describe('frames-may-be-lost callback (reopen or convergence tick)', () => {
  // Only Date is faked: the POST promises and React's scheduling stay real.
  const T0 = Date.parse('2026-10-14T10:00:00Z');
  const at = (ms: number): void => {
    vi.setSystemTime(T0 + ms);
  };
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] });
    at(0);
    api.stopLinkTurn.mockResolvedValue({ commandId: 31 });
  });

  it('keeps a just-sent stop through a tick at 1 s and still applies its frames', async () => {
    render(<SessionControls session={makeSession({ link: makeLink() })} />);
    await sendStop();
    at(1_000);
    reconnect();
    expect(stateText()).toBe('Stop turn · queued, waiting for the mod to pick it up');
    expect(stopBtn().disabled).toBe(true);

    emit({ sessionId: 7, commandId: 31, kind: 'stop', state: 'delivered' });
    expect(stateText()).toBe('Stop turn · delivered to the session');
    emit({ sessionId: 7, commandId: 31, kind: 'stop', state: 'done' });
    expect(stateText()).toBe('Stop turn · done');
    expect(stopBtn().disabled).toBe(false);
  });

  it('gives a stop up at 100 s and releases the button', async () => {
    render(<SessionControls session={makeSession({ link: makeLink() })} />);
    await sendStop();
    at(100_000);
    expect(100_000).toBeGreaterThan(STOP_MAX_UNSETTLED_MS);
    reconnect();
    expect(stateText()).toBe('Stop turn · no update received — state unknown');
    expect(stopBtn().disabled).toBe(false);
    expect(ws.handlers.size).toBe(0);
  });
});

describe('BulkPromptBar', () => {
  it('sends the editable default text and lists queued and skipped with reasons', async () => {
    api.bulkLinkPrompt.mockResolvedValue({
      queued: [{ id: 1, commandId: 11 }],
      skipped: [
        { id: 2, reason: 'session has no link' },
        { id: 3, reason: 'not found' },
      ],
    });
    const byId = new Map<number, Session>([
      [1, makeSession({ id: 1, title: 'alpha' })],
      [2, makeSession({ id: 2, title: 'beta' })],
    ]);
    render(
      <BulkPromptBar selected={[1, 2, 3]} selectableCount={2} byId={byId} onSelectAll={() => undefined} onClear={() => undefined} />,
    );
    const box = screen.getByRole('textbox', { name: 'Prompt for the selected sessions' }) as HTMLTextAreaElement;
    expect(box.value).toBe(
      'Continue with the next phase of the plan per its phase doc; do not ask for confirmation if the criteria are clear',
    );
    fireEvent.change(box, { target: { value: 'next phase please' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Continue phase on 3 sessions' }));
    });
    expect(api.bulkLinkPrompt).toHaveBeenCalledWith([1, 2, 3], 'next phase please');
    expect(screen.getAllByTestId('bulk-queued').map((e) => e.textContent)).toEqual(['alpha']);
    expect(screen.getAllByTestId('bulk-skipped').map((e) => e.textContent)).toEqual([
      'beta — no polling link mod',
      '#3 — session not found',
    ]);
  });

  it('refuses more than 50 ids with its own message instead of the server 400', () => {
    const ids = Array.from({ length: 51 }, (_, i) => i + 1);
    render(
      <BulkPromptBar selected={ids} selectableCount={60} byId={new Map()} onSelectAll={() => undefined} onClear={() => undefined} />,
    );
    const btn = screen.getByRole('button', { name: 'Select at most 50 sessions (51 selected)' }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
    expect(screen.getByTestId('bulk-cap-note').textContent).toMatch(/select all takes the first 50/);
    fireEvent.click(btn);
    expect(api.bulkLinkPrompt).not.toHaveBeenCalled();
  });

  it('names selections a filter hides and does not count them', () => {
    render(
      <BulkPromptBar
        selected={[1]}
        hiddenCount={2}
        selectableCount={1}
        byId={new Map()}
        onSelectAll={() => undefined}
        onClear={() => undefined}
      />,
    );
    expect(screen.getByRole('button', { name: 'Continue phase on 1 sessions' })).toBeTruthy();
    expect(screen.getByTestId('bulk-hidden-note').textContent).toBe('2 selected sessions are hidden by the filter and will not be sent');
    expect(screen.queryByTestId('bulk-not-polling-note')).toBeNull();
  });

  it('names selected sessions whose mod stopped polling apart from filter-hidden ones', () => {
    render(
      <BulkPromptBar
        selected={[1]}
        notPollingCount={1}
        selectableCount={1}
        byId={new Map()}
        onSelectAll={() => undefined}
        onClear={() => undefined}
      />,
    );
    expect(screen.getByTestId('bulk-not-polling-note').textContent).toBe(
      '1 selected sessions no longer have a polling link mod and will not be sent',
    );
    expect(screen.queryByTestId('bulk-hidden-note')).toBeNull();
  });

  it('cannot send with nothing selected', () => {
    render(
      <BulkPromptBar selected={[]} selectableCount={0} byId={new Map()} onSelectAll={() => undefined} onClear={() => undefined} />,
    );
    expect((screen.getByRole('button', { name: 'Continue phase on 0 sessions' }) as HTMLButtonElement).disabled).toBe(true);
  });
});
