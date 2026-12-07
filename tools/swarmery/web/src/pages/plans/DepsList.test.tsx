// @vitest-environment jsdom
//
// The deps wait (plan phase 9): every dependency is a link to its own phase,
// says what holds it, and carries its own action beside it.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import type { PhaseStateDep } from '../../api/types';
import { cleanup, render, screen } from '../../test/render';
import { DepsList } from './DepsList';

afterEach(cleanup);

const DEPS: PhaseStateDep[] = [
  { kind: 'dep-incomplete', summary: 'Phase 2 is only 1/3 complete', phaseId: 12, seq: 2, name: 'Limiter core', code: 'not-pushed', next: 'push-pr' },
  { kind: 'dep-unmerged', summary: 'swarm/phase-13 is not merged', phaseId: 13, seq: 3, name: 'Router', code: 'pr-open', next: 'merge-pr' },
];

describe('DepsList', () => {
  it('links each dependency to its phase, names what holds it, and renders its own action', () => {
    render(
      <MemoryRouter>
        <DepsList
          deps={DEPS}
          phaseHref={(seq) => `/plan/phase/${String(seq)}/story`}
          renderAction={(d) => <button type="button">{`act on #${String(d.seq)}`}</button>}
        />
      </MemoryRouter>,
    );
    const list = screen.getByRole('list', { name: 'phases this one waits on' });
    expect(list.getAttribute('data-primary')).toBe('wait');
    expect(screen.getByRole('link', { name: '#2 Limiter core' }).getAttribute('href')).toBe('/plan/phase/2/story');
    expect(screen.getByRole('link', { name: '#3 Router' }).getAttribute('href')).toBe('/plan/phase/3/story');
    expect(screen.getByText('not pushed')).toBeTruthy();
    expect(screen.getByText('PR open')).toBeTruthy();
    expect(screen.getByText('Phase 2 is only 1/3 complete')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'act on #2' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'act on #3' })).toBeTruthy();
  });

  it('names a dependency without a link when there is no page to link', () => {
    render(
      <MemoryRouter>
        <DepsList deps={[{ ...DEPS[0]!, code: '' }]} phaseHref={null} />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('link')).toBeNull();
    expect(screen.getByText('#2 Limiter core')).toBeTruthy();
  });
});
