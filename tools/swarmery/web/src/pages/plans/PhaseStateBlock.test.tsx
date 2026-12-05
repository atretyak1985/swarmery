// @vitest-environment jsdom
//
// The state block above a phase's tabs (plan phase 5, SC-6): the forms
// phasestate.Derive can hand back — a waiting merge (Phase 7 shape), a
// landed phase ready to close (Phase 1 shape), an open decision answered
// inline, and done with no action.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '../../test/render';
import type { EpicPhase, PhaseState, Session } from '../../api/types';
import { PhaseStateBlock, type PhaseStateBlockProps } from './PhaseStateBlock';

const mocks = vi.hoisted(() => ({ usePhaseState: vi.fn(), answerPhaseDecision: vi.fn(), deletePhaseRunBranch: vi.fn(), fetchPhaseDiagnosis: vi.fn() }));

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
  return { ...real, deletePhaseRunBranch: mocks.deletePhaseRunBranch, fetchPhaseDiagnosis: mocks.fetchPhaseDiagnosis };
});

afterEach(cleanup);
beforeEach(() => {
  mocks.usePhaseState.mockReset();
  mocks.answerPhaseDecision.mockReset();
  mocks.deletePhaseRunBranch.mockReset();
  // No stranded branches: OrphanBranches renders nothing.
  mocks.fetchPhaseDiagnosis.mockReset().mockResolvedValue({ blockers: [] });
});

const story: PhaseState['story'] = {
  runOutcome: 'completed',
  criteriaBefore: 2,
  criteriaAfter: 4,
  criteriaTotal: 4,
  agentMessage: null,
  guardBlocks: 0,
  runs: 1,
};
const checks: PhaseState['checks'] = { verifyVerdict: 'pass', verifyDetail: '', reviewVerdict: 'pass', reviewFindings: 0 };

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 7,
    seq: 7,
    runState: 'done',
    runError: null,
    reviewBlocks: [],
    legacyReview: false,
    reviewHold: '',
    reviewDecision: null,
    ...over,
  }) as unknown as EpicPhase;

function renderBlock(state: PhaseState, over: Partial<PhaseStateBlockProps> = {}) {
  mocks.usePhaseState.mockReturnValue({ state, loading: false, error: null, refetch: vi.fn() });
  const props: PhaseStateBlockProps = {
    taskId: 9,
    phaseId: 7,
    phase: phase(),
    sessions: [] as readonly Session[],
    now: Date.now(),
    terms: null,
    checksOpen: false,
    onChecksOpenChange: vi.fn(),
    onTab: vi.fn(),
    onRun: vi.fn(),
    onDocChanged: vi.fn(),
    ...over,
  };
  render(
    <MemoryRouter>
      <PhaseStateBlock {...props} />
    </MemoryRouter>,
  );
  return props;
}

describe('PhaseStateBlock', () => {
  it('Phase 7 shape: pr-open + ci-pending renders the reason and a disabled merge with the wait text', () => {
    renderBlock(
      {
        blocker: { code: 'pr-open', params: { prUrl: 'https://host.example/pull/7' } },
        next: { id: 'merge-pr', enabled: false, waitingFor: { code: 'ci-pending' }, href: 'https://host.example/pull/7' },
        others: [],
        story,
        checks,
      },
      { terms: { provider: 'Host A', change: 'pull request', changeShort: 'PR' } },
    );
    expect(screen.getByText(/pull request is open/)).toBeTruthy();
    const merge = screen.getByRole('link', { name: /Merge the pull request/ });
    expect(merge.getAttribute('aria-disabled')).toBe('true');
    expect(screen.getByText('checks have not finished')).toBeTruthy();
  });

  it('Phase 1 shape: already-landed renders an enabled "Close phase" action', () => {
    renderBlock({
      blocker: { code: 'already-landed', params: { branch: 'swarm/phase-1' } },
      next: { id: 'close-phase', enabled: true },
      others: [],
      story,
      checks,
    });
    const btn = screen.getByRole('button', { name: 'Close phase' }) as HTMLButtonElement;
    expect(btn.disabled).toBe(false);
  });

  it('decision-open renders the question and one button per option, and answers inline', () => {
    mocks.answerPhaseDecision.mockResolvedValue(undefined);
    renderBlock({
      blocker: {
        code: 'decision-open',
        params: { decisionId: 'D-1', source: 'stop', question: 'Add dependency X to scope?' },
      },
      next: {
        id: 'answer-decision',
        enabled: true,
        options: [
          { id: 'allow-add-to-scope', consequence: 'keeps-branch' },
          { id: 'reject', consequence: 'drops-branch' },
        ],
      },
      others: [],
      story,
      checks,
    });
    expect(screen.getByText('Add dependency X to scope?')).toBeTruthy();
    const allow = screen.getByRole('button', { name: 'Allow · add to scope' });
    const reject = screen.getByRole('button', { name: 'Reject' });
    expect(allow).toBeTruthy();
    expect(reject).toBeTruthy();
    fireEvent.click(allow);
    expect(mocks.answerPhaseDecision).toHaveBeenCalledWith(9, 7, 'D-1', 'allow-add-to-scope', '');
  });

  it('plan-source decision-open with no options renders a link to its planning turn, not an empty button row', () => {
    renderBlock({
      blocker: {
        code: 'decision-open',
        params: { decisionId: 'D-2', source: 'plan', question: 'Which repo hosts the new service?' },
      },
      next: {
        id: 'answer-decision',
        enabled: true,
        href: '/p/demo/plans?tab=new&planningSession=3&turn=5#planning-turn-5',
        options: [],
      },
      others: [],
      story,
      checks,
    });
    expect(screen.getByText('Which repo hosts the new service?')).toBeTruthy();
    const link = screen.getByRole('link', { name: /Answer on the planning page/ }) as HTMLAnchorElement;
    expect(link.getAttribute('href')).toBe('/p/demo/plans?tab=new&planningSession=3&turn=5#planning-turn-5');
  });

  it('branch-conflict always offers Delete branch next to push-pr, and it calls DELETE …/branch', () => {
    mocks.deletePhaseRunBranch.mockResolvedValue({ deleted: true, branch: 'swarm/phase-7' });
    renderBlock({
      blocker: {
        code: 'branch-conflict',
        params: { branch: 'swarm/phase-7', commitsAhead: 3, base: 'main' },
      },
      next: { id: 'push-pr', enabled: true },
      others: [],
      story,
      checks,
    });
    expect(screen.getByRole('button', { name: 'Push' })).toBeTruthy();
    const del = screen.getByRole('button', { name: 'Delete branch' });
    fireEvent.click(del);
    const confirm = screen.getByRole('button', { name: 'Delete permanently' });
    fireEvent.click(confirm);
    expect(mocks.deletePhaseRunBranch).toHaveBeenCalledWith(9, 7);
  });

  it('done renders no action', () => {
    renderBlock({ blocker: { code: 'done' }, next: null, others: [], story, checks });
    expect(screen.getByText('Done')).toBeTruthy();
    for (const label of ['Run', 'Retry', 'Push', 'Close phase', 'Go to criteria']) {
      expect(screen.queryByRole('button', { name: label })).toBeNull();
    }
  });
});
