// The phase page's pipeline card (plan phase 1, D-1; plan phase 9, mockup
// header): six steps — deps, tests first, implement, verify, review, land —
// each a thin bar, a mark, its name and a one-line meta, so where the phase
// stands reads at a glance without opening the "Why it is stuck" block or the
// Review tab's checks. A step whose detail lives on one of this phase's own
// tabs is one click away; `deps` has no tab of its own (its detail is the
// dependency link in the state block above) and stays plain text.
//
// The card itself is a `PhaseSection` titled «Конвеєр фази», with the numbers
// the header strip used to carry — spent, runs, forecast band — as its right-
// hand `MonoNote` (D-16). While `/state` has not loaded yet, six grey skeleton
// steps hold the card's shape instead of rendering nothing.

import { useLingui } from '@lingui/react/macro';
import { Link } from 'react-router-dom';
import type { EpicPhase, PhaseState } from '../../api/types';
import { TruncatedText } from '../../components/TruncatedText';
import { phasePipeline, type PipelineStepStatus } from './phasePipelineModel';
import type { PhaseTab } from './PhasePanel';
import { MonoNote, PhaseSection, SectionLabel } from './PhaseSection';

const BAR_TONE: Record<PipelineStepStatus, string> = {
  done: 'bg-green',
  active: 'bg-blue',
  blocked: 'bg-red',
  waiting: 'bg-line-strong',
  skipped: 'bg-ink-faint',
  off: 'bg-line',
};

const MARK: Record<PipelineStepStatus, string> = {
  done: '✓',
  active: '…',
  blocked: '✗',
  waiting: '·',
  skipped: '–',
  off: '–',
};

const MARK_TONE: Record<PipelineStepStatus, string> = {
  done: 'text-green',
  active: 'text-blue',
  blocked: 'text-red',
  waiting: 'text-ink-faint',
  skipped: 'text-ink-faint',
  off: 'text-ink-faint',
};

const NAME_TONE: Record<PipelineStepStatus, string> = {
  done: 'text-ink',
  active: 'text-ink',
  blocked: 'text-ink',
  waiting: 'text-ink-dim',
  skipped: 'text-ink-dim',
  off: 'text-ink-dim',
};

const STEP_CLASS =
  'flex min-w-0 flex-col items-stretch gap-2 rounded-sm bg-transparent p-0 text-left';

const SKELETON_STEPS = Array.from({ length: 6 }, (_, i) => i);

export function PhasePipeline({
  phase,
  state,
  onTab,
  tabHref,
  note,
  bare = false,
}: {
  phase: EpicPhase;
  /** null while `/state` has not loaded yet — a skeleton stands in for the steps. */
  state: PhaseState | null;
  onTab: (tab: PhaseTab) => void;
  /** Each tab's URL — when given, a step with a target is a real link. */
  tabHref?: ((tab: PhaseTab) => string) | undefined;
  /** The card's right-hand note — spent, runs, forecast band (D-16). */
  note?: string | undefined;
  /** The steps alone, without the titled card: a host that draws its own box
   *  (the «Потребує вас» decision card, plan 097). */
  bare?: boolean;
}): JSX.Element {
  const { t } = useLingui();
  const frame = (children: JSX.Element, right?: string): JSX.Element =>
    bare ? (
      children
    ) : (
      <PhaseSection
        title={<SectionLabel>{t`Phase pipeline`}</SectionLabel>}
        right={right !== undefined && right !== '' ? <MonoNote>{right}</MonoNote> : undefined}
      >
        {children}
      </PhaseSection>
    );
  if (state === null) {
    return frame(
        <div aria-label={t`phase pipeline`} className="grid grid-cols-6 gap-1.5">
          {SKELETON_STEPS.map((i) => (
            <div key={i} className={STEP_CLASS} data-status="off">
              <span aria-hidden="true" className="block h-[6px] w-full animate-pulse rounded-full bg-line" />
              <span className="block h-[14px] w-3/4 animate-pulse rounded-sm bg-line" aria-hidden="true" />
              <span className="block h-[11px] w-1/2 animate-pulse rounded-sm bg-line" aria-hidden="true" />
            </div>
          ))}
        </div>,
    );
  }
  const steps = phasePipeline(phase, state);
  return frame(
      <div aria-label={t`phase pipeline`} className="grid grid-cols-6 gap-1.5">
      {steps.map((step) => {
        const body = (
          <>
            <span aria-hidden="true" className="relative block h-[6px] w-full overflow-hidden rounded-full bg-line">
              <span
                className={`absolute inset-y-0 left-0 rounded-full ${BAR_TONE[step.status]} ${
                  step.status === 'active' ? 'w-1/2' : 'w-full'
                }`}
              />
            </span>
            <span className="flex min-w-0 items-center gap-[7px]">
              <span aria-hidden="true" className={`font-mono text-[13px] font-bold ${MARK_TONE[step.status]}`}>
                {MARK[step.status]}
              </span>
              <TruncatedText text={step.label} className={`text-[14px] font-semibold ${NAME_TONE[step.status]}`} />
            </span>
            {step.meta !== '' && (
              <TruncatedText text={step.meta} mono className="font-mono text-[11.5px] leading-[1.45] text-ink-dim" />
            )}
          </>
        );
        if (step.target === null) {
          return (
            <div key={step.key} data-status={step.status} className={STEP_CLASS}>
              {body}
            </div>
          );
        }
        const target = step.target;
        return tabHref !== undefined ? (
          <Link key={step.key} data-status={step.status} to={tabHref(target)} className={STEP_CLASS}>
            {body}
          </Link>
        ) : (
          <button
            key={step.key}
            type="button"
            data-status={step.status}
            onClick={() => onTab(target)}
            className={STEP_CLASS}
          >
            {body}
          </button>
        );
      })}
      </div>,
    note,
  );
}
