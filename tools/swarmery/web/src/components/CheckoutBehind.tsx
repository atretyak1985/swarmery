// The project page's note on a local default branch that lags its remote (plan
// 102, phase 5, SC-7). It reads GET /api/projects/{id}/checkout — which never
// fetches, so the count is as fresh as the last fetch — and says how many
// commits the project's own checkout is behind.
//
// Silence rule: nothing behind (or no repository, no remote, a failed read) →
// null, no wrapper, so the page's rhythm is the same as before it existed.
//
// When a fast-forward is safe it offers one button. The daemon fetches and
// judges again before it moves anything, so a click can still be refused: the
// refusal replaces the shown state. Live sessions in the checkout ask for a
// confirmation first. In a state that is not safe it leads with what to do,
// then lists the files in the way — and changes nothing.

import { plural, t } from '@lingui/core/macro';
import { Trans } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import { fastForwardProjectCheckout, fetchProjectCheckout, ProjectCheckoutError } from '../api';
import type { ProjectCheckout } from '../api/types';

export interface CheckoutBehindProps {
  projectId: number | null;
}

const BTN_BASE =
  'rounded-md border px-2 py-0.5 font-mono text-[10.5px] transition-colors focus-visible:outline focus-visible:outline-2 disabled:cursor-not-allowed disabled:opacity-50';
const BTN_PRIMARY = `${BTN_BASE} border-amber/50 text-amber hover:bg-amber/15 focus-visible:outline-amber`;
const BTN_SOFT = `${BTN_BASE} border-line text-ink-2 hover:bg-surface2 focus-visible:outline-ink-dim`;

/** What the operator does first, for a state that refuses the update. */
function adviceFor(st: ProjectCheckout): string | null {
  const def = st.defaultBranch;
  const branch = st.branch;
  switch (st.reason) {
    case 'other-branch':
      return branch === ''
        ? t`The project folder has a detached HEAD. Switch it to ${def} to update it here.`
        : t`The project folder is on ${branch}. Switch it to ${def} to update it here.`;
    case 'ahead':
      return plural(st.ahead, {
        one: `${def} also has # local commit. Push it or move it to a branch first: only a fast-forward is done here.`,
        few: `${def} also has # local commits. Push them or move them to a branch first: only a fast-forward is done here.`,
        many: `${def} also has # local commits. Push them or move them to a branch first: only a fast-forward is done here.`,
        other: `${def} also has # local commits. Push them or move them to a branch first: only a fast-forward is done here.`,
      });
    case 'dirty':
      return t`Commit or discard the changes in these files first, then update:`;
    case 'blocked-by-untracked':
      return t`Move or delete these files first — the incoming commits change them:`;
    case 'operation-in-progress':
      return t`Finish or abort the merge or rebase in progress in the project folder first.`;
    default:
      return null;
  }
}

/** The files a refused state lists, in the daemon's order, without repeats. */
function filesFor(st: ProjectCheckout): string[] {
  if (st.reason === 'dirty') return [...new Set([...st.dirtyFiles, ...st.blockingFiles])];
  if (st.reason === 'blocked-by-untracked') return st.blockingFiles;
  return [];
}

export function CheckoutBehind({ projectId }: CheckoutBehindProps): JSX.Element | null {
  const [status, setStatus] = useState<ProjectCheckout | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback((): void => {
    if (projectId === null) return;
    fetchProjectCheckout(projectId)
      .then((st) => setStatus(st))
      .catch(() => setStatus(null));
  }, [projectId]);

  useEffect(() => {
    setStatus(null);
    setConfirming(false);
    setError(null);
    load();
  }, [load]);

  const update = async (confirmLiveSessions: boolean): Promise<void> => {
    if (projectId === null) return;
    setBusy(true);
    setError(null);
    try {
      await fastForwardProjectCheckout(projectId, confirmLiveSessions);
      setConfirming(false);
      load();
    } catch (e: unknown) {
      if (e instanceof ProjectCheckoutError && e.status !== null) {
        setStatus(e.status);
        setConfirming(e.reason === 'live-sessions');
      } else {
        setError(e instanceof Error ? e.message : String(e));
      }
    } finally {
      setBusy(false);
    }
  };

  if (status === null || status.behind === 0) return null;

  const def = status.defaultBranch;
  const remoteRef = status.remoteRef;
  const headline = plural(status.behind, {
    one: `Local ${def} is # commit behind ${remoteRef}`,
    few: `Local ${def} is # commits behind ${remoteRef}`,
    many: `Local ${def} is # commits behind ${remoteRef}`,
    other: `Local ${def} is # commits behind ${remoteRef}`,
  });
  const safe = status.canFastForward || status.reason === 'live-sessions';
  const advice = safe ? null : adviceFor(status);
  const files = safe ? [] : filesFor(status);

  const onUpdate = (): void => {
    if (status.liveSessions > 0) {
      setConfirming(true);
      return;
    }
    void update(false);
  };

  return (
    <section
      aria-label={t`Local branch behind its remote`}
      data-testid="checkout-behind"
      data-reason={status.reason}
      className="mt-3 rounded-xl border border-amber/40 bg-amber/10 px-3.5 py-2.5 font-mono text-[11px] text-amber"
    >
      <div role="status" className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        <span className="font-semibold">{headline}</span>
        {safe && !confirming && (
          <span className="ml-auto">
            <button type="button" className={BTN_PRIMARY} onClick={onUpdate} disabled={busy} aria-busy={busy}>
              {t`Update ${def}`}
            </button>
          </span>
        )}
      </div>
      {safe && confirming && (
        <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1.5 text-ink-2">
          <span>
            {plural(status.liveSessions, {
              one: '# session is working in this checkout. Updating it changes files under it.',
              few: '# sessions are working in this checkout. Updating it changes files under them.',
              many: '# sessions are working in this checkout. Updating it changes files under them.',
              other: '# sessions are working in this checkout. Updating it changes files under them.',
            })}
          </span>
          <span className="ml-auto flex items-center gap-2">
            <button
              type="button"
              className={BTN_PRIMARY}
              onClick={() => void update(true)}
              disabled={busy}
              aria-busy={busy}
            >
              <Trans>Update anyway</Trans>
            </button>
            <button type="button" className={BTN_SOFT} onClick={() => setConfirming(false)} disabled={busy}>
              <Trans>Cancel</Trans>
            </button>
          </span>
        </div>
      )}
      {advice !== null && <p className="mt-2 text-ink-2">{advice}</p>}
      {files.length > 0 && (
        <ul aria-label={t`Files in the way`} className="mt-1.5 list-disc pl-5 text-ink-2">
          {files.map((f) => (
            <li key={f} className="break-all">
              {f}
            </li>
          ))}
        </ul>
      )}
      {error !== null && (
        <p role="alert" className="mt-2 text-red">
          {error}
        </p>
      )}
    </section>
  );
}
