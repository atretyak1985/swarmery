// The page-wide banner over the Plans place while the proportional quality
// gates' kill switch is off (SWARMERY_QUALITY_GATES=off, /api/health
// qualityGates). Every phase then runs at level off whatever its project or doc
// says, which silently changes what a "passed" phase means — so it is said once,
// above everything, for as long as it holds. Renders nothing while the gates are
// on or the daemon does not report them.

import { Trans, useLingui } from '@lingui/react/macro';
import type { QualityGatesState } from '../../api/types';

export function QualityGatesBanner({ qualityGates }: { qualityGates: QualityGatesState | undefined }): JSX.Element | null {
  const { t } = useLingui();
  if (qualityGates !== 'off') return null;
  return (
    <div
      role="status"
      aria-label={t`quality gates`}
      className="mx-4 my-3 flex flex-wrap items-baseline gap-x-2 rounded-lg border border-amber/40 bg-amber/10 px-3 py-1.5 font-mono text-[11px] text-amber desk:mx-7"
    >
      <span className="font-semibold">
        <Trans>Quality gates are off</Trans>
      </span>
      <span className="text-ink-dim">
        <Trans>
          SWARMERY_QUALITY_GATES is off on this daemon: every phase runs at level off, whatever its project or doc
          says. Turn it back on in Settings → This machine.
        </Trans>
      </span>
    </div>
  );
}
