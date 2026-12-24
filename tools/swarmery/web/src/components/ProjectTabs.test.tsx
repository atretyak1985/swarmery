// @vitest-environment jsdom
//
// Open projects as tabs, each leading back to where its project was left; closing the
// one on screen moves to its neighbour, and "+" opens another.

import { MemoryRouter, useLocation } from 'react-router-dom';
import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { reloadPanels, setPanel } from '../lib/panels';
import { reloadProjectTabs, visitProjectTab } from '../lib/projectTabs';
import { act, cleanup, fireEvent, render, screen } from '../test/render';
import { ProjectTabs } from './ProjectTabs';

const projects = [
  { id: 1, slug: '-w-shop', name: 'Shop' },
  { id: 2, slug: '-w-docs', name: 'Docs' },
  { id: 3, slug: '-w-api', name: 'Api' },
];
vi.mock('../lib/scope', () => ({ useScope: () => ({ projects }) }));

function Where(): JSX.Element {
  const { pathname, search } = useLocation();
  return <output>{pathname + search}</output>;
}

function renderTabs(currentSlug: string | null): void {
  render(
    <MemoryRouter initialEntries={['/start']}>
      <ProjectTabs currentSlug={currentSlug} />
      <Where />
    </MemoryRouter>,
  );
}

const names = (): (string | null)[] => screen.queryAllByRole('link').map((link) => link.getAttribute('title'));
const where = (): string | null => screen.getByRole('status').textContent;

beforeEach(() => {
  localStorage.clear();
  reloadPanels();
  reloadProjectTabs();
});
afterEach(cleanup);

describe('ProjectTabs', () => {
  it('offers "+" with nothing open, and adds a tab per project', () => {
    renderTabs(null);
    expect(names()).toEqual([]);
    expect(screen.getByRole('button', { name: 'open a project' })).toBeTruthy();
    act(() => visitProjectTab('-w-shop', '/p/shop'));
    act(() => visitProjectTab('-w-docs', '/p/docs'));
    expect(names()).toEqual(['Shop', 'Docs']);
  });

  it('follows the sidebar: marked when it is collapsed, for the title bar offset', () => {
    renderTabs(null);
    const strip = screen.getByRole('navigation', { name: 'open projects' }).parentElement;
    expect(strip?.getAttribute('data-nav-collapsed')).toBe('false');
    act(() => setPanel('nav', true));
    expect(strip?.getAttribute('data-nav-collapsed')).toBe('true');
  });

  it('marks the project on screen and leads back to where another was left', () => {
    visitProjectTab('-w-shop', '/p/shop');
    visitProjectTab('-w-docs', '/p/docs');
    visitProjectTab('-w-shop', '/p/shop/plans?plan=7');
    renderTabs('docs');
    expect(names()).toEqual(['Shop', 'Docs']);
    expect(screen.getByTitle('Docs').getAttribute('aria-current')).toBe('page');
    expect(screen.getByTitle('Shop').getAttribute('aria-current')).toBeNull();
    fireEvent.click(screen.getByTitle('Shop'));
    expect(where()).toBe('/p/shop/plans?plan=7');
  });

  it('moves to the neighbour when the tab on screen closes', () => {
    for (const name of ['shop', 'docs', 'api']) visitProjectTab(`-w-${name}`, `/p/${name}`);
    renderTabs('docs');
    fireEvent.click(screen.getByRole('button', { name: 'close Docs' }));
    expect(names()).toEqual(['Shop', 'Api']);
    expect(where()).toBe('/p/api');
  });

  it('goes to All projects when the last tab closes', () => {
    visitProjectTab('-w-shop', '/p/shop');
    renderTabs('shop');
    fireEvent.click(screen.getByRole('button', { name: 'close Shop' }));
    expect(names()).toEqual([]);
    expect(where()).toBe('/');
  });

  it('closes another tab without leaving the page', () => {
    for (const name of ['shop', 'docs', 'api']) visitProjectTab(`-w-${name}`, `/p/${name}`);
    renderTabs('docs');
    fireEvent(screen.getByTitle('Api'), new MouseEvent('auxclick', { bubbles: true, cancelable: true, button: 1 }));
    expect(names()).toEqual(['Shop', 'Docs']);
    expect(where()).toBe('/start');
  });

  it('survives a reload, and skips garbage and projects that are gone', () => {
    localStorage.setItem(
      'swarmery.projectTabs',
      JSON.stringify([
        { slug: '-w-shop', path: '/p/shop' },
        { slug: '-w-gone', path: '/p/gone' },
        { slug: '-w-api', path: 'https://example.com' },
        null,
        { slug: '-w-docs', path: '/p/docs' },
      ]),
    );
    reloadProjectTabs();
    renderTabs(null);
    expect(names()).toEqual(['Shop', 'Docs']);
  });
});
