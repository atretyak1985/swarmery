// @vitest-environment jsdom
//
// The redesigned Criteria tab (plan phase-3-criteria-tab): criteria grouped
// by class, a group filter in the URL (`crit=`), one bar segment per
// criterion, and ticking/lint/land still wired to the same row (unchanged
// behaviour — out of scope to touch).

import { MemoryRouter } from 'react-router-dom';
import { cleanup, fireEvent, render, screen } from '../../test/render';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { CriterionEdit, Epic, EpicPhase, PhaseState, ProviderTerms } from '../../api/types';
import type { Check } from './planDetailShell';
import { PhaseCriteriaTab } from './PhaseCriteriaTab';

afterEach(cleanup);

vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return {
    ...real,
    usePhaseState: () => ({ state: null as PhaseState | null, loading: false, error: null, refetch: () => undefined }),
  };
});

const CHECKS: Check[] = [
  { line: 3, text: 'Build passes `npm test`.', done: true },
  { line: 4, text: '[MANUAL] Sanity check the UI by hand.', done: false },
  { line: 5, text: '[LAND] PR merged into main.', done: false },
  { line: 6, text: 'Lint passes `npx biome lint src`.', done: false },
];

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 7,
    seq: 7,
    name: 'Ship it',
    docPath: '/ws/plan/phase-7.md',
    docRelPath: 'phase-7.md',
    dependsOn: [],
    checkboxesDone: 1,
    checkboxesTotal: 4,
    decisionHold: null,
    landOpen: 1,
    runBranch: 'swarm/phase-7',
    manualOpen: 1,
    docStatus: null,
    docUpdatedAt: null,
    completionReport: null,
    activatedAt: null,
    boardTaskExternalId: null,
    boardTaskId: null,
    boardColumn: null,
    runState: 'done',
    runSessionUuid: null,
    runModel: null,
    runModels: [],
    runModelFellBack: false,
    docModel: null,
    runStartedAt: null,
    runError: null,
    runEvents: [],
    runOutcome: 'completed',
    runEndedAt: null,
    runCheckboxesBefore: null,
    verifyMode: 'off',
    verifyVerdict: null,
    verifyDetail: null,
    tddMode: 'off',
    tddVerdict: null,
    tddDetail: null,
    landing: { state: 'none' },
    ...over,
  }) as unknown as EpicPhase;

const epic = (): Epic =>
  ({
    taskId: 9,
    externalId: 'ext-9',
    projectId: 1,
    projectSlug: 'demo',
    title: 'Demo plan',
    status: 'active',
    startedAt: null,
    planDir: '/ws/plan',
    hasSummary: false,
    hasSpec: false,
    spec: null,
    phases: [],
    rollup: {},
    planRun: null,
    cardExternalId: null,
    linkedSessions: [],
  }) as unknown as Epic;

const TERMS: ProviderTerms = { provider: 'Host A', change: 'Pull Request', changeShort: 'PR' };

function renderTab(
  checks: Check[] | null = CHECKS,
  phaseOver: Partial<EpicPhase> = {},
  deferred: ReadonlySet<number> = new Set(),
) {
  render(
    <MemoryRouter>
      <PhaseCriteriaTab
        epic={epic()}
        phase={phase(phaseOver)}
        doc="some doc text"
        checks={checks}
        busyLine={null}
        toggleErr={null}
        onToggle={vi.fn()}
        deferred={deferred}
        restored={new Map<string, CriterionEdit>()}
        terms={TERMS}
        onOpenRuns={vi.fn()}
        onDocChanged={vi.fn()}
        onDocPatched={vi.fn()}
      />
    </MemoryRouter>,
  );
}

describe('PhaseCriteriaTab', () => {
  it('renders one card headed "Acceptance criteria" with a D of N · verifier status note', () => {
    renderTab();
    expect(screen.getByRole('heading', { name: 'Acceptance criteria' })).toBeTruthy();
    expect(screen.getByText('1 of 4 · the verifier has not run yet')).toBeTruthy();
  });

  it('shows a failed/inconclusive verdict as its own status, not "verified"', () => {
    renderTab(CHECKS, { verifyVerdict: 'fail', runEndedAt: '2026-01-01T00:00:00Z' });
    expect(screen.getByText('1 of 4 · verification failed')).toBeTruthy();
    cleanup();
    renderTab(CHECKS, { verifyVerdict: 'inconclusive', runEndedAt: '2026-01-01T00:00:00Z' });
    expect(screen.getByText('1 of 4 · verification inconclusive')).toBeTruthy();
  });

  it('shows a legend for the bar\'s three segment colours', () => {
    renderTab();
    expect(screen.getByText('test written, still red')).toBeTruthy();
    expect(screen.getByText('not started')).toBeTruthy();
    expect(screen.getByText('verified')).toBeTruthy();
  });

  it('every filter chip carries its own count', () => {
    renderTab();
    expect(screen.getByRole('button', { name: 'all 4' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'automatic 2' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'manual 1' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'land 1' })).toBeTruthy();
  });

  it('groups criteria under three headings: automatic, manual, land, each with its own count and hint', () => {
    renderTab();
    expect(screen.getByRole('heading', { name: /automatic/i })).toBeTruthy();
    expect(screen.getByRole('heading', { name: /manual/i })).toBeTruthy();
    expect(screen.getByRole('heading', { name: /land/i })).toBeTruthy();
    expect(screen.getByText('1/2')).toBeTruthy();
    expect(screen.getByText('checked by the verifier')).toBeTruthy();
    expect(screen.getAllByText('0/1')).toHaveLength(2);
    expect(screen.getByText('only you can tick')).toBeTruthy();
    expect(screen.getByText('closes on landing')).toBeTruthy();
  });

  it('renders one bar segment per criterion', () => {
    renderTab();
    expect(screen.getAllByTestId('criteria-segment')).toHaveLength(CHECKS.length);
  });

  it('the "manual" filter hides automatic rows and keeps the manual one', () => {
    renderTab();
    expect(screen.getByText('Build passes')).toBeTruthy();
    expect(screen.getByText('Lint passes')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'manual 1' }));
    expect(screen.queryByText('Build passes')).toBeNull();
    expect(screen.queryByText('Lint passes')).toBeNull();
    expect(screen.getByText('Sanity check the UI by hand.')).toBeTruthy();
  });

  it('the "all" filter (the default) shows every criterion', () => {
    renderTab();
    expect(screen.getByText('Sanity check the UI by hand.')).toBeTruthy();
    expect(screen.getByText('PR merged into main.')).toBeTruthy();
  });

  it('a ticked criterion still shows its toggle button pressed (ChecksList behaviour, out of scope to change)', () => {
    renderTab();
    const row = screen.getByText('Build passes').closest('li');
    const mark = row?.querySelector('button[aria-pressed]');
    expect(mark?.getAttribute('aria-pressed')).toBe('true');
  });

  it('splits the command out of the criterion into its own code line', () => {
    renderTab();
    expect(screen.getByText('npm test', { selector: 'code' })).toBeTruthy();
  });
});

it('says a tick waits for the checks only under the line that waits', () => {
  renderTab(
    CHECKS.map((c) => (c.line === 4 ? { ...c, done: true } : c)),
    {},
    new Set([4]),
  );
  const notes = screen.getAllByText(/saved once the review and verification end/);
  expect(notes).toHaveLength(1);
  expect(notes[0]?.closest('li')?.textContent).toContain('Sanity check the UI by hand.');
});
