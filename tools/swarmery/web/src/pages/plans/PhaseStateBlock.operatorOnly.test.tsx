// @vitest-environment jsdom
//
// operator-only (run-friction phase 6): a phase whose open criteria are all the
// operator's (a screenshot, a [MANUAL], a [LAND]) shows its Run disabled, with
// the API's reason, instead of starting a headless run that can do nothing.
//
// Setup copied from PhaseStateBlock.actions.test.tsx (plan phase 9). For every blocker code phasestate.Derive
// can hand back, the state block shows exactly ONE primary control — an enabled
// action, or a named wait with a link to what it waits on — and no link on it
// points at the page the operator is already on (SC-18). push-pr is one land
// {action:"pr"} (SC-11); "Find PR" is offered while the work is pushed or in
// review (SC-20).

import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { EpicPhase, PhaseState, ProviderTerms, Session } from '../../api/types';
import { act, cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { PhaseStateBlock, type PhaseStateBlockProps } from './PhaseStateBlock';
import { resetSkipAvailability } from './SkipPhaseButton';

const mocks = vi.hoisted(() => ({
  usePhaseState: vi.fn(),
  answerPhaseDecision: vi.fn(),
  deletePhaseRunBranch: vi.fn(),
  fetchPhaseDiagnosis: vi.fn(),
  fetchPlanDoc: vi.fn(),
  landPhase: vi.fn(),
  refreshPhaseLanding: vi.fn(),
}));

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
  return {
    ...real,
    deletePhaseRunBranch: mocks.deletePhaseRunBranch,
    fetchPhaseDiagnosis: mocks.fetchPhaseDiagnosis,
    fetchPlanDoc: mocks.fetchPlanDoc,
    landPhase: mocks.landPhase,
    refreshPhaseLanding: mocks.refreshPhaseLanding,
  };
});
vi.mock('../../workspace/ProjectWorkspaceLayout', () => ({ useWorkspaceTerminalInput: () => null }));

const HERE = '/p/demo/plans/9/phase/7/story';
const TERMS: ProviderTerms = { provider: 'Host A', change: 'pull request', changeShort: 'PR' };
const PR = 'https://host.example/pull/7';

afterEach(cleanup);
beforeEach(() => {
  for (const m of Object.values(mocks)) m.mockReset();
  mocks.fetchPhaseDiagnosis.mockResolvedValue({ blockers: [] });
  mocks.fetchPlanDoc.mockResolvedValue({
    path: 'phase-7.md',
    content: '# Phase 7\n\n## Acceptance Criteria\n\n- [x] ships\n- [ ] [MANUAL] check the dashboard by hand\n- [ ] [LAND] merged\n',
  });
  resetSkipAvailability();
});

const story: PhaseState['story'] = {
  runOutcome: 'completed',
  criteriaBefore: 1,
  criteriaAfter: 2,
  criteriaTotal: 3,
  agentMessage: null,
  guardBlocks: 0,
  runs: 1,
};
const checks: PhaseState['checks'] = { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 };

const phase7 = {
  id: 7,
  seq: 7,
  name: 'Wiring',
  runState: 'done',
  runError: null,
  runSessionUuid: 'sess-7',
  docRelPath: 'phase-7.md',
  docUpdatedAt: null,
  reviewBlocks: [],
  legacyReview: false,
  reviewHold: '',
  reviewDecision: null,
} as unknown as EpicPhase;
const phase5 = { ...phase7, id: 5, seq: 5, name: 'Limiter core', runSessionUuid: null } as unknown as EpicPhase;

const st = (blocker: PhaseState['blocker'], next: PhaseState['next']): PhaseState => ({ blocker, next, others: [], story, checks });

function renderWith(phase: EpicPhase): void {
  mocks.usePhaseState.mockImplementation(() => ({
    state: st({ code: 'not-started' }, { id: 'run', enabled: true }),
    loading: false,
    error: null,
    refetch: vi.fn(),
  }));
  const props: PhaseStateBlockProps = {
    taskId: 9,
    phaseId: 7,
    phase,
    sessions: [] as readonly Session[],
    now: Date.now(),
    terms: TERMS,
    checksOpen: false,
    onChecksOpenChange: vi.fn(),
    onRun: vi.fn(),
    onDocChanged: vi.fn(),
    phaseHref: (seq) => `/p/demo/plans/9/phase/${String(seq)}/story`,
    planPhases: [phase5, phase],
    onRunPhase: vi.fn(),
  };
  render(
    <MemoryRouter initialEntries={[HERE]}>
      <PhaseStateBlock {...props} />
    </MemoryRouter>,
  );
}

describe('PhaseStateBlock — operator-only', () => {
  it('disables Run with the API reason when only operator criteria are open', async () => {
    const reason = 'every open criterion of this phase is the operator\'s: screenshots attached; [LAND] merged';
    renderWith({ ...phase7, operatorOnly: true, operatorOnlyReason: reason } as unknown as EpicPhase);
    const run = await screen.findByRole('button', { name: /^Run$/ });
    expect((run as HTMLButtonElement).disabled).toBe(true);
    expect(run.getAttribute('title')).toBe(reason);
  });

  it('keeps Run enabled when the agent has work left', async () => {
    renderWith({ ...phase7, operatorOnly: false, operatorOnlyReason: '' } as unknown as EpicPhase);
    const run = await screen.findByRole('button', { name: /^Run$/ });
    expect((run as HTMLButtonElement).disabled).toBe(false);
  });
});
