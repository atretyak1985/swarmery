// The Overview side column's «Прогноз і факт» card (mockup artboard "Огляд"):
// duration used against the forecast band, the forecast's confidence, how many of
// its areas the run touched, and its first risk.
// The full forecast-vs-actual table stays on the Forecast tab, one click away.

import { useLingui } from '@lingui/react/macro';
import type { EpicPhase, Session } from '../../api/types';
import { forecastsOf } from './ForecastVsActual';
import { areasFact, confidenceCells, durationFact } from './forecastFactModel';
import type { PhaseTab } from './PhasePanel';
import { phaseRuns } from './phaseLedgerModel';
import { FactRow, PhaseSection, SECTION_LINK } from './PhaseSection';

const CONFIDENCE_CELLS = 10;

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
  const risk = forecast.risks[0];

  return (
    <PhaseSection
      title={t`Forecast and actual`}
      right={
        <button type="button" onClick={() => onTab('forecast')} className={SECTION_LINK}>
          {t`full →`}
        </button>
      }
    >
      <div data-forecast-fact="duration" className="flex flex-col gap-1.5">
        <FactRow name={t`Duration`}>{durationValue}</FactRow>
        <span
          role="meter"
          aria-label={t`duration used of the forecast`}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(duration.ratio * 100)}
          className="block h-[6px] w-full overflow-hidden rounded-[2px] bg-line-strong"
        >
          <span
            className={`block h-full ${duration.over ? 'bg-red' : 'bg-green'}`}
            style={{ width: `${String(duration.ratio * 100)}%` }}
          />
        </span>
      </div>
      {forecast.confidence !== null && (
        <div data-forecast-fact="confidence">
          <FactRow name={t`Confidence`}>{t`${confidenceCells(forecast.confidence)} of ${CONFIDENCE_CELLS}`}</FactRow>
        </div>
      )}
      {areas.total > 0 && (
        <div data-forecast-fact="areas">
          <FactRow name={t`Areas touched`}>
            {areas.changed === null ? dash : t`${areas.changed} of ${areas.total}`}
          </FactRow>
        </div>
      )}
      {risk !== undefined && (
        <p data-forecast-fact="risks" className="m-0 text-[12px] leading-[17px] text-pretty text-ink-dim">
          {t`Main risk: ${risk}`}
        </p>
      )}
    </PhaseSection>
  );
}
