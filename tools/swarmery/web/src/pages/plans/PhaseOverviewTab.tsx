// The Overview tab (plan phase 2, SC-3, mockup artboard "Огляд"): the phase's
// goal with a plain-words / technical toggle, the phase card (its decisions,
// guard stop and meta — unchanged from the old Story tab), the deviations
// card, a compact criteria summary, and a side column of what the other tabs
// hold in full (forecast vs actual, runs, dependencies).

import { useLingui } from '@lingui/react/macro';
import { useMemo, useState } from 'react';
import type { DecisionHoldRef, Epic, EpicPhase, ProviderTerms, Session } from '../../api/types';
import { fmtAgo } from '../../lib/format';
import { Markdown } from '../../lib/markdown';
import { type CriterionKind, criterionParts } from './PhaseCriteriaTab';
import { forecastStory } from './forecastStoryModel';
import { SurpriseChip } from './ForecastVsActual';
import { PhaseCard } from './PhaseCard';
import type { PhaseTab } from './PhasePanel';
import { runSpan } from './PhaseLedger';
import { phaseRuns } from './phaseLedgerModel';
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

const TOGGLE_BTN =
  'rounded-md border px-2.5 py-1 font-mono text-[11px] transition-colors';
const TOGGLE_ON = 'border-brand/60 bg-brand-bg text-brand';
const TOGGLE_OFF = 'border-line text-ink-dim hover:text-ink';

/** The goal card: the doc's `## In plain words` (or the generated summary) and
 * its `## Goal`/`## Objective`, one shown at a time. */
function GoalCard({
  taskId,
  phase,
  doc,
}: {
  taskId: number;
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

  return (
    <div className="rounded-xl border border-line bg-surface px-4 py-3.5">
      <div className="flex gap-1.5">
        <button
          type="button"
          aria-pressed={lang === 'simple'}
          onClick={() => choose('simple')}
          className={`${TOGGLE_BTN} ${lang === 'simple' ? TOGGLE_ON : TOGGLE_OFF}`}
        >
          {t`plain words`}
        </button>
        <button
          type="button"
          aria-pressed={lang === 'technical'}
          onClick={() => choose('technical')}
          className={`${TOGGLE_BTN} ${lang === 'technical' ? TOGGLE_ON : TOGGLE_OFF}`}
        >
          {t`technical`}
        </button>
      </div>
      <div className="mt-3 max-w-[66ch] text-[14px] leading-[1.6] text-pretty text-ink-2">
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
    </div>
  );
}

/** The compact criteria card: a segmented bar, the three class counts, and the
 * switch to the full Criteria tab. */
function CriteriaSummaryCard({
  checks,
  phase,
  onTab,
}: {
  checks: Check[] | null;
  phase: EpicPhase;
  onTab: (tab: PhaseTab) => void;
}): JSX.Element {
  const { t } = useLingui();
  const counts = useMemo(() => {
    const init: Record<CriterionKind, { done: number; total: number }> = {
      auto: { done: 0, total: 0 },
      manual: { done: 0, total: 0 },
      land: { done: 0, total: 0 },
    };
    for (const c of checks ?? []) {
      const { kind } = criterionParts(c.text);
      init[kind].total += 1;
      if (c.done) init[kind].done += 1;
    }
    return init;
  }, [checks]);
  const total = checks !== null ? checks.length : phase.checkboxesTotal;
  const autoLabel = t`${counts.auto.done}/${counts.auto.total} auto`;
  const manualLabel = t`${counts.manual.done}/${counts.manual.total} manual`;
  const landLabel = t`${counts.land.done}/${counts.land.total} land`;
  return (
    <div className="rounded-xl border border-line bg-surface px-4 py-3.5">
      <div aria-hidden="true" className="flex h-1.5 w-full gap-px overflow-hidden rounded-full bg-line">
        <span className="bg-ink-faint" style={{ flexGrow: counts.auto.total || 0.001 }} />
        <span className="bg-brand" style={{ flexGrow: counts.manual.total || 0.001 }} />
        <span className="bg-blue" style={{ flexGrow: counts.land.total || 0.001 }} />
      </div>
      <div className="mt-2.5 flex flex-wrap gap-x-3 gap-y-1 font-mono text-[11px] text-ink-dim">
        <span>{autoLabel}</span>
        <span>{manualLabel}</span>
        <span>{landLabel}</span>
      </div>
      <button
        type="button"
        onClick={() => onTab('criteria')}
        className="mt-2.5 font-mono text-[11px] text-brand hover:underline"
      >
        {t`all ${total} criteria →`}
      </button>
    </div>
  );
}

/** The side column's forecast-vs-actual summary: the surprise chip plus the
 * story's one-line headline, opening the Forecast tab. */
function ForecastSummary({ phase, onTab }: { phase: EpicPhase; onTab: (tab: PhaseTab) => void }): JSX.Element | null {
  const story = forecastStory(phase);
  if (story === null) return null;
  return (
    <div className="space-y-1.5">
      <SurpriseChip phase={phase} onOpen={() => onTab('forecast')} />
      <p className="text-[11.5px] leading-[1.5] text-ink-3">{story.headline}</p>
    </div>
  );
}

/** The side column's runs mini-timeline: each run, oldest first, opening Runs. */
function RunsMiniTimeline({
  sessions,
  phase,
  now,
  onTab,
}: {
  sessions: readonly Session[] | null;
  phase: EpicPhase;
  now: number;
  onTab: (tab: PhaseTab) => void;
}): JSX.Element | null {
  const { t } = useLingui();
  const runs = phaseRuns(sessions, phase.id);
  if (runs.length === 0) return null;
  return (
    <button
      type="button"
      onClick={() => onTab('runs')}
      className="flex w-full flex-col items-start gap-1 text-left font-mono text-[10.5px] text-ink-dim transition-colors hover:text-brand"
    >
      {runs.map((r) => (
        <span key={r.id}>
          {fmtAgo(r.startedAt)} · {runSpan(r, now)}
        </span>
      ))}
      <span className="text-ink-faint">{t`see all runs →`}</span>
    </button>
  );
}

/** The side column's dependency chain: `#a ✓ → #b ✓ → this → #next`. */
function DependencyChain({ epic, phase }: { epic: Epic; phase: EpicPhase }): JSX.Element | null {
  const { t } = useLingui();
  const resolvedSeqs = useMemo(() => computeResolvedSeqs(epic.phases), [epic.phases]);
  const at = epic.phases.findIndex((p) => p.seq === phase.seq);
  const next = at >= 0 ? epic.phases[at + 1] : undefined;
  if (phase.dependsOn.length === 0 && next === undefined) return null;
  return (
    <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10.5px] text-ink-faint">
      {phase.dependsOn.map((seq) => (
        <span key={seq} className="inline-flex items-center gap-1.5">
          <span className={resolvedSeqs.has(seq) ? 'text-green' : 'text-ink-faint'}>
            #{seq} {resolvedSeqs.has(seq) ? '✓' : '·'}
          </span>
          <span aria-hidden="true">→</span>
        </span>
      ))}
      <span className="font-semibold text-ink">{t`this`}</span>
      {next !== undefined && (
        <>
          <span aria-hidden="true">→</span>
          <span>#{next.seq}</span>
        </>
      )}
    </div>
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
  terms?: ProviderTerms | null;
  decisionHref?: (d: DecisionHoldRef) => string | null;
  onAnswer?: () => void;
}

export function PhaseOverviewTab({
  epic,
  phase,
  doc,
  checks,
  sessions,
  now,
  onTab,
  terms = null,
  decisionHref,
  onAnswer,
}: PhaseOverviewTabProps): JSX.Element {
  const { t } = useLingui();
  return (
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-[minmax(0,1fr)_280px]">
      <div className="min-w-0 space-y-4">
        <GoalCard taskId={epic.taskId} phase={phase} doc={doc} />
        <PhaseCard
          embedded
          phase={phase}
          {...(phase.completionReport !== null ? { report: <Markdown text={phase.completionReport} softWrap /> } : {})}
          terms={terms}
          {...(decisionHref !== undefined ? { decisionHref } : {})}
          stopHref={null}
          {...(onAnswer !== undefined ? { onAnswer } : {})}
        />
        <WorkaroundHits
          phaseId={phase.id}
          // A daemon older than migration 0120 sends neither field.
          hits={phase.workaroundHits ?? []}
          total={phase.workaroundTotal ?? 0}
        />
        <CriteriaSummaryCard checks={checks} phase={phase} onTab={onTab} />
      </div>
      <div className="min-w-0 space-y-4">
        <div>
          <div className="mb-1.5 font-mono text-[10px] uppercase tracking-wider text-ink-faint">{t`forecast`}</div>
          <ForecastSummary phase={phase} onTab={onTab} />
        </div>
        <div>
          <div className="mb-1.5 font-mono text-[10px] uppercase tracking-wider text-ink-faint">{t`runs`}</div>
          <RunsMiniTimeline sessions={sessions} phase={phase} now={now} onTab={onTab} />
        </div>
        <div>
          <div className="mb-1.5 font-mono text-[10px] uppercase tracking-wider text-ink-faint">{t`dependencies`}</div>
          <DependencyChain epic={epic} phase={phase} />
        </div>
      </div>
    </div>
  );
}
