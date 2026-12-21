// The Runs tab's timeline strip (plan phase 4, SC-5): each run as a positioned
// bar over the phase's whole run span — [the first run's start, the last run's
// end, or now while one is still running]. Pure and built only from the
// sessions the page already loads (`phaseRuns`).

import type { Session } from '../../api/types';

export type RunTimelineTone = 'first' | 'continued' | 'done' | 'failed' | 'running';

export interface RunTimelineSegment {
  sessionUuid: string;
  leftPct: number;
  widthPct: number;
  label: string;
  tone: RunTimelineTone;
}

/** The fields a timeline segment is built from — a subset of `Session`, so
 *  tests need not construct a full one. */
export type TimelineRun = Pick<Session, 'sessionUuid' | 'startedAt' | 'endedAt' | 'status' | 'title'>;

function toneFor(run: TimelineRun, index: number, isLast: boolean): RunTimelineTone {
  if (run.endedAt === null) return 'running';
  if (run.status === 'killed') return 'failed';
  if (index === 0) return 'first';
  return isLast ? 'done' : 'continued';
}

/** Each run's `{ leftPct, widthPct, label, tone }` over `[runs[0].startedAt,
 *  the last run's end]` — a running run's end is `now`, so its bar always
 *  reaches the strip's right edge, and finished runs fill the strip instead of
 *  shrinking towards its left as time passes. Oldest first, matching `phaseRuns`. */
export function timeline(runs: readonly TimelineRun[], now: number): RunTimelineSegment[] {
  if (runs.length === 0) return [];
  const starts = runs.map((r) => new Date(r.startedAt).getTime());
  const ends = runs.map((r) => (r.endedAt === null ? now : new Date(r.endedAt).getTime()));
  const spanStart = Math.min(...starts);
  const spanEnd = Math.max(...ends);
  const span = Math.max(1, spanEnd - spanStart);
  return runs.map((r, i) => {
    const s = starts[i] ?? spanStart;
    const e = ends[i] ?? now;
    const leftPct = Math.min(100, Math.max(0, ((s - spanStart) / span) * 100));
    const widthPct = Math.min(100 - leftPct, Math.max(0.5, ((e - s) / span) * 100));
    return {
      sessionUuid: r.sessionUuid,
      leftPct,
      widthPct,
      label: r.title ?? r.sessionUuid.slice(0, 8),
      tone: toneFor(r, i, i === runs.length - 1),
    };
  });
}

/** What a phase run was launched to do, read from the opening of the daemon's
 *  own prompt (the session title): the stage prompts in internal/phaserun
 *  (roles.go, guardcheck.go) and the verifier's. null for anything else — the
 *  caller falls back to the title. */
export type RunRole = 'tests' | 'implement' | 'guard' | 'verify' | 'review';

export function runRole(title: string | null): RunRole | null {
  if (title === null) return null;
  const head = title.trimStart().slice(0, 160);
  if (/independent TEST WRITER/.test(head)) return 'tests';
  if (head.startsWith('You are executing ONE phase')) return 'implement'; // i18n-ignore — the daemon's prompt opening, matched
  if (head.startsWith('GUARD CHECK')) return 'guard'; // i18n-ignore — the daemon's prompt opening, matched
  if (/read-only verification agent/i.test(head)) return 'verify';
  if (/^You are (an? )?(independent |fresh )?(code )?review/i.test(head)) return 'review';
  return null;
}
