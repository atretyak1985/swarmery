// @vitest-environment jsdom
//
// Skip a phase (plan phase 9 over the block-resolution plan's phase 8 routes):
// a reason, one confirm; a phase with dependents gets the D-5 question; a
// daemon without POST …/skip (404) hides the control everywhere. A skipped
// phase reopens with a reason.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '../../test/render';
import { ReopenSkippedAction, resetSkipAvailability, SkipPhaseButton } from './SkipPhaseButton';

const mocks = vi.hoisted(() => ({ skipPhase: vi.fn(), reopenSkippedPhase: vi.fn() }));
vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return { ...real, skipPhase: mocks.skipPhase, reopenSkippedPhase: mocks.reopenSkippedPhase };
});
const { PhaseSkipError } = await import('../../api/phaseState');

afterEach(cleanup);
beforeEach(() => {
  mocks.skipPhase.mockReset();
  mocks.reopenSkippedPhase.mockReset();
  resetSkipAvailability();
});

const reason = (): HTMLInputElement => screen.getByRole('textbox', { name: 'why the phase is skipped' }) as HTMLInputElement;

describe('SkipPhaseButton', () => {
  it('asks for a reason, then skips with it', async () => {
    mocks.skipPhase.mockResolvedValue(undefined);
    const onSkipped = vi.fn();
    render(<SkipPhaseButton taskId={9} phaseId={7} onSkipped={onSkipped} />);
    fireEvent.click(screen.getByRole('button', { name: 'Skip phase' }));
    const go = screen.getByRole('button', { name: 'Skip the phase' }) as HTMLButtonElement;
    expect(go.disabled).toBe(true);
    fireEvent.change(reason(), { target: { value: '  done another way ' } });
    await act(async () => {
      fireEvent.click(go);
    });
    expect(mocks.skipPhase).toHaveBeenCalledWith(9, 7, { reason: 'done another way' });
    expect(onSkipped).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('button', { name: 'Skip phase' })).toBeTruthy();
  });

  it('asks the D-5 question when the phase has dependents, and sends the answer', async () => {
    mocks.skipPhase
      .mockRejectedValueOnce(
        new PhaseSkipError(
          409,
          { error: 'phase 1 has dependents', code: 'dependents-required', dependents: [{ phaseId: 8, seq: 2, name: 'Orders' }] },
          'skip failed',
        ),
      )
      .mockResolvedValueOnce(undefined);
    const onSkipped = vi.fn();
    render(<SkipPhaseButton taskId={9} phaseId={7} onSkipped={onSkipped} />);
    fireEvent.click(screen.getByRole('button', { name: 'Skip phase' }));
    fireEvent.change(reason(), { target: { value: 'not needed' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Skip the phase' }));
    });
    expect(screen.getByText(/#2 Orders/)).toBeTruthy();
    expect(onSkipped).not.toHaveBeenCalled();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Skip them too' }));
    });
    expect(mocks.skipPhase).toHaveBeenLastCalledWith(9, 7, { reason: 'not needed', dependents: 'skip-too' });
    expect(onSkipped).toHaveBeenCalledTimes(1);
  });

  it('hides itself on a daemon without the skip route — on every phase', async () => {
    mocks.skipPhase.mockRejectedValue(new PhaseSkipError(404, {}, 'skip failed'));
    render(
      <>
        <SkipPhaseButton taskId={9} phaseId={7} onSkipped={vi.fn()} />
        <SkipPhaseButton taskId={9} phaseId={8} onSkipped={vi.fn()} />
      </>,
    );
    fireEvent.click(screen.getAllByRole('button', { name: 'Skip phase' })[0]!);
    fireEvent.change(reason(), { target: { value: 'x' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Skip the phase' }));
    });
    expect(screen.queryByRole('button', { name: /Skip/ })).toBeNull();
    expect(screen.queryByRole('textbox')).toBeNull();
  });

  it('shows any other refusal under the form', async () => {
    mocks.skipPhase.mockRejectedValue(new PhaseSkipError(409, { error: 'the phase is running', code: 'phase-running' }, 'skip failed'));
    const onSkipped = vi.fn();
    render(<SkipPhaseButton taskId={9} phaseId={7} onSkipped={onSkipped} />);
    fireEvent.click(screen.getByRole('button', { name: 'Skip phase' }));
    fireEvent.change(reason(), { target: { value: 'x' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Skip the phase' }));
    });
    expect(screen.getByRole('alert').textContent).toBe('the phase is running');
    // A running phase means the state moved: re-read it.
    expect(onSkipped).toHaveBeenCalledTimes(1);
  });
});

describe('ReopenSkippedAction', () => {
  it('reopens a skipped phase with a reason', async () => {
    mocks.reopenSkippedPhase.mockResolvedValue(undefined);
    const onReopened = vi.fn();
    render(<ReopenSkippedAction taskId={9} phaseId={7} onReopened={onReopened} />);
    fireEvent.click(screen.getByRole('button', { name: 'Reopen the phase' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'why the phase is reopened' }), { target: { value: 'needed after all' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Reopen' }));
    });
    expect(mocks.reopenSkippedPhase).toHaveBeenCalledWith(9, 7, 'needed after all');
    expect(onReopened).toHaveBeenCalledTimes(1);
  });
});
