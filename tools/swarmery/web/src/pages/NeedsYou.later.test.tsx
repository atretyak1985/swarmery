// @vitest-environment jsdom
//
// Needs you's lower sections: what waits on the operator without blocking a
// session, and what the triage agent closed on its own. The claims:
//
//   1. Advisor findings, agent changes, alerts, plan reviews and lesson
//      retirements sit under "Can wait", strictly after the blocking groups, each
//      with its own decision; a paused account leads the section (SC-4).
//   2. The agent's suggestion shows on the row and in the card, and its button
//      accepts the verdict (SC-4).
//   3. j/k run on from the blocking rows into the lower ones; `e` only focuses a
//      lower card's main button and `x` does nothing there (D-8, SC-4).
//   4. Blocking first, always: answering a blocker opens the next blocker while
//      one is left, the first row that can wait once none is (SC-4).
//   5. "Closed by the agent" lists the applied verdicts of the last 7 days, and
//      undo calls the endpoint and reloads both lists (SC-5).
//   6. ?section=later|handled and ?kind=<inbox tab> open a lower row when the
//      URL names nothing that blocks; ?item= still wins (SC-4, SC-5).
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/NeedsYou.later.test.tsx`.

import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../api';
import * as alerts from '../api/alerts';
import * as lessons from '../api/lessons';
import * as reviews from '../api/reviews';
import type { Review } from '../api/reviews';
import * as triage from '../api/triage';
import type { TriageVerdict } from '../api/triage';
import type { NeedsYouItem, PermissionRequest } from '../api/types';
import { itemKey } from '../lib/needsYou';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '../test/render';
import { NeedsYou } from './NeedsYou';

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getNeedsYou: vi.fn(),
  fetchApprovals: vi.fn(async () => []),
  resolveApproval: vi.fn(async () => ({})),
  fetchRecommendations: vi.fn(),
  fetchProjectRecommendations: vi.fn(),
  fetchProposals: vi.fn(),
  patchRecommendation: vi.fn(async () => ({})),
  patchProposal: vi.fn(async () => undefined),
}));

vi.mock('../api/alerts', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/alerts')>()),
  fetchAlerts: vi.fn(async () => []),
  resumeAccount: vi.fn(async () => undefined),
}));

vi.mock('../api/lessons', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/lessons')>()),
  fetchRetirements: vi.fn(async () => []),
  confirmRetirement: vi.fn(async () => ({})),
  keepLesson: vi.fn(async () => ({})),
}));

vi.mock('../api/reviews', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/reviews')>()),
  fetchUnackedPlanReviews: vi.fn(async () => []),
  ackReview: vi.fn(async () => null),
}));

vi.mock('../api/triage', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/triage')>()),
  fetchActiveTriageRun: vi.fn(async () => null),
  fetchTriageRun: vi.fn(async () => null),
  fetchTriageVerdicts: vi.fn(async () => []),
  fetchTriageAudit: vi.fn(async () => ({ answered: 0, agree: 0, byQuestion: [] })),
  acceptTriageVerdict: vi.fn(async () => ({})),
  undoTriageVerdict: vi.fn(async () => ({})),
}));

vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));

const NOW = Date.now();
const iso = (offsetSec: number): string => new Date(NOW + offsetSec * 1000).toISOString();

/** One blocking permission, decided in the upper section. */
const APPROVAL: NeedsYouItem = {
  kind: 'approval',
  sessionId: 4,
  sessionUuid: 'u-4',
  sessionName: 'lint fix',
  projectSlug: 'shop',
  requestId: 11,
  toolName: 'Bash',
  preview: 'npm run lint',
  question: '',
  asksQuestion: false,
  blockingSince: iso(-300),
  blockingSeconds: 300,
  termFocusUrl: null,
  suggestion: null,
};

const SECOND: NeedsYouItem = {
  ...APPROVAL,
  sessionId: 5,
  sessionUuid: 'u-5',
  sessionName: 'build',
  requestId: 12,
  preview: 'npm run build',
  blockingSince: iso(-120),
};

function request(id: number, sessionId: number, command: string): PermissionRequest {
  return {
    id,
    sessionId,
    toolName: 'Bash',
    requestJson: JSON.stringify({ tool_name: 'Bash', tool_input: { command } }),
    status: 'pending',
    requestedAt: iso(-300),
    resolvedAt: null,
    resolvedVia: null,
    reason: null,
    expiresAt: iso(120),
    riskClass: '',
  };
}

const REC = {
  id: 6,
  rule: 'R2',
  target: 'implementation-agent',
  title: 'implementation-agent fails 3× the fleet',
  detail: 'Most failures are one thing.',
  created_at: iso(-86400),
};

const PROPOSAL = {
  id: 7,
  agent: 'implementation-agent',
  agent_path: 'agents/implementation-agent.md',
  target_path: '',
  target_kind: 'agent',
  diff: '+ tool hygiene',
  rationale: 'writes outside its worktree',
  created_at: iso(-2 * 86400),
};

const RETIRE = {
  id: 8,
  title: 'Index every FK child column',
  guidance: 'Index them.',
  reason: 'ineffective',
  detail: 'no measured drop',
  proposedAt: iso(-3 * 86400),
  autoRetireAt: null,
};

const BREAKER = {
  id: 4,
  rule: 'account_breaker_open',
  target: 'account:work',
  severity: 'error',
  message: 'Claude refused this account. Runs on it are paused until a probe succeeds.',
  detectedAt: iso(-600),
  account: 'work',
  kind: 'auth',
  reason: "Claude refused this account's access",
  openedAt: iso(-600),
};

const OUTAGE_MESSAGE =
  "9 permission checks got no verdict in the last 10 minutes across 2 sessions — Claude Code's server-side classifier is failing; affected sessions pause until it recovers.";

const OUTAGE = {
  id: 5,
  rule: 'auto_mode_no_verdict',
  target: 'auto-mode-classifier',
  severity: 'warn',
  message: OUTAGE_MESSAGE,
  detectedAt: iso(-120),
};

const REVIEW: Review = {
  id: 12,
  scope: 'plan',
  taskId: 9,
  planTitle: 'Order line items',
  projectSlug: 'shop',
  phaseId: null,
  phaseName: '',
  sessionUuid: 'rev-1',
  runSessionUuid: '',
  branchSetKey: 'abc',
  verdict: 'fail',
  detail: '',
  findings: '- P0 api/orders.go:40 — phase 2 reads a column phase 1 never added\nVERDICT: FAIL',
  fixRound: 0,
  costUsd: null,
  treeBefore: 't',
  treeAfter: 't',
  startedAt: iso(-3600),
  finishedAt: iso(-3000),
  ackedAt: null,
};

function verdict(over: Partial<TriageVerdict>): TriageVerdict {
  return {
    id: 1,
    runId: 7,
    kind: 'advisor',
    class: '',
    ref: '6',
    itemKey: '',
    title: 'implementation-agent fails 3× the fleet',
    value: 'track',
    reason: 'Seen in three runs.',
    payload: null,
    prior: null,
    state: 'suggested',
    createdAt: iso(-3600),
    decidedAt: null,
    projectId: null,
    ...over,
  };
}

function serve(items: NeedsYouItem[]): void {
  vi.mocked(api.getNeedsYou).mockResolvedValue({ items, generatedAt: new Date(NOW).toISOString() });
}

function recommendations(list: unknown[]): void {
  vi.mocked(api.fetchRecommendations).mockResolvedValue({ recommendations: list } as never);
  vi.mocked(api.fetchProjectRecommendations).mockResolvedValue({ recommendations: list } as never);
}

function verdicts(byState: Partial<Record<string, TriageVerdict[]>>): void {
  vi.mocked(triage.fetchTriageVerdicts).mockImplementation(async (states) =>
    states.flatMap((st) => byState[st] ?? []),
  );
}

function renderPage(url = '/needs-you'): void {
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="/needs-you" element={<NeedsYou />} />
        <Route path="/p/:slug/needs-you" element={<NeedsYou />} />
      </Routes>
    </MemoryRouter>,
  );
}

function laterRows(): HTMLElement[] {
  return screen.queryAllByTestId('needs-you-later-row');
}

function handledRows(): HTMLElement[] {
  return screen.queryAllByTestId('needs-you-handled-row');
}

function detail(): HTMLElement {
  return screen.getByTestId('needs-you-detail');
}

function isCurrent(row: HTMLElement | undefined): boolean {
  return row?.querySelector('[aria-current="true"]') != null;
}

/** `a` comes before `b` in the document. */
function before(a: Node, b: Node): boolean {
  return (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
}

async function press(...keys: string[]): Promise<void> {
  for (const key of keys) {
    await act(async () => {
      fireEvent.keyDown(window, { key });
    });
  }
}

// Can wait / Closed by the agent collapse behind a toggle, closed by default
// (plan 097 phase 2): a test that inspects their rows opens the section first.
async function openLater(): Promise<void> {
  const toggle = await screen.findByRole('button', { name: /Can wait/ });
  if (toggle.getAttribute('aria-expanded') === 'false') fireEvent.click(toggle);
}

async function openHandled(): Promise<void> {
  const toggle = await screen.findByRole('button', { name: /Closed by the agent/ });
  if (toggle.getAttribute('aria-expanded') === 'false') fireEvent.click(toggle);
}

beforeEach(() => {
  vi.clearAllMocks();
  window.localStorage.clear();
  serve([]);
  vi.mocked(api.fetchApprovals).mockResolvedValue([request(11, 4, 'npm run lint'), request(12, 5, 'npm run build')]);
  recommendations([]);
  vi.mocked(api.fetchProposals).mockResolvedValue({ proposals: [] } as never);
  vi.mocked(lessons.fetchRetirements).mockResolvedValue([]);
  vi.mocked(alerts.fetchAlerts).mockResolvedValue([]);
  vi.mocked(reviews.fetchUnackedPlanReviews).mockResolvedValue([]);
  vi.mocked(triage.fetchActiveTriageRun).mockResolvedValue(null);
  vi.mocked(triage.fetchTriageAudit).mockResolvedValue({ answered: 0, agree: 0, byQuestion: [] });
  verdicts({});
});

afterEach(cleanup);

describe('NeedsYou: can wait', () => {
  it('lists a non-blocking advisor finding under Can wait, after the blocking group [SC-4]', async () => {
    serve([APPROVAL]);
    recommendations([REC]);
    renderPage();
    await openLater();
    const [later] = await screen.findAllByTestId('needs-you-later-row');
    const blocking = await screen.findByTestId('needs-you-row');
    const head = screen.getByText('Can wait · nothing here blocks a session');
    expect(before(blocking, head)).toBe(true);
    expect(before(head, later as HTMLElement)).toBe(true);
    expect(later?.dataset.kind).toBe('advisor');
    expect(within(later as HTMLElement).getByTestId('row-kicker').textContent).toBe('advisor noticed');
    expect(within(later as HTMLElement).getByText('implementation-agent fails 3× the fleet')).toBeTruthy();
    await screen.findByText('1 blocked on you · 1 can wait · oldest first');
    // Blocking first, always: the permission is the open card.
    await waitFor(() => expect(detail().dataset.kind).toBe('approval'));
  });

  it('accepting an advisor finding tracks it, and the row leaves [SC-4]', async () => {
    let open: unknown[] = [REC];
    vi.mocked(api.fetchRecommendations).mockImplementation(async () => ({ recommendations: open }) as never);
    vi.mocked(api.patchRecommendation).mockImplementation(async () => {
      open = [];
      return {} as never;
    });
    renderPage();
    await screen.findAllByTestId('needs-you-later-row');
    // Nothing blocks: the finding is the open card, and the list is not "empty".
    await waitFor(() => expect(detail().dataset.kind).toBe('advisor'));
    expect(screen.queryByText(/^Nothing is blocked on you\./)).toBeNull();
    fireEvent.click(within(detail()).getByRole('button', { name: /^track this/ }));
    await waitFor(() => expect(api.patchRecommendation).toHaveBeenCalledWith(6, 'accepted'));
    await waitFor(() => expect(laterRows()).toHaveLength(0));
    expect(await screen.findByText('Nothing blocked on you.')).toBeTruthy();
    expect(screen.getByText(/^Nothing is blocked on you\./)).toBeTruthy();
  });

  it('puts a paused account first in the section, and probe & resume resumes it [SC-4]', async () => {
    recommendations([REC]);
    vi.mocked(api.fetchProposals).mockResolvedValue({ proposals: [PROPOSAL] } as never);
    vi.mocked(alerts.fetchAlerts).mockResolvedValue([BREAKER] as never);
    renderPage();
    await waitFor(() => expect(laterRows()).toHaveLength(3));
    expect(laterRows().map((r) => r.dataset.kind)).toEqual(['alert', 'advisor', 'proposal']);
    expect(laterRows()[0]?.textContent).toContain('Account work is paused');
    await waitFor(() => expect(detail().dataset.kind).toBe('alert'));
    fireEvent.click(within(detail()).getByRole('button', { name: /probe & resume/ }));
    await waitFor(() => expect(alerts.resumeAccount).toHaveBeenCalledWith('work'));
  });

  it('shows an auto mode outage with nothing to press [SC-4]', async () => {
    vi.mocked(alerts.fetchAlerts).mockResolvedValue([OUTAGE] as never);
    renderPage();
    const [row] = await screen.findAllByTestId('needs-you-later-row');
    expect(row?.textContent).toContain('Permission checks are getting no verdict');
    await waitFor(() => expect(detail().dataset.kind).toBe('alert'));
    expect(detail().textContent).toContain(OUTAGE_MESSAGE);
    expect(within(detail()).queryByRole('button', { name: /probe & resume/ })).toBeNull();
    await press('e', 'x');
    expect(alerts.resumeAccount).not.toHaveBeenCalled();
  });

  it('acks a plan review, and it leaves the list [SC-4]', async () => {
    let open: Review[] = [REVIEW];
    vi.mocked(reviews.fetchUnackedPlanReviews).mockImplementation(async () => open);
    vi.mocked(reviews.ackReview).mockImplementation(async () => {
      open = [];
      return null as never;
    });
    renderPage();
    const [row] = await screen.findAllByTestId('needs-you-later-row');
    expect(row?.textContent).toContain('Plan review: Order line items');
    await waitFor(() => expect(detail().dataset.kind).toBe('review'));
    expect(within(detail()).getByLabelText('review findings').textContent).toContain(
      'phase 2 reads a column phase 1 never added',
    );
    fireEvent.click(within(detail()).getByRole('button', { name: /^ack/ }));
    await waitFor(() => expect(reviews.ackReview).toHaveBeenCalledWith(12));
    await waitFor(() => expect(laterRows()).toHaveLength(0));
  });

  it('offers to retire a lesson or keep it [SC-4]', async () => {
    vi.mocked(lessons.fetchRetirements).mockResolvedValue([RETIRE] as never);
    renderPage();
    const [row] = await screen.findAllByTestId('needs-you-later-row');
    expect(row?.textContent).toContain('Stop using “Index every FK child column”?');
    await waitFor(() => expect(detail().dataset.kind).toBe('retire'));
    fireEvent.click(within(detail()).getByRole('button', { name: /^retire/ }));
    await waitFor(() => expect(lessons.confirmRetirement).toHaveBeenCalledWith(8));
    cleanup();

    renderPage();
    await screen.findAllByTestId('needs-you-later-row');
    await waitFor(() => expect(detail().dataset.kind).toBe('retire'));
    fireEvent.click(within(detail()).getByRole('button', { name: /^keep/ }));
    await waitFor(() => expect(lessons.keepLesson).toHaveBeenCalledWith(8));
  });

  it('approves or rejects an agent change [SC-4]', async () => {
    vi.mocked(api.fetchProposals).mockResolvedValue({ proposals: [PROPOSAL] } as never);
    renderPage();
    await screen.findAllByTestId('needs-you-later-row');
    await waitFor(() => expect(detail().dataset.kind).toBe('proposal'));
    expect(detail().textContent).toContain('A change to implementation-agent, drafted from its evidence');
    fireEvent.click(within(detail()).getByRole('button', { name: /^approve/ }));
    await waitFor(() => expect(api.patchProposal).toHaveBeenCalledWith(7, 'approved'));
    cleanup();

    renderPage();
    await screen.findAllByTestId('needs-you-later-row');
    await waitFor(() => expect(detail().dataset.kind).toBe('proposal'));
    fireEvent.click(within(detail()).getByRole('button', { name: /^reject/ }));
    await waitFor(() => expect(api.patchProposal).toHaveBeenCalledWith(7, 'rejected'));
  });

  it('marks a fleet-wide kind as such under a project scope [SC-4]', async () => {
    vi.mocked(api.fetchProposals).mockResolvedValue({ proposals: [PROPOSAL] } as never);
    renderPage('/p/shop/needs-you');
    const [row] = await screen.findAllByTestId('needs-you-later-row');
    expect(row?.textContent).toContain('fleet-wide');
    await waitFor(() => expect(detail().dataset.kind).toBe('proposal'));
    expect(within(detail()).getByText('· fleet-wide')).toBeTruthy();
  });

  it('shows the agent suggestion on the row and in the card; its button accepts the verdict [SC-4]', async () => {
    recommendations([REC]);
    verdicts({ suggested: [verdict({ id: 41 })] });
    renderPage();
    await waitFor(() => expect(laterRows()[0]?.textContent).toContain('agent: track this'));
    await waitFor(() => expect(detail().dataset.kind).toBe('advisor'));
    expect(within(detail()).getByText('agent suggests: track this')).toBeTruthy();
    expect(within(detail()).getByText('Seen in three runs.')).toBeTruthy();
    fireEvent.click(within(detail()).getByRole('button', { name: /^track this · agent's suggestion/ }));
    await waitFor(() => expect(triage.acceptTriageVerdict).toHaveBeenCalledWith(41));
    expect(api.patchRecommendation).not.toHaveBeenCalled();
  });

  it('keep, dismiss and fix-card suggestions each describe their own action [SC-4]', async () => {
    vi.mocked(lessons.fetchRetirements).mockResolvedValue([RETIRE] as never);
    verdicts({ suggested: [verdict({ id: 43, kind: 'retire', ref: '8', value: 'keep' })] });
    renderPage();
    expect(await screen.findByRole('button', { name: /^keep it · agent's suggestion/ })).toBeTruthy();
    expect(
      screen.getByText('The proposal closes and this reason is held off for 30 days. The lesson stays in use.'),
    ).toBeTruthy();
    cleanup();

    vi.mocked(lessons.fetchRetirements).mockResolvedValue([]);
    recommendations([REC]);
    verdicts({ suggested: [verdict({ id: 44, value: 'dismiss' })] });
    renderPage();
    expect(await screen.findByRole('button', { name: /^dismiss · agent's suggestion/ })).toBeTruthy();
    expect(screen.getByText(/The recommendation is closed\. It reopens on its own/)).toBeTruthy();
    cleanup();

    verdicts({
      suggested: [verdict({ id: 45, value: 'fix-card', payload: { title: 'Fix it', prompt: 'Do it' } })],
    });
    renderPage();
    expect(await screen.findByRole('button', { name: /^open the fix task · agent's suggestion/ })).toBeTruthy();
    expect(screen.getByText(/A task is created on the project's board with the text below/)).toBeTruthy();
  });
});

describe('NeedsYou: keys and selection across the sections', () => {
  it('j from the last blocking row opens the first row that can wait; e focuses, x does nothing [SC-4]', async () => {
    serve([APPROVAL]);
    recommendations([REC]);
    renderPage();
    await screen.findByRole('button', { name: /Can wait/ }); // the later source has loaded
    await screen.findByRole('button', { name: /^allow once/ });
    expect(detail().dataset.kind).toBe('approval');
    expect(screen.getByText('x deny')).toBeTruthy();

    await press('j');
    expect(isCurrent(laterRows()[0])).toBe(true);
    expect(detail().dataset.kind).toBe('advisor');
    expect(screen.queryByText('x deny')).toBeNull();

    await press('e');
    expect(document.activeElement).toBe(within(detail()).getByRole('button', { name: /^track this/ }));
    expect(api.patchRecommendation).not.toHaveBeenCalled();

    await press('x');
    expect(api.patchRecommendation).not.toHaveBeenCalled();
    expect(api.resolveApproval).not.toHaveBeenCalled();
    expect(detail().dataset.kind).toBe('advisor');

    await press('k');
    expect(detail().dataset.kind).toBe('approval');
  });

  it('once the last blocker is answered, the first row that can wait opens [SC-4]', async () => {
    serve([APPROVAL]);
    recommendations([REC]);
    renderPage();
    await screen.findByRole('button', { name: /Can wait/ }); // the later source has loaded
    const row = await screen.findByTestId('needs-you-row');
    fireEvent.click(within(row).getByRole('button'));
    serve([]);
    fireEvent.click(await screen.findByRole('button', { name: /^allow once/ }));
    await waitFor(() => expect(api.resolveApproval).toHaveBeenCalledWith(11, 'approve', undefined, undefined));
    await waitFor(() => expect(detail().dataset.kind).toBe('advisor'));
    expect(isCurrent(laterRows()[0])).toBe(true);
  });

  it('while a blocker is left, answering one opens the next blocker, not a row that can wait [SC-4]', async () => {
    serve([APPROVAL, SECOND]);
    recommendations([REC]);
    renderPage();
    await screen.findByRole('button', { name: /Can wait/ }); // the later source has loaded
    await waitFor(() => expect(screen.getAllByTestId('needs-you-row')).toHaveLength(2));
    const last = screen.getAllByTestId('needs-you-row')[1] as HTMLElement;
    fireEvent.click(within(last).getByRole('button'));
    expect(await within(detail()).findByText('npm run build')).toBeTruthy();
    serve([APPROVAL]);
    fireEvent.click(within(detail()).getByRole('button', { name: /^allow once/ }));
    await waitFor(() => expect(api.resolveApproval).toHaveBeenCalledWith(12, 'approve', undefined, undefined));
    await waitFor(() => expect(screen.getAllByTestId('needs-you-row')).toHaveLength(1));
    expect(detail().dataset.kind).toBe('approval');
    expect(await within(detail()).findByText('npm run lint')).toBeTruthy();
  });

  it('?kind=<tab> and ?section=later open a row that can wait; ?item= still wins [SC-4]', async () => {
    serve([APPROVAL]);
    recommendations([REC]);
    vi.mocked(lessons.fetchRetirements).mockResolvedValue([RETIRE] as never);
    renderPage('/needs-you?kind=retire');
    await waitFor(() => expect(detail().dataset.kind).toBe('retire'));
    cleanup();

    renderPage('/needs-you?section=later');
    await waitFor(() => expect(detail().dataset.kind).toBe('advisor'));
    cleanup();

    renderPage(`/needs-you?section=later&item=${encodeURIComponent(itemKey(APPROVAL))}`);
    await screen.findByRole('button', { name: /^allow once/ });
    expect(detail().dataset.kind).toBe('approval');
  });
});

describe('NeedsYou: closed by the agent', () => {
  const OLDER = verdict({ id: 61, state: 'applied', title: 'Dup advisor finding', value: 'dismiss', createdAt: iso(-7200) });
  const NEWER = verdict({ id: 62, state: 'applied', title: 'Stale lesson', kind: 'retire', ref: '9', value: 'stop', createdAt: iso(-600) });

  it('lists applied verdicts under their own head; undo calls the endpoint and reloads both lists [SC-5]', async () => {
    serve([APPROVAL]);
    verdicts({ applied: [OLDER] });
    renderPage();
    await openHandled();
    const [row] = await screen.findAllByTestId('needs-you-handled-row');
    const head = screen.getByText('Closed by the agent · 7 d · undo any');
    const blocking = await screen.findByTestId('needs-you-row');
    expect(before(blocking, head)).toBe(true);
    expect(before(head, row as HTMLElement)).toBe(true);
    expect(row?.textContent).toContain('Dup advisor finding');

    fireEvent.click(within(row as HTMLElement).getByRole('button'));
    expect(detail().dataset.kind).toBe('handled');
    const items = vi.mocked(api.fetchRecommendations).mock.calls.length;
    const lists = vi.mocked(triage.fetchTriageVerdicts).mock.calls.length;
    fireEvent.click(within(detail()).getByRole('button', { name: /^undo/ }));
    await waitFor(() => expect(triage.undoTriageVerdict).toHaveBeenCalledWith(61));
    await waitFor(() => expect(vi.mocked(api.fetchRecommendations).mock.calls.length).toBeGreaterThan(items));
    expect(vi.mocked(triage.fetchTriageVerdicts).mock.calls.length).toBeGreaterThan(lists);
  });

  it('?section=handled opens the newest closed row [SC-5]', async () => {
    serve([APPROVAL]);
    verdicts({ applied: [OLDER, NEWER] });
    renderPage('/needs-you?section=handled');
    await waitFor(() => expect(handledRows()).toHaveLength(2));
    await waitFor(() => expect(detail().dataset.kind).toBe('handled'));
    expect(handledRows()[0]?.textContent).toContain('Stale lesson');
    expect(isCurrent(handledRows()[0])).toBe(true);
    expect(within(detail()).getByRole('button', { name: /^undo/ })).toBeTruthy();
  });

  it('with nothing waiting, says so and keeps what the agent closed in reach [SC-5]', async () => {
    verdicts({ applied: [OLDER] });
    renderPage();
    await screen.findByRole('button', { name: /Closed by the agent/ }); // the verdict has loaded
    expect(screen.getByText(/^Nothing is blocked on you\./)).toBeTruthy();
    // A closed row never opens on its own: it is history, not a decision.
    expect(await screen.findByText('Nothing blocked on you.')).toBeTruthy();
    expect(within(detail()).queryByRole('button', { name: /^undo/ })).toBeNull();
  });
});

// Cases the retired Inbox page held, on their new home (SC-7): the card anatomy,
// a failed source, and a Today feed row's `?item=` naming a lower row.
describe('NeedsYou: what the Inbox page checked', () => {
  const primaries = (): Element[] => [...detail().querySelectorAll('[data-primary]')];

  it('gives every kind that can wait exactly one primary, and no triage banner [SC-7]', async () => {
    recommendations([REC]);
    vi.mocked(api.fetchProposals).mockResolvedValue({ proposals: [PROPOSAL] } as never);
    vi.mocked(lessons.fetchRetirements).mockResolvedValue([RETIRE] as never);
    renderPage();
    await waitFor(() => expect(laterRows()).toHaveLength(3));
    for (const row of laterRows()) {
      fireEvent.click(within(row).getByRole('button'));
      await waitFor(() => expect(detail().dataset.kind).toBe(row.dataset.kind));
      expect(primaries(), row.dataset.kind).toHaveLength(1);
    }
    expect(screen.queryByText(/run triage/)).toBeNull();
  });

  it('heads a lower card with the band: the title in it, the primary under it [SC-7]', async () => {
    recommendations([REC]);
    renderPage();
    await waitFor(() => expect(detail().dataset.kind).toBe('advisor'));
    const heading = within(detail()).getByRole('heading', { level: 2 });
    const band = heading.parentElement?.parentElement as HTMLElement;
    expect(band.className).toContain('border-b');
    expect(band.className).toContain('bg-bg');
    expect(band.contains(primaries()[0] as Element)).toBe(false);
  });

  it('shows a failed source as a row, not a blank section [SC-7]', async () => {
    recommendations([REC]);
    vi.mocked(lessons.fetchRetirements).mockResolvedValue([RETIRE] as never);
    vi.mocked(api.fetchProposals).mockRejectedValue(new Error('boom'));
    renderPage();
    await waitFor(() => expect(laterRows()).toHaveLength(2));
    expect(screen.getByRole('alert').textContent).toContain("couldn't load agent changes");
  });

  it('opens the lower row a Today feed row names with ?item= (D-7) [SC-7]', async () => {
    recommendations([REC]);
    vi.mocked(lessons.fetchRetirements).mockResolvedValue([RETIRE] as never);
    renderPage(`/needs-you?section=later&item=${encodeURIComponent('retire:8')}`);
    await waitFor(() => expect(laterRows()).toHaveLength(2));
    await waitFor(() => expect(detail().dataset.kind).toBe('retire'));
    expect(isCurrent(laterRows().find((r) => r.dataset.kind === 'retire'))).toBe(true);
  });
});
