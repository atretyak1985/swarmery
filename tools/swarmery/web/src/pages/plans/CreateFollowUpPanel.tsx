// merged-before-verdict's one fix (plan phase 9): the operator names which of
// the phase's own criteria the merge left unconfirmed; POST …/follow-up moves
// them into a new phase that depends on this one and marks this phase done.
// indexes sent to the server are positions in the doc's own checkbox order
// (extractChecks), the same order wsingest.ListCriteria reads on the daemon
// side — so a checkbox here always addresses the line it looks like it does.

import { Trans, useLingui } from '@lingui/react/macro';
import { useMemo, useState } from 'react';
import { createPhaseFollowUp } from '../../api/phasereport';
import { Loading } from '../../components/ui';
import { extractChecks } from './planDetailShell';
import { usePlanDoc } from './usePlanDoc';

export interface CreateFollowUpPanelProps {
  taskId: number;
  phaseId: number;
  /** The phase doc, relative to the plan dir (EpicPhase.docRelPath). */
  path: string;
  /** EpicPhase.docUpdatedAt — re-reads the doc when it changed server-side. */
  version: string | null;
  /** After the follow-up lands: re-read the phase state and the page. */
  onChanged: () => void;
}

export function CreateFollowUpPanel({ taskId, phaseId, path, version, onChanged }: CreateFollowUpPanelProps): JSX.Element {
  const { t } = useLingui();
  const [doc] = usePlanDoc(taskId, path, version);
  const [picked, setPicked] = useState<Set<number>>(new Set());
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string[] | null>(null);
  const checks = useMemo(() => (doc === null ? null : extractChecks(doc)), [doc]);

  if (checks === null) return <Loading label={t`criteria…`} />;
  if (done !== null) {
    return (
      <p className="font-mono text-[11px] text-ink-dim">
        <Trans>Opened the follow-up phase for: {done.join(', ')}.</Trans>
      </p>
    );
  }

  const toggle = (i: number): void => {
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(i)) next.delete(i);
      else next.add(i);
      return next;
    });
  };

  const submit = (): void => {
    setBusy(true);
    setError(null);
    const trimmedReason = reason.trim();
    const body = trimmedReason === '' ? { criteria: [...picked].sort((a, b) => a - b) } : { criteria: [...picked].sort((a, b) => a - b), reason: trimmedReason };
    createPhaseFollowUp(taskId, phaseId, body)
      .then((res) => {
        setDone(res.moved);
        onChanged();
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };

  return (
    <div className="w-full space-y-1.5" data-testid="create-follow-up-panel">
      <ul className="space-y-1">
        {checks.map((c, i) => (
          <li key={i} className="flex items-start gap-1.5 font-mono text-[11px]">
            <input
              type="checkbox"
              checked={picked.has(i)}
              onChange={() => toggle(i)}
              className="mt-0.5"
              aria-label={c.text}
            />
            <span className={c.done ? 'text-ink-dim line-through' : 'text-ink'}>{c.text}</span>
          </li>
        ))}
      </ul>
      <textarea
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        placeholder={t`Why this needs a follow-up (optional)`}
        rows={2}
        className="w-full rounded border border-line bg-transparent p-1.5 font-mono text-[11px] text-ink"
      />
      <button
        type="button"
        disabled={busy || picked.size === 0}
        onClick={submit}
        className="cursor-pointer rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:bg-brand/10 disabled:cursor-default disabled:opacity-50"
      >
        {busy ? t`creating…` : t`Create follow-up phase`}
      </button>
      {error !== null && (
        <p role="alert" className="font-mono text-[11px] text-red">
          {error}
        </p>
      )}
    </div>
  );
}
