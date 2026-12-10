// The one chip for "where this level comes from" (proportional quality gates,
// phase 9). A phase's effective quality level is resolved from several places —
// the doc's `**Quality:**` row, the project's floor, `auto` by the phase's size
// band, the default, or the daemon's kill switch — and the operator needs to know
// WHICH before changing anything: raising the project floor does nothing to a
// phase whose header already decided.
//
// Exported for the settings registry's Daemon page too, whose rows have the same
// question with other sources (`stored`, `env`, `default`). The chip carries
// text, never colour alone.

import { t } from '@lingui/core/macro';

/** The chip's words for a source. `band` names the size band an `auto` level
 *  resolved from; without one (no prior forecast) it reads just `auto`. An
 *  unknown source is shown verbatim rather than guessed at. */
export function qualitySourceLabel(source: string, band?: string | null): string {
  switch (source) {
    case 'header':
      return t`header`;
    case 'project':
      return t`project floor`;
    case 'auto': {
      const b = (band ?? '').trim();
      return b === '' ? t`auto` : t`auto (band ${b})`;
    }
    case 'default':
      return t`default`;
    case 'disabled':
      return t`disabled globally`;
    case 'stored':
      return t`stored`;
    case 'env':
      return t`env`;
    default:
      return source;
  }
}

/** What each source means, for the chip's tooltip. */
function sourceTip(source: string): string | undefined {
  switch (source) {
    case 'header':
      return t`set by the phase doc's Quality row`;
    case 'project':
      return t`the project's quality level is a floor no phase goes below`;
    case 'auto':
      return t`auto: strict for an L or XL phase, standard for the rest`;
    case 'default':
      return t`no quality setting anywhere — the default`;
    case 'disabled':
      return t`the daemon's kill switch SWARMERY_QUALITY_GATES is off`;
    default:
      return undefined;
  }
}

const TONE: Record<string, string> = {
  disabled: 'border-amber/40 text-amber',
  header: 'border-brand/40 text-brand',
};

export function QualitySourceChip({ source, band = null }: { source: string; band?: string | null }): JSX.Element {
  const tip = sourceTip(source);
  return (
    <span
      data-testid="quality-source"
      data-tip={tip}
      className={`inline-block rounded border px-1.5 py-px font-mono text-[10px] leading-[normal] ${TONE[source] ?? 'border-line text-ink-dim'}`}
    >
      {qualitySourceLabel(source, band)}
    </span>
  );
}
