import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TruncatedText } from './TruncatedText';

function stubWidths(scroll: number, client: number): void {
  vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockReturnValue(scroll);
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(client);
}

describe('TruncatedText', () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it('is a single truncated line', () => {
    stubWidths(50, 100);
    render(<TruncatedText text="short" />);
    expect(screen.getByText('short').className).toContain('truncate');
  });

  it('carries no tip when the text fits', () => {
    stubWidths(50, 100);
    render(<TruncatedText text="short" />);
    expect(screen.getByText('short').hasAttribute('data-tip')).toBe(false);
  });

  it('carries the full text as a tip when it overflows', () => {
    stubWidths(300, 100);
    render(<TruncatedText text="a very long meta line" mono />);
    const el = screen.getByText('a very long meta line');
    expect(el.getAttribute('data-tip')).toBe('a very long meta line');
    expect(el.hasAttribute('data-tip-mono')).toBe(true);
  });
});
