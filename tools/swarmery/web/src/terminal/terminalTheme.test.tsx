import { act, cleanup, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { ANSI_LIGHT, getTerminalTheme, useTerminalTheme } from './terminalTheme';

function luminance(hex: string): number {
  const ch = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * (ch[0] ?? 0) + 0.7152 * (ch[1] ?? 0) + 0.0722 * (ch[2] ?? 0);
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return ((hi ?? 0) + 0.05) / ((lo ?? 0) + 0.05);
}

describe('getTerminalTheme', () => {
  it('returns a light surface for light mode and a dark one for dark mode', () => {
    expect(getTerminalTheme('light').background).toBe('#f7f5f0');
    expect(getTerminalTheme('dark').background).toBe('#0e0f12');
  });

  it('uses supplied tokens for the surface colours', () => {
    const t = getTerminalTheme('light', { background: '#fff', foreground: '#111', cursor: '#222', selection: '#333' });
    expect(t).toMatchObject({ background: '#fff', foreground: '#111', cursor: '#222', selectionBackground: '#333' });
  });

  it('keeps every light ANSI colour at AA contrast on white and the light page', () => {
    for (const [name, hex] of Object.entries(ANSI_LIGHT)) {
      expect(contrast(hex as string, '#ffffff'), name).toBeGreaterThanOrEqual(4.5);
      expect(contrast(hex as string, '#f7f5f0'), name).toBeGreaterThanOrEqual(4.5);
    }
  });
});

describe('useTerminalTheme', () => {
  afterEach(() => {
    // Unmount first: resetting the attribute under a mounted hook fires its
    // MutationObserver, and the React update it schedules would run after
    // jsdom is torn down ("window is not defined" in CI).
    cleanup();
    delete document.documentElement.dataset.mode;
    document.documentElement.style.removeProperty('--color-bg');
  });

  it('updates live when the app mode attribute flips, without a remount', async () => {
    document.documentElement.dataset.mode = 'dark';
    const { result } = renderHook(() => useTerminalTheme());
    expect(result.current.black).toBe('#0b0d10');
    await act(async () => {
      document.documentElement.dataset.mode = 'light';
      await Promise.resolve();
    });
    expect(result.current.black).toBe('#201c16');
  });

  it('reads the background from the --color-bg token', async () => {
    document.documentElement.dataset.mode = 'light';
    document.documentElement.style.setProperty('--color-bg', '#abcdef');
    const { result } = renderHook(() => useTerminalTheme());
    expect(result.current.background).toBe('#abcdef');
  });
});
