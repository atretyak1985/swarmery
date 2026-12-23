// @vitest-environment jsdom
//
// Settings → This machine → Notch widget: no row where the notch is not
// installed, one click switches it, and a failure shows the real state.

import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { type NotchStatus, fetchNotch, setNotchEnabled } from '../../api/notch';
import { PageDetail } from '../../components/place/PageDetail';
import { useNotchToggle } from './useNotchToggle';

vi.mock('../../api/notch', () => ({ fetchNotch: vi.fn(), setNotchEnabled: vi.fn() }));

const ON: NotchStatus = { installed: true, enabled: true, running: true };
const OFF: NotchStatus = { installed: true, enabled: false, running: false };

function Probe(): JSX.Element {
  return <PageDetail kind="k" title="probe" toggles={useNotchToggle()} />;
}

function show(): void {
  render(
    <MemoryRouter>
      <Probe />
    </MemoryRouter>,
  );
}

const checked = (): string | null => screen.getByRole('switch', { name: 'Notch widget' }).getAttribute('aria-checked');

beforeEach(() => vi.resetAllMocks());
afterEach(cleanup);

describe('useNotchToggle', () => {
  it('shows no row where the notch is not installed', async () => {
    vi.mocked(fetchNotch).mockResolvedValue({ installed: false, enabled: false, running: false });
    show();
    await waitFor(() => expect(fetchNotch).toHaveBeenCalled());
    expect(screen.queryByRole('switch')).toBeNull();
  });

  it('switches the notch off and on', async () => {
    vi.mocked(fetchNotch).mockResolvedValue(ON);
    vi.mocked(setNotchEnabled).mockResolvedValueOnce(OFF).mockResolvedValueOnce(ON);
    show();
    fireEvent.click(await screen.findByRole('switch'));
    await waitFor(() => expect(checked()).toBe('false'));
    expect(setNotchEnabled).toHaveBeenLastCalledWith(false);
    fireEvent.click(screen.getByRole('switch'));
    await waitFor(() => expect(checked()).toBe('true'));
    expect(setNotchEnabled).toHaveBeenLastCalledWith(true);
  });

  it('shows a notch closed with Quit as off, and one click starts it', async () => {
    vi.mocked(fetchNotch).mockResolvedValue({ ...ON, running: false });
    vi.mocked(setNotchEnabled).mockResolvedValue(ON);
    show();
    fireEvent.click(await screen.findByRole('switch'));
    await waitFor(() => expect(checked()).toBe('true'));
    expect(setNotchEnabled).toHaveBeenCalledWith(true);
  });

  it('says so when the switch failed, and keeps the real state', async () => {
    vi.mocked(fetchNotch).mockResolvedValue(ON);
    vi.mocked(setNotchEnabled).mockRejectedValue(new Error('500'));
    show();
    fireEvent.click(await screen.findByRole('switch'));
    expect(await screen.findByText(/could not be switched/)).toBeTruthy();
    expect(checked()).toBe('true');
  });
});
