// @vitest-environment jsdom
//
// The state block above a phase's tabs (plan phase 5, SC-6): the forms
// phasestate.Derive can hand back — a waiting merge (Phase 7 shape), a
// landed phase ready to close (Phase 1 shape), an open decision answered
// inline as a choice (pick, note or an own answer for a stop, one submit), and
// done with no action.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '../../test/render';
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
  it('off the Review tab shows only the head: the reason and its action, not the agent story or the checks', () => {
    renderBlock(
      {
        blocker: { code: 'verify-failed', params: {} },
        next: null,
        others: [],
        story,
        checks,
      } as unknown as PhaseState,
      { detail: false },
    );
    expect(screen.getByTestId('state-why')).toBeTruthy();
    expect(screen.queryByText('What the agent did')).toBeNull();
    expect(screen.queryByText('Checks')).toBeNull();
    expect(screen.queryByTestId('state-review')).toBeNull();
  });

  it('off the Review tab renders nothing for a done phase — there is no action to offer', () => {
    renderBlock(
      { blocker: { code: 'done', params: {} }, next: null, others: [], story, checks } as unknown as PhaseState,
      { detail: false },
    );
    expect(screen.queryByTestId('state-why')).toBeNull();
    expect(screen.queryByRole('region', { name: 'phase state' })).toBeNull();
  });

  // plan phase 1 (D-2): a phase the daemon offers no action for is not "stuck" —
  // off the Review tab it gets the same thin status line a running phase gets,
  // never the boxed "why it is stuck" block every tab would otherwise open with.
  it('off the Review tab a not-started phase with no next action gets the slim line, not the boxed block', () => {
    renderBlock(
      { blocker: { code: 'not-started', params: {} }, next: null, others: [], story, checks } as unknown as PhaseState,
      { detail: false },
    );
    expect(screen.getByTestId('state-slim')).toBeTruthy();
    expect(screen.queryByTestId('state-why')).toBeNull();
  });

  it('off the Review tab a deps phase with no next action gets the slim line, not the boxed block', () => {
    renderBlock(
      { blocker: { code: 'deps', params: {} }, next: null, others: [], story, checks } as unknown as PhaseState,
      { detail: false },
    );
    expect(screen.getByTestId('state-slim')).toBeTruthy();
    expect(screen.queryByTestId('state-why')).toBeNull();
  });

  it('off the Review tab a deps phase WITH a next action keeps the full boxed block', () => {
    renderBlock(
      {
        blocker: { code: 'deps', params: { deps: [{ seq: 2 }] } },
        next: { id: 'run', enabled: true },
        others: [],
        story,
        checks,
      } as unknown as PhaseState,
      { detail: false },
    );
    expect(screen.getByTestId('state-why')).toBeTruthy();
    expect(screen.queryByTestId('state-slim')).toBeNull();
  });

  it('off the Review tab a running phase gets one status line, not the boxed "why it is stuck" block', () => {
    renderBlock(
      { blocker: { code: 'running', params: {}, since: new Date().toISOString() }, next: null, others: [], story, checks } as unknown as PhaseState,
      { detail: false, phase: phase({ runState: 'running', runSessionUuid: 'u-1' }) },
    );
    expect(screen.getByTestId('state-running')).toBeTruthy();
    expect(screen.queryByTestId('state-why')).toBeNull();
    expect(screen.queryByText('Why it is stuck')).toBeNull();
    expect(screen.getByRole('link', { name: 'open the live run →' })).toBeTruthy();
  });

  it('on the Review tab a running phase keeps the full block, headed "Now" rather than "Why it is stuck"', () => {
    renderBlock(
      { blocker: { code: 'running', params: {} }, next: null, others: [], story, checks } as unknown as PhaseState,
      { phase: phase({ runState: 'running', runSessionUuid: 'u-1' }) },
    );
    expect(screen.getByTestId('state-why')).toBeTruthy();
    expect(screen.getByText('Now')).toBeTruthy();
    expect(screen.queryByText('Why it is stuck')).toBeNull();
  });

  it('on the Review tab a done phase keeps its agent story and checks', () => {
    renderBlock({ blocker: { code: 'done', params: {} }, next: null, others: [], story, checks } as unknown as PhaseState);
    expect(screen.getByText('What the agent did')).toBeTruthy();
    expect(screen.getByTestId('state-review')).toBeTruthy();
  });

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
    // A real disabled button — an `<a aria-disabled>` would still navigate.
    const merge = screen.getByRole('button', { name: /Merge the pull request/ }) as HTMLButtonElement;
    expect(merge.disabled).toBe(true);
    expect(screen.queryByRole('link', { name: /Merge the pull request/ })).toBeNull();
    expect(screen.getByText('checks have not finished')).toBeTruthy();
    // The wait links what it waits on: the change request, where the checks run.
    expect(screen.getByRole('link', { name: /open the PR/ }).getAttribute('href')).toBe('https://host.example/pull/7');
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

  const stopDecision = (source = 'stop'): PhaseState => ({
    blocker: {
      code: 'decision-open',
      params: { decisionId: 'D-1', source, trigger: 'protected-path', question: 'Add dependency X to scope?' },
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

  const submit = (): HTMLButtonElement => screen.getByRole('button', { name: /^Answer/ }) as HTMLButtonElement;

  it('decision-open renders the question and a choice under a prompt, each option with its consequence', () => {
    renderBlock(stopDecision());
    expect(screen.getByText('Add dependency X to scope?')).toBeTruthy();
    const group = screen.getByRole('radiogroup', { name: 'Pick an answer' });
    // The answer controls carry the id the banner and "answer it" move focus to.
    expect(group.closest('#phase-answer')).not.toBeNull();
    const radios = within(group).getAllByRole('radio');
    expect(radios).toHaveLength(3); // both options and, for a stop, an answer of your own
    expect(within(group).getByText('keeps the run branch')).toBeTruthy();
    expect(within(group).getByText('drops the run branch')).toBeTruthy();
    expect(screen.getByText('D-1')).toBeTruthy();
    expect(screen.getByText('protected-path')).toBeTruthy();
    // One submit (answer and rerun), "only answer" beside it; both off until
    // something is picked; no `e` key hint on the phase page.
    expect(submit().disabled).toBe(true);
    expect(submit().textContent).toBe('Answer and rerun');
    expect((screen.getByRole('button', { name: 'Only answer' }) as HTMLButtonElement).disabled).toBe(true);
    expect(mocks.answerPhaseDecision).not.toHaveBeenCalled();
  });

  it('answers the picked option with the note and reruns the phase in one submit', async () => {
    mocks.answerPhaseDecision.mockResolvedValue({ started: true, sessionUuid: 'u-1' });
    const props = renderBlock(stopDecision());
    fireEvent.click(screen.getByRole('radio', { name: /^Allow · add to scope/ }));
    fireEvent.change(screen.getByRole('textbox'), { target: { value: ' only this one ' } });
    expect(submit().textContent).toBe('Answer and rerun: Allow · add to scope');
    await act(async () => {
      fireEvent.click(submit());
    });
    expect(mocks.answerPhaseDecision).toHaveBeenCalledWith(9, 7, 'D-1', 'allow-add-to-scope', 'only this one', true);
    expect(props.onDocChanged).toHaveBeenCalledTimes(1);
    // The run started: nothing to say under the controls.
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('"Only answer" records the answer without asking for a rerun', async () => {
    mocks.answerPhaseDecision.mockResolvedValue(null);
    renderBlock(stopDecision());
    fireEvent.click(screen.getByRole('radio', { name: /^Reject/ }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Only answer' }));
    });
    expect(mocks.answerPhaseDecision).toHaveBeenCalledWith(9, 7, 'D-1', 'reject', '', false);
  });

  it('a rerun that did not start says why in one line under the controls', async () => {
    mocks.answerPhaseDecision.mockResolvedValue({ started: false, code: 'no-free-run-slot', message: 'all run slots are busy' });
    renderBlock(stopDecision());
    fireEvent.click(screen.getByRole('radio', { name: /^Reject/ }));
    await act(async () => {
      fireEvent.click(submit());
    });
    expect(screen.getByRole('status').textContent).toBe('Answered — no free run slot right now, run it later.');
  });

  it("a criterion-impossible stop lists the daemon's hand-over and split-off first, each saying what it does", () => {
    renderBlock({
      ...stopDecision(),
      blocker: { code: 'decision-open', params: { decisionId: 'D-4', source: 'stop', trigger: 'criterion-impossible', question: 'needs a console' } },
      next: {
        id: 'answer-decision',
        enabled: true,
        options: [
          { id: 'wait', label: 'Wait for access', consequence: 'keeps-branch' },
          { id: 'hand-over', label: '', consequence: 'keeps-branch' },
          { id: 'split-off', label: '', consequence: 'keeps-branch' },
        ],
      },
    });
    const radios = within(screen.getByRole('radiogroup', { name: 'Pick an answer' })).getAllByRole('radio');
    const names = radios.map((r) => r.closest('label')?.textContent ?? '');
    expect(names[0]).toMatch(/^Hand these criteria to me/);
    expect(names[0]).toMatch(/become \[MANUAL\]/);
    expect(names[1]).toMatch(/^Split them off into a new phase/);
    expect(names[2]).toMatch(/^Wait for access/);
    expect(names[3]).toMatch(/^My own answer/);
  });

  it('a stop takes an answer of your own as option "other", never without its text', async () => {
    mocks.answerPhaseDecision.mockResolvedValue(undefined);
    renderBlock(stopDecision());
    fireEvent.click(screen.getByRole('radio', { name: /^My own answer/ }));
    expect(submit().disabled).toBe(true);
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'Vendor it instead' } });
    await act(async () => {
      fireEvent.click(submit());
    });
    expect(mocks.answerPhaseDecision).toHaveBeenCalledWith(9, 7, 'D-1', 'other', 'Vendor it instead', true);
  });

  it('a guard decision offers only its own options', () => {
    renderBlock(stopDecision('guard'));
    expect(screen.getAllByRole('radio')).toHaveLength(2);
    expect(screen.queryByText('My own answer')).toBeNull();
  });

  it('shows the server refusal under the form', async () => {
    mocks.answerPhaseDecision.mockRejectedValue(new Error('already answered'));
    renderBlock(stopDecision());
    fireEvent.click(screen.getByRole('radio', { name: /^Reject/ }));
    await act(async () => {
      fireEvent.click(submit());
    });
    expect(screen.getByRole('alert').textContent).toBe('already answered');
    expect(submit().disabled).toBe(false);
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
    const link = screen.getByRole('link', { name: /Answer in planning/ }) as HTMLAnchorElement;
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
    expect(screen.getByRole('button', { name: 'Push and open a CR' })).toBeTruthy();
    const del = screen.getByRole('button', { name: 'Delete branch' });
    fireEvent.click(del);
    const confirm = screen.getByRole('button', { name: 'Delete permanently' });
    fireEvent.click(confirm);
    expect(mocks.deletePhaseRunBranch).toHaveBeenCalledWith(9, 7);
  });

  // The test-first check lives in the Checks block beside Verify and Review, and
  // a failed one has to carry its four facts THERE — the operator reads this
  // block, not the daemon log, to decide what to do next.
  it('renders the TDD check block for a failed verdict, and nothing when the phase did not opt in', () => {
    renderBlock(
      { blocker: { code: 'done' }, next: null, others: [], story, checks },
      {
        phase: phase({
          tddMode: 'on',
          tddVerdict: 'fail',
          tddDetail: {
            class: 'history',
            check: 'tests-only',
            files: ['internal/tddcheck/run.go'],
            commit: 'abc1234def',
            output: 'FAIL\tinternal/tddcheck\n',
            suite: 'go',
            reason: 'the run\u2019s first commit changed files that are not tests',
          },
        }),
      },
    );
    const block = screen.getByRole('status', { name: 'TDD check' });
    expect(block.textContent).toContain('the first commit was not tests only');
    expect(block.textContent).toContain('internal/tddcheck/run.go');
    expect(block.textContent).toContain('abc1234');
    expect(block.textContent).toContain('FAIL');
    cleanup();

    renderBlock({ blocker: { code: 'done' }, next: null, others: [], story, checks });
    expect(screen.queryByRole('status', { name: 'TDD check' })).toBeNull();
  });

  it('done renders no action', () => {
    renderBlock({ blocker: { code: 'done' }, next: null, others: [], story, checks });
    expect(screen.getByText('Done')).toBeTruthy();
    for (const label of ['Run', 'Retry', 'Push and open a CR', 'Close phase', 'Skip phase']) {
      expect(screen.queryByRole('button', { name: label })).toBeNull();
    }
  });

  // phase 13: a FAIL verdict names the command that failed it, its exit code
  // and the tail of its output — the card must show all three under the
  // verify-failed blocker, not just the bare "verify failed" title.
  it('verify-failed shows the failed command, its exit code and the output tail', () => {
    renderBlock({
      blocker: {
        code: 'verify-failed',
        params: {
          failedCommand: 'go test ./internal/plan/...',
          exitCode: 1,
          outputTail: 'no packages to test\nFAIL',
        },
      },
      next: { id: 'retry', enabled: true },
      others: [],
      story,
      checks: { ...checks, verifyVerdict: 'fail', verifyDetail: 'the suite named a package that does not exist' },
    } as unknown as PhaseState);
    const why = screen.getByTestId('state-why');
    expect(within(why).getByText(/go test \.\/internal\/plan\/\.\.\./)).toBeTruthy();
    expect(within(why).getByText(/1/)).toBeTruthy();
    expect(within(why).getByText(/no packages to test/)).toBeTruthy();
  });
});
