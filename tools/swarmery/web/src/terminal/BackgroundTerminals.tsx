// Dock terminal session list (terminal-dock-webstorm phase 5): the shared
// list + row used by two surfaces — the toolbar's "Background terminals" menu
// (PTYs that are running but not open in any current tab, from
// GET /api/term/sessions) and the `too-many` Start overlay (every PTY that
// counts against the daemon's cap, so the operator can free a slot without
// leaving the dock). Both read the same DockTermSession DTO (api/types.ts,
// mirrors termSessionDTO in internal/api/term.go) and the same DELETE action.

import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import type { DockTermSession } from '../api/types';

/** `cwd` relative to the project root, or the absolute path when it isn't under it. */
export function relativeCwd(cwd: string, projectPath: string): string {
  if (projectPath === '') return cwd;
  if (cwd === projectPath) return '.';
  const prefix = projectPath.endsWith('/') ? projectPath : `${projectPath}/`;
  return cwd.startsWith(prefix) ? cwd.slice(prefix.length) : cwd;
}

/**
 * A path shortened to its last `keep` segments behind a leading "…/", so rows
 * stay narrow yet say where the terminal really is. The full path is the
 * row's tooltip.
 */
export function tailPath(path: string, keep = 2): string {
  const parts = path.split('/').filter((p) => p !== '');
  return parts.length <= keep ? path : `…/${parts.slice(-keep).join('/')}`;
}

/**
 * Where a row's terminal sits: the cwd relative to its project root, or — when
 * it IS the root ("."), which tells rows apart from none — the real folder's
 * tail. Paths outside the project (or long worktree ones) are shortened.
 */
export function shortCwd(cwd: string, projectPath: string): string {
  const rel = relativeCwd(cwd, projectPath);
  return tailPath(rel === '.' ? cwd : rel);
}

/** Whole minutes between `iso` and `now` (never negative — clock skew clamps to 0). */
function minutesSince(iso: string, now: number): number {
  const then = Date.parse(iso);
  if (Number.isNaN(then)) return 0;
  return Math.max(0, Math.round((now - then) / 60_000));
}

/**
 * The daemon's default DetachGrace — only a fallback for a daemon too old to
 * send `closesAt` (SWARMERY_TERM_DETACH_GRACE can change the real value).
 */
const DETACH_GRACE_MINUTES = 15;

/** Whole minutes from `now` until `iso` (never negative). */
function minutesUntil(iso: string, now: number): number | undefined {
  const at = Date.parse(iso);
  if (Number.isNaN(at)) return undefined;
  return Math.max(0, Math.round((at - now) / 60_000));
}

/** One row's status line: detached N min ago, and how long until the reaper closes it. */
function DetachedMeta({
  detachedAt,
  closesAt,
  now,
}: {
  detachedAt: string;
  closesAt: string | undefined;
  now: number;
}): JSX.Element {
  const since = minutesSince(detachedAt, now);
  const left =
    (closesAt !== undefined && closesAt !== '' ? minutesUntil(closesAt, now) : undefined) ??
    Math.max(0, DETACH_GRACE_MINUTES - since);
  return (
    <Trans>
      detached {since} min ago · closes in {left} min
    </Trans>
  );
}

/** One row's "last activity" fragment: how long ago anything moved in its PTY. */
function ActiveMeta({ lastActiveAt, now }: { lastActiveAt: string; now: number }): JSX.Element {
  const min = minutesSince(lastActiveAt, now);
  if (min < 1) return <Trans>active just now</Trans>;
  if (min < 60) return <Trans>active {min} min ago</Trans>;
  const hours = Math.floor(min / 60);
  if (hours < 48) return <Trans>active {hours} h ago</Trans>;
  const days = Math.floor(hours / 24);
  return <Trans>active {days} d ago</Trans>;
}

/**
 * One session row's name, most telling first: the title of the Claude Code
 * session it runs (a dashboard rename included), else the daemon's own label
 * (the tab's name, set by whichever surface started the PTY), else the
 * foreground process. Undefined when the daemon knows none of them.
 */
function rowName(s: DockTermSession): string | undefined {
  for (const name of [s.sessionTitle, s.label, s.foreground]) {
    if (name !== undefined && name !== '') return name;
  }
  return undefined;
}

/** The row's visible name; a generic "shell" when nothing names it. */
function rowLabel(s: DockTermSession): string | JSX.Element {
  return rowName(s) ?? <Trans>shell</Trans>;
}

/**
 * The shared list: `role="list"` with one row per session, an "Attach" button
 * when `onAttach` is given and `canAttach` (default: every row) allows it,
 * and a "Close" button always. `showProject` prefixes each row with the
 * project it belongs to — the too-many overlay lists every project's
 * sessions, since the daemon's cap counts them all.
 *
 * Every row says what state its PTY is in: open in one of this dock's tabs
 * (`openIds`), in use (attached elsewhere — another browser tab or window),
 * or detached with its reaper countdown. Closing a row someone is using is
 * two-step — the first click turns the button into "Close? Yes" — because
 * the DELETE ends that PTY under whoever is typing in it; a detached row
 * closes in one click.
 */
export function TermSessionList({
  sessions,
  projectPath,
  onAttach,
  canAttach,
  onClose,
  openIds,
  showProject = false,
  now = Date.now(),
}: {
  sessions: readonly DockTermSession[];
  projectPath: string;
  onAttach?: (s: DockTermSession) => void;
  canAttach?: (s: DockTermSession) => boolean;
  onClose: (s: DockTermSession) => void;
  /** PTY ids open in this dock's own tabs. */
  openIds?: ReadonlySet<string>;
  showProject?: boolean;
  now?: number;
}): JSX.Element {
  const { t } = useLingui();
  // The row whose Close is armed, waiting for the confirming second click.
  const [confirming, setConfirming] = useState<string | null>(null);
  if (sessions.length === 0) {
    return <p className="px-2 py-1.5 text-ink-faint">{t`No background terminals.`}</p>;
  }
  return (
    <ul role="list" className="flex flex-col gap-1">
      {sessions.map((s) => {
        const openHere = openIds?.has(s.id) ?? false;
        const inUse = openHere || s.attached;
        const armed = confirming === s.id;
        const close = (): void => {
          if (inUse && !armed) {
            setConfirming(s.id);
            return;
          }
          setConfirming(null);
          onClose(s);
        };
        return (
          <li key={s.id} className="flex items-center gap-2 rounded px-2 py-1 hover:bg-surface2">
            <span className="min-w-0 flex-1 break-words">
              {showProject && s.project !== undefined && s.project !== '' && (
                <span data-testid="term-session-project" className="text-ink-dim">
                  {s.project}
                  {' · '}
                </span>
              )}
              <span className="text-ink">{rowLabel(s)}</span>
              <span className="text-ink-faint" title={s.cwd}>
                {' · '}
                {shortCwd(s.cwd, s.projectPath !== undefined && s.projectPath !== '' ? s.projectPath : projectPath)}
              </span>
              {s.foreground !== undefined && s.foreground !== '' && s.foreground !== rowName(s) && (
                <span className="text-ink-faint"> · {s.foreground}</span>
              )}
              {openHere ? (
                <span data-testid="term-session-state" className="text-ink-dim">
                  {' · '}
                  <Trans>open in this dock</Trans>
                </span>
              ) : s.attached ? (
                <span data-testid="term-session-state" className="text-ink-dim">
                  {' · '}
                  <Trans>in use</Trans>
                </span>
              ) : (
                s.detachedAt !== undefined &&
                s.detachedAt !== '' && (
                  <span data-testid="term-session-state" className="text-ink-faint">
                    {' · '}
                    <DetachedMeta detachedAt={s.detachedAt} closesAt={s.closesAt} now={now} />
                  </span>
                )
              )}
              {s.lastActiveAt !== undefined && s.lastActiveAt !== '' && (
                <span data-testid="term-session-activity" className="text-ink-faint">
                  {' · '}
                  <ActiveMeta lastActiveAt={s.lastActiveAt} now={now} />
                </span>
              )}
            </span>
            {onAttach !== undefined && (canAttach === undefined || canAttach(s)) && (
              <button
                type="button"
                aria-label={t`attach to ${rowLabelText(s)}`}
                onClick={() => onAttach(s)}
                className="shrink-0 rounded border border-line px-1.5 py-0.5 text-ink-dim transition-colors hover:border-line-strong hover:text-ink"
              >
                <Trans>Attach</Trans>
              </button>
            )}
            <button
              type="button"
              aria-label={armed ? t`confirm close ${rowLabelText(s)}` : t`close ${rowLabelText(s)}`}
              onClick={close}
              onBlur={() => {
                if (armed) setConfirming(null);
              }}
              className={
                armed
                  ? 'shrink-0 rounded border border-brand px-1.5 py-0.5 text-brand transition-colors'
                  : 'shrink-0 rounded border border-line px-1.5 py-0.5 text-ink-dim transition-colors hover:border-brand hover:text-brand'
              }
            >
              {armed ? <Trans>Close? Yes</Trans> : <Trans>Close</Trans>}
            </button>
          </li>
        );
      })}
    </ul>
  );
}

/** Plain-text row label for an aria-label (which can't hold the `<Trans>` JSX above). */
function rowLabelText(s: DockTermSession): string {
  return rowName(s) ?? 'shell';
}
