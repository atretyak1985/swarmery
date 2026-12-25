// One phase on a plan's bar, in the header and in the list row alike: the colour of
// its state, and for a phase under way a part-filled segment, as much of it as its
// criteria are ticked. The same mark reads the same in both places.

import type { EpicPhase } from '../../api/types';
import type { SegmentState } from './planModel';
import { SEGMENT_TONE } from './segmentTone';

/** How much of a running phase is behind it. Never empty or full: it is under way. */
export function runningShare(phase: Pick<EpicPhase, 'checkboxesDone' | 'checkboxesTotal'>): number {
  const { checkboxesDone: done, checkboxesTotal: total } = phase;
  if (!(total > 0)) return 0.5;
  return Math.min(0.92, Math.max(0.12, done / total));
}

export function SegmentBar({
  phase,
  state,
  className,
}: {
  phase: EpicPhase;
  state: SegmentState;
  /** The bar's height. */
  className: string;
}): JSX.Element {
  const partial = state === 'running' || state === 'started';
  return (
    <span
      data-state={state}
      className={`block min-w-0 flex-1 overflow-hidden rounded-[2px] ${className} ${partial ? 'bg-line-strong' : SEGMENT_TONE[state].fill}`}
    >
      {partial && (
        <span
          className={`block h-full ${SEGMENT_TONE[state].fill}`}
          style={{ width: `${String(Math.round(runningShare(phase) * 100))}%` }}
        />
      )}
    </span>
  );
}
