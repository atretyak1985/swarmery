// @vitest-environment jsdom
//
// resourcesModel: the meter splits (CPU/RAM/swap/disk), their thresholds, the
// Swarmery breakdown totals, the top-5 other processes and the Spotlight hint.

import { describe, expect, it } from 'vitest';
import type { HostUsage, OtherGroup, SwarmeryUsage } from '../../api/systemResources';
import {
  cpuMeter,
  cpuTone,
  diskMeter,
  fmtPct1,
  freeTone,
  hasSpotlightHint,
  historySeries,
  ramMeter,
  swapMeter,
  swarmeryRows,
  swarmeryTotals,
  topOther,
} from './resourcesModel';

function host(overrides: Partial<HostUsage> = {}): HostUsage {
  return {
    numCpu: 10,
    load: [1.2, 1.5, 1.4],
    cpuBusyPct: 23.5,
    ram: { totalMb: 32768, availMb: 18000, usedMb: 14768 },
    swap: { usedMb: 0, totalMb: 2048 },
    disk: { freeMb: 200_000, totalMb: 500_000 },
    ...overrides,
  };
}

describe('cpuTone', () => {
  it('is ok under NumCPU, amber above it, red above 1.5x', () => {
    expect(cpuTone(5, 10)).toBe('ok');
    expect(cpuTone(11, 10)).toBe('amber');
    expect(cpuTone(16, 10)).toBe('red');
  });
  it('never divides by zero cores', () => {
    expect(cpuTone(1, 0)).toBe('ok');
  });
});

describe('freeTone', () => {
  it('is ok at or above 20%, amber below it, red below 10%', () => {
    expect(freeTone(25)).toBe('ok');
    expect(freeTone(15)).toBe('amber');
    expect(freeTone(5)).toBe('red');
  });
});

describe('cpuMeter', () => {
  it('splits busy% into swarmery vs other, free is the rest', () => {
    // swarmeryCpuPct is a raw per-core-sum (ps convention): 42 / numCpu(10) = 4.2 machine-share.
    const m = cpuMeter(host(), 42);
    expect(m.valuePct).toBe(23.5);
    expect(m.swarmeryPct).toBe(4.2);
    expect(m.otherPct).toBeCloseTo(19.3, 5);
    expect(m.freePct).toBeCloseTo(76.5, 5);
    expect(m.tone).toBe('ok'); // load1 1.2 is well under numCpu 10
  });
  it('tone follows load, not the busy split', () => {
    const m = cpuMeter(host({ load: [12, 12, 12] }), 42);
    expect(m.tone).toBe('amber');
  });
  it('clamps swarmery share to the busy total', () => {
    const m = cpuMeter(host({ cpuBusyPct: 3 }), 100);
    expect(m.swarmeryPct).toBe(3);
    expect(m.otherPct).toBe(0);
  });
  it('normalizes a per-core-sum swarmery total by numCpu before comparing', () => {
    // 374% across cores on a 10-core box is a 37.4% machine share, well under a 34.3% busy host.
    const m = cpuMeter(host({ cpuBusyPct: 34.3, numCpu: 10 }), 374);
    expect(m.swarmeryPct).toBeCloseTo(34.3, 5);
    expect(m.otherPct).toBe(0);
  });
  it('never divides by zero cores', () => {
    const m = cpuMeter(host({ cpuBusyPct: 50, numCpu: 0 }), 20);
    expect(m.swarmeryPct).toBe(20);
    expect(m.otherPct).toBe(30);
  });
});

describe('ramMeter', () => {
  it('splits used% into swarmery vs other, free from availMb', () => {
    const m = ramMeter(host(), 180);
    expect(m.valuePct).toBeCloseTo((14768 / 32768) * 100, 5);
    expect(m.swarmeryPct).toBeCloseTo((180 / 32768) * 100, 5);
    expect(m.freePct).toBeCloseTo((18000 / 32768) * 100, 5);
    expect(m.tone).toBe('ok');
  });
  it('is amber under 20% free, red under 10%', () => {
    expect(ramMeter(host({ ram: { totalMb: 1000, availMb: 150, usedMb: 850 } }), 0).tone).toBe('amber');
    expect(ramMeter(host({ ram: { totalMb: 1000, availMb: 50, usedMb: 950 } }), 0).tone).toBe('red');
  });
  it('handles a zero-total host without dividing by zero', () => {
    const m = ramMeter(host({ ram: { totalMb: 0, availMb: 0, usedMb: 0 } }), 0);
    expect(m.freePct).toBe(100);
  });
});

describe('swapMeter', () => {
  it('reads no swap as free and ok', () => {
    const m = swapMeter(host());
    expect(m.valuePct).toBe(0);
    expect(m.tone).toBe('ok');
  });
  it('flags any swap use as amber, all of it "other"', () => {
    const m = swapMeter(host({ swap: { usedMb: 512, totalMb: 2048 } }));
    expect(m.swarmeryPct).toBe(0);
    expect(m.otherPct).toBe(25);
    expect(m.tone).toBe('amber');
  });
});

describe('diskMeter', () => {
  it('splits used space into swarmery storage vs other', () => {
    const m = diskMeter(host(), { dbMb: 120, walMb: 2, worktreesMb: 900, worktreesSampledAt: '2026-01-01T00:00:00Z' });
    const usedMb = 500_000 - 200_000;
    expect(m.swarmeryPct).toBeCloseTo((1022 / 500_000) * 100, 5);
    expect(m.otherPct).toBeCloseTo(((usedMb - 1022) / 500_000) * 100, 5);
    expect(m.freePct).toBeCloseTo((200_000 / 500_000) * 100, 5);
  });
  it('treats null storage as nothing attributed to swarmery yet', () => {
    const m = diskMeter(host(), null);
    expect(m.swarmeryPct).toBe(0);
  });
});

const SWARMERY: SwarmeryUsage = {
  daemon: { cpuPct: 4.2, rssMb: 180 },
  sessions: [
    { uuid: 'u1', kind: 'phase', cpuPct: 10, rssMb: 300, procs: 3, workers: 2 },
    { uuid: 'u2', kind: '', cpuPct: 1, rssMb: 50, procs: 1, workers: 0 },
  ],
  totals: { cpuPct: 15.2, rssMb: 530 },
  storage: { dbMb: 120, walMb: 2, worktreesMb: 900, worktreesSampledAt: '' },
  pool: null,
};

describe('swarmeryRows / swarmeryTotals', () => {
  it('lists the daemon then every session, label falling back to the uuid', () => {
    const rows = swarmeryRows(SWARMERY);
    expect(rows.map((r) => r.label)).toEqual(['', 'phase', 'u2']);
    expect(rows[1]?.uuid).toBe('u1');
  });
  it('sums procs (daemon + sessions) and workers (sessions only)', () => {
    const totals = swarmeryTotals(SWARMERY);
    expect(totals.procs).toBe(1 + 3 + 1);
    expect(totals.workers).toBe(2);
    expect(totals.cpuPct).toBe(15.2);
    expect(totals.rssMb).toBe(530);
  });
});

const OTHER: OtherGroup[] = [
  { name: 'chrome', count: 12, cpuPct: 40, rssMb: 2000 },
  { name: 'mdworker_shared', count: 2, cpuPct: 90, rssMb: 300 },
  { name: 'node', count: 3, cpuPct: 5, rssMb: 400 },
  { name: 'a', count: 1, cpuPct: 1, rssMb: 1 },
  { name: 'b', count: 1, cpuPct: 2, rssMb: 1 },
  { name: 'c', count: 1, cpuPct: 3, rssMb: 1 },
];

describe('topOther / hasSpotlightHint', () => {
  it('keeps at most 5, worst CPU first', () => {
    const top = topOther(OTHER);
    expect(top).toHaveLength(5);
    expect(top[0]?.name).toBe('mdworker_shared');
    expect(top.map((g) => g.name)).not.toContain('a');
  });
  it('flags an mdworker group even outside the top 5', () => {
    const buried = [...OTHER.filter((g) => g.name !== 'mdworker_shared'), { name: 'mdworker64', count: 1, cpuPct: 0.1, rssMb: 1 }];
    expect(hasSpotlightHint(buried)).toBe(true);
    expect(hasSpotlightHint(OTHER.filter((g) => g.name !== 'mdworker_shared'))).toBe(false);
  });
});

describe('historySeries / fmtPct1', () => {
  it('reads one field across the history, oldest first', () => {
    const history = [
      { at: 't1', load1: 1, cpuBusyPct: 10, ramAvailMb: 100, swarmeryCpuPct: 1, swarmeryRssMb: 50 },
      { at: 't2', load1: 2, cpuBusyPct: 20, ramAvailMb: 90, swarmeryCpuPct: 2, swarmeryRssMb: 55 },
    ];
    expect(historySeries(history, 'load1')).toEqual([1, 2]);
    expect(historySeries(history, 'ramAvailMb')).toEqual([100, 90]);
  });
  it('formats one decimal with a percent sign', () => {
    expect(fmtPct1(23.456)).toBe('23.5 %');
    expect(fmtPct1(0)).toBe('0.0 %');
  });
});
