// The Runs tab's live run card (plan 001 phase 12, mockup artboard "Запуски" →
// «Запуск #N зараз»): the live session's tool calls counted per 2-minute
// bucket since the run started, and the evenly spaced time ticks the timeline
// card draws under its tracks. Pure — the session detail the dashboard already
// loads (`GET /api/sessions/{id}`) carries one `tool_call` event per call with
// its own timestamp, so no new endpoint is needed.

import type { Event } from '../../api/types';

export const ACTIVITY_BUCKET_MS = 120_000;

/** Tool calls per `bucketMs` bucket over `[startedAt, now]`, oldest first.
 *  Bucket i covers `[start + i·bucket, start + (i+1)·bucket)`; a run younger
 *  than one bucket still has one. Events before the start or after `now`, and
 *  every event that is not a tool call, are not counted. */
export function activityBuckets(
  events: readonly Pick<Event, 'ts' | 'type'>[],
  startedAt: string,
  now: number,
  bucketMs: number = ACTIVITY_BUCKET_MS,
): number[] {
  const start = new Date(startedAt).getTime();
  const n = Math.max(1, Math.ceil((now - start) / bucketMs));
  const buckets = Array.from({ length: n }, () => 0);
  for (const e of events) {
    if (e.type !== 'tool_call') continue;
    const at = new Date(e.ts).getTime();
    if (Number.isNaN(at) || at < start || at > now) continue;
    const i = Math.min(n - 1, Math.floor((at - start) / bucketMs));
    buckets[i] = (buckets[i] ?? 0) + 1;
  }
  return buckets;
}

/** `count` evenly spaced instants from `start` to `end`, both included. */
export function timeTicks(start: number, end: number, count: number): number[] {
  if (count <= 1) return [start];
  const step = (end - start) / (count - 1);
  return Array.from({ length: count }, (_, i) => Math.round(start + i * step));
}
