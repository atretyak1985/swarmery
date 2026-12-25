// Workspace status bar (fusion phase 4): the fixed strip at the bottom of the
// project workspace. Shows the live Waiting/Running/Blocked counts for the
// current project (derived client-side from the board query + task_updated WS,
// so it updates without a refresh), the dispatcher state chip (paused/active
// from GET /api/dispatch), a per-project pause toggle, and the daemon version.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useRef, useState } from 'react';
import type { DispatchStatus } from '../api/types';
import { fetchDispatchStatus, pauseDispatch } from '../api';
import { VcsAuthBanner } from '../components/VcsAuthBanner';
import { VersionLabel } from '../components/VersionLabel';
import { useHealth } from '../lib/health';
import { projectScopeKey } from './scopeKey';
import type { BoardCounts } from './boardModel';
import { Chevron } from '../components/Chevron';

const POLL_MS = 15_000;

function Dot({ className }: { className: string }): JSX.Element {
  return <span aria-hidden="true" className={`inline-block h-[7px] w-[7px] rounded-full ${className}`} />;
}

export function StatusBar({
  counts,
  projectId,
  terminalOpen = false,
  terminalCount = 0,
  onToggleTerminal,
  inMenu = false,
}: {
  counts: BoardCounts;
  projectId: number | null;
  /** Whether the terminal dock is currently visible (drives the chevron). */
  terminalOpen?: boolean;
  /** Open terminal tabs — shown on the toggle, minimized or not. */
  terminalCount?: number;
  /** Toggles the bottom terminal dock; omitted (button hidden) until the
   * project path resolves. */
  onToggleTerminal?: (() => void) | undefined;
  /** Inside the phone nav's More: the same facts, wrapping, with room for a thumb. */
  inMenu?: boolean;
}): JSX.Element {
  const { t } = useLingui();
  const { health } = useHealth();
  const { waiting, running, blocked } = counts;
  const [dispatch, setDispatch] = useState<DispatchStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const aliveRef = useRef(true);

  const load = useCallback((): void => {
    fetchDispatchStatus()
      .then((d) => {
        if (aliveRef.current) setDispatch(d);
      })
      .catch(() => {
        if (aliveRef.current) setDispatch(null); // 503 (not attached) → hide the chip
      });
  }, []);

  useEffect(() => {
    aliveRef.current = true;
    load();
    const timer = setInterval(load, POLL_MS);
    return () => {
      aliveRef.current = false;
      clearInterval(timer);
    };
  }, [load]);

  const projectPaused =
    dispatch !== null && projectId !== null && dispatch.pausedScopes.includes(projectScopeKey(projectId));
  const globalPaused = dispatch?.globalPaused ?? false;

  const n = terminalCount;
  const terminalAriaLabel =
    n > 0
      ? terminalOpen
        ? t`hide terminal (${n} open)`
        : t`show terminal (${n} open)`
      : terminalOpen
        ? t`hide terminal`
        : t`show terminal`;

  const togglePause = (): void => {
    if (projectId === null || dispatch === null) return;
    setBusy(true);
    pauseDispatch('project', !projectPaused, projectId)
      .then(() => {
        if (aliveRef.current) load();
      })
      .catch(() => {
        /* surfaced by the next poll; keep the bar quiet */
      })
      .finally(() => {
        if (aliveRef.current) setBusy(false);
      });
  };

  return (
    <div className={`font-mono text-[11px] text-ink-dim ${
        inMenu
          ? 'mt-2 flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-line px-3 pt-3 pb-1 desk:hidden'
          : 'hidden h-7 shrink-0 items-center gap-4 overflow-hidden px-1.5 whitespace-nowrap desk:flex'
      }`}>
      <span className="flex items-center gap-1.5">
        <Dot className="bg-ink-faint" />
        {plural(waiting, { one: '# waits for its turn', few: '# wait for their turn', many: '# wait for their turn', other: '# wait for their turn' })}
      </span>
      <span className="flex items-center gap-1.5">
        <Dot className={running > 0 ? 'animate-pulse-dot bg-green' : 'bg-ink-faint'} />
        {plural(running, { one: '# is running', few: '# are running', many: '# are running', other: '# are running' })}
      </span>
      <span className="flex items-center gap-1.5">
        <Dot className={blocked > 0 ? 'bg-amber' : 'bg-ink-faint'} />
        {plural(blocked, { one: '# needs you', few: '# need you', many: '# need you', other: '# need you' })}
      </span>
      <VcsAuthBanner projectId={projectId} placement="status" />

      <span className={`flex items-center gap-4 ${inMenu ? '' : 'ml-auto'}`}>
        {onToggleTerminal !== undefined && (
          <button
            type="button"
            onClick={onToggleTerminal}
            aria-label={terminalAriaLabel}
            aria-pressed={terminalOpen}
            className={`flex cursor-pointer items-center gap-1 rounded-md px-1 py-0.5 transition-colors hover:text-ink ${
              terminalOpen ? 'text-ink' : ''
            }`}
          >
            <Trans>Terminal</Trans>
            {terminalCount > 0 && <span className="tabular-nums">{terminalCount}</span>}
            <span aria-hidden="true"><Chevron open={terminalOpen} /></span>
          </button>
        )}
        {dispatch !== null && (
          <>
            <span
              className="flex items-center gap-1.5"
              data-tip={
                globalPaused
                  ? t`dispatcher globally paused`
                  : t`${{ free: dispatch.freeSlots }} of ${{ max: dispatch.maxConcurrent }} slots free`
              }
            >
              <Dot className={globalPaused || projectPaused ? 'bg-amber' : 'bg-green'} />
              {globalPaused
                ? t`dispatcher paused`
                : projectPaused
                  ? t`project paused`
                  : t`dispatcher active`}
            </span>
            {projectId !== null && !globalPaused && (
              <button
                type="button"
                disabled={busy}
                onClick={togglePause}
                aria-label={projectPaused ? t`resume this project` : t`pause this project`}
                className="-ml-2 cursor-pointer rounded-md px-1 py-0.5 underline decoration-line-strong underline-offset-2 transition-colors hover:text-ink disabled:opacity-50"
              >
                {projectPaused ? t`resume` : t`pause`}
              </button>
            )}
          </>
        )}
        {health !== null && <VersionLabel health={health} className="hidden wide:inline" />}
      </span>
    </div>
  );
}
