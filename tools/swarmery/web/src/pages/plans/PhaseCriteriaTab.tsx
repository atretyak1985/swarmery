// The Criteria tab (plan phase 2): the doc's acceptance checkboxes, each class
// (auto / [MANUAL] / [LAND]) marked, toggleable, with its lint and its [LAND]
// action beside it — moved here as-is from the old Criteria tab body; phase 3
// redesigns it (grouping, filters, the command-as-code, one evidence line).

import { Trans, useLingui } from '@lingui/react/macro';
import type { ReactNode } from 'react';
import type { CriterionEdit, Epic, EpicPhase, ProviderTerms } from '../../api/types';
import { Loading } from '../../components/ui';
import { InlineMarkdown } from '../../lib/markdown';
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

/** Acceptance criteria, ticked in the doc (the box flips that exact line). `lint`
 * renders under a row (the class-marker hint) and `action` under it (the [LAND]
 * action) — beside the box, never instead of it. */
function ChecksList({
  checks,
  onToggle,
  busyLine,
  lint,
  action,
}: {
  checks: Check[];
  onToggle: (c: Check) => void;
  busyLine: number | null;
  lint: (c: Check) => ReactNode;
  action: (c: Check) => ReactNode;
}): JSX.Element {
  const { t } = useLingui();
  return (
    <ul className="m-0 list-none p-0">
      {checks.map((c) => {
        const { kind, text } = criterionParts(c.text);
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
                <InlineMarkdown text={text} />
              </div>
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
          <ChecksList
            checks={checks}
            onToggle={onToggle}
            busyLine={busyLine}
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
        )}
        <div className="mt-2.5 font-mono text-[10.5px] leading-[normal] text-ink-faint">
          <Trans>auto criteria are checked by the verifier · [MANUAL] only you can tick · [LAND] closes on landing</Trans>
        </div>
      </div>
    </>
  );
}
