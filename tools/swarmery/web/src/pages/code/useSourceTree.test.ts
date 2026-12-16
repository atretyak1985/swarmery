// useSourceTree: one map of loaded folder listings, kept fresh by a 5 s poll.
//
//   SC-9 — every 5000 ms the hook re-asks for the folders that are expanded
//          (the root listing included), so an entry an agent just wrote shows
//          up with no reload; while the tab is hidden it asks for nothing.
//   Collapsed folders drop out of the poll; refresh(true) asks with refresh=1;
//   a root change starts over from the new root's listing.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/code`.

import { act, renderHook } from '../../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SourceEntry } from '../../api/types';
import { fetchSourceTree } from '../../api/source';
import { useSourceTree } from './useSourceTree';

vi.mock('../../api/source', () => ({ fetchSourceTree: vi.fn() }));

const fetchTree = vi.mocked(fetchSourceTree);

function file(name: string): SourceEntry {
  return { name, type: 'file', size: 1, ignored: false, secret: false, status: null, hasChanges: false };
}
function dir(name: string): SourceEntry {
  return { name, type: 'dir', size: 0, ignored: false, secret: false, status: null, hasChanges: false };
}

let visibility: DocumentVisibilityState = 'visible';
/** What the fake server lists per folder; tests mutate it between polls. */
let listing: Record<string, SourceEntry[]> = {};

beforeEach(() => {
  vi.useFakeTimers();
  visibility = 'visible';
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => visibility });
  listing = { '': [dir('src'), file('README.md')], src: [file('a.ts')] };
  fetchTree.mockReset();
  fetchTree.mockImplementation((_slug, _root, path) => Promise.resolve([...(listing[path] ?? [])]));
});

afterEach(() => {
  vi.useRealTimers();
});

/** Let pending fetch promises settle without moving the clock. */
async function flush(): Promise<void> {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
}

function pathsAsked(): string[] {
  return fetchTree.mock.calls.map((c) => c[2]);
}

describe('useSourceTree', () => {
  it('loads the root listing first', async () => {
    const { result } = renderHook(() => useSourceTree('shop', 'r1'));
    await flush();
    expect(fetchTree).toHaveBeenCalledWith('shop', 'r1', '', false);
    expect(result.current.entries['']?.map((e) => e.name)).toEqual(['src', 'README.md']);
  });

  it('SC-9: re-fetches expanded folders after 5000 ms and shows a new entry', async () => {
    const { result } = renderHook(() => useSourceTree('shop', 'r1'));
    await flush();
    act(() => {
      result.current.expand('src');
    });
    await flush();
    expect(result.current.expanded.has('src')).toBe(true);
    expect(result.current.entries.src?.map((e) => e.name)).toEqual(['a.ts']);

    // An agent writes a file; nothing is asked before the poll fires.
    listing = { ...listing, src: [file('a.ts'), file('new.ts')] };
    fetchTree.mockClear();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(4999);
    });
    expect(fetchTree).not.toHaveBeenCalled();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    expect(pathsAsked().sort()).toEqual(['', 'src']);
    expect(result.current.entries.src?.map((e) => e.name)).toEqual(['a.ts', 'new.ts']);
  });

  it('SC-9: a hidden tab does not poll', async () => {
    const { result } = renderHook(() => useSourceTree('shop', 'r1'));
    await flush();
    act(() => {
      result.current.expand('src');
    });
    await flush();
    fetchTree.mockClear();
    visibility = 'hidden';
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15000);
    });
    expect(fetchTree).not.toHaveBeenCalled();
  });

  it('drops a collapsed folder from the poll', async () => {
    const { result } = renderHook(() => useSourceTree('shop', 'r1'));
    await flush();
    act(() => {
      result.current.expand('src');
    });
    await flush();
    act(() => {
      result.current.collapse('src');
    });
    expect(result.current.expanded.has('src')).toBe(false);
    fetchTree.mockClear();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(pathsAsked()).toEqual(['']);
  });

  it('refresh(true) asks every expanded folder with refresh=1', async () => {
    const { result } = renderHook(() => useSourceTree('shop', 'r1'));
    await flush();
    fetchTree.mockClear();
    act(() => {
      result.current.refresh(true);
    });
    await flush();
    expect(fetchTree).toHaveBeenCalledWith('shop', 'r1', '', true);
  });

  it('starts over when the root changes', async () => {
    const { result, rerender } = renderHook(({ root }) => useSourceTree('shop', root), {
      initialProps: { root: 'r1' },
    });
    await flush();
    act(() => {
      result.current.expand('src');
    });
    await flush();
    fetchTree.mockClear();
    rerender({ root: 'r2' });
    await flush();
    expect(fetchTree).toHaveBeenCalledWith('shop', 'r2', '', false);
    expect(fetchTree.mock.calls.every((c) => c[1] === 'r2')).toBe(true);
    expect(result.current.expanded.has('src')).toBe(false);
  });

  it('keeps a folder error per path', async () => {
    fetchTree.mockImplementation((_s, _r, path) =>
      path === 'src' ? Promise.reject(new Error('permission denied')) : Promise.resolve([dir('src')]),
    );
    const { result } = renderHook(() => useSourceTree('shop', 'r1'));
    await flush();
    act(() => {
      result.current.expand('src');
    });
    await flush();
    expect(result.current.errors.src).toBe('permission denied');
  });
});
