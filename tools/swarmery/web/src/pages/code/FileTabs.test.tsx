// @vitest-environment jsdom
//
// FileTabs — the Code place's open files, one tab each, over the viewer —
// and Breadcrumbs, the open file's path above it.
//
//   Tabs: a click activates; × closes; a middle click closes. Closing the
//         active tab activates its right neighbour (its left one when it was
//         last); closing the last tab leaves nothing active.
//   Breadcrumbs: every folder segment is a button that names its path.

import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '../../test/render';
import { Breadcrumbs } from './Breadcrumbs';
import { FileTabs, closeTab, openTab } from './FileTabs';

afterEach(cleanup);

describe('openTab / closeTab', () => {
  it('opens a path once, at the end', () => {
    expect(openTab([], 'a.ts')).toEqual(['a.ts']);
    expect(openTab(['a.ts'], 'b.ts')).toEqual(['a.ts', 'b.ts']);
    const tabs = ['a.ts', 'b.ts'];
    expect(openTab(tabs, 'a.ts')).toBe(tabs);
  });

  it('closing the active tab activates its right neighbour', () => {
    expect(closeTab(['a', 'b', 'c'], 'b', 'b')).toEqual({ tabs: ['a', 'c'], active: 'c' });
  });

  it('closing the active last tab activates its left neighbour', () => {
    expect(closeTab(['a', 'b', 'c'], 'c', 'c')).toEqual({ tabs: ['a', 'b'], active: 'b' });
  });

  it('closing an inactive tab keeps the active one', () => {
    expect(closeTab(['a', 'b', 'c'], 'c', 'a')).toEqual({ tabs: ['b', 'c'], active: 'c' });
  });

  it('closing the only tab leaves nothing active', () => {
    expect(closeTab(['a'], 'a', 'a')).toEqual({ tabs: [], active: null });
  });
});

describe('FileTabs', () => {
  function setup(active = 'src/b.ts') {
    const onActivate = vi.fn();
    const onClose = vi.fn();
    render(<FileTabs tabs={['src/a.ts', 'src/b.ts']} active={active} onActivate={onActivate} onClose={onClose} />);
    return { onActivate, onClose };
  }

  it('renders one tab per open file, named by its file name, the active one selected', () => {
    setup();
    const tabs = screen.getAllByRole('tab');
    expect(tabs.map((t) => t.textContent?.includes('a.ts'))).toEqual([true, false]);
    expect(tabs[1]?.textContent).toContain('b.ts');
    expect(tabs[0]?.getAttribute('aria-selected')).toBe('false');
    expect(tabs[1]?.getAttribute('aria-selected')).toBe('true');
    expect(tabs[0]?.getAttribute('title')).toBe('src/a.ts');
  });

  it('a click activates a tab', () => {
    const { onActivate, onClose } = setup();
    fireEvent.click(screen.getAllByRole('tab')[0] as HTMLElement);
    expect(onActivate).toHaveBeenCalledWith('src/a.ts');
    expect(onClose).not.toHaveBeenCalled();
  });

  it('× closes a tab without activating it', () => {
    const { onActivate, onClose } = setup();
    const first = screen.getAllByRole('tab')[0] as HTMLElement;
    fireEvent.click(within(first).getByRole('button', { name: /close/i }));
    expect(onClose).toHaveBeenCalledWith('src/a.ts');
    expect(onActivate).not.toHaveBeenCalled();
  });

  it('a middle click closes a tab', () => {
    const { onClose } = setup();
    fireEvent(screen.getAllByRole('tab')[1] as HTMLElement, new MouseEvent('auxclick', { bubbles: true, button: 1 }));
    expect(onClose).toHaveBeenCalledWith('src/b.ts');
  });

  it('renders nothing with no open file', () => {
    render(<FileTabs tabs={[]} active={null} onActivate={vi.fn()} onClose={vi.fn()} />);
    expect(screen.queryByRole('tablist')).toBeNull();
  });
});

describe('Breadcrumbs', () => {
  it('shows the path, each folder a button naming its path', () => {
    const onFolder = vi.fn();
    render(<Breadcrumbs path="src/pages/a.ts" onFolder={onFolder} />);
    const nav = screen.getByRole('navigation');
    expect(nav.textContent).toContain('a.ts');
    fireEvent.click(within(nav).getByRole('button', { name: 'pages' }));
    expect(onFolder).toHaveBeenCalledWith('src/pages');
    fireEvent.click(within(nav).getByRole('button', { name: 'src' }));
    expect(onFolder).toHaveBeenLastCalledWith('src');
    expect(within(nav).queryByRole('button', { name: 'a.ts' })).toBeNull();
  });
});
