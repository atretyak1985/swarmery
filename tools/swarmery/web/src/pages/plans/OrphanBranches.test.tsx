// @vitest-environment jsdom
//
// Run branches stranded under a phase id no row has any more: listed under the
// phase state block with the two ways out the retired run-outcome window
// offered — land (push + change request) and a two-step delete.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import type { PhaseBlocker } from '../../api/types';
import { OrphanBranches, orphansOf } from './OrphanBranches';

const mocks = vi.hoisted(() => ({
  fetchPhaseDiagnosis: vi.fn(),
  landOrphanBranch: vi.fn(),
  deleteOrphanBranch: vi.fn(),
}));

vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return {
    ...real,
    fetchPhaseDiagnosis: mocks.fetchPhaseDiagnosis,
    landOrphanBranch: mocks.landOrphanBranch,
    deleteOrphanBranch: mocks.deleteOrphanBranch,
  };
});

afterEach(cleanup);
beforeEach(() => {
  mocks.fetchPhaseDiagnosis.mockReset();
  mocks.landOrphanBranch.mockReset();
  mocks.deleteOrphanBranch.mockReset();
});

const orphan = (branch: string, commitsAhead = 3): PhaseBlocker =>
  ({ kind: 'orphan-branch', summary: '', detail: '', branch, commitsAhead, base: 'main' }) as PhaseBlocker;

describe('orphansOf', () => {
  it('keeps only orphan-branch blockers that name a branch', () => {
    const blockers = [
      orphan('swarm/phase-11'),
      { kind: 'branch-dirty', summary: '', detail: '', branch: 'swarm/phase-7' } as PhaseBlocker,
      orphan(''),
    ];
    expect(orphansOf(blockers)).toEqual([{ branch: 'swarm/phase-11', commitsAhead: 3, base: 'main' }]);
  });
});

describe('OrphanBranches', () => {
  it('renders nothing when the diagnosis names no orphan', async () => {
    mocks.fetchPhaseDiagnosis.mockResolvedValue({ blockers: [] });
    const { container } = render(<OrphanBranches taskId={9} phaseId={7} />);
    await waitFor(() => expect(mocks.fetchPhaseDiagnosis).toHaveBeenCalledWith(9, 7));
    expect(container.textContent).toBe('');
  });

  it('lands an orphan and links the change request it opened', async () => {
    mocks.fetchPhaseDiagnosis.mockResolvedValue({ blockers: [orphan('swarm/phase-11')] });
    mocks.landOrphanBranch.mockResolvedValue({ branch: 'swarm/phase-11', base: 'main', url: 'https://example.test/pr/5', number: 5 });
    render(<OrphanBranches taskId={9} phaseId={7} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Land' }));
    expect(mocks.landOrphanBranch).toHaveBeenCalledWith(9, 'swarm/phase-11');
    const link = await screen.findByRole('link', { name: /change request opened/ });
    expect(link.getAttribute('href')).toBe('https://example.test/pr/5');
  });

  it('deletes an orphan only after the second click, by the server-named branch', async () => {
    mocks.fetchPhaseDiagnosis.mockResolvedValueOnce({ blockers: [orphan('swarm/phase-11')] }).mockResolvedValue({ blockers: [] });
    mocks.deleteOrphanBranch.mockResolvedValue({ deleted: true, branch: 'swarm/phase-11' });
    render(<OrphanBranches taskId={9} phaseId={7} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Delete branch' }));
    expect(mocks.deleteOrphanBranch).not.toHaveBeenCalled();
    expect(screen.getByText(/Delete swarm\/phase-11\? Its commits will be lost\./)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Delete permanently' }));
    expect(mocks.deleteOrphanBranch).toHaveBeenCalledWith(9, 'swarm/phase-11');
    await waitFor(() => expect(screen.queryByTestId('orphan-branch')).toBeNull());
  });

  it('shows a refused action as an alert and keeps the row', async () => {
    mocks.fetchPhaseDiagnosis.mockResolvedValue({ blockers: [orphan('swarm/phase-11')] });
    mocks.landOrphanBranch.mockRejectedValue(new Error('branch-live-phase'));
    render(<OrphanBranches taskId={9} phaseId={7} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Land' }));
    expect((await screen.findByRole('alert')).textContent).toBe('branch-live-phase');
    expect(screen.getByTestId('orphan-branch')).toBeTruthy();
  });
});
