// Run branches stranded under a phase id that no longer exists (phasediag's
// orphan-branch blocker: a swarm/phase-<id> branch whose id matches no phase row,
// with commits ahead of base). The phase state (internal/phasestate) does not
// model them — they are a fact about the repo, not about this phase — so this
// reads them from the phase diagnosis and offers the two ways out the retired
// run-outcome window offered: land the work (push + change request) or delete
// the branch. Renders nothing when there is no orphan.

import { plural } from '@lingui/core/macro';
import { useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import { deleteOrphanBranch, fetchPhaseDiagnosis, landOrphanBranch } from '../../api';
import type { PhaseBlocker } from '../../api/types';
import { safeHref } from '../../lib/safeHref';

interface Orphan {
  branch: string;
  commitsAhead: number;
  base: string | null;
}

/** The orphan-branch blockers that name a branch — the server's name, never one
 *  rebuilt client-side. */
export function orphansOf(blockers: readonly PhaseBlocker[]): Orphan[] {
  return blockers
    .filter((b) => b.kind === 'orphan-branch' && (b.branch ?? '') !== '')
    .map((b) => ({ branch: b.branch ?? '', commitsAhead: b.commitsAhead ?? 0, base: b.base ?? null }));
}

const BTN = 'rounded border px-2.5 py-1 font-mono text-[11px] disabled:cursor-not-allowed disabled:opacity-50';

function OrphanRow({
  taskId,
  orphan,
  onChanged,
}: {
  taskId: number;
  orphan: Orphan;
  onChanged: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState<'land' | 'delete' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [landedUrl, setLandedUrl] = useState<string | null>(null);
  const { branch, commitsAhead } = orphan;

  const act = (kind: 'land' | 'delete'): void => {
    setBusy(kind);
    setError(null);
    const req =
      kind === 'land'
        ? landOrphanBranch(taskId, branch).then((res) => setLandedUrl(safeHref(res.url)))
        : deleteOrphanBranch(taskId, branch).then(() => {
            setConfirming(false);
            onChanged();
          });
    req
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(null));
  };

  const commits = plural(commitsAhead, {
    one: '# commit',
    few: '# commits',
    many: '# commits',
    other: '# commits',
  });

  return (
    <li className="flex flex-wrap items-center gap-2" data-testid="orphan-branch">
      <span className="font-mono text-[11px] text-ink-2">{branch}</span>
      <span className="font-mono text-[10.5px] text-ink-faint">{commits}</span>
      {landedUrl !== null ? (
        <a href={landedUrl} target="_blank" rel="noreferrer" className="font-mono text-[11px] text-brand hover:underline">
          {t`change request opened`} ↗
        </a>
      ) : confirming ? (
        <>
          <span className="font-mono text-[10.5px] text-ink-dim">{t`Delete ${branch}? Its commits will be lost.`}</span>
          <button
            type="button"
            disabled={busy !== null}
            onClick={() => act('delete')}
            className={`${BTN} border-red/40 bg-red/10 font-semibold text-red hover:bg-red/20`}
          >
            {busy === 'delete' ? t`deleting…` : t`Delete permanently`}
          </button>
          <button
            type="button"
            disabled={busy !== null}
            onClick={() => setConfirming(false)}
            className="font-mono text-[11px] text-ink-dim hover:text-ink disabled:opacity-50"
          >
            {t`Cancel`}
          </button>
        </>
      ) : (
        <>
          <button
            type="button"
            disabled={busy !== null}
            onClick={() => act('land')}
            data-tip={t`push ${branch} and open a change request for it`}
            className={`${BTN} border-brand/60 text-brand hover:bg-brand/10`}
          >
            {busy === 'land' ? t`landing…` : t`Land`}
          </button>
          <button
            type="button"
            disabled={busy !== null}
            onClick={() => setConfirming(true)}
            data-tip={t`throw this work away`}
            className={`${BTN} border-red/40 bg-red/5 text-red hover:bg-red/10`}
          >
            {t`Delete branch`}
          </button>
        </>
      )}
      {error !== null && (
        <p role="alert" className="w-full font-mono text-[10.5px] text-red">
          {error}
        </p>
      )}
    </li>
  );
}

export function OrphanBranches({ taskId, phaseId }: { taskId: number; phaseId: number }): JSX.Element | null {
  const { t } = useLingui();
  const [orphans, setOrphans] = useState<Orphan[]>([]);

  const load = useCallback((): (() => void) => {
    let live = true;
    fetchPhaseDiagnosis(taskId, phaseId)
      .then((d) => {
        if (live) setOrphans(orphansOf(d.blockers));
      })
      // The diagnosis is only read for this side list: when it fails the state
      // block above still says everything about the phase itself.
      .catch(() => {
        if (live) setOrphans([]);
      });
    return () => {
      live = false;
    };
  }, [taskId, phaseId]);

  useEffect(() => load(), [load]);

  if (orphans.length === 0) return null;
  return (
    <div>
      <h3 className="font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase">{t`Stranded run branches`}</h3>
      <p className="mt-1 text-[12px] text-ink-dim">
        {t`These branches hold commits under a phase id no plan row has any more. Land the work you want; delete the rest.`}
      </p>
      <ul className="m-0 mt-2 list-none space-y-1.5 p-0">
        {orphans.map((o) => (
          <OrphanRow key={o.branch} taskId={taskId} orphan={o} onChanged={() => void load()} />
        ))}
      </ul>
    </div>
  );
}
