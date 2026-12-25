// The phase page's one card: a 15px title, an optional quiet slot at its right (a link
// to the tab that holds the whole of it), and the body. Every block of Overview,
// Criteria, Runs, Forecast and Doc is one. The amber tone is for what the operator
// should look at.

import type { ReactNode } from 'react';

export function MonoNote({ children }: { children: ReactNode }): JSX.Element {
  return <span className="font-mono text-[11px] text-ink-dim">{children}</span>;
}

/** The quiet link in a card's corner: "all 9 →". */
export const SECTION_LINK =
  'cursor-pointer bg-transparent p-0 font-mono text-[11px] leading-6 whitespace-nowrap text-ink-dim transition-colors hover:text-ink hover:underline';

/** One fact of a card: its name on the left, its value on the right. */
export function FactRow({ name, children }: { name: ReactNode; children: ReactNode }): JSX.Element {
  return (
    <div className="flex items-baseline justify-between gap-2.5 text-[13px] leading-5">
      <span className="shrink-0 text-ink-dim">{name}</span>
      <span className="min-w-0 text-right font-medium text-ink">{children}</span>
    </div>
  );
}

const TONE_CLASS: Record<'default' | 'amber', string> = {
  default: 'bg-surface',
  amber: 'bg-brand-bg',
};

export function PhaseSection({
  title,
  right,
  tone = 'default',
  children,
}: {
  title: ReactNode;
  right?: ReactNode;
  tone?: 'default' | 'amber';
  children: ReactNode;
}): JSX.Element {
  return (
    <section
      data-phase-section=""
      data-tone={tone}
      className={`flex flex-col gap-2.5 rounded-lg border border-line px-4 py-3.5 ${TONE_CLASS[tone]}`}
    >
      <div className="flex min-h-6 items-center justify-between gap-3">
        <h2 className={`text-[15px] leading-5 font-semibold ${tone === 'amber' ? 'text-brand' : 'text-ink'}`}>{title}</h2>
        {right !== undefined && <div className="shrink-0">{right}</div>}
      </div>
      {children}
    </section>
  );
}
