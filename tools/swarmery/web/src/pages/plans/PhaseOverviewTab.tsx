// The Overview tab (plan phase 2, SC-3, mockup artboard "Огляд"): every block
// is a card — the phase's goal with a plain-words / technical switch and the
// spec criteria it covers, the phase status (its decisions, guard stop and
// meta), the «worth checking» card, the criteria summary, and a side column of
// what the other tabs hold in full (forecast vs actual, runs, dependencies).

import { useLingui } from '@lingui/react/macro';
import { useMemo, useState } from 'react';
import type { DecisionHoldRef, Epic, EpicPhase, ProviderTerms, Session } from '../../api/types';
import { Markdown } from '../../lib/markdown';
import { type CriterionKind, criterionParts } from './PhaseCriteriaTab';
import { TruncatedText } from '../../components/TruncatedText';
import { ForecastFactCard } from './ForecastFactCard';
import { DependenciesCard, RunsCard } from './PhaseSideCards';
import { PhaseCard } from './PhaseCard';
import { PhaseSection } from './PhaseSection';
import type { PhaseTab } from './PhasePanel';
import type { Check } from './planDetailShell';
import { extractSection, phaseGoal } from './planModel';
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

const SEGMENT_BTN = 'px-3.5 py-1.5 text-[13px] transition-colors';
const SEGMENT_ON = 'bg-surface2 text-ink';
const SEGMENT_OFF = 'bg-transparent text-ink-dim hover:text-ink';

/** The goal card «Що робить ця фаза»: the doc's `## In plain words` (or the
 * generated summary) and its `## Goal`/`## Objective`, one shown at a time
 * behind a segmented switch, and the spec criteria this phase covers as chips. */
function GoalCard({
  epic,
  phase,
  doc,
}: {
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
  const covers = (epic.spec?.criteria ?? []).filter((c) => c.coveredBy.includes(phase.seq));

  const toggle = (
    <div className="inline-flex overflow-hidden rounded-lg border border-line-strong">
      <button
        type="button"
        aria-pressed={lang === 'simple'}
        onClick={() => choose('simple')}
        className={`${SEGMENT_BTN} ${lang === 'simple' ? SEGMENT_ON : SEGMENT_OFF}`}
      >
        {t`plain words`}
      </button>
      <button
        type="button"
        aria-pressed={lang === 'technical'}
        onClick={() => choose('technical')}
        className={`${SEGMENT_BTN} border-l border-line-strong ${lang === 'technical' ? SEGMENT_ON : SEGMENT_OFF}`}
      >
        {t`technical`}
      </button>
    </div>
  );

  return (
    <PhaseSection title={t`What this phase does`} right={toggle}>
      <div className="max-w-[72ch] text-[15px] leading-[1.75] text-pretty text-ink">
        {lang === 'simple' ? (
          plainSection !== null ? (
            <Markdown text={plainSection} softWrap />
          ) : (
            <PlainSummary taskId={epic.taskId} kind="phase" path={phase.docRelPath} version={phase.docUpdatedAt} />
          )
        ) : goal !== null ? (
          <Markdown text={goal} softWrap />
        ) : (
          <span className="font-mono text-[11.5px] text-ink-faint">{t`this phase doc states no goal`}</span>
        )}
      </div>
      {covers.length > 0 && (
        <ul aria-label={t`spec criteria this phase covers`} className="flex flex-wrap gap-2">
          {covers.map((c) => (
            <li
              key={c.cid}
              className="inline-flex min-w-0 max-w-full rounded-full border border-line-strong px-3 py-1 font-mono text-[12.5px] text-ink-2 sm:max-w-[40ch]"
            >
              <TruncatedText text={`${c.cid} ${c.text}`} mono />
            </li>
          ))}
        </ul>
      )}
    </PhaseSection>
  );
}

/** The compact criteria card «Критерії приймання»: one cell per criterion
 * (filled when met), then a tile per class — auto, manual, land — with its
 * count and who closes it, and the switch to the full Criteria tab. */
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
  const done = checks !== null ? checks.filter((c) => c.done).length : phase.checkboxesDone;
  const cells = Array.from({ length: total }, (_, i) => i < done);
  const tiles: { kind: CriterionKind; label: string; hint: string }[] = [
    { kind: 'auto', label: t`automatic`, hint: t`checked by the verifier` },
    { kind: 'manual', label: t({ message: 'manual', context: 'criteria class tile' }), hint: t`only you tick these` },
    { kind: 'land', label: t`landing`, hint: t`closes when the change lands` },
  ];
  return (
    <PhaseSection
      title={t`Acceptance criteria`}
      right={
        <button
          type="button"
          onClick={() => onTab('criteria')}
          className="font-mono text-[13px] text-brand hover:underline"
        >
          {t`all ${total} criteria →`}
        </button>
      }
    >
      {total > 0 && (
        <div
          role="meter"
          aria-label={t`criteria met`}
          aria-valuemin={0}
          aria-valuemax={total}
          aria-valuenow={done}
          className="flex w-full gap-1"
        >
          {cells.map((met, i) => (
            <span
              key={i}
              data-met={met ? '' : undefined}
              className={`block h-[8px] min-w-0 flex-1 rounded-sm ${met ? 'bg-blue' : 'bg-surface2'}`}
            />
          ))}
        </div>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        {tiles.map((tile) => (
          <div key={tile.kind} data-criteria-kind={tile.kind} className="rounded-lg border border-line px-4 py-3.5">
            <div className="font-mono text-[11px] uppercase tracking-[0.14em] text-ink-2">{tile.label}</div>
            <div className="mt-1.5 text-[22px] font-bold text-ink tabular-nums">
              {counts[tile.kind].done}/{counts[tile.kind].total}
            </div>
            <div className="mt-1 text-[13px] leading-[1.45] text-ink-dim">{tile.hint}</div>
          </div>
        ))}
      </div>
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
    <div className="grid grid-cols-1 gap-5 lg:grid-cols-[minmax(0,1fr)_320px]">
      <div className="min-w-0 space-y-4">
        <GoalCard epic={epic} phase={phase} doc={doc} />
        <PhaseSection title={t`Phase status`}>
          <PhaseCard
            embedded
            phase={phase}
            {...(phase.completionReport != null ? { report: <Markdown text={phase.completionReport} softWrap /> } : {})}
            terms={terms}
            {...(decisionHref !== undefined ? { decisionHref } : {})}
            stopHref={null}
            {...(onAnswer !== undefined ? { onAnswer } : {})}
          />
        </PhaseSection>
        <WorkaroundHits
          phaseId={phase.id}
          // A daemon older than migration 0120 sends neither field.
          hits={phase.workaroundHits ?? []}
          total={phase.workaroundTotal ?? 0}
        />
        <CriteriaSummaryCard checks={checks} phase={phase} onTab={onTab} />
      </div>
      <div className="min-w-0 space-y-4">
        <ForecastFactCard phase={phase} sessions={sessions} now={now} onTab={onTab} />
        <RunsCard sessions={sessions} phase={phase} now={now} onTab={onTab} />
        <DependenciesCard epic={epic} phase={phase} />
      </div>
    </div>
  );
}
