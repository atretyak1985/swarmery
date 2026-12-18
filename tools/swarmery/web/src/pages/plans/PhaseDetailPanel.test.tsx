// @vitest-environment jsdom
//
// The phase page's shell (plan phase 5): the state block replaces the old
// Runs/Review tabs (SC-6), and an open `[LAND]` criterion's checkmark glyph
// is done-gated, not land-gated (SC-10) — pre-existing ChecksList behaviour,
// pinned here as a regression test.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import type { Epic, EpicPhase, PlanDoc } from '../../api/types';
import { PhaseDetailPanel } from './PhaseDetailPanel';
import type { Reverify } from './useReverify';

const api = vi.hoisted(() => ({ fetchPlanDoc: vi.fn(), markPlanCriterion: vi.fn() }));

vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, fetchPlanDoc: api.fetchPlanDoc, markPlanCriterion: api.markPlanCriterion };
});

// The state block is PhaseStateBlock.test.tsx's own territory; here it is a
// landmark this panel must still render, not a thing to re-exercise.
vi.mock('./PhaseStateBlock', () => ({
  PhaseStateBlock: () => <div data-testid="phase-state-block" />,
}));

beforeEach(() => {
  // The phase header opens folded; these claims read its unfolded numbers.
  localStorage.setItem('swarmery.phaseHeaderCollapsed', '0');
});

afterEach(() => {
  cleanup();
  localStorage.clear();
});

const DOC_LAND_OPEN = [
  '# Phase 7 — ship it',
  '',
  '## Acceptance Criteria',
  '- [x] Build passes.',
  '- [ ] [LAND] PR merged into main.',
  '',
].join('\n');

const DOC_LAND_DONE = DOC_LAND_OPEN.replace('- [ ] [LAND]', '- [x] [LAND]');

const DOC_UNMARKED_LAND = [
  '# Phase 7 — ship it',
  '',
  '## Acceptance Criteria',
  '- [ ] push the branch and open the PR',
  '',
].join('\n');

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 7,
    seq: 7,
    name: 'Ship it',
    docPath: '/ws/plan/phase-7.md',
    docRelPath: 'phase-7.md',
    dependsOn: [],
    checkboxesDone: 1,
    checkboxesTotal: 2,
    decisionHold: null,
    landOpen: 1,
    runBranch: 'swarm/phase-7',
    manualOpen: 0,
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
    completionState: 'incomplete',
    completionBlockers: [],
    forecasts: [],
    forecastLints: [],
    surprise: null,
    landing: { state: 'pr_open', prUrl: 'https://host.example/pull/7', prNumber: 7 },
    reopens: [],
    ...over,
  }) as unknown as EpicPhase;

const epic = (p: EpicPhase): Epic =>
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
    phases: [p],
    rollup: {},
    planRun: null,
    cardExternalId: null,
    linkedSessions: [],
  }) as unknown as Epic;

const REVERIFY: Reverify = { busy: new Set(), start: vi.fn() };

/** `doc: null` leaves the doc fetch pending — the panel before its doc loads. */
function renderPanel(doc: string | null, over: Partial<EpicPhase> = {}, onDocChanged: () => void = vi.fn()) {
  if (doc === null) api.fetchPlanDoc.mockReturnValue(new Promise(() => undefined));
  else api.fetchPlanDoc.mockResolvedValue({ path: 'phase-7.md', content: doc } as PlanDoc);
  const p = phase(over);
  render(
    <MemoryRouter>
      <PhaseDetailPanel
        epic={epic(p)}
        phase={p}
        tab="criteria"
        onTab={vi.fn()}
        onStep={vi.fn()}
        onBack={vi.fn()}
        sessions={[]}
        runBusy={null}
        planRunning={false}
        phaseRunModel="default"
        onPhaseRunModel={vi.fn()}
        phaseRunEffort="default"
        onPhaseRunEffort={vi.fn()}
        onRetry={vi.fn()}
        onCancelRun={vi.fn()}
        reverify={REVERIFY}
        onReverify={vi.fn()}
        now={Date.now()}
        onDocChanged={onDocChanged}
        revisions={null}
        onOpenRevisions={vi.fn()}
        terms={null}
      />
    </MemoryRouter>,
  );
}

describe('PhaseDetailPanel', () => {
  it('renders the state block and a Runs tab, which holds its detail (plan phase 2, D-4)', async () => {
    renderPanel(DOC_LAND_OPEN);
    expect(await screen.findByTestId('phase-state-block')).toBeTruthy();
    expect(screen.getByRole('tab', { name: /Runs/ })).toBeTruthy();
    expect(screen.queryByRole('tab', { name: 'Review' })).toBeNull();
  });

  it('an open [LAND] criterion shows no checkmark (SC-10)', async () => {
    renderPanel(DOC_LAND_OPEN);
    const row = (await screen.findByText('PR merged into main.')).closest('li');
    expect(row).toBeTruthy();
    const mark = row?.querySelector('button[aria-pressed]');
    expect(mark?.getAttribute('aria-pressed')).toBe('false');
    expect(mark?.className).toContain('text-transparent');
    expect(mark?.className).not.toContain('text-green');
  });

  it('a done [LAND] criterion shows the checkmark (SC-10)', async () => {
    renderPanel(DOC_LAND_DONE);
    const row = (await screen.findByText('PR merged into main.')).closest('li');
    expect(row).toBeTruthy();
    const mark = row?.querySelector('button[aria-pressed]');
    expect(mark?.getAttribute('aria-pressed')).toBe('true');
    expect(mark?.className).toContain('text-green');
  });

  // The header's count and the Criteria list must read the same source: the
  // daemon's index trails the doc by one scan pass, and a header still showing
  // the indexed 1/2 over a list of two ticked boxes reads as a lost tick.
  it('the header criteria count follows the loaded doc, not the stale index', async () => {
    renderPanel(DOC_LAND_DONE, { checkboxesDone: 1, checkboxesTotal: 2 });
    await screen.findByText('PR merged into main.');
    const label = screen.getAllByText('criteria').find((el) => el.previousElementSibling !== null);
    expect(label?.previousElementSibling?.textContent).toBe('2/2');
  });

  it('falls back to the indexed count until the doc loads', () => {
    renderPanel(null, { checkboxesDone: 1, checkboxesTotal: 2 });
    const label = screen.getAllByText('criteria').find((el) => el.previousElementSibling !== null);
    expect(label?.previousElementSibling?.textContent).toBe('1/2');
  });

  // R1-1 (review round 1): the Criteria tab's onDocPatched must still notify
  // onDocChanged, the way the pre-split onMarked did (setDoc + onDocChanged()).
  it('a criterion lint mark refreshes the doc and notifies onDocChanged (R1-1)', async () => {
    const fresh: PlanDoc = {
      path: 'phase-7.md',
      content: DOC_UNMARKED_LAND.replace('- [ ] push', '- [ ] [LAND] push'),
    };
    api.markPlanCriterion.mockResolvedValue(fresh);
    const onDocChanged = vi.fn();
    renderPanel(DOC_UNMARKED_LAND, {}, onDocChanged);
    await screen.findByText('push the branch and open the PR');
    fireEvent.click(screen.getByRole('button', { name: 'Mark [LAND]' }));
    await waitFor(() => expect(onDocChanged).toHaveBeenCalled());
  });
});
