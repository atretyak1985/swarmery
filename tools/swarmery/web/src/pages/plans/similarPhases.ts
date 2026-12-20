// The Forecast tab's «Схожі фази раніше» card (plan 001 phase 13, mockup
// tab-forecast.png): how long the plan's other finished phases of this
// phase's size band took, their median, and where this phase stands. Pure —
// built from the epic DTO the page already holds (each phase's latest
// forecast band and its run's start/end), no fetch.

import type { EpicPhase } from '../../api/types';
import { forecastsOf } from './ForecastVsActual';

export interface SimilarPhases {
  /** The shared size band (the latest forecast's `sizeBand`). */
  band: string;
  /** The other finished phases' run durations, shortest first. */
  durationsMs: number[];
  medianMs: number;
  /** This phase's own run so far (to `now` while running); null if never run. */
  thisMs: number | null;
}

function bandOf(p: EpicPhase): string {
  return forecastsOf(p).at(-1)?.sizeBand ?? '';
}

function runMs(p: EpicPhase, now: number): number | null {
  if (p.runStartedAt === null || p.runStartedAt === undefined) return null;
  const start = Date.parse(p.runStartedAt);
  const end = p.runEndedAt === null || p.runEndedAt === undefined ? now : Date.parse(p.runEndedAt);
  if (Number.isNaN(start) || Number.isNaN(end)) return null;
  return Math.max(0, end - start);
}

function median(sorted: readonly number[]): number {
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 1 ? (sorted[mid] ?? 0) : ((sorted[mid - 1] ?? 0) + (sorted[mid] ?? 0)) / 2;
}

/** The plan's other phases whose latest forecast names the same size band and
 *  whose run finished (`runState: 'done'` with an end); null when this phase
 *  has no band, or fewer than two such phases exist — one data point is no
 *  comparison. */
export function similarPhases(phase: EpicPhase, planPhases: readonly EpicPhase[], now: number): SimilarPhases | null {
  const band = bandOf(phase);
  if (band === '') return null;
  const durationsMs = planPhases
    .filter((p) => p.id !== phase.id && bandOf(p) === band && p.runState === 'done' && p.runEndedAt != null)
    .flatMap((p) => {
      const ms = runMs(p, now);
      return ms === null ? [] : [ms];
    })
    .sort((a, b) => a - b);
  if (durationsMs.length < 2) return null;
  return { band, durationsMs, medianMs: median(durationsMs), thisMs: runMs(phase, now) };
}
