// The Review tab's "Decisions the doc did not make" (proportional quality gates,
// phase 12): what the executor declared under its Completion Report's
// `**Decisions not in the doc**` field, and — marked — what the independent
// reviewer found the change deciding that the executor did not declare. A hint
// for the human reading the change; nothing gates on it.

import { Trans, useLingui } from '@lingui/react/macro';
import type { ImplicitDecision } from '../../api/types';

export interface ImplicitDecisionsProps {
  declared: ImplicitDecision[];
  undeclared: ImplicitDecision[];
}

function where(d: ImplicitDecision): string {
  if (d.file === '') return '';
  return d.line > 0 ? `${d.file}:${String(d.line)}` : d.file;
}

function Item({ d, marked }: { d: ImplicitDecision; marked: boolean }): JSX.Element {
  const loc = where(d);
  return (
    <li className="text-[12px] leading-snug">
      <div className="flex flex-wrap items-baseline gap-1.5">
        {marked && (
          <span className="rounded border border-amber/40 px-1.5 py-px font-mono text-[9px] text-amber">
            <Trans>not declared</Trans>
          </span>
        )}
        <span className={marked ? 'text-ink' : 'text-ink-2'}>{d.what}</span>
      </div>
      {loc !== '' && <div className="mt-0.5 font-mono text-[10px] break-all text-ink-faint">{loc}</div>}
    </li>
  );
}

export function ImplicitDecisions({ declared, undeclared }: ImplicitDecisionsProps): JSX.Element | null {
  const { t } = useLingui();
  if (declared.length === 0 && undeclared.length === 0) return null;
  return (
    <section aria-label={t`Decisions the doc did not make`} className="rounded-md border border-line px-3 py-2.5">
      <h3 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">
        <Trans>Decisions the doc did not make</Trans>
      </h3>
      <p className="mt-1 text-[11px] text-ink-dim">
        <Trans>
          Behaviour the phase document left open and the change settled. Marked: the reviewer found it, the executor
          did not declare it. A place to read, not a verdict.
        </Trans>
      </p>
      <ul className="m-0 mt-2 grid list-none gap-2 p-0">
        {undeclared.map((d, i) => (
          <Item key={`u-${String(i)}`} d={d} marked />
        ))}
        {declared.map((d, i) => (
          <Item key={`d-${String(i)}`} d={d} marked={false} />
        ))}
      </ul>
    </section>
  );
}
