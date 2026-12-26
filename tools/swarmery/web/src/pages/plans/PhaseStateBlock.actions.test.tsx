// @vitest-environment jsdom
//
// One action per state (plan phase 9). For every blocker code phasestate.Derive
// can hand back, the state block shows exactly ONE primary control — an enabled
// action, or a named wait with a link to what it waits on — and no link on it
// points at the page the operator is already on (SC-18). push-pr is one land
// {action:"pr"} (SC-11); "Find PR" is offered while the work is pushed or in
// review (SC-20).

import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { EpicPhase, PhaseState, ProviderTerms, Session } from '../../api/types';
import { act, cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { PhaseStateBlock, type PhaseStateBlockProps } from './PhaseStateBlock';
import { resetSkipAvailability } from './SkipPhaseButton';

const mocks = vi.hoisted(() => ({
  usePhaseState: vi.fn(),
  answerPhaseDecision: vi.fn(),
  deletePhaseRunBranch: vi.fn(),
  fetchPhaseDiagnosis: vi.fn(),
  fetchPlanDoc: vi.fn(),
  landPhase: vi.fn(),
  refreshPhaseLanding: vi.fn(),
}));

vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return { ...real, usePhaseState: mocks.usePhaseState };
});
vi.mock('../../api/guard', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/guard')>();
  return { ...real, answerPhaseDecision: mocks.answerPhaseDecision };
});
vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return {
    ...real,
    deletePhaseRunBranch: mocks.deletePhaseRunBranch,
    fetchPhaseDiagnosis: mocks.fetchPhaseDiagnosis,
    fetchPlanDoc: mocks.fetchPlanDoc,
    landPhase: mocks.landPhase,
    refreshPhaseLanding: mocks.refreshPhaseLanding,
  };
});
vi.mock('../../workspace/ProjectWorkspaceLayout', () => ({ useWorkspaceTerminalInput: () => null }));

const HERE = '/p/demo/plans/9/phase/7/story';
const TERMS: ProviderTerms = { provider: 'Host A', change: 'pull request', changeShort: 'PR' };
const PR = 'https://host.example/pull/7';

afterEach(cleanup);
beforeEach(() => {
  for (const m of Object.values(mocks)) m.mockReset();
  mocks.fetchPhaseDiagnosis.mockResolvedValue({ blockers: [] });
  mocks.fetchPlanDoc.mockResolvedValue({
    path: 'phase-7.md',
    content: '# Phase 7\n\n## Acceptance Criteria\n\n- [x] ships\n- [ ] [MANUAL] check the dashboard by hand\n- [ ] [LAND] merged\n',
  });
  resetSkipAvailability();
});

const story: PhaseState['story'] = {
  runOutcome: 'completed',
  criteriaBefore: 1,
  criteriaAfter: 2,
  criteriaTotal: 3,
  agentMessage: null,
  guardBlocks: 0,
  runs: 1,
};
const checks: PhaseState['checks'] = { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 };

const phase7 = {
  id: 7,
  seq: 7,
  name: 'Wiring',
  runState: 'done',
  runError: null,
  runSessionUuid: 'sess-7',
  docRelPath: 'phase-7.md',
  docUpdatedAt: null,
  reviewBlocks: [],
  legacyReview: false,
  reviewHold: '',
  reviewDecision: null,
} as unknown as EpicPhase;
const phase5 = { ...phase7, id: 5, seq: 5, name: 'Limiter core', runSessionUuid: null } as unknown as EpicPhase;

const st = (blocker: PhaseState['blocker'], next: PhaseState['next']): PhaseState => ({ blocker, next, others: [], story, checks });

function Location(): JSX.Element {
  const { pathname, search } = useLocation();
  return <output aria-label="location">{`${pathname}${search}`}</output>;
}

function renderBlock(state: PhaseState, depState?: PhaseState): PhaseStateBlockProps {
  const refetch = vi.fn();
  mocks.usePhaseState.mockImplementation((_taskId: number, phaseId: number) => ({
    state: phaseId === 7 ? state : (depState ?? null),
    loading: false,
    error: null,
    refetch,
  }));
  const props: PhaseStateBlockProps = {
    taskId: 9,
    phaseId: 7,
    phase: phase7,
    sessions: [] as readonly Session[],
    now: Date.now(),
    terms: TERMS,
    checksOpen: false,
    onChecksOpenChange: vi.fn(),
    onRun: vi.fn(),
    onDocChanged: vi.fn(),
    phaseHref: (seq) => `/p/demo/plans/9/phase/${String(seq)}/story`,
    planPhases: [phase5, phase7],
    onRunPhase: vi.fn(),
  };
  render(
    <MemoryRouter initialEntries={[HERE]}>
      <PhaseStateBlock {...props} />
      <Location />
    </MemoryRouter>,
  );
  return props;
}

/** The primary controls of the answer area: `[data-primary]` with no primary
 *  ancestor (a dependency's own action nests inside the deps wait). */
function primaries(): HTMLElement[] {
  const area = document.getElementById('phase-answer');
  if (area === null) return [];
  return Array.from(area.querySelectorAll<HTMLElement>('[data-primary]')).filter(
    (el) => el.parentElement?.closest('[data-primary]') === null,
  );
}

const CASES: { name: string; state: PhaseState; dep?: PhaseState; kind: 'action' | 'wait' | 'none'; text?: RegExp }[] = [
  { name: 'running', state: st({ code: 'running' }, { id: 'wait', enabled: false, waitingFor: { code: 'executor-running' } }), kind: 'wait', text: /The agent is working/ },
  {
    name: 'access-missing',
    state: st(
      { code: 'access-missing', params: { decisionId: 'D-3', source: 'stop', trigger: 'access-error', needsOpen: 1 } },
      { id: 'restore-access', enabled: true, needs: [{ index: 0, kind: 'operator-check', label: 'Check the console', done: false }], options: [] },
    ),
    kind: 'action',
    text: /Check the console/,
  },
  {
    name: 'decision-open (stop)',
    state: st(
      { code: 'decision-open', params: { decisionId: 'D-1', source: 'stop', trigger: 'protected-path', question: 'Allow X?' } },
      { id: 'answer-decision', enabled: true, options: [{ id: 'allow-add-to-scope' }, { id: 'reject' }] },
    ),
    kind: 'action',
    text: /Answer and rerun/,
  },
  {
    name: 'decision-open (review)',
    state: st(
      { code: 'decision-open', params: { decisionId: 'D-2', source: 'review', question: 'The review did not finish' } },
      { id: 'answer-decision', enabled: true, options: [{ id: 'repeat-review' }, { id: 'accept-as-is' }] },
    ),
    kind: 'action',
    text: /Repeat the review/,
  },
  {
    name: 'decision-open (plan)',
    state: st(
      { code: 'decision-open', params: { decisionId: 'D-4', source: 'plan', question: 'Which repo?' } },
      { id: 'answer-decision', enabled: true, href: '/p/demo/plans?tab=new&planningSession=3&turn=5', options: [] },
    ),
    kind: 'action',
    text: /Answer in planning/,
  },
  {
    name: 'deps',
    state: st(
      {
        code: 'deps',
        params: {
          deps: [{ kind: 'dep-incomplete', summary: 'Phase 5 is only 1/3 complete', phaseId: 5, seq: 5, name: 'Limiter core', code: 'not-pushed', next: 'push-pr' }],
        },
      },
      { id: 'wait', enabled: false },
    ),
    dep: st({ code: 'not-pushed', params: { landOpen: 1, branch: 'swarm/phase-5' } }, { id: 'push-pr', enabled: true }),
    kind: 'wait',
    text: /#5 Limiter core/,
  },
  { name: 'verify-failed', state: st({ code: 'verify-failed' }, { id: 'retry', enabled: true }), kind: 'action', text: /^Retry$/ },
  {
    name: 'branch-conflict (push)',
    state: st({ code: 'branch-conflict', params: { branch: 'swarm/phase-7', commitsAhead: 2 } }, { id: 'push-pr', enabled: true }),
    kind: 'action',
    text: /Push and open a PR/,
  },
  {
    name: 'branch-conflict (retry)',
    state: st({ code: 'branch-conflict', params: { branch: 'swarm/phase-7' } }, { id: 'retry', enabled: true }),
    kind: 'action',
    text: /^Retry$/,
  },
  { name: 'already-landed', state: st({ code: 'already-landed', params: { branch: 'swarm/phase-7' } }, { id: 'close-phase', enabled: true }), kind: 'action', text: /Close phase/ },
  { name: 'not-pushed', state: st({ code: 'not-pushed', params: { landOpen: 1, branch: 'swarm/phase-7' } }, { id: 'push-pr', enabled: true }), kind: 'action', text: /Push and open a PR/ },
  {
    name: 'not-pushed (pushed, no PR yet)',
    state: st({ code: 'not-pushed', params: { landOpen: 1, landingState: 'pushed' } }, { id: 'open-pr', enabled: true }),
    kind: 'action',
    text: /Open pull request/,
  },
  {
    name: 'pr-open (CI green)',
    state: st({ code: 'pr-open', params: { prUrl: PR, ci: 'success' } }, { id: 'merge-pr', enabled: true, href: PR }),
    kind: 'action',
    text: /Merge the pull request ↗/,
  },
  {
    name: 'pr-open (CI pending)',
    state: st({ code: 'pr-open', params: { prUrl: PR, ci: 'pending' } }, { id: 'merge-pr', enabled: false, waitingFor: { code: 'ci-pending' }, href: PR }),
    kind: 'wait',
    text: /checks have not finished/,
  },
  {
    name: 'pr-open (CI failure)',
    state: st({ code: 'pr-open', params: { prUrl: PR, ci: 'failure' } }, { id: 'return-ci', enabled: true, href: PR }),
    kind: 'action',
    text: /Return to the agent/,
  },
  {
    name: 'pr-open (closed)',
    state: st({ code: 'pr-open', params: { prUrl: PR, state: 'closed' } }, { id: 'push-pr', enabled: true }),
    kind: 'action',
    text: /Push and open a PR/,
  },
  {
    name: 'pr-open (closed, branch gone)',
    state: st({ code: 'pr-open', params: { prUrl: PR, state: 'closed' } }, { id: 'landed-as', enabled: true }),
    kind: 'action',
    text: /Close as landed/,
  },
  { name: 'manual-open', state: st({ code: 'manual-open', params: { manualOpen: 1 } }, { id: 'manual-tick', enabled: true }), kind: 'action', text: /check the dashboard by hand/ },
  { name: 'not-started', state: st({ code: 'not-started' }, { id: 'run', enabled: true }), kind: 'action', text: /^Run$/ },
  { name: 'skipped', state: st({ code: 'skipped' }, null), kind: 'action', text: /Reopen the phase/ },
  { name: 'done', state: st({ code: 'done' }, null), kind: 'none' },
];

describe('PhaseStateBlock — one action per state (SC-18)', () => {
  it.each(CASES)('$name: exactly one primary action or a named wait with a link, and no link to this page', async (c) => {
    renderBlock(c.state, c.dep);
    await waitFor(() => expect(primaries()).toHaveLength(c.kind === 'none' ? 0 : 1));
    const [primary] = primaries();
    if (c.kind !== 'none' && primary !== undefined) {
      expect(primary.getAttribute('data-primary')).toBe(c.kind);
      if (c.text !== undefined) await waitFor(() => expect(primary.textContent ?? '').toMatch(c.text as RegExp));
      if (c.kind === 'wait') {
        // A wait names what it waits on AND links it.
        expect(primary.querySelector('a[href]')).not.toBeNull();
      } else {
        // An action is enabled: a link, or a button that is not disabled.
        const control = primary.matches('a,button') ? primary : primary.querySelector('a[href],button:not(:disabled),input');
        expect(control).not.toBeNull();
        if (control instanceof HTMLButtonElement) expect(control.disabled).toBe(false);
      }
    }
    const here = screen.getByRole('status', { name: 'location' }).textContent;
    for (const a of Array.from(document.querySelectorAll('a'))) {
      const href = a.getAttribute('href');
      expect(href, `a self-link: ${a.outerHTML}`).not.toBe(here);
      expect(href, `a link that goes nowhere: ${a.outerHTML}`).not.toBe(null);
    }
  });

  it('running links the live run, and a deps wait links each dependency with its own action', () => {
    renderBlock(CASES[0]!.state);
    expect(screen.getByRole('link', { name: /open the live run/ }).getAttribute('href')).toBe('/sessions/sess-7');
    cleanup();
    const deps = CASES.find((c) => c.name === 'deps')!;
    renderBlock(deps.state, deps.dep);
    expect(screen.getByRole('link', { name: '#5 Limiter core' }).getAttribute('href')).toBe('/p/demo/plans/9/phase/5/story');
    // The dependency's own one action, beside its name.
    expect(screen.getByRole('button', { name: /push/i })).toBeTruthy();
  });

  it('a closed change request offers naming the merged one beside opening a new one; an open one does not', () => {
    renderBlock(CASES.find((c) => c.name === 'pr-open (closed)')!.state);
    expect(screen.queryByTestId('landed-as-panel')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Merged as another/ }));
    expect(screen.getByTestId('landed-as-panel')).toBeTruthy();
    cleanup();
    renderBlock(CASES.find((c) => c.name === 'pr-open (CI green)')!.state);
    expect(screen.queryByRole('button', { name: /Merged as another/ })).toBeNull();
  });

  it('a skip is offered beside the action in an open state, never while running, done or skipped', () => {
    renderBlock(CASES.find((c) => c.name === 'not-started')!.state);
    expect(screen.getByRole('button', { name: 'Skip phase' })).toBeTruthy();
    for (const name of ['running', 'done', 'skipped']) {
      cleanup();
      renderBlock(CASES.find((c) => c.name === name)!.state);
      expect(screen.queryByRole('button', { name: 'Skip phase' })).toBeNull();
    }
  });
});

describe('push-pr is one land {action:"pr"} (SC-11)', () => {
  it('one click pushes and opens the PR, then re-reads the state', async () => {
    mocks.landPhase.mockResolvedValue({ branch: 'swarm/phase-7', base: 'main', action: 'pr', landing: { state: 'pr_open' } });
    const props = renderBlock(CASES.find((c) => c.name === 'not-pushed')!.state);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Push and open a PR' }));
    });
    expect(mocks.landPhase).toHaveBeenCalledTimes(1);
    expect(mocks.landPhase).toHaveBeenCalledWith(9, 7, { action: 'pr' });
    expect(props.onDocChanged).toHaveBeenCalled();
    // No confirm step in between: the label already says what happens.
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('a refused land says why, in the phase page words', async () => {
    const { LandError } = await import('../../api');
    mocks.landPhase.mockRejectedValue(new LandError(409, { error: 'raw', code: 'phase-running' }, 'land failed'));
    renderBlock(CASES.find((c) => c.name === 'not-pushed')!.state);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Push and open a PR' }));
    });
    expect(screen.getByRole('alert').textContent).toMatch(/still running/);
  });

  it('red CI returns the phase to its agent with the ci-failure reason, after a confirm', async () => {
    mocks.landPhase.mockResolvedValue({ branch: 'swarm/phase-7', base: 'main', action: 'return', landing: { state: 'returned' } });
    renderBlock(CASES.find((c) => c.name === 'pr-open (CI failure)')!.state);
    fireEvent.click(screen.getByRole('button', { name: 'Return to the agent' }));
    const dialog = screen.getByRole('dialog');
    await act(async () => {
      fireEvent.click(Array.from(dialog.querySelectorAll('button')).find((b) => b.textContent === 'Return to the agent')!);
    });
    expect(mocks.landPhase).toHaveBeenCalledWith(9, 7, { action: 'return', reason: 'ci-failure' });
  });
});

describe('"Find PR" in not-pushed and pr-open (SC-20)', () => {
  const findPr = (): HTMLElement | null => screen.queryByRole('button', { name: 'Find PR' });

  it.each(['not-pushed', 'not-pushed (pushed, no PR yet)', 'pr-open (CI pending)', 'pr-open (CI failure)', 'pr-open (CI green)', 'pr-open (closed)'])(
    '%s offers Find PR',
    (name) => {
      renderBlock(CASES.find((c) => c.name === name)!.state);
      expect(findPr()).not.toBeNull();
    },
  );

  it.each(['running', 'verify-failed', 'branch-conflict (push)', 'already-landed', 'manual-open', 'not-started', 'done'])('%s does not', (name) => {
    renderBlock(CASES.find((c) => c.name === name)!.state);
    expect(findPr()).toBeNull();
  });

  it('asks the code host now, then re-reads the state', async () => {
    mocks.refreshPhaseLanding.mockResolvedValue({ state: 'pr_open', prUrl: PR });
    const props = renderBlock(CASES.find((c) => c.name === 'not-pushed')!.state);
    await act(async () => {
      fireEvent.click(findPr()!);
    });
    expect(mocks.refreshPhaseLanding).toHaveBeenCalledWith(9, 7);
    expect(props.onDocChanged).toHaveBeenCalled();
  });

  it('says plainly when the host has no PR for the branch', async () => {
    const { LandError } = await import('../../api');
    mocks.refreshPhaseLanding.mockRejectedValue(
      new LandError(409, { error: 'none', code: 'no-change-request' as never, branch: 'swarm/phase-7' }, 'refresh failed'),
    );
    renderBlock(CASES.find((c) => c.name === 'not-pushed')!.state);
    await act(async () => {
      fireEvent.click(findPr()!);
    });
    expect(screen.getByText(/No open or merged PR found for swarm\/phase-7/)).toBeTruthy();
  });
});
