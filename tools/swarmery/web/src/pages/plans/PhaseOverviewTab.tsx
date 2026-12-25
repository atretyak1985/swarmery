// The Overview tab (plan phase 2, SC-3, mockup artboard "Огляд"): every block
// is a card — the phase's goal with a plain-words / technical switch and the
// spec criteria it covers, the phase status (its decisions, guard stop and
// meta), the «worth checking» card, the criteria summary, and a side column of
// what the other tabs hold in full (forecast vs actual, runs, dependencies).

import { useLingui } from '@lingui/react/macro';
import { useMemo, useState } from 'react';
import { guardFindings, phaseGuard } from '../../api/guard';
import type { DecisionHoldRef, Epic, EpicPhase, ProviderTerms, Session } from '../../api/types';
import { Markdown } from '../../lib/markdown';
import { type CriterionKind, criterionParts } from './PhaseCriteriaTab';
import { TruncatedText } from '../../components/TruncatedText';
import { ForecastFactCard } from './ForecastFactCard';
import { DependenciesCard, RunsCard } from './PhaseSideCards';
import { PhaseCard } from './PhaseCard';
import { PhaseSection, SECTION_LINK } from './PhaseSection';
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

  const other: OverviewLang = lang === 'simple' ? 'technical' : 'simple';
  const toggle = (
    <button type="button" onClick={() => choose(other)} className={SECTION_LINK}>
      {lang === 'simple' ? t`technical →` : t`in plain words →`}
    </button>
  );

  return (
    <PhaseSection title={t`What this phase does`} right={toggle}>
      <div className="max-w-[72ch] text-[13px] leading-5 text-pretty text-ink-2">
        {lang === 'simple' ? (
          plainSection !== null ? (
            <Markdown text={plainSection} softWrap />
          ) : (
            <PlainSummary taskId={epic.taskId} kind="phase" path={phase.docRelPath} version={phase.docUpdatedAt} />
          )
        ) : goal !== null ? (
          <Markdown text={goal} softWrap />
        ) : (
          <span className="text-[13px] text-ink-dim">{t`this phase doc states no goal`}</span>
        )}
      </div>
      {covers.length > 0 && (
        <ul aria-label={t`spec criteria this phase covers`} className="flex flex-wrap gap-1.5">
          {covers.map((c) => (
            <li
              key={c.cid}
              className="inline-flex min-w-0 max-w-full rounded-md bg-surface2 px-2 py-0.5 font-mono text-[11px] text-ink-dim sm:max-w-[40ch]"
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
 * (filled when met), then a count per class — auto, manual, land — with its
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
          className={SECTION_LINK}
        >
          {t({ message: `all ${total} →`, context: 'the link to all criteria' })}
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
          className="flex w-full gap-[3px]"
        >
          {cells.map((met, i) => (
            <span
              key={i}
              data-met={met ? '' : undefined}
              className={`block h-[6px] min-w-0 flex-1 rounded-[2px] ${met ? 'bg-green' : 'bg-line-strong'}`}
            />
          ))}
        </div>
      )}
      <div className="grid grid-cols-3 gap-3">
        {tiles.map((tile) => (
          <div key={tile.kind} data-criteria-kind={tile.kind} className="flex min-w-0 flex-col gap-px">
            <span className="text-[16px] leading-[22px] font-semibold text-ink tabular-nums">
              {t`${{ met: counts[tile.kind].done }} of ${{ total: counts[tile.kind].total }}`}
            </span>
            <span className="text-[12px] leading-4 text-ink-2">{tile.label}</span>
            <span className="text-[12px] leading-4 text-ink-dim">{tile.hint}</span>
          </div>
        ))}
      </div>
    </PhaseSection>
  );
}
/** Whether the phase carries anything PhaseCard shows and the header does not: a report,
 * an open decision, a stop, a stall, what the guard refused, an off-plan verdict. */
function hasMoreToSay(phase: EpicPhase): boolean {
  return (
    phase.completionReport != null ||
    phase.guardDecision != null ||
    (phase.decisionHold?.decisions.length ?? 0) > 0 ||
    (phase.stalled ?? null) !== null ||
    phase.surprise != null ||
    guardFindings(phaseGuard(phase)) !== null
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
    <div className="@container">
    <div className="grid grid-cols-1 items-start gap-3.5 @[600px]:grid-cols-[minmax(0,1fr)_232px] @[760px]:grid-cols-[minmax(0,1fr)_272px]">
      <div className="flex min-w-0 flex-col gap-3.5">
        <WorkaroundHits
          phaseId={phase.id}
          // A daemon older than migration 0120 sends neither field.
          hits={phase.workaroundHits ?? []}
          total={phase.workaroundTotal ?? 0}
        />
        {/* The header says the state; this card is for what it has no room for. */}
        {hasMoreToSay(phase) && (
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
        )}
        <GoalCard epic={epic} phase={phase} doc={doc} />
        <CriteriaSummaryCard checks={checks} phase={phase} onTab={onTab} />
      </div>
      <div className="flex min-w-0 flex-col gap-3.5">
        <ForecastFactCard phase={phase} sessions={sessions} now={now} onTab={onTab} />
        <RunsCard sessions={sessions} phase={phase} now={now} onTab={onTab} />
        <DependenciesCard epic={epic} phase={phase} />
      </div>
    </div>
    </div>
  );
}
