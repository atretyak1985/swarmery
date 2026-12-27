// @vitest-environment jsdom
//
// SC-17: the plan header says where the plan stands — only on this computer
// ("local"), sent for review ("plan PR open", linking the PR), or in the
// default branch ("in main") — from the epic's `planState`. A local plan that
// git does not ignore offers "Open plan PR" (POST /api/epics/{taskId}/plan-pr);
// a failed attempt shows its error and the same button as a retry. A daemon
// with the plan branch setting off sends no `planState`, and the header then
// shows none of this.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic } from '../../api/types';
import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { PlanHeader } from './PlanHeader';

const fetchPlanDoc = vi.hoisted(() => vi.fn());
const openPlanPR = vi.hoisted(() => vi.fn());
const mergePlanPR = vi.hoisted(() => vi.fn());
const onPlanMerged = vi.fn();
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  fetchPlanDoc,
  openPlanPR,
  mergePlanPR,
}));
vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({ project: { name: 'acme' }, slug: 'acme' }),
}));

function epic(extra: Record<string, unknown>): Epic {
  return {
    taskId: 41,
    externalId: '003-bulk-export',
    projectSlug: 'acme',
    title: 'Bulk export',
    status: 'active',
    startedAt: null,
    hasSpec: false,
    phases: [],
    rollup: { done: 0, total: 1, pct: 0 },
    planRun: null,
    cardExternalId: null,
    linkedSessions: [],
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
        onPlanMerged={onPlanMerged}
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

function chip(): HTMLElement | null {
  return screen.queryByTestId('plan-state');
}

function openButton(): HTMLElement | null {
  return screen.queryByRole('button', { name: /(open|retry) plan pr/i });
}

beforeEach(() => {
  fetchPlanDoc.mockReset().mockResolvedValue({ path: 'README.md', content: '# Bulk export\n' });
  openPlanPR.mockReset().mockResolvedValue({ state: 'pr-open', branch: 'plan/003-bulk-export', number: 7 });
});
beforeEach(() => {
  onPlanMerged.mockReset();
  mergePlanPR.mockReset().mockResolvedValue({ state: 'merged', branch: 'plan/003-bulk-export', number: 7 });
});
afterEach(cleanup);

describe('PlanHeader — plan state', () => {
  it('SC-17: a local plan reads "local" and offers to open its PR', async () => {
    mount(epic({ planState: 'local', planIgnored: false, planPr: null }));
    expect(chip()?.textContent).toMatch(/local/i);
    const btn = openButton();
    expect(btn).not.toBeNull();
    fireEvent.click(btn as HTMLElement);
    await waitFor(() => {
      expect(openPlanPR).toHaveBeenCalledWith(41);
    });
  });

  it('SC-17: an ignored local plan reads "local" with no PR button', () => {
    mount(epic({ planState: 'local', planIgnored: true, planPr: null }));
    expect(chip()?.textContent).toMatch(/local/i);
    expect(openButton()).toBeNull();
  });

  it('SC-17: a plan under review reads "plan PR open" and links the PR', () => {
    mount(
      epic({
        planState: 'pr-open',
        planIgnored: false,
        planPr: {
          state: 'pr-open',
          branch: 'plan/003-bulk-export',
          number: 7,
          url: 'https://code.example.test/acme/pull/7',
          error: null,
        },
      }),
    );
    const c = chip();
    expect(c?.textContent).toMatch(/plan PR open/i);
    const link = screen.getByRole('link', { name: /plan PR open|#7/i });
    expect(link.getAttribute('href')).toBe('https://code.example.test/acme/pull/7');
    expect(openButton()).toBeNull();
  });

  it('a plan under review offers to merge its PR in place of "Run plan"', async () => {
    mount(epic({ planState: 'pr-open', planIgnored: false, planPr: null }));
    expect(screen.queryByRole('button', { name: /run plan/i })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /merge plan pr/i }));
    await waitFor(() => {
      expect(onPlanMerged).toHaveBeenCalledTimes(1);
    });
    expect(mergePlanPR).toHaveBeenCalledWith(41);
  });

  it('a refused merge shows why and leaves the button to retry', async () => {
    mergePlanPR.mockRejectedValue(new Error('CI is not green'));
    mount(epic({ planState: 'pr-open', planIgnored: false, planPr: null }));
    fireEvent.click(screen.getByRole('button', { name: /merge plan pr/i }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/CI is not green/);
    expect(screen.getByRole('button', { name: /merge plan pr/i })).toBeTruthy();
    expect(onPlanMerged).not.toHaveBeenCalled();
  });

  it('a merged plan offers "Run plan", not the merge', () => {
    mount(epic({ planState: 'merged', planIgnored: false, planPr: null }));
    expect(screen.getByRole('button', { name: /run plan/i })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /merge plan pr/i })).toBeNull();
  });

  it('SC-17: a merged plan reads "in main" with no PR button', () => {
    mount(epic({ planState: 'merged', planIgnored: false, planPr: null }));
    expect(chip()?.textContent).toMatch(/in main/i);
    expect(openButton()).toBeNull();
  });

  it('SC-17: a failed PR shows its error and offers a retry', async () => {
    mount(
      epic({
        planState: 'local',
        planIgnored: false,
        planPr: { state: 'local', branch: '', number: null, url: null, error: 'push refused: no push access' },
      }),
    );
    expect(screen.getByText(/no push access/)).toBeTruthy();
    const btn = screen.getByRole('button', { name: /retry plan pr/i });
    fireEvent.click(btn);
    await waitFor(() => {
      expect(openPlanPR).toHaveBeenCalledWith(41);
    });
  });

  it('SC-17: without planState (setting off) there is no chip and no button', () => {
    mount(epic({}));
    expect(chip()).toBeNull();
    expect(openButton()).toBeNull();
  });
});
