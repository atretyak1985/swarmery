// @vitest-environment jsdom
//
// usePhaseStates — the ledger's per-phase state reads (plan phase 9): bounded
// (never more than LEDGER_STATE_CONCURRENCY /state reads in flight, since each
// asks git), coalesced (a burst of plan_updated frames re-reads once), and a
// phase whose read fails is simply absent, so its row keeps the epic's answer.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, render } from '../test/render';
import type { PhaseState } from './types';

const mocks = vi.hoisted(() => ({
  apiFetch: vi.fn(),
  onMessage: null as null | ((msg: unknown) => void),
}));

vi.mock('../lib/dashboardSession', () => ({ apiFetch: mocks.apiFetch }));
vi.mock('../lib/ws', () => ({
  useLiveUpdates: (onMessage: (msg: unknown) => void) => {
    mocks.onMessage = onMessage;
  },
}));

const { depsOf, LEDGER_STATE_CONCURRENCY, LEDGER_STATE_DEBOUNCE_MS, usePhaseStates } = await import('./phaseState');

const STATE: PhaseState = {
  blocker: { code: 'not-started' },
  next: { id: 'run', enabled: true },
  others: [],
  story: { runOutcome: 'idle', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 1, agentMessage: null, guardBlocks: 0, runs: 0 },
  checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
};

let latest: ReturnType<typeof usePhaseStates> | null = null;
function Probe({ ids }: { ids: readonly number[] }): null {
  latest = usePhaseStates(7, ids);
  return null;
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});
beforeEach(() => {
  mocks.apiFetch.mockReset();
  latest = null;
});

describe('usePhaseStates', () => {
  it('keeps at most LEDGER_STATE_CONCURRENCY reads in flight and fills the map as they land', async () => {
    const pending: (() => void)[] = [];
    let inFlight = 0;
    let peak = 0;
    mocks.apiFetch.mockImplementation(
      () =>
        new Promise((resolve) => {
          inFlight++;
          peak = Math.max(peak, inFlight);
          pending.push(() => {
            inFlight--;
            resolve(new Response(JSON.stringify(STATE), { status: 200 }));
          });
        }),
    );
    render(<Probe ids={[1, 2, 3, 4, 5]} />);
    expect(mocks.apiFetch).toHaveBeenCalledTimes(LEDGER_STATE_CONCURRENCY);
    while (pending.length > 0) {
      await act(async () => {
        pending.shift()?.();
        await Promise.resolve();
      });
    }
    expect(peak).toBe(LEDGER_STATE_CONCURRENCY);
    expect(mocks.apiFetch).toHaveBeenCalledTimes(5);
    expect([...(latest?.states.keys() ?? [])].sort()).toEqual([1, 2, 3, 4, 5]);
  });

  it('leaves out a phase whose read fails', async () => {
    mocks.apiFetch.mockImplementation((path: string) =>
      Promise.resolve(
        path.includes('/phases/2/')
          ? new Response(JSON.stringify({ error: 'boom' }), { status: 500 })
          : new Response(JSON.stringify(STATE), { status: 200 }),
      ),
    );
    await act(async () => {
      render(<Probe ids={[1, 2]} />);
    });
    await act(async () => {
      await new Promise((r) => setTimeout(r, 0));
    });
    expect(latest?.states.has(1)).toBe(true);
    expect(latest?.states.has(2)).toBe(false);
  });

  it('folds a burst of plan_updated frames into one re-read of the ledger', async () => {
    vi.useFakeTimers();
    mocks.apiFetch.mockImplementation(() => Promise.resolve(new Response(JSON.stringify(STATE), { status: 200 })));
    await act(async () => {
      render(<Probe ids={[1, 2]} />);
    });
    expect(mocks.apiFetch).toHaveBeenCalledTimes(2);
    act(() => {
      for (let i = 0; i < 5; i++) mocks.onMessage?.({ type: 'plan_updated', payload: { taskId: 7 } });
      mocks.onMessage?.({ type: 'plan_updated', payload: { taskId: 8 } }); // another plan
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(LEDGER_STATE_DEBOUNCE_MS + 10);
    });
    expect(mocks.apiFetch).toHaveBeenCalledTimes(4);
  });

  // A phase that leaves the list (it went `done` while a re-run of it started)
  // is never re-read again: its last answer — `run` — must not outlive it, or
  // the ledger keeps offering a Run the daemon refuses as already running.
  it('drops the state of a phase that left the list', async () => {
    mocks.apiFetch.mockImplementation(() => Promise.resolve(new Response(JSON.stringify(STATE), { status: 200 })));
    const { rerender } = render(<Probe ids={[1, 2]} />);
    await act(async () => {
      await new Promise((r) => setTimeout(r, 0));
    });
    expect([...(latest?.states.keys() ?? [])].sort()).toEqual([1, 2]);
    await act(async () => {
      rerender(<Probe ids={[1]} />);
      await new Promise((r) => setTimeout(r, 0));
    });
    expect([...(latest?.states.keys() ?? [])]).toEqual([1]);
  });
});

describe('depsOf', () => {
  it('reads phasestate.Dep objects, and an older daemon’s bare seqs', () => {
    expect(
      depsOf({ deps: [{ kind: 'dep-incomplete', summary: 's', phaseId: 5, seq: 2, name: 'Core', code: 'not-pushed', next: 'push-pr' }] }),
    ).toEqual([{ kind: 'dep-incomplete', summary: 's', phaseId: 5, seq: 2, name: 'Core', code: 'not-pushed', next: 'push-pr' }]);
    expect(depsOf({ deps: [3] })).toEqual([{ kind: '', summary: '', seq: 3, name: '', code: '', next: '' }]);
    expect(depsOf(undefined)).toEqual([]);
  });
});
