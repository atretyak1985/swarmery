// @vitest-environment jsdom
//
// SC-21: a plan already in the default branch collects the daemon's edits of
// its files — an applied revision, a [LAND] tick, an edit made on the
// dashboard — for one record PR (plan/<id>-record). The plan header says how
// many of its files wait for that PR to merge, links the PR once it is open,
// and offers "Send edits" (POST /api/epics/{taskId}/plan-record/flush). With
// nothing pending the header shows none of it.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic } from '../../api/types';
import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { PlanHeader } from './PlanHeader';

const fetchPlanDoc = vi.hoisted(() => vi.fn());
const flushPlanRecord = vi.hoisted(() => vi.fn());
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  fetchPlanDoc,
  flushPlanRecord,
}));
vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({ project: { name: 'acme' }, slug: 'acme' }),
}));

function epic(extra: Record<string, unknown>): Epic {
  return {
    taskId: 41,
    externalId: '001-alpha',
    projectSlug: 'acme',
    title: 'Alpha',
    status: 'active',
    startedAt: null,
    hasSpec: false,
    phases: [],
    rollup: { done: 0, total: 1, pct: 0 },
    planRun: null,
    cardExternalId: null,
    linkedSessions: [],
    planState: 'merged',
    planIgnored: false,
    planPr: null,
    ...extra,
  } as unknown as Epic;
}

function mount(e: Epic): void {
  render(
    <MemoryRouter>
      <PlanHeader
        epic={e}
        resolvedSeqs={new Set()}
        complete={false}
        now={Date.now()}
        terminal={[]}
        busyLifecycle={false}
        onLifecycle={vi.fn()}
        planRunBusy={false}
        phaseRunActive={false}
        onRunPlan={vi.fn()}
        onCancelPlanRun={() => undefined}
        onOpenPlan={vi.fn()}
        stagedCount={0}
        reviseBusy={false}
        onRevise={vi.fn()}
        phaseRunModel="default"
        phaseRunEffort="default"
      />
    </MemoryRouter>,
  );
}

function recordChip(): HTMLElement | null {
  return screen.queryByTestId('plan-record');
}

function sendButton(): HTMLElement | null {
  return screen.queryByRole('button', { name: /send edits/i });
}

beforeEach(() => {
  fetchPlanDoc.mockReset().mockResolvedValue({ path: 'README.md', content: '# Alpha\n' });
  flushPlanRecord.mockReset().mockResolvedValue({
    pending: ['phase-1-core.md'],
    branch: 'plan/001-alpha-record',
    state: 'open',
    number: 12,
    url: 'https://code.example.test/acme/pull/12',
    error: null,
  });
});
afterEach(cleanup);

describe('PlanHeader — plan record (SC-21)', () => {
  it('SC-21: pending edits with an open record PR show the count and link the PR', () => {
    mount(
      epic({
        planRecord: {
          pending: ['phase-1-core.md', 'README.md'],
          branch: 'plan/001-alpha-record',
          state: 'open',
          number: 12,
          url: 'https://code.example.test/acme/pull/12',
          error: null,
        },
      }),
    );
    const c = recordChip();
    expect(c).not.toBeNull();
    expect(c?.textContent).toMatch(/plan edits: 2 awaiting merge/i);
    const link = screen.getByRole('link', { name: /plan edits/i });
    expect(link.getAttribute('href')).toBe('https://code.example.test/acme/pull/12');
  });

  it('SC-21: "Send edits" flushes the record', async () => {
    mount(
      epic({
        planRecord: { pending: ['phase-1-core.md'], branch: '', state: '', number: null, url: null, error: null },
      }),
    );
    expect(recordChip()?.textContent).toMatch(/plan edits: 1 awaiting merge/i);
    expect(screen.queryByRole('link', { name: /plan edits/i })).toBeNull();
    const btn = sendButton();
    expect(btn).not.toBeNull();
    fireEvent.click(btn as HTMLElement);
    await waitFor(() => {
      expect(flushPlanRecord).toHaveBeenCalledWith(41);
    });
  });

  it('SC-21: a failed flush shows its error', async () => {
    flushPlanRecord.mockReset().mockRejectedValue(new Error('push refused: no push access'));
    mount(
      epic({
        planRecord: { pending: ['phase-1-core.md'], branch: '', state: '', number: null, url: null, error: null },
      }),
    );
    fireEvent.click(sendButton() as HTMLElement);
    await waitFor(() => {
      expect(screen.getByText(/no push access/)).toBeTruthy();
    });
  });

  it('SC-21: nothing pending — no chip and no button', () => {
    mount(epic({ planRecord: { pending: [], branch: '', state: '', number: null, url: null, error: null } }));
    expect(recordChip()).toBeNull();
    expect(sendButton()).toBeNull();
  });

  it('SC-21: no planRecord at all (a local plan, the setting off) — no chip and no button', () => {
    mount(epic({ planState: 'local' }));
    expect(recordChip()).toBeNull();
    expect(sendButton()).toBeNull();
  });
});
