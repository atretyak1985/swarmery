// The Overview tab, rebuilt block by block to match the mockup (plan phase
// 10 — overview-blocks, mockup artboard "Огляд"): the goal card with its
// plain-words/technical toggle and SC chips, the worth-checking card, the
// acceptance-criteria card (a segmented bar and three group tiles), and —
// once the doc's Completion Report is filled — a card for it; a side column
// of forecast-vs-actual, a runs mini-timeline and the dependency chain. The
// phase's decisions and any open agent stop are NOT shown here any more —
// PhaseStateBlock (phase 9) renders them above the tab body, once, for every
// tab.

import { useLingui } from '@lingui/react/macro';
import { useEffect, useMemo, useState } from 'react';
import { fetchPhaseFiles } from '../../api/phasereport';
import type { Epic, EpicPhase, Session } from '../../api/types';
import { fmtTime } from '../../lib/format';
import { Markdown } from '../../lib/markdown';
import { type CriterionKind, criterionParts, segmentTone, SEGMENT_FILL } from './PhaseCriteriaTab';
import { PhaseSection } from './PhaseSection';
import { phaseRuns } from './phaseLedgerModel';
import type { PhaseTab } from './PhasePanel';
import {
  confidenceSegments,
  durationBar,
  phaseScChips,
  runRows,
  type OverviewRunRow,
  zoneChips,
} from './overviewModel';
import { forecastsOf } from './ForecastVsActual';
import { areasTouched } from './forecastFilesModel';
import type { Check } from './planDetailShell';
import { computeResolvedSeqs, extractSection, phaseGoal } from './planModel';
import { PlainSummary } from './PlainSummary';
import { WorkaroundHits } from './WorkaroundHits';

const OVERVIEW_LANG_KEY = 'swarmery.phase.overviewLang';
type OverviewLang = 'simple' | 'technical';

/** Technical unless the operator chose plain words last time; folded the same
 * way the phase header's collapse choice is (storage unavailable → default).
 * Anything stored other than "technical" (including a pre-rename value) reads as simple, so an existing choice survives. */
function readStoredLang(): OverviewLang {
  try {
    return localStorage.getItem(OVERVIEW_LANG_KEY) === 'technical' ? 'technical' : 'simple';
  } catch {
    return 'simple';
  }
}

const TOGGLE_BTN = 'min-h-8 rounded-md border-0 px-2.5 font-mono text-[12px] transition-colors';
const TOGGLE_ON = 'bg-surface2 text-ink';
const TOGGLE_OFF = 'bg-transparent text-ink-dim hover:text-ink';

/** The segmented plain-words/technical control, the goal card's own header
 *  right slot. */
function LangToggle({ lang, onChoose }: { lang: OverviewLang; onChoose: (l: OverviewLang) => void }): JSX.Element {
  const { t } = useLingui();
  return (
    <div
      role="group"
      aria-label={t`description language`}
      className="flex overflow-hidden rounded-lg border border-line-strong font-mono text-[12px]"
    >
      <button type="button" aria-pressed={lang === 'simple'} onClick={() => onChoose('simple')} className={`${TOGGLE_BTN} ${lang === 'simple' ? TOGGLE_ON : TOGGLE_OFF}`}>
        {t`plain words`}
      </button>
      <button type="button" aria-pressed={lang === 'technical'} onClick={() => onChoose('technical')} className={`${TOGGLE_BTN} ${lang === 'technical' ? TOGGLE_ON : TOGGLE_OFF}`}>
        {t`technical`}
      </button>
    </div>
  );
}

/** The goal card: the doc's `## In plain words` (or the generated summary) and
 * its `## Goal`/`## Objective`, one shown at a time, plus the SC chips this
 * phase's `**Covers:**` line declares. */
function GoalSection({
  taskId,
  epic,
  phase,
  doc,
}: {
  taskId: number;
  epic: Epic;
  phase: EpicPhase;
  doc: string | null;
}): JSX.Element {
  const { t } = useLingui();
  const [lang, setLang] = useState<OverviewLang>(readStoredLang);
  const choose = (next: OverviewLang): void => {
    setLang(next);
    try {
      localStorage.setItem(OVERVIEW_LANG_KEY, next);
    } catch {
      // The choice then lasts for this visit only.
    }
  };
  const goal = doc === null ? null : phaseGoal(doc);
  const plainSection = doc === null ? null : extractSection(doc, 'In plain words'); // i18n-ignore — the doc's own heading
  const scChips = useMemo(() => phaseScChips(epic, phase), [epic, phase]);

  return (
    <PhaseSection title={t`What this phase does`} right={<LangToggle lang={lang} onChoose={choose} />}>
      <div className="max-w-[72ch] text-[15px] leading-[1.65] text-pretty text-ink-2">
        {lang === 'simple' ? (
          plainSection !== null ? (
            <Markdown text={plainSection} softWrap />
          ) : (
            <PlainSummary taskId={taskId} kind="phase" path={phase.docRelPath} version={phase.docUpdatedAt} />
          )
        ) : goal !== null ? (
          <Markdown text={goal} softWrap />
        ) : (
          <span className="font-mono text-[11.5px] text-ink-faint">{t`this phase doc states no goal`}</span>
        )}
      </div>
      {scChips.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {scChips.map((c) => (
            <span
              key={c.cid}
              className="rounded-full border border-line-strong px-2.5 py-[3px] font-mono text-[11.5px] text-ink-2"
            >
              {c.cid} {c.short}
            </span>
          ))}
        </div>
      )}
    </PhaseSection>
  );
}

/** The criteria card: a segmented bar (one tick per criterion, coloured by its
 *  state — reusing PhaseCriteriaTab's own `segmentTone`), and the three class
 *  tiles. */
function CriteriaSection({
  checks,
  phase,
  onTab,
}: {
  checks: Check[] | null;
  phase: EpicPhase;
  onTab: (tab: PhaseTab) => void;
}): JSX.Element {
  const { t } = useLingui();
  const list = checks ?? [];
  const counts = useMemo(() => {
    const init: Record<CriterionKind, { done: number; total: number }> = {
      auto: { done: 0, total: 0 },
      manual: { done: 0, total: 0 },
      land: { done: 0, total: 0 },
    };
    for (const c of list) {
      const { kind } = criterionParts(c.text);
      init[kind].total += 1;
      if (c.done) init[kind].done += 1;
    }
    return init;
  }, [list]);
  const total = checks !== null ? checks.length : phase.checkboxesTotal;
  const hint: Record<CriterionKind, string> = {
    auto: t`checked by the verifier`,
    manual: t`only you mark it`,
    land: t`closes on landing`,
  };
  const groupLabel: Record<CriterionKind, string> = {
    auto: t`automatic`,
    manual: t`manual`,
    land: t({ message: 'land', context: 'criteria group heading: the [LAND] class' }),
  };

  return (
    <PhaseSection
      title={t`Acceptance criteria`}
      right={
        <button type="button" onClick={() => onTab('criteria')} className="font-mono text-[12px] text-brand hover:underline">
          {t`all ${total} criteria →`}
        </button>
      }
    >
      <div className="flex h-2 gap-[3px]" aria-hidden="true">
        {list.map((c) => (
          <span
            key={c.line}
            data-testid="overview-criteria-segment"
            className={`h-full flex-1 rounded-[2px] ${SEGMENT_FILL[segmentTone(c, phase)]}`}
          />
        ))}
      </div>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {(['auto', 'manual', 'land'] as const).map((k) => (
          <div key={k} data-testid="overview-criteria-group-tile" className="flex flex-col gap-1 rounded-lg border border-line px-3 py-2.5">
            <span className="font-mono text-[11px] tracking-[0.1em] text-ink-2 uppercase">{groupLabel[k]}</span>
            <span className="text-[20px] font-semibold text-ink">
              {counts[k].done}/{counts[k].total}
            </span>
            <span className="text-[12px] text-ink-dim">{hint[k]}</span>
          </div>
        ))}
      </div>
    </PhaseSection>
  );
}

/** The side column's forecast-vs-actual card: the duration bar, the
 *  confidence segments, the zone chips and the forecast's own risks. One line
 *  (`no forecast was written`) when the phase declares none. */
function ForecastSection({
  taskId,
  phase,
  runs,
  now,
}: {
  taskId: number;
  phase: EpicPhase;
  runs: readonly Session[];
  now: number;
}): JSX.Element {
  const { t } = useLingui();
  const forecast = forecastsOf(phase).at(-1) ?? null;
  // An unscored run has no `actualAreas` yet: the areas its changed files fall
  // under stand in, the same rule the Forecast tab's table reads.
  const [changedFiles, setChangedFiles] = useState<string[] | null>(null);
  const scored = phase.surprise?.detail.actualAreas != null;
  const hasForecast = forecast !== null;
  useEffect(() => {
    setChangedFiles(null);
    if (scored || !hasForecast) return;
    let cancelled = false;
    fetchPhaseFiles(taskId, phase.id)
      .then((res) => {
        if (!cancelled) setChangedFiles(res?.files?.map((f) => f.path) ?? null);
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [taskId, phase.id, scored, hasForecast]);
  if (forecast === null) {
    return (
      <PhaseSection title={t`Forecast vs actual`}>
        <p className="font-mono text-[11.5px] text-ink-faint">{t`No forecast was written for this phase.`}</p>
      </PhaseSection>
    );
  }
  const bar = durationBar(phase, runs, now);
  const conf = confidenceSegments(forecast.confidence);
  const actualAreas =
    phase.surprise?.detail.actualAreas ?? (changedFiles === null ? null : areasTouched(forecast.areas, changedFiles));
  const zones = zoneChips(forecast, actualAreas);
  const changed = zones.filter((z) => z.changed).length;

  return (
    <PhaseSection title={t`Forecast vs actual`}>
      {bar !== null && (
        <div className="flex flex-col gap-1.5">
          <div className="flex justify-between font-mono text-[12px] text-ink-dim">
            <span>{t`duration`}</span>
            <span className="text-ink">
              {t`${bar.elapsedMinutes} min of ${bar.band}`}
            </span>
          </div>
          <div className="relative h-2.5 overflow-hidden rounded-full bg-line">
            <div className="absolute top-0 bottom-0 left-0 rounded-full bg-green" style={{ width: `${bar.pct}%` }} />
          </div>
          <div className="flex justify-between font-mono text-[11px] text-ink-faint">
            <span>0</span>
            <span>{t`forecast ${bar.band} · size ${forecast.sizeBand}`}</span>
          </div>
        </div>
      )}
      <div className="flex flex-col gap-1.5">
        <div className="flex justify-between font-mono text-[12px] text-ink-dim">
          <span>{t`forecast confidence`}</span>
          <span className="text-ink">{forecast.confidence === null ? '—' : forecast.confidence.toFixed(2)}</span>
        </div>
        <div className="flex gap-[3px]" aria-hidden="true">
          {conf.map((on, i) => (
            <span key={i} className={`h-2 flex-1 rounded-[2px] ${on ? 'bg-brand' : 'bg-line'}`} />
          ))}
        </div>
      </div>
      {zones.length > 0 && (
        <div className="flex flex-col gap-2">
          <span className="font-mono text-[12px] text-ink-dim">{t`areas · changed ${changed} of ${zones.length}`}</span>
          <div className="flex flex-wrap gap-1.5">
            {zones.map((z) => (
              <span
                key={z.name}
                className={`rounded-full border px-2.5 py-[3px] font-mono text-[11.5px] ${
                  z.changed ? 'border-green/60 text-green' : 'border-line-strong text-ink-2'
                }`}
              >
                {z.name}
              </span>
            ))}
          </div>
        </div>
      )}
      {forecast.risks.length > 0 && (
        <div className="flex flex-col gap-1.5">
          <span className="font-mono text-[12px] text-ink-dim">{t`risks from the forecast`}</span>
          <ul className="m-0 list-disc pl-[18px] text-[13px] leading-[1.55] text-ink-2">
            {forecast.risks.map((r, i) => (
              <li key={i}>{r}</li>
            ))}
          </ul>
        </div>
      )}
    </PhaseSection>
  );
}

/** A run bar's fill by its timeline tone — test-first blue, a continued run
 *  grey, a finished or live run green, a stopped one red (the mockup's). */
const RUN_BAR_CLS: Record<OverviewRunRow['tone'], string> = {
  first: 'bg-blue',
  continued: 'bg-ink-dim',
  done: 'bg-green',
  running: 'bg-green',
  failed: 'bg-red',
};

/** The side column's runs card: each run as a bar over the shared time axis,
 *  oldest first, with ticks at start/middle/end. */
function RunsSection({
  sessions,
  phase,
  now,
  onTab,
}: {
  sessions: readonly Session[] | null;
  phase: EpicPhase;
  now: number;
  onTab: (tab: PhaseTab) => void;
}): JSX.Element {
  const { t } = useLingui();
  const runs = phaseRuns(sessions, phase.id);
  if (runs.length === 0) {
    return (
      <PhaseSection title={t`Runs`}>
        <p className="font-mono text-[11.5px] text-ink-faint">{t`Has not run yet.`}</p>
      </PhaseSection>
    );
  }
  const rows = runRows(runs, phase, now);
  const starts = runs.map((r) => new Date(r.startedAt).getTime());
  const ends = runs.map((r) => (r.endedAt === null ? now : new Date(r.endedAt).getTime()));
  const spanStart = Math.min(...starts);
  const spanEnd = Math.max(now, ...ends);
  const spanMid = (spanStart + spanEnd) / 2;

  return (
    <PhaseSection
      title={t`Runs`}
      right={
        <button type="button" onClick={() => onTab('runs')} className="font-mono text-[11.5px] text-ink-faint hover:text-brand">
          {t`${fmtTime(spanStart)} → ${fmtTime(spanEnd)}`}
        </button>
      }
    >
      <div className="flex flex-col gap-3">
        {rows.map((r) => (
          <div key={r.sessionUuid} className="flex flex-col gap-1">
            <div className="flex justify-between gap-2 font-mono text-[12px]">
              <span className="text-ink">{r.label}</span>
              <span className="text-ink-dim">{r.metaText}</span>
            </div>
            <div className="relative h-3 rounded-[3px] bg-surface2">
              <div
                className={`absolute top-0 bottom-0 rounded-[3px] ${RUN_BAR_CLS[r.tone]}`}
                style={{ left: `${r.leftPct}%`, width: `${r.widthPct}%` }}
              />
            </div>
          </div>
        ))}
      </div>
      <div className="flex justify-between font-mono text-[11px] text-ink-faint">
        <span>{fmtTime(spanStart)}</span>
        <span>{fmtTime(spanMid)}</span>
        <span>{fmtTime(spanEnd)}</span>
      </div>
    </PhaseSection>
  );
}

/** The side column's dependency chain: `#a ✓ → #b ✓ → this → #next`, plus the
 *  one sentence on what unblocks next. */
function DependenciesSection({ epic, phase }: { epic: Epic; phase: EpicPhase }): JSX.Element {
  const { t } = useLingui();
  const resolvedSeqs = useMemo(() => computeResolvedSeqs(epic.phases), [epic.phases]);
  const at = epic.phases.findIndex((p) => p.seq === phase.seq);
  const next = at >= 0 ? epic.phases[at + 1] : undefined;

  return (
    <PhaseSection title={t`Dependencies`}>
      <div className="flex flex-wrap items-center gap-2 font-mono text-[12px]">
        {phase.dependsOn.map((seq) => (
          <span key={seq} className="inline-flex items-center gap-2">
            <span
              className={`rounded-md border px-2.5 py-1.5 ${
                resolvedSeqs.has(seq) ? 'border-green/60 text-green' : 'border-line-strong text-ink-faint'
              }`}
            >
              #{seq} {resolvedSeqs.has(seq) ? '✓' : t`waiting`}
            </span>
            <span aria-hidden="true" className="text-ink-faint">
              →
            </span>
          </span>
        ))}
        <span className="rounded-md border border-brand bg-brand/10 px-2.5 py-1.5 text-ink">
          #{phase.seq} {t`this phase`}
        </span>
        {next !== undefined && (
          <>
            <span aria-hidden="true" className="text-ink-faint">
              →
            </span>
            <span className="rounded-md border border-line-strong px-2.5 py-1.5 text-ink-faint">
              #{next.seq} {t`waiting`}
            </span>
          </>
        )}
      </div>
      <p className="text-[12.5px] leading-[1.5] text-ink-dim">
        {next !== undefined ? t`Phase ${next.seq} will start once this one merges into main.` : t`Last phase of the plan.`}
      </p>
    </PhaseSection>
  );
}

export interface PhaseOverviewTabProps {
  epic: Epic;
  phase: EpicPhase;
  doc: string | null;
  checks: Check[] | null;
  sessions: readonly Session[] | null;
  now: number;
  onTab: (tab: PhaseTab) => void;
}

export function PhaseOverviewTab({ epic, phase, doc, checks, sessions, now, onTab }: PhaseOverviewTabProps): JSX.Element {
  const { t } = useLingui();
  const runs = phaseRuns(sessions, phase.id);

  return (
    <div className="flex flex-wrap items-start gap-5">
      <div className="flex min-w-0 flex-[1_1_520px] flex-col gap-5">
        <GoalSection taskId={epic.taskId} epic={epic} phase={phase} doc={doc} />
        <WorkaroundHits
          phaseId={phase.id}
          // A daemon older than migration 0120 sends neither field.
          hits={phase.workaroundHits ?? []}
          total={phase.workaroundTotal ?? 0}
        />
        <CriteriaSection checks={checks} phase={phase} onTab={onTab} />
        {phase.completionReport !== null && phase.completionReport !== '' && (
          <PhaseSection title={t`What was done`}>
            <Markdown text={phase.completionReport} softWrap />
          </PhaseSection>
        )}
      </div>
      <div className="flex min-w-0 flex-[1_1_340px] flex-col gap-5">
        <ForecastSection taskId={epic.taskId} phase={phase} runs={runs} now={now} />
        <RunsSection sessions={sessions} phase={phase} now={now} onTab={onTab} />
        <DependenciesSection epic={epic} phase={phase} />
      </div>
    </div>
  );
}
