// @vitest-environment jsdom
//
// The plan header's quality line and the Plans banner (proportional quality
// gates, phase 9): one line counting the plan's phases by effective level
// ("2 strict · 1 standard · 1 off"), hidden when every phase is off; and a
// page-wide banner over the Plans place when the kill switch
// (SWARMERY_QUALITY_GATES) is off.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase } from '../../api/types';
import { QualityGatesBanner } from '../../components/quality/QualityGatesBanner';
import { cleanup, render, screen } from '../../test/render';
import { computeResolvedSeqs } from './planModel';
import { PlanHeader, planQualitySummary } from './PlanHeader';

const fetchPlanDoc = vi.hoisted(() => vi.fn());
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  fetchPlanDoc,
}));
vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({ project: { name: 'orders-api' }, slug: 'orders-api' }),
}));

function ph(seq: number, qualityLevel: string): EpicPhase {
  return {
    seq,
    checkboxesDone: 0,
    checkboxesTotal: 2,
    manualOpen: 0,
    landOpen: 0,
    dependsOn: [],
    runBranch: '',
    runState: 'idle',
    runStartedAt: null,
    docUpdatedAt: null,
    docStatus: null,
    boardColumn: null,
    completionState: 'incomplete',
    decisionHold: null,
    qualityLevel,
  } as unknown as EpicPhase;
}

function epic(phases: EpicPhase[]): Epic {
  return {
    taskId: 7,
    externalId: '2026-10-30-rate-limiter',
    projectSlug: 'orders-api',
    title: 'Rate limiter',
    status: 'active',
    startedAt: null,
    hasSpec: false,
    phases,
    rollup: { done: 0, total: 8, pct: 0 },
    planRun: null,
    cardExternalId: null,
    linkedSessions: [],
  } as unknown as Epic;
}

function mount(e: Epic): void {
  render(
    <MemoryRouter>
      <PlanHeader
        epic={e}
        resolvedSeqs={computeResolvedSeqs(e.phases)}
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

beforeEach(() => {
  fetchPlanDoc.mockReset().mockResolvedValue({ path: 'README.md', content: '## Objective\n\nShip it.\n' });
});
afterEach(cleanup);

describe('PlanHeader — quality summary', () => {
  it('counts the phases by level, strictest first', () => {
    mount(epic([ph(1, 'strict'), ph(2, 'standard'), ph(3, 'strict'), ph(4, 'off')]));
    expect(screen.getByTestId('plan-quality-summary').textContent).toBe('2 strict · 1 standard · 1 off');
  });

  it('counts a phase that never ran under a level as off', () => {
    expect(planQualitySummary([ph(1, 'standard'), ph(2, '')])).toBe('1 standard · 1 off');
  });

  it('is hidden when every phase is off', () => {
    mount(epic([ph(1, 'off'), ph(2, '')]));
    expect(screen.queryByTestId('plan-quality-summary')).toBeNull();
    expect(planQualitySummary([ph(1, 'off')])).toBeNull();
  });
});

describe('QualityGatesBanner', () => {
  it('says the gates are off globally when the kill switch is off', () => {
    render(<QualityGatesBanner qualityGates="off" />);
    const banner = screen.getByRole('status', { name: 'quality gates' });
    expect(banner.textContent).toContain('Quality gates are off');
    expect(banner.textContent).toContain('SWARMERY_QUALITY_GATES');
  });

  it('renders nothing while the gates are on, or the daemon does not say', () => {
    render(<QualityGatesBanner qualityGates="on" />);
    expect(screen.queryByRole('status', { name: 'quality gates' })).toBeNull();
    cleanup();
    render(<QualityGatesBanner qualityGates={undefined} />);
    expect(screen.queryByRole('status', { name: 'quality gates' })).toBeNull();
  });
});
