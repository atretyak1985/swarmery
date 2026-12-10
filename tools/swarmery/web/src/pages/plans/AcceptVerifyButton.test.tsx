// @vitest-environment jsdom
//
// The **Accept without verdict** action (verify-inconclusive-lifecycle phase 2):
// offered only when the server says `canAcceptVerify`, asks for a reason in a
// labelled inline input (no browser dialog), Enter submits, Escape cancels and
// focus returns to the action.

import { cleanup, fireEvent, render, screen } from '../../test/render';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AcceptVerifyButton } from './phaseChips';

afterEach(cleanup);

const idle = { busy: new Set<number>(), start: vi.fn() };

describe('AcceptVerifyButton', () => {
  it('renders nothing when canAcceptVerify is false', () => {
    const { container } = render(
      <AcceptVerifyButton phase={{ id: 11, canAcceptVerify: false }} accept={idle} size="row" />,
    );
    expect(container.textContent).toBe('');
    expect(screen.queryByRole('button', { name: /accept without verdict/i })).toBeNull();
  });

  it('renders nothing when canAcceptVerify is absent (older daemon)', () => {
    const { container } = render(<AcceptVerifyButton phase={{ id: 11 }} accept={idle} size="row" />);
    expect(container.textContent).toBe('');
  });

  it('renders nothing without an accept control', () => {
    const { container } = render(<AcceptVerifyButton phase={{ id: 11, canAcceptVerify: true }} size="row" />);
    expect(container.textContent).toBe('');
  });

  it('asks for a reason inline and submits it on Enter', () => {
    const start = vi.fn();
    render(<AcceptVerifyButton phase={{ id: 11, canAcceptVerify: true }} accept={{ busy: new Set(), start }} size="panel" />);
    fireEvent.click(screen.getByRole('button', { name: /accept without verdict/i }));
    const input = screen.getByLabelText(/reason/i);
    expect(document.activeElement).toBe(input);
    // An empty reason is not sent.
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(start).not.toHaveBeenCalled();
    fireEvent.change(input, { target: { value: 'checked by hand' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(start).toHaveBeenCalledWith(11, 'checked by hand');
  });

  it('cancels on Escape and returns focus to the action', () => {
    const start = vi.fn();
    render(<AcceptVerifyButton phase={{ id: 11, canAcceptVerify: true }} accept={{ busy: new Set(), start }} size="row" />);
    fireEvent.click(screen.getByRole('button', { name: /accept without verdict/i }));
    const input = screen.getByLabelText(/reason/i);
    fireEvent.change(input, { target: { value: 'half typed' } });
    fireEvent.keyDown(input, { key: 'Escape' });
    expect(screen.queryByLabelText(/reason/i)).toBeNull();
    expect(start).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: /accept without verdict/i }));
  });

  it('is disabled while the request is in flight', () => {
    render(
      <AcceptVerifyButton phase={{ id: 11, canAcceptVerify: true }} accept={{ busy: new Set([11]), start: vi.fn() }} size="row" />,
    );
    const btn = screen.getByRole('button', { name: /accepting/i });
    expect((btn as HTMLButtonElement).disabled).toBe(true);
  });
});
