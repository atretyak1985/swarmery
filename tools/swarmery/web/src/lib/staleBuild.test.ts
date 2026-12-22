import { beforeEach, describe, expect, it, vi } from 'vitest';
import { isChunkLoadError, reloadForStaleBuild } from './staleBuild';

beforeEach(() => sessionStorage.clear());

describe('isChunkLoadError', () => {
  it.each([
    ['Chrome', 'Failed to fetch dynamically imported module: http://127.0.0.1:7777/assets/Sessions-D4k9y_SB.js'],
    ['Safari / the macOS app', 'Importing a module script failed.'],
    ['Safari, HTML served for the chunk', "'text/html' is not a valid JavaScript MIME type."],
    ['Firefox', 'error loading dynamically imported module: http://127.0.0.1:7777/assets/Sessions-D4k9y_SB.js'],
    ['Vite, stylesheet', 'Unable to preload CSS for /assets/Sessions-abc.css'],
  ])('recognizes the %s message', (_browser, message) => {
    expect(isChunkLoadError(new TypeError(message))).toBe(true);
  });

  it('leaves a real rendering bug and a non-error alone', () => {
    expect(isChunkLoadError(new TypeError("Cannot read properties of undefined (reading 'map')"))).toBe(false);
    expect(isChunkLoadError({ status: 404 })).toBe(false);
    expect(isChunkLoadError(null)).toBe(false);
  });
});

describe('reloadForStaleBuild', () => {
  const stale = new TypeError('Importing a module script failed.');

  it('reloads once, and not again while the failure persists', () => {
    const reload = vi.fn();
    expect(reloadForStaleBuild(stale, 1_000_000, reload)).toBe(true);
    expect(reloadForStaleBuild(stale, 1_005_000, reload)).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('reloads again for a later daemon update', () => {
    const reload = vi.fn();
    reloadForStaleBuild(stale, 1_000_000, reload);
    expect(reloadForStaleBuild(stale, 1_000_000 + 3_600_000, reload)).toBe(true);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it('never reloads for a rendering bug', () => {
    const reload = vi.fn();
    expect(reloadForStaleBuild(new Error('boom'), 1_000_000, reload)).toBe(false);
    expect(reload).not.toHaveBeenCalled();
  });
});
