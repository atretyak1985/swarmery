// @vitest-environment jsdom
//
// "Check test-first" (phase 16): a TDD-on phase with no verdict, a finished
// run and a recorded run branch offers the one action that gets it a verdict —
// POST …/tdd-check — without waiting for a decision that does not exist. The
// server answers eligibility (`canCheckTDD`); the button never re-derives it.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '../../test/render';
import { CheckTestFirstButton } from './CheckTestFirstButton';

const mocks = vi.hoisted(() => ({ checkTestFirst: vi.fn() }));
vi.mock('../../api/phasereport', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phasereport')>();
  return { ...real, checkTestFirst: mocks.checkTestFirst };
});

afterEach(cleanup);
beforeEach(() => {
  mocks.checkTestFirst.mockReset();
});

describe('CheckTestFirstButton', () => {
  it('renders "Check test-first" when the server says the phase can be checked, and posts to the route', async () => {
    mocks.checkTestFirst.mockResolvedValue({ started: true });
    const onChecked = vi.fn();
    render(<CheckTestFirstButton taskId={9} phase={{ id: 7, canCheckTDD: true }} onChecked={onChecked} />);
    const btn = screen.getByRole('button', { name: 'Check test-first' }) as HTMLButtonElement;
    expect(btn.disabled).toBe(false);
    await act(async () => {
      fireEvent.click(btn);
    });
    expect(mocks.checkTestFirst).toHaveBeenCalledWith(9, 7);
    expect(onChecked).toHaveBeenCalledTimes(1);
  });

  it('is disabled while the request is in flight', async () => {
    let resolve: (v: { started: true }) => void = () => undefined;
    mocks.checkTestFirst.mockReturnValue(
      new Promise<{ started: true }>((r) => {
        resolve = r;
      }),
    );
    render(<CheckTestFirstButton taskId={9} phase={{ id: 7, canCheckTDD: true }} onChecked={() => undefined} />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Check test-first' }));
    });
    const busy = screen.getByRole('button', { name: /checking/ }) as HTMLButtonElement;
    expect(busy.disabled).toBe(true);
    await act(async () => {
      resolve({ started: true });
    });
  });

  it('is disabled while a verification runs on the phase', () => {
    render(<CheckTestFirstButton taskId={9} phase={{ id: 7, canCheckTDD: true, verifyRunning: true }} onChecked={() => undefined} />);
    expect((screen.getByRole('button', { name: /checking/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it('says why when the server refuses', async () => {
    mocks.checkTestFirst.mockRejectedValue(new Error('a run is already active for this phase'));
    render(<CheckTestFirstButton taskId={9} phase={{ id: 7, canCheckTDD: true }} onChecked={() => undefined} />);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Check test-first' }));
    });
    expect(screen.getByRole('alert').textContent).toContain('a run is already active for this phase');
  });

  it('hides when the phase cannot be checked', () => {
    const { container } = render(
      <CheckTestFirstButton taskId={9} phase={{ id: 7, canCheckTDD: false }} onChecked={() => undefined} />,
    );
    expect(screen.queryByRole('button', { name: 'Check test-first' })).toBeNull();
    expect(container.textContent).toBe('');
  });

  it('hides for a daemon that does not send canCheckTDD', () => {
    render(<CheckTestFirstButton taskId={9} phase={{ id: 7 }} onChecked={() => undefined} />);
    expect(screen.queryByRole('button', { name: 'Check test-first' })).toBeNull();
  });
});
