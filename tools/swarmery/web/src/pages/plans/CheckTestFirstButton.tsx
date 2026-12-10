// "Check test-first" (tdd-verdict-never-orphaned, phase 16): the one action that
// gets a `**TDD:** on` phase a verdict when its check never ran — a daemon
// restart killed it, the run was finished by hand, the phase already landed.
// Before it, the only re-check path was an answer to a test-first decision, and
// no decision is opened until there is a verdict to decide about.
//
// Eligibility is the server's answer (`phase.canCheckTDD`) and never re-derived
// here. The daemon also runs the same check on its own within ten minutes; the
// button is the operator's "now".

import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { checkTestFirst } from '../../api/phasereport';
import type { EpicPhase } from '../../api/types';

const BTN =
  'inline-flex items-center gap-1.5 rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:bg-brand/10 disabled:cursor-default disabled:opacity-50';

export interface CheckTestFirstButtonProps {
  taskId: number;
  phase: Pick<EpicPhase, 'id' | 'canCheckTDD' | 'verifyRunning'>;
  /** 202: the check started — refetch so the phase's state follows it. */
  onChecked: () => void;
}

/** Renders nothing unless the server says the phase can be checked. Disabled,
 *  with a spinner, while its request is in flight or a verification runs. */
export function CheckTestFirstButton({ taskId, phase, onChecked }: CheckTestFirstButtonProps): JSX.Element | null {
  const { t } = useLingui();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  if (phase.canCheckTDD !== true) return null;

  const working = busy || phase.verifyRunning === true;
  const run = (): void => {
    setBusy(true);
    setError(null);
    checkTestFirst(taskId, phase.id).then(
      () => {
        setBusy(false);
        onChecked();
      },
      (e: unknown) => {
        setBusy(false);
        setError(e instanceof Error ? e.message : String(e));
      },
    );
  };

  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <button
        type="button"
        className={BTN}
        onClick={run}
        disabled={working}
        title={t`run the test-first check on this phase's run branch now — no executor runs`}
      >
        {working && (
          <span className="h-3 w-3 animate-spin rounded-full border-2 border-line border-t-brand" aria-hidden="true" />
        )}
        {working ? <Trans>checking test-first…</Trans> : <Trans>Check test-first</Trans>}
      </button>
      {error !== null && (
        <span role="alert" className="font-mono text-[11px] text-red">
          {error}
        </span>
      )}
    </span>
  );
}
