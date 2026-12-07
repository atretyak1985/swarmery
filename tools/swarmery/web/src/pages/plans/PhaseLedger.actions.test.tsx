// @vitest-environment jsdom
//
// The ledger offers the state block's own action (plan phase 9, SC-19): a row
// whose phase state has loaded renders PhaseNextAction's compact control, and a
// decision's answer unfolds under the row — answered in place, with no
// navigation and no side panel.

import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase, PhaseState } from '../../api/types';
import { act, cleanup, fireEvent, render, screen, within } from '../../test/render';
import { PhaseLedger } from './PhaseLedger';
import { computeResolvedSeqs } from './planModel';

const mocks = vi.hoisted(() => ({
  usePhaseStates: vi.fn(),
  refetch: vi.fn(),
  answerPhaseDecision: vi.fn(),
  landPhase: vi.fn(),
}));

vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return { ...real, usePhaseStates: mocks.usePhaseStates };
});
vi.mock('../../api/guard', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/guard')>();
  return { ...real, answerPhaseDecision: mocks.answerPhaseDecision };
});
vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, landPhase: mocks.landPhase };
});
vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({ project: { name: 'orders-api' }, slug: 'orders-api' }),
}));

const base = {
  dependsOn: [],
  checkboxesDone: 1,
  checkboxesTotal: 3,
  manualOpen: 0,
  landOpen: 0,
  runBranch: '',
  runState: 'done',
  runOutcome: 'partial',
  runStartedAt: null,
  runEndedAt: null,
  runSessionUuid: null,
  runEvents: [],
  runModels: [],
  runModel: null,
  docModel: null,
  docUpdatedAt: null,
  docStatus: null,
  boardColumn: null,
  completionState: 'incomplete',
  decisionHold: null,
  landing: null,
  surprise: null,
  forecasts: [],
  reopens: [],
} as unknown as EpicPhase;

const asked = { ...base, id: 21, seq: 1, name: 'Guarded change' } as EpicPhase;
const ready = { ...base, id: 22, seq: 2, name: 'Ready to land' } as EpicPhase;
const live = { ...base, id: 23, seq: 3, name: 'Router', runState: 'running', runSessionUuid: 'uuid-live' } as EpicPhase;

const story: PhaseState['story'] = {
  runOutcome: 'partial',
  criteriaBefore: 0,
  criteriaAfter: 1,
  criteriaTotal: 3,
  agentMessage: null,
  guardBlocks: 0,
  runs: 1,
};
const checks: PhaseState['checks'] = { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 };

const STATES = new Map<number, PhaseState>([
  [
    21,
    {
      blocker: { code: 'decision-open', params: { decisionId: 'D-2', source: 'stop', trigger: 'protected-path', question: 'Allow?' } },
      next: { id: 'answer-decision', enabled: true, options: [{ id: 'allow-add-to-scope' }, { id: 'reject' }] },
      others: [],
      story,
      checks,
    },
  ],
  [22, { blocker: { code: 'not-pushed', params: { landOpen: 1 } }, next: { id: 'push-pr', enabled: true }, others: [], story, checks }],
  [
    23,
    { blocker: { code: 'running' }, next: { id: 'wait', enabled: false, waitingFor: { code: 'executor-running' } }, others: [], story, checks },
  ],
]);

const onRun = vi.fn();
const onCancelRun = vi.fn();

function Location(): JSX.Element {
  const { pathname } = useLocation();
  return <output aria-label="location">{pathname}</output>;
}

function mount(phases: EpicPhase[]): void {
  render(
    <MemoryRouter initialEntries={['/plan']}>
      <PhaseLedger
        epic={{ taskId: 7, status: 'active', phases } as unknown as Epic}
        runBusy={null}
        planRunning={false}
        onRun={onRun}
        onCancelRun={onCancelRun}
        reverify={{ busy: new Set(), start: vi.fn() }}
        onReverify={vi.fn()}
        resolvedSeqs={computeResolvedSeqs(phases)}
        sessions={[]}
        terminalSessions={[]}
        terms={{ provider: 'Host A', change: 'pull request', changeShort: 'PR' }}
        now={Date.now()}
        phaseHref={(seq, tab) => `/plan/phase/${String(seq)}/${tab}`}
      />
      <Location />
    </MemoryRouter>,
  );
}

const line = (name: string): HTMLElement => screen.getByRole('link', { name }).closest('li') as HTMLElement;
const at = (): string | null => screen.getByRole('status', { name: 'location' }).textContent;

afterEach(cleanup);
beforeEach(() => {
  for (const m of Object.values(mocks)) m.mockReset();
  onRun.mockReset();
  onCancelRun.mockReset();
  mocks.usePhaseStates.mockReturnValue({ states: STATES, refetch: mocks.refetch });
});

describe('PhaseLedger — the state block’s action, in the row (SC-19)', () => {
  it('reads the state of every phase that can still move', () => {
    mount([asked, ready, live]);
    expect(mocks.usePhaseStates).toHaveBeenCalledWith(7, [21, 22, 23]);
  });

  it('unfolds a decision’s answer under its row and answers it in place, without navigating', async () => {
    mocks.answerPhaseDecision.mockResolvedValue({ started: false, code: 'no-free-run-slot' });
    mount([asked, ready]);
    const toggle = within(line('Guarded change')).getByRole('button', { name: /answer/ });
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(screen.queryByRole('radiogroup')).toBeNull();

    fireEvent.click(toggle);
    expect(at()).toBe('/plan');
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    // The same answer form the state block shows, under this row.
    const panel = within(line('Guarded change')).getByTestId('ledger-answer');
    within(panel).getByRole('radiogroup', { name: 'Pick an answer' });
    fireEvent.click(within(panel).getByRole('radio', { name: /^Reject/ }));
    await act(async () => {
      fireEvent.click(within(panel).getByRole('button', { name: /^Answer and rerun/ }));
    });
    expect(mocks.answerPhaseDecision).toHaveBeenCalledWith(7, 21, 'D-2', 'reject', '', true);
    expect(mocks.refetch).toHaveBeenCalledWith(21);
    expect(at()).toBe('/plan');
    // The rerun that did not start says why, one line under the row.
    expect(within(line('Guarded change')).getByRole('status').textContent).toBe(
      'Answered — no free run slot right now, run it later.',
    );
  });

  it('offers the block’s push-and-open-PR as the row’s one click', async () => {
    mocks.landPhase.mockResolvedValue({ branch: 'swarm/phase-22', base: 'main', action: 'pr', landing: { state: 'pr_open' } });
    mount([asked, ready]);
    await act(async () => {
      fireEvent.click(within(line('Ready to land')).getByRole('button', { name: 'push + PR' }));
    });
    expect(mocks.landPhase).toHaveBeenCalledWith(7, 22, { action: 'pr' });
    expect(mocks.refetch).toHaveBeenCalledWith(22);
    expect(at()).toBe('/plan');
  });

  it('a live phase waits with a link to its run, and still stops from the row', () => {
    mount([live]);
    const row = within(line('Router'));
    expect(row.getByRole('link', { name: /working/ }).getAttribute('href')).toBe('/sessions/uuid-live');
    fireEvent.click(row.getByRole('button', { name: 'stop' }));
    expect(onCancelRun).toHaveBeenCalledWith(23);
    expect(at()).toBe('/plan');
  });

  it('a row whose state has not loaded keeps the epic’s own action', () => {
    mocks.usePhaseStates.mockReturnValue({ states: new Map(), refetch: mocks.refetch });
    const idle = { ...base, id: 31, seq: 4, name: 'Design bucket', runState: 'idle', runOutcome: 'idle', checkboxesDone: 0 } as EpicPhase;
    mount([idle]);
    fireEvent.click(within(line('Design bucket')).getByRole('button', { name: '▶ run' }));
    expect(onRun).toHaveBeenCalledWith(31);
  });
});
