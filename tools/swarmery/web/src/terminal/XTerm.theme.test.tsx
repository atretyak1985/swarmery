// The terminal follows the app theme live: flipping data-mode on <html> updates
// the existing xterm instance's options.theme, and does not recreate it.

import { act } from '@testing-library/react';
import { render } from '../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

interface FakeTerm {
  options: { theme?: { background?: string; black?: string } };
}
const created: FakeTerm[] = [];

vi.mock('@xterm/xterm', () => ({
  Terminal: class {
    cols = 80;
    rows = 24;
    options: FakeTerm['options'];
    constructor(options: FakeTerm['options']) {
      this.options = { ...options };
      created.push(this);
    }
    loadAddon(): void {}
    open(): void {}
    focus(): void {}
    write(): void {}
    clear(): void {}
    dispose(): void {}
    onData(): { dispose: () => void } {
      return { dispose: () => undefined };
    }
    onResize(): { dispose: () => void } {
      return { dispose: () => undefined };
    }
  },
}));
vi.mock('@xterm/addon-fit', () => ({
  FitAddon: class {
    fit(): void {}
  },
}));
vi.mock('@xterm/xterm/css/xterm.css', () => ({}));

import { XTerm } from './XTerm';

class FakeSocket {
  static OPEN = 1;
  readyState = 0;
  binaryType = '';
  onopen: (() => void) | null = null;
  onmessage: (() => void) | null = null;
  onclose: (() => void) | null = null;
  send(): void {}
  close(): void {}
}
class FakeResizeObserver {
  observe(): void {}
  disconnect(): void {}
}

describe('terminal theme', () => {
  beforeEach(() => {
    created.length = 0;
    vi.stubGlobal('WebSocket', FakeSocket);
    vi.stubGlobal('ResizeObserver', FakeResizeObserver);
    document.documentElement.dataset.mode = 'dark';
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    delete document.documentElement.dataset.mode;
  });

  it('switches options.theme on a runtime mode change without recreating the terminal', async () => {
    render(<XTerm cwd="/tmp/project" fontSize={14} />);
    expect(created).toHaveLength(1);
    expect(created[0]?.options.theme?.black).toBe('#0b0d10');

    await act(async () => {
      document.documentElement.dataset.mode = 'light';
      await Promise.resolve();
    });

    expect(created).toHaveLength(1);
    expect(created[0]?.options.theme?.black).toBe('#201c16');
  });
});
