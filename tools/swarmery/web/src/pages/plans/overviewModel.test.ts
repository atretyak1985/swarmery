// overviewModel's pure logic (plan phase 10 — overview-blocks).

import { describe, expect, it } from 'vitest';
import type { EpicPhase, PhaseForecast } from '../../api/types';
import {
  confidenceSegments,
  durationBar,
  elapsedMinutesOf,
  phaseScChips,
  runRole,
  runRows,
  zoneChips,
} from './overviewModel';

const NOW = Date.parse('2026-12-20T09:00:00Z');

function forecast(over: Partial<PhaseForecast> = {}): PhaseForecast {
  return {
    kind: 'prior',
    writtenAt: '',
    areas: [],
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
  } as PhaseForecast;
}

function phase(over: Partial<EpicPhase> = {}): EpicPhase {
  return {
    id: 1,
    seq: 1,
    forecasts: [],
    tddMode: 'off',
    testWriter: null,
    ...over,
  } as unknown as EpicPhase;
}

describe('durationBar', () => {
  it('34 min of >4h is 14 %', () => {
    const runs = [{ startedAt: new Date(NOW - 34 * 60_000).toISOString(), endedAt: null }];
    const bar = durationBar(phase({ forecasts: [forecast({ durationBand: '>4h' })] }), runs, NOW);
    expect(bar).not.toBeNull();
    expect(bar?.elapsedMinutes).toBe(34);
    expect(bar?.pct).toBe(14);
  });

  it('is null when the phase has no forecast', () => {
    expect(durationBar(phase(), [], NOW)).toBeNull();
  });

  it('caps at 100 % past the band upper bound', () => {
    const runs = [{ startedAt: new Date(NOW - 500 * 60_000).toISOString(), endedAt: null }];
    const bar = durationBar(phase({ forecasts: [forecast({ durationBand: '>4h' })] }), runs, NOW);
    expect(bar?.pct).toBe(100);
  });
});

describe('elapsedMinutesOf', () => {
  it('sums every run, a running run counting to now', () => {
    const runs = [
      { startedAt: new Date(NOW - 20 * 60_000).toISOString(), endedAt: new Date(NOW - 15 * 60_000).toISOString() },
      { startedAt: new Date(NOW - 10 * 60_000).toISOString(), endedAt: null },
    ];
    expect(elapsedMinutesOf(runs, NOW)).toBe(15);
  });
});

describe('confidenceSegments', () => {
  it('0.5 gives 5 filled of 10', () => {
    const segs = confidenceSegments(0.5);
    expect(segs).toHaveLength(10);
    expect(segs.filter(Boolean)).toHaveLength(5);
    expect(segs).toEqual([true, true, true, true, true, false, false, false, false, false]);
  });

  it('fills none for a null confidence', () => {
    expect(confidenceSegments(null).filter(Boolean)).toHaveLength(0);
  });
});

describe('zoneChips', () => {
  it('2 changed of 6', () => {
    const chips = zoneChips({ areas: ['a', 'b', 'c', 'd', 'e', 'f'] }, ['b', 'e']);
    expect(chips).toHaveLength(6);
    expect(chips.filter((c) => c.changed)).toHaveLength(2);
  });

  it('is empty without a forecast', () => {
    expect(zoneChips(null, null)).toEqual([]);
  });
});

describe('phaseScChips', () => {
  it('keeps only criteria this phase covers, with a short label', () => {
    const epic = {
      spec: {
        criteria: [
          { cid: 'SC-15', text: 'old plan links still resolve', done: false, coveredBy: [2] },
          { cid: 'SC-16', text: 'daemon starts without a workspace root', done: false, coveredBy: [1] },
        ],
        covered: 1,
        total: 2,
        unknownRefs: [],
      },
    };
    const chips = phaseScChips(epic, { seq: 1 });
    expect(chips).toEqual([{ cid: 'SC-16', short: 'daemon starts without' }]);
  });
});

describe('runRole', () => {
  it('names the first run of a TDD phase "test-first"', () => {
    const p = phase({ tddMode: 'on', testWriter: { state: 'done', commit: 'abc123', reason: '' } });
    expect(runRole(0, p)).toBe('#1 test-first');
  });

  it('names every other run "implementation"', () => {
    const p = phase({ tddMode: 'on', testWriter: { state: 'done', commit: 'abc123', reason: '' } });
    expect(runRole(1, p)).toBe('#2 implementation');
  });

  it('names every run "implementation" outside TDD', () => {
    expect(runRole(0, phase())).toBe('#1 implementation');
  });
});

describe('runRows', () => {
  it('positions each run on the shared time axis with a role label and meta text', () => {
    const runs = [
      {
        sessionUuid: 'a',
        startedAt: new Date(NOW - 20 * 60_000).toISOString(),
        endedAt: new Date(NOW - 14 * 60_000).toISOString(),
        status: 'completed' as const,
        title: null,
        costUsd: 0.4,
      },
      {
        sessionUuid: 'b',
        startedAt: new Date(NOW - 10 * 60_000).toISOString(),
        endedAt: null,
        status: 'active' as const,
        title: null,
        costUsd: 1.8,
      },
    ];
    const rows = runRows(runs, phase(), NOW);
    expect(rows).toHaveLength(2);
    expect(rows[0]?.label).toBe('#1 implementation');
    expect(rows[0]?.metaText).toBe('6m · $0.40 · ✓');
    expect(rows[1]?.metaText).toBe('10m · $1.80 · running');
    expect(rows[1]?.leftPct).toBeGreaterThan(0);
    expect(rows[1]?.widthPct).toBeGreaterThan(0);
  });
});
