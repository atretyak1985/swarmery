// The plan-is-not-committed refusal of "Run plan": what it means and the one way
// out of it.
//
// A plan that lives in the project's repository reaches a phase run only as far
// as git has it — the run works in a worktree of committed files. A plan nobody
// committed (or a mockup added to it later) is not there, so the first phase
// that reads it stops and waits for the operator. The daemon refuses the start
// instead (409 plan-uncommitted) and names the directory and the files.
//
// Like the dirty-branch modal it runs no git: it prints the commands and offers
// to start again once they have been run.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect } from 'react';
import { CommandRow } from './PlanBranchDirtyModal';

/** The structured 409 from POST /api/epics/{taskId}/run, already parsed. */
export type PlanUncommitted = {
  /** The plan directory, relative to the repository root. */
  planDir: string;
  /** Its files git does not track, relative to the repository root. */
  files: string[];
  /** The daemon's own sentence, shown when the directory could not be named. */
  message: string;
};

/** How many files the list shows before it folds the rest into a count. */
const SHOWN = 12;

export function PlanUncommittedModal({
  uncommitted,
  onClose,
  onRetry,
}: {
  uncommitted: PlanUncommitted;
  onClose: () => void;
  /** Replays the refused start. */
  onRetry: () => void;
}): JSX.Element {
  const { t } = useLingui();

  useEffect(() => {
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const { planDir, files } = uncommitted;
  const filesText = plural(files.length, {
    one: '# file',
    few: '# files',
    many: '# files',
    other: '# files',
  });
  const hidden = files.length - SHOWN;
  const planName = planDir.split('/').pop() ?? planDir;
  const addCmd = `git add ${planDir}`; // i18n-ignore — a shell command
  const commitCmd = `git commit -m "docs(specs): plan ${planName}"`; // i18n-ignore — a shell command

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-bg/70 p-4"
      role="dialog"
      aria-modal="true"
      aria-label={t`The plan is not committed`}
      onClick={onClose}
    >
      <div
        className="flex max-h-[85vh] w-full max-w-lg flex-col rounded-xl border border-line bg-surface px-4 py-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="min-w-0">
          <div className="font-mono text-[10px] tracking-[0.16em] text-amber uppercase">
            <Trans>run not started</Trans>
          </div>
          <div className="font-display mt-0.5 text-[14px] font-bold text-ink">
            <Trans>I cannot start a plan that is not committed</Trans>
          </div>
        </div>

        <div className="mt-3 min-h-0 flex-1 space-y-4 overflow-y-auto">
          {planDir === '' ? (
            <p className="text-[12px] leading-relaxed text-ink-2">{uncommitted.message}</p>
          ) : (
            <p className="text-[12px] leading-relaxed text-ink-2">
              <Trans>
                <code className="font-mono text-[11.5px] text-ink">{planDir}</code> holds{' '}
                <strong className="text-ink">{filesText}</strong> git does not track. A phase run
                works in a worktree of committed files, so it would not see them and would stop to
                ask you. Commit the plan, then start it again.
              </Trans>
            </p>
          )}

          {files.length > 0 && (
            <ul className="space-y-0.5 rounded-lg border border-line bg-bg/40 px-2.5 py-2">
              {files.slice(0, SHOWN).map((f) => (
                <li key={f} className="font-mono text-[10.5px] break-all text-ink-2">
                  {f}
                </li>
              ))}
              {hidden > 0 && (
                <li className="font-mono text-[10.5px] text-ink-dim">
                  <Trans>and {hidden} more</Trans>
                </li>
              )}
            </ul>
          )}

          {planDir !== '' && (
            <div>
              <div className="mb-1.5 font-mono text-[10px] tracking-[0.16em] text-ink-faint uppercase">
                <Trans>commit the plan</Trans>
              </div>
              <div className="space-y-1.5">
                <CommandRow cmd={addCmd} />
                <CommandRow cmd={commitCmd} />
              </div>
            </div>
          )}
        </div>

        <div className="mt-4 flex flex-wrap items-center justify-end gap-2">
          <button
            type="button"
            onClick={onClose}
            className="font-mono text-[11.5px] text-ink-dim transition-colors hover:text-ink"
          >
            <Trans>Close</Trans>
          </button>
          <button
            type="button"
            onClick={onRetry}
            className="rounded-lg border border-line-strong px-3.5 py-1.5 font-mono text-[11.5px] font-semibold text-ink transition-colors hover:bg-bg/60"
          >
            <Trans>Committed — start again</Trans>
          </button>
        </div>
      </div>
    </div>
  );
}
