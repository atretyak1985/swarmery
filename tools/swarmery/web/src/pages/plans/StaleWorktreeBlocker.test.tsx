// @vitest-environment jsdom
//
// SC-4 (plan 098 phase 3): the phase page's worktree-stale blocker line — the
// diagnosis says a leftover worktree will refuse the next run, and «Розібратися»
// opens the same modal the refused run opens. An own-worktree blocker (a leftover
// a retry simply continues) offers no such button.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { EpicPhase, PhaseBlocker } from '../../api/types';
import { activate } from '../../i18n';
import { act, cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { StaleWorktreeBlocker } from './StaleWorktreeBlocker';

const WORKTREE = {
  path: '/wts/swarmery/phase-12',
  branch: 'swarm/phase-12',
  stackedOn: 'main',
  forkPoint: '1111111111111111111111111111111111111111',
  missingTip: 'abcdef0123456789abcdef0123456789abcdef01',
  commitsAhead: 1,
  dirtyFiles: 8,
};

const PHASE = { id: 12, seq: 2, name: 'Frontend', runState: 'failed' } as EpicPhase;

let blockers: PhaseBlocker[] = [];
let calls: string[] = [];

beforeEach(async () => {
  await act(() => activate('uk'));
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      calls.push(url);
      const body = url.endsWith('/diagnosis')
        ? { phaseId: 12, seq: 2, name: 'Frontend', blockers }
        : { action: 'continue', branch: WORKTREE.branch, committed: false };
      return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(body) } as Response);
    }),
  );
});

afterEach(async () => {
  cleanup();
  vi.unstubAllGlobals();
  await act(() => activate('en'));
});

describe('StaleWorktreeBlocker', () => {
  it('a worktree-stale blocker renders «Розібратися», and a click opens the modal', async () => {
    blockers = [
      { kind: 'worktree-stale', summary: 'a leftover worktree lacks main', detail: '', worktree: WORKTREE } as PhaseBlocker,
    ];
    const onRetry = vi.fn();
    render(<StaleWorktreeBlocker taskId={77} phase={PHASE} onRetry={onRetry} />);
    const button = await screen.findByRole('button', { name: 'Розібратися' });
    expect(calls).toContain('/api/epics/77/phases/12/diagnosis');
    fireEvent.click(button);
    expect(screen.getByRole('dialog', { name: 'Лишилося дерево від попереднього запуску' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /Продовжити з цієї роботи/ }));
    await waitFor(() => expect(onRetry).toHaveBeenCalledTimes(1));
  });

  it('an own-worktree blocker renders no such button', async () => {
    blockers = [{ kind: 'own-worktree', summary: 'a retry continues the worktree', detail: '' } as PhaseBlocker];
    render(<StaleWorktreeBlocker taskId={77} phase={PHASE} onRetry={() => {}} />);
    await waitFor(() => expect(calls).toContain('/api/epics/77/phases/12/diagnosis'));
    await act(() => Promise.resolve());
    expect(screen.queryByRole('button', { name: 'Розібратися' })).toBeNull();
  });

  it('a running or done phase is not asked about', async () => {
    blockers = [{ kind: 'worktree-stale', summary: '', detail: '', worktree: WORKTREE } as PhaseBlocker];
    render(<StaleWorktreeBlocker taskId={77} phase={{ ...PHASE, runState: 'running' }} onRetry={() => {}} />);
    await act(() => Promise.resolve());
    expect(calls).toHaveLength(0);
    expect(screen.queryByRole('button', { name: 'Розібратися' })).toBeNull();
  });
});
