// @vitest-environment jsdom
//
// The state block's one confirm modal (plan phase 5, SC-7): each action calls
// its mapped route (or the caller's own run flow for run/retry), and a 409
// shows the server's reason inline while still asking the caller to refetch.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import type { ProviderTerms } from '../../api/types';
import { PhaseActionModal, type PhaseActionModalProps } from './PhaseActionModal';

const api = vi.hoisted(() => ({ landPhase: vi.fn(), closePhase: vi.fn() }));

vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, landPhase: api.landPhase };
});
vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return { ...real, closePhase: api.closePhase };
});

const { LandError } = await import('../../api');
const { PhaseCloseError } = await import('../../api/phaseState');

afterEach(cleanup);
beforeEach(() => {
  api.landPhase.mockReset();
  api.closePhase.mockReset();
});

const TERMS: ProviderTerms = { provider: 'Host A', change: 'Pull Request', changeShort: 'PR' };

function renderModal(over: Partial<PhaseActionModalProps> = {}) {
  const props: PhaseActionModalProps = {
    actionId: 'push-pr',
    taskId: 9,
    phaseId: 207,
    terms: TERMS,
    onRun: vi.fn(),
    onClose: vi.fn(),
    onChanged: vi.fn(),
    ...over,
  };
  render(<PhaseActionModal {...props} />);
  return props;
}

describe('PhaseActionModal', () => {
  it('run: confirm calls onRun then closes, without touching the API', () => {
    const props = renderModal({ actionId: 'run' });
    fireEvent.click(screen.getByRole('button', { name: 'Run' }));
    expect(props.onRun).toHaveBeenCalledTimes(1);
    expect(props.onClose).toHaveBeenCalledTimes(1);
    expect(api.landPhase).not.toHaveBeenCalled();
    expect(api.closePhase).not.toHaveBeenCalled();
  });

  it('retry: confirm calls onRun then closes', () => {
    const props = renderModal({ actionId: 'retry' });
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(props.onRun).toHaveBeenCalledTimes(1);
    expect(props.onClose).toHaveBeenCalledTimes(1);
  });

  // SC-11: push-pr pushes AND opens the change request — one land {action:"pr"},
  // never a bare push that leaves the PR for a second click.
  it('push-pr: confirm calls landPhase({action: "pr"}), then changes and closes', async () => {
    api.landPhase.mockResolvedValue({ branch: 'swarm/phase-207', base: 'main', action: 'pr', landing: { state: 'pr_open' } });
    const props = renderModal({ actionId: 'push-pr' });
    expect(screen.getByText(/Pushes the run's branch and opens a Pull Request for it/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Push and open a PR' }));
    expect(api.landPhase).toHaveBeenCalledWith(9, 207, { action: 'pr' });
    await waitFor(() => expect(props.onChanged).toHaveBeenCalledTimes(1));
    expect(props.onClose).toHaveBeenCalledTimes(1);
  });

  it('open-pr: confirm calls landPhase({action: "pr"})', async () => {
    api.landPhase.mockResolvedValue({ branch: 'swarm/phase-207', base: 'main', action: 'pr', landing: { state: 'pr_open' } });
    renderModal({ actionId: 'open-pr' });
    fireEvent.click(screen.getByRole('button', { name: 'Open Pull Request' }));
    expect(api.landPhase).toHaveBeenCalledWith(9, 207, { action: 'pr' });
  });

  it('close-phase: confirm calls closePhase(taskId, phaseId)', async () => {
    api.closePhase.mockResolvedValue({ blocker: { code: 'done' }, next: null, others: [], story: {}, checks: {} });
    const props = renderModal({ actionId: 'close-phase' });
    fireEvent.click(screen.getByRole('button', { name: 'Close phase' }));
    expect(api.closePhase).toHaveBeenCalledWith(9, 207);
    await waitFor(() => expect(props.onChanged).toHaveBeenCalledTimes(1));
    expect(props.onClose).toHaveBeenCalledTimes(1);
  });

  it('return-ci: confirm returns the phase to its agent with the ci-failure reason', async () => {
    api.landPhase.mockResolvedValue({ branch: 'swarm/phase-207', base: 'main', action: 'return', landing: { state: 'returned' } });
    const props = renderModal({ actionId: 'return-ci' });
    fireEvent.click(screen.getByRole('button', { name: 'Return to the agent' }));
    expect(api.landPhase).toHaveBeenCalledWith(9, 207, { action: 'return', reason: 'ci-failure' });
    await waitFor(() => expect(props.onClose).toHaveBeenCalledTimes(1));
  });

  it('a 409 shows the server reason inline, stays open, and still refetches', async () => {
    api.landPhase.mockRejectedValue(new LandError(409, { error: 'raw', code: 'phase-running' }, 'land failed'));
    const props = renderModal({ actionId: 'push-pr' });
    fireEvent.click(screen.getByRole('button', { name: 'Push and open a PR' }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/still running/);
    expect(props.onChanged).toHaveBeenCalledTimes(1);
    expect(props.onClose).not.toHaveBeenCalled();
  });

  it('close-phase refusal (PhaseCloseError) shows its message inline and refetches', async () => {
    api.closePhase.mockRejectedValue(new PhaseCloseError(409, { error: 'the phase is not landed yet', code: 'not-landed' }, 'close failed'));
    const props = renderModal({ actionId: 'close-phase' });
    fireEvent.click(screen.getByRole('button', { name: 'Close phase' }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/not landed yet/);
    expect(props.onChanged).toHaveBeenCalledTimes(1);
    expect(props.onClose).not.toHaveBeenCalled();
  });
});
