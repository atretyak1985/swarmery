// @vitest-environment jsdom
//
// The Overview tab (plan phase 2, SC-3): the goal card's plain-words /
// technical toggle, the compact criteria card's three class counts and its
// "all N criteria →" switch to the Criteria tab. The side column (forecast,
// runs, dependencies) is covered by its own render — not asserted line by
// line here, this file's job is the two behaviours the doc calls out.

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
    guardDecision: null,
    reviewDecision: null,
    decisionHold: null,
    stalled: null,
    landing: null,
    runModel: null,
    docModel: null,
    ...over,
  }) as unknown as EpicPhase;

const epic = (p: EpicPhase): Epic =>
  ({
    taskId: 1,
    externalId: 'ext-1',
    title: 'Demo plan',
    phases: [p],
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

describe('PhaseOverviewTab — the compact criteria card', () => {
  it('shows the auto, manual and land counts', () => {
    renderTab();
    expect(screen.getByText('2/2 auto')).toBeTruthy();
    expect(screen.getByText('0/1 manual')).toBeTruthy();
    expect(screen.getByText('0/1 land')).toBeTruthy();
  });

  it('"all N criteria →" switches to the Criteria tab', () => {
    const { onTab } = renderTab();
    fireEvent.click(screen.getByRole('button', { name: 'all 4 criteria →' }));
    expect(onTab).toHaveBeenCalledWith('criteria');
  });
});
