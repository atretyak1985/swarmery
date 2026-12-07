// The pr-open state's read of the change request, beside the merge control
// (PhaseNextAction's merge-pr). The merge happens off the dashboard, in another
// tab, and the daemon learns about it only when it reads the change request
// again — its poller does that every few minutes. Waiting for the poll left a
// merged phase showing "Merge pull request" with a wait text that was not true,
// so this control reads the change request itself:
//
//   - "Check now" — POST …/landing/refresh, the poller's manual twin;
//   - on return — when the dashboard tab becomes visible or focused again (the
//     operator coming back from the host), the same read runs once, at most
//     every AUTO_CHECK_GAP_MS.
//
// A read that finds the change request merged changes the phase's state, and
// onChanged refetches it: the block then shows the next blocker (or done).

import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useRef, useState } from 'react';
import { refreshPhaseLanding } from '../../api';
import { refreshFailureText } from './LandingStatus';

/** The least time between two automatic reads (a return fires both
 *  visibilitychange and focus; a restless tab switcher fires many). */
export const AUTO_CHECK_GAP_MS = 15_000;

export interface MergeCheckProps {
  taskId: number;
  phaseId: number;
  /** A read answered: the phase's state may have changed. */
  onChanged: () => void;
}

export function MergeCheck({ taskId, phaseId, onChanged }: MergeCheckProps): JSX.Element {
  const { t } = useLingui();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const inFlight = useRef(false);
  const lastAuto = useRef(0);
  const changedRef = useRef(onChanged);
  useEffect(() => {
    changedRef.current = onChanged;
  }, [onChanged]);

  const check = useCallback(
    (auto: boolean): void => {
      if (inFlight.current) return;
      if (auto) {
        const now = Date.now();
        if (now - lastAuto.current < AUTO_CHECK_GAP_MS) return;
        lastAuto.current = now;
      }
      inFlight.current = true;
      setBusy(true);
      setError(null);
      refreshPhaseLanding(taskId, phaseId)
        .then(() => changedRef.current())
        .catch((e: unknown) => {
          // An automatic read failing says nothing the operator asked about.
          if (!auto) setError(e);
        })
        .finally(() => {
          inFlight.current = false;
          setBusy(false);
        });
    },
    [taskId, phaseId],
  );

  useEffect(() => {
    const onReturn = (): void => {
      if (document.visibilityState === 'visible') check(true);
    };
    document.addEventListener('visibilitychange', onReturn);
    window.addEventListener('focus', onReturn);
    return () => {
      document.removeEventListener('visibilitychange', onReturn);
      window.removeEventListener('focus', onReturn);
    };
  }, [check]);

  return (
    <>
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          check(false);
        }}
        disabled={busy}
        aria-busy={busy}
        data-tip={t`read the change request's status from the code host now`}
        className="rounded border border-line px-2 py-1 font-mono text-[11px] text-ink-2 transition-colors hover:bg-surface2 disabled:cursor-not-allowed disabled:opacity-40"
      >
        {busy ? <Trans>Checking…</Trans> : <Trans>Check now</Trans>}
      </button>
      {error !== null && (
        <pre role="alert" className="w-full font-mono text-[10.5px] break-words whitespace-pre-wrap text-red">
          {refreshFailureText(error)}
        </pre>
      )}
    </>
  );
}
