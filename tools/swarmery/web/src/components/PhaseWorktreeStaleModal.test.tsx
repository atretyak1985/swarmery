// @vitest-environment jsdom
//
// SC-4 (plan 098 phase 3): the modal that explains a leftover worktree blocking a
// phase run and offers the two ways out — continue from that work, or start from
// scratch after an explicit confirmation. Over the wire: `../api` is not mocked,
// so the real resolveStaleWorktree sends the POST the assertions read.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { StaleWorktree } from '../api/types';
import { activate } from '../i18n';
import { act, cleanup, fireEvent, render, screen, waitFor } from '../test/render';
import { PhaseWorktreeStaleModal } from './PhaseWorktreeStaleModal';

const WT: StaleWorktree = {
  path: '/wts/swarmery/phase-118553',
  branch: 'swarm/phase-118553',
  stackedOn: 'main',
  forkPoint: '1111111111111111111111111111111111111111',
  missingTip: 'abcdef0123456789abcdef0123456789abcdef01',
  commitsAhead: 1,
  dirtyFiles: 8,
};

let calls: { url: string; init: RequestInit | undefined }[] = [];
let answer: { status: number; body: unknown } = { status: 200, body: {} };

beforeEach(async () => {
  await act(() => activate('uk'));
  calls = [];
  answer = { status: 200, body: { action: 'continue', branch: WT.branch, committed: true } };
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      calls.push({ url: String(input), init });
      return Promise.resolve({
        ok: answer.status < 400,
        status: answer.status,
        json: () => Promise.resolve(answer.body),
      } as Response);
    }),
  );
});

afterEach(async () => {
  cleanup();
  vi.unstubAllGlobals();
  await act(() => activate('en'));
});

const RESOLVE_URL = '/api/epics/77/phases/12/worktree/resolve';

function renderModal(onResolved = vi.fn(), onClose = vi.fn()) {
  render(
    <PhaseWorktreeStaleModal
      taskId={77}
      phaseId={12}
      phaseName="Frontend"
      worktree={WT}
      onResolved={onResolved}
      onClose={onClose}
    />,
  );
  return { onResolved, onClose };
}

describe('PhaseWorktreeStaleModal', () => {
  it('says what blocks the run, with the facts', () => {
    renderModal();
    expect(screen.getByRole('dialog', { name: 'Лишилося дерево від попереднього запуску' })).toBeTruthy();
    expect(screen.getAllByText(WT.branch).length).toBeGreaterThan(0);
    expect(screen.getByText('коміти: 1')).toBeTruthy();
    expect(screen.getByText('незбережені файли: 8')).toBeTruthy();
    expect(screen.getByText('abcdef01')).toBeTruthy();
    expect(screen.getByText(WT.path)).toBeTruthy();
  });

  it('«Продовжити з цієї роботи» posts continue and calls onResolved once', async () => {
    const { onResolved } = renderModal();
    fireEvent.click(screen.getByRole('button', { name: /Продовжити з цієї роботи/ }));
    await waitFor(() => expect(onResolved).toHaveBeenCalledTimes(1));
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe(RESOLVE_URL);
    expect(calls[0]?.init?.method).toBe('POST');
    expect(calls[0]?.init?.body).toBe('{"action":"continue"}');
  });

  it('«Почати з нуля» posts nothing until the checkbox is ticked, then posts discard with the branch', async () => {
    answer = { status: 200, body: { action: 'discard', branch: WT.branch, discardedCommits: 1, discardedFiles: 8 } };
    const { onResolved } = renderModal();
    fireEvent.click(screen.getByRole('button', { name: /Почати з нуля/ }));
    expect(screen.getByText('Дерево і гілка видаляються разом з 1 комітами і 8 файлами.')).toBeTruthy();
    const destroy = screen.getByRole('button', { name: /Видалити і почати знову/ });
    expect((destroy as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(destroy);
    expect(calls).toHaveLength(0);

    fireEvent.click(screen.getByRole('checkbox', { name: 'Так, видалити цю роботу' }));
    expect((destroy as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(destroy);
    await waitFor(() => expect(onResolved).toHaveBeenCalledTimes(1));
    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe(RESOLVE_URL);
    expect(calls[0]?.init?.body).toBe(`{"action":"discard","confirm":"${WT.branch}"}`);
  });

  it('a 409 merge-conflict keeps the modal open, lists the files and disables the primary button', async () => {
    answer = {
      status: 409,
      body: { code: 'merge-conflict', error: 'merging conflicts', files: ['src/a.ts', 'src/b.ts'], wipCommit: 'ffff' },
    };
    const { onResolved, onClose } = renderModal();
    const primary = screen.getByRole('button', { name: /Продовжити з цієї роботи/ });
    fireEvent.click(primary);
    expect(await screen.findByText('Злиття не вдалося: конфлікт у файлах')).toBeTruthy();
    expect(screen.getByText('src/a.ts')).toBeTruthy();
    expect(screen.getByText('src/b.ts')).toBeTruthy();
    expect(screen.getByRole('dialog')).toBeTruthy();
    expect((screen.getByRole('button', { name: /Продовжити з цієї роботи/ }) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByRole('button', { name: /Почати з нуля/ }) as HTMLButtonElement).disabled).toBe(false);
    expect(onResolved).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('any other error shows its message and enables both buttons again', async () => {
    answer = { status: 409, body: { code: 'already-running', error: 'a run is active for this phase' } };
    renderModal();
    fireEvent.click(screen.getByRole('button', { name: /Продовжити з цієї роботи/ }));
    expect(await screen.findByText('a run is active for this phase')).toBeTruthy();
    expect((screen.getByRole('button', { name: /Продовжити з цієї роботи/ }) as HTMLButtonElement).disabled).toBe(false);
    expect((screen.getByRole('button', { name: /Почати з нуля/ }) as HTMLButtonElement).disabled).toBe(false);
  });

  it('speaks English too', async () => {
    await act(() => activate('en'));
    renderModal();
    expect(screen.getByRole('dialog', { name: 'A worktree from the previous run is left over' })).toBeTruthy();
    expect(screen.getByText('commits: 1')).toBeTruthy();
    expect(screen.getByText('uncommitted files: 8')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Continue from this work/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Start from scratch/ })).toBeTruthy();
  });
});
