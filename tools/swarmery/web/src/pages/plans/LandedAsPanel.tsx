// The way out for a phase whose change request was closed because its work went
// in through another one: the operator names the merged change request, the
// daemon checks it on the host and closes the phase as landed through it (POST
// …/close {changeRequest}). A run branch that still holds content the default
// branch lacks is named first — the cleanup deletes it — and needs a second yes.

import { useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { closePhase, PhaseCloseError } from '../../api/phaseState';
import type { ProviderTerms } from '../../api/types';
import { NEUTRAL_TERMS } from './landingModel';

const BTN =
  'cursor-pointer rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:bg-brand/10 disabled:cursor-default disabled:opacity-50';

export interface LandedAsPanelProps {
  taskId: number;
  phaseId: number;
  terms: ProviderTerms | null;
  onChanged: () => void;
}

export function LandedAsPanel({ taskId, phaseId, terms, onChanged }: LandedAsPanelProps): JSX.Element {
  const { t } = useLingui();
  const [ref, setRef] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const changeShort = (terms ?? NEUTRAL_TERMS).changeShort;
  const trimmed = ref.trim();
  const unlanded = error instanceof PhaseCloseError && error.code === 'branch-not-landed' ? error : null;

  const reason = (e: unknown): string => {
    if (e instanceof PhaseCloseError) {
      const base = String(e.fields.base ?? '');
      switch (e.code) {
        case 'change-not-merged':
          return t`That ${changeShort} is not merged — name the one that carried the work.`;
        case 'change-other-base':
          return t`That ${changeShort} was merged into ${base}, not into the branch this phase lands on.`;
        case 'change-not-read':
          return t`The code host did not answer for that ${changeShort} — check the number and try again.`;
        case 'branch-not-landed':
          return t`The run branch still holds changes ${base} does not have. Closing deletes the local branch:`;
      }
    }
    return e instanceof Error ? e.message : String(e);
  };

  const submit = (dropBranch: boolean): void => {
    setBusy(true);
    setError(null);
    closePhase(taskId, phaseId, dropBranch ? { changeRequest: trimmed, dropBranch } : { changeRequest: trimmed })
      .then(() => onChanged())
      .catch((e: unknown) => setError(e))
      .finally(() => setBusy(false));
  };

  const paths = Array.isArray(unlanded?.fields.paths) ? unlanded.fields.paths.map(String) : [];
  return (
    <form
      className="w-full space-y-1.5"
      data-testid="landed-as-panel"
      onClick={(e) => e.stopPropagation()}
      onSubmit={(e) => {
        e.preventDefault();
        if (!busy && trimmed !== '') submit(false);
      }}
    >
      <div className="flex flex-wrap items-center gap-1.5">
        <input
          value={ref}
          onChange={(e) => {
            setRef(e.target.value);
            setError(null);
          }}
          aria-label={t`Number or link of the merged ${changeShort}`}
          placeholder={t`Number or link of the merged ${changeShort}`}
          className="min-w-[240px] rounded border border-line bg-transparent px-2 py-1 font-mono text-[11px] text-ink"
        />
        <button type="submit" disabled={busy || trimmed === ''} className={BTN}>
          {busy ? t`checking…` : t`Close as landed`}
        </button>
      </div>
      {error !== null && (
        <p role="alert" className="font-mono text-[11px] text-red">
          {reason(error)}
        </p>
      )}
      {unlanded !== null && (
        <>
          <ul className="max-h-40 overflow-auto font-mono text-[11px] text-ink-dim">
            {paths.map((p) => (
              <li key={p}>{p}</li>
            ))}
          </ul>
          <button type="button" disabled={busy} onClick={() => submit(true)} className={BTN}>
            {t`The work is merged — close and delete the branch`}
          </button>
        </>
      )}
    </form>
  );
}
