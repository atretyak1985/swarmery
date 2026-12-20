// @vitest-environment jsdom
//
// The page's keys (artboard 3b on v4, plan D-4/D-9). The claims:
//
//   1. `e` only moves focus onto the open card's main action; it never answers.
//   2. `x` acts on the open card and nothing else: once the answered card is gone,
//      or while the refetch after an answer is still pending, it is dead.
//   3. `o` / → go into the decision pane, ← back to its row in the list.
//   4. The footer names `e` as focusing, and drops `x` where it does nothing.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../api';
import type { NeedsYouItem, PermissionRequest, Recommendation } from '../api/types';
import { act, cleanup, fireEvent, render, screen, waitFor } from '../test/render';
import { NeedsYou } from './NeedsYou';

vi.mock('../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api')>()),
  getNeedsYou: vi.fn(),
  fetchApprovals: vi.fn(async () => []),
  resolveApproval: vi.fn(async () => ({})),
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
vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));

const NOW = Date.now();
const at = new Date(NOW - 5 * 60_000).toISOString();

const ITEM: NeedsYouItem = {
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
  blockingSince: at,
  blockingSeconds: 300,
  termFocusUrl: null,
  suggestion: null,
};

const REQUEST: PermissionRequest = {
  id: 11,
  sessionId: 4,
  toolName: 'Bash',
  requestJson: JSON.stringify({ tool_name: 'Bash', tool_input: { command: 'npm run lint' } }),
  status: 'pending',
  requestedAt: at,
  resolvedAt: null,
  resolvedVia: null,
  reason: null,
  expiresAt: new Date(NOW + 120_000).toISOString(),
  riskClass: '',
};

function serve(items: NeedsYouItem[]): void {
  vi.mocked(api.getNeedsYou).mockResolvedValue({ items, generatedAt: new Date(NOW).toISOString() });
}

async function renderPage(url = '/needs-you'): Promise<void> {
  render(
    <MemoryRouter initialEntries={[url]}>
      <NeedsYou />
    </MemoryRouter>,
  );
  await screen.findAllByRole('button', { name: /^(allow once|deny)/ });
}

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
    created_at: at,
    updated_at: at,
    ...patch,
  } as Recommendation;
}

async function press(...keys: string[]): Promise<void> {
  for (const key of keys) {
    await act(async () => {
      fireEvent.keyDown(window, { key });
    });
  }
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(api.fetchApprovals).mockResolvedValue([REQUEST]);
});
afterEach(cleanup);

describe('NeedsYou keys', () => {
  it('moves focus onto the main action on e, and never answers with it', async () => {
    serve([ITEM]);
    await renderPage();
    const allow = await screen.findByRole('button', { name: /^allow once/ });
    await press('e');
    expect(document.activeElement).toBe(allow);
    expect(api.resolveApproval).not.toHaveBeenCalled();
    fireEvent.click(allow);
    await waitFor(() => expect(api.resolveApproval).toHaveBeenCalledWith(11, 'approve', undefined, undefined));
  });

  it('does nothing on x once the card is gone', async () => {
    serve([ITEM]);
    await renderPage();
    serve([]);
    fireEvent.click(await screen.findByRole('button', { name: /^allow once/ }));
    await screen.findByText('Nothing blocked on you.');
    await press('x', 'x', 'e');
    expect(api.resolveApproval).toHaveBeenCalledTimes(1);
  });

  it('does nothing on x while the queue refetch after an answer is still pending', async () => {
    serve([ITEM]);
    await renderPage();
    let release: () => void = () => undefined;
    vi.mocked(api.getNeedsYou).mockImplementation(
      () =>
        new Promise((resolve) => {
          release = () => resolve({ items: [], generatedAt: new Date(NOW).toISOString() });
        }),
    );
    fireEvent.click(await screen.findByRole('button', { name: /^allow once/ }));
    // The answered card is still on screen; its key must stay dead.
    await press('x', 'x');
    expect(api.resolveApproval).toHaveBeenCalledTimes(1);
    await act(async () => release());
    await screen.findByText('Nothing blocked on you.');
    expect(api.resolveApproval).toHaveBeenCalledTimes(1);
  });

  it('goes into the pane on o and →, and back to the row on ←', async () => {
    serve([ITEM]);
    await renderPage();
    const detail = screen.getByTestId('needs-you-detail');
    const row = screen.getByRole('button', { current: true });
    for (const key of ['o', 'ArrowRight']) {
      row.focus();
      await press(key);
      expect(document.activeElement, key).toBe(detail);
    }
    await press('ArrowLeft');
    expect(document.activeElement).toBe(row);
  });

  it('the footer says the mockup\u2019s three keys, whatever the card (plan 097 phase 5)', async () => {
    vi.mocked(api.fetchApprovals).mockResolvedValue([{ ...REQUEST, riskClass: 'prod-deploy' }]);
    serve([ITEM]);
    await renderPage();
    await waitFor(() => expect(screen.getByText('j/k select · 1–3 option · ⏎ answer')).toBeTruthy());
    expect(screen.queryByText('x deny')).toBeNull();
    expect(screen.queryByText('1–5 places')).toBeNull();
  });

  it('j moves on from the last blocking row into Can wait, opening the section it lands in', async () => {
    vi.mocked(api.fetchRecommendations).mockResolvedValue({
      recommendations: [
        {
          id: 1,
          rule: 'R2',
          target_kind: 'agent',
          target: 'x',
          title: 'advisor finding',
          detail: '',
          evidence: null,
          baseline: null,
          status: 'proposed',
          created_at: at,
          updated_at: at,
        },
      ],
    });
    serve([ITEM]);
    await renderPage();
    const laterToggle = await screen.findByRole('button', { name: /Can wait/ });
    expect(laterToggle.getAttribute('aria-expanded')).toBe('false');
    await press('j');
    expect(laterToggle.getAttribute('aria-expanded')).toBe('true');
    expect(screen.getByTestId('needs-you-detail').dataset.kind).toBe('advisor');
  });

  it('j selects the merged row once for two folded recurring-error findings, never a row that is not rendered (R1-2)', async () => {
    vi.mocked(api.fetchRecommendations).mockResolvedValue({
      recommendations: [
        recommendation({ id: 1, rule: 'T1', title: 'Error A', evidence: { count: 5 } }),
        recommendation({ id: 2, rule: 'T1', title: 'Error B', evidence: { count: 3 } }),
      ],
    });
    serve([ITEM]);
    await renderPage();
    await screen.findByRole('button', { name: /Can wait/ });
    await press('j');
    const laterRows = screen.getAllByTestId('needs-you-later-row');
    expect(laterRows).toHaveLength(1); // the two findings folded into one row
    const merged = laterRows[0] as HTMLElement;
    expect(merged.dataset.kind).toBe('advisor-merged');
    const button = merged.querySelector('[aria-current]');
    expect(button?.getAttribute('aria-current')).toBe('true');
    // A second j does not try to step onto a folded finding's own (unrendered) row.
    await press('j');
    expect(merged.querySelector('[aria-current]')?.getAttribute('aria-current')).toBe('true');
  });

  it('?item= of a folded finding opens the merged row it was folded into (R1-2)', async () => {
    vi.mocked(api.fetchRecommendations).mockResolvedValue({
      recommendations: [
        recommendation({ id: 1, rule: 'T1', title: 'Error A', evidence: { count: 5 } }),
        recommendation({ id: 2, rule: 'T1', title: 'Error B', evidence: { count: 3 } }),
      ],
    });
    serve([ITEM]);
    render(
      <MemoryRouter initialEntries={['/needs-you?item=advisor:1']}>
        <NeedsYou />
      </MemoryRouter>,
    );
    const merged = await screen.findByTestId('needs-you-later-row');
    expect(merged.dataset.kind).toBe('advisor-merged');
    expect(merged.querySelector('[aria-current]')?.getAttribute('aria-current')).toBe('true');
    expect(screen.getByTestId('needs-you-detail').dataset.kind).toBe('advisor-merged');
  });
});
