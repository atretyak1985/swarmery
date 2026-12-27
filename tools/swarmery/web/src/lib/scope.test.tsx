// @vitest-environment jsdom
//
// The shared project list: refreshed on request, kept when a refresh fails.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { fetchProjects } from '../api';
import type { Project } from '../api/types';
import { act, cleanup, render, screen } from '../test/render';
import { ScopeProvider, useScope } from './scope';

vi.mock('../api', () => ({ fetchProjects: vi.fn() }));

const list = (...names: string[]): Project[] =>
  names.map((name, i) => ({ id: i + 1, slug: name, name })) as unknown as Project[];

let refresh: () => Promise<void>;
function Probe(): JSX.Element {
  const { projects, refreshProjects } = useScope();
  refresh = refreshProjects;
  return <output>{projects.map((p) => p.name).join(',')}</output>;
}

async function renderScope(): Promise<void> {
  vi.mocked(fetchProjects).mockResolvedValueOnce(list('alpha'));
  await act(async () => {
    render(
      <MemoryRouter>
        <ScopeProvider>
          <Probe />
        </ScopeProvider>
      </MemoryRouter>,
    );
  });
}
const shown = (): string | null => screen.getByRole('status').textContent;

afterEach(cleanup);

it('adds a project attached after the first fetch, and keeps the list when a refresh fails', async () => {
  await renderScope();
  expect(shown()).toBe('alpha');

  vi.mocked(fetchProjects).mockResolvedValueOnce(list('alpha', 'beta'));
  await act(() => refresh());
  expect(shown()).toBe('alpha,beta');

  vi.mocked(fetchProjects).mockRejectedValueOnce(new Error('daemon down'));
  await act(async () => {
    await expect(refresh()).rejects.toThrow('daemon down');
  });
  expect(shown()).toBe('alpha,beta');
});

it('ignores an older answer that arrives after a newer one', async () => {
  await renderScope();
  let answerOld: (l: Project[]) => void = () => undefined;
  vi.mocked(fetchProjects)
    .mockReturnValueOnce(new Promise((resolve) => { answerOld = resolve; }))
    .mockResolvedValueOnce(list('alpha', 'beta'));
  await act(async () => {
    const old = refresh();
    await refresh();
    answerOld(list('alpha'));
    await old;
  });
  expect(shown()).toBe('alpha,beta');
});
