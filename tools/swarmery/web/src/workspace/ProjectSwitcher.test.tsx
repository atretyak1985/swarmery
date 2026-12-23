// @vitest-environment jsdom
//
// A project is marked by a square tile with its capital first letter, in the
// title and in the list; All projects is no project and has none.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import type { Project } from '../api/types';
import { cleanup, fireEvent, render, screen } from '../test/render';
import { ProjectSwitcher } from './ProjectSwitcher';

const projects = [
  { id: 1, slug: 'swarmery', name: 'swarmery', tags: [], pinned: false, onboarded: true },
  { id: 2, slug: 'k-1', name: 'kinwise', tags: [], pinned: false, onboarded: true },
] as unknown as Project[];

function renderSwitcher(currentSlug: string | null): HTMLElement {
  render(
    <MemoryRouter>
      <ProjectSwitcher projects={projects} currentSlug={currentSlug} subPath="" />
    </MemoryRouter>,
  );
  return screen.getByRole('button', { name: 'switch project' });
}

const markOf = (el: HTMLElement): string | null => el.querySelector('[aria-hidden="true"]')?.textContent ?? null;

afterEach(cleanup);

describe('ProjectSwitcher marks', () => {
  it('puts the project initial in the title', () => {
    expect(markOf(renderSwitcher('swarmery'))).toBe('S');
  });

  it('gives every listed project its own initial', () => {
    fireEvent.click(renderSwitcher('swarmery'));
    expect(screen.getAllByRole('option').map(markOf)).toEqual(['K', 'S']);
  });

  it('shows no letter for All projects', () => {
    expect(markOf(renderSwitcher(null))).toBe('');
  });
});
