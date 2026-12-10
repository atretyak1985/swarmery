// The "where does this value come from" chip, shared by every settings surface
// that layers values: the daemon settings (stored / env / default) and the
// quality level (project / phase / default …). One component, two
// vocabularies: the caller passes the source and the label; the tone says how
// strong the source is — `set` (an explicit write), `inherited` (an outer layer
// such as the environment) or `default`. The label is text, so the chip never
// relies on colour alone.

import type { ReactNode } from 'react';

export type SourceTone = 'set' | 'inherited' | 'default';

const TONE: Record<SourceTone, string> = {
  set: 'border-brand/40 text-brand',
  inherited: 'border-line-strong text-ink-dim',
  default: 'border-line text-ink-faint',
};

export function SourceChip({
  source,
  tone,
  title,
  children,
}: {
  /** The machine-readable source, exposed as data-source for tests and styling. */
  source: string;
  tone: SourceTone;
  title?: string;
  children: ReactNode;
}): JSX.Element {
  return (
    <span
      data-testid="setting-source-chip"
      data-source={source}
      title={title}
      className={`shrink-0 rounded-full border px-2 py-px font-mono text-[10px] whitespace-nowrap ${TONE[tone]}`}
    >
      {children}
    </span>
  );
}

/** The quality plan's name for the same chip (its phase 9 reuses this look). */
export const QualitySourceChip = SourceChip;
