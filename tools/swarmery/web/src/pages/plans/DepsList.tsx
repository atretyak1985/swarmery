// The deps blocker's named wait (plan phase 9): each phase this one waits on,
// as a link to that phase, with what holds IT (its own blocker, phasestate's
// depth-1 expansion) and — through `renderAction` — its own one action, so the
// operator moves the dependency from here instead of hunting for it.

import { useLingui } from '@lingui/react/macro';
import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import type { PhaseStateDep } from '../../api/types';
import { blockerShortLabel } from './phaseStateCopy';

export interface DepsListProps {
  deps: readonly PhaseStateDep[];
  /** A phase's page by seq; null names the dependency without a link. */
  phaseHref: ((seq: number) => string) | null;
  /** The dependency's own action, beside its name (PhaseNextAction's DepAction). */
  renderAction?: (dep: PhaseStateDep) => ReactNode;
}

/** "#2 Limiter core" — a dependency's name, as its link says it. */
export function depName(dep: PhaseStateDep): string {
  return dep.seq > 0 ? `#${String(dep.seq)} ${dep.name}`.trim() : dep.name;
}

export function DepsList({ deps, phaseHref, renderAction }: DepsListProps): JSX.Element {
  const { t } = useLingui();
  return (
    <ul data-primary="wait" aria-label={t`phases this one waits on`} className="m-0 w-full list-none space-y-1.5 p-0">
      {deps.map((dep, i) => (
        <li key={dep.phaseId ?? `${String(dep.seq)}-${String(i)}`} className="space-y-1">
          <div className="flex flex-wrap items-center gap-2 text-[12.5px]">
            <span className="font-mono text-[11px] text-ink-dim">{t`waits on`}</span>
            {phaseHref !== null && dep.seq > 0 ? (
              <Link to={phaseHref(dep.seq)} className="font-medium text-brand hover:underline">
                {depName(dep)}
              </Link>
            ) : (
              <span className="font-medium text-ink">{depName(dep)}</span>
            )}
            {dep.code !== '' && (
              <span className="rounded border border-line px-1.5 py-px font-mono text-[10px] text-ink-faint">
                {blockerShortLabel(dep.code)}
              </span>
            )}
            {renderAction?.(dep)}
          </div>
          {dep.summary !== '' && dep.summary !== dep.name && (
            <div className="font-mono text-[10.5px] text-ink-faint">{dep.summary}</div>
          )}
        </li>
      ))}
    </ul>
  );
}
