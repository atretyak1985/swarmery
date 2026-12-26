// @vitest-environment jsdom
//
// The manual-open blocker's checklist (plan phase 9): only the doc's [MANUAL]
// criteria, each ticked in place through the same PATCH …/docs {line, done}
// the Criteria tab writes; the fresh doc is adopted and the caller re-reads.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '../../test/render';
import { checkCommand } from './checkCommand';
import { ManualChecklist } from './ManualChecklist';

const mocks = vi.hoisted(() => ({
  fetchPlanDoc: vi.fn(),
  togglePlanCheckbox: vi.fn(),
  fetchCheckCheckout: vi.fn(),
  prepareCheckCheckout: vi.fn(),
}));
vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return {
    ...real,
    fetchPlanDoc: mocks.fetchPlanDoc,
    togglePlanCheckbox: mocks.togglePlanCheckbox,
    fetchCheckCheckout: mocks.fetchCheckCheckout,
    prepareCheckCheckout: mocks.prepareCheckCheckout,
  };
});

const DOC = [
  '# Phase 3',
  '',
  '## Acceptance Criteria',
  '',
  '- [x] the endpoint answers',
  '- [ ] [MANUAL] check the dashboard by hand',
  '- [x] [MANUAL] read the release notes',
  '- [ ] [LAND] merged',
].join('\n');

afterEach(cleanup);
beforeEach(() => {
  mocks.fetchPlanDoc.mockReset().mockResolvedValue({ path: 'phase-3.md', content: DOC });
  mocks.togglePlanCheckbox.mockReset();
  mocks.fetchCheckCheckout.mockReset().mockResolvedValue({ exists: false });
  mocks.prepareCheckCheckout.mockReset();
});

describe('ManualChecklist', () => {
  it('lists only the [MANUAL] criteria, with their own state', async () => {
    render(<ManualChecklist taskId={9} phaseId={12} path="phase-3.md" version={null} onChanged={vi.fn()} />);
    const open = (await screen.findByRole('checkbox', { name: 'check the dashboard by hand' })) as HTMLInputElement;
    expect(open.checked).toBe(false);
    expect((screen.getByRole('checkbox', { name: 'read the release notes' }) as HTMLInputElement).checked).toBe(true);
    expect(screen.getAllByRole('checkbox')).toHaveLength(2);
    expect(screen.queryByText(/the endpoint answers|merged/)).toBeNull();
  });

  it('ticks a check on its exact doc line, then asks the caller to re-read', async () => {
    mocks.togglePlanCheckbox.mockResolvedValue({ path: 'phase-3.md', content: DOC.replace('- [ ] [MANUAL] check', '- [x] [MANUAL] check') });
    const onChanged = vi.fn();
    render(<ManualChecklist taskId={9} phaseId={12} path="phase-3.md" version={null} onChanged={onChanged} />);
    const box = await screen.findByRole('checkbox', { name: 'check the dashboard by hand' });
    await act(async () => {
      fireEvent.click(box);
    });
    expect(mocks.togglePlanCheckbox).toHaveBeenCalledWith(9, 'phase-3.md', 5, true);
    expect(onChanged).toHaveBeenCalledTimes(1);
    expect((screen.getByRole('checkbox', { name: 'check the dashboard by hand' }) as HTMLInputElement).checked).toBe(true);
  });

  it('says that a tick taken during the checks is saved after them', async () => {
    mocks.togglePlanCheckbox.mockResolvedValue({
      path: 'phase-3.md',
      content: DOC.replace('- [ ] [MANUAL] check', '- [x] [MANUAL] check'),
      deferredLines: [5],
    });
    render(<ManualChecklist taskId={9} path="phase-3.md" version={null} onChanged={vi.fn()} />);
    const box = await screen.findByRole('checkbox', { name: 'check the dashboard by hand' });
    expect(screen.queryByRole('status')).toBeNull();
    await act(async () => {
      fireEvent.click(box);
    });
    expect((screen.getByRole('checkbox', { name: 'check the dashboard by hand' }) as HTMLInputElement).checked).toBe(true);
    expect(screen.getByRole('status').textContent).toContain('saved once the review and verification end');
  });

  it('shows a refused tick and keeps the box as it was', async () => {
    mocks.togglePlanCheckbox.mockRejectedValue(new Error('the doc changed under you'));
    const onChanged = vi.fn();
    render(<ManualChecklist taskId={9} phaseId={12} path="phase-3.md" version={null} onChanged={onChanged} />);
    const box = (await screen.findByRole('checkbox', { name: 'check the dashboard by hand' })) as HTMLInputElement;
    await act(async () => {
      fireEvent.click(box);
    });
    expect(screen.getByRole('alert').textContent).toBe('the doc changed under you');
    expect(box.checked).toBe(false);
    expect(onChanged).not.toHaveBeenCalled();
  });

  it('copies a [MANUAL] command as checkCommand of it once the checkout is ready (SC-6)', async () => {
    const checkout = {
      exists: true as const,
      path: '/wt/swarmery/check-12',
      repoRoot: '/Volumes/Work/swarmery',
      ref: 'origin/swarm/phase-12',
      refKind: 'run-branch' as const,
      commit: '0123456789abcdef0123456789abcdef01234567',
      subject: 'feat: the thing',
      fetched: false,
      dirtyFiles: [],
    };
    mocks.fetchPlanDoc.mockResolvedValue({
      path: 'phase-3.md',
      content: DOC.replace('check the dashboard by hand', 'run `npm --prefix tools/swarmery/web run dev` and open it'),
    });
    mocks.fetchCheckCheckout.mockResolvedValue(checkout);
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    render(<ManualChecklist taskId={9} phaseId={12} path="phase-3.md" version={null} onChanged={vi.fn()} />);
    expect(await screen.findByText('/wt/swarmery/check-12')).toBeTruthy();
    const copy = screen.getByRole('button', { name: /copy: npm --prefix tools\/swarmery\/web run dev/ });
    await act(async () => {
      fireEvent.click(copy);
    });
    expect(writeText).toHaveBeenCalledWith(checkCommand('npm --prefix tools/swarmery/web run dev', checkout));
    expect(mocks.fetchCheckCheckout).toHaveBeenCalledWith(9, 12);
  });

  it('shows a command without a copy button before the checkout is ready (SC-6)', async () => {
    mocks.fetchPlanDoc.mockResolvedValue({
      path: 'phase-3.md',
      content: DOC.replace('check the dashboard by hand', 'run `make dev` and open it'),
    });
    render(<ManualChecklist taskId={9} phaseId={12} path="phase-3.md" version={null} onChanged={vi.fn()} />);
    expect(await screen.findByRole('button', { name: 'Prepare the check' })).toBeTruthy();
    expect(screen.getAllByText('make dev').length).toBeGreaterThan(0);
    expect(screen.queryByRole('button', { name: /copy: make dev/ })).toBeNull();
  });
});
