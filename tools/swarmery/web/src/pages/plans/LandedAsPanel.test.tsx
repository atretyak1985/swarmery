import { cleanup, fireEvent, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PhaseCloseError } from '../../api/phaseState';
import { render } from '../../test/render';
import { LandedAsPanel } from './LandedAsPanel';

const api = vi.hoisted(() => ({ closePhase: vi.fn() }));
vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return { ...real, closePhase: api.closePhase };
});

beforeEach(() => {
  api.closePhase.mockReset();
});
afterEach(cleanup);

function renderPanel(): ReturnType<typeof vi.fn> {
  const onChanged = vi.fn();
  render(<LandedAsPanel taskId={9} phaseId={207} terms={null} onChanged={onChanged} />);
  return onChanged;
}

function name(ref: string): void {
  fireEvent.change(screen.getByRole('textbox'), { target: { value: ref } });
  fireEvent.click(screen.getByRole('button', { name: /Close as landed/ }));
}

describe('LandedAsPanel', () => {
  it('sends the named change request and re-reads the phase', async () => {
    api.closePhase.mockResolvedValue({});
    const onChanged = renderPanel();
    expect(screen.getByRole('button', { name: /Close as landed/ })).toHaveProperty('disabled', true);
    name(' #817 ');
    await waitFor(() => expect(onChanged).toHaveBeenCalled());
    expect(api.closePhase).toHaveBeenCalledWith(9, 207, { changeRequest: '#817' });
  });

  it('says that the named one is not merged', async () => {
    api.closePhase.mockRejectedValue(new PhaseCloseError(409, { error: 'x', code: 'change-not-merged' }, 'f'));
    const onChanged = renderPanel();
    name('817');
    expect((await screen.findByRole('alert')).textContent).toMatch(/not merged/);
    expect(onChanged).not.toHaveBeenCalled();
  });

  it('lists what the branch still holds and deletes it only on a second yes', async () => {
    api.closePhase.mockRejectedValueOnce(
      new PhaseCloseError(409, { error: 'x', code: 'branch-not-landed', base: 'origin/main', paths: ['a.go'] }, 'f'),
    );
    api.closePhase.mockResolvedValueOnce({});
    const onChanged = renderPanel();
    name('817');
    expect(await screen.findByText('a.go')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /delete the branch/ }));
    await waitFor(() => expect(onChanged).toHaveBeenCalled());
    expect(api.closePhase).toHaveBeenLastCalledWith(9, 207, { changeRequest: '817', dropBranch: true });
  });
});
