// @vitest-environment jsdom
//
// RootSwitcher — which checkout the Code tree shows.
//
//   SC-3 — the main checkout and every worktree are listed, grouped by their
//          repository (<optgroup>); the main checkout reads "main checkout",
//          a worktree its branch; a Kind=project root reads "Whole project".
//          Picking one calls onChange with its id; ⟳ asks for a forced refresh.
//   defaultRootId — the main checkout, else the project root, else the first.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/code`.

import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SourceRoot } from '../../api/types';
import { cleanup, fireEvent, render, screen, within } from '../../test/render';
import { RootSwitcher, defaultRootId } from './RootSwitcher';

const PROJECT: SourceRoot = { id: 'p0', path: '/w/mono', repo: '', branch: '', kind: 'project', isMain: false };
const API_MAIN: SourceRoot = { id: 'r1', path: '/w/mono/api', repo: '/w/mono/api', branch: 'main', kind: 'checkout', isMain: true };
const API_WT: SourceRoot = {
  id: 'r2',
  path: '/w/.wt/api-feat',
  repo: '/w/mono/api',
  branch: 'feat/tree',
  kind: 'worktree',
  isMain: false,
};
const WEB_MAIN: SourceRoot = { id: 'r3', path: '/w/mono/web', repo: '/w/mono/web', branch: 'main', kind: 'checkout', isMain: true };

afterEach(cleanup);

describe('RootSwitcher', () => {
  it('SC-3: lists the main checkout and the worktrees grouped by repo', () => {
    render(<RootSwitcher roots={[PROJECT, API_MAIN, API_WT, WEB_MAIN]} value="r1" onChange={vi.fn()} onRefresh={vi.fn()} />);
    const select = screen.getByRole('combobox');
    const groups = select.querySelectorAll('optgroup');
    expect([...groups].map((g) => g.label)).toEqual(['api', 'web']);
    const api = groups[0] as HTMLOptGroupElement;
    expect([...api.querySelectorAll('option')].map((o) => [o.value, o.textContent])).toEqual([
      ['r1', 'main checkout'],
      ['r2', 'feat/tree'],
    ]);
    const whole = within(select).getByRole('option', { name: 'Whole project' }) as HTMLOptionElement;
    expect(whole.value).toBe('p0');
    expect((select as HTMLSelectElement).value).toBe('r1');
  });

  it('SC-3: picking a root calls onChange with its id', () => {
    const onChange = vi.fn();
    render(<RootSwitcher roots={[API_MAIN, API_WT]} value="r1" onChange={onChange} onRefresh={vi.fn()} />);
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'r2' } });
    expect(onChange).toHaveBeenCalledWith('r2');
  });

  it('⟳ asks for a refresh', () => {
    const onRefresh = vi.fn();
    render(<RootSwitcher roots={[API_MAIN]} value="r1" onChange={vi.fn()} onRefresh={onRefresh} />);
    fireEvent.click(screen.getByRole('button', { name: /refresh/i }));
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });

  it('labels a detached worktree by its folder', () => {
    const detached = { ...API_WT, branch: '' };
    render(<RootSwitcher roots={[API_MAIN, detached]} value="r1" onChange={vi.fn()} onRefresh={vi.fn()} />);
    expect(within(screen.getByRole('combobox')).getByRole('option', { name: /api-feat/ })).toBeTruthy();
  });
});

describe('defaultRootId', () => {
  it('prefers the main checkout, then the project root, then the first root', () => {
    expect(defaultRootId([PROJECT, API_MAIN, API_WT])).toBe('r1');
    expect(defaultRootId([API_WT, PROJECT])).toBe('p0');
    expect(defaultRootId([API_WT])).toBe('r2');
    expect(defaultRootId([])).toBeNull();
  });
});
