// The numbers behind the Overview's «Прогноз і факт» card: how much of the
// forecast duration band the phase has used, how confident the forecast was,
// and which forecast areas the run actually changed. Pure, so the card stays a
// thin render and the rules are unit-tested.

import type { EpicPhase, PhaseForecast, Session } from '../../api/types';

const UNIT_S: Record<string, number> = { m: 60, h: 3600 };

/** The scale of a duration band, read leniently because bands are verbatim
 * ("30-90m", "30m-90m", "<30m", "90m-4h", ">4h"): its upper edge, or for an
 * open `>X` band its floor. null for a band with no readable edge. */
export function bandCap(band: string): { seconds: number; label: string; open: boolean } | null {
  const b = band.replace(/\s+/g, '').toLowerCase();
  const open = b.startsWith('>');
  const m = /(\d+(?:\.\d+)?)([mh])$/.exec(b);
  if (m === null) return null;
  const n = Number(m[1]);
  const unit = m[2] ?? 'm';
  return { seconds: n * (UNIT_S[unit] ?? 60), label: `${m[1] ?? ''}${unit}`, open };
}

export interface DurationFact {
  /** Seconds spent so far; null when no run has started. */
  actualS: number | null;
  /** The band verbatim ("" when the forecast names none). */
  band: string;
  /** The band's cap label; "" for an unrecognised or missing band. */
  capLabel: string;
  /** 0..1 of the cap used; 0 without a cap or without runs. */
  ratio: number;
  /** Past the cap of a band that has one — the forecast was too short. */
  over: boolean;
}

export interface AreaChip {
  area: string;
  state: 'changed' | 'untouched' | 'unplanned';
}

export interface AreasFact {
  chips: AreaChip[];
  /** Forecast areas the run changed; null while the diff is unmeasured. */
  changed: number | null;
  total: number;
}

/** Wall-clock seconds across the phase's runs, a live one counted up to now. */
export function runsSeconds(runs: readonly Session[], now: number): number | null {
  if (runs.length === 0) return null;
  let ms = 0;
  for (const r of runs) {
    const start = Date.parse(r.startedAt);
    const end = r.endedAt === null ? now : Date.parse(r.endedAt);
    if (!Number.isNaN(start) && !Number.isNaN(end)) ms += Math.max(0, end - start);
  }
  return Math.round(ms / 1000);
}

export function durationFact(forecast: PhaseForecast, phase: EpicPhase, runs: readonly Session[], now: number): DurationFact {
  const measured = phase.surprise?.detail.actualDurationS ?? null;
  const actualS = measured ?? runsSeconds(runs, now);
  const band = forecast.durationBand;
  const cap = bandCap(band);
  const capLabel = cap?.label ?? '';
  if (cap === null || actualS === null) return { actualS, band, capLabel, ratio: 0, over: false };
  return {
    actualS,
    band,
    capLabel,
    ratio: Math.min(1, actualS / cap.seconds),
    over: !cap.open && actualS > cap.seconds,
  };
}

/** Forecast areas first (changed ones marked), then areas the run changed
 * that the forecast never named. */
export function areasFact(forecast: PhaseForecast, phase: EpicPhase): AreasFact {
  const d = phase.surprise?.detail;
  const actual = d?.actualAreas ?? null;
  const touched = new Set(actual ?? []);
  const forecastSet = new Set(forecast.areas);
  const chips: AreaChip[] = forecast.areas.map((area) => ({
    area,
    state: touched.has(area) ? 'changed' : 'untouched',
  }));
  for (const area of actual ?? []) {
    if (!forecastSet.has(area)) chips.push({ area, state: 'unplanned' });
  }
  return {
    chips,
    changed: actual === null ? null : forecast.areas.filter((a) => touched.has(a)).length,
    total: forecast.areas.length,
  };
}

/** How many of `segments` cells a 0..1 confidence fills. */
export function confidenceCells(confidence: number, segments = 10): number {
  return Math.max(0, Math.min(segments, Math.round(confidence * segments)));
}

/** How long this plan's other finished phases forecast at the same size band
 *  actually took (seconds, ascending) — the «similar phases» strip. */
export function similarDurations(phase: EpicPhase, forecast: PhaseForecast, planPhases: readonly EpicPhase[]): number[] {
  if (forecast.sizeBand === '') return [];
  return planPhases
    .filter((p) => p.id !== phase.id)
    .flatMap((p) => {
      const f = (p.forecasts ?? []).at(-1);
      const s = p.surprise?.detail.actualDurationS ?? null;
      return f !== undefined && f.sizeBand === forecast.sizeBand && s !== null ? [s] : [];
    })
    .sort((a, b) => a - b);
}

export function medianOf(values: readonly number[]): number {
  if (values.length === 0) return 0;
  const s = [...values].sort((a, b) => a - b);
  const mid = Math.floor(s.length / 2);
  return s.length % 2 === 1 ? (s[mid] ?? 0) : ((s[mid - 1] ?? 0) + (s[mid] ?? 0)) / 2;
}
