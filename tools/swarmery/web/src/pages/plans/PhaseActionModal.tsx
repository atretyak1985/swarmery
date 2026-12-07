// One shared confirm modal for the state's confirmable actions — run, retry,
// push-pr, return-ci, open-pr, close-phase (plan phase 5). merge-pr is a link
// (the change request lives off the dashboard), manual-tick is the inline
// checklist, and wait is a named wait: none of the three open this. The state
// block confirms only what cannot be taken back or starts an agent on red
// checks (close-phase, return-ci); every other action is one click
// (PhaseNextAction), and lands on the same routes as here.
//
// run/retry hand off to the caller's own already-wired run flow (the header's
// existing busy-tracked start-a-run plumbing) and close as soon as it fires —
// that flow owns its own busy/error state. push-pr (push AND open the change
// request, one land {action:"pr"} — SC-11), open-pr, return-ci (land
// {action:"return", reason:"ci-failure"}) and close-phase call their route
// here: on success the modal closes; on a server refusal the
// modal stays open with the reason inline AND still asks the caller to
// refetch state, since the refusal itself usually means the state moved
// under it (D-… "Гонки": the branch landed/was deleted between fetch and
// click) — the fresh state is the point, not just the error text.

import { useState } from 'react';
import { landPhase, LandError } from '../../api';
import { closePhase, PhaseCloseError } from '../../api/phaseState';
import type { PhaseLandRequest, PhaseStateActionId, ProviderTerms } from '../../api/types';
import { ConfirmDialog } from '../../components/ui';
import { NEUTRAL_TERMS } from './landingModel';
import { actionBranchNote, actionExplanation, actionLabel } from './phaseStateCopy';
import { conflictSentence } from './LandFailure';

export type ConfirmableActionId = 'run' | 'retry' | 'push-pr' | 'return-ci' | 'open-pr' | 'close-phase';

export function isConfirmableAction(id: string): id is ConfirmableActionId {
  return (
    id === 'run' || id === 'retry' || id === 'push-pr' || id === 'return-ci' || id === 'open-pr' || id === 'close-phase'
  );
}

/** The land request a land-shaped action sends; null for run/retry/close. One
 *  place, so the modal and the one-click control never send two bodies for the
 *  same action: push-pr pushes AND opens the change request (SC-11). */
export function landRequestOf(id: ConfirmableActionId): PhaseLandRequest | null {
  switch (id) {
    case 'push-pr':
    case 'open-pr':
      return { action: 'pr' };
    case 'return-ci':
      return { action: 'return', reason: 'ci-failure' };
    default:
      return null;
  }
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
    const land = landRequestOf(actionId);
    const req: Promise<unknown> = land !== null ? landPhase(taskId, phaseId, land) : closePhase(taskId, phaseId);
    req
      .then(() => {
        onChanged();
        onClose();
      })
      .catch((e: unknown) => {
        // A land refusal gets the same friendly sentence `LandFailure` gives it
        // elsewhere (LandFailure.tsx); a close refusal has no such mapper yet —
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
