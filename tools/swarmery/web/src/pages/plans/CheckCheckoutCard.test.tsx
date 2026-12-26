// @vitest-environment jsdom
//
// The check checkout card (plan 102, SC-5): one card per phase above its open
// [MANUAL] criteria — the button before anything is prepared, progress while
// it is, the checkout's path/branch/commit once ready (with an offline warning
// when the daemon could not fetch), and what to do first when the daemon
// refused to touch a checkout that holds someone's work.

import { afterEach, describe, expect, it, vi } from 'vitest';
import type { CheckCheckout } from '../../api/types';
import { cleanup, fireEvent, render, screen } from '../../test/render';
import { CheckCheckoutCard } from './CheckCheckoutCard';
import type { CheckCheckoutView } from './useCheckCheckout';

afterEach(cleanup);

const READY: Extract<CheckCheckout, { exists: true }> = {
  exists: true,
  path: '/wt/swarmery/check-12',
  repoRoot: '/Volumes/Work/swarmery',
  ref: 'origin/swarm/phase-12',
  refKind: 'run-branch',
  commit: '0123456789abcdef0123456789abcdef01234567',
  subject: 'feat: the thing',
  fetched: true,
  dirtyFiles: [],
};

function renderCard(view: CheckCheckoutView, openManual = 1, onPrepare = vi.fn()) {
  render(<CheckCheckoutCard view={view} openManual={openManual} onPrepare={onPrepare} />);
  return onPrepare;
}

describe('CheckCheckoutCard (SC-5)', () => {
  it('none: offers the button, and pressing it prepares the checkout', () => {
    const onPrepare = renderCard({ state: 'none' });
    const btn = screen.getByRole('button', { name: 'Prepare the check' });
    fireEvent.click(btn);
    expect(onPrepare).toHaveBeenCalledTimes(1);
  });

  it('preparing: the button is disabled, with progress text', () => {
    renderCard({ state: 'preparing', checkout: null });
    const btn = screen.getByRole('button', { name: /Preparing/ }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
  });

  it('ready: path, branch, short commit and subject, Update, and the dependencies note', () => {
    const onPrepare = renderCard({ state: 'ready', checkout: READY, offline: false });
    const card = screen.getByTestId('check-checkout-card');
    expect(card.textContent).toContain('/wt/swarmery/check-12');
    expect(card.textContent).toContain('origin/swarm/phase-12');
    expect(card.textContent).toContain('0123456');
    expect(card.textContent).not.toContain('0123456789abcdef');
    expect(card.textContent).toContain('feat: the thing');
    expect(card.textContent).toMatch(/dependencies are not installed/i);
    expect(screen.queryByRole('alert')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Update' }));
    expect(onPrepare).toHaveBeenCalledTimes(1);
  });

  it('offline: the same facts, with a warning that the code may be out of date', () => {
    renderCard({ state: 'ready', checkout: { ...READY, fetched: false }, offline: true });
    expect(screen.getByTestId('check-checkout-card').textContent).toContain('/wt/swarmery/check-12');
    expect(screen.getByRole('alert').textContent).toMatch(/may be out of date/i);
  });

  it('refused: says what to do first, then lists the files', () => {
    renderCard({
      state: 'refused',
      code: 'check-checkout-dirty',
      files: ['src/a.ts', 'notes.txt'],
      message: 'the check checkout holds changes',
      checkout: READY,
    });
    const alert = screen.getByRole('alert');
    const text = alert.textContent ?? '';
    expect(text).toMatch(/commit or remove the changes/i);
    expect(text).toContain('src/a.ts');
    expect(text).toContain('notes.txt');
    expect(text.search(/commit or remove/i)).toBeLessThan(text.indexOf('src/a.ts'));
    expect(screen.getByRole('button', { name: 'Update' })).toBeTruthy();
  });

  it('refused because the checkout moved: the same advice, no file list needed', () => {
    renderCard({ state: 'refused', code: 'check-checkout-moved', files: [], message: 'moved', checkout: READY });
    expect(screen.getByRole('alert').textContent).toMatch(/commit or remove the changes/i);
  });

  it('shows no card when no [MANUAL] box is open', () => {
    renderCard({ state: 'ready', checkout: READY, offline: false }, 0);
    expect(screen.queryByTestId('check-checkout-card')).toBeNull();
  });
});
