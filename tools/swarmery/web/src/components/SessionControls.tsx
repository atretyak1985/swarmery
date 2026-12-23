// Stop turn: remote control of a live session through its swarmery link mod
// (mods-swarmery-link phase 4, SC-6; docs/mods-link-protocol.md "Commands").
// Queues a `stop`: the mod runs $.turn.abort(). The session stays open. Danger
// action, so it takes a confirm step. A prompt goes through the session's own
// composer (pages/detail/CommandInput.tsx), never through a second box here.
//
// Not to be confused with StopButton (POST /api/sessions/{id}/stop), which
// ends a daemon-spawned PROCESS: both can sit on one card, so this one always
// says "turn".
//
// Enabled only while session.link.controllable — the server's "a mod polls the
// command queue for this session" — and says why when it is not. The command's
// progress (queued → delivered → done / failed / expired) comes from the
// link_command WS frame; the socket is subscribed only while a stop is in
// flight, so a card that never sends one costs nothing.
//
// useLiveUpdates' onReconnect fires on a real socket reopen AND on the bus's
// periodic convergence tick (lib/ws.ts RECONCILE_MS), so it means "frames may
// have been lost", not "the command is dead". A stop is given up as "unknown"
// (which releases the button) only once it has outlived the longest time the
// server can keep it unsettled (STOP_MAX_UNSETTLED_MS); a younger one stays
// tracked and its frames still land.

import { useLingui } from '@lingui/react/macro';
import { useCallback, useId, useRef, useState, type KeyboardEvent, type MouseEvent } from 'react';
import { stopLinkTurn } from '../api';
import type {
  LinkCommandNote,
  LinkCommandState,
  Session,
  WSMessage,
} from '../api/types';
import { useLiveUpdates } from '../lib/ws';

/** Terminal command states: nothing will move after these. */
const TERMINAL: ReadonlySet<LinkCommandState> = new Set(['done', 'failed', 'expired']);

/** Nothing more will happen to a command in this state (as far as the UI
 * will ever learn: 'unknown' means frames may have been lost). */
function settled(state: Tracked['state']): boolean {
  return state === 'rejected' || state === 'unknown' || (state !== 'sending' && TERMINAL.has(state));
}

const unsettled = (tr: Tracked | undefined): boolean => tr !== undefined && !settled(tr.state);

/** Longest a stop can stay unsettled on the server, counted from its 202.
 * internal/link/commands.go: an undelivered stop expires at StopTTL (30 s); a
 * delivered, unacked one is re-delivered after RedeliverAfter (30 s) only while
 * younger than StopTTL, otherwise the next Sweep (SweepEvery 5 s) expires it —
 * so a stop is final by ~65 s. 90 s leaves margin for clock skew and a slow
 * frame. */
export const STOP_MAX_UNSETTLED_MS = 90_000;

/** The stop this control last sent, as far as the UI knows. */
interface Tracked {
  /** null while the POST is in flight. */
  commandId: number | null;
  /** When the POST answered (Date.now() ms); null until then. */
  answeredAt: number | null;
  /** 'sending' until the POST answers; then the latest WS state; 'unknown'
   * once frames may have been lost and the command outlived STOP_MAX_UNSETTLED_MS. */
  state: LinkCommandState | 'sending' | 'rejected' | 'unknown';
  /** The mod's ack message, or the HTTP error for 'rejected'. */
  message?: string | undefined;
}

/** Subscribes to the WS bus while mounted and forwards this session's
 * link_command frames. Mounted only while a command is in flight. */
function CommandWatcher({
  sessionId,
  onNote,
  onReconnect,
}: {
  sessionId: number;
  onNote: (n: LinkCommandNote) => void;
  onReconnect: () => void;
}): null {
  const onMessage = useCallback(
    (msg: WSMessage): void => {
      if (msg.type === 'link_command' && msg.payload.sessionId === sessionId && msg.payload.kind === 'stop') {
        onNote(msg.payload);
      }
    },
    [sessionId, onNote],
  );
  useLiveUpdates(onMessage, onReconnect);
  return null;
}

const halt = (e: MouseEvent | KeyboardEvent): void => {
  e.stopPropagation();
};

const BTN =
  'rounded border px-2 py-0.5 font-mono text-[10.5px] font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50';

export function SessionControls({
  session,
  compact = false,
  className = '',
  stopClassName,
}: {
  session: Session;
  /** The resting Stop turn look, for a host with its own buttons. */
  stopClassName?: string;
  /** Card layout: no inline reason line (the tip and the screen-reader
   * description still carry it). */
  compact?: boolean;
  className?: string;
}): JSX.Element {
  const { t } = useLingui();
  const reasonId = useId();
  const [confirmingStop, setConfirmingStop] = useState(false);
  const [tracked, setTracked] = useState<Tracked>();
  // Frames that arrive before the POST answers (a waiting mod picks a command
  // up at once, so "delivered" can beat the 202): kept by command id.
  const early = useRef(new Map<number, LinkCommandNote>());

  const link = session.link ?? null;
  const controllable = link?.controllable === true;
  const reason =
    link === null
      ? t`No swarmery link mod reports on this session, so it cannot be steered from the dashboard.`
      : t`The session's link mod is not polling for commands. Enable the swarmery-link "control" option and keep the session open.`;
  // In flight from the click until a terminal state (or an HTTP refusal, or
  // 'unknown'): the button waits and the WS watcher listens meanwhile.
  const stopBusy = unsettled(tracked);

  const onNote = useCallback((n: LinkCommandNote): void => {
    early.current.set(n.commandId, n);
    setTracked((cur) =>
      cur !== undefined && cur.commandId === n.commandId ? { ...cur, state: n.state, message: n.message } : cur,
    );
  }, []);

  // Frames may have been lost (a socket reopen or the periodic convergence
  // tick). A command the server can no longer be holding unsettled will never
  // get a frame now, so say so instead of waiting forever; a younger one keeps
  // waiting for its own frames. A POST still in the air ('sending') settles
  // from its own answer.
  const onFramesMaybeLost = useCallback((): void => {
    const now = Date.now();
    setTracked((cur) =>
      cur !== undefined &&
      cur.answeredAt !== null &&
      !settled(cur.state) &&
      now - cur.answeredAt >= STOP_MAX_UNSETTLED_MS
        ? { ...cur, state: 'unknown', message: undefined }
        : cur,
    );
  }, []);

  const doStop = async (): Promise<void> => {
    setConfirmingStop(false);
    setTracked({ commandId: null, answeredAt: null, state: 'sending' });
    try {
      const { commandId } = await stopLinkTurn(session.id);
      const seen = early.current.get(commandId);
      early.current.delete(commandId);
      setTracked({ commandId, answeredAt: Date.now(), state: seen?.state ?? 'queued', message: seen?.message });
    } catch (err) {
      setTracked({
        commandId: null,
        answeredAt: Date.now(),
        state: 'rejected',
        message: err instanceof Error ? err.message : String(err),
      });
    }
  };

  const stateLabel = (tr: Tracked): string => {
    const msg = tr.message ?? '';
    switch (tr.state) {
      case 'sending':
        return t`sending…`;
      case 'rejected':
        return t`not sent: ${msg}`;
      case 'queued':
        return t`queued, waiting for the mod to pick it up`;
      case 'delivered':
        return t`delivered to the session`;
      case 'done':
        return t`done`;
      case 'failed':
        return msg === '' ? t`failed` : t`failed: ${msg}`;
      case 'expired':
        return t`expired — the mod did not pick it up in time`;
      case 'unknown':
        return t`no update received — state unknown`;
    }
  };
  const stateTone = (tr: Tracked): string =>
    tr.state === 'done'
      ? 'text-green'
      : tr.state === 'failed' || tr.state === 'rejected'
        ? 'text-red'
        : tr.state === 'expired'
          ? 'text-amber'
          : 'text-ink-dim';

  const disabled = !controllable;
  const describedBy = disabled ? reasonId : undefined;

  return (
    <span
      className={`flex min-w-0 flex-col gap-1 ${className}`}
      onClick={halt}
      onKeyDown={halt}
      data-testid="session-controls"
    >
      {stopBusy && <CommandWatcher sessionId={session.id} onNote={onNote} onReconnect={onFramesMaybeLost} />}
      <span className="flex flex-wrap items-center gap-1.5" data-tip={disabled ? reason : undefined}>
        {confirmingStop ? (
          <>
            <span className="font-mono text-[10.5px] text-ink-dim">{t`Abort the running turn?`}</span>
            <button
              type="button"
              onClick={() => void doStop()}
              className={`${BTN} border-red/50 bg-red/10 text-red hover:bg-red/20`}
            >
              {t`Confirm stop`}
            </button>
            <button
              type="button"
              onClick={() => setConfirmingStop(false)}
              className="font-mono text-[10.5px] text-ink-dim hover:text-ink"
            >
              {t`Cancel`}
            </button>
          </>
        ) : (
          <button
            type="button"
            disabled={disabled || stopBusy}
            aria-describedby={describedBy}
            onClick={() => setConfirmingStop(true)}
            data-tip={disabled ? undefined : t`Abort the session's running turn through its link mod. The session stays open — unlike Stop, which ends a daemon-run process.`}
            className={stopClassName ?? `${BTN} border-red/40 text-red hover:bg-red/10`}
          >
            {t`Stop turn`}
          </button>
        )}
        <span id={reasonId} className={disabled && !compact ? 'font-mono text-[10.5px] text-ink-faint' : 'sr-only'}>
          {disabled ? reason : ''}
        </span>
      </span>

      {tracked !== undefined && (
        <span role="status" className={`font-mono text-[10.5px] ${stateTone(tracked)}`} data-testid="command-state">
          {t`Stop turn`} · {stateLabel(tracked)}
        </span>
      )}
    </span>
  );
}
