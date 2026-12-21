// The Overview side column's «Прогноз і факт» card (mockup artboard "Огляд"):
// duration used against the forecast band, the forecast's confidence as ten
// cells, the forecast areas marked changed or not, and the forecast's risks.
// The full forecast-vs-actual table stays on the Forecast tab, one click away.

import { useLingui } from '@lingui/react/macro';
import type { EpicPhase, Session } from '../../api/types';
import { TruncatedText } from '../../components/TruncatedText';
import { forecastsOf } from './ForecastVsActual';
import { areasFact, confidenceCells, durationFact, type AreaChip } from './forecastFactModel';
import type { PhaseTab } from './PhasePanel';
import { phaseRuns } from './phaseLedgerModel';
import { PhaseSection } from './PhaseSection';

const CONFIDENCE_SEGMENTS = Array.from({ length: 10 }, (_, i) => i);

const CHIP_CLASS: Record<AreaChip['state'], string> = {
  changed: 'border-green/50 bg-green/10 text-green',
  untouched: 'border-line-strong text-ink-dim',
  unplanned: 'border-amber/50 bg-amber/10 text-amber',
};

const LABEL = 'font-mono text-[13px] text-ink-dim';
const VALUE = 'font-mono text-[14px] font-semibold text-ink';

export function ForecastFactCard({
  phase,
  sessions,
  now,
  onTab,
}: {
  phase: EpicPhase;
  sessions: readonly Session[] | null;
  now: number;
  onTab: (tab: PhaseTab) => void;
}): JSX.Element | null {
  const { t } = useLingui();
  const forecast = forecastsOf(phase).at(-1) ?? null;
  if (forecast === null) return null;

  const fmtDur = (s: number): string => {
    const min = Math.floor(s / 60);
    if (min < 60) return t`${min} min`;
    const h = Math.floor(min / 60);
    const rest = String(min % 60).padStart(2, '0');
    return t`${h} h ${rest} min`;
  };

  const duration = durationFact(forecast, phase, phaseRuns(sessions, phase.id), now);
  const areas = areasFact(forecast, phase);
  const dash = '—'; // i18n-ignore — same glyph in every locale
  const durationValue =
    duration.band === ''
      ? duration.actualS === null
        ? dash
        : fmtDur(duration.actualS)
      : t`${duration.actualS === null ? dash : fmtDur(duration.actualS)} of ${duration.band}`;
  const durationFoot = [
    ...(duration.capLabel !== '' ? [t`forecast ${duration.capLabel}`] : []),
    ...(forecast.sizeBand !== '' ? [t`size ${forecast.sizeBand}`] : []),
  ].join(' · ');

  return (
    <PhaseSection title={t`Forecast and actual`}>
      <div data-forecast-fact="duration" className="flex flex-col gap-2">
        <div className="flex items-baseline justify-between gap-3">
          <span className={LABEL}>{t`duration`}</span>
          <span className={VALUE}>{durationValue}</span>
        </div>
        <span
          role="meter"
          aria-label={t`duration used of the forecast`}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(duration.ratio * 100)}
          className="relative block h-[10px] w-full overflow-hidden rounded-full bg-surface2"
        >
          <span
            className={`absolute inset-y-0 left-0 rounded-full ${duration.over ? 'bg-amber' : 'bg-green'}`}
            style={{ width: `${String(duration.ratio * 100)}%` }}
          />
        </span>
        <div className="flex items-baseline justify-between gap-3 font-mono text-[12px] text-ink-faint">
          <span>0</span>
          <span>{durationFoot}</span>
        </div>
      </div>

      {forecast.confidence !== null && (
        <div data-forecast-fact="confidence" className="flex flex-col gap-2">
          <div className="flex items-baseline justify-between gap-3">
            <span className={LABEL}>{t`forecast confidence`}</span>
            <span className={VALUE}>{forecast.confidence.toFixed(2)}</span>
          </div>
          <div aria-hidden="true" className="grid grid-cols-10 gap-1">
            {CONFIDENCE_SEGMENTS.map((i) => (
              <span
                key={i}
                data-filled={i < confidenceCells(forecast.confidence ?? 0) ? '' : undefined}
                className={`block h-[8px] rounded-sm ${
                  i < confidenceCells(forecast.confidence ?? 0) ? 'bg-amber' : 'bg-surface2'
                }`}
              />
            ))}
          </div>
        </div>
      )}

      {areas.chips.length > 0 && (
        <div data-forecast-fact="areas" className="flex flex-col gap-2">
          <span className={LABEL}>
            {areas.changed === null ? t`areas` : t`areas · changed ${areas.changed} of ${areas.total}`}
          </span>
          <ul className="flex flex-wrap gap-2">
            {areas.chips.map((chip) => (
              <li
                key={`${chip.state}-${chip.area}`}
                data-state={chip.state}
                className={`inline-flex min-w-0 max-w-full rounded-full border px-3 py-1 font-mono text-[12.5px] ${CHIP_CLASS[chip.state]}`}
              >
                <TruncatedText text={chip.area} mono />
              </li>
            ))}
          </ul>
        </div>
      )}

      {forecast.risks.length > 0 && (
        <div data-forecast-fact="risks" className="flex flex-col gap-2">
          <span className={LABEL}>{t`forecast risks`}</span>
          <ul className="list-disc space-y-1 pl-5 text-[14px] leading-[1.5] text-ink-2 marker:text-ink-dim">
            {forecast.risks.map((risk) => (
              <li key={risk}>{risk}</li>
            ))}
          </ul>
        </div>
      )}

      <button
        type="button"
        onClick={() => onTab('forecast')}
        className="self-start font-mono text-[11px] text-ink-faint transition-colors hover:text-brand"
      >
        {t`full forecast →`}
      </button>
    </PhaseSection>
  );
}
