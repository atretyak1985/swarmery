// The phase page's Forecast and actual tab, rebuilt around one table (plan
// phase 5, D-5, mockup artboard "Прогноз і факт"): forecast vs actual vs
// deviation for size, duration, outcome, areas and files, with the actually
// changed files listed underneath marking each one changed as planned or
// changed outside plan (an untouched forecast glob is a pattern, not a file —
// the files row's counts cover it, and ForecastColumn already shows it
// verbatim above). Before this, the tab showed the doc's `## Forecast` block
// as raw fields with an ISO date and no sense of whether the forecast came
// true — every date here goes through fmtAgo instead.
//
// ForecastStory stays exactly where it was, above the table: it already folds
// ForecastVsActual and the prior/posterior columns behind their own
// disclosures, so nothing this tab showed before is lost by adding the table
// beside it.

import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { fetchPhaseFiles } from '../../api/phasereport';
import type { EpicPhase, PhaseFiles, PhaseForecast, PhaseSurprise } from '../../api/types';
import { fmtAgo } from '../../lib/format';
import { classifyForecastFiles, type ForecastFileRow } from './forecastFilesModel';
import { ForecastStory } from './ForecastStory';
import { forecastsOf } from './ForecastVsActual';

type Deviation = 'on-plan' | 'off-plan' | 'pending';

const DEVIATION_CLS: Record<Deviation, string> = {
  'on-plan': 'border-green/40 bg-green/10 text-green',
  'off-plan': 'border-amber/40 bg-amber/10 text-amber',
  pending: 'border-line text-ink-faint',
};

function DeviationChip({ state }: { state: Deviation }): JSX.Element {
  const { t } = useLingui();
  const label = state === 'on-plan' ? t`on plan` : state === 'off-plan' ? t`off plan` : t`after completion`;
  return <span className={`rounded border px-1.5 py-px font-mono text-[9.5px] ${DEVIATION_CLS[state]}`}>{label}</span>;
}

const FILE_STATUS_CLS: Record<ForecastFileRow['status'], string> = {
  'planned-changed': 'border-green/40 bg-green/10 text-green',
  'planned-untouched': 'border-line text-ink-faint',
  unplanned: 'border-amber/40 bg-amber/10 text-amber',
};

function FileStatusChip({ status }: { status: ForecastFileRow['status'] }): JSX.Element {
  const { t } = useLingui();
  const label =
    status === 'planned-changed'
      ? t`changed as planned`
      : status === 'planned-untouched'
        ? t`not touched yet`
        : t`changed outside plan`;
  return <span className={`rounded border px-1.5 py-px font-mono text-[9.5px] ${FILE_STATUS_CLS[status]}`}>{label}</span>;
}

interface Row {
  label: string;
  forecast: string;
  actual: string;
  deviation: Deviation;
}

/** A band row (size, duration): deviation reads from the matching distance,
 *  pending whenever the run is unscored or the distance is unmeasurable —
 *  NOT the same as "zero distance", which is the on-plan case. */
function bandRow(label: string, dash: string, forecastBand: string, actualBand: string | undefined, distance: number | null | undefined): Row {
  return {
    label,
    forecast: forecastBand === '' ? dash : forecastBand,
    actual: actualBand === undefined || actualBand === '' ? dash : actualBand,
    deviation: distance === null || distance === undefined ? 'pending' : distance > 0 ? 'off-plan' : 'on-plan',
  };
}

interface ForecastDeviationTableProps {
  forecast: PhaseForecast;
  surprise: PhaseSurprise | null;
  files: PhaseFiles | null;
}

function ForecastDeviationTable({ forecast, surprise, files }: ForecastDeviationTableProps): JSX.Element {
  const { t } = useLingui();
  const dash = '—'; // i18n-ignore — same glyph in every locale
  const d = surprise?.detail;

  const sizeRow = bandRow(t`size`, dash, forecast.sizeBand, d?.actualSize, d?.sizeDistance);
  const durationRow = bandRow(t`duration`, dash, forecast.durationBand, d?.actualDuration, d?.durationDistance);

  const outcomeMiss = surprise?.components.outcome_miss ?? null;
  const outcomeRow: Row = {
    label: t`outcome`,
    forecast: forecast.outcome === '' ? dash : forecast.outcome,
    actual: d === undefined || d.actualOutcome === '' ? dash : d.actualOutcome,
    deviation: outcomeMiss === null || outcomeMiss === undefined ? 'pending' : outcomeMiss > 0 ? 'off-plan' : 'on-plan',
  };

  const actualAreas = d?.actualAreas ?? null;
  const areasRow: Row = {
    label: t`areas`,
    forecast: forecast.areas.length === 0 ? dash : forecast.areas.join(', '),
    actual: actualAreas === null ? dash : actualAreas.length === 0 ? t`none` : actualAreas.join(', '),
    deviation: actualAreas === null ? 'pending' : (d?.unexpectedAreas.length ?? 0) + (d?.missedAreas.length ?? 0) > 0 ? 'off-plan' : 'on-plan',
  };

  const changedFiles = files?.files ?? null;
  const fileRows = changedFiles === null ? [] : classifyForecastFiles(forecast.files, changedFiles.map((f) => f.path));
  // Untouched forecast globs are patterns, not files the run actually changed —
  // the table's forecast/actual counts cover them; the list below names only
  // real changed paths, so it never repeats a glob ForecastColumn already
  // shows verbatim above.
  const changedFileRows = fileRows.filter((r) => r.status !== 'planned-untouched');
  const unplanned = fileRows.filter((r) => r.status === 'unplanned').length;
  const filesRow: Row = {
    label: t`files`,
    forecast: forecast.files.length === 0 ? dash : t`${forecast.files.length} planned`,
    actual:
      changedFiles === null
        ? dash
        : changedFiles.length === 0
          ? t`none`
          : unplanned > 0
            ? t`${changedFiles.length} changed · ${unplanned} unplanned`
            : t`${changedFiles.length} changed`,
    deviation: changedFiles === null ? 'pending' : unplanned > 0 ? 'off-plan' : 'on-plan',
  };

  const confidence = forecast.confidence;
  const dConfidence = d?.confidence ?? null;
  const confidenceRow: Row = {
    label: t`confidence`,
    forecast: confidence === null ? dash : confidence.toFixed(2),
    actual: dConfidence === null ? dash : d?.majorMiss === true ? t`major miss` : t`held`,
    deviation: dConfidence === null ? 'pending' : d?.majorMiss === true ? 'off-plan' : 'on-plan',
  };

  const rows = [sizeRow, durationRow, outcomeRow, areasRow, filesRow, confidenceRow];

  return (
    <div>
      <table className="w-full border-collapse text-left font-mono text-[11px]">
        <thead>
          <tr className="border-b border-line text-ink-faint">
            <th className="py-1 pr-3 font-normal" />
            <th className="py-1 pr-3 font-normal">{t`forecast`}</th>
            <th className="py-1 pr-3 font-normal">{t({ message: 'actual', context: 'forecast vs actual table column header' })}</th>
            <th className="py-1 font-normal">{t`deviation`}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.label} className="border-b border-line/60 last:border-0">
              <td className="py-1.5 pr-3 text-ink-faint">{r.label}</td>
              <td className="max-w-[28ch] truncate py-1.5 pr-3 text-ink-dim" title={r.forecast}>
                {r.forecast}
              </td>
              <td className="max-w-[28ch] truncate py-1.5 pr-3 text-ink-dim" title={r.actual}>
                {r.actual}
              </td>
              <td className="py-1.5">
                <DeviationChip state={r.deviation} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {changedFileRows.length > 0 && (
        <ul className="mt-2 flex flex-col gap-1">
          {changedFileRows.map((row) => (
            <li key={`${row.status}-${row.path}`} className="flex items-center gap-2 font-mono text-[10.5px] text-ink-dim">
              <FileStatusChip status={row.status} />
              <span className="break-all">{row.path}</span>
            </li>
          ))}
        </ul>
      )}
      {files !== null && files.measuredAt !== '' && (
        <div className="mt-2 font-mono text-[10px] text-ink-faint">
          <Trans>measured {fmtAgo(files.measuredAt)}</Trans>
          {files.live && ` · ${t`live`}`}
        </div>
      )}
    </div>
  );
}

export function PhaseForecastTab({
  taskId,
  phase,
}: {
  taskId: number;
  phase: EpicPhase;
  doc?: string | null;
  reportsPending?: boolean;
}): JSX.Element {
  const forecast = forecastsOf(phase).at(-1) ?? null;
  const [files, setFiles] = useState<PhaseFiles | null>(null);

  useEffect(() => {
    setFiles(null);
    let cancelled = false;
    fetchPhaseFiles(taskId, phase.id)
      .then((res) => {
        if (!cancelled) setFiles(res);
      })
      .catch(() => {
        if (!cancelled) setFiles({ files: null, measuredAt: '', live: false, reason: 'fetch-failed' });
      });
    return () => {
      cancelled = true;
    };
  }, [taskId, phase.id]);

  return (
    <div className="space-y-5">
      <ForecastStory phase={phase} />
      {forecast !== null && <ForecastDeviationTable forecast={forecast} surprise={phase.surprise} files={files} />}
    </div>
  );
}
