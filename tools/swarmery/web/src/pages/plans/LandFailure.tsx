// What to do about a refused land/return, shared by the state block's actions
// (PhaseNextAction, PhaseActionModal), the [LAND] criterion's button and
// DepsUnmergedActions.tsx's per-branch "Open <change>".
//
// The operator needs the way out, not the refusal: `landUnblock` maps each
// `code` to the steps that clear it (and the one command, when there is one),
// the card offers a button when the dashboard can do it, and the daemon's own
// words stay folded under "Details".
//
// Every label that names the host's objects comes from `terms` (the
// project's GET /vcs answer): this file never branches on which provider a
// project uses (SC-11).

import { t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { createContext, useContext, useState } from 'react';
import { LandError, landPhase } from '../../api';
import type { ProviderTerms, VcsInfo } from '../../api/types';
import { copyText } from '../../components/CopyIdBadge';
import { VcsSignInDialog } from '../../components/VcsSignInDialog';

const BOX = 'space-y-2 rounded-lg border border-amber/40 bg-amber/5 px-2.5 py-2 text-[12.5px] leading-[1.5] text-ink-2';
const BTN =
  'cursor-pointer rounded border border-brand/60 px-2.5 py-1 font-mono text-[11px] text-brand hover:bg-brand/10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:cursor-default disabled:opacity-50';

/** The project's code host, for the sign-in a refused land can open in place.
 *  Null outside a project page: the card then gives the terminal command. */
export const LandSignInContext = createContext<{ projectId: number; vcs: VcsInfo } | null>(null);

/** The way out of one refusal. */
export interface Unblock {
  /** What to do, in order. */
  steps: string[];
  /** The command the steps refer to; '' when there is none. */
  command: string;
}

/** What the caller can do about a refusal, which decides how a step is worded. */
export interface UnblockMeans {
  /** The card has a button that strips the branch. */
  strip: boolean;
  /** The strip already ran and the files are still there. */
  stripped: boolean;
  /** The card has a button that opens the sign-in. */
  signIn: boolean;
}

const NO_MEANS: UnblockMeans = { strip: false, stripped: false, signIn: false };

/** The command lines a 422 `hint` ends with: the daemon writes them on their
 *  own lines after the sentence's colon. */
function hintCommand(hint: string): string {
  const at = hint.lastIndexOf(':\n');
  return at < 0 ? '' : hint.slice(at + 2).trim();
}

/** The steps that clear a refusal, or null for a code without any — the
 *  daemon's own sentence is then all there is to say. */
export function landUnblock(err: LandError, terms: ProviderTerms | null, means: UnblockMeans = NO_MEANS): Unblock | null {
  const change = terms?.change ?? t`change request`;
  const again = t`Open the ${change} again.`;
  const command = hintCommand(err.hint);
  const steps = (...s: string[]): Unblock => ({ steps: s, command });
  switch (err.code) {
    case 'phase-running':
      return steps(t`The phase is still running — land it once the run has finished.`);
    case 'no-run-branch':
      return steps(t`This phase has no run branch yet — run it first; there is nothing to push.`);
    case 'phase-merged':
      return steps(t`This phase is already merged — put the follow-up work in a new phase.`);
    case 'run-branch-gone': {
      const branch = err.branch ?? '';
      return steps(
        err.settled
          ? t`The run branch ${branch} no longer exists, so there is nothing to push — the phase is counted as landed (its work reached the base another way).`
          : t`The run branch ${branch} no longer exists, so there is nothing to push. The phase is not finished, so it is not counted as landed — run it again for a new branch.`,
      );
    }
    case 'push-to-base-refused': {
      const branch = err.branch ?? '';
      const base = err.base !== undefined && err.base !== '' ? ` (${err.base})` : '';
      return steps(
        t`Refused: the run branch ${branch} is the base branch${base}, so landing would push straight onto it. Set swarmery.vcs.allowPushToBase=true in .claude/settings.local.json to allow it.`,
      );
    }
    case 'fork-workflow-unsupported':
      return steps(
        t`This project sets vcs.forkRemote, and landing through a fork is not supported yet — remove it to land to origin, or push and open the ${change} by hand.`,
      );
    case 'lent-files-in-diff':
      if (means.stripped) return steps(t`Merge the phases this one builds on: the remaining files are theirs.`, again);
      if (means.strip) {
        return steps(t`The branch carries plan files that are not this phase's. Remove them from the branch — the project keeps its own copies.`);
      }
      return steps(t`Open the phase in Plans and open the ${change} from there.`, t`Press the button that removes the extra files.`);
    case 'strip-failed':
      return steps(t`Run this command in a terminal: it works from any directory.`, again);
    case 'not-authenticated':
      return means.signIn ? steps(t`Sign in to the code host.`) : steps(t`Run this command in a terminal and sign in.`, again);
    case 'no-push-access':
      return steps(t`Get write access to the repository, or sign in with an account that has it.`, again);
    case 'remote-diverged':
      return steps(t`Check out the run branch.`, t`Run this command there: it brings in the commits the host already has.`, again);
    case 'no-remote':
      return steps(t`Add the repository's address as origin, then push — put the address in place of <url>.`, again);
    case 'provider-unknown':
      return steps(t`Set vcs.provider in .claude/project.json to the service that hosts this repository.`, again);
    case 'binary-missing':
      return steps(t`Install the tool named in the details, then restart the daemon if it was git.`, again);
    case 'push-failed':
      return steps(t`Run this command in a terminal: it pushes the branch, or says what stops it.`, again);
    case 'change-request-failed':
      return steps(t`The branch is pushed. Run this command to open the ${change} by hand.`);
    default:
      return null;
  }
}

/** The way out as one line of text, for a surface with no room for the card. */
export function unblockText(err: LandError, terms: ProviderTerms | null): string {
  const way = landUnblock(err, terms);
  if (way === null) return err.message;
  const text = way.steps.length === 1 ? (way.steps[0] ?? '') : way.steps.map((s, i) => `${String(i + 1)}. ${s}`).join(' ');
  return way.command === '' ? text : `${text} ${way.command}`;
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

/** The daemon's words, folded: what a bug report or a search needs. */
function RawRefusal({ err }: { err: LandError }): JSX.Element {
  const text = [err.message, err.hint, err.detail, err.paths.join('\n')].filter((s) => s !== '').join('\n\n');
  return (
    <details data-testid="unblock-details" className="font-mono text-[11px] text-ink-dim">
      <summary className="cursor-pointer">
        <Trans>Details</Trans>
      </summary>
      <pre className="mt-1 break-words whitespace-pre-wrap">{text}</pre>
    </details>
  );
}

function Command({ command }: { command: string }): JSX.Element {
  const { t } = useLingui();
  const [state, setState] = useState<'idle' | 'ok' | 'failed'>('idle');
  return (
    <div className="flex flex-wrap items-start gap-1.5">
      <pre
        data-testid="unblock-command"
        className="m-0 min-w-0 rounded border border-line bg-bg px-1.5 py-0.5 font-mono text-[11px] break-all whitespace-pre-wrap text-ink-2"
      >
        {command}
      </pre>
      <button type="button" className={BTN} onClick={() => void copyText(command).then((ok) => setState(ok ? 'ok' : 'failed'))}>
        {state === 'ok' ? t`Copied` : state === 'failed' ? t`copy failed` : t`Copy`}
      </button>
    </div>
  );
}

export interface LandFix {
  taskId: number;
  phaseId: number;
  /** Do the refused action again: the caller's own call, with its busy state. */
  retry: () => void;
}

/** One land/return failure as its way out. With `fix` the card does what it can
 *  itself — strips the branch, opens the sign-in — and then retries. */
export function LandFailure({ err, terms, fix }: { err: unknown; terms: ProviderTerms | null; fix?: LandFix }): JSX.Element {
  const { t } = useLingui();
  const host = useContext(LandSignInContext);
  const [busy, setBusy] = useState(false);
  const [signingIn, setSigningIn] = useState(false);
  // What the strip itself answered; it belongs to the refusal it was run for.
  const [strip, setStrip] = useState<{ of: unknown; err: unknown } | null>(null);
  const stripErr = strip !== null && strip.of === err ? strip.err : null;
  const shown = stripErr ?? err;

  if (!(shown instanceof LandError)) {
    return (
      <div role="alert" className={BOX}>
        {shown instanceof Error ? shown.message : String(shown)}
      </div>
    );
  }
  const canStrip = fix !== undefined && stripErr === null && shown.code === 'lent-files-in-diff';
  const canSignIn = fix !== undefined && host !== null && shown.code === 'not-authenticated';
  const way = landUnblock(shown, terms, { strip: canStrip, stripped: stripErr !== null, signIn: canSignIn });
  if (way === null) {
    return (
      <div role="alert" className={`${BOX} whitespace-pre-wrap`}>
        {[shown.message, shown.hint, shown.detail].filter((s) => s !== '').join('\n\n')}
      </div>
    );
  }
  const changeShort = terms?.changeShort ?? t`change request`;

  const stripAndRetry = (): void => {
    if (fix === undefined) return;
    setBusy(true);
    landPhase(fix.taskId, fix.phaseId, { action: 'strip' })
      .then(() => fix.retry())
      .catch((e: unknown) => setStrip({ of: err, err: e }))
      .finally(() => setBusy(false));
  };

  return (
    <div role="alert" className={BOX}>
      <p className="m-0 font-semibold text-ink">
        <Trans>How to unblock</Trans>
      </p>
      {way.steps.length === 1 ? (
        <p className="m-0">{way.steps[0]}</p>
      ) : (
        <ol className="m-0 list-decimal space-y-0.5 pl-5">
          {way.steps.map((s) => (
            <li key={s}>{s}</li>
          ))}
        </ol>
      )}
      {way.command !== '' && !canSignIn && <Command command={way.command} />}
      {canStrip && (
        <button type="button" className={BTN} disabled={busy} aria-busy={busy} onClick={stripAndRetry}>
          {busy ? t`removing…` : t`Remove the extra files and open a ${changeShort}`}
        </button>
      )}
      {canSignIn && (
        <button type="button" className={BTN} aria-haspopup="dialog" onClick={() => setSigningIn(true)}>
          <Trans>Sign in and try again</Trans>
        </button>
      )}
      <RawRefusal err={shown} />
      {signingIn && host !== null && (
        <VcsSignInDialog
          projectId={host.projectId}
          vcs={host.vcs}
          onClose={(signedIn) => {
            setSigningIn(false);
            if (signedIn) fix?.retry();
          }}
        />
      )}
    </div>
  );
}
