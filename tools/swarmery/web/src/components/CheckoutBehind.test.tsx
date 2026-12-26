// @vitest-environment jsdom
//
// SC-7 (plan 102, phase 5): the project page's note on a local default branch
// that lags its remote. Hidden when nothing lags; an update button only when a
// fast-forward is safe; otherwise what to do first, then the files in the way.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '../test/render';
import type { ProjectCheckout } from '../api/types';
import { ProjectCheckoutError } from '../api';
import { CheckoutBehind } from './CheckoutBehind';

const mocks = vi.hoisted(() => ({
  fetchProjectCheckout: vi.fn(),
  fastForwardProjectCheckout: vi.fn(),
}));
vi.mock('../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../api')>();
  return {
    ...real,
    fetchProjectCheckout: mocks.fetchProjectCheckout,
    fastForwardProjectCheckout: mocks.fastForwardProjectCheckout,
  };
});

function status(over: Partial<ProjectCheckout> = {}): ProjectCheckout {
  return {
    branch: 'main',
    defaultBranch: 'main',
    remoteRef: 'origin/main',
    behind: 3,
    ahead: 0,
    dirtyFiles: [],
    blockingFiles: [],
    liveSessions: 0,
    canFastForward: true,
    reason: '',
    ...over,
  };
}

async function mount(): Promise<HTMLElement> {
  let container!: HTMLElement;
  await act(async () => {
    ({ container } = render(<CheckoutBehind projectId={7} />));
  });
  return container;
}

afterEach(cleanup);
beforeEach(() => {
  mocks.fetchProjectCheckout.mockReset();
  mocks.fastForwardProjectCheckout.mockReset();
});

describe('CheckoutBehind', () => {
  it('shows nothing when the branch is not behind', async () => {
    mocks.fetchProjectCheckout.mockResolvedValue(status({ behind: 0, canFastForward: false, reason: 'up-to-date' }));
    const container = await mount();
    expect(mocks.fetchProjectCheckout).toHaveBeenCalledWith(7);
    expect(container.textContent).toBe('');
  });

  it('shows nothing when the project is not a repository with a remote', async () => {
    mocks.fetchProjectCheckout.mockResolvedValue(status({ behind: 0, canFastForward: false, reason: 'no-remote' }));
    const container = await mount();
    expect(container.textContent).toBe('');
  });

  it('offers the update when it is safe, and updates on a click', async () => {
    mocks.fetchProjectCheckout
      .mockResolvedValueOnce(status())
      .mockResolvedValueOnce(status({ behind: 0, canFastForward: false, reason: 'up-to-date' }));
    mocks.fastForwardProjectCheckout.mockResolvedValue({ oldCommit: 'a'.repeat(40), newCommit: 'b'.repeat(40) });
    await mount();
    expect(screen.getByText(/3 commits behind origin\/main/)).toBeTruthy();
    const button = screen.getByRole('button', { name: 'Update main' });
    await act(async () => {
      fireEvent.click(button);
    });
    expect(mocks.fastForwardProjectCheckout).toHaveBeenCalledWith(7, false);
    expect(mocks.fetchProjectCheckout).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole('button', { name: 'Update main' })).toBeNull();
  });

  it('warns before updating a checkout live sessions use', async () => {
    mocks.fetchProjectCheckout.mockResolvedValue(status({ liveSessions: 2 }));
    mocks.fastForwardProjectCheckout.mockResolvedValue({ oldCommit: 'a'.repeat(40), newCommit: 'b'.repeat(40) });
    await mount();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Update main' }));
    });
    expect(mocks.fastForwardProjectCheckout).not.toHaveBeenCalled();
    expect(screen.getByText(/2 sessions are working in this checkout/)).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Update anyway' }));
    });
    expect(mocks.fastForwardProjectCheckout).toHaveBeenCalledWith(7, true);
  });

  it('leads with what to do and lists the files when it is not safe', async () => {
    mocks.fetchProjectCheckout.mockResolvedValue(
      status({ canFastForward: false, reason: 'dirty', dirtyFiles: ['src/a.ts', 'README.md'] }),
    );
    await mount();
    expect(screen.queryByRole('button', { name: 'Update main' })).toBeNull();
    const advice = screen.getByText(/Commit or discard the changes in these files/);
    const list = screen.getByRole('list', { name: 'Files in the way' });
    // The advice comes before the list.
    expect(advice.compareDocumentPosition(list) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(Array.from(list.querySelectorAll('li')).map((li) => li.textContent)).toEqual(['src/a.ts', 'README.md']);
  });

  it('lists the untracked files the incoming commits would overwrite', async () => {
    mocks.fetchProjectCheckout.mockResolvedValue(
      status({ canFastForward: false, reason: 'blocked-by-untracked', blockingFiles: ['notes.txt'] }),
    );
    await mount();
    expect(screen.getByText(/Move or delete these files/)).toBeTruthy();
    const list = screen.getByRole('list', { name: 'Files in the way' });
    expect(list.textContent).toBe('notes.txt');
  });

  it('shows the refusal the daemon answered after its own fetch', async () => {
    mocks.fetchProjectCheckout.mockResolvedValue(status());
    mocks.fastForwardProjectCheckout.mockRejectedValue(
      new ProjectCheckoutError(409, {
        error: 'refused',
        code: 'dirty',
        reason: 'dirty',
        ...status({ canFastForward: false, reason: 'dirty', dirtyFiles: ['go.mod'] }),
      }),
    );
    await mount();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Update main' }));
    });
    expect(screen.getByText(/Commit or discard the changes in these files/)).toBeTruthy();
    expect(screen.getByRole('list', { name: 'Files in the way' }).textContent).toBe('go.mod');
    expect(screen.queryByRole('button', { name: 'Update main' })).toBeNull();
  });
});
