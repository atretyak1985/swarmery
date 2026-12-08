// The deterministic test-first check, in the phase's Checks block beside Verify
// and Review.
//
// It is a BLOCK rather than a chip, unlike VerifyVerdictChip, and that is the
// whole design decision here. A verify verdict is a grade: the operator's next
// move is the same whatever the reason, so a chip with the detail in a tooltip is
// enough. A TDD failure is four different situations with four different next
// moves — redo the run (history), write the code (green), restore a test
// (frozen) — and the one the operator is in is decided by `check`, the files and
// the commit. Hiding those in a tooltip would send them to the daemon log for the
// facts that decide what to do.
//
// The class distinction is rendered, not just stated: `history` means no further
// work on this branch can fix it, which is the difference between "keep going"
// and "start again", and it is the single most expensive thing to get wrong.

import { plural, t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import type { PhaseTddCheck, PhaseTddMode, PhaseTddVerdict, TddDetail } from '../../api/types';

/** How many of a failure's files are listed before the rest become a count. The
 *  block is a nudge toward the right file, not a report. */
const MAX_FILES = 6;

/** Short SHA: a 40-character hash in a 10px mono row is noise, and the first
 *  seven are what the operator pastes into `git show`. */
function shortSha(sha: string): string {
  return sha.length > 7 ? sha.slice(0, 7) : sha;
}

/** What each check asked, in the operator's words rather than the enum's.
 *
 *  Exported because the component's test asserts the four labels, and a test
 *  re-deriving the copy would pass while the UI said something else. */
export function tddCheckLabel(check: PhaseTddCheck): string {
  switch (check) {
    case 'tests-only':
      return t`the first commit was not tests only`;
    case 'red':
      return t`the tests already passed at the first commit`;
    case 'green':
      return t`the tests still fail at the last commit`;
    case 'frozen':
      return t`test files changed after the first commit`;
    default:
      return t`the test-first check did not pass`;
  }
}

/** The one-line meaning of a class, which is what decides the next action.
 *
 *  `blocked` is not rendered through here — an error verdict has its own branch
 *  below, because "the next run can put it right" is exactly the wrong advice
 *  when nothing about the branch is wrong. */
function classLabel(cls: string): string {
  return cls === 'history'
    ? t`history — no further work on this branch can change it; the run has to be redone`
    : t`fixable — the next run on this branch can put it right`;
}

export interface TddVerdictProps {
  mode: PhaseTddMode;
  verdict: PhaseTddVerdict | null;
  detail: TddDetail | null;
}

/** The phase's test-first check. Renders nothing at all for a phase whose doc did
 *  not opt in — which is every phase until an author writes `**TDD:** on`, and
 *  the reason the whole mechanism is invisible to existing plans. */
export function TddVerdict({ mode, verdict, detail }: TddVerdictProps): JSX.Element | null {
  const { t } = useLingui();
  if (mode !== 'on') return null;

  const label = t`TDD check`;
  const shell = (tone: string, body: JSX.Element): JSX.Element => (
    <div role="status" aria-label={label} className={`rounded-md border px-2 py-1.5 font-mono text-[11px] ${tone}`}>
      {body}
    </div>
  );

  if (verdict === 'pass') {
    return shell(
      'border-green/40 bg-green/10 text-green',
      <Trans>test-first confirmed — the tests were written first, failed, and pass now</Trans>,
    );
  }
  if (verdict === 'not-applicable') {
    return shell(
      'border-line-strong bg-surface2 text-ink-dim',
      <Trans>
        this phase asked for the test-first check, but the project declares no test suites (`tdd.suites` in
        .claude/project.json) — nothing was checked, and nothing is held
      </Trans>,
    );
  }
  if (verdict === null) {
    return shell(
      'border-amber/40 bg-amber/10 text-amber',
      <Trans>not checked yet — this phase asked for the test-first check and carries no verdict</Trans>,
    );
  }
  // The check could not RUN. Rendered apart from a failure, because the two send
  // the operator to different places: a failure is about the branch's commits,
  // an error is about git, the disk or the daemon, and the only thing to act on
  // is the reason. Borrowing the failure copy here ("the test-first check did not
  // pass", "fixable — the next run can put it right") would send someone to
  // rewrite code that is fine.
  if (verdict === 'error') {
    return shell(
      'border-amber/40 bg-amber/10 text-amber',
      <div className="space-y-1">
        <div className="font-semibold">
          <Trans>the test-first check could not run</Trans>
        </div>
        {detail !== null && detail.reason !== '' && <div className="text-[10.5px] break-words">{detail.reason}</div>}
        <div className="text-[10.5px] text-ink-dim">
          <Trans>
            the phase is held until it can: nothing confirms the tests came first. Fix what stopped the check, then run
            the phase again
          </Trans>
        </div>
      </div>,
    );
  }

  // A failure. Everything below is the detail, because the detail IS the action.
  const files = detail?.files ?? [];
  const shown = files.slice(0, MAX_FILES);
  const rest = files.length - shown.length;
  return shell(
    'border-red/40 bg-red/10 text-red',
    <div className="space-y-1">
      <div className="font-semibold">{tddCheckLabel(detail?.check ?? '')}</div>
      {detail !== null && detail.class !== '' && <div className="text-[10.5px] text-ink-dim">{classLabel(detail.class)}</div>}
      {detail !== null && detail.reason !== '' && <div className="text-[10.5px] break-words">{detail.reason}</div>}
      {shown.length > 0 && (
        <ul className="m-0 list-none space-y-px p-0 text-[10.5px]">
          {shown.map((f) => (
            <li key={f} className="break-all">
              {f}
            </li>
          ))}
          {rest > 0 && (
            <li className="text-ink-faint">
              {plural(rest, { one: '+# more', few: '+# more', many: '+# more', other: '+# more' })}
            </li>
          )}
        </ul>
      )}
      <div className="flex flex-wrap gap-x-3 text-[10.5px] text-ink-dim">
        {detail !== null && detail.commit !== '' && (
          <span>
            <Trans>commit</Trans> {shortSha(detail.commit)}
          </span>
        )}
        {detail !== null && detail.suite !== '' && (
          <span>
            <Trans>suite</Trans> {detail.suite}
          </span>
        )}
      </div>
      {detail !== null && detail.output !== '' && (
        <pre className="m-0 max-h-40 overflow-auto rounded border border-line bg-surface2 px-1.5 py-1 text-[10px] whitespace-pre-wrap text-ink-dim">
          {detail.output}
        </pre>
      )}
    </div>,
  );
}
