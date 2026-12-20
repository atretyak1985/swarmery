// The phase page's Forecast and actual tab (plan phase 5, D-5; design round
// plan 001 phase 13, mockup tab-forecast.png). Two columns:
//
// - main: the deviation table — what the forecast said, what is true now and
//   how far apart they are — for size, duration, outcome, areas, files and
//   confidence; under it «Файли: план проти змін», each planned glob marked
//   changed (●) or not touched yet (○), then every changed file no glob
//   planned (◆);
// - aside: «Ризики з прогнозу», each risk «зачеплено» (touched) once a changed
//   file sits under a path it names, and «Схожі фази раніше», how long the
//   plan's other finished phases of this size band took.
//
// The raw forecast (ForecastStory's scoring story, and for an unscored run
// the prior/posterior columns with their lints) stays one click away in a
// closed «сирий прогноз і попередження» details at the bottom, so nothing the
// old tab showed is lost. The Completion Report moved to the Overview tab
// (phase 10's «Що зроблено»); it is no longer repeated here.

import { useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { fetchPhaseFiles } from '../../api/phasereport';
import type { EpicPhase, PhaseFiles, PhaseForecast, PhaseSurprise } from '../../api/types';
import { fmtAgo } from '../../lib/format';
import { compactSpan } from '../../lib/sessionsView';
import { type ForecastFileRow, planVsChangeRows, riskTouched } from './forecastFilesModel';
import { ForecastSection, forecastsOf } from './ForecastVsActual';
import { ForecastStory } from './ForecastStory';
import { PhaseSection } from './PhaseSection';
import { similarPhases, type SimilarPhases } from './similarPhases';

type Tone = 'pending' | 'ok' | 'off';

const TONE_CLS: Record<Tone, string> = {
  pending: 'text-ink-dim',
  ok: 'text-green',
  off: 'text-brand',
};

interface Row {
  label: string;
  forecast: string;
  actual: string;
  deviation: string;
  tone: Tone;
}

/** `DD.MM` of an RFC 3339 stamp in local time; '' when it does not parse. */
function dayMonth(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number): string => String(n).padStart(2, '0');
  return `${pad(d.getDate())}.${pad(d.getMonth() + 1)}`;
}

/** The forecast areas the changed files fall under — the areas actual while
 *  the run is unscored (the scored run's own `actualAreas` wins). */
function areasTouched(areas: readonly string[], changed: readonly string[]): string[] {
  return areas.filter((a) => changed.some((p) => p === a || p.startsWith(`${a}/`)));
}

function DeviationTable({
  phase,
  forecast,
  surprise,
  files,
  now,
}: {
  phase: EpicPhase;
  forecast: PhaseForecast;
  surprise: PhaseSurprise | null;
  files: PhaseFiles | null;
  now: number;
}): JSX.Element {
  const { t } = useLingui();
  const dash = '—'; // i18n-ignore — same glyph in every locale
  const d = surprise?.detail;
  const running = phase.runState === 'running';
  const notYet = t`not measured yet`;
  const afterDone = t`after completion`;
  const changed = files?.files?.map((f) => f.path) ?? null;

  const sizeRow: Row = {
    label: t`Size`,
    forecast: forecast.sizeBand === '' ? dash : forecast.sizeBand,
    actual: d?.actualSize ? d.actualSize : notYet,
    deviation: d?.sizeDistance == null ? afterDone : d.sizeDistance > 0 ? t`off by ${d.sizeDistance}` : t`within band`,
    tone: d?.sizeDistance == null ? 'pending' : d.sizeDistance > 0 ? 'off' : 'ok',
  };

  const startedMs = phase.runStartedAt ? Date.parse(phase.runStartedAt) : Number.NaN;
  const endedMs = phase.runEndedAt ? Date.parse(phase.runEndedAt) : now;
  const spent = Number.isNaN(startedMs) ? null : compactSpan(Math.max(0, endedMs - startedMs));
  const durationRow: Row = {
    label: t`Duration`,
    forecast: forecast.durationBand === '' ? dash : forecast.durationBand,
    actual: spent === null ? notYet : running ? t`${spent}, running` : spent,
    deviation:
      d?.durationDistance != null
        ? d.durationDistance > 0
          ? t`off by ${d.durationDistance}`
          : t`within band`
        : running
          ? t`within band so far`
          : afterDone,
    tone: d?.durationDistance != null ? (d.durationDistance > 0 ? 'off' : 'ok') : running ? 'ok' : 'pending',
  };

  const outcomeMiss = surprise?.components.outcome_miss ?? null;
  const outcomeRow: Row = {
    label: t`Outcome`,
    forecast: forecast.outcome === '' ? dash : forecast.outcome,
    actual: d?.actualOutcome ? d.actualOutcome : running ? t`running` : notYet,
    deviation: outcomeMiss == null ? dash : outcomeMiss > 0 ? t`missed` : t`as forecast`,
    tone: outcomeMiss == null ? 'pending' : outcomeMiss > 0 ? 'off' : 'ok',
  };

  const scoredAreas = d?.actualAreas ?? null;
  const touchedAreas = scoredAreas ?? (changed === null ? null : areasTouched(forecast.areas, changed));
  const areaSurprises = (d?.unexpectedAreas.length ?? 0) + (d?.missedAreas.length ?? 0);
  const areasRow: Row = {
    label: t`Areas`,
    forecast: String(forecast.areas.length),
    actual: touchedAreas === null ? notYet : t`${touchedAreas.length} changed`,
    deviation: touchedAreas === null ? afterDone : areaSurprises > 0 ? t`${areaSurprises} surprises` : t`no surprises`,
    tone: touchedAreas === null ? 'pending' : areaSurprises > 0 ? 'off' : 'ok',
  };

  const unplanned = changed === null ? 0 : planVsChangeRows(forecast.files, changed).filter((r) => r.status === 'unplanned').length;
  const filesRow: Row = {
    label: t`Files`,
    forecast: forecast.files.length === 0 ? dash : t`${forecast.files.length} planned`,
    actual: changed === null ? notYet : t`${changed.length} changed`,
    deviation: changed === null ? afterDone : unplanned > 0 ? t`${unplanned} off plan` : t`on plan`,
    tone: changed === null ? 'pending' : unplanned > 0 ? 'off' : 'ok',
  };

  const confidenceRow: Row = {
    label: t`Confidence`,
    forecast: forecast.confidence === null ? dash : forecast.confidence.toFixed(2),
    actual: d?.confidence == null ? '' : d.majorMiss ? t`major miss` : t`held`,
    deviation: '',
    tone: d?.confidence == null ? 'pending' : d.majorMiss ? 'off' : 'ok',
  };

  const rows = [sizeRow, durationRow, outcomeRow, areasRow, filesRow, confidenceRow];
  const date = dayMonth(forecast.writtenAt);

  return (
    <div className="overflow-hidden rounded-xl border border-line bg-surface">
      <table className="w-full border-collapse text-left text-[13.5px]">
        <thead>
          <tr className="font-mono text-[10.5px] tracking-[0.12em] text-ink-dim uppercase">
            <th className="px-4 py-3 font-normal">{t`What`}</th>
            <th className="px-4 py-3 font-normal">{date === '' ? t`Forecast` : t`Forecast (${date})`}</th>
            <th className="px-4 py-3 font-normal">{t`Actual now`}</th>
            <th className="px-4 py-3 font-normal">{t`Deviation`}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.label} className="border-t border-line">
              <td className="px-4 py-3 text-ink">{r.label}</td>
              <td className="max-w-[28ch] truncate px-4 py-3 text-ink-2" title={r.forecast}>
                {r.forecast}
              </td>
              <td className="max-w-[28ch] truncate px-4 py-3 text-ink-2" title={r.actual}>
                {r.actual}
              </td>
              <td className={`px-4 py-3 ${TONE_CLS[r.tone]}`}>{r.deviation}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {files !== null && files.files === null && (
        <div className="border-t border-line px-4 py-2.5 font-mono text-[11px] text-ink-faint">
          {t`not measured`}
          {files.reason !== '' && ` — ${files.reason}`}
        </div>
      )}
      {files !== null && files.files !== null && files.measuredAt !== '' && (
        <div className="border-t border-line px-4 py-2.5 font-mono text-[11px] text-ink-faint">
          {t`measured ${fmtAgo(files.measuredAt)}`}
          {files.live && ` · ${t`live`}`}
        </div>
      )}
    </div>
  );
}

const MARK: Record<ForecastFileRow['status'], { glyph: string; cls: string; text: string }> = {
  'planned-changed': { glyph: '●', cls: 'text-green', text: 'text-ink' },
  'planned-untouched': { glyph: '○', cls: 'text-ink-faint', text: 'text-ink-dim' },
  unplanned: { glyph: '◆', cls: 'text-brand', text: 'text-ink' },
};

function FilesCard({ forecast, files }: { forecast: PhaseForecast; files: PhaseFiles | null }): JSX.Element {
  const { t } = useLingui();
  const rows = planVsChangeRows(forecast.files, files?.files?.map((f) => f.path) ?? []);
  return (
    <PhaseSection title={t`Files: plan vs change`}>
      <div className="-mt-1 flex flex-wrap gap-x-4 gap-y-1 font-mono text-[11px] text-ink-dim">
        <span>
          <span className="text-green">●</span> <span>{t`planned and changed`}</span>
        </span>
        <span>
          <span className="text-ink-faint">○</span> <span>{t`planned, not touched yet`}</span>
        </span>
        <span>
          <span className="text-brand">◆</span> <span>{t`changed outside the plan`}</span>
        </span>
      </div>
      {rows.length === 0 ? (
        <p className="font-mono text-[12px] text-ink-faint">{t`the forecast names no files`}</p>
      ) : (
        <ul className="flex flex-col">
          {rows.map((r) => (
            <li
              key={`${r.status}-${r.path}`}
              data-testid="plan-file-row"
              data-status={r.status}
              className="flex items-center gap-3 border-t border-line py-2.5 font-mono text-[12.5px]"
            >
              <span aria-hidden="true" className={`w-3 shrink-0 text-[11px] ${MARK[r.status].cls}`}>
                {MARK[r.status].glyph}
              </span>
              <span className={`break-all ${MARK[r.status].text}`}>{r.path}</span>
            </li>
          ))}
        </ul>
      )}
    </PhaseSection>
  );
}

function RisksCard({ risks, changed }: { risks: readonly string[]; changed: readonly string[] }): JSX.Element {
  const { t } = useLingui();
  return (
    <PhaseSection title={t`Risks from the forecast`}>
      {risks.length === 0 ? (
        <p className="font-mono text-[12px] text-ink-faint">{t`the forecast names no risks`}</p>
      ) : (
        <ul className="flex flex-col">
          {risks.map((risk, i) => {
            const touched = riskTouched(risk, changed);
            return (
              <li
                key={risk}
                data-testid="risk-row"
                data-status={touched ? 'touched' : 'unchecked'}
                className={`flex flex-col gap-1 py-3 ${i === 0 ? 'pt-0' : 'border-t border-line'}`}
              >
                <span className="text-[13.5px] text-ink-2">{risk}</span>
                <span className={`font-mono text-[11px] ${touched ? 'text-brand' : 'text-ink-faint'}`}>
                  {touched ? t`● touched by the changes` : t`○ not checked yet`}
                </span>
              </li>
            );
          })}
        </ul>
      )}
    </PhaseSection>
  );
}

function SimilarCard({ similar }: { similar: SimilarPhases | null }): JSX.Element {
  const { t } = useLingui();
  if (similar === null) {
    return (
      <PhaseSection title={t`Similar phases before`}>
        <p className="font-mono text-[12px] text-ink-faint">{t`fewer than two finished phases of this size in the plan`}</p>
      </PhaseSection>
    );
  }
  const n = similar.durationsMs.length;
  const list = similar.durationsMs.map((ms) => compactSpan(ms)).join(', ');
  const median = compactSpan(similar.medianMs);
  const top = Math.max(similar.thisMs ?? 0, ...similar.durationsMs) * 1.15;
  const hourMs = 3_600_000;
  const scale = Math.max(hourMs, Math.ceil(top / hourMs) * hourMs);
  const at = (ms: number): string => `${String(Math.min(100, (ms / scale) * 100))}%`;

  return (
    <PhaseSection title={t`Similar phases before`}>
      <p className="text-[13.5px] leading-relaxed text-ink-2">
        {t`${n} phases of size ${similar.band} in this plan took ${list}. Median ${median}.`}
      </p>
      <div className="relative mt-2 h-6">
        <div className="absolute top-1/2 right-0 left-0 h-px bg-line-strong" />
        {similar.durationsMs.map((ms, i) => (
          <span
            key={i}
            data-testid="similar-dot"
            title={compactSpan(ms)}
            className="absolute top-1/2 h-3.5 w-0.5 -translate-y-1/2 rounded bg-ink-dim"
            style={{ left: at(ms) }}
          />
        ))}
        {similar.thisMs !== null && (
          <span
            title={compactSpan(similar.thisMs)}
            className="absolute top-1/2 size-4 -translate-x-1/2 -translate-y-1/2 rounded-full bg-green"
            style={{ left: at(similar.thisMs) }}
          />
        )}
      </div>
      <div className="flex justify-between font-mono text-[11px] text-ink-faint">
        <span>0</span>
        <span>{t`● this phase`}</span>
        <span>{compactSpan(scale)}</span>
      </div>
    </PhaseSection>
  );
}

export function PhaseForecastTab({
  taskId,
  phase,
  planPhases = [],
  now = Date.now(),
}: {
  taskId: number;
  phase: EpicPhase;
  /** Every phase of the plan, for «Схожі фази раніше»; [] hides the comparison. */
  planPhases?: readonly EpicPhase[];
  now?: number;
}): JSX.Element {
  const { t } = useLingui();
  const forecast = forecastsOf(phase).at(-1) ?? null;
  const [files, setFiles] = useState<PhaseFiles | null>(null);
  const [rawOpened, setRawOpened] = useState(false);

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

  // ForecastStory (the scoring story, with the forecast's own fields behind
  // its disclosures) mounts on first open: closed, its copy of every forecast
  // glob would sit in the page twice, next to the files card's own rows.
  const raw = (
    <details
      data-testid="raw-forecast"
      onToggle={(e) => {
        if (e.currentTarget.open) setRawOpened(true);
      }}
      className="rounded-xl border border-line bg-surface px-[22px] py-4"
    >
      <summary className="cursor-pointer font-mono text-[12px] text-ink-dim">{t`raw forecast and warnings`}</summary>
      <div className="mt-3 space-y-4">
        {rawOpened && <ForecastStory phase={phase} />}
        {phase.surprise == null && <ForecastSection phase={phase} />}
      </div>
    </details>
  );

  if (forecast === null) {
    return (
      <div className="space-y-5">
        <p className="font-mono text-[12px] text-ink-faint">{t`this phase has no forecast`}</p>
        {raw}
      </div>
    );
  }

  const changed = files?.files?.map((f) => f.path) ?? [];

  return (
    <div className="flex flex-wrap items-start gap-5">
      <div className="flex min-w-0 flex-[1_1_520px] flex-col gap-5">
        <DeviationTable phase={phase} forecast={forecast} surprise={phase.surprise} files={files} now={now} />
        <FilesCard forecast={forecast} files={files} />
        {raw}
      </div>
      <aside data-testid="forecast-aside" className="flex min-w-0 flex-[1_1_340px] flex-col gap-5">
        <RisksCard risks={forecast.risks} changed={changed} />
        <SimilarCard similar={similarPhases(phase, planPhases, now)} />
      </aside>
    </div>
  );
}
