// The colour of a phase on a plan's bar, shared by the plan header's bar and the
// list row's mini bar so the two never disagree. Green has landed (and part-fills the
// phase under way, SegmentBar), red broke, amber waits on the operator, grey has not
// started. No other hue: a state must not need a legend.

import type { SegmentState } from './planModel';

export const SEGMENT_TONE: Record<SegmentState, { fill: string; text: string }> = {
  landed: { fill: 'bg-green', text: 'text-green' },
  running: { fill: 'bg-green', text: 'text-green' },
  guard: { fill: 'bg-red', text: 'text-red' },
  decision: { fill: 'bg-amber', text: 'text-amber' },
  failed: { fill: 'bg-red', text: 'text-red' },
  manual: { fill: 'bg-amber', text: 'text-amber' },
  blocked: { fill: 'bg-ink-dim', text: 'text-ink-dim' },
  started: { fill: 'bg-ink-faint', text: 'text-ink-faint' },
  pending: { fill: 'bg-line-strong', text: 'text-line-strong' },
};
