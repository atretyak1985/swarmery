// @vitest-environment jsdom
//
// The Overview tab (plan phase 10 — overview-blocks): the goal card's
// plain-words / technical toggle, the block order and headings of the main
// and side columns, the criteria card's segmented bar and group tiles, and
// that the embedded PhaseCard is gone (its meta and decisions moved to
// PhaseStateBlock, phase 9). Each side card's own content (the forecast bar,
// the run rows, the dependency chips) is covered by overviewModel's own
// tests — this file's job is the tab's shape.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '../../test/render';
import type { Epic, EpicPhase } from '../../api/types';
import type { Check } from './planDetailShell';
import { PhaseOverviewTab } from './PhaseOverviewTab';

const DOC = [
  '# Phase 2 — ship it',
  '',
  '## In plain words',
  '',
  'Простими словами: ми везем дані швидше.',
  '',
  '## Goal',
  '',
  'Cut the read path latency under load.',
  '',
].join('\n');

const CHECKS: Check[] = [
  { line: 2, done: true, text: 'Build passes.' },
  { line: 3, done: true, text: 'Another auto one.' },
  { line: 4, done: false, text: '[MANUAL] confirm manually.' },
  { line: 5, done: false, text: '[LAND] PR merged into main.' },
];

const CHECKS_9: Check[] = Array.from({ length: 9 }, (_, i) => ({
  line: i + 2,
  done: i < 3,
  text: `Criterion ${i + 1}.`,
}));

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 5,
    seq: 2,
    name: 'Ship it',
    dependsOn: [],
    checkboxesDone: 2,
    checkboxesTotal: 4,
    workaroundHits: [],
    workaroundTotal: 0,
    forecasts: [],
    forecastLints: [],
    surprise: null,
    runEvents: [],
    completionReport: null,
    ...over,
  }) as unknown as EpicPhase;

const epic = (p: EpicPhase): Epic =>
  ({
    taskId: 1,
    externalId: 'ext-1',
    title: 'Demo plan',
    phases: [p],
    spec: null,
  }) as unknown as Epic;

beforeEach(() => {
  localStorage.clear();
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

function renderTab(over: Partial<Parameters<typeof PhaseOverviewTab>[0]> = {}) {
  const p = phase();
  const onTab = vi.fn();
  render(
    <MemoryRouter>
      <PhaseOverviewTab epic={epic(p)} phase={p} doc={DOC} checks={CHECKS} sessions={[]} now={Date.now()} onTab={onTab} {...over} />
    </MemoryRouter>,
  );
  return { onTab };
}

describe('PhaseOverviewTab — the goal toggle', () => {
  it('shows the plain-words text by default, and switches to the technical text on toggle', () => {
    renderTab();
    expect(screen.getByText(/Простими словами/)).toBeTruthy();
    expect(screen.queryByText(/Cut the read path latency/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'technical' }));
    expect(screen.getByText(/Cut the read path latency/)).toBeTruthy();
    expect(screen.queryByText(/Простими словами/)).toBeNull();
  });

  it('switching back to plain words shows the plain text again', () => {
    renderTab();
    fireEvent.click(screen.getByRole('button', { name: 'technical' }));
    fireEvent.click(screen.getByRole('button', { name: 'plain words' }));
    expect(screen.getByText(/Простими словами/)).toBeTruthy();
  });

  it('persists the choice across remounts (swarmery.phase.overviewLang)', () => {
    renderTab();
    fireEvent.click(screen.getByRole('button', { name: 'technical' }));
    expect(localStorage.getItem('swarmery.phase.overviewLang')).toBe('technical');
    cleanup();
    renderTab();
    expect(screen.getByText(/Cut the read path latency/)).toBeTruthy();
  });
});

describe('PhaseOverviewTab — block order and headings', () => {
  it('shows the main-column headings in order', () => {
    const p = phase({
      workaroundHits: [
        {
          id: 1,
          sessionUuid: 'sess-1',
          turnSeq: 37,
          turnAt: '2026-12-01T00:00:00Z',
          agentName: '',
          word: 'skip',
          sentence: 'We skip the active-run check for now.',
          before: '',
          after: '',
        },
      ],
      workaroundTotal: 1,
    });
    render(
      <MemoryRouter>
        <PhaseOverviewTab epic={epic(p)} phase={p} doc={DOC} checks={CHECKS} sessions={[]} now={Date.now()} onTab={vi.fn()} />
      </MemoryRouter>,
    );
    const headings = screen.getAllByRole('heading').map((h) => h.textContent);
    const mainOrder = ['What this phase does', 'Worth checking · 1', 'Acceptance criteria'];
    const positions = mainOrder.map((h) => headings.indexOf(h));
    expect(positions).toEqual([...positions].sort((a, b) => a - b));
    expect(positions.every((p2) => p2 >= 0)).toBe(true);
  });

  it('shows the aside headings in order', () => {
    renderTab();
    const headings = screen.getAllByRole('heading').map((h) => h.textContent);
    const asideOrder = ['Forecast vs actual', 'Runs', 'Dependencies'];
    const positions = asideOrder.map((h) => headings.indexOf(h));
    expect(positions).toEqual([...positions].sort((a, b) => a - b));
    expect(positions.every((p) => p >= 0)).toBe(true);
  });

  it('renders no embedded PhaseCard', () => {
    renderTab();
    expect(screen.queryByTestId('phase-card')).toBeNull();
  });
});

describe('PhaseOverviewTab — the segmented bar', () => {
  it('draws one segment per criterion', () => {
    renderTab({ checks: CHECKS_9 } as never);
    expect(screen.getAllByTestId('overview-criteria-segment')).toHaveLength(9);
  });
});

// Restored from the pre-rebuild compact criteria card (plan phase 2, SC-3):
// the same class counts and the same tab switch, now read off the mockup's
// three group tiles instead of three inline badges.
describe('PhaseOverviewTab — the compact criteria card', () => {
  it('shows the auto, manual and land counts', () => {
    renderTab();
    const tiles = screen.getAllByTestId('overview-criteria-group-tile');
    expect(tiles).toHaveLength(3);
    const byLabel = Object.fromEntries(tiles.map((tile) => [tile.textContent?.match(/^[a-z]+/)?.[0].toUpperCase(), tile.textContent]));
    expect(byLabel.AUTOMATIC).toContain('2/2');
    expect(byLabel.MANUAL).toContain('0/1');
    expect(byLabel.LAND).toContain('0/1');
  });

  it('"all N criteria →" switches to the Criteria tab', () => {
    const { onTab } = renderTab();
    fireEvent.click(screen.getByRole('button', { name: 'all 4 criteria →' }));
    expect(onTab).toHaveBeenCalledWith('criteria');
  });
});
