// The Criteria tab (plan phase 3 — criteria-tab redesign; plan phase 11 —
// one card with legend, counted filters and evidence rows, mockup artboard
// "Критерії"): one `PhaseSection` card holding a segmented progress bar (one
// tick per criterion, coloured by its state), a colour legend, a group filter
// kept in the URL (`crit=`, every chip carrying its own count), and groups —
// auto / manual / land — each with its own done/total count and a one-line
// hint on who closes it. The command pulled out of each criterion onto its
// own code line, and one evidence line under each row saying who or what
// closes it. Ticking, lint and the [LAND] action are unchanged — moved here
// as-is from the pre-redesign tab, never touched by this pass.

import { Trans, useLingui } from '@lingui/react/macro';
import type { ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import type { CriterionEdit, Epic, EpicPhase, ProviderTerms } from '../../api/types';
import { Loading } from '../../components/ui';
import { fmtTime } from '../../lib/format';
import { InlineMarkdown } from '../../lib/markdown';
import { CheckCheckoutCard, CheckCommands } from './CheckCheckoutCard';
import { criterionEvidence, splitCriterion } from './criteriaModel';
import { CriterionLint } from './CriterionLint';
import { CriterionRestoredMark } from './CriterionRestoredMark';
import { DeferredTickNote } from './DeferredTickNote';
import { LandCriterionAction } from './LandCriterionAction';
import { MonoNote, PhaseSection } from './PhaseSection';
import type { Check } from './planDetailShell';
import { type ReadyCheckout, useCheckCheckout } from './useCheckCheckout';

export type CriterionKind = 'auto' | 'manual' | 'land';

/** The row's right-hand tag colour, by class (mockup: grey auto, brand
 *  manual, blue land — plain mono text, no chip border). */
const KIND_TAG_COLOR: Record<CriterionKind, string> = {
  auto: 'text-ink-dim',
  manual: 'text-brand',
  land: 'text-blue',
};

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

/** One row's (and bar segment's) tone: green once ticked; while open, blue
 *  for a TDD phase whose test-writer stage already committed the failing
 *  tests (the criterion is "written but still red"); grey otherwise.
 *  Heuristic — no field marks "the first commit landed" directly, only that
 *  the test-writer stage ran and left a commit (plan D-3's posterior risk
 *  note). */
export function segmentTone(c: Check, phase: Pick<EpicPhase, 'tddMode' | 'testWriter'>): 'green' | 'blue' | 'grey' {
  if (c.done) return 'green';
  if (phase.tddMode === 'on' && (phase.testWriter?.commit ?? '') !== '') return 'blue';
  return 'grey';
}

export const SEGMENT_FILL: Record<'green' | 'blue' | 'grey', string> = {
  green: 'bg-green',
  blue: 'bg-blue',
  grey: 'bg-line-strong',
};

const BOX_BORDER: Record<'green' | 'blue' | 'grey', string> = {
  green: 'border-green',
  blue: 'border-blue',
  grey: 'border-line-strong',
};

function CriteriaBar({
  checks,
  phase,
}: {
  checks: readonly Check[];
  phase: Pick<EpicPhase, 'tddMode' | 'testWriter'>;
}): JSX.Element {
  return (
    <div className="flex h-2 gap-1" aria-hidden="true">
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

/** The bar's colour key (mockup: blue "test written, still red", grey "not
 *  started", green "verified"). */
function Legend(): JSX.Element {
  return (
    <div className="flex flex-wrap gap-4 font-mono text-[11.5px] text-ink-dim">
      <span>
        <span className="text-blue">■</span> <Trans>test written, still red</Trans>
      </span>
      <span>
        <span className="text-line-strong">■</span> <Trans>not started</Trans>
      </span>
      <span>
        <span className="text-green">■</span> <Trans>verified</Trans>
      </span>
    </div>
  );
}

const CHIP_BTN =
  'rounded-full border px-2 py-0.5 font-mono text-[10.5px] leading-[normal] text-ink transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand';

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
    auto: t`automatic ${counts.auto}`,
    manual: t`manual ${counts.manual}`,
    land: t`land ${counts.land}`,
  };
  return (
    <div className="flex flex-wrap gap-1.5">
      {CRIT_FILTERS.map((f) => (
        <button
          key={f}
          type="button"
          aria-pressed={active === f}
          onClick={() => onSelect(f)}
          className={`${CHIP_BTN} ${active === f ? 'border-ink-dim bg-line-strong' : 'border-line bg-transparent hover:bg-surface2'}`}
        >
          {LABEL[f]}
        </button>
      ))}
    </div>
  );
}

/** Acceptance criteria, ticked in the doc (the box flips that exact line). `lint`
 * renders under a row (the class-marker hint) and `action` under it (the [LAND]
 * action) — beside the box, never instead of it. `evidence` is the one-line
 * answer to "why is this row in the state it's in". */
function ChecksList({
  checks,
  phase,
  onToggle,
  busyLine,
  lint,
  action,
  evidence,
  checkout,
}: {
  checks: Check[];
  phase: Pick<EpicPhase, 'tddMode' | 'testWriter'>;
  onToggle: (c: Check) => void;
  busyLine: number | null;
  lint: (c: Check) => ReactNode;
  action: (c: Check) => ReactNode;
  evidence: (c: Check, kind: CriterionKind) => string;
  /** The phase's check checkout (plan 102): a `[MANUAL]` row lists every
   *  command, each with a copy button once the checkout is ready. */
  checkout: ReadyCheckout | null;
}): JSX.Element {
  const { t } = useLingui();
  const TAG_LABEL: Record<CriterionKind, string> = {
    auto: t`auto`,
    manual: t`manual`,
    land: t({ message: 'land', context: 'criteria row tag: the [LAND] class' }),
  };
  return (
    <ul className="m-0 list-none p-0">
      {checks.map((c) => {
        const { kind, text } = criterionParts(c.text);
        const { prose, command, commands, tags } = splitCriterion(text);
        const tone = segmentTone(c, phase);
        return (
          <li
            key={c.line}
            className="grid grid-cols-[18px_minmax(0,1fr)_auto] items-start gap-3 border-t border-line py-[10px]"
          >
            <button
              type="button"
              disabled={busyLine === c.line}
              aria-pressed={c.done}
              aria-label={text}
              onClick={() => onToggle(c)}
              data-tip={c.done ? t`un-tick this criterion in the doc` : t`tick this criterion in the doc`}
              className={`mt-px size-4 cursor-pointer rounded-[4px] border p-0 text-center font-mono text-[11px] leading-4 disabled:opacity-50 ${
                c.done ? 'border-green bg-green-bg text-green' : `bg-transparent text-transparent ${BOX_BORDER[tone]}`
              }`}
            >
              <span aria-hidden="true">✓</span>
            </button>
            <div className="min-w-0">
              <div className={`text-[14px] leading-normal break-words ${c.done ? 'text-ink-dim' : 'text-ink'}`}>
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
              {kind === 'manual' && <CheckCommands commands={commands} checkout={checkout} />}
              {kind !== 'manual' && command !== null && (
                <code className="mt-1 block w-fit rounded bg-surface2 px-1.5 py-0.5 font-mono text-[12px] text-ink-2">
                  {command}
                </code>
              )}
              <div className="mt-0.5 text-[12.5px] text-ink-dim">{evidence(c, kind)}</div>
              {lint(c)}
              {action(c)}
            </div>
            <span className={`font-mono text-[11px] leading-[normal] whitespace-nowrap ${KIND_TAG_COLOR[kind]}`}>
              {TAG_LABEL[kind]}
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
  deferred,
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
  /** Lines whose tick waits for the run's checks to end. */
  deferred: ReadonlySet<number>;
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
  const GROUP_HINT: Record<CriterionKind, string> = {
    auto: t`checked by the verifier`,
    manual: t`only you can tick`,
    land: t`closes on landing`,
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
  const doneCount = (checks ?? []).filter((c) => c.done).length;
  const openManual = byKind.manual.filter((c) => !c.done).length;
  const check = useCheckCheckout(epic.taskId, phase.id, openManual > 0);
  const statusText =
    phase.verifyVerdict === null
      ? t`the verifier has not run yet`
      : phase.verifyVerdict === 'fail'
        ? t`verification failed`
        : phase.verifyVerdict === 'inconclusive'
          ? t`verification inconclusive`
          : phase.runEndedAt !== null
            ? t`verified ${fmtTime(phase.runEndedAt)}`
            : t`verified`;
  const note = t`${doneCount} of ${counts.all} · ${statusText}`;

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
      <PhaseSection
        title={t`Acceptance criteria`}
        right={checks !== null && checks.length > 0 ? <MonoNote>{note}</MonoNote> : undefined}
      >
        {checks === null ? (
          <Loading label={t`criteria…`} />
        ) : checks.length === 0 ? (
          <div className="font-mono text-[11.5px] text-ink-faint">
            <Trans>no checkboxes in this doc</Trans>
          </div>
        ) : (
          <>
            <CriteriaBar checks={checks} phase={phase} />
            <Legend />
            <FilterChips active={filter} counts={counts} onSelect={setFilter} />
            {KIND_ORDER.filter((kind) => filter === 'all' || filter === kind).map((kind) => {
              const group = byKind[kind];
              if (group.length === 0) return null;
              const groupDone = group.filter((c) => c.done).length;
              return (
                <div key={kind} className="flex flex-col gap-0.5">
                  <div className="flex flex-wrap items-center gap-2.5 py-1.5">
                    <h3 className="font-mono text-[11px] font-bold tracking-wide text-ink-2 uppercase">
                      {GROUP_TITLE[kind]}
                    </h3>
                    <span className="font-mono text-[11px] text-ink-dim">
                      {groupDone}/{group.length}
                    </span>
                    <span className="text-[12.5px] text-ink-dim">{GROUP_HINT[kind]}</span>
                  </div>
                  {kind === 'manual' && (
                    <CheckCheckoutCard view={check.view} openManual={openManual} onPrepare={check.prepare} />
                  )}
                  <ChecksList
                    checks={group}
                    phase={phase}
                    onToggle={onToggle}
                    busyLine={busyLine}
                    checkout={check.checkout}
                    evidence={(c, k) => criterionEvidence(c, phase, { kind: k })}
                    lint={(c) => (
                      <>
                        {deferred.has(c.line) && <DeferredTickNote />}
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
        <div className="font-mono text-[10.5px] leading-[normal] text-ink-faint">
          <Trans>auto criteria are checked by the verifier · [MANUAL] only you can tick · [LAND] closes on landing</Trans>
        </div>
      </PhaseSection>
    </>
  );
}
