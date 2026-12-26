// Copy for phasestate's closed vocabulary (Go internal/phasestate): one place
// that turns a blocker/wait/action code, or a decision option the daemon
// leaves unworded, into the sentence PhaseStateBlock and PhaseActionModal
// show — so the block and the modal never say two different things about the
// same code. An unknown code (a newer daemon) always falls back to the bare
// code string rather than rendering blank.

import { plural, t } from '@lingui/core/macro';
import { depsOf } from '../../api/phaseState';
import type {
  PhaseDecisionRerun,
  PhaseStateActionId,
  PhaseStateBlocker,
  PhaseStateBlockerCode,
  PhaseStateOption,
  PhaseStateWaitCode,
  ProviderTerms,
} from '../../api/types';

const CLASSED_LEFT_RE = /^\d+ \[(LAND|MANUAL)\] criteria left for /;

/** A run's `runError` that is really just "N [LAND]/[MANUAL] criteria are
 *  left" — informational, not a failure (relocated from the retired
 *  RunOutcomeModal, the "why it did not move" window this phase replaces). */
export function isRunNote(runError: string): boolean {
  return CLASSED_LEFT_RE.test(runError);
}

export function paramStr(params: Record<string, unknown> | undefined, key: string): string | null {
  const v = params?.[key];
  return typeof v === 'string' && v !== '' ? v : null;
}

export function paramNum(params: Record<string, unknown> | undefined, key: string): number | null {
  const v = params?.[key];
  return typeof v === 'number' ? v : null;
}

/** "2, 3" — the dependencies by seq (by name where a seq is unknown). phasestate
 *  sends objects, which String() would have read as "[object Object]". */
function depsText(params: Record<string, unknown> | undefined): string {
  return depsOf(params)
    .map((d) => (d.seq > 0 ? String(d.seq) : d.name))
    .filter((s) => s !== '')
    .join(', ');
}

/** The blocker's one-line reason, in the operator's own words. */
export function blockerTitle(blocker: PhaseStateBlocker, terms: ProviderTerms): string {
  const p = blocker.params;
  switch (blocker.code as PhaseStateBlockerCode) {
    case 'running':
      return t`The agent is running`;
    case 'access-missing':
      return t`The agent lacks access`;
    case 'decision-open': {
      const question = paramStr(p, 'question');
      return question ?? t`A decision is open`;
    }
    case 'deps': {
      const list = depsText(p);
      return list === '' ? t`Waiting on other phases` : t`Waiting on phase ${list}`;
    }
    case 'verify-failed':
      return t`Verification failed`;
    case 'merged-before-verdict': {
      const verdict = paramStr(p, 'verdict');
      if (verdict === 'fail') return t`Merged, but verification came back FAIL`;
      if (verdict === 'pending') return t`Merged — verification is still running`;
      return t`Merged before verification could confirm the work`;
    }
    case 'branch-conflict': {
      const branch = paramStr(p, 'branch');
      const ahead = paramNum(p, 'commitsAhead');
      if (branch !== null && ahead !== null) {
        const commits = plural(ahead, { one: '# unlanded commit', few: '# unlanded commits', many: '# unlanded commits', other: '# unlanded commits' });
        return t`${branch} has ${commits}`;
      }
      return branch !== null ? t`${branch} has unlanded changes` : t`The run branch has unlanded changes`;
    }
    case 'already-landed':
      // A phase that only checked things has nothing a change request could
      // carry: say that, so "open a PR" is not what the operator looks for.
      return p?.noChanges === true
        ? t`Nothing to land — this phase changed no files, so no ${terms.change} is needed. Close the phase to finish it`
        : t`Landed — the run branch can now be closed`;
    case 'not-pushed':
      return paramStr(p, 'landingState') === 'pushed' ? t`Pushed — no ${terms.change} open yet` : t`Ready to push — nothing pushed yet`;
    case 'pr-open':
      if (paramStr(p, 'state') === 'closed') return t`The ${terms.change} was closed without merging`;
      // Red checks are why the action is return-ci, not merge: say so, or the
      // operator sees an open change request and a "back to agent" with no failure.
      return paramStr(p, 'ci') === 'failure' ? t`The ${terms.change}'s checks failed` : t`A ${terms.change} is open`;
    case 'manual-open': {
      const n = paramNum(p, 'manualOpen') ?? 0;
      return plural(n, { one: '# manual check is left', few: '# manual checks are left', many: '# manual checks are left', other: '# manual checks are left' });
    }
    case 'not-started':
      return t`Not started yet`;
    case 'done':
      return t`Done`;
    case 'skipped':
      return t`Skipped — the plan goes on without it`;
    default:
      return blocker.code;
  }
}

/** A compact label for the "Others" list — the blockers that also hold, next
 *  to the one the block leads with. */
export function blockerShortLabel(code: string): string {
  switch (code as PhaseStateBlockerCode) {
    case 'running':
      return t`running`;
    case 'access-missing':
      return t`access missing`;
    case 'decision-open':
      return t`decision open`;
    case 'deps':
      return t`dependencies`;
    case 'verify-failed':
      return t`verify failed`;
    case 'merged-before-verdict':
      return t`merged before verdict`;
    case 'branch-conflict':
      return t`branch conflict`;
    case 'already-landed':
      return t`already landed`;
    case 'not-pushed':
      return t`not pushed`;
    case 'pr-open':
      return t`PR open`;
    case 'manual-open':
      return t`manual checks`;
    case 'not-started':
      return t`not started`;
    case 'done':
      return t`done`;
    case 'skipped':
      return t`skipped`;
    default:
      return code;
  }
}

/** What a disabled action is waiting on, named next to it — not color alone. */
export function waitText(code: PhaseStateWaitCode | string): string {
  switch (code) {
    case 'executor-running':
      return t`the agent is still working`;
    case 'settling':
      return t`the last run is still settling`;
    case 'ci-pending':
      return t`checks have not finished`;
    case 'status-unread':
      return t`status not read yet`;
    case 'verify-pending':
      return t`a verification of this phase is still running`;
    default:
      return t`waiting`;
  }
}

/** The action's button label. */
export function actionLabel(id: PhaseStateActionId | string, terms: ProviderTerms): string {
  switch (id) {
    case 'run':
      return t`Run`;
    case 'retry':
      return t`Retry`;
    case 'answer-decision':
      return t`Answer`;
    case 'restore-access':
      return t`Restore access`;
    case 'push-pr':
      return t`Push and open a ${terms.changeShort}`;
    case 'return-ci':
      return t`Return to the agent`;
    case 'open-pr':
      return t`Open ${terms.change}`;
    case 'merge-pr':
      return t`Merge the ${terms.change}`;
    case 'close-phase':
      return t`Close phase`;
    case 'landed-as':
      return t`Merged as another ${terms.changeShort}`;
    case 'manual-tick':
      return t`Go to criteria`;
    case 'create-follow-up':
      return t`Create follow-up phase`;
    case 'wait':
      return t`Waiting…`;
    default:
      return id;
  }
}

/** The same action as a phase ledger row's pill says it: short enough for the
 *  ledger's fixed 140px action column. */
export function compactActionLabel(id: PhaseStateActionId | string, terms: ProviderTerms): string {
  switch (id) {
    case 'run':
      return t`Run`;
    case 'retry':
      return t`Retry`;
    case 'answer-decision':
      return t`Answer`;
    case 'restore-access':
      return t`Restore access`;
    case 'push-pr':
      return t`Push and open ${terms.changeShort}`;
    case 'return-ci':
      return t`Back to the agent`;
    case 'open-pr':
      return t`Open ${terms.changeShort}`;
    case 'merge-pr':
      return t`Merge ${terms.changeShort}`;
    case 'close-phase':
      return t`Close phase`;
    case 'landed-as':
      return t`Merged as another ${terms.changeShort}`;
    case 'manual-tick':
      return t`Tick criteria`;
    case 'create-follow-up':
      return t`Follow-up phase`;
    default:
      return id;
  }
}

/** The modal's "what will happen" line for the confirmable actions. */
export function actionExplanation(id: PhaseStateActionId | string, terms: ProviderTerms): string {
  switch (id) {
    case 'run':
      return t`Starts the agent on this phase.`;
    case 'retry':
      return t`Starts a new run to fix what the last one left failing.`;
    case 'push-pr':
      return t`Pushes the run's branch and opens a ${terms.change} for it, in one step.`;
    case 'return-ci':
      return t`Sends the phase back to its agent with the failed checks; its push updates the same ${terms.change}.`;
    case 'open-pr':
      return t`Opens a ${terms.change} for the branch already on the remote.`;
    case 'close-phase':
      return t`Deletes the run branch — on the remote too, if it is still there — and settles the phase as merged, which ticks its landing criteria.`;
    default:
      return '';
  }
}

/** The modal's "what happens to the branch" line; null where the action does
 *  not touch one (run starts fresh). */
export function actionBranchNote(id: PhaseStateActionId | string): string | null {
  switch (id) {
    case 'retry':
    case 'return-ci':
      return t`Continues on the existing run branch.`;
    case 'push-pr':
      return t`The branch goes to the remote unchanged, and its change request opens with it.`;
    case 'open-pr':
      return t`The branch stays as it is; only its change request opens.`;
    case 'close-phase':
      return t`Deletes the run branch once the phase is settled as merged.`;
    default:
      return null;
  }
}

/** One line under "Answer and rerun" when the answer was recorded but no run
 *  started (`rerun.code`), in the operator's words; null when the run started. */
export function rerunText(rerun: PhaseDecisionRerun): string | null {
  if (rerun.started) return null;
  switch (rerun.code) {
    case 'no-free-run-slot':
      return t`Answered — no free run slot right now, run it later.`;
    case 'low_quota':
      return t`Answered — the account's quota is low, run it later.`;
    case 'not-needed':
      return t`Answered — nothing to rerun: the answer leaves no run to make.`;
    case 'deps-unmet':
      return t`Answered — the phase still waits on another phase, so no run started.`;
    case 'blocked-unchanged':
      return t`Answered — the doc has not changed since the run stopped, so no run started.`;
    case 'not-attached':
      return t`Answered — phase runs are not attached here; run it by hand.`;
    case 'state-unreadable':
      return t`Answered — the phase's state could not be read; run it by hand.`;
    default: {
      const why = rerun.message !== undefined && rerun.message !== '' ? rerun.message : (rerun.code ?? '');
      return why === '' ? t`Answered — the run did not start.` : t`Answered — the run did not start: ${why}`;
    }
  }
}

/** What a daemon-offered answer of a criterion-impossible stop does, said
 *  under the option before the operator picks it. */
export function daemonOptionNote(id: string): string | null {
  switch (id) {
    case 'hand-over':
      return t`the criteria the agent cannot close become [MANUAL] — you close them by hand; the rest of the work lands as usual`;
    case 'split-off':
      return t`those criteria move into a new phase at the end of the plan; this phase goes on without them`;
    default:
      return null;
  }
}

const OPTION_LABEL_FALLBACK: Record<string, () => string> = {
  'allow-add-to-scope': () => t`Allow · add to scope`,
  reject: () => t`Reject`,
  'repeat-review': () => t`Repeat the review`,
  'accept-as-is': () => t`Accept as is`,
  'hand-over': () => t`Hand these criteria to me`,
  'split-off': () => t`Split them off into a new phase`,
  // The test-first decision (phaserun/tdd_rounds.go).
  relaunch: () => t`Relaunch from a clean branch`,
  accept: () => t`Accept as is`,
  'tdd-off': () => t`Turn the test-first check off for this phase`,
  'rerun-check': () => t`Re-run the check`,
  // Offered below strict by a review or test-first decision (phaserun/raise_quality.go).
  'raise-quality': () => t`Raise this phase to strict and relaunch from a clean branch`,
};

/** Who a hand-over blames, as the Needs-you card's chip says it. */
export type HandoverBlame = 'doc' | 'executor' | 'test-writer';

/** A decision's hand-over cause, read from the words the daemon itself writes
 *  (the decision carries no cause field): a review decision whose question
 *  quotes phaserun.HandoverSpecReason — "the review says the phase doc itself
 *  is wrong (spec)" — blames the doc; one that says "still fails after round"
 *  blames the executor; a stop whose question or reason starts with the
 *  test-writer stage's run_error prefix ("test-writer:") blames the test
 *  writer. Anything else — a guard, an agent stop, an incomplete review — is
 *  not a hand-over the chip names, and gets null. */
export function handoverCause(source: string | null, question: string | null): HandoverBlame | null {
  const q = (question ?? '').trim();
  if (source === 'review') {
    // The daemon's own words (phaserun/review_rounds.go), matched, never shown.
    // i18n-ignore
    if (q.includes('the phase doc itself is wrong')) return 'doc';
    // i18n-ignore
    if (q.includes('still fails after round')) return 'executor';
    return null;
  }
  if (/^test-writer:/i.test(q)) return 'test-writer';
  return null;
}

/** The chip's words for a cause. */
export function handoverBlameLabel(c: HandoverBlame): string {
  switch (c) {
    case 'doc':
      return t`doc`;
    case 'executor':
      return t`executor`;
    default:
      return t`test-writer`;
  }
}

/** The daemon's own answers to a criterion-impossible stop, which lead its
 *  option list: the two ways on that need no new run of the same doc. */
export const DAEMON_STOP_OPTIONS: readonly string[] = ['hand-over', 'split-off'];

/** A decision option's label — the agent's own wording when it has one, else
 *  the daemon's own guard/review options, worded here. */
export function optionLabel(option: PhaseStateOption): string {
  if (option.label !== undefined && option.label !== '') return option.label;
  return (OPTION_LABEL_FALLBACK[option.id] ?? (() => option.id))();
}

const CONSEQUENCE_TEXT: Record<string, () => string> = {
  'keeps-branch': () => t`keeps the run branch`,
  'drops-branch': () => t`drops the run branch`,
};

/** What answering this option does to the run's branch, or null when the
 *  answer does not touch one. */
export function optionConsequence(option: PhaseStateOption): string | null {
  if (option.consequence === undefined || option.consequence === '') return null;
  return (CONSEQUENCE_TEXT[option.consequence] ?? (() => option.consequence as string))();
}

/** Next to the disabled Retry while restore-access is open: how many of the
 *  access steps the operator still has to do. */
export function accessStepsLeft(n: number): string {
  return plural(n, { one: '# access step left', few: '# access steps left', many: '# access steps left', other: '# access steps left' });
}

/** Who closed a done need, in words (not by color alone): the operator, or —
 *  an external change request — the code host's own merge check. */
export function needDoneByText(kind: string, doneBy: string | undefined): string {
  if (doneBy === 'provider') return kind === 'external' ? t`Merged (checked automatically)` : t`Checked automatically`;
  if (kind === 'external') return t`Marked merged by you`;
  return t`Marked done by you`;
}
