// The phase's pipeline (D-1): six steps, deps, tests first, implement, verify, review,
// land, each a bar with its name and one line under it, so where the phase stands reads
// at a glance. A step whose detail lives on one of this phase's own tabs is one click
// away; `deps` has no tab of its own and stays plain text.
//
// The bars say what every other bar of a plan says: green is behind it, a part-filled
// green one is under way, red is stuck, grey has not begun. In a narrow container the
// names do not fit, so one line names the current step and the next.
//
// While `/state` has not loaded yet, six grey steps hold the shape.

import { useLingui } from '@lingui/react/macro';
import { Link } from 'react-router-dom';
import type { EpicPhase, PhaseState } from '../../api/types';
import { TruncatedText } from '../../components/TruncatedText';
import { phasePipeline, type PipelineStep, type PipelineStepStatus } from './phasePipelineModel';
import type { PhaseTab } from './PhasePanel';
import { runningShare } from './SegmentBar';

const BAR_FILL: Record<PipelineStepStatus, string> = {
  done: 'bg-green',
  active: 'bg-green',
  blocked: 'bg-red',
  waiting: '',
  skipped: '',
  off: '',
};

const BEGUN: ReadonlySet<PipelineStepStatus> = new Set(['done', 'active', 'blocked']);

const GRID = 'grid grid-cols-6 gap-[3px] @[560px]:gap-1.5';
const STEP_CLASS = 'flex min-w-0 flex-col items-stretch gap-px rounded-sm bg-transparent p-0 text-left';
const BAR = 'block h-[6px] w-full overflow-hidden rounded-[2px] bg-line-strong';

const SKELETON_STEPS = Array.from({ length: 6 }, (_, i) => i);

/** The step to name when only one fits: the one stuck or under way, else the first not behind. */
function currentStep(steps: readonly PipelineStep[]): number {
  const at = steps.findIndex((s) => s.status === 'blocked' || s.status === 'active');
  return at >= 0 ? at : steps.findIndex((s) => s.status === 'waiting');
}

export function PhasePipeline({
  phase,
  state,
  onTab,
  tabHref,
}: {
  phase: EpicPhase;
  /** null while `/state` has not loaded yet — a skeleton stands in for the steps. */
  state: PhaseState | null;
  onTab: (tab: PhaseTab) => void;
  /** Each tab's URL — when given, a step with a target is a real link. */
  tabHref?: ((tab: PhaseTab) => string) | undefined;
}): JSX.Element {
  const { t } = useLingui();
  if (state === null) {
    return (
      <div className="@container">
        <div aria-label={t`phase pipeline`} className={GRID}>
          {SKELETON_STEPS.map((i) => (
            <div key={i} className={STEP_CLASS} data-status="off">
              <span aria-hidden="true" className={`${BAR} animate-pulse`} />
              <span aria-hidden="true" className="mt-[5px] hidden h-[33px] @[560px]:block" />
            </div>
          ))}
        </div>
        <span aria-hidden="true" className="mt-1.5 block h-4 @[560px]:hidden" />
      </div>
    );
  }
  const steps = phasePipeline(phase, state);
  const at = currentStep(steps);
  const current = steps[at];
  const next = at < 0 ? undefined : steps.slice(at + 1).find((s) => s.status === 'waiting');
  const share = `${String(Math.round(runningShare(phase) * 100))}%`;
  const number = String(at + 1);
  const count = String(steps.length);
  const nextLabel = next?.label ?? '';

  return (
    <div className="@container">
      <div aria-label={t`phase pipeline`} className={GRID}>
        {steps.map((step) => {
          const body = (
            <>
              <span aria-hidden="true" className={BAR}>
                {BEGUN.has(step.status) && (
                  <span
                    className={`block h-full ${BAR_FILL[step.status]}`}
                    style={{ width: step.status === 'active' ? share : '100%' }}
                  />
                )}
              </span>
              <span className="sr-only mt-[5px] flex-col gap-px @[560px]:not-sr-only @[560px]:mt-[5px] @[560px]:flex">
                <TruncatedText
                  text={step.label}
                  className={`text-[12px] leading-4 font-medium ${
                    step.status === 'blocked' ? 'text-red' : BEGUN.has(step.status) ? 'text-ink' : 'text-ink-dim'
                  }`}
                />
                {step.meta !== '' && <TruncatedText text={step.meta} className="text-[12px] leading-4 text-ink-dim" />}
              </span>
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
              className={`${STEP_CLASS} cursor-pointer`}
            >
              {body}
            </button>
          );
        })}
      </div>
      {current !== undefined && (
        <div
          aria-hidden="true"
          className="mt-1.5 flex justify-between gap-3 text-[12px] leading-4 text-ink-dim @[560px]:hidden"
        >
          <span className="min-w-0 truncate">
            {t`Step ${number} of ${count}`} ·{' '}
            <span className={`font-medium ${current.status === 'blocked' ? 'text-red' : 'text-ink'}`}>{current.label}</span>
          </span>
          {next !== undefined && <span className="shrink-0">{t`next ${nextLabel}`}</span>}
        </div>
      )}
    </div>
  );
}
