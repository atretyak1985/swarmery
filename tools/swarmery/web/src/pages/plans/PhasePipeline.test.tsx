// @vitest-environment jsdom
//
// The phase page's pipeline card (plan phase 1, D-1; plan phase 9, mockup
// header): six steps, each its own name and state, every step with a target
// one click from its own tab; a skeleton of six grey steps while `/state`
// has not loaded, and the card's own «Phase pipeline» heading with its right-
// hand spent/runs/forecast note.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, fireEvent, render, screen } from '../../test/render';
import type { EpicPhase, PhaseState } from '../../api/types';
import { PhasePipeline } from './PhasePipeline';

afterEach(cleanup);

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 7,
    seq: 7,
    tddMode: 'off',
    tddVerdict: null,
    tddDetail: null,
    runState: 'idle',
    runBranch: '',
    runError: null,
    verifyMode: 'off',
    landing: { state: 'none', prUrl: null, prNumber: null, prProvider: null, prStatus: null, landedAt: null, error: null },
    ...over,
  }) as unknown as EpicPhase;

const state = (over: Partial<PhaseState> = {}): PhaseState =>
  ({
    blocker: { code: 'not-started', params: {} },
    next: null,
    others: [],
    story: { runOutcome: 'idle', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 4, agentMessage: null, guardBlocks: 0, runs: 0 },
    checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    ...over,
  }) as unknown as PhaseState;

function renderPipeline(p: EpicPhase, s: PhaseState, onTab = (): void => {}) {
  render(
    <MemoryRouter>
      <PhasePipeline phase={p} state={s} onTab={onTab} />
    </MemoryRouter>,
  );
}

describe('PhasePipeline', () => {
  it('renders all six steps with their names', () => {
    renderPipeline(phase(), state());
    for (const label of ['Dependencies', 'Tests first', 'Implement', 'Verify', 'Review', 'Land']) {
      expect(screen.getByText(label)).toBeTruthy();
    }
  });

  it('a running phase has exactly one active step: implement', () => {
    renderPipeline(phase({ runState: 'running' }), state({ blocker: { code: 'running', params: {} } }));
    const active = document.querySelectorAll('[data-status="active"]');
    expect(active).toHaveLength(1);
    expect(active[0]?.textContent).toContain('Implement');
  });

  it('a step with a target calls onTab when clicked', () => {
    let clicked: string | null = null;
    renderPipeline(phase(), state(), (tab) => {
      clicked = tab;
    });
    fireEvent.click(screen.getByText('Verify'));
    expect(clicked).toBe('runs');
  });

  it('a step without a target (deps) is not a link or button', () => {
    renderPipeline(phase(), state());
    expect(screen.queryByRole('button', { name: /Dependencies/ })).toBeNull();
    expect(screen.queryByRole('link', { name: /Dependencies/ })).toBeNull();
  });

  it('is a card titled «Phase pipeline» with the spent/runs/forecast note at its right (D-16, SC-10)', () => {
    render(
      <MemoryRouter>
        <PhasePipeline phase={phase()} state={state()} onTab={() => undefined} note="spent $3.10 · 3 runs · forecast >4h" />
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Phase pipeline' })).toBeTruthy();
    expect(screen.getByText('spent $3.10 · 3 runs · forecast >4h')).toBeTruthy();
  });

  it('renders six grey skeleton steps while /state has not loaded yet (SC-10)', () => {
    render(
      <MemoryRouter>
        <PhasePipeline phase={phase()} state={null} onTab={() => undefined} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Phase pipeline' })).toBeTruthy();
    expect(document.querySelectorAll('[data-status="off"]')).toHaveLength(6);
    for (const label of ['Dependencies', 'Tests first', 'Implement', 'Verify', 'Review', 'Land']) {
      expect(screen.queryByText(label)).toBeNull();
    }
  });
});
