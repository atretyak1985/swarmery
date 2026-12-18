// @vitest-environment jsdom
//
// The phase-run dialog. The claims: it opens on autopilot, Run hands back the
// picked way, and Esc or Cancel closes it without running.

import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '../../test/render';
import { PhaseRunModal } from './PhaseRunModal';

afterEach(cleanup);

describe('PhaseRunModal', () => {
  it('opens on autopilot and runs with it', () => {
    const onRun = vi.fn();
    render(<PhaseRunModal phaseName="Phase 3 — Schema" onRun={onRun} onClose={() => undefined} />);
    expect(screen.getByText('Phase 3 — Schema')).toBeTruthy();
    expect(screen.getByRole('radio', { name: /autopilot/ }).getAttribute('aria-checked')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: '▶ Run' }));
    expect(onRun).toHaveBeenCalledWith('autopilot');
  });

  it('runs plainly when that is picked', () => {
    const onRun = vi.fn();
    render(<PhaseRunModal phaseName="P" onRun={onRun} onClose={() => undefined} />);
    fireEvent.click(screen.getByRole('radio', { name: /plain run/ }));
    fireEvent.click(screen.getByRole('button', { name: '▶ Run' }));
    expect(onRun).toHaveBeenCalledWith('plain');
  });

  it('closes on Esc and on cancel without running', () => {
    const onRun = vi.fn();
    const onClose = vi.fn();
    render(<PhaseRunModal phaseName="P" onRun={onRun} onClose={onClose} />);
    fireEvent.keyDown(window, { key: 'Escape' });
    fireEvent.click(screen.getByRole('button', { name: 'cancel' }));
    expect(onClose).toHaveBeenCalledTimes(2);
    expect(onRun).not.toHaveBeenCalled();
  });
});
