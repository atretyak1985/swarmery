// TermTab.input (plan phase-state-one-place, phase 8): text typed into a tab's
// first PTY on connect WITHOUT a line ending — the restore-access login command
// the operator runs themself. Written once: handed to the fresh PTY only, then
// dropped from the tab the moment that PTY opens, so a remount (Restart), a
// reattach (ptyId) or a reload never types it again.

import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen } from '../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TermStatus } from './XTerm';
import type { TermCloseKind } from './closeReason';

type OnStatus = (s: TermStatus, closed?: TermCloseKind) => void;
interface Mount {
  onStatus: OnStatus;
  onHello: ((id: string) => void) | undefined;
  initialText: string | undefined;
  initialInput: string | undefined;
}
const mounts: Mount[] = [];

vi.mock('./XTerm', async () => {
  const { forwardRef, useEffect, useImperativeHandle } = await import('react');
  return {
    XTerm: forwardRef<
      unknown,
      { onStatus?: OnStatus; onHello?: (id: string) => void; initialText?: string; initialInput?: string }
    >(function FakeXTerm({ onStatus, onHello, initialText, initialInput }, ref) {
      useImperativeHandle(ref, () => ({ clear: () => undefined, fit: () => undefined, send: () => undefined }));
      useEffect(() => {
        // Captured once per mount — the real XTerm reads these at connect time.
        if (onStatus) mounts.push({ onStatus, onHello, initialText, initialInput });
        // eslint-disable-next-line react-hooks/exhaustive-deps
      }, []);
      return <div data-testid="xterm" />;
    }),
  };
});

import { TerminalDock, emptyDock, openProjectTerminalWithInput, type DockState } from './TerminalDock';

let latest: DockState | null = null;

function StatefulDock({ initial }: { initial: DockState }): JSX.Element {
  const [state, setState] = useState(initial);
  latest = state;
  return <TerminalDock projectSlug="proj" projectPath="/tmp/project" state={state} onChange={setState} />;
}

describe('TermTab.input', () => {
  beforeEach(() => {
    mounts.length = 0;
    latest = null;
  });
  afterEach(cleanup);

  it('is handed to the fresh PTY once, without a newline, and dropped from the tab when it opens', async () => {
    render(<StatefulDock initial={openProjectTerminalWithInput(emptyDock(), '/tmp/project', 'aws sso login --profile dev')} />);
    await screen.findByTestId('xterm');
    expect(mounts).toHaveLength(1);
    expect(mounts[0]?.initialText).toBe('aws sso login --profile dev');
    expect(mounts[0]?.initialText).not.toMatch(/[\r\n]/);
    // Typed, never run: it does not go through the Enter-terminated `run` path.
    expect(mounts[0]?.initialInput).toBeUndefined();

    act(() => mounts[0]?.onStatus('open'));
    // The hello frame lands right after open — it must not resurrect the input.
    act(() => mounts[0]?.onHello?.('pty-1'));
    expect(latest?.tabs[0]?.input).toBeUndefined();
    expect(latest?.tabs[0]?.ptyId).toBe('pty-1');
  });

  it('is not typed again when the tab restarts with a fresh PTY', async () => {
    render(<StatefulDock initial={openProjectTerminalWithInput(emptyDock(), '/tmp/project', 'aws sso login')} />);
    await screen.findByTestId('xterm');
    act(() => mounts[0]?.onStatus('open'));
    act(() => mounts[0]?.onStatus('closed', 'shell-exited'));
    fireEvent.click(screen.getByRole('button', { name: 'Restart' }));
    await screen.findByTestId('xterm');
    expect(mounts).toHaveLength(2);
    expect(mounts[1]?.initialText).toBeUndefined();
  });

  it('is never typed into a PTY being reattached', async () => {
    const opened = openProjectTerminalWithInput(emptyDock(), '/tmp/project', 'aws sso login');
    const reattaching: DockState = { ...opened, tabs: opened.tabs.map((t) => ({ ...t, ptyId: 'pty-9' })) };
    render(<StatefulDock initial={reattaching} />);
    await screen.findByTestId('xterm');
    expect(mounts[0]?.initialText).toBeUndefined();
  });
});
