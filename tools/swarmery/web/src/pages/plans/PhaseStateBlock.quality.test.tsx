// @vitest-environment jsdom
//
// The Quality row of the phase's Checks block (proportional quality gates,
// phase 9): first, before Verify; status = the effective level, detail = where
// it came from; a `D-n` the `**Quality:**` row cites links to the plan's
// decision table; the strict test-writer stage under it. A phase at off with
// source default — every phase of a project without a `quality` block — shows
// no row at all.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { EpicPhase, PhaseState, Session } from '../../api/types';
import { cleanup, render, screen, within } from '../../test/render';
import { PhaseStateBlock, type PhaseStateBlockProps } from './PhaseStateBlock';

const mocks = vi.hoisted(() => ({ usePhaseState: vi.fn(), fetchPhaseDiagnosis: vi.fn() }));
vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return { ...real, usePhaseState: mocks.usePhaseState };
});
vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, fetchPhaseDiagnosis: mocks.fetchPhaseDiagnosis };
});

afterEach(cleanup);
beforeEach(() => {
  mocks.usePhaseState.mockReset();
  mocks.fetchPhaseDiagnosis.mockReset().mockResolvedValue({ blockers: [] });
});

const STATE = {
  blocker: { code: 'done', params: {} },
  next: null,
  others: [],
  story: { runOutcome: 'completed', criteriaBefore: 0, criteriaAfter: 2, criteriaTotal: 2, agentMessage: null, guardBlocks: 0, runs: 1 },
  checks: { verifyVerdict: 'pass', verifyDetail: '', reviewVerdict: 'pass', reviewFindings: 0 },
} as unknown as PhaseState;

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
    forecasts: [],
    ...over,
  }) as unknown as EpicPhase;

function renderBlock(p: EpicPhase, over: Partial<PhaseStateBlockProps> = {}): void {
  mocks.usePhaseState.mockReturnValue({ state: STATE, loading: false, error: null, refetch: vi.fn() });
  render(
    <MemoryRouter>
      <PhaseStateBlock
        taskId={9}
        phaseId={7}
        phase={p}
        sessions={[] as readonly Session[]}
        now={Date.now()}
        terms={null}
        checksOpen={false}
        onChecksOpenChange={vi.fn()}
        onRun={vi.fn()}
        onDocChanged={vi.fn()}
        {...over}
      />
    </MemoryRouter>,
  );
}

describe('PhaseStateBlock — Quality row', () => {
  it('renders the level and its source first, before Verify', () => {
    renderBlock(phase({ qualityLevel: 'standard', qualitySource: 'project', qualityHeader: '' }));
    const row = screen.getByTestId('state-quality');
    expect(row.textContent).toContain('standard');
    expect(within(row).getByTestId('quality-source').textContent).toBe('project floor');
    const verify = screen.getByTestId('state-verify');
    // Quality precedes Verify in document order.
    expect(row.compareDocumentPosition(verify) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('names the band an auto level resolved from', () => {
    renderBlock(
      phase({
        qualityLevel: 'strict',
        qualitySource: 'auto',
        qualityHeader: '',
        forecasts: [{ kind: 'prior', sizeBand: 'L' }] as unknown as EpicPhase['forecasts'],
      }),
    );
    expect(within(screen.getByTestId('state-quality')).getByTestId('quality-source').textContent).toBe('auto (band L)');
  });

  it('links the D-n the Quality header cites to the plan decision table', () => {
    renderBlock(phase({ qualityLevel: 'strict', qualitySource: 'header', qualityHeader: 'strict — operator, D-12' }), {
      decisionHref: (id: string) => `/p/shop/plans/x/plan#decision-${id}`,
    });
    const row = screen.getByTestId('state-quality');
    const link = within(row).getByRole('link', { name: 'D-12' });
    expect(link.getAttribute('href')).toBe('/p/shop/plans/x/plan#decision-D-12');
    expect(within(row).getByTestId('quality-source').textContent).toBe('header');
  });

  it('shows the strict test-writer stage under it', () => {
    renderBlock(
      phase({
        qualityLevel: 'strict',
        qualitySource: 'header',
        qualityHeader: 'strict',
        testWriter: { state: 'failed', commit: '', reason: 'no commit' },
      }),
    );
    const tw = screen.getByTestId('state-test-writer');
    expect(tw.textContent).toContain('test-writer');
    expect(tw.textContent).toContain('failed');
    expect(tw.textContent).toContain('no commit');
  });

  it('renders no Quality row at off with source default', () => {
    renderBlock(phase({ qualityLevel: 'off', qualitySource: 'default', qualityHeader: '' }));
    expect(screen.queryByTestId('state-quality')).toBeNull();
    expect(screen.getByTestId('state-verify')).toBeTruthy();
  });

  it('renders no Quality row for a phase that never ran under a level', () => {
    renderBlock(phase());
    expect(screen.queryByTestId('state-quality')).toBeNull();
  });

  it('says so when the kill switch forced the level off', () => {
    renderBlock(phase({ qualityLevel: 'off', qualitySource: 'disabled', qualityHeader: 'strict' }));
    const row = screen.getByTestId('state-quality');
    expect(row.textContent).toContain('off');
    expect(within(row).getByTestId('quality-source').textContent).toBe('disabled globally');
  });
});
