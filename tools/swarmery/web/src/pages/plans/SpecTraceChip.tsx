// The Spec tab's test-state chip (SC-7): whether a tagged test PROVES a spec
// criterion — verified / partial / no test — with the backing test paths.
//
// Deliberately a chip of its own, beside the phase-claim chips and never folded
// into the criterion's ✓: a phase's `**Covers:**` claim must not read as a
// verified test. Renders nothing when the daemon computed no state (quality
// off, or no covering phase has run), so the tab is unchanged there.

import { useLingui } from '@lingui/react/macro';
import type { SpecTraceState } from '../../api/types';

const CHIP_CLS: Record<SpecTraceState, string> = {
  verified: 'border-green/40 bg-green/10 text-green',
  partial: 'border-amber/40 bg-amber/10 text-amber',
  none: 'border-line bg-surface2 text-ink-faint',
};

export interface SpecTraceChipProps {
  state: SpecTraceState | null | undefined;
  tests: string[] | undefined;
  testPhase: number | null | undefined;
}

export function SpecTraceChip({ state, tests, testPhase }: SpecTraceChipProps): JSX.Element | null {
  const { t } = useLingui();
  if (state === null || state === undefined) return null;
  const paths = tests ?? [];
  const list = paths.join(', ');
  const phase = testPhase === null || testPhase === undefined ? '?' : String(testPhase);

  let label: string;
  let tip: string;
  switch (state) {
    case 'verified':
      label = t`verified`;
      tip = t`proved by phase ${phase}: ${list}`;
      break;
    case 'partial':
      label = t`partial`;
      tip = t`tests from phase ${phase} are tagged but not proven test-first: ${list}`;
      break;
    case 'none':
      label = t`no test`;
      tip = t`no test is tagged with this criterion`;
      break;
  }

  return (
    <span className="inline-flex min-w-0 flex-wrap items-center gap-1">
      <span
        data-tip={tip}
        className={`shrink-0 rounded border px-1.5 py-px font-mono text-[9.5px] ${CHIP_CLS[state]}`}
      >
        {label}
      </span>
      {paths.map((p) => (
        <span key={p} className="min-w-0 truncate font-mono text-[9.5px] text-ink-faint">
          {p}
        </span>
      ))}
    </span>
  );
}
