// The Criteria tab (plan phase 3 — criteria-tab redesign, mockup artboard
// "Критерії"): criteria grouped by class (auto / manual / land), a segmented
// progress bar (one tick per criterion, coloured by its state) above a group
// filter kept in the URL (`crit=`), the command pulled out of each criterion
// onto its own code line, and one evidence line under each row saying who or
// what closes it. Ticking, lint and the [LAND] action are unchanged — moved
// here as-is from the pre-redesign tab, never touched by this pass.

import { Trans, useLingui } from '@lingui/react/macro';
import type { ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import type { CriterionEdit, Epic, EpicPhase, ProviderTerms } from '../../api/types';
import { Loading } from '../../components/ui';
import { InlineMarkdown } from '../../lib/markdown';
import { criterionEvidence, splitCriterion } from './criteriaModel';
import { CriterionLint } from './CriterionLint';
import { CriterionRestoredMark } from './CriterionRestoredMark';
import { LandCriterionAction } from './LandCriterionAction';
import type { Check } from './planDetailShell';

export type CriterionKind = 'auto' | 'manual' | 'land';

export const KIND_CHIP: Record<CriterionKind, string> = {
  auto: 'rounded-full border-line-strong text-ink-faint',
  manual: 'rounded-[3px] border-brand text-brand',
  land: 'rounded-full border-blue text-blue',
};

const KIND_MARK = {
  manual: '[MANUAL]', // i18n-ignore — the doc's own marker
  land: '[LAND]', // i18n-ignore — the doc's own marker
} as const;

const KIND_TAG = /\[(MANUAL|LAND)\]/i;

/** The doc's `[MANUAL]`/`[LAND]` marker, and the criterion without it. */
export function criterionParts(text: string): { kind: CriterionKind; text: string } {
  const tag = KIND_TAG.exec(text)?.[1]?.toUpperCase();
  const kind: CriterionKind = tag === 'MANUAL' ? 'manual' : tag === 'LAND' ? 'land' : 'auto';
  return { kind, text: text.replace(KIND_TAG, '').replace(/\s+/g, ' ').trim() };
}

const KIND_ORDER: readonly CriterionKind[] = ['auto', 'manual', 'land'];

/** The filter chips: `all` first (the only one carrying a count in its
 *  label), then one per class. Kept in the URL (`?crit=`) so a reload or a
 *  shared link restores the same view; `all` is the default and never
 *  written to the URL. */
type CritFilter = 'all' | CriterionKind;
const CRIT_FILTERS: readonly CritFilter[] = ['all', 'auto', 'manual', 'land'];

function isCritFilter(raw: string | null): raw is CritFilter {
  return raw !== null && (CRIT_FILTERS as readonly string[]).includes(raw);
}

/** One row's segment colour: green once ticked; while open, blue for a TDD
 *  phase whose test-writer stage already committed the failing tests (the
 *  criterion is "written but still red"); grey otherwise. Heuristic — no field
 *  marks "the first commit landed" directly, only that the test-writer stage
 *  ran and left a commit (plan D-3's posterior risk note). */
export function segmentTone(c: Check, phase: Pick<EpicPhase, 'tddMode' | 'testWriter'>): 'green' | 'blue' | 'grey' {
  if (c.done) return 'green';
  if (phase.tddMode === 'on' && (phase.testWriter?.commit ?? '') !== '') return 'blue';
  return 'grey';
}

export const SEGMENT_FILL: Record<'green' | 'blue' | 'grey', string> = {
  green: 'bg-green',
  blue: 'bg-blue',
  grey: 'bg-line',
};

function CriteriaBar({
  checks,
  phase,
}: {
  checks: readonly Check[];
  phase: Pick<EpicPhase, 'tddMode' | 'testWriter'>;
}): JSX.Element {
  return (
    <div className="mb-3 flex h-1.5 gap-[2px]" aria-hidden="true">
      {checks.map((c) => (
        <span
          key={c.line}
          data-testid="criteria-segment"
          className={`h-full flex-1 rounded-[1px] ${SEGMENT_FILL[segmentTone(c, phase)]}`}
        />
      ))}
    </div>
  );
}

const CHIP_BTN =
  'rounded-full border px-2 py-0.5 font-mono text-[10.5px] leading-[normal] transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand';

function FilterChips({
  active,
  counts,
  onSelect,
}: {
  active: CritFilter;
  counts: Record<CritFilter, number>;
  onSelect: (f: CritFilter) => void;
}): JSX.Element {
  const { t } = useLingui();
  const LABEL: Record<CritFilter, string> = {
    all: t`all ${counts.all}`,
    auto: t`automatic`,
    manual: t`manual`,
    land: t({ message: 'land', context: 'criteria filter chip: the [LAND] class' }),
  };
  return (
    <div className="mb-3 flex flex-wrap gap-1.5">
      {CRIT_FILTERS.map((f) => (
        <button
          key={f}
          type="button"
          aria-pressed={active === f}
          onClick={() => onSelect(f)}
          className={`${CHIP_BTN} ${active === f ? 'border-brand bg-brand/10 text-brand' : 'border-line text-ink-faint hover:bg-surface2'}`}
        >
          {LABEL[f]}
        </button>
      ))}
    </div>
  );
}

/** Acceptance criteria, ticked in the doc (the box flips that exact line). `lint`
 * renders under a row (the class-marker hint) and `action` under it (the [LAND]
 * action) — beside the box, never instead of it. `evidence` is the new one-line
 * answer to "why is this row in the state it's in". */
function ChecksList({
  checks,
  onToggle,
  busyLine,
  lint,
  action,
  evidence,
}: {
  checks: Check[];
  onToggle: (c: Check) => void;
  busyLine: number | null;
  lint: (c: Check) => ReactNode;
  action: (c: Check) => ReactNode;
  evidence: (c: Check, kind: CriterionKind) => string;
}): JSX.Element {
  const { t } = useLingui();
  return (
    <ul className="m-0 list-none p-0">
      {checks.map((c) => {
        const { kind, text } = criterionParts(c.text);
        const { prose, command, tags } = splitCriterion(text);
        return (
          <li
            key={c.line}
            className="grid grid-cols-[18px_minmax(0,1fr)_auto] items-start gap-3 border-b border-line py-[9px]"
          >
            <button
              type="button"
              disabled={busyLine === c.line}
              aria-pressed={c.done}
              aria-label={text}
              onClick={() => onToggle(c)}
              data-tip={c.done ? t`un-tick this criterion in the doc` : t`tick this criterion in the doc`}
              className={`mt-px size-4 cursor-pointer rounded-[4px] border p-0 text-center font-mono text-[11px] leading-4 disabled:opacity-50 ${
                c.done
                  ? 'border-green bg-green-bg text-green'
                  : `bg-transparent text-transparent ${kind === 'manual' ? 'border-brand' : 'border-line-strong'}`
              }`}
            >
              <span aria-hidden="true">✓</span>
            </button>
            <div className="min-w-0">
              <div className={`text-[13px] leading-normal break-words ${c.done ? 'text-ink-dim' : 'text-ink'}`}>
                <InlineMarkdown text={prose} />
                {tags.map((tag) => (
                  <span
                    key={tag}
                    className="ml-1.5 inline-block rounded border border-line px-1 py-px align-middle font-mono text-[10px] text-ink-faint"
                  >
                    {tag}
                  </span>
                ))}
              </div>
              {command !== null && (
                <code className="mt-1 block w-fit rounded bg-surface2 px-1.5 py-0.5 font-mono text-[11px] text-ink-2">
                  {command}
                </code>
              )}
              <div className="mt-0.5 font-mono text-[10.5px] text-ink-faint">{evidence(c, kind)}</div>
              {lint(c)}
              {action(c)}
            </div>
            <span
              className={`border px-[7px] py-px font-mono text-[10px] leading-[normal] font-bold whitespace-nowrap ${KIND_CHIP[kind]}`}
            >
              {kind === 'auto' ? t`auto` : KIND_MARK[kind]}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

export function PhaseCriteriaTab({
  epic,
  phase,
  doc,
  checks,
  busyLine,
  toggleErr,
  onToggle,
  restored,
  terms,
  onOpenRuns,
  onDocChanged,
  onDocPatched,
}: {
  epic: Epic;
  phase: EpicPhase;
  /** The loaded phase doc — CriterionLint's settings-citation check reads it. */
  doc: string | null;
  checks: Check[] | null;
  busyLine: number | null;
  toggleErr: string | null;
  onToggle: (c: Check) => void;
  /** The run's restored criteria (a `criteria_tampered` event). */
  restored: Map<string, CriterionEdit>;
  terms: ProviderTerms | null;
  /** A [LAND] action opens the Runs tab's review ledger (D-4). */
  onOpenRuns: () => void;
  onDocChanged: () => void;
  /** CriterionLint rewrote the doc (a class marker added by hand) — refresh it. */
  onDocPatched: (content: string) => void;
}): JSX.Element {
  const { t } = useLingui();
  const [searchParams, setSearchParams] = useSearchParams();
  const rawFilter = searchParams.get('crit');
  const filter: CritFilter = isCritFilter(rawFilter) ? rawFilter : 'all';

  const setFilter = (f: CritFilter): void => {
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev);
      if (f === 'all') next.delete('crit');
      else next.set('crit', f);
      return next;
    });
  };

  const GROUP_TITLE: Record<CriterionKind, string> = {
    auto: t`automatic`,
    manual: t`manual`,
    land: t({ message: 'land', context: 'criteria group heading: the [LAND] class' }),
  };

  const byKind: Record<CriterionKind, Check[]> = { auto: [], manual: [], land: [] };
  (checks ?? []).forEach((c) => {
    byKind[criterionParts(c.text).kind].push(c);
  });
  const counts: Record<CritFilter, number> = {
    all: (checks ?? []).length,
    auto: byKind.auto.length,
    manual: byKind.manual.length,
    land: byKind.land.length,
  };

  return (
    <>
      {toggleErr !== null && (
        <div
          role="alert"
          className="mb-4 rounded-md border border-red/40 bg-red/10 px-2.5 py-1.5 font-mono text-[10.5px] text-red"
        >
          {toggleErr}
        </div>
      )}
      <div>
        {checks === null ? (
          <Loading label={t`criteria…`} />
        ) : checks.length === 0 ? (
          <div className="font-mono text-[11.5px] text-ink-faint">
            <Trans>no checkboxes in this doc</Trans>
          </div>
        ) : (
          <>
            <CriteriaBar checks={checks} phase={phase} />
            <FilterChips active={filter} counts={counts} onSelect={setFilter} />
            {KIND_ORDER.filter((kind) => filter === 'all' || filter === kind).map((kind) => {
              const group = byKind[kind];
              if (group.length === 0) return null;
              return (
                <div key={kind} className="mb-4">
                  <h3 className="mb-1 font-mono text-[11px] font-bold tracking-wide text-ink-faint uppercase">
                    {GROUP_TITLE[kind]}
                  </h3>
                  <ChecksList
                    checks={group}
                    onToggle={onToggle}
                    busyLine={busyLine}
                    evidence={(c, k) => criterionEvidence(c, phase, { kind: k })}
                    lint={(c) => (
                      <>
                        <CriterionRestoredMark text={c.text} restored={restored} />
                        <CriterionLint
                          taskId={epic.taskId}
                          path={phase.docRelPath}
                          line={c.line}
                          text={c.text}
                          done={c.done}
                          docText={doc ?? ''}
                          onMarked={(d) => onDocPatched(d.content)}
                        />
                      </>
                    )}
                    action={(c) => (
                      <LandCriterionAction
                        epic={epic}
                        phase={phase}
                        text={c.text}
                        done={c.done}
                        terms={terms}
                        onOpenReview={onOpenRuns}
                        onDocChanged={onDocChanged}
                      />
                    )}
                  />
                </div>
              );
            })}
          </>
        )}
        <div className="mt-2.5 font-mono text-[10.5px] leading-[normal] text-ink-faint">
          <Trans>auto criteria are checked by the verifier · [MANUAL] only you can tick · [LAND] closes on landing</Trans>
        </div>
      </div>
    </>
  );
}
