// @vitest-environment jsdom
//
// The access-missing checklist (plan phase 8, SC-16): each need kind renders
// its own action, an empty operator-check note is refused before anything is
// sent, a 409 decision-closed says why and re-reads the state, and — through
// PhaseStateBlock — Retry stays aria-disabled with the steps left named while
// the daemon's next action is restore-access.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen, within } from '../../test/render';
import type { EpicPhase, PhaseState, PhaseStateNeed, Session } from '../../api/types';
import { PhaseStateBlock, type PhaseStateBlockProps } from './PhaseStateBlock';
import { RestoreAccessPanel, type RestoreAccessPanelProps } from './RestoreAccessPanel';

const mocks = vi.hoisted(() => ({
  markNeed: vi.fn(),
  openWithInput: vi.fn(),
  terminalAvailable: true,
  usePhaseState: vi.fn(),
  answerPhaseDecision: vi.fn(),
  fetchPhaseDiagnosis: vi.fn(),
}));

vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return { ...real, markNeed: mocks.markNeed, usePhaseState: mocks.usePhaseState };
});
vi.mock('../../workspace/ProjectWorkspaceLayout', () => ({
  useWorkspaceTerminalInput: () => (mocks.terminalAvailable ? mocks.openWithInput : null),
}));
vi.mock('../../api/guard', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/guard')>();
  return { ...real, answerPhaseDecision: mocks.answerPhaseDecision };
});
vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, fetchPhaseDiagnosis: mocks.fetchPhaseDiagnosis };
});

import { MarkNeedError } from '../../api/phaseState';

afterEach(cleanup);
beforeEach(() => {
  mocks.markNeed.mockReset().mockResolvedValue(undefined);
  mocks.openWithInput.mockReset();
  mocks.terminalAvailable = true;
  mocks.usePhaseState.mockReset();
  mocks.answerPhaseDecision.mockReset().mockResolvedValue(undefined);
  mocks.fetchPhaseDiagnosis.mockReset().mockResolvedValue({ blockers: [] });
});

const LOGIN: PhaseStateNeed = { index: 0, kind: 'login', label: 'Sign in to the cloud account', command: 'aws sso login --profile dev', done: false };
const CHECK: PhaseStateNeed = { index: 1, kind: 'operator-check', label: 'Check the orders table has the new column', done: false };
const EXTERNAL: PhaseStateNeed = {
  index: 2,
  kind: 'external',
  label: 'Wait for the schema PR to merge',
  ref: 'https://example.com/org/repo/pull/12',
  done: false,
};

function renderPanel(over: Partial<RestoreAccessPanelProps> = {}): RestoreAccessPanelProps {
  const props: RestoreAccessPanelProps = {
    taskId: 9,
    phaseId: 7,
    decisionId: 'D-3',
    reason: 'I cannot reach the database without a signed-in session.',
    needs: [LOGIN, CHECK, EXTERNAL],
    terms: null,
    answerOtherwise: null,
    onChanged: vi.fn(),
    ...over,
  };
  render(<RestoreAccessPanel {...props} />);
  return props;
}

const row = (index: number): HTMLElement => screen.getByTestId(`need-${String(index)}`);

describe('RestoreAccessPanel — need rows', () => {
  it('quotes the reason once and says the agent never gets credentials', () => {
    renderPanel();
    expect(screen.getByText('“I cannot reach the database without a signed-in session.”')).toBeTruthy();
    expect(screen.getByText(/The agent is not given your credentials/)).toBeTruthy();
  });

  it('login: shows the command, copies it, and opens a terminal with it typed but not run', () => {
    const props = renderPanel();
    const r = within(row(0));
    expect(r.getByText('aws sso login --profile dev').tagName).toBe('CODE');
    expect(r.getByRole('button', { name: 'Copy: aws sso login --profile dev' })).toBeTruthy();

    fireEvent.click(r.getByRole('button', { name: 'Open in terminal' }));
    expect(mocks.openWithInput).toHaveBeenCalledTimes(1);
    const typed = mocks.openWithInput.mock.calls[0]?.[0] as string;
    expect(typed).toBe('aws sso login --profile dev');
    expect(typed).not.toMatch(/[\r\n]/);

    fireEvent.click(r.getByRole('button', { name: 'Done, I signed in' }));
    expect(mocks.markNeed).toHaveBeenCalledWith(9, 7, 'D-3', 0, undefined);
    expect(props.onChanged).not.toHaveBeenCalled(); // only after the mark resolves
  });

  it('login: hides "Open in terminal" outside a workspace (no dock to open)', () => {
    mocks.terminalAvailable = false;
    renderPanel();
    expect(within(row(0)).queryByRole('button', { name: 'Open in terminal' })).toBeNull();
    expect(within(row(0)).getByRole('button', { name: 'Copy: aws sso login --profile dev' })).toBeTruthy();
  });

  it('operator-check: a labelled textarea, saved with the note', async () => {
    const props = renderPanel();
    const box = within(row(1)).getByLabelText('What you saw');
    expect(box.tagName).toBe('TEXTAREA');
    expect(box.getAttribute('maxLength')).toBe('4000');
    fireEvent.change(box, { target: { value: '  column is there, 0 rows  ' } });
    await act(async () => {
      fireEvent.click(within(row(1)).getByRole('button', { name: 'Save the result' }));
    });
    expect(mocks.markNeed).toHaveBeenCalledWith(9, 7, 'D-3', 1, 'column is there, 0 rows');
    expect(props.onChanged).toHaveBeenCalledTimes(1);
  });

  it('operator-check: an empty note shows note-required under the field and sends nothing', () => {
    renderPanel();
    fireEvent.change(within(row(1)).getByLabelText('What you saw'), { target: { value: '   ' } });
    fireEvent.click(within(row(1)).getByRole('button', { name: 'Save the result' }));
    expect(mocks.markNeed).not.toHaveBeenCalled();
    expect(within(row(1)).getByRole('alert').textContent).toBe('Write what you saw before saving.');
  });

  it('operator-check: a 400 note-required from the daemon shows under the field', async () => {
    mocks.markNeed.mockRejectedValue(new MarkNeedError(400, { error: 'note required', code: 'note-required' }, 'x'));
    const props = renderPanel();
    fireEvent.change(within(row(1)).getByLabelText('What you saw'), { target: { value: 'ok' } });
    await act(async () => {
      fireEvent.click(within(row(1)).getByRole('button', { name: 'Save the result' }));
    });
    expect(within(row(1)).getByRole('alert').textContent).toBe('Write what you saw before saving.');
    expect(props.onChanged).not.toHaveBeenCalled();
  });

  it('external: links the change request in a new tab, says it waits, marks it merged', async () => {
    renderPanel();
    const r = within(row(2));
    const link = r.getByRole('link', { name: /pull\/12/ });
    expect(link.getAttribute('href')).toBe('https://example.com/org/repo/pull/12');
    expect(link.getAttribute('target')).toBe('_blank');
    expect(r.getByText('Waiting for the merge')).toBeTruthy();
    await act(async () => {
      fireEvent.click(r.getByRole('button', { name: 'Already merged' }));
    });
    expect(mocks.markNeed).toHaveBeenCalledWith(9, 7, 'D-3', 2, undefined);
  });

  it('a done need says who closed it in text, shows the note, and offers no action', () => {
    renderPanel({
      needs: [
        { ...CHECK, done: true, doneBy: 'operator', note: 'column is there' },
        { ...EXTERNAL, done: true, doneBy: 'provider' },
      ],
    });
    const check = within(row(1));
    expect(check.getByText('✓ done')).toBeTruthy();
    expect(check.getByText('Marked done by you')).toBeTruthy();
    expect(check.getByText('column is there')).toBeTruthy();
    expect(check.queryByRole('button')).toBeNull();
    expect(within(row(2)).getByText('Merged (checked automatically)')).toBeTruthy();
    expect(within(row(2)).queryByRole('button')).toBeNull();
    expect(screen.getByText('0 access steps left')).toBeTruthy();
  });

  it('a 409 decision-closed says why in one sentence and re-reads the state', async () => {
    mocks.markNeed.mockRejectedValue(new MarkNeedError(409, { error: 'decision closed', code: 'decision-closed' }, 'x'));
    const props = renderPanel();
    await act(async () => {
      fireEvent.click(within(row(2)).getByRole('button', { name: 'Already merged' }));
    });
    expect(within(row(2)).getByRole('alert').textContent).toBe('The stop was already answered elsewhere — the phase state has been re-read.');
    expect(props.onChanged).toHaveBeenCalledTimes(1);
  });

  it('"Answer otherwise" reveals the stop’s own answers', () => {
    renderPanel({ answerOtherwise: <div data-testid="answers">answers</div> });
    expect(screen.queryByTestId('answers')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Answer otherwise' }));
    expect(screen.getByTestId('answers')).toBeTruthy();
  });
});

// ── Through PhaseStateBlock: the restore-access branch ───────────────────────

const story: PhaseState['story'] = {
  runOutcome: 'completed',
  criteriaBefore: 1,
  criteriaAfter: 1,
  criteriaTotal: 4,
  agentMessage: null,
  guardBlocks: 0,
  runs: 1,
};
const checks: PhaseState['checks'] = { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 };

function renderBlock(state: PhaseState): void {
  mocks.usePhaseState.mockReturnValue({ state, loading: false, error: null, refetch: vi.fn() });
  const props: PhaseStateBlockProps = {
    taskId: 9,
    phaseId: 7,
    phase: { id: 7, seq: 7, runState: 'stopped', runError: null, reviewBlocks: [], legacyReview: false, reviewHold: '', reviewDecision: null } as unknown as EpicPhase,
    sessions: [] as readonly Session[],
    now: Date.now(),
    terms: null,
    checksOpen: false,
    onChecksOpenChange: vi.fn(),
    onTab: vi.fn(),
    onRun: vi.fn(),
    onDocChanged: vi.fn(),
  };
  render(
    <MemoryRouter>
      <PhaseStateBlock {...props} />
    </MemoryRouter>,
  );
}

const accessState = (needs: PhaseStateNeed[]): PhaseState => ({
  blocker: {
    code: 'access-missing',
    params: { decisionId: 'D-3', source: 'stop', trigger: 'access-error', question: 'No signed-in session.', needsOpen: needs.filter((n) => !n.done).length },
  },
  next: {
    id: 'restore-access',
    enabled: true,
    needs,
    options: [{ id: 'skip-db', label: 'Skip the database step' }],
  },
  others: [],
  story,
  checks,
});

describe('PhaseStateBlock — access-missing', () => {
  it('titles the blocker, keeps Retry aria-disabled with the steps left named, and says credentials stay with you', () => {
    renderBlock(accessState([LOGIN, CHECK, { ...EXTERNAL, done: true, doneBy: 'provider' }]));
    expect(screen.getByText('The agent lacks access')).toBeTruthy();
    const retry = screen.getByRole('button', { name: 'Retry' });
    expect(retry.getAttribute('aria-disabled')).toBe('true');
    expect(screen.getByText('2 access steps left')).toBeTruthy();
    expect(screen.getByText(/The agent is not given your credentials/)).toBeTruthy();
    // Clicking the disabled Retry starts nothing.
    fireEvent.click(retry);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('"Answer otherwise" offers the stop’s own options, answered inline', async () => {
    renderBlock(accessState([LOGIN]));
    fireEvent.click(screen.getByRole('button', { name: 'Answer otherwise' }));
    // The same choice as any decision: pick, then the one submit.
    fireEvent.click(screen.getByRole('radio', { name: /^Skip the database step/ }));
    // An access stop is an agent-declared stop: an answer of its own is offered too.
    expect(screen.getByRole('radio', { name: /^My own answer/ })).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^Answer: Skip the database step/ }));
    });
    expect(mocks.answerPhaseDecision).toHaveBeenCalledWith(9, 7, 'D-3', 'skip-db', '');
  });

  it('once the daemon hands back retry, the ordinary enabled Retry replaces the checklist', () => {
    renderBlock({
      blocker: { code: 'verify-failed' },
      next: { id: 'retry', enabled: true },
      others: [],
      story,
      checks,
    });
    expect(screen.queryByTestId('restore-access')).toBeNull();
    const retry = screen.getByRole('button', { name: 'Retry' });
    expect(retry.getAttribute('aria-disabled')).toBe('false');
    expect(screen.queryByText(/access steps? left/)).toBeNull();
  });
});
