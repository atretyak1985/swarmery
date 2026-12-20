// @vitest-environment jsdom
//
// The Needs-you phase decision card under the proportional quality gates
// (phase 9). The claims:
//
//   1. who is to blame for a hand-over is a visible chip: `doc` (the review
//      says the phase doc itself is wrong), `executor` (the code still fails
//      after the automatic rounds), `test-writer` (the strict test-writer stage
//      failed before the executor started);
//   2. a `doc` hand-over's primary action opens the plan revise flow — a rerun
//      of the same doc cannot repair it — while its options stay answerable;
//   3. the daemon's `raise-quality` and `rerun-check` answers render as options
//      even when the server sends them without a label.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../api';
import type { NeedsYouItem } from '../api/types';
import { cleanup, fireEvent, render, screen, waitFor, within } from '../test/render';
import { NeedsYou } from './NeedsYou';

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getNeedsYou: vi.fn(),
  fetchApprovals: vi.fn(async () => []),
  startRevision: vi.fn(async () => ({})),
}));

const guard = vi.hoisted(() => ({ answerPhaseDecision: vi.fn() }));
vi.mock('../api/guard', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/guard')>()),
  answerPhaseDecision: guard.answerPhaseDecision,
}));

const nav = vi.hoisted(() => ({ to: vi.fn() }));
vi.mock('react-router-dom', async (importOriginal) => ({
  ...(await importOriginal<typeof import('react-router-dom')>()),
  useNavigate: () => nav.to,
}));

vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));

const NOW = Date.now();
const iso = (offsetMin: number): string => new Date(NOW + offsetMin * 60_000).toISOString();

const PHASE = { taskId: 7, planExternalId: '2026-10-01-line-items', planTitle: 'Line items', phaseId: 42, seq: 3, name: 'Rollout' };

/** A phase held by an open decision with these params and options. */
function held(params: Record<string, unknown>, options: { id: string; label?: string }[]): NeedsYouItem {
  return {
    kind: 'phase',
    sessionId: 0,
    sessionUuid: '',
    sessionName: 'held phase',
    projectSlug: 'shop',
    requestId: null,
    toolName: '',
    preview: '',
    question: '',
    asksQuestion: false,
    blockingSince: iso(-30),
    blockingSeconds: 1800,
    termFocusUrl: null,
    suggestion: null,
    phase: PHASE,
    state: {
      blocker: { code: 'decision-open', params },
      next: { id: 'answer-decision', enabled: true, options },
      others: [],
      story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
      checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    },
  } as unknown as NeedsYouItem;
}

const SPEC = held(
  {
    decisionId: 'D-9',
    source: 'review',
    question: 'Review round 1 did not settle: the review says the phase doc itself is wrong (spec). Repeat the review or accept it as is?',
  },
  [{ id: 'repeat-review' }, { id: 'accept-as-is' }],
);

const EXECUTOR = held(
  {
    decisionId: 'D-10',
    source: 'review',
    question: 'Review round 2 did not settle: the review still fails after round 2. Repeat the review or accept it as is?',
  },
  [{ id: 'repeat-review' }, { id: 'accept-as-is' }, { id: 'raise-quality' }],
);

const TEST_WRITER = held(
  { decisionId: 'D-11', source: 'stop', trigger: 'criterion-impossible', question: 'test-writer: the stage made no commit' },
  [{ id: 'hand-over' }, { id: 'split-off' }],
);

const TDD_ERROR = held(
  { decisionId: 'D-12', source: 'stop: test-first', question: 'The test-first check could not run: the suite command was not found.' },
  [{ id: 'rerun-check' }, { id: 'accept' }],
);

function serve(items: NeedsYouItem[]): void {
  vi.mocked(api.getNeedsYou).mockResolvedValue({ items, generatedAt: new Date(NOW).toISOString() });
}

async function renderPage(): Promise<HTMLElement> {
  render(
    <MemoryRouter initialEntries={['/needs-you']}>
      <NeedsYou />
    </MemoryRouter>,
  );
  // The count: it appears once the queue has loaded (plan 097: «N блокують роботу»).
  await screen.findByText(/\d+ blocking work/);
  const card = screen.getByTestId('needs-you-detail');
  await waitFor(() => expect(card.dataset.kind).toBe('phase'));
  return card;
}

beforeEach(() => {
  window.localStorage.clear();
  vi.clearAllMocks();
});
afterEach(cleanup);

describe('NeedsYou — hand-over cause', () => {
  it('shows a doc chip on a spec hand-over', async () => {
    serve([SPEC]);
    const card = await renderPage();
    expect(within(card).getByTestId('handover-cause').textContent).toBe('doc');
  });

  it('shows an executor chip on a hand-over the code still fails', async () => {
    serve([EXECUTOR]);
    const card = await renderPage();
    expect(within(card).getByTestId('handover-cause').textContent).toBe('executor');
  });

  it('shows a test-writer chip when the strict test-writer stage failed', async () => {
    serve([TEST_WRITER]);
    const card = await renderPage();
    expect(within(card).getByTestId('handover-cause').textContent).toBe('test-writer');
  });

  it('shows no cause chip on a decision that is not a hand-over', async () => {
    serve([TDD_ERROR]);
    const card = await renderPage();
    expect(within(card).queryByTestId('handover-cause')).toBeNull();
  });
});

describe('NeedsYou — a doc hand-over is revised, not rerun', () => {
  it('makes "Revise the plan" the primary action and opens the revise flow', async () => {
    serve([SPEC]);
    const card = await renderPage();
    const revise = within(card).getByRole('button', { name: /^Revise the plan/ });
    fireEvent.click(revise);
    const dialog = await screen.findByRole('dialog', { name: 'Revise this plan' });
    expect(dialog).toBeTruthy();
    fireEvent.change(within(dialog).getByRole('textbox'), { target: { value: 'SC-2 contradicts the out-of-scope list' } });
    fireEvent.click(within(dialog).getByRole('button', { name: /start revision|revise/i }));
    await waitFor(() => expect(api.startRevision).toHaveBeenCalledWith(7, 'SC-2 contradicts the out-of-scope list', 42));
    await waitFor(() => expect(nav.to).toHaveBeenCalledWith('/p/shop/planning'));
  });

  it('keeps the options answerable beside it', async () => {
    guard.answerPhaseDecision.mockResolvedValue(undefined);
    serve([SPEC]);
    const card = await renderPage();
    fireEvent.click(within(card).getByRole('radio', { name: /^Accept as is/ }));
    fireEvent.click(within(card).getByRole('button', { name: /^Answer/ }));
    await waitFor(() => expect(guard.answerPhaseDecision).toHaveBeenCalledWith(7, 42, 'D-9', 'accept-as-is', ''));
  });
});

describe('NeedsYou — quality options', () => {
  it('renders raise-quality as an option with its label', async () => {
    serve([EXECUTOR]);
    const card = await renderPage();
    expect(within(card).getByRole('radio', { name: /^Raise this phase to strict/ })).toBeTruthy();
  });

  it('renders rerun-check as an option with its label', async () => {
    serve([TDD_ERROR]);
    const card = await renderPage();
    expect(within(card).getByRole('radio', { name: /^Re-run the check/ })).toBeTruthy();
  });
});
