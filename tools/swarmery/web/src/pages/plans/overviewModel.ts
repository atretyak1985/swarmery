// The Overview tab's pure logic (plan phase 10 — overview-blocks, mockup
// artboard "Огляд"): the forecast-vs-actual aside's duration bar and
// confidence/zone chips, and the runs mini-timeline's per-row role label and
// bar position (shared with the Runs tab's own timeline strip,
// runsTimelineModel.timeline).

import { t } from '@lingui/core/macro';
import type { Epic, EpicPhase, PhaseForecast, Session, SpecCriterion } from '../../api/types';
import { fmtCost } from '../../lib/format';
import { compactSpan } from '../../lib/sessionsView';
import { forecastsOf } from './ForecastVsActual';
import { timeline, type RunTimelineTone, type TimelineRun } from './runsTimelineModel';

/** The upper bound (minutes) a duration band's bar is drawn against — the
 *  open-ended `>4h` band is capped at its own floor, since it names no
 *  ceiling of its own. */
const BAND_UPPER_MINUTES: Record<string, number> = {
  '<30m': 30,
  '30-90m': 90,
  '90m-4h': 240,
  '>4h': 240,
};

export interface DurationBar {
  elapsedMinutes: number;
  band: string;
  upperMinutes: number;
  /** 0..100, rounded; never over 100 even past the band's upper bound. */
  pct: number;
}

/** Total minutes across every run, a running run counting up to `now`. */
export function elapsedMinutesOf(runs: readonly Pick<TimelineRun, 'startedAt' | 'endedAt'>[], now: number): number {
  const ms = runs.reduce((sum, r) => {
    const end = r.endedAt === null ? now : new Date(r.endedAt).getTime();
    return sum + Math.max(0, end - new Date(r.startedAt).getTime());
  }, 0);
  return Math.round(ms / 60_000);
}

/** The duration row's bar: `null` when the phase's latest forecast named no
 *  (or an unrecognised) duration band — the aside then says so in one line
 *  instead of drawing an empty bar. */
export function durationBar(
  phase: Pick<EpicPhase, 'forecasts'>,
  runs: readonly Pick<TimelineRun, 'startedAt' | 'endedAt'>[],
  now: number,
): DurationBar | null {
  const forecast = forecastsOf(phase as EpicPhase).at(-1) ?? null;
  if (forecast === null) return null;
  const upperMinutes = BAND_UPPER_MINUTES[forecast.durationBand];
  if (upperMinutes === undefined) return null;
  const elapsedMinutes = elapsedMinutesOf(runs, now);
  const pct = Math.min(100, Math.round((elapsedMinutes / upperMinutes) * 100));
  return { elapsedMinutes, band: forecast.durationBand, upperMinutes, pct };
}

/** Ten segments, `round(conf * 10)` filled from the left; `null` confidence
 *  fills none. */
export function confidenceSegments(conf: number | null): boolean[] {
  const filled = conf === null ? 0 : Math.max(0, Math.min(10, Math.round(conf * 10)));
  return Array.from({ length: 10 }, (_, i) => i < filled);
}

export interface ZoneChip {
  name: string;
  /** Whether the run's actual areas touched this forecast area. */
  changed: boolean;
}

/** One chip per forecast area, marked changed when the run's actual areas
 *  (`null` while unmeasured) include it. `null` forecast is no areas at all. */
export function zoneChips(
  forecast: Pick<PhaseForecast, 'areas'> | null,
  actualAreas: readonly string[] | null,
): ZoneChip[] {
  const areas = forecast?.areas ?? [];
  const actual = new Set(actualAreas ?? []);
  return areas.map((name) => ({ name, changed: actual.has(name) }));
}

/** The spec chips under the goal card: every `SC-n` the phase's `**Covers:**`
 *  line declares, with a short label from the spec's own text — computed
 *  server-side (`epic.spec.criteria[].coveredBy`), so this reads the epic DTO
 *  rather than re-parsing the doc. */
export function phaseScChips(
  epic: Pick<Epic, 'spec'>,
  phase: Pick<EpicPhase, 'seq'>,
): { cid: string; short: string }[] {
  const criteria = (epic.spec?.criteria ?? []) as SpecCriterion[];
  return criteria
    .filter((c) => c.coveredBy.includes(phase.seq))
    .map((c) => ({ cid: c.cid, short: c.text.trim().split(/\s+/).slice(0, 3).join(' ') }));
}

/** A run row's label: the attempt's numbered role when the daemon's own
 *  fields say which stage it was (the TDD test-writer stage left a red
 *  commit, so the FIRST run of a TDD phase is read as "test-first"; every
 *  other run is "implementation" — no field distinguishes a verifier or
 *  review fix round from a continued implementation run today), else a plain
 *  numbered run. */
export function runRole(index: number, phase: Pick<EpicPhase, 'tddMode' | 'testWriter'>): string {
  const n = index + 1;
  if (index === 0 && phase.tddMode === 'on' && (phase.testWriter?.commit ?? '') !== '') {
    return t`#${n} test-first`;
  }
  return t`#${n} implementation`;
}

function outcomeText(tone: RunTimelineTone): string {
  switch (tone) {
    case 'first':
    case 'done':
      return '✓'; // i18n-ignore — same glyph in every locale
    case 'failed':
      return '✗'; // i18n-ignore — same glyph in every locale
    case 'continued':
      return t`continued`;
    case 'running':
      return t`running`;
  }
}

export interface OverviewRunRow {
  sessionUuid: string;
  label: string;
  metaText: string;
  leftPct: number;
  widthPct: number;
  /** The run's timeline tone — the bar's colour, as on the Runs tab. */
  tone: RunTimelineTone;
}

export type OverviewRun = Pick<Session, 'sessionUuid' | 'startedAt' | 'endedAt' | 'status' | 'title' | 'costUsd'>;

/** Each run, oldest first, as a row: its role label, "6m · $0.40 · ✓" meta,
 *  and its bar position over the shared time axis (runsTimelineModel.timeline
 *  — the same positions the Runs tab's own strip, and phase 12's, draw). */
export function runRows(
  runs: readonly OverviewRun[],
  phase: Pick<EpicPhase, 'tddMode' | 'testWriter'>,
  now: number,
): OverviewRunRow[] {
  const segs = timeline(runs, now);
  return runs.map((r, i) => {
    const seg = segs[i];
    const end = r.endedAt === null ? now : new Date(r.endedAt).getTime();
    const ms = Math.max(0, end - new Date(r.startedAt).getTime());
    return {
      sessionUuid: r.sessionUuid,
      label: runRole(i, phase),
      metaText: `${compactSpan(ms)} · ${fmtCost(r.costUsd ?? null)} · ${seg === undefined ? '' : outcomeText(seg.tone)}`,
      leftPct: seg?.leftPct ?? 0,
      widthPct: seg?.widthPct ?? 0,
      tone: seg?.tone ?? 'continued',
    };
  });
}
