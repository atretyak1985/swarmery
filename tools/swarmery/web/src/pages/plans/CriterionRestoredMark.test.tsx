// @vitest-environment jsdom
//
// Frozen criteria in the phase's criteria list (proportional quality gates,
// phase 3 data, phase 9 view): a criterion the copy-back restored — the
// executor reworded or deleted it, the run's `criteria_tampered` event says so —
// carries a "restored" marker whose tooltip shows what the executor wrote. A
// criterion nobody touched carries nothing.

import { afterEach, describe, expect, it } from 'vitest';
import type { RunEvent } from '../../api/types';
import { cleanup, render, screen } from '../../test/render';
import { CriterionRestoredMark, restoredCriteria } from './CriterionRestoredMark';

afterEach(cleanup);

function tamper(edits: unknown[]): RunEvent {
  return {
    id: 3,
    sessionUuid: 'u-1',
    kind: 'criteria_tampered',
    attempt: 0,
    detail: JSON.stringify({ edits }),
    createdAt: '2026-12-10T10:00:00Z',
  } as unknown as RunEvent;
}

const EVENTS: RunEvent[] = [
  { id: 1, sessionUuid: 'u-1', kind: 'continuation', attempt: 1, detail: 'go on', createdAt: '2026-12-10T09:00:00Z' },
  tamper([
    { kind: 'reworded', before: 'web tests (a)–(h) pass: `npm test -- --run`', after: 'most web tests pass' },
    { kind: 'deleted', before: '[MANUAL] a hand check on the live daemon' },
    { kind: 'added', after: 'a criterion the executor invented' },
  ]),
];

describe('CriterionRestoredMark', () => {
  it('marks a reworded criterion as restored, with the executor text in its tooltip', () => {
    render(<CriterionRestoredMark text="web tests (a)–(h) pass: `npm test -- --run`" events={EVENTS} />);
    const mark = screen.getByTestId('criterion-restored');
    expect(mark.textContent).toContain('restored');
    expect(mark.getAttribute('data-tip')).toContain('most web tests pass');
    // Reachable and labelled for a keyboard / screen-reader user too.
    expect(mark.getAttribute('tabindex')).toBe('0');
    expect(mark.getAttribute('aria-label')).toContain('most web tests pass');
  });

  it('marks a deleted criterion as restored and says the executor removed it', () => {
    render(<CriterionRestoredMark text="[MANUAL] a hand check on the live daemon" events={EVENTS} />);
    const mark = screen.getByTestId('criterion-restored');
    expect(mark.textContent).toContain('restored');
    expect(mark.getAttribute('data-tip')).toContain('deleted');
  });

  it('matches the criterion whatever its whitespace', () => {
    render(<CriterionRestoredMark text="web tests (a)–(h)   pass: `npm test -- --run`" events={EVENTS} />);
    expect(screen.getByTestId('criterion-restored')).toBeTruthy();
  });

  it('marks nothing for an untouched criterion', () => {
    render(<CriterionRestoredMark text="npm run build exits 0" events={EVENTS} />);
    expect(screen.queryByTestId('criterion-restored')).toBeNull();
  });

  it('marks nothing without a tamper event, or with an unreadable one', () => {
    render(<CriterionRestoredMark text="most web tests pass" events={[]} />);
    expect(screen.queryByTestId('criterion-restored')).toBeNull();
    const broken = { ...tamper([]), detail: '{not json' } as RunEvent;
    expect(restoredCriteria([broken]).size).toBe(0);
  });

  it('reads only the latest tamper event of the run', () => {
    const later = tamper([{ kind: 'reworded', before: 'npm run build exits 0', after: 'build mostly works' }]);
    const map = restoredCriteria([...EVENTS, later]);
    expect(map.has('npm run build exits 0')).toBe(true);
  });
});
