// One shared confirm modal for the state block's five confirmable actions —
// run, retry, push-pr, open-pr, close-phase (plan phase 5). merge-pr is a
// link (the change request lives off the dashboard), manual-tick just
// switches tabs, and wait is a disabled button: none of the three open this.
//
// run/retry hand off to the caller's own already-wired run flow (the header's
// existing busy-tracked start-a-run plumbing) and close as soon as it fires —
// that flow owns its own busy/error state. push-pr, open-pr and close-phase
// call their route here: on success the modal closes; on a server refusal the
// modal stays open with the reason inline AND still asks the caller to
// refetch state, since the refusal itself usually means the state moved
// under it (D-… "Гонки": the branch landed/was deleted between fetch and
// click) — the fresh state is the point, not just the error text.

import { useState } from 'react';
import { landPhase, LandError } from '../../api';
import { closePhase, PhaseCloseError } from '../../api/phaseState';
import type { PhaseStateActionId, ProviderTerms } from '../../api/types';
import { ConfirmDialog } from '../../components/ui';
import { NEUTRAL_TERMS } from './landingModel';
import { actionBranchNote, actionExplanation, actionLabel } from './phaseStateCopy';
import { conflictSentence } from './PhaseReview';

export type ConfirmableActionId = 'run' | 'retry' | 'push-pr' | 'open-pr' | 'close-phase';

export function isConfirmableAction(id: string): id is ConfirmableActionId {
  return id === 'run' || id === 'retry' || id === 'push-pr' || id === 'open-pr' || id === 'close-phase';
}

export interface PhaseActionModalProps {
  actionId: ConfirmableActionId;
  taskId: number;
  phaseId: number;
  terms: ProviderTerms | null;
  /** Fires the phase's existing run flow (the header's run/retry button) —
   *  run and retry both resolve to it; the modal closes right after. */
  onRun: () => void;
  onClose: () => void;
  /** Refetch the phase's state — after a success, and after a refusal too. */
  onChanged: () => void;
}

export function PhaseActionModal({ actionId, taskId, phaseId, terms, onRun, onClose, onChanged }: PhaseActionModalProps): JSX.Element {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const t2 = terms ?? NEUTRAL_TERMS;

  const confirm = (): void => {
    if (actionId === 'run' || actionId === 'retry') {
      onRun();
      onClose();
      return;
    }
    setBusy(true);
    setError(null);
    const req: Promise<unknown> =
      actionId === 'push-pr'
        ? landPhase(taskId, phaseId, { action: 'push' })
        : actionId === 'open-pr'
          ? landPhase(taskId, phaseId, { action: 'pr' })
          : closePhase(taskId, phaseId);
    req
      .then(() => {
        onChanged();
        onClose();
      })
      .catch((e: unknown) => {
        // A land refusal gets the same friendly sentence `LandFailure` gives it
        // elsewhere (PhaseReview.tsx); a close refusal has no such mapper yet —
        // the server's own `error` text is the only wording there is.
        const msg =
          e instanceof LandError
            ? conflictSentence(e, t2) ?? e.message
            : e instanceof PhaseCloseError || e instanceof Error
              ? e.message
              : String(e);
        setError(msg);
        onChanged();
      })
      .finally(() => setBusy(false));
  };

  const branchNote = actionBranchNote(actionId as PhaseStateActionId);

  return (
    <ConfirmDialog
      open
      title={actionLabel(actionId, t2)}
      confirmLabel={actionLabel(actionId, t2)}
      danger={actionId === 'close-phase'}
      busy={busy}
      onConfirm={confirm}
      onCancel={onClose}
    >
      <div className="space-y-2 text-[13px] leading-[1.5] text-ink-2">
        <p>{actionExplanation(actionId, t2)}</p>
        {branchNote !== null && <p className="text-ink-dim">{branchNote}</p>}
        {error !== null && (
          <p role="alert" className="rounded-md border border-red/40 bg-red/10 px-2.5 py-1.5 font-mono text-[11px] text-red">
            {error}
          </p>
        )}
      </div>
    </ConfirmDialog>
  );
}
