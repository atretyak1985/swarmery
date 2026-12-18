// How one phase should run, asked when the operator starts it.
//
// Two ways: on autopilot — an orchestrator starts the phase, watches it, answers
// the stops it may answer, and opens the change request — or plainly, the run the
// button always started, which waits for the operator at every stop. Autopilot is
// the choice the dialog opens on.

import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';

export type PhaseRunHow = 'autopilot' | 'plain';

export function PhaseRunModal({
  phaseName,
  onRun,
  onClose,
}: {
  phaseName: string;
  onRun: (how: PhaseRunHow) => void;
  onClose: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [how, setHow] = useState<PhaseRunHow>('autopilot');

  useEffect(() => {
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const options: { id: PhaseRunHow; label: string; hint: string }[] = [
    {
      id: 'autopilot',
      label: t`autopilot`,
      hint: t`an orchestrator starts the phase, answers the stops it may answer, and opens the change request — it never widens a guard, waives a gate, deletes or merges`,
    },
    {
      id: 'plain',
      label: t`plain run`,
      hint: t`the phase runs on its own and waits for you at every stop`,
    },
  ];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-bg/70 p-4"
      role="dialog"
      aria-modal="true"
      aria-label={t`How should this phase run?`}
      onClick={onClose}
    >
      <div
        className="flex w-full max-w-md flex-col rounded-xl border border-line bg-surface px-4 py-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="font-mono text-[10px] tracking-[0.16em] text-ink-faint uppercase">
          <Trans>run phase</Trans>
        </div>
        <div className="font-display mt-0.5 text-[14px] font-bold text-ink">{phaseName}</div>

        <div className="mt-3 flex flex-col gap-1.5" role="radiogroup" aria-label={t`How should this phase run?`}>
          {options.map((o) => (
            <button
              key={o.id}
              type="button"
              role="radio"
              aria-checked={how === o.id}
              onClick={() => setHow(o.id)}
              className={`rounded-lg border px-3 py-2 text-left transition-colors ${
                how === o.id ? 'border-brand/50 bg-brand/10' : 'border-line hover:border-line-strong'
              }`}
            >
              <div className={`font-mono text-[11.5px] ${how === o.id ? 'text-brand' : 'text-ink'}`}>{o.label}</div>
              <div className="mt-0.5 text-[11.5px] leading-[1.45] text-ink-dim">{o.hint}</div>
            </button>
          ))}
        </div>

        <div className="mt-4 flex items-center justify-end gap-1.5">
          <button
            type="button"
            onClick={onClose}
            className="rounded-md border border-line px-2.5 py-1 font-mono text-[10.5px] text-ink-dim transition-colors hover:text-ink"
          >
            <Trans>cancel</Trans>
          </button>
          <button
            type="button"
            // biome-ignore lint/a11y/noAutofocus: the dialog's one job is this confirmation
            autoFocus
            onClick={() => onRun(how)}
            className="rounded-md border border-brand/50 bg-brand/10 px-2.5 py-1 font-mono text-[10.5px] text-brand transition-colors hover:bg-brand/20"
          >
            <Trans>▶ Run</Trans>
          </button>
        </div>
      </div>
    </div>
  );
}
