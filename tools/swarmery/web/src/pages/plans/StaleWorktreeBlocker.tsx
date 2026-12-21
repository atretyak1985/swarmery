// The worktree-stale blocker on the phase page (plan 098, SC-4): the diagnosis
// says a leftover worktree of an interrupted run lacks the commit the next run
// would start on, so pressing run would only be refused. The line says so before
// anyone presses run, and «Resolve» opens the same modal the refused run opens.
//
// The phase state (internal/phasestate) does not model the leftover — like the
// stranded run branches (OrphanBranches) it is read from the phase diagnosis, and
// only for a phase whose last run ended without finishing (failed, blocked,
// partial): a running phase owns its worktree, and an idle or done one has no
// interrupted run to leave one behind. Renders nothing otherwise.

import { useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { fetchPhaseDiagnosis } from '../../api';
import type { EpicPhase, StaleWorktree } from '../../api/types';
import { PhaseWorktreeStaleModal } from '../../components/PhaseWorktreeStaleModal';

const ASKED: ReadonlySet<EpicPhase['runState']> = new Set(['failed', 'blocked', 'partial']);

export function StaleWorktreeBlocker({
  taskId,
  phase,
  onRetry,
}: {
  taskId: number;
  phase: Pick<EpicPhase, 'id' | 'name' | 'runState'>;
  /** Starts the phase run again once the leftover is resolved. */
  onRetry: () => void;
}): JSX.Element | null {
  const { t } = useLingui();
  const [stale, setStale] = useState<{ summary: string; worktree: StaleWorktree } | null>(null);
  const [open, setOpen] = useState(false);
  const asked = ASKED.has(phase.runState);

  useEffect(() => {
    if (!asked) {
      setStale(null);
      return;
    }
    let live = true;
    fetchPhaseDiagnosis(taskId, phase.id)
      .then((d) => {
        const b = d.blockers.find((x) => x.kind === 'worktree-stale' && x.worktree !== undefined);
        if (live) setStale(b?.worktree !== undefined ? { summary: b.summary, worktree: b.worktree } : null);
      })
      // Only this line reads it: when it fails the state block still speaks.
      .catch(() => {
        if (live) setStale(null);
      });
    return () => {
      live = false;
    };
  }, [taskId, phase.id, asked]);

  if (stale === null) return null;
  return (
    <>
      <div
        data-testid="worktree-stale"
        className="mb-4 flex flex-wrap items-center gap-2 rounded-md border border-l-[3px] border-amber/50 bg-amber/5 px-3 py-2"
      >
        <span className="font-bold text-amber" aria-hidden="true">
          ●
        </span>
        <span className="text-[12.5px] text-ink">{t`A worktree from the previous run is left over and blocks the next run`}</span>
        <span className="font-mono text-[10.5px] text-ink-faint">{stale.worktree.branch}</span>
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="ml-auto rounded border border-amber/60 px-2.5 py-1 font-mono text-[11px] font-semibold text-amber hover:bg-amber/10"
        >
          {t`Sort it out`}
        </button>
      </div>
      {open && (
        <PhaseWorktreeStaleModal
          taskId={taskId}
          phaseId={phase.id}
          phaseName={phase.name}
          worktree={stale.worktree}
          onClose={() => setOpen(false)}
          onResolved={() => {
            setOpen(false);
            setStale(null);
            onRetry();
          }}
        />
      )}
    </>
  );
}
