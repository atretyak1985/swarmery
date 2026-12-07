// Land/return failure copy, shared by the state block's confirmable actions
// (PhaseActionModal) and DepsUnmergedActions.tsx's per-branch "Open <change>"
// failures. The Review tab this file used to render (plan D19-D26) moved into
// the phase state block (plan phase 5) — phasestate.go now derives the one
// next step these functions used to compute by hand (reviewNextStep.ts,
// retired with it).
//
// Every label that names the host's objects comes from `terms` (the
// project's GET /vcs answer): this file never branches on which provider a
// project uses (SC-11).

import { t } from '@lingui/core/macro';
import { LandError } from '../../api';
import type { ProviderTerms } from '../../api/types';

const ERROR_BOX = 'rounded-lg border border-red/25 bg-red/5 px-2.5 py-2 font-mono text-[11px] whitespace-pre-wrap text-red';

/** The inline sentence for a 409 refusal, or null for a code without one. */
export function conflictSentence(err: LandError, terms: ProviderTerms | null): string | null {
  const change = terms?.change ?? t`change request`;
  switch (err.code) {
    case 'phase-running':
      return t`The phase is still running — land it once the run has finished.`;
    case 'no-run-branch':
      return t`This phase has no run branch yet — run it first; there is nothing to push.`;
    case 'run-branch-gone': {
      const branch = err.branch ?? '';
      return err.settled
        ? t`The run branch ${branch} no longer exists, so there is nothing to push — the phase is counted as landed (its work reached the base another way).`
        : t`The run branch ${branch} no longer exists, so there is nothing to push. The phase is not finished, so it is not counted as landed — run it again for a new branch.`;
    }
    case 'push-to-base-refused': {
      const branch = err.branch ?? '';
      const base = err.base !== undefined && err.base !== '' ? ` (${err.base})` : '';
      return t`Refused: the run branch ${branch} is the base branch${base}, so landing would push straight onto it. Set swarmery.vcs.allowPushToBase=true in .claude/settings.local.json to allow it.`;
    }
    case 'fork-workflow-unsupported':
      return t`This project sets vcs.forkRemote, and landing through a fork is not supported yet — remove it to land to origin, or push and open the ${change} by hand.`;
    default:
      return null;
  }
}

/** The sentence for a "Find <change>" that came back empty (409
 *  `no-change-request` from the landing refresh), or null for any other
 *  failure — those render as a LandFailure. */
export function findMissSentence(err: unknown, terms: ProviderTerms | null): string | null {
  // The refresh's codes (PhaseLandingRefreshErrorCode) are not the land
  // action's, so the discriminator is compared as a plain string.
  if (!(err instanceof LandError) || err.status !== 409 || String(err.code) !== 'no-change-request') return null;
  const changeShort = terms?.changeShort ?? t`change request`;
  const branch = err.branch ?? '';
  return branch !== ''
    ? t`No open or merged ${changeShort} found for ${branch} — push and open one here, or open it on the host and look again.`
    : t`No open or merged ${changeShort} found for this phase's run branch — push and open one here, or open it on the host and look again.`;
}

/** One land/return failure, rendered by kind (also the deps-unmerged refusal's
 *  "Open <change>" failures — DepsUnmergedActions.tsx). */
export function LandFailure({ err, terms }: { err: unknown; terms: ProviderTerms | null }): JSX.Element {
  if (err instanceof LandError && err.status === 409) {
    return (
      <div role="alert" className={ERROR_BOX}>
        {conflictSentence(err, terms) ?? err.message}
      </div>
    );
  }
  if (err instanceof LandError && err.status === 422) {
    const text = [err.message, err.hint, err.detail].filter((s) => s !== '').join('\n\n');
    return (
      <pre role="alert" className={ERROR_BOX}>
        {text}
      </pre>
    );
  }
  return (
    <div role="alert" className={ERROR_BOX}>
      {err instanceof Error ? err.message : String(err)}
    </div>
  );
}
