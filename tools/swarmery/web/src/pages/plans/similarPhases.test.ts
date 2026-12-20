// The Forecast tab's «Схожі фази раніше» card (plan 001 phase 13): the plan's
// other finished phases of the same size band, their run durations and median.

import { describe, expect, it } from 'vitest';
import type { EpicPhase, PhaseForecast } from '../../api/types';
import { similarPhases } from './similarPhases';

const H = 3_600_000;
const M = 60_000;
const T0 = Date.parse('2026-12-10T08:00:00Z');

function forecast(sizeBand: string): PhaseForecast {
  return {
    kind: 'prior',
    writtenAt: '2026-12-10T07:00:00Z',
    areas: [],
    files: [],
    sizeBand,
    durationBand: '>4h',
    outcome: 'done',
    risks: [],
    confidence: 0.5,
    postHoc: false,
    postHocReason: '',
    docHash: 'h',
  };
}

function phase(seq: number, sizeBand: string, ms: number | null, over: Partial<EpicPhase> = {}): EpicPhase {
  return {
    id: 100 + seq,
    seq,
    forecasts: [forecast(sizeBand)],
    runState: ms === null ? 'running' : 'done',
    runStartedAt: new Date(T0).toISOString(),
    runEndedAt: ms === null ? null : new Date(T0 + ms).toISOString(),
    ...over,
  } as unknown as EpicPhase;
}

describe('similarPhases', () => {
  it('three XL phases of 2h10m, 3h40m, 5h05m give median 3h40m', () => {
    const me = phase(13, 'XL', null);
    const plan = [
      phase(2, 'XL', 2 * H + 10 * M),
      phase(5, 'XL', 5 * H + 5 * M),
      phase(7, 'XL', 3 * H + 40 * M),
      phase(8, 'M', 40 * M),
      me,
    ];
    const got = similarPhases(me, plan, T0 + 34 * M);
    expect(got).not.toBeNull();
    expect(got?.band).toBe('XL');
    expect(got?.durationsMs).toEqual([2 * H + 10 * M, 3 * H + 40 * M, 5 * H + 5 * M]);
    expect(got?.medianMs).toBe(3 * H + 40 * M);
    expect(got?.thisMs).toBe(34 * M);
  });

  it('is null with fewer than two finished phases of the same band', () => {
    const me = phase(13, 'XL', null);
    expect(similarPhases(me, [phase(2, 'XL', 2 * H), phase(3, 'XL', null), phase(4, 'L', H), me], T0)).toBeNull();
  });

  it('is null when this phase has no forecast', () => {
    const me = phase(13, 'XL', null, { forecasts: [] });
    expect(similarPhases(me, [phase(2, 'XL', 2 * H), phase(3, 'XL', H), me], T0)).toBeNull();
  });

  it('the median of an even count is the mean of the middle two', () => {
    const me = phase(13, 'L', null);
    const got = similarPhases(me, [phase(1, 'L', 1 * H), phase(2, 'L', 3 * H), me], T0);
    expect(got?.medianMs).toBe(2 * H);
  });
});
