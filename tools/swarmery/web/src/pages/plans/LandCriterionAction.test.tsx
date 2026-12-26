// @vitest-environment jsdom
//
// The Criteria tab's [LAND] action (land-criteria-ux phase 1, SC-1…SC-4): the
// Review link, Push + open <change> through the Review tab's own land call, the
// open change request's link, and the no-run-branch explanation — with the
// row's manual toggle untouched in every state.

import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { EpicPhase, PhaseLanding, PhaseState, ProviderTerms } from '../../api/types';
import { fmtDateTime } from '../../lib/format';
import { LandCriterionAction, type LandCriterionActionProps } from './LandCriterionAction';

const api = vi.hoisted(() => ({ landPhase: vi.fn() }));
// The phase's state as the row reads it; null is "not read yet".
const phaseState = vi.hoisted(() => ({ current: null as PhaseState | null }));

vi.mock('../../api/phaseState', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phaseState')>();
  return {
    ...real,
    usePhaseState: () => ({ state: phaseState.current, loading: false, error: null, refetch: () => undefined }),
  };
});

vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, landPhase: api.landPhase };
});

const { LandError } = await import('../../api');

afterEach(cleanup);
// A block body: a function returned from beforeEach is run as its teardown.
beforeEach(() => {
  api.landPhase.mockReset();
  phaseState.current = null;
});

const PR_TERMS: ProviderTerms = { provider: 'Host A', change: 'Pull Request', changeShort: 'PR' };
const LAND_TEXT = '[LAND] PR фази злито в main';

const landing = (over: Partial<PhaseLanding> = {}): PhaseLanding => ({
  state: 'ready',
  prUrl: null,
  prNumber: null,
  prProvider: null,
  prStatus: null,
  landedAt: null,
  error: null,
  ...over,
});

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 207,
    seq: 2,
    runState: 'done',
    runSessionUuid: 'sess-207',
    runBranch: 'swarm/phase-207',
    landing: landing(),
    ...over,
  }) as unknown as EpicPhase;

function renderAction(over: Partial<LandCriterionActionProps> = {}) {
  const props: LandCriterionActionProps = {
    epic: { taskId: 9 },
    phase: phase(),
    text: LAND_TEXT,
    done: false,
    terms: PR_TERMS,
    onOpenReview: vi.fn(),
    onDocChanged: vi.fn(),
    ...over,
  };
  render(<LandCriterionAction {...props} />);
  return props;
}

/** The row as ChecksList renders it: the toggle button, then the action. */
function renderRow(p: EpicPhase, onToggle: () => void) {
  render(
    <ul>
      <li>
        <button type="button" aria-pressed={false} onClick={onToggle}>
          {LAND_TEXT}
        </button>
        <LandCriterionAction
          epic={{ taskId: 9 }}
          phase={p}
          text={LAND_TEXT}
          done={false}
          terms={PR_TERMS}
          onOpenReview={vi.fn()}
          onDocChanged={vi.fn()}
        />
      </li>
    </ul>,
  );
}

describe('LandCriterionAction', () => {
  it('renders nothing for a ticked or a non-[LAND] criterion', () => {
    renderAction({ done: true });
    renderAction({ text: '[MANUAL] checked on prod' });
    renderAction({ text: 'POST creates a line item' });
    expect(screen.queryByTestId('land-criterion-action')).toBeNull();
  });

  it('Review: the button switches the panel to the Review tab (SC-1)', () => {
    const props = renderAction();
    fireEvent.click(screen.getByRole('button', { name: 'Open in Review →' }));
    expect(props.onOpenReview).toHaveBeenCalledTimes(1);
  });

  it('Push + open <change>: calls landPhase with action "pr", then refetches (SC-2)', async () => {
    api.landPhase.mockResolvedValue({ branch: 'swarm/phase-207', base: 'main', action: 'pr', landing: landing() });
    const props = renderAction();
    fireEvent.click(screen.getByRole('button', { name: 'Push + open PR' }));
    expect(api.landPhase).toHaveBeenCalledWith(9, 207, { action: 'pr', draft: false });
    await waitFor(() => expect(props.onDocChanged).toHaveBeenCalledTimes(1));
  });

  it('Push + open <change>: shows a refusal inline and does not refetch', async () => {
    api.landPhase.mockRejectedValue(new LandError(409, { error: 'raw', code: 'phase-running' }, 'land failed'));
    const props = renderAction();
    fireEvent.click(screen.getByRole('button', { name: 'Push + open PR' }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/still running/);
    expect(props.onDocChanged).not.toHaveBeenCalled();
  });

  it('is busy while the land is in flight', () => {
    api.landPhase.mockReturnValue(new Promise(() => {}));
    renderAction();
    fireEvent.click(screen.getByRole('button', { name: 'Push + open PR' }));
    const btn = screen.getByRole('button', { name: 'Opening…' }) as HTMLButtonElement;
    expect(btn.getAttribute('aria-busy')).toBe('true');
    expect(btn.disabled).toBe(true);
  });

  it('PR link: an open change request links to it, labelled "PR #N", with no Push (SC-3)', () => {
    const prUrl = 'https://host.example/acme/widgets/pull/77';
    renderAction({ phase: phase({ landing: landing({ state: 'pr_open', prUrl, prNumber: 77 }) }) });
    const link = screen.getByRole('link', { name: 'PR #77' });
    expect(link.getAttribute('href')).toBe(prUrl);
    expect(link.getAttribute('target')).toBe('_blank');
    expect(screen.queryByRole('button', { name: 'Push + open PR' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Open in Review →' })).toBeTruthy();
  });

  it.each([true, false])('merged: links the merged change request and says when (ticked: %s)', (done) => {
    const prUrl = 'https://host.example/acme/widgets/pull/77';
    const landedAt = '2026-12-26T17:44:35Z';
    renderAction({ done, phase: phase({ landing: landing({ state: 'merged', prUrl, prNumber: 77, landedAt }) }) });
    const link = screen.getByRole('link', { name: 'PR #77' });
    expect(link.getAttribute('href')).toBe(prUrl);
    expect(screen.getByTestId('land-criterion-action').textContent).toContain(`merged ${fmtDateTime(landedAt)}`);
    expect(screen.queryByRole('button', { name: 'Push + open PR' })).toBeNull();
  });

  it('a ticked criterion with a merge but no change request renders nothing', () => {
    renderAction({ done: true, phase: phase({ landing: landing({ state: 'merged' }) }) });
    expect(screen.queryByTestId('land-criterion-action')).toBeNull();
  });

  it('review-only: a merged phase keeps the Review link and offers no Push', () => {
    renderAction({ phase: phase({ landing: landing({ state: 'merged' }) }) });
    expect(screen.getByRole('button', { name: 'Open in Review →' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Push + open PR' })).toBeNull();
  });

  it('no-run-branch: explains there is nothing to land, and the row toggle still works (SC-4)', () => {
    const onToggle = vi.fn();
    renderRow(phase({ runBranch: '', runState: 'idle', runSessionUuid: null, landing: landing({ state: 'none' }) }), onToggle);
    expect(screen.getByText(/not run by the daemon/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Push + open PR' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Open in Review →' })).toBeNull();
    const toggle = screen.getByRole('button', { name: LAND_TEXT }) as HTMLButtonElement;
    expect(toggle.disabled).toBe(false);
    fireEvent.click(toggle);
    expect(onToggle).toHaveBeenCalledTimes(1);
  });
});

describe('a run branch with nothing to land', () => {
  const landed = (params: Record<string, unknown>): PhaseState =>
    ({
      blocker: { code: 'already-landed', params: { branch: 'swarm/phase-207', ...params } },
      next: { id: 'close-phase', enabled: true },
      others: [],
      story: {},
      checks: {},
    }) as unknown as PhaseState;

  it('a phase that changed no files points at Close phase instead of offering a push', () => {
    phaseState.current = landed({ noChanges: true });
    renderAction();
    expect(screen.queryByRole('button', { name: 'Push + open PR' })).toBeNull();
    expect(screen.getByTestId('land-criterion-nothing-to-land').textContent).toContain(
      'This phase changed no files, so there is nothing to open a PR for',
    );
    expect(api.landPhase).not.toHaveBeenCalled();
  });

  it('work already on the default branch says so', () => {
    phaseState.current = landed({});
    renderAction();
    expect(screen.queryByRole('button', { name: 'Push + open PR' })).toBeNull();
    expect(screen.getByTestId('land-criterion-nothing-to-land').textContent).toContain(
      'This work is already on the default branch',
    );
  });

  it('any other state keeps the push', () => {
    phaseState.current = { ...landed({}), blocker: { code: 'not-pushed' } } as PhaseState;
    renderAction();
    expect(screen.getByRole('button', { name: 'Push + open PR' })).toBeTruthy();
  });
});
