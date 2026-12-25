// The list row's thin bar of a plan's phases: one segment per phase, coloured by the
// same state the plan header's bar shows. Decorative — the row's summary already says
// "N of M phases landed" — so it is hidden from assistive tech and holds no links.

import type { EpicPhase } from '../../api/types';
import { segmentState } from './planModel';
import { SegmentBar } from './SegmentBar';

export function PhaseMiniBar({
  phases,
  resolvedSeqs,
}: {
  phases: EpicPhase[];
  resolvedSeqs: Set<number>;
}): JSX.Element | null {
  if (phases.length === 0) return null;
  return (
    <span aria-hidden="true" data-phase-bar="" className="mt-[7px] flex gap-[3px]">
      {phases.map((phase) => {
        const state = segmentState(phase, resolvedSeqs);
        return <SegmentBar key={phase.seq} phase={phase} state={state} className="h-1 max-w-[56px]" />;
      })}
    </span>
  );
}
