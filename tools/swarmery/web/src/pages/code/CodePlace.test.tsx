// @vitest-environment jsdom
//
// CodePlace — /p/:slug/code: the root switcher over a folder tree, and the
// viewer slot on the right (phase 4 mounts the file viewer there).
//
//   SC-1 — the page lists the default root's tree (main checkout) with the
//          change marks on it; the URL (?root=&file=) is the selection, so a
//          clicked file lands in the URL and in the viewer slot.
//   SC-3 — switching the root rebuilds the tree from the new root's listing
//          and writes ?root=.
//   States: a server error shows the server's text; an empty root says so.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/code`.

import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchSourceRoots, fetchSourceTree } from '../../api/source';
import type { SourceEntry, SourceRoot } from '../../api/types';
import { cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { CodePlace } from './CodePlace';

vi.mock('../../api/source', () => ({
  fetchSourceRoots: vi.fn(),
  fetchSourceTree: vi.fn(),
  fetchSourceFile: vi.fn(() => new Promise(() => {})),
  fetchSourceDiff: vi.fn(() => new Promise(() => {})),
  SourceError: class extends Error {},
}));

const roots = vi.mocked(fetchSourceRoots);
const tree = vi.mocked(fetchSourceTree);

const MAIN: SourceRoot = { id: 'r-main', path: '/w/shop', repo: '/w/shop', branch: 'main', kind: 'checkout', isMain: true };
const WT: SourceRoot = { id: 'r-wt', path: '/w/.wt/shop-x', repo: '/w/shop', branch: 'feat/x', kind: 'worktree', isMain: false };

function entry(name: string, over: Partial<SourceEntry> = {}): SourceEntry {
  return { name, type: 'file', size: 1, ignored: false, secret: false, status: null, hasChanges: false, ...over };
}

const LISTINGS: Record<string, Record<string, SourceEntry[]>> = {
  'r-main': {
    '': [entry('src', { type: 'dir', hasChanges: true }), entry('README.md', { status: 'modified' })],
    src: [entry('a.ts')],
  },
  'r-wt': { '': [entry('agent-notes.md', { status: 'untracked' })] },
};

function Where(): JSX.Element {
  const { search } = useLocation();
  return <div data-testid="search">{search}</div>;
}

function renderAt(url: string): void {
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route
          path="/p/:slug/code"
          element={
            <>
              <CodePlace />
              <Where />
            </>
          }
        />
      </Routes>
    </MemoryRouter>,
  );
}

function search(): URLSearchParams {
  return new URLSearchParams(screen.getByTestId('search').textContent ?? '');
}

function row(name: string): HTMLElement {
  const found = screen.queryAllByRole('treeitem').find((r) => r.dataset.path?.split('/').pop() === name);
  if (found === undefined) throw new Error(`no treeitem ${name}`);
  return found;
}

beforeEach(() => {
  window.localStorage.clear();
  roots.mockReset();
  tree.mockReset();
  roots.mockResolvedValue([MAIN, WT]);
  tree.mockImplementation((_slug, root, path) => Promise.resolve([...(LISTINGS[root]?.[path] ?? [])]));
});

afterEach(cleanup);

describe('CodePlace', () => {
  it('SC-1: renders the main checkout tree with its change marks', async () => {
    renderAt('/p/shop/code');
    const t = await screen.findByRole('tree');
    await waitFor(() => expect(within(t).getAllByRole('treeitem')).toHaveLength(2));
    expect(roots).toHaveBeenCalledWith('shop');
    expect(tree).toHaveBeenCalledWith('shop', 'r-main', '', false);
    expect(within(row('README.md')).getByText('M')).toBeTruthy();
    expect((screen.getByRole('combobox') as HTMLSelectElement).value).toBe('r-main');
  });

  it('SC-1: a clicked file is the selection — in the URL and in the viewer slot', async () => {
    renderAt('/p/shop/code');
    await screen.findByRole('tree');
    await waitFor(() => row('src'));
    fireEvent.click(row('src'));
    await waitFor(() => row('a.ts'));
    fireEvent.click(row('a.ts'));
    await waitFor(() => expect(search().get('file')).toBe('src/a.ts'));
    expect(row('a.ts').getAttribute('aria-selected')).toBe('true');
    expect(screen.getByTestId('code-viewer-slot').textContent).toContain('src/a.ts');
  });

  it('SC-3: switching the root rebuilds the tree and writes ?root=', async () => {
    renderAt('/p/shop/code');
    await screen.findByRole('tree');
    await waitFor(() => row('README.md'));
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'r-wt' } });
    await waitFor(() => row('agent-notes.md'));
    expect(tree).toHaveBeenCalledWith('shop', 'r-wt', '', false);
    expect(screen.queryAllByRole('treeitem')).toHaveLength(1);
    expect(search().get('root')).toBe('r-wt');
    expect(within(row('agent-notes.md')).getByText('U')).toBeTruthy();
  });

  it('opens the root and file named in the URL, unfolding the file’s folders', async () => {
    renderAt('/p/shop/code?root=r-main&file=src%2Fa.ts');
    await waitFor(() => row('a.ts'));
    expect(row('a.ts').getAttribute('aria-selected')).toBe('true');
    expect(screen.getByTestId('code-viewer-slot').textContent).toContain('src/a.ts');
  });

  it('shows the server’s error text', async () => {
    roots.mockRejectedValue(new Error('project directory not found'));
    renderAt('/p/shop/code');
    expect((await screen.findByRole('alert')).textContent).toContain('project directory not found');
  });

  it('says so when the root is empty', async () => {
    roots.mockResolvedValue([MAIN]);
    tree.mockResolvedValue([]);
    renderAt('/p/shop/code');
    expect(await screen.findByText(/empty/i)).toBeTruthy();
  });

  it('restores the tree width from localStorage, clamped to 200–600 px', async () => {
    window.localStorage.setItem('swarmery.code.treeWidth', '900');
    renderAt('/p/shop/code');
    await screen.findByRole('tree');
    const sep = screen.getByRole('separator');
    expect(sep.getAttribute('aria-valuenow')).toBe('600');
    fireEvent.keyDown(sep, { key: 'ArrowLeft' });
    expect(Number(sep.getAttribute('aria-valuenow'))).toBeLessThan(600);
    expect(Number(window.localStorage.getItem('swarmery.code.treeWidth'))).toBeLessThan(600);
  });
});
