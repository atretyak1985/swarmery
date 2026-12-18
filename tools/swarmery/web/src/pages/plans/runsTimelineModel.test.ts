import { describe, expect, it } from 'vitest';
import { timeline, type TimelineRun } from './runsTimelineModel';

const run = (over: Partial<TimelineRun>): TimelineRun => ({
  sessionUuid: 'u-0',
  startedAt: '2026-12-01T10:00:00Z',
  endedAt: '2026-12-01T10:10:00Z',
  status: 'completed',
  title: null,
  ...over,
});

describe('timeline', () => {
  it('positions three finished runs within the strip, each ending before the next starts', () => {
    const runs = [
      run({ sessionUuid: 'u-1', startedAt: '2026-12-01T10:00:00Z', endedAt: '2026-12-01T10:10:00Z' }),
      run({ sessionUuid: 'u-2', startedAt: '2026-12-01T10:20:00Z', endedAt: '2026-12-01T10:30:00Z' }),
      run({ sessionUuid: 'u-3', startedAt: '2026-12-01T10:40:00Z', endedAt: '2026-12-01T10:50:00Z' }),
    ];
    const now = new Date('2026-12-01T11:00:00Z').getTime();
    const segs = timeline(runs, now);
    expect(segs).toHaveLength(3);
    for (const s of segs) {
      expect(s.leftPct).toBeGreaterThanOrEqual(0);
      expect(s.leftPct + s.widthPct).toBeLessThanOrEqual(100);
    }
    // oldest first, strictly left to right
    expect(segs[0]?.leftPct).toBeLessThan(segs[1]?.leftPct ?? 0);
    expect(segs[1]?.leftPct).toBeLessThan(segs[2]?.leftPct ?? 0);
  });

  it("a running run's bar reaches the strip's right edge (ends at now)", () => {
    const runs = [
      run({ sessionUuid: 'u-1', startedAt: '2026-12-01T10:00:00Z', endedAt: '2026-12-01T10:10:00Z' }),
      run({ sessionUuid: 'u-2', startedAt: '2026-12-01T10:20:00Z', endedAt: null, status: 'active' }),
    ];
    const now = new Date('2026-12-01T10:40:00Z').getTime();
    const segs = timeline(runs, now);
    const running = segs[1];
    expect(running).toBeDefined();
    expect(running?.tone).toBe('running');
    expect(running !== undefined && running.leftPct + running.widthPct).toBeCloseTo(100, 5);
  });

  it('empty runs produce an empty timeline', () => {
    expect(timeline([], Date.now())).toEqual([]);
  });

  it('a killed run is tagged failed, the first run tagged first, the last finished run tagged done', () => {
    const runs = [
      run({ sessionUuid: 'u-1', startedAt: '2026-12-01T10:00:00Z', endedAt: '2026-12-01T10:05:00Z', status: 'killed' }),
      run({ sessionUuid: 'u-2', startedAt: '2026-12-01T10:10:00Z', endedAt: '2026-12-01T10:20:00Z' }),
    ];
    const segs = timeline(runs, new Date('2026-12-01T10:30:00Z').getTime());
    expect(segs[0]?.tone).toBe('failed');
    expect(segs[1]?.tone).toBe('done');
  });
});
