// @vitest-environment jsdom
//
// The "Needs you" page (handoff §7). The claims:
//
//   1. Rows list under one "Blocking work" heading, oldest blocker first inside
//      the groups the server answered in.
//   2. A prod_deploy_local card offers no allow / approve (and no deny) button —
//      only "Confirm locally", the terminal instruction and Focus terminal.
//   3. An approval card allows and denies, and hides allow for a riskClass
//      'prod-deploy' request.
//   4. Copy reply writes `[<session>] Re: <question>\n\n` to the clipboard; a
//      picked suggestion appends the option, and the main button repeats the pick.
//      Your own reply overrides the pick and is sent; with nothing to send, reply
//      is off.
//   5. Dismiss hides the row, survives a remount, and a new blocking episode
//      of the same session re-surfaces.
//   6. A WS permission_resolved frame refetches GET /api/needs-you.
//   7. Every kind is one row (artboard 3b on v4, plan D-9): the kind as a word,
//      the title, the hint and the age; one row is open at a time, and once it is
//      answered the row that moved into its place opens.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/NeedsYou.test.tsx`.
// web/tsconfig.json EXCLUDES *.test.tsx — treat the casts as documentation.

import { act, cleanup, fireEvent, render, screen, waitFor, within } from '../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../api';
import * as triage from '../api/triage';
import type { Epic, NeedsYouItem, PermissionRequest, PhaseStateCode, Recommendation, WSMessage } from '../api/types';
import { activate } from '../i18n';
import { itemKey } from '../lib/needsYou';
import { NeedsYou } from './NeedsYou';

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getNeedsYou: vi.fn(),
  fetchApprovals: vi.fn(async () => []),
  resolveApproval: vi.fn(async () => ({})),
  sendSessionMessage: vi.fn(async () => undefined),
  landPhase: vi.fn(async () => ({})),
  fetchEpics: vi.fn(async () => []),
  fetchRecommendations: vi.fn(async () => ({ recommendations: [] })),
  fetchProjectRecommendations: vi.fn(async () => ({ recommendations: [] })),
  fetchProposals: vi.fn(async () => ({ proposals: [] })),
}));

vi.mock('../api/alerts', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/alerts')>()),
  fetchAlerts: vi.fn(async () => []),
}));

vi.mock('../api/lessons', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/lessons')>()),
  fetchRetirements: vi.fn(async () => []),
}));

vi.mock('../api/reviews', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/reviews')>()),
  fetchUnackedPlanReviews: vi.fn(async () => []),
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

// Capture the page's WS subscriber so a test can push a frame through it.
const ws = vi.hoisted(() => ({ onMessage: null as ((msg: unknown) => void) | null }));
vi.mock('../lib/ws', () => ({
  useLiveUpdates: (onMessage: (msg: unknown) => void) => {
    ws.onMessage = onMessage;
  },
}));

const NOW = Date.now();
const iso = (offsetMin: number): string => new Date(NOW + offsetMin * 60_000).toISOString();

function item(patch: Partial<NeedsYouItem>): NeedsYouItem {
  return {
    kind: 'awaiting_reply',
    sessionId: 1,
    sessionUuid: 'u-1',
    sessionName: 'orders refactor',
    projectSlug: 'shop',
    requestId: null,
    toolName: '',
    preview: '',
    question: 'Keep the old endpoint or remove it?',
    asksQuestion: true,
    blockingSince: iso(-10),
    blockingSeconds: 600,
    termFocusUrl: null,
    suggestion: null,
    ...patch,
  };
}

function pending(id: number, patch: Partial<PermissionRequest> = {}): PermissionRequest {
  return {
    id,
    sessionId: 3,
    toolName: 'Bash',
    requestJson: JSON.stringify({ tool_name: 'Bash', tool_input: { command: 'npm run deploy:prod' } }),
    status: 'pending',
    requestedAt: iso(-30),
    resolvedAt: null,
    resolvedVia: null,
    reason: null,
    expiresAt: iso(2),
    riskClass: '',
    ...patch,
  };
}

const AWAITING = item({ sessionId: 1, sessionName: 'orders refactor', blockingSince: iso(-10) });
const FAILED = item({ kind: 'failed', sessionId: 2, sessionName: 'nightly build', preview: 'exit 1', blockingSince: iso(-60) });
const PROD = item({
  kind: 'prod_deploy_local',
  sessionId: 3,
  sessionName: 'release train',
  requestId: 90,
  toolName: 'Bash',
  preview: 'npm run deploy:prod',
  question: '',
  blockingSince: iso(-30),
  termFocusUrl: 'warp://action/focus_tab?id=7',
});

const PHASE = {
  taskId: 7,
  planExternalId: '2026-10-01-line-items',
  planTitle: 'Line items',
  phaseId: 42,
  seq: 3,
  name: 'Rollout',
};

/** A `phase` item whose state's blocker is code. */
function phaseRow(code: PhaseStateCode, patch: Partial<NeedsYouItem> = {}): NeedsYouItem {
  return item({
    kind: 'phase',
    sessionId: 0,
    sessionUuid: '',
    sessionName: 'Line items · Phase 3: Rollout',
    question: '',
    asksQuestion: false,
    preview: 'English reason from the daemon',
    blockingSince: iso(-60),
    phase: PHASE,
    state: {
      blocker: { code },
      next: { id: 'merge-pr', enabled: true },
      others: [],
      story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
      checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    },
    ...patch,
  });
}

function serve(items: NeedsYouItem[]): void {
  vi.mocked(api.getNeedsYou).mockResolvedValue({ items, generatedAt: new Date(NOW).toISOString() });
}

async function renderPage(url = '/needs-you'): Promise<void> {
  render(
    <MemoryRouter initialEntries={[url]}>
      <NeedsYou />
    </MemoryRouter>,
  );
  // The count: it appears once the queue has loaded (plan 097: «N блокують роботу»).
  await screen.findByText(/\d+ blocking work/);
}

function rows(): HTMLElement[] {
  return screen.queryAllByTestId('needs-you-row');
}

/** Selects the row and returns the detail, which now shows that decision. */
function rowOf(name: string): HTMLElement {
  const found = rows().find((r) => r.dataset.name === name);
  if (found === undefined) throw new Error(`no row for ${name}`);
  // The row's own select button is first; a merge-only phase row also carries
  // a quick-land button as a sibling.
  fireEvent.click(within(found).getAllByRole('button')[0] as HTMLElement);
  return screen.getByTestId('needs-you-detail');
}

let writeText: ReturnType<typeof vi.fn>;

beforeEach(() => {
  window.localStorage.clear();
  vi.clearAllMocks();
  ws.onMessage = null;
  writeText = vi.fn(async () => undefined);
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
  // The Can-wait / Closed-by-the-agent fixtures a couple of tests override.
  vi.mocked(api.fetchRecommendations).mockResolvedValue({ recommendations: [] });
  vi.mocked(triage.fetchTriageVerdicts).mockResolvedValue([]);
});

afterEach(cleanup);

describe('NeedsYou page', () => {
  it('lists every blocking row under one heading, oldest blocker first inside the groups the server ordered', async () => {
    serve([AWAITING, PROD, FAILED]); // deliberately out of order
    await renderPage();
    expect(rows().map((r) => r.dataset.kind)).toEqual(['prod_deploy_local', 'awaiting_reply', 'failed']);
    expect(screen.getByText('Blocking work')).toBeTruthy();
    expect(screen.queryByText('Decide here')).toBeNull();
    expect(screen.queryByText('Open & tick by hand')).toBeNull();
    expect(within(rowOf('nightly build')).getByText('Session failed')).toBeTruthy();
  });

  it('renders every kind as a decision: an eyebrow, a heading and a main action with its key', async () => {
    const phase = { taskId: 7, planExternalId: 'p', planTitle: 'Plan', phaseId: 4, seq: 1, name: 'One' };
    const all = [
      item({ kind: 'approval', sessionName: 'k1', requestId: 1, toolName: 'Bash' }),
      item({ kind: 'question', sessionName: 'k2', requestId: 2, preview: 'Which?' }),
      item({ kind: 'prod_deploy_local', sessionName: 'k3', requestId: 3 }),
      item({ kind: 'awaiting_reply', sessionName: 'k4' }),
      item({ kind: 'failed', sessionName: 'k5' }),
      item({ kind: 'stalled_phase', sessionName: 'k6', phase }),
      item({
        kind: 'worktree_cleanup',
        sessionName: 'k10',
        cleanup: { id: 1, repoRoot: '/r', candidates: [], withoutProof: 0 },
      }),
    ];
    const held = phaseRow('decision-open', { sessionName: 'k9' });
    serve([...all, held]);
    await renderPage();
    expect(new Set(all.map((i) => i.kind)).size).toBe(7);
    expect(rows()).toHaveLength(8);
    for (const r of rows()) {
      const pill = within(r).getByTestId('row-kicker');
      // Red is a phase an open decision holds, and a failed session — nothing else.
      const expectRed = r.dataset.kind === 'phase' || r.dataset.kind === 'failed';
      expect(pill.className.includes('text-red'), r.dataset.kind).toBe(expectRed);
      expect(r.querySelector('[role="img"]'), r.dataset.kind).toBeNull(); // no glyph or badge
    }
    for (const it of all) {
      const card = rowOf(it.sessionName);
      expect(card.dataset.kind, it.kind).toBe(it.kind);
      // A question whose form has not loaded takes the lead look (plan 097
      // phase 5): an h1 and one brand link, no key-hinted button.
      const lead = it.kind === 'question';
      expect(within(card).getByRole('heading', { level: lead ? 1 : 2 }), it.kind).toBeTruthy();
      const buttons = within(card).getAllByRole('button');
      expect(buttons.some((b) => /\be$/.test(b.textContent ?? '')), it.kind).toBe(!lead);
    }
  });

  it('heads the decision with the band: eyebrow, title and command in it, the rest under it', async () => {
    serve([item({ kind: 'approval', sessionName: 'one', requestId: 1, toolName: 'Bash', preview: 'rm -rf build' })]);
    await renderPage();
    const heading = within(screen.getByTestId('needs-you-detail')).getByRole('heading', { level: 2 });
    const band = heading.parentElement?.parentElement as HTMLElement;
    expect(band.className).toContain('border-b');
    expect(band.className).toContain('bg-bg');
    const code = band.querySelector('code') as HTMLElement;
    expect(code.textContent).toBe('rm -rf build');
    expect(code.className).toContain('bg-surface');
    expect(code.className).toContain('[overflow-wrap:anywhere]');
    expect(band.contains(within(screen.getByTestId('needs-you-detail')).getByRole('button', { name: /allow once/ }))).toBe(false);
  });

  it('e only focuses allow; x asks for a reason, then denies', async () => {
    vi.mocked(api.fetchApprovals).mockResolvedValue([pending(11, { sessionId: 4 })]);
    serve([item({ kind: 'approval', sessionId: 4, sessionName: 'lint fix', requestId: 11, toolName: 'Bash' })]);
    await renderPage();
    const allow = await screen.findByRole('button', { name: /^allow once/ });
    await act(async () => {
      fireEvent.keyDown(window, { key: 'e' });
    });
    expect(document.activeElement).toBe(allow);
    expect(api.resolveApproval).not.toHaveBeenCalled();
    await act(async () => {
      fireEvent.keyDown(window, { key: 'x' });
    });
    expect(api.resolveApproval).not.toHaveBeenCalled();
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'not this table' } });
    await act(async () => {
      fireEvent.keyDown(window, { key: 'x' });
    });
    expect(api.resolveApproval).toHaveBeenCalledWith(11, 'deny', 'not this table', undefined);
  });

  it('keeps one row open, and opens the next once the open one is answered', async () => {
    const a = item({ sessionId: 1, sessionName: 'first', blockingSince: iso(-30) });
    const b = item({ sessionId: 2, sessionName: 'second', blockingSince: iso(-20) });
    const c = item({ sessionId: 3, sessionName: 'third', blockingSince: iso(-10) });
    serve([a, b, c]);
    await renderPage();
    const open = (): (string | undefined)[] =>
      rows()
        .filter((r) => within(r).getByRole('button').getAttribute('aria-current') === 'true')
        .map((r) => r.dataset.name);
    expect(open()).toEqual(['first']);
    rowOf('second');
    expect(open()).toEqual(['second']);
    expect(screen.getAllByTestId('needs-you-detail')).toHaveLength(1);
    serve([a, c]);
    fireEvent.click(within(screen.getByTestId('needs-you-detail')).getByRole('button', { name: /^dismiss/ }));
    await waitFor(() => expect(open()).toEqual(['third']));
  });

  it('opens the decision ?item= names, falls back when it is gone, and a click wins', async () => {
    const first = item({ kind: 'awaiting_reply', sessionName: 'older', sessionId: 1, blockingSince: iso(-60) });
    const second = item({ kind: 'awaiting_reply', sessionName: 'newer', sessionId: 2, blockingSince: iso(-5) });
    serve([first, second]);
    await renderPage(`/needs-you?item=${encodeURIComponent(itemKey(second))}`);
    const detail = (): string | null => screen.getByTestId('needs-you-detail').textContent;
    await waitFor(() => expect(detail()).toContain('newer'));
    fireEvent.click(screen.getByRole('button', { name: /older/ }));
    await waitFor(() => expect(detail()).toContain('older'));
    cleanup();
    await renderPage('/needs-you?item=gone%3A1');
    await waitFor(() => expect(detail()).toContain('older'));
  });

  it('asks one question as a radio list, and the main button repeats the pick', async () => {
    const ask = {
      tool_name: 'AskUserQuestion',
      tool_input: {
        questions: [
          {
            question: 'Which layout?',
            header: 'Layout',
            options: [
              { label: 'split', description: 'two panes' },
              { label: 'stack', description: 'one column' },
            ],
            multiSelect: false,
          },
        ],
      },
    };
    vi.mocked(api.fetchApprovals).mockResolvedValue([
      pending(12, { toolName: 'AskUserQuestion', requestJson: JSON.stringify(ask) }),
    ]);
    serve([item({ kind: 'question', sessionName: 'layout', requestId: 12, toolName: 'AskUserQuestion' })]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    await within(card).findByRole('radiogroup');
    fireEvent.click(within(card).getByRole('radio', { name: /stack/ }));
    fireEvent.click(within(card).getByRole('button', { name: /^reply: stack/ }));
    await waitFor(() =>
      expect(api.resolveApproval).toHaveBeenCalledWith(12, 'answer', undefined, { 'Which layout?': 'stack' }),
    );
  });

  it('offers no allow / approve / deny on a prod_deploy_local row', async () => {
    serve([PROD]);
    await renderPage();
    const row = rowOf('release train');
    expect(within(row).getByText('Confirm in terminal')).toBeTruthy();
    expect(within(row).getByText("Production deploy — confirm in the session's terminal")).toBeTruthy();
    expect(within(row).queryByRole('button', { name: /allow|approve/i })).toBeNull();
    expect(within(row).queryByRole('button', { name: /deny/i })).toBeNull();
    expect(within(row).getByRole('button', { name: /focus terminal/i })).toBeTruthy();
  });

  it('allows an approval, and hides allow for a prod-deploy request', async () => {
    const ordinary = item({ kind: 'approval', sessionId: 4, sessionName: 'lint fix', requestId: 11, toolName: 'Bash' });
    const deploy = item({ kind: 'approval', sessionId: 5, sessionName: 'ship it', requestId: 12, toolName: 'Bash' });
    vi.mocked(api.fetchApprovals).mockResolvedValue([
      pending(11, { sessionId: 4 }),
      pending(12, { sessionId: 5, riskClass: 'prod-deploy' }),
    ]);
    serve([ordinary, deploy]);
    await renderPage();

    const ok = rowOf('lint fix');
    fireEvent.click(await within(ok).findByRole('button', { name: /^allow once/ }));
    await waitFor(() => expect(api.resolveApproval).toHaveBeenCalledWith(11, 'approve', undefined, undefined));

    const prod = rowOf('ship it');
    await within(prod).findByText("Production deploy — confirm in the session's terminal");
    expect(within(prod).queryByRole('button', { name: /allow|approve/i })).toBeNull();
    expect(within(prod).getByRole('button', { name: /deny/i })).toBeTruthy();
  });

  it('shows the channel badge on approval rows, and nothing without a channel', async () => {
    serve([
      item({ kind: 'approval', sessionId: 4, sessionName: 'via the mod', requestId: 21, toolName: 'Bash' }),
      item({ kind: 'approval', sessionId: 5, sessionName: 'via the shim', requestId: 22, toolName: 'Bash' }),
      item({ kind: 'approval', sessionId: 6, sessionName: 'old daemon', requestId: 23, toolName: 'Bash' }),
    ]);
    vi.mocked(api.fetchApprovals).mockResolvedValue([
      pending(21, { sessionId: 4, channel: 'mod' }),
      pending(22, { sessionId: 5, channel: 'shim' }),
      pending(23, { sessionId: 6 }),
    ]);
    await renderPage();

    const mod = await within(rowOf('via the mod')).findByTestId('channel-badge');
    expect(mod.textContent).toBe('via mod');
    expect(within(rowOf('via the shim')).getByTestId('channel-badge').textContent).toBe('via shim');
    expect(within(rowOf('old daemon')).queryByTestId('channel-badge')).toBeNull();
  });

  it('shows the item channel on the fallback row while the permission row is unloaded', async () => {
    vi.mocked(api.fetchApprovals).mockResolvedValue([]);
    serve([item({ kind: 'approval', sessionId: 4, sessionName: 'fallback', requestId: 31, channel: 'mod' })]);
    await renderPage();
    expect(within(rowOf('fallback')).getByTestId('channel-badge').textContent).toBe('via mod');
  });

  it('copies the reply prefix, and a suggestion option appended to it', async () => {
    const suggested = item({
      sessionId: 6,
      sessionName: 'api cleanup',
      suggestion: { question: 'Keep the old endpoint?', options: ['keep', 'remove'], recommended: 'remove' },
    });
    serve([AWAITING, suggested]);
    await renderPage();

    fireEvent.click(within(rowOf('orders refactor')).getByRole('button', { name: /^copy reply/ }));
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith('[orders refactor] Re: Keep the old endpoint or remove it?\n\n'),
    );
    expect(await screen.findByText(/Copied/)).toBeTruthy();

    const card = rowOf('api cleanup');
    expect((within(card).getByRole('radio', { name: /remove/ }) as HTMLInputElement).checked).toBe(true);
    fireEvent.click(within(card).getByRole('radio', { name: /keep/ }));
    fireEvent.click(within(card).getByRole('button', { name: /^copy reply/ }));
    await waitFor(() => expect(writeText).toHaveBeenLastCalledWith('[api cleanup] Re: Keep the old endpoint?\n\nkeep'));
    fireEvent.click(within(card).getByRole('button', { name: /^reply: keep/ }));
    await waitFor(() => expect(api.sendSessionMessage).toHaveBeenCalledWith(6, 'keep'));
  });

  it('sends your own reply, which overrides a picked suggestion', async () => {
    serve([
      AWAITING,
      item({
        sessionId: 6,
        sessionName: 'api cleanup',
        suggestion: { question: 'Keep the old endpoint?', options: ['keep', 'remove'], recommended: 'remove' },
      }),
    ]);
    await renderPage();

    // No suggestion: reply waits for words, copy stays available.
    const plain = rowOf('orders refactor');
    const send = within(plain).getByRole('button', { name: /^reply/ }) as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    fireEvent.change(within(plain).getByRole('textbox', { name: 'your reply to the session' }), {
      target: { value: 'remove it' },
    });
    fireEvent.click(within(plain).getByRole('button', { name: /^reply: remove it/ }));
    await waitFor(() => expect(api.sendSessionMessage).toHaveBeenCalledWith(1, 'remove it'));

    const card = rowOf('api cleanup');
    fireEvent.change(within(card).getByRole('textbox', { name: 'own reply — overrides the selection' }), {
      target: { value: 'neither, deprecate it' },
    });
    expect((within(card).getByRole('radio', { name: /remove/ }) as HTMLInputElement).checked).toBe(false);
    fireEvent.click(within(card).getByRole('button', { name: /^reply: neither, deprecate it/ }));
    await waitFor(() => expect(api.sendSessionMessage).toHaveBeenCalledWith(6, 'neither, deprecate it'));
  });

  it('dismisses a row across a remount, and re-surfaces a new blocking episode', async () => {
    serve([AWAITING, FAILED]);
    await renderPage();
    fireEvent.click(within(rowOf('orders refactor')).getByRole('button', { name: /^dismiss/ }));
    expect(rows().map((r) => r.dataset.kind)).toEqual(['failed']);

    cleanup();
    await renderPage();
    expect(rows().map((r) => r.dataset.kind)).toEqual(['failed']);

    cleanup();
    serve([{ ...AWAITING, blockingSince: iso(-1) }, FAILED]);
    await renderPage();
    expect(rows().map((r) => r.dataset.kind)).toEqual(['awaiting_reply', 'failed']);
  });

  it('refetches on a WS permission_resolved frame', async () => {
    serve([AWAITING]);
    await renderPage();
    expect(api.getNeedsYou).toHaveBeenCalledTimes(1);

    serve([AWAITING, FAILED]);
    act(() => {
      ws.onMessage?.({ type: 'permission_resolved', payload: pending(90) } satisfies WSMessage);
    });
    await waitFor(() => expect(api.getNeedsYou).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(rows()).toHaveLength(2));
  });

  it('selects a phase row into the pane like any other row: the reason, the plan, the age, and no link out', async () => {
    serve([AWAITING, phaseRow('pr-open'), phaseRow('decision-open', { sessionName: 'other', phase: { ...PHASE, phaseId: 43, seq: 4, name: 'Phase 4 — Sync' } })]);
    await renderPage();
    expect(rows().map((r) => r.dataset.kind)).toEqual(['awaiting_reply', 'phase', 'phase']);
    const row = rows().find((r) => r.dataset.name === 'Line items · Phase 3: Rollout') as HTMLElement;
    expect(within(row).queryAllByRole('link')).toHaveLength(0);
    const button = within(row).getByRole('button');
    expect(within(button).getByText('merge')).toBeTruthy();
    expect(within(button).getByText('The PR is open — merge it')).toBeTruthy();
    expect(within(button).getByText('Line items › phase 3')).toBeTruthy();
    expect(within(button).getByText('1h')).toBeTruthy();
    // The open card is the phase's: a merge is done on the code host, the phase is
    // a quiet link for context.
    const card = rowOf('Line items · Phase 3: Rollout');
    expect(card.dataset.kind).toBe('phase');
    expect(within(card).getByRole('heading', { level: 1 }).textContent).toBe('A Change request is open');
    expect(within(card).getByRole('button', { name: /^Merge the Change request ↗/ })).toBeTruthy();
    fireEvent.click(within(card).getByRole('button', { name: 'open phase →' }));
    expect(nav.to).toHaveBeenCalledWith('/p/shop/plans/2026-10-01-line-items/phase/3');
    const other = rows().find((r) => r.dataset.name === 'other') as HTMLElement;
    expect(within(other).getByText('decision')).toBeTruthy();
    expect(within(other).getByText('A decision waits for your answer')).toBeTruthy();
    expect(within(other).getByText('Line items › phase 4')).toBeTruthy();
  });

  it('sends a hand check to the phase Criteria tab when only phase rows are left', async () => {
    const manual = phaseRow('manual-open');
    serve([{ ...manual, state: { ...(manual.state as NonNullable<NeedsYouItem['state']>), next: { id: 'manual-tick', enabled: true } } }]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect(card.dataset.kind).toBe('phase');
    expect(screen.queryByText(/open one on the left/)).toBeNull();
    fireEvent.click(within(card).getByRole('button', { name: /^Go to criteria/ }));
    expect(nav.to).toHaveBeenCalledWith('/p/shop/plans/2026-10-01-line-items/phase/3/criteria');
  });

  it('opens the phase from a stalled_phase card and offers no restart (plan phase 5: runs tab dropped)', async () => {
    const stalled = item({
      kind: 'stalled_phase',
      sessionId: 0,
      sessionUuid: 'exec-1',
      sessionName: 'Line items · Phase 4: Sync',
      question: '',
      asksQuestion: false,
      preview: 'executor — no new turn for 25 min',
      blockingSince: iso(-25),
      phase: {
        taskId: 7,
        planExternalId: '2026-10-01-line-items',
        planTitle: 'Line items',
        phaseId: 44,
        seq: 4,
        name: 'Sync',
        manualOpen: 0,
      },
      stall: { stage: 'executor', reason: 'no-turns', sinceMinutes: 25 },
    });
    serve([AWAITING, stalled]);
    await renderPage();
    expect(rows().map((r) => r.dataset.kind)).toEqual(['awaiting_reply', 'stalled_phase']);
    const row = rowOf('Line items · Phase 4: Sync');
    expect(within(row).getByText('Phase stalled')).toBeTruthy();
    expect(within(row).getByText('executor — no new turn for 25 min')).toBeTruthy();
    const want = '/p/shop/plans/2026-10-01-line-items/phase/4';
    fireEvent.click(within(row).getByRole('button', { name: /^open phase/ }));
    expect(nav.to).toHaveBeenCalledWith(want);
    expect(within(row).getAllByRole('button')).toHaveLength(1);
  });

  it('adds «open phase» to an approval a stalled phase waits on, and keeps the decision there', async () => {
    const held = item({
      kind: 'approval',
      sessionId: 4,
      sessionName: 'verifier of sync',
      requestId: 101,
      toolName: 'Bash',
      phase: {
        taskId: 7,
        planExternalId: '2026-10-01-line-items',
        planTitle: 'Line items',
        phaseId: 44,
        seq: 4,
        name: 'Sync',
        manualOpen: 0,
      },
      stall: { stage: 'verifier', reason: 'permission-pending', sinceMinutes: 25 },
    });
    const plain = item({ kind: 'approval', sessionId: 5, sessionName: 'lint fix', requestId: 102, toolName: 'Bash' });
    vi.mocked(api.fetchApprovals).mockResolvedValue([pending(101, { sessionId: 4 }), pending(102, { sessionId: 5 })]);
    serve([held, plain]);
    await renderPage();

    const row = rowOf('verifier of sync');
    expect(await within(row).findByRole('button', { name: /^allow once/ })).toBeTruthy();
    const open = within(row).getByRole('link', { name: 'open phase →' });
    expect(open.getAttribute('href')).toBe('/p/shop/plans/2026-10-01-line-items/phase/4');
    expect(within(row).getByText('stalls Line items · Phase 4: Sync')).toBeTruthy();
    // The card still opens the session that asked, not the phase.
    fireEvent.click(within(row).getByRole('button', { name: 'open session →' }));
    expect(nav.to.mock.calls.at(-1)?.[0]).not.toContain('/plans/');
    expect(within(rowOf('lint fix')).queryByTestId('needs-you-stalled-on')).toBeNull();
  });

  const CLEANUP = item({
    kind: 'worktree_cleanup',
    sessionId: 0,
    sessionUuid: '',
    sessionName: 'shop',
    question: '',
    asksQuestion: false,
    preview: '2 finished worktrees with their content in main · 3 without proof',
    blockingSince: iso(-120),
    cleanup: {
      id: 11,
      repoRoot: '/work/shop',
      withoutProof: 3,
      candidates: [
        {
          id: 11,
          path: '/wt/shop/phase-41',
          branch: 'swarm/phase-41',
          owner: 'Line items · Phase 2: Totals',
          phaseId: 41,
          taskId: 7,
          planExternalId: '2026-10-01-line-items',
          phaseSeq: 2,
          proofKind: 'landing',
          proofDetail: 'phase landing merged',
        },
        {
          id: 12,
          path: '/wt/shop/T-abc',
          branch: 'swarm/T-abc',
          owner: 'T-abc: Fix the thing',
          phaseId: null,
          taskId: 9,
          proofKind: 'content-diff',
          proofDetail: 'merging into origin/main changes nothing',
        },
      ],
    },
  });

  it('renders a worktree_cleanup card: candidates with their proof, and the without-proof count', async () => {
    serve([CLEANUP]);
    await renderPage();
    const row = rowOf('shop');
    expect(row.dataset.kind).toBe('worktree_cleanup');
    expect(within(row).getByText('Worktree cleanup')).toBeTruthy();
    fireEvent.click(within(row).getByRole('button', { name: 'janitor journal →' }));
    expect(nav.to).toHaveBeenCalledWith('/settings');

    const cands = within(row).getAllByTestId('cleanup-candidate');
    expect(cands).toHaveLength(2);
    expect(within(cands[0]).getByText('/wt/shop/phase-41')).toBeTruthy();
    expect(within(cands[0]).getByText('swarm/phase-41')).toBeTruthy();
    expect(within(cands[0]).getByText('PR merged')).toBeTruthy();
    expect(
      within(cands[0]).getByRole('link', { name: 'Line items · Phase 2: Totals' }).getAttribute('href'),
    ).toBe('/p/shop/plans/2026-10-01-line-items/phase/2');
    expect(within(cands[1]).getByText('content in main')).toBeTruthy();
    expect(within(cands[1]).getByText('T-abc: Fix the thing')).toBeTruthy();
    expect(within(cands[1]).queryByRole('link')).toBeNull();
    expect(within(row).getByText('without proof: 3')).toBeTruthy();
  });

  it('removes only the selected worktrees, after the click, then refetches', async () => {
    serve([CLEANUP]);
    const apply = vi.spyOn(api, 'applyWorktreeCleanup').mockResolvedValue({
      id: 11,
      repoRoot: '/work/shop',
      paths: [{ path: '/wt/shop/T-abc', outcome: 'removed', salvageBranch: 'salvage/swarm-T-abc-20261022T033000Z' }],
    });
    await renderPage();
    const row = rowOf('shop');
    const remove = within(row).getByRole('button', { name: /^Remove selected/ });
    expect((remove as HTMLButtonElement).disabled).toBe(true);
    expect(apply).not.toHaveBeenCalled();

    fireEvent.click(within(row).getByRole('checkbox', { name: 'Select /wt/shop/T-abc' }));
    expect(within(row).getByText('1 selected')).toBeTruthy();
    expect((remove as HTMLButtonElement).disabled).toBe(false);
    expect(apply).not.toHaveBeenCalled(); // ticking is not removing

    fireEvent.click(remove);
    await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
    expect(apply).toHaveBeenCalledWith(11, ['/wt/shop/T-abc']);
    const outcome = await within(row).findByTestId('cleanup-outcome');
    expect(outcome.dataset.outcome).toBe('removed');
    expect(outcome.textContent).toContain('salvage/swarm-T-abc-20261022T033000Z');
    await waitFor(() => expect(api.getNeedsYou).toHaveBeenCalledTimes(2));
  });

  it('select-all ticks every listed candidate, never the ones without proof', async () => {
    serve([CLEANUP]);
    const apply = vi.spyOn(api, 'applyWorktreeCleanup').mockResolvedValue({ id: 11, repoRoot: '/work/shop', paths: [] });
    await renderPage();
    const row = rowOf('shop');
    fireEvent.click(within(row).getByRole('checkbox', { name: 'Select all worktrees' }));
    expect(within(row).getByText('2 selected')).toBeTruthy();
    fireEvent.click(within(row).getByRole('button', { name: /^Remove selected/ }));
    await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
    expect(apply.mock.calls[0][1]).toEqual(['/wt/shop/phase-41', '/wt/shop/T-abc']);
  });

  it('ignores frames that cannot change the queue', async () => {
    serve([AWAITING]);
    await renderPage();
    act(() => {
      ws.onMessage?.({ type: 'task_deleted', payload: { taskId: 1, projectId: 1 } } satisfies WSMessage);
    });
    await new Promise((r) => setTimeout(r, 500));
    expect(api.getNeedsYou).toHaveBeenCalledTimes(1);
  });

  function recommendation(patch: Partial<Recommendation>): Recommendation {
    return {
      id: 1,
      rule: 'T1',
      target_kind: 'tool',
      target: 'Bash',
      title: 'Bash: exit 1',
      detail: '',
      evidence: { count: 1 },
      baseline: null,
      status: 'proposed',
      created_at: iso(-60),
      updated_at: iso(-60),
      ...patch,
    } as Recommendation;
  }

  it('the question card leads with the question and uses the option cards (plan 097 phase 5)', async () => {
    const ask = {
      tool_name: 'AskUserQuestion',
      tool_input: {
        questions: [
          {
            question: 'Which layout?',
            header: 'Layout',
            options: [
              { label: 'split', description: 'two panes' },
              { label: 'stack', description: 'one column' },
            ],
            multiSelect: false,
          },
        ],
      },
    };
    vi.mocked(api.fetchApprovals).mockResolvedValue([
      pending(12, { toolName: 'AskUserQuestion', requestJson: JSON.stringify(ask) }),
    ]);
    serve([item({ kind: 'question', sessionName: 'layout', requestId: 12, toolName: 'AskUserQuestion' })]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    const group = await within(card).findByRole('radiogroup');
    expect(within(card).getByTestId('lead-pill').textContent).toBe('question');
    expect(within(card).getByRole('heading', { level: 1 }).textContent).toBe('Which layout?');
    // The option cards of the phase decision: 10px radius, label over consequence.
    const cards = group.querySelectorAll('label');
    expect(cards).toHaveLength(2);
    for (const c of cards) expect(c.className).toContain('rounded-[10px]');
    expect(within(group).getByText('one column')).toBeTruthy();
    await act(async () => {
      fireEvent.keyDown(window, { key: '2' });
    });
    fireEvent.click(within(card).getByRole('button', { name: /^reply: stack/ }));
    await waitFor(() =>
      expect(api.resolveApproval).toHaveBeenCalledWith(12, 'answer', undefined, { 'Which layout?': 'stack' }),
    );
  });

  it('a question whose form is not loaded leads with it and offers one link into the session', async () => {
    serve([
      item({
        kind: 'question',
        sessionName: 'autopilot',
        requestId: null,
        preview: 'The agent committed its two files and waits',
        question: 'Commit 37aec7b3 holds only its changes.',
      }),
    ]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect(within(card).getByTestId('lead-pill').textContent).toBe('question');
    expect(within(card).getByText('session «autopilot»', { exact: false })).toBeTruthy();
    expect(within(card).getByRole('heading', { level: 1 }).textContent).toBe('The agent committed its two files and waits');
    expect(within(card).getByText('Commit 37aec7b3 holds only its changes.')).toBeTruthy();
    const buttons = within(card).getAllByRole('button');
    expect(buttons).toHaveLength(1);
    expect(buttons[0]?.textContent).toBe('open the session and answer →');
    fireEvent.click(buttons[0] as HTMLElement);
    expect(nav.to).toHaveBeenCalled();
  });

  it('the list column in Ukrainian: kind pills, the counts line, the key footer and the fold rows (plan 097 phase 5)', async () => {
    vi.mocked(api.fetchRecommendations).mockResolvedValue({
      recommendations: [recommendation({ id: 1, title: 'Error 0', evidence: { count: 3 } })],
    });
    vi.mocked(triage.fetchTriageVerdicts).mockImplementation(async (states) =>
      states.includes('applied')
        ? [
            {
              id: 90,
              runId: 1,
              kind: 'advisor',
              class: '',
              ref: '1',
              itemKey: '',
              title: 'Closed one',
              value: 'dismiss',
              reason: '',
              payload: null,
              prior: null,
              state: 'applied',
              createdAt: iso(-60),
              decidedAt: null,
              projectId: null,
            },
          ]
        : [],
    );
    const held = phaseRow('decision-open', { sessionName: 'held' });
    const ready = phaseRow('not-pushed', {
      sessionName: 'ready',
      state: { ...(held.state as NonNullable<NeedsYouItem['state']>), blocker: { code: 'not-pushed' }, next: { id: 'push-pr', enabled: true } },
    });
    const ask = item({ kind: 'question', sessionName: 'ask', sessionId: 5, preview: 'Which?' });
    const failed = item({ kind: 'failed', sessionName: 'broke', sessionId: 6 });
    serve([held, ready, ask, failed]);
    await act(() => activate('uk'));
    try {
      render(
        <MemoryRouter initialEntries={['/needs-you']}>
          <NeedsYou />
        </MemoryRouter>,
      );
      await screen.findByText('4 блокують роботу · 1 можуть зачекати');
      const pill = (name: string): HTMLElement =>
        within(rows().find((r) => r.dataset.name === name) as HTMLElement).getByTestId('row-kicker');
      expect(pill('held').textContent).toBe('рішення');
      expect(pill('held').className).toContain('border-red');
      expect(pill('ready').textContent).toBe('злиття');
      expect(pill('ready').className).toContain('border-blue');
      expect(pill('ask').textContent).toBe('питання');
      expect(pill('ask').className).toContain('border-brand');
      expect(pill('broke').textContent).toBe('збій');
      expect(pill('broke').className).toContain('border-red');
      expect(screen.getByText('j/k вибір · 1–3 варіант · ⏎ відповісти')).toBeTruthy();
      const later = screen.getByRole('button', { name: /Можуть зачекати/ });
      expect(within(later).getByText('Можуть зачекати')).toBeTruthy();
      expect(within(later).getByText('1')).toBeTruthy();
      expect(within(later).getByText('нічого не блокують')).toBeTruthy();
      const handled = await screen.findByRole('button', { name: /Закрито агентом/ });
      expect(within(handled).getByText('Закрито агентом')).toBeTruthy();
      expect(within(handled).getByText('можна скасувати')).toBeTruthy();
    } finally {
      await act(() => activate('en'));
    }
  });

  it('keeps Can wait and Closed by the agent collapsed until opened, merging repeating findings', async () => {
    const counts = [71, 52, 38, 24, 17, 12];
    vi.mocked(api.fetchRecommendations).mockResolvedValue({
      recommendations: counts.map((n, i) => recommendation({ id: i + 1, title: `Error ${String(i)}`, evidence: { count: n } })),
    });
    vi.mocked(triage.fetchTriageVerdicts).mockImplementation(async (states) =>
      states.includes('applied')
        ? [
            {
              id: 90,
              runId: 1,
              kind: 'advisor',
              class: '',
              ref: '1',
              itemKey: '',
              title: 'Closed one',
              value: 'dismiss',
              reason: '',
              payload: null,
              prior: null,
              state: 'applied',
              createdAt: iso(-60),
              decidedAt: null,
              projectId: null,
            },
          ]
        : [],
    );
    serve([AWAITING]);
    await renderPage();

    const laterToggle = await screen.findByRole('button', { name: /Can wait/ });
    const handledToggle = screen.getByRole('button', { name: /Closed by the agent/ });
    expect(laterToggle.getAttribute('aria-expanded')).toBe('false');
    expect(handledToggle.getAttribute('aria-expanded')).toBe('false');
    expect(screen.queryByTestId('needs-you-later-row')).toBeNull();
    expect(screen.queryByTestId('needs-you-handled-row')).toBeNull();

    fireEvent.click(laterToggle);
    fireEvent.click(handledToggle);
    expect(laterToggle.getAttribute('aria-expanded')).toBe('true');
    expect(handledToggle.getAttribute('aria-expanded')).toBe('true');
    const merged = await screen.findByTestId('needs-you-later-row');
    expect(merged.textContent).toContain('214');
    expect(screen.getAllByTestId('needs-you-later-row')).toHaveLength(1); // 6 findings, one row
    expect(screen.getAllByTestId('needs-you-handled-row')).toHaveLength(1);
  });

  it('a merge-only phase row carries the branch-and-PR button inline, which runs the card\u2019s own action', async () => {
    const pushable = phaseRow('not-pushed', {
      sessionName: 'ready to push',
      state: {
        blocker: { code: 'not-pushed', params: { branch: 'swarm/phase-9' } },
        next: { id: 'push-pr', enabled: true },
        others: [],
        story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
        checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
      },
    });
    serve([pushable]);
    await renderPage();
    const row = rows().find((r) => r.dataset.name === 'ready to push') as HTMLElement;
    const buttons = within(row).getAllByRole('button');
    expect(buttons).toHaveLength(2);
    fireEvent.click(buttons[1] as HTMLElement);
    await waitFor(() => expect(api.landPhase).toHaveBeenCalledWith(7, 42, { action: 'pr' }));
  });

  it('a merge-only row\u2019s button is disabled exactly as the card\u2019s is (R1-1)', async () => {
    const blocked = phaseRow('not-pushed', {
      sessionName: 'ready to push, blocked',
      state: {
        blocker: { code: 'not-pushed', params: { branch: 'swarm/phase-9' } },
        next: { id: 'push-pr', enabled: false },
        others: [],
        story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
        checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
      },
    });
    serve([blocked]);
    await renderPage();
    const row = rows().find((r) => r.dataset.name === 'ready to push, blocked') as HTMLElement;
    const rowButton = within(row).getAllByRole('button')[1] as HTMLButtonElement;
    expect(rowButton.disabled).toBe(true);
  });

  it('a land error on a merge-only row shows the same conflict sentence the card shows (R1-1)', async () => {
    const pushable = phaseRow('not-pushed', {
      sessionName: 'ready to push',
      state: {
        blocker: { code: 'not-pushed', params: { branch: 'swarm/phase-9' } },
        next: { id: 'push-pr', enabled: true },
        others: [],
        story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
        checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
      },
    });
    vi.mocked(api.landPhase).mockRejectedValueOnce(
      new api.LandError(409, { error: 'phase is running', code: 'phase-running' }, 'land failed'),
    );
    serve([pushable]);
    await renderPage();
    const row = rows().find((r) => r.dataset.name === 'ready to push') as HTMLElement;
    const rowButton = within(row).getAllByRole('button')[1] as HTMLButtonElement;
    fireEvent.click(rowButton);
    const alert = await screen.findByTestId('needs-you-action-error');
    expect(alert.textContent).toContain('The phase is still running — land it once the run has finished.');
  });
});

// A phase an agent-declared stop holds (the live D-57 shape): answered right in
// the card, never by a round trip through the phase page and back.
describe('NeedsYou page — a phase answered here', () => {
  const D57 = phaseRow('decision-open', {
    sessionName: 'stopped phase',
    blockingSince: iso(-90),
    state: {
      blocker: {
        code: 'decision-open',
        params: {
          decisionId: 'D-57',
          question: 'SC-52 and the 22-book db:seed need the operator',
          source: 'stop',
          trigger: 'criterion-impossible',
        },
      },
      next: {
        id: 'answer-decision',
        enabled: true,
        options: [
          { id: 'wait-for-operator-files', label: 'Operator runs the steps', consequence: 'keeps-branch' },
          { id: 'land-runbook-only', label: 'Land this branch now', consequence: 'keeps-branch' },
        ],
      },
      others: [],
      story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
      checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    },
  });

  const NOT_PUSHED = phaseRow('not-pushed', {
    sessionName: 'unpushed phase',
    state: {
      ...(D57.state as NonNullable<NeedsYouItem['state']>),
      blocker: { code: 'not-pushed', params: { branch: 'swarm/phase-81407', landOpen: 1 } },
      next: { id: 'push-pr', enabled: true },
    },
  });

  function answerButton(card: HTMLElement): HTMLButtonElement {
    return within(card).getByRole('button', { name: /^Answer/ }) as HTMLButtonElement;
  }

  it('lists the decision under Blocking work and opens it on ?item=, with its question, facts and options', async () => {
    serve([AWAITING, D57]);
    await renderPage(`/needs-you?item=${encodeURIComponent(itemKey(D57))}`);
    expect(screen.getByText('Blocking work')).toBeTruthy();
    expect(screen.queryByText('Decide here')).toBeNull();
    expect(screen.queryByText('Open & tick by hand')).toBeNull();
    expect(rows().map((r) => r.dataset.name)).toEqual(['stopped phase', 'orders refactor']);
    const card = screen.getByTestId('needs-you-detail');
    await waitFor(() => expect(card.dataset.kind).toBe('phase'));
    expect(within(card).getByRole('heading', { level: 1 }).textContent).toBe('SC-52 and the 22-book db:seed need the operator');
    expect(within(card).getByText('decision', { exact: false })).toBeTruthy();
    expect(within(card).getByText('D-57', { exact: false })).toBeTruthy();
    const group = within(card).getByRole('radiogroup');
    expect(within(group).getAllByRole('radio')).toHaveLength(3); // the two options and an answer of your own
    expect(within(group).getAllByText('keeps the run branch')).toHaveLength(2);
    expect(within(group).getByText('My own answer')).toBeTruthy();
    // Nothing is picked: nothing goes out yet.
    expect(answerButton(card).disabled).toBe(true);
    // The phase is there for context, as a quiet link, not the only way on.
    fireEvent.click(within(card).getByRole('button', { name: 'open phase →' }));
    expect(nav.to).toHaveBeenCalledWith('/p/shop/plans/2026-10-01-line-items/phase/3');
  });

  it('answers the picked option, then the item leaves the queue', async () => {
    guard.answerPhaseDecision.mockResolvedValue(undefined);
    serve([AWAITING, D57]);
    await renderPage();
    const card = rowOf('stopped phase');
    fireEvent.click(within(card).getByRole('radio', { name: /^Land this branch now/ }));
    expect(answerButton(card).textContent).toContain('Answer: Land this branch now');
    serve([AWAITING]);
    fireEvent.click(answerButton(card));
    await waitFor(() => expect(guard.answerPhaseDecision).toHaveBeenCalledTimes(1));
    expect(guard.answerPhaseDecision).toHaveBeenCalledWith(7, 42, 'D-57', 'land-runbook-only', '');
    await waitFor(() => expect(rows().map((r) => r.dataset.kind)).toEqual(['awaiting_reply']));
  });

  it('shows the recommended option with a badge, preselected', async () => {
    serve([
      {
        ...D57,
        state: {
          ...(D57.state as NonNullable<NeedsYouItem['state']>),
          next: {
            id: 'answer-decision',
            enabled: true,
            options: [
              { id: 'wait-for-operator-files', label: 'Operator runs the steps', consequence: 'keeps-branch' },
              { id: 'land-runbook-only', label: 'Land this branch now', consequence: 'keeps-branch', recommended: true },
            ],
          },
        },
      },
    ]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    const picked = within(card).getByRole('radio', { name: /^Land this branch now/ }) as HTMLInputElement;
    expect(picked.checked).toBe(true);
    expect(within(card).getByText('recommended')).toBeTruthy();
    expect(answerButton(card).disabled).toBe(false);
  });

  it('shows the pipeline box and the unblock sentence once the epic is fetched', async () => {
    vi.mocked(api.fetchEpics).mockResolvedValue([
      {
        taskId: 7,
        externalId: '2026-10-01-line-items',
        projectId: 1,
        projectSlug: 'shop',
        title: 'Line items',
        status: 'active',
        startedAt: null,
        planDir: 'specs/001-plan',
        hasSummary: false,
        hasSpec: false,
        spec: null,
        phases: [
          {
            id: 42,
            seq: 3,
            name: 'Rollout',
            docPath: '',
            docRelPath: '',
            dependsOn: [],
            checkboxesDone: 0,
            checkboxesTotal: 1,
            landOpen: 0,
            runBranch: '',
            manualOpen: 0,
            docStatus: null,
            docUpdatedAt: null,
            completionReport: null,
            activatedAt: null,
            boardTaskExternalId: null,
            boardTaskId: null,
            boardColumn: null,
            runState: 'running',
            runSessionUuid: null,
            runModel: null,
            runModels: [],
            runModelFellBack: false,
            docModel: null,
            runStartedAt: null,
            runError: null,
          },
          { id: 55, seq: 5, name: 'Next', docPath: '', docRelPath: '', dependsOn: [42], checkboxesDone: 0, checkboxesTotal: 1, landOpen: 0, runBranch: '', manualOpen: 0, docStatus: null, docUpdatedAt: null, completionReport: null, activatedAt: null, boardTaskExternalId: null },
        ],
        rollup: {},
        planRun: null,
        cardExternalId: null,
        linkedSessions: [],
      } as unknown as Epic,
    ]);
    serve([D57]);
    await renderPage();
    const card = await screen.findByTestId('needs-you-detail');
    expect(await within(card).findByLabelText('phase pipeline')).toBeTruthy();
    expect(within(card).getByText(/unblocks phase 3/)).toBeTruthy();
    expect(within(card).getByText(/phase 5 can start/)).toBeTruthy();
  });

  it('an answer of your own goes out as option "other", and only with its text', async () => {
    guard.answerPhaseDecision.mockResolvedValue(undefined);
    serve([D57]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    fireEvent.click(within(card).getByRole('radio', { name: /^My own answer/ }));
    expect(answerButton(card).disabled).toBe(true);
    const field = within(card).getByRole('textbox');
    expect(field.getAttribute('placeholder')).toContain('required');
    expect(field.getAttribute('maxlength')).toBe('2000');
    fireEvent.change(field, { target: { value: 'Seed 3 books only, skip SC-52' } });
    expect(answerButton(card).disabled).toBe(false);
    fireEvent.click(answerButton(card));
    await waitFor(() => expect(guard.answerPhaseDecision).toHaveBeenCalledTimes(1));
    expect(guard.answerPhaseDecision).toHaveBeenCalledWith(7, 42, 'D-57', 'other', 'Seed 3 books only, skip SC-52');
  });

  it('a decision that is not a stop offers no answer of your own', async () => {
    const base = D57.state as NonNullable<NeedsYouItem['state']>;
    serve([
      {
        ...D57,
        state: {
          ...base,
          blocker: { code: 'decision-open', params: { decisionId: 'D-58', source: 'guard', question: 'Allow the edit?' } },
          next: { id: 'answer-decision', enabled: true, options: [{ id: 'allow-add-to-scope' }, { id: 'reject' }] },
        },
      },
    ]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect(within(card).getAllByRole('radio')).toHaveLength(2);
    expect(within(card).queryByText('My own answer')).toBeNull();
    expect(within(card).getByRole('radio', { name: /^Allow · add to scope/ })).toBeTruthy();
  });

  it('shows the server refusal and keeps the card', async () => {
    guard.answerPhaseDecision.mockRejectedValue(new Error('phase 42 executor is still running'));
    serve([D57]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    fireEvent.click(within(card).getByRole('radio', { name: /^Operator runs the steps/ }));
    fireEvent.click(answerButton(card));
    const alert = await screen.findByTestId('needs-you-action-error');
    expect(alert.textContent).toContain('phase 42 executor is still running');
    await waitFor(() => expect(answerButton(card).disabled).toBe(false));
    expect(card.dataset.kind).toBe('phase');
  });

  it('runs a push from the card: the card is the confirmation', async () => {
    serve([NOT_PUSHED]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect(screen.getByText('Blocking work')).toBeTruthy();
    expect(within(card).getByRole('heading', { level: 1 }).textContent).toBe('The work is ready — only the merge is left');
    fireEvent.click(within(card).getByRole('button', { name: /^Push/ }));
    // SC-11: one click pushes AND opens the change request.
    await waitFor(() => expect(api.landPhase).toHaveBeenCalledWith(7, 42, { action: 'pr' }));
  });

  it('a refused push says why, in the phase page words', async () => {
    vi.mocked(api.landPhase).mockRejectedValueOnce(
      new api.LandError(409, { error: 'phase is running', code: 'phase-running' }, 'land failed'),
    );
    serve([NOT_PUSHED]);
    await renderPage();
    fireEvent.click(within(screen.getByTestId('needs-you-detail')).getByRole('button', { name: /^Push/ }));
    const alert = await screen.findByTestId('needs-you-action-error');
    expect(alert.textContent).toContain('The phase is still running — land it once the run has finished.');
  });

  it('a land card names the undeclared decisions in one line, and still lands', async () => {
    serve([{ ...NOT_PUSHED, phase: { ...(NOT_PUSHED.phase as NonNullable<NeedsYouItem['phase']>), undeclaredDecisions: 2 } }]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect(within(card).getByTestId('undeclared-decisions').textContent).toBe(
      '2 decisions the doc did not make were not declared by the agent — see the Review tab before landing.',
    );
    expect((within(card).getByRole('button', { name: /^Push/ }) as HTMLButtonElement).disabled).toBe(false);
  });

  it('a land card without undeclared decisions carries no such line', async () => {
    serve([NOT_PUSHED]);
    await renderPage();
    expect(within(screen.getByTestId('needs-you-detail')).queryByTestId('undeclared-decisions')).toBeNull();
  });

  it('the merge-only card: the merge pill, one sentence of facts and one filled main action (plan 097 phase 5)', async () => {
    const base = NOT_PUSHED.state as NonNullable<NeedsYouItem['state']>;
    serve([
      {
        ...NOT_PUSHED,
        state: {
          ...base,
          story: { ...base.story, criteriaAfter: 8, criteriaTotal: 8 },
          checks: { ...base.checks, verifyVerdict: 'pass', reviewVerdict: 'pass', reviewFindings: 0 },
        },
      },
    ]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect(within(card).getByTestId('lead-pill').textContent).toBe('merge');
    expect(within(card).getByText('Line items › phase 3', { exact: false })).toBeTruthy();
    expect(within(card).getByRole('heading', { level: 1 }).textContent).toBe('The work is ready — only the merge is left');
    expect(
      within(card).getByText(
        'All 8 automatic criteria passed, the review found nothing. The branch is not pushed yet, so there is no PR.',
      ),
    ).toBeTruthy();
    // One primary action, filled; the phase is a brand link beside it.
    const filled = within(card)
      .getAllByRole('button')
      .filter((b) => b.className.includes('bg-brand '));
    expect(filled).toHaveLength(1);
    expect(filled[0]?.textContent).toMatch(/^Push/);
    expect(within(card).getByRole('button', { name: 'open phase →' }).className).toContain('text-brand');
  });

  it('the merge-only facts count the open [LAND] box out and name review findings', async () => {
    const base = NOT_PUSHED.state as NonNullable<NeedsYouItem['state']>;
    serve([
      {
        ...NOT_PUSHED,
        state: {
          ...base,
          next: { id: 'open-pr', enabled: true },
          story: { ...base.story, criteriaAfter: 3, criteriaTotal: 5 },
          checks: { ...base.checks, reviewVerdict: 'fail', reviewFindings: 2 },
        },
      },
    ]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect(
      within(card).getByText(
        '3 of 5 automatic criteria passed, the review left 2 findings open. The branch is pushed, but its PR is not open yet.',
      ),
    ).toBeTruthy();
  });

  it('keys 1–3 pick the option and Enter answers it, as the list footer says', async () => {
    guard.answerPhaseDecision.mockResolvedValue(undefined);
    serve([D57]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    await within(card).findByRole('radiogroup');
    await act(async () => {
      fireEvent.keyDown(window, { key: '2' });
    });
    expect((within(card).getByRole('radio', { name: /^Land this branch now/ }) as HTMLInputElement).checked).toBe(true);
    await act(async () => {
      fireEvent.keyDown(window, { key: 'Enter' });
    });
    await waitFor(() =>
      expect(guard.answerPhaseDecision).toHaveBeenCalledWith(7, 42, 'D-57', 'land-runbook-only', ''),
    );
  });

  it('a step that waits is a disabled button saying on what', async () => {
    const base = NOT_PUSHED.state as NonNullable<NeedsYouItem['state']>;
    serve([{ ...NOT_PUSHED, state: { ...base, next: { id: 'push-pr', enabled: false, waitingFor: { code: 'executor-running' } } } }]);
    await renderPage();
    const card = screen.getByTestId('needs-you-detail');
    expect((within(card).getByRole('button', { name: /^Push/ }) as HTMLButtonElement).disabled).toBe(true);
    expect(within(card).getByText(/the agent is still working/)).toBeTruthy();
  });
});
