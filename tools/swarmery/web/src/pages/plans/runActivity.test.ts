// The live run card's activity histogram (plan 001 phase 12, mockup artboard
// "Запуски" → «Запуск #N зараз»): tool calls of the live session counted per
// 2-minute bucket since the run started.

import { describe, expect, it } from 'vitest';
import type { Event } from '../../api/types';
import { activityBuckets, timeTicks } from './runActivity';

const START = Date.parse('2026-12-20T08:35:00Z');
const MIN = 60_000;

function call(atMin: number, type: Event['type'] = 'tool_call'): Pick<Event, 'ts' | 'type'> {
  return { ts: new Date(START + atMin * MIN).toISOString(), type };
}

describe('activityBuckets', () => {
  it('13 tool calls over 26 minutes give 13 buckets with the right counts', () => {
    // Bucket i covers [2i, 2i+2) minutes; the counts are chosen per bucket.
    const counts = [1, 2, 3, 1, 0, 4, 2, 0, 0, 0, 0, 0, 0];
    expect(counts.reduce((a, b) => a + b, 0)).toBe(13);
    const events: Pick<Event, 'ts' | 'type'>[] = [];
    counts.forEach((n, i) => {
      for (let k = 0; k < n; k += 1) events.push(call(2 * i + 0.25 + k * 0.3));
    });
    const buckets = activityBuckets(events, new Date(START).toISOString(), START + 26 * MIN);
    expect(buckets).toHaveLength(13);
    expect(buckets).toEqual(counts);
  });

  it('counts only tool calls, and ignores events before the start or after now', () => {
    const events = [call(1), call(1, 'user_prompt' as Event['type']), call(-3), call(9), call(1.5, 'file_change')];
    const buckets = activityBuckets(events, new Date(START).toISOString(), START + 4 * MIN);
    expect(buckets).toEqual([1, 0]);
  });

  it('a run younger than one bucket still has one bucket', () => {
    expect(activityBuckets([call(0.5)], new Date(START).toISOString(), START + 30_000)).toEqual([1]);
  });
});

describe('timeTicks', () => {
  it('gives five evenly spaced instants from start to end', () => {
    expect(timeTicks(0, 40 * MIN, 5)).toEqual([0, 10 * MIN, 20 * MIN, 30 * MIN, 40 * MIN]);
  });
});
