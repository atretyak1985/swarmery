// @vitest-environment jsdom
//
// PlanFilesView on its own, over a fake PlanFilesSource (sdd-repo-specs
// phase 5): the contract the planning wizard reuses — a source parameter, the
// active file owned by the caller, tabs kept per `source.key`.

import { useState } from 'react';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor, within } from '../../../test/render';
import type { PlanFileEntry, PlanFilesSource } from './planFilesSource';
import { PlanFilesView } from './PlanFilesView';

vi.mock('../../../lib/markdown', () => ({
  Markdown: ({ text }: { text: string }) => <div data-testid="rendered">{text}</div>,
}));

const MOD = '2026-12-10T10:00:00Z';
const FILES: PlanFileEntry[] = [
  { path: 'contracts', type: 'dir', size: 0, modTime: MOD, editable: false },
  { path: 'contracts/a.md', type: 'file', size: 4, modTime: MOD, editable: true },
  { path: 'contracts/api.json', type: 'file', size: 2, modTime: MOD, editable: false },
  { path: 'README.md', type: 'file', size: 9, modTime: MOD, editable: true },
  { path: 'spec.md', type: 'file', size: 9, modTime: MOD, editable: true },
];

function fakeSource(key: string, opts: { readOnly?: boolean } = {}): PlanFilesSource & { saved: string[] } {
  const saved: string[] = [];
  const src: PlanFilesSource & { saved: string[] } = {
    key,
    saved,
    list: () => Promise.resolve({ files: FILES, truncated: false }),
    read: (path) => Promise.resolve({ content: `text of ${path}` }),
  };
  if (opts.readOnly !== true) {
    src.save = (path, content) => {
      saved.push(`${path}=${content}`);
      return Promise.resolve();
    };
  }
  return src;
}

function Harness({
  source,
  initial,
  onQuote,
}: {
  source: PlanFilesSource;
  initial: string | null;
  onQuote?: (q: { path: string; text: string }) => void;
}): JSX.Element {
  const [active, setActive] = useState<string | null>(initial);
  return (
    <>
      <output data-testid="active">{active ?? ''}</output>
      <PlanFilesView source={source} activePath={active} onActivePathChange={setActive} {...(onQuote ? { onQuote } : {})} />
    </>
  );
}

function mount(source: PlanFilesSource, initial: string | null, onQuote?: (q: { path: string; text: string }) => void): void {
  const router = createMemoryRouter([
    { path: '/', element: <Harness source={source} initial={initial} {...(onQuote ? { onQuote } : {})} /> },
  ]);
  render(<RouterProvider router={router} />);
}

const active = (): string => screen.getByTestId('active').textContent ?? '';
const tabNames = (): string[] =>
  within(screen.getByRole('tablist', { name: 'Open files' }))
    .getAllByRole('tab')
    .map((t) => t.getAttribute('title') ?? '');

beforeEach(() => {
  sessionStorage.clear();
  localStorage.clear();
});
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('SC-8 — PlanFilesView over a fake source', () => {
  it('SC-8: the tree lists every file, folders unfolding on a click', async () => {
    mount(fakeSource('t1'), null);
    const tree = await screen.findByRole('tree', { name: 'plan files' });
    for (const name of ['contracts', 'README.md', 'spec.md']) within(tree).getByRole('treeitem', { name });
    expect(within(tree).queryByRole('treeitem', { name: 'a.md' })).toBeNull();
    fireEvent.click(within(tree).getByRole('treeitem', { name: 'contracts' }));
    within(tree).getByRole('treeitem', { name: 'a.md' });
    within(tree).getByRole('treeitem', { name: 'api.json' });
  });

  it('SC-8: a first visit opens the README; nothing stored opens nothing after the last tab closes', async () => {
    mount(fakeSource('t2'), null);
    await waitFor(() => {
      expect(active()).toBe('README.md');
    });
    fireEvent.click(screen.getByRole('button', { name: 'Close README.md' }));
    await waitFor(() => {
      expect(active()).toBe('');
    });
    await screen.findByText('pick a file from the tree');
    expect(screen.queryByRole('tablist', { name: 'Open files' })).toBeNull();
  });

  it('SC-8: a close in the same tick the README opened is not undone', async () => {
    mount(fakeSource('t2b'), null);
    // Click the close button from a MutationObserver: the first moment the
    // tab is in the DOM, ahead of any effect the opening render left pending.
    const clicked = new Promise<void>((resolve) => {
      const seen = new MutationObserver(() => {
        const button = screen.queryByRole('button', { name: 'Close README.md' });
        if (button === null) return;
        seen.disconnect();
        fireEvent.click(button);
        resolve();
      });
      seen.observe(document.body, { childList: true, subtree: true, characterData: true });
    });
    await clicked;
    await screen.findByText('pick a file from the tree');
    expect(active()).toBe('');
    expect(screen.queryByRole('tablist', { name: 'Open files' })).toBeNull();
  });

  it('SC-8: two files give two tabs; closing the active one activates the other', async () => {
    mount(fakeSource('t3'), 'README.md');
    await screen.findByText('text of README.md');
    fireEvent.click(await screen.findByRole('treeitem', { name: 'spec.md' }));
    await screen.findByText('text of spec.md');
    expect(tabNames()).toEqual(['README.md', 'spec.md']);
    expect(active()).toBe('spec.md');

    fireEvent.click(screen.getByRole('button', { name: 'Close spec.md' }));
    await screen.findByText('text of README.md');
    expect(tabNames()).toEqual(['README.md']);
    expect(active()).toBe('README.md');
  });

  it('SC-8: a remount with the same source.key restores both tabs', async () => {
    mount(fakeSource('t4'), 'README.md');
    fireEvent.click(await screen.findByRole('treeitem', { name: 'spec.md' }));
    await waitFor(() => {
      expect(tabNames()).toEqual(['README.md', 'spec.md']);
    });
    cleanup();

    mount(fakeSource('t4'), null);
    await waitFor(() => {
      expect(tabNames()).toEqual(['README.md', 'spec.md']);
    });
    expect(active()).toBe('spec.md');
    cleanup();

    // Another key keeps its own tabs.
    mount(fakeSource('t4-other'), 'spec.md');
    await waitFor(() => {
      expect(tabNames()).toEqual(['spec.md']);
    });
  });

  it('SC-8: markdown reads as Source by default, then Preview and Edit', async () => {
    mount(fakeSource('t5'), 'README.md');
    await screen.findByText('text of README.md');
    expect(screen.getByRole('button', { name: 'Source' }).getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    expect(screen.getByTestId('rendered').textContent).toBe('text of README.md');
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    await screen.findByRole('textbox', { name: 'plan doc source' });
  });

  it('SC-8: a .json file has no Preview or Edit controls', async () => {
    mount(fakeSource('t6'), 'contracts/api.json');
    await screen.findByText('text of contracts/api.json');
    expect(screen.queryByRole('button', { name: 'Preview' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
  });

  it('SC-8: a source without save offers no Edit', async () => {
    mount(fakeSource('t7', { readOnly: true }), 'README.md');
    await screen.findByText('text of README.md');
    expect(screen.getByRole('button', { name: 'Preview' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull();
  });

  it('SC-8: leaving a dirty Edit asks first, and keeps the draft on no', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    mount(fakeSource('t8'), 'README.md');
    await screen.findByText('text of README.md');
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    const ta = (await screen.findByRole('textbox', { name: 'plan doc source' })) as HTMLTextAreaElement;
    await waitFor(() => {
      expect(ta.value).toBe('text of README.md');
    });
    fireEvent.change(ta, { target: { value: 'changed' } });
    fireEvent.click(screen.getByRole('button', { name: 'Source' }));
    expect(confirm).toHaveBeenCalledWith('Discard unsaved changes to README.md?');
    expect((screen.getByRole('textbox', { name: 'plan doc source' }) as HTMLTextAreaElement).value).toBe('changed');
  });

  it('SC-8: Save writes through the source', async () => {
    const source = fakeSource('t9');
    mount(source, 'spec.md');
    await screen.findByText('text of spec.md');
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));
    const ta = (await screen.findByRole('textbox', { name: 'plan doc source' })) as HTMLTextAreaElement;
    await waitFor(() => {
      expect(ta.value).toBe('text of spec.md');
    });
    fireEvent.change(ta, { target: { value: 'new spec' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(source.saved).toEqual(['spec.md=new spec']);
    });
  });

  it('a quote button exists only with onQuote', async () => {
    mount(fakeSource('t10'), 'README.md');
    await screen.findByText('text of README.md');
    expect(screen.queryByRole('button', { name: 'quote selection' })).toBeNull();
    cleanup();

    const onQuote = vi.fn();
    mount(fakeSource('t11'), 'README.md', onQuote);
    const text = await screen.findByText('text of README.md');
    const range = document.createRange();
    range.selectNodeContents(text);
    window.getSelection()?.removeAllRanges();
    window.getSelection()?.addRange(range);
    fireEvent.click(screen.getByRole('button', { name: 'quote selection' }));
    expect(onQuote).toHaveBeenCalledWith({ path: 'README.md', text: 'text of README.md' });
  });
});
