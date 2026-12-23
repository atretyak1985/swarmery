// @vitest-environment jsdom
//
// The "+" after the project tabs: lists the projects, each with its tile, and opens
// the picked one on the page that was open.

import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import type { Project } from '../api/types';
import { cleanup, fireEvent, render, screen } from '../test/render';
import { ProjectSwitcher } from './ProjectSwitcher';

const projects = [
  { id: 1, slug: 'swarmery', name: 'swarmery', tags: [], pinned: false, onboarded: true },
  { id: 2, slug: 'k-1', name: 'kinwise', tags: [], pinned: false, onboarded: true },
] as unknown as Project[];

function Where(): JSX.Element {
  return <output>{useLocation().pathname}</output>;
}

function renderSwitcher(currentSlug: string | null): HTMLElement {
  render(
    <MemoryRouter>
      <ProjectSwitcher projects={projects} currentSlug={currentSlug} subPath="/plans" />
      <Where />
    </MemoryRouter>,
  );
  return screen.getByRole('button', { name: 'open a project' });
}

const markOf = (el: HTMLElement): string | null => el.querySelector('[aria-hidden="true"]')?.textContent ?? null;

afterEach(cleanup);

describe('ProjectSwitcher', () => {
  it('lists the projects with their initials, in either shell', () => {
    for (const slug of ['swarmery', null]) {
      fireEvent.click(renderSwitcher(slug));
      expect(screen.getAllByRole('option').map(markOf)).toEqual(['K', 'S']);
      expect(screen.getByRole('textbox', { name: 'search projects' })).toBe(document.activeElement);
      cleanup();
    }
  });

  it('opens the picked project on the same page and closes', () => {
    fireEvent.click(renderSwitcher('swarmery'));
    fireEvent.click(screen.getByRole('option', { name: /kinwise/ }));
    expect(screen.getByRole('status').textContent).toBe('/p/kinwise/plans');
    expect(screen.queryByRole('listbox')).toBeNull();
  });
});
