// @vitest-environment jsdom
//
// SourceTree — the WebStorm-style folder tree of the Code place.
//
//   SC-10 — role=tree with treeitem rows carrying aria-level / aria-expanded /
//           aria-selected and one roving tab stop; ↑/↓ move to the visible
//           neighbour, → expands a folder then steps into its first child,
//           ← collapses then steps out to the parent, Enter opens a file.
//   SC-1  — git-ignored entries are dimmed (opacity-60), a modified file shows
//           "M", a secret shows the lock, a folder with changes shows a dot.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/code`.

import { useState } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SourceEntry } from '../../api/types';
import { cleanup, fireEvent, render, screen, within } from '../../test/render';
import { iconFor } from './EntryIcon';
import { INDENT_PX, SourceTree } from './SourceTree';

function entry(name: string, over: Partial<SourceEntry> = {}): SourceEntry {
  return { name, type: 'file', size: 1, ignored: false, secret: false, status: null, hasChanges: false, ...over };
}

const LISTING: Record<string, SourceEntry[]> = {
  '': [
    entry('node_modules', { type: 'dir', ignored: true }),
    entry('src', { type: 'dir', hasChanges: true }),
    entry('.env', { secret: true }),
    entry('README.md', { status: 'modified' }),
  ],
  src: [entry('lib', { type: 'dir' }), entry('a.ts', { status: 'added' }), entry('gone.ts', { status: 'deleted' })],
  'src/lib': [entry('deep.ts')],
};

/** Wires expand/collapse into state the way CodePlace does through useSourceTree. */
function Harness({ onOpen }: { onOpen: (path: string) => void }): JSX.Element {
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set(['']));
  const [entries, setEntries] = useState<Record<string, SourceEntry[] | undefined>>({ '': LISTING[''] });
  return (
    <SourceTree
      entries={entries}
      expanded={expanded}
      errors={{}}
      selectedPath="README.md"
      onExpand={(p) => {
        setExpanded((s) => new Set([...s, p]));
        setEntries((e) => ({ ...e, [p]: LISTING[p] ?? [] }));
      }}
      onCollapse={(p) => {
        setExpanded((s) => new Set([...s].filter((x) => x !== p)));
      }}
      onOpen={onOpen}
    />
  );
}

/** The visible row whose entry is called `name` (rows carry their root-relative path in data-path). */
function findItem(name: string): HTMLElement | undefined {
  return screen.queryAllByRole('treeitem').find((r) => r.dataset.path?.split('/').pop() === name);
}
function item(name: string): HTMLElement {
  const row = findItem(name);
  if (row === undefined) throw new Error(`no treeitem ${name}`);
  return row;
}

afterEach(cleanup);

describe('SourceTree', () => {
  it('SC-10: renders a tree of treeitems with the ARIA state on them', () => {
    render(<Harness onOpen={vi.fn()} />);
    const tree = screen.getByRole('tree');
    const rows = within(tree).getAllByRole('treeitem');
    expect(rows).toHaveLength(4);
    expect(item('src').getAttribute('aria-expanded')).toBe('false');
    expect(item('src').getAttribute('aria-level')).toBe('1');
    expect(item('README.md').hasAttribute('aria-expanded')).toBe(false);
    expect(item('README.md').getAttribute('aria-selected')).toBe('true');
    expect(item('src').getAttribute('aria-selected')).toBe('false');
    // One tab stop: the selected row.
    expect(rows.filter((r) => r.tabIndex === 0)).toEqual([item('README.md')]);
  });

  it('SC-10: arrow keys move, expand and collapse; Enter opens', () => {
    const onOpen = vi.fn();
    render(<Harness onOpen={onOpen} />);
    item('README.md').focus();

    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(item('.env'));
    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowUp' });
    expect(document.activeElement).toBe(item('src'));

    // → on a collapsed folder expands it, a second → steps into its first child.
    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowRight' });
    expect(item('src').getAttribute('aria-expanded')).toBe('true');
    expect(item('lib').getAttribute('aria-level')).toBe('2');
    expect(document.activeElement).toBe(item('src'));
    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowRight' });
    expect(document.activeElement).toBe(item('lib'));

    // ↓ walks into the expanded folder's children in order.
    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowDown' });
    expect(document.activeElement).toBe(item('a.ts'));

    // Enter on a file opens it.
    fireEvent.keyDown(document.activeElement as Element, { key: 'Enter' });
    expect(onOpen).toHaveBeenCalledWith('src/a.ts');

    // ← on a file steps out to its parent; ← again collapses the parent.
    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowLeft' });
    expect(document.activeElement).toBe(item('src'));
    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowLeft' });
    expect(item('src').getAttribute('aria-expanded')).toBe('false');
    expect(findItem('a.ts')).toBeUndefined();
  });

  it('clicking a folder toggles it, clicking a file opens it', () => {
    const onOpen = vi.fn();
    render(<Harness onOpen={onOpen} />);
    fireEvent.click(item('src'));
    expect(item('src').getAttribute('aria-expanded')).toBe('true');
    fireEvent.click(item('a.ts'));
    expect(onOpen).toHaveBeenCalledWith('src/a.ts');
    fireEvent.click(item('src'));
    expect(item('src').getAttribute('aria-expanded')).toBe('false');
  });

  it('SC-1: dims ignored entries and marks status, secrets and changed folders', () => {
    render(<Harness onOpen={vi.fn()} />);
    expect(item('node_modules').className).toContain('opacity-60');
    expect(item('src').className).not.toContain('opacity-60');
    expect(within(item('README.md')).getByText('M')).toBeTruthy();
    expect(item('.env').querySelector('[data-icon]')?.getAttribute('data-icon')).toBe('lock');
    expect(within(item('.env')).getByText('secret: content is not shown')).toBeTruthy();
    expect(within(item('src')).getByTestId('changes-dot')).toBeTruthy();
    expect(within(item('README.md')).queryByTestId('changes-dot')).toBeNull();

    fireEvent.click(item('src'));
    expect(within(item('a.ts')).getByText('A')).toBeTruthy();
    const gone = within(item('gone.ts')).getByText('gone.ts');
    expect(gone.className).toContain('line-through');
    expect(within(item('gone.ts')).getByText('D')).toBeTruthy();
  });

  it('puts a chevron on folders only and an icon on every row', () => {
    render(<Harness onOpen={vi.fn()} />);
    expect(item('src').querySelector('[data-chevron]')?.getAttribute('data-chevron')).toBe('closed');
    expect(item('src').querySelector('[data-icon]')?.getAttribute('data-icon')).toBe('folder');
    expect(item('README.md').querySelector('[data-chevron]')).toBeNull();
    expect(item('README.md').querySelector('[data-icon]')?.getAttribute('data-icon')).toBe('badge');
    fireEvent.click(item('src'));
    expect(item('src').querySelector('[data-chevron]')?.getAttribute('data-chevron')).toBe('open');
  });

  it('picks the icon from the entry name', () => {
    const file = (name: string, secret = false) => iconFor({ name, type: 'file', secret });
    expect(file('a.ts')).toMatchObject({ glyph: 'badge', label: 'TS' });
    expect(file('App.tsx').glyph).toBe('atom');
    expect(file('package.json').glyph).toBe('braces');
    expect(file('run.sh').glyph).toBe('terminal');
    expect(file('Makefile').glyph).toBe('terminal');
    expect(file('.gitignore').glyph).toBe('ignore');
    expect(file('.env', true).glyph).toBe('lock');
    expect(file('notes').glyph).toBe('doc');
    expect(iconFor({ name: 'src', type: 'dir', secret: false }).glyph).toBe('folder');
  });

  it('indents one step per level', () => {
    render(<Harness onOpen={vi.fn()} />);
    fireEvent.click(item('src'));
    const top = Number.parseFloat(item('src').style.paddingLeft);
    const child = Number.parseFloat(item('lib').style.paddingLeft);
    expect(child - top).toBe(INDENT_PX);
  });
});
