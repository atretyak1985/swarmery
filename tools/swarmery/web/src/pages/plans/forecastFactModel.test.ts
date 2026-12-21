import { describe, expect, it } from 'vitest';
import type { EpicPhase, PhaseForecast, Session } from '../../api/types';
import { areasFact, bandCap, confidenceCells, durationFact, runsSeconds } from './forecastFactModel';

const forecast = (over: Partial<PhaseForecast> = {}): PhaseForecast => ({
  kind: 'prior',
  writtenAt: '',
  areas: ['internal/store', 'internal/api', 'web/src'],
  files: [],
  sizeBand: 'XL',
  durationBand: '>4h',
  outcome: 'done',
  risks: [],
  confidence: 0.5,
  postHoc: false,
  postHocReason: '',
  docHash: '',
  ...over,
});

const phase = (detail: Record<string, unknown> | null = null): EpicPhase =>
  ({ surprise: detail === null ? null : { detail } }) as unknown as EpicPhase;

const run = (startedAt: string, endedAt: string | null): Session => ({ startedAt, endedAt }) as unknown as Session;

describe('runsSeconds', () => {
  it('is null without runs', () => {
    expect(runsSeconds([], 0)).toBeNull();
  });
  it('sums finished runs and counts a live one up to now', () => {
    const now = Date.parse('2026-12-20T10:30:00Z');
    const runs = [run('2026-12-20T09:00:00Z', '2026-12-20T09:10:00Z'), run('2026-12-20T10:00:00Z', null)];
    expect(runsSeconds(runs, now)).toBe(40 * 60);
  });
});

describe('durationFact', () => {
  it('reads 34 min against the 4h scale of a >4h band, never over', () => {
    const f = durationFact(forecast(), phase({ actualDurationS: 34 * 60 }), [], 0);
    expect(f.capLabel).toBe('4h');
    expect(f.ratio).toBeCloseTo(34 / 240);
    expect(f.over).toBe(false);
    expect(durationFact(forecast(), phase({ actualDurationS: 6 * 3600 }), [], 0).over).toBe(false);
  });
  it('flags a run past the cap of a bounded band', () => {
    const f = durationFact(forecast({ durationBand: '<30m' }), phase({ actualDurationS: 45 * 60 }), [], 0);
    expect(f.ratio).toBe(1);
    expect(f.over).toBe(true);
  });
  it('has no ratio for an unknown band or no runs', () => {
    expect(durationFact(forecast({ durationBand: 'soon' }), phase({ actualDurationS: 60 }), [], 0).ratio).toBe(0);
    expect(durationFact(forecast(), phase(), [], 0).actualS).toBeNull();
  });
});

describe('areasFact', () => {
  it('marks changed forecast areas and appends unplanned ones', () => {
    const f = areasFact(forecast(), phase({ actualAreas: ['internal/store', 'cmd/swarmery'] }));
    expect(f.changed).toBe(1);
    expect(f.total).toBe(3);
    expect(f.chips).toEqual([
      { area: 'internal/store', state: 'changed' },
      { area: 'internal/api', state: 'untouched' },
      { area: 'web/src', state: 'untouched' },
      { area: 'cmd/swarmery', state: 'unplanned' },
    ]);
  });
  it('has no changed count while the diff is unmeasured', () => {
    expect(areasFact(forecast(), phase()).changed).toBeNull();
  });
});

describe('confidenceCells', () => {
  it('fills cells by rounding and clamps', () => {
    expect(confidenceCells(0.5)).toBe(5);
    expect(confidenceCells(0.04)).toBe(0);
    expect(confidenceCells(1.4)).toBe(10);
  });
});

describe('bandCap', () => {
  it('reads every verbatim band shape', () => {
    expect(bandCap('<30m')).toEqual({ seconds: 1800, label: '30m', open: false });
    expect(bandCap('30-90m')).toEqual({ seconds: 5400, label: '90m', open: false });
    expect(bandCap('30m-90m')).toEqual({ seconds: 5400, label: '90m', open: false });
    expect(bandCap('90m-4h')).toEqual({ seconds: 14400, label: '4h', open: false });
    expect(bandCap('>4h')).toEqual({ seconds: 14400, label: '4h', open: true });
    expect(bandCap('soon')).toBeNull();
  });
});
