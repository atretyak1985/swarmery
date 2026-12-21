// The leftover-worktree refusal of a phase run (plan 098): what blocks the run,
// in plain words, and the two ways out.
//
// A phase run that died mid-way (a spend limit, a daemon restart) leaves its
// worktree behind on purpose: it may hold the only copy of the work. When the
// commit the next run must start on has moved since, the daemon refuses every
// restart with 409 cannot-stack and a `worktree` object. This modal shows those
// facts and lets the daemon resolve it (POST …/worktree/resolve):
//
//   - «Continue from this work» — the uncommitted files become a commit on the
//     phase branch and the moved branch is merged in; nothing is lost;
//   - «Start from scratch» — the worktree and its branch are deleted, after a
//     second step that names what goes and asks for an explicit tick.
//
// Neither starts the run: on success the modal calls onResolved and the caller
// retries the run that was refused. Shaped like PlanUncommittedModal.

import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { type ResolveWorktreeError, resolveStaleWorktree } from '../api';
import type { StaleWorktree } from '../api/types';

type Busy = 'continue' | 'discard' | null;

function Spinner(): JSX.Element {
  return (
    <span
      aria-hidden="true"
      className="mr-1.5 inline-block h-2.5 w-2.5 animate-spin rounded-full border border-current border-t-transparent align-[-1px]"
    />
  );
}

export function PhaseWorktreeStaleModal({
  taskId,
  phaseId,
  phaseName,
  worktree,
  onResolved,
  onClose,
}: {
  taskId: number;
  phaseId: number;
  phaseName: string;
  worktree: StaleWorktree;
  /** Called once after a 200: the caller retries the refused run. */
  onResolved: () => void;
  onClose: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [busy, setBusy] = useState<Busy>(null);
  const [confirming, setConfirming] = useState(false);
  const [ticked, setTicked] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [conflict, setConflict] = useState<string[] | null>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape' && busy === null) onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose, busy]);

  const { branch, stackedOn, path, commitsAhead, dirtyFiles } = worktree;
  const missing = worktree.missingTip.slice(0, 8);

  const resolve = (action: 'continue' | 'discard'): void => {
    setBusy(action);
    setError(null);
    const body = action === 'continue' ? ({ action } as const) : ({ action, confirm: branch } as const);
    resolveStaleWorktree(taskId, phaseId, body)
      .then(() => {
        setBusy(null);
        onResolved();
      })
      .catch((e: unknown) => {
        setBusy(null);
        const err = e as ResolveWorktreeError;
        if (e instanceof Error && err.code === 'merge-conflict') {
          setConflict(err.files ?? []);
          return;
        }
        setError(e instanceof Error ? e.message : String(e));
      });
  };

  const disabled = busy !== null;
  const title = t`A worktree from the previous run is left over`;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-bg/70 p-4"
      role="dialog"
      aria-modal="true"
      aria-label={title}
      onClick={() => {
        if (!disabled) onClose();
      }}
    >
      <div
        className="flex max-h-[85vh] w-full max-w-lg flex-col rounded-xl border border-line bg-surface px-4 py-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="min-w-0">
          <div className="font-mono text-[10px] tracking-[0.16em] text-amber uppercase">
            <Trans>run not started</Trans> · {phaseName}
          </div>
          <div className="font-display mt-0.5 text-[14px] font-bold text-ink">{title}</div>
        </div>

        <div className="mt-3 min-h-0 flex-1 space-y-4 overflow-y-auto">
          <p className="text-[12px] leading-relaxed text-ink-2">
            <Trans>
              The previous run of this phase was interrupted and left its worktree behind. The branch{' '}
              <code className="font-mono text-[11.5px] text-ink">{stackedOn}</code> has moved since, so a new run cannot
              start until the worktree is updated or removed.
            </Trans>
          </p>

          <div className="space-y-1 rounded-lg border border-line bg-bg/40 px-2.5 py-2 font-mono text-[10.5px] text-ink-2">
            <div className="flex flex-wrap gap-x-3 gap-y-0.5">
              <span className="text-ink">{branch}</span>
              <span>{t`commits: ${commitsAhead}`}</span>
              <span>{t`uncommitted files: ${dirtyFiles}`}</span>
              <span>
                <Trans>
                  missing commit <code className="text-ink">{missing}</code>
                </Trans>
              </span>
            </div>
            <div className="break-all text-ink-dim select-all">{path}</div>
          </div>

          {conflict !== null && (
            <div role="alert" className="rounded-lg border border-red/40 bg-red/10 px-2.5 py-2">
              <div className="font-mono text-[11px] font-semibold text-red">
                <Trans>The merge failed: a conflict in the files</Trans>
              </div>
              <ul className="mt-1 space-y-0.5">
                {conflict.map((f) => (
                  <li key={f} className="font-mono text-[10.5px] break-all text-ink-2">
                    {f}
                  </li>
                ))}
              </ul>
              <p className="mt-1 text-[11.5px] text-ink-2">
                <Trans>Resolve it in the worktree by hand, or start from scratch.</Trans>
              </p>
            </div>
          )}

          {error !== null && (
            <p role="alert" className="font-mono text-[11px] text-red">
              {error}
            </p>
          )}

          {!confirming ? (
            <div className="space-y-3">
              <div>
                <button
                  type="button"
                  disabled={disabled || conflict !== null}
                  onClick={() => resolve('continue')}
                  className="rounded-lg border border-brand/60 bg-brand/10 px-3.5 py-1.5 font-mono text-[11.5px] font-semibold text-brand transition-colors hover:bg-brand/20 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {busy === 'continue' && <Spinner />}
                  <Trans>Continue from this work</Trans>
                </button>
                <p className="mt-1 text-[11.5px] text-ink-dim">
                  <Trans>
                    The uncommitted files become a commit on the phase branch, and{' '}
                    <code className="font-mono text-[11px]">{stackedOn}</code> is merged into it. Nothing is lost.
                  </Trans>
                </p>
              </div>
              <div>
                <button
                  type="button"
                  disabled={disabled}
                  onClick={() => setConfirming(true)}
                  className="rounded-lg border border-red/40 bg-red/5 px-3.5 py-1.5 font-mono text-[11.5px] text-red transition-colors hover:bg-red/10 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  <Trans>Start from scratch</Trans>
                </button>
                <p className="mt-1 text-[11.5px] text-ink-dim">
                  {t`The worktree and the branch are deleted together with ${commitsAhead} commits and ${dirtyFiles} files.`}
                </p>
              </div>
            </div>
          ) : (
            <div className="space-y-2 rounded-lg border border-red/40 bg-red/5 px-2.5 py-2">
              <p className="text-[12px] text-ink">
                {t`The worktree and the branch are deleted together with ${commitsAhead} commits and ${dirtyFiles} files.`}
              </p>
              <ul className="space-y-0.5 font-mono text-[10.5px] text-ink-2">
                <li>{branch}</li>
                <li>{t`commits: ${commitsAhead}`}</li>
                <li>{t`uncommitted files: ${dirtyFiles}`}</li>
                <li className="break-all">{path}</li>
              </ul>
              <label className="flex items-center gap-2 text-[12px] text-ink">
                <input type="checkbox" checked={ticked} disabled={disabled} onChange={(e) => setTicked(e.target.checked)} />
                <Trans>Yes, delete this work</Trans>
              </label>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  disabled={disabled || !ticked}
                  onClick={() => resolve('discard')}
                  className="rounded-lg border border-red/60 bg-red/15 px-3.5 py-1.5 font-mono text-[11.5px] font-semibold text-red transition-colors hover:bg-red/25 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {busy === 'discard' && <Spinner />}
                  <Trans>Delete and start again</Trans>
                </button>
                <button
                  type="button"
                  disabled={disabled}
                  onClick={() => {
                    setConfirming(false);
                    setTicked(false);
                  }}
                  className="font-mono text-[11px] text-ink-dim hover:text-ink disabled:opacity-50"
                >
                  <Trans>Back</Trans>
                </button>
              </div>
            </div>
          )}
        </div>

        <div className="mt-4 flex items-center justify-end">
          <button
            type="button"
            disabled={disabled}
            onClick={onClose}
            className="font-mono text-[11.5px] text-ink-dim transition-colors hover:text-ink disabled:opacity-50"
          >
            <Trans>Close</Trans>
          </button>
        </div>
      </div>
    </div>
  );
}
