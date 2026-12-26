// The manual-open blocker's one action (plan phase 9): the phase's `[MANUAL]`
// criteria — the hand checks only a person can make — listed with their own
// checkboxes right in the state block, so ticking one is the click it takes,
// not a trip to the Criteria tab. Each toggle flips that exact doc line
// (PATCH …/docs {line, done}, the same write the Criteria tab makes); the
// response is the fresh doc, and the caller re-reads the state after it.

import { Trans, useLingui } from '@lingui/react/macro';
import { useMemo, useState } from 'react';
import { togglePlanCheckbox } from '../../api';
import { Loading } from '../../components/ui';
import { CheckCheckoutCard, CheckCommands } from './CheckCheckoutCard';
import { criterionClassOf } from './CriterionLint';
import { DeferredTickNote } from './DeferredTickNote';
import { splitCriterion } from './criteriaModel';
import { extractChecks } from './planDetailShell';
import { useCheckCheckout } from './useCheckCheckout';
import { usePlanDoc } from './usePlanDoc';

const MANUAL_PREFIX_RE = /^\s*\[MANUAL\]\s+/;

export interface ManualChecklistProps {
  taskId: number;
  /** The phase — its check checkout (plan 102) sits above the list. */
  phaseId: number;
  /** The phase doc, relative to the plan dir (EpicPhase.docRelPath). */
  path: string;
  /** EpicPhase.docUpdatedAt — re-reads the doc when it changed server-side. */
  version: string | null;
  /** After a tick lands: re-read the phase state and the page. */
  onChanged: () => void;
}

export function ManualChecklist({ taskId, phaseId, path, version, onChanged }: ManualChecklistProps): JSX.Element {
  const { t } = useLingui();
  const [doc, setDoc, deferred] = usePlanDoc(taskId, path, version);
  const [busyLine, setBusyLine] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const manual = useMemo(
    () => (doc === null ? null : extractChecks(doc).filter((c) => criterionClassOf(c.text) === 'MANUAL')),
    [doc],
  );
  const openManual = manual?.filter((c) => !c.done).length ?? 0;
  const check = useCheckCheckout(taskId, phaseId, openManual > 0);

  if (manual === null) return <Loading label={t`manual checks…`} />;
  if (manual.length === 0) {
    return (
      <p className="font-mono text-[11px] text-ink-dim">
        <Trans>No [MANUAL] criterion is left in the doc — the state re-reads on its next refresh.</Trans>
      </p>
    );
  }

  const toggle = (line: number, done: boolean): void => {
    setBusyLine(line);
    setError(null);
    togglePlanCheckbox(taskId, path, line, done)
      .then((d) => {
        setDoc(d.content, d.deferredLines);
        onChanged();
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusyLine(null));
  };

  return (
    <div className="w-full space-y-1.5" data-testid="manual-checklist">
      <p className="font-mono text-[11px] text-ink-dim">
        <Trans>Make each check yourself, then tick it here.</Trans>
      </p>
      <CheckCheckoutCard view={check.view} openManual={openManual} onPrepare={check.prepare} />
      <ul aria-label={t`manual checks`} className="m-0 list-none space-y-1 p-0">
        {manual.map((c) => (
          <li key={c.line}>
            <label className="flex cursor-pointer items-start gap-2 text-[12.5px] leading-[1.45] text-ink-2">
              <input
                type="checkbox"
                checked={c.done}
                disabled={busyLine !== null}
                onChange={() => toggle(c.line, !c.done)}
                className="mt-[3px] accent-brand"
              />
              <span className={c.done ? 'text-ink-faint line-through' : ''}>{c.text.replace(MANUAL_PREFIX_RE, '')}</span>
            </label>
            {deferred.has(c.line) && <DeferredTickNote />}
            {!c.done && (
              <div className="pl-5">
                <CheckCommands commands={splitCriterion(c.text).commands} checkout={check.checkout} />
              </div>
            )}
          </li>
        ))}
      </ul>
      {error !== null && (
        <p role="alert" className="font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}
