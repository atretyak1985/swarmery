// The phase header's pipeline strip (plan phase 1, D-1): six steps — deps,
// tests first, implement, verify, review, land — each a thin bar, a mark, its
// name and a one-line meta, so where the phase stands reads at a glance without
// opening the "Why it is stuck" block or the Review tab's checks. A step whose
// detail lives on one of this phase's own tabs is one click away; `deps` has no
// tab of its own (its detail is the dependency link in the state block above)
// and stays plain text.

import { useLingui } from '@lingui/react/macro';
import { Link } from 'react-router-dom';
import type { EpicPhase, PhaseState } from '../../api/types';
import { phasePipeline, type PipelineStepStatus } from './phasePipelineModel';
import type { PhaseTab } from './PhasePanel';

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

const STEP_CLASS =
  'flex min-w-0 flex-col items-stretch gap-1 rounded-sm bg-transparent p-0 text-left';

export function PhasePipeline({
  phase,
  state,
  onTab,
  tabHref,
}: {
  phase: EpicPhase;
  state: PhaseState;
  onTab: (tab: PhaseTab) => void;
  /** Each tab's URL — when given, a step with a target is a real link. */
  tabHref?: ((tab: PhaseTab) => string) | undefined;
}): JSX.Element {
  const { t } = useLingui();
  const steps = phasePipeline(phase, state);
  return (
    <div aria-label={t`phase pipeline`} className="mb-5 grid grid-cols-6 gap-2.5">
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
            <span className="flex items-center gap-1 font-mono text-[11px] leading-[normal] text-ink">
              <span aria-hidden="true" className={`font-bold ${MARK_TONE[step.status]}`}>
                {MARK[step.status]}
              </span>
              <span className="truncate">{step.label}</span>
            </span>
            {step.meta !== '' && <span className="truncate font-mono text-[9.5px] text-ink-faint">{step.meta}</span>}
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
    </div>
  );
}
