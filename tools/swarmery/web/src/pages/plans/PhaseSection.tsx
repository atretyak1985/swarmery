// The phase page's one card primitive (mockup harness, plan 001 phase 8):
// every block of the mockup — Overview, Criteria, Runs, Forecast, Doc — is a
// `rounded-xl` card with a title row and an optional slot at its right. The
// amber tone is the mockup's "Варто перевірити" ("worth checking") flag on a
// block that needs the operator's eye, not a blocker.

import type { ReactNode } from 'react';

export function SectionLabel({ children }: { children: ReactNode }): JSX.Element {
  return (
    <span className="font-mono text-[11px] uppercase tracking-[0.14em] text-ink-2">{children}</span>
  );
}

export function MonoNote({ children }: { children: ReactNode }): JSX.Element {
  return <span className="font-mono text-[12px] text-ink-dim">{children}</span>;
}

const TONE_CLASS: Record<'default' | 'amber', string> = {
  default: 'border-line bg-surface',
  amber: 'border-[#5a4421] bg-[#1f1a12]',
};

export function PhaseSection({
  title,
  right,
  tone = 'default',
  label,
  children,
}: {
  title: ReactNode;
  right?: ReactNode;
  tone?: 'default' | 'amber';
  /** The amber tone's own mono uppercase flag (e.g. «Варто перевірити»). */
  label?: string;
  children: ReactNode;
}): JSX.Element {
  return (
    <section
      data-phase-section=""
      data-tone={tone}
      className={`flex flex-col gap-3 rounded-xl border px-[22px] py-5 ${TONE_CLASS[tone]}`}
    >
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="text-[16px] font-semibold text-ink">{title}</h2>
        {right !== undefined && <div>{right}</div>}
      </div>
      {tone === 'amber' && label !== undefined && (
        <span
          data-phase-section-label=""
          className="font-mono text-[11px] uppercase tracking-[0.14em] text-[#e8a13a]"
        >
          {label}
        </span>
      )}
      {children}
    </section>
  );
}
