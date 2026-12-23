// @vitest-environment jsdom
//
// The version text of the status bar: the daemon alone in a browser, the desktop
// app beside it when the app can say its version.

import { afterEach, describe, expect, it, vi } from 'vitest';
import type { HealthResponse } from '../api/types';
import { act, cleanup, render, screen } from '../test/render';
import { VersionLabel } from './VersionLabel';

vi.mock('../lib/health', () => ({
  versionLabel: () => 'v0.2.2',
  versionTitle: () => 'swarmery 0.2.2',
}));

const health = { version: '0.2.2', build: '0.2.2' } as HealthResponse;

function stubApp(invoke: () => Promise<unknown>): void {
  vi.stubGlobal('__TAURI__', { core: { invoke }, event: { listen: vi.fn() } });
}

async function renderLabel(): Promise<void> {
  render(<VersionLabel health={health} />);
  await act(async () => {
    await Promise.resolve();
  });
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('VersionLabel', () => {
  it('names the daemon beside its version', async () => {
    await renderLabel();
    expect(screen.getByText('daemon v0.2.2')).toBeTruthy();
    expect(screen.queryByText(/^app/)).toBeNull();
  });

  it('shows the app version too inside the desktop app', async () => {
    stubApp(async () => ({ app: { version: '0.1.1' } }));
    await renderLabel();
    expect(await screen.findByText('app 0.1.1')).toBeTruthy();
    expect(screen.getByText('daemon v0.2.2')).toBeTruthy();
  });

  it('shows the daemon alone in an app too old to say its version', async () => {
    stubApp(async () => Promise.reject(new Error('unknown command')));
    await renderLabel();
    expect(screen.getByText('daemon v0.2.2')).toBeTruthy();
    expect(screen.queryByText(/^app/)).toBeNull();
  });
});
