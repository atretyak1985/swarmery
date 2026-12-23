// @vitest-environment jsdom
//
// The page's own window buttons: only when the shell hid the system's, and given
// back when the page lets go of them.

import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '../test/render';
import { WindowButtons } from './WindowButtons';

function installShell(answer: () => Promise<unknown>) {
  const invoke = vi.fn((_cmd: string, _args?: unknown) => answer());
  vi.stubGlobal('__TAURI__', { core: { invoke }, event: { listen: vi.fn() } });
  return invoke;
}

async function mount(): Promise<() => void> {
  const { unmount } = render(<WindowButtons />);
  await act(async () => {
    await Promise.resolve();
  });
  return unmount;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('WindowButtons', () => {
  it('draws nothing in a browser', async () => {
    await mount();
    expect(screen.queryAllByRole('button')).toEqual([]);
  });

  it('leaves the system buttons alone when the shell refuses or is too old', async () => {
    installShell(async () => false);
    await mount();
    expect(screen.queryAllByRole('button')).toEqual([]);
    cleanup();
    installShell(async () => Promise.reject(new Error('command not found')));
    await mount();
    expect(screen.queryAllByRole('button')).toEqual([]);
  });

  it('sends each click to the shell and gives the buttons back on unmount', async () => {
    const invoke = installShell(async () => true);
    const unmount = await mount();
    for (const name of ['close window', 'minimize window', 'toggle full screen']) {
      fireEvent.click(screen.getByRole('button', { name }));
    }
    expect(invoke.mock.calls).toEqual([
      ['own_window_buttons', { own: true }],
      ['window_action', { action: 'close' }],
      ['window_action', { action: 'minimize' }],
      ['window_action', { action: 'fullscreen' }],
    ]);
    unmount();
    expect(invoke).toHaveBeenLastCalledWith('own_window_buttons', { own: false });
  });
});
