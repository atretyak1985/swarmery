// The open session, the detail column of the Sessions place (handoff §5). One band
// on the page colour, its line under the tabs: eyebrow, title, the state in one
// sentence, the numbers strip, the gate card (only while it needs you), the tabs
// Chat · Steps · Diff with the actions for this state on the same line. Under the
// band, the tab beside the context rail (SessionRail).
//
// The sentence is the only place the state is said (headerSentence.ts, artboards
// 2b–2d), a cold prompt cache included. Everything else has a fixed place: model,
// duration, branch, account, the task and the labels on the facts line; tokens,
// cost, context, the plan's limit, errors, recovered and cold restarts in the
// numbers strip, in that order, a zero column left out; this state's main action
// and a secondary or two on the action bar (Stop turn and send prompt while it
// works, the outcome and extract tasks once finished, allow / deny on the gate
// card); extract tasks, continue from handoff, stop process and rename in `⋯`. The
// handoff brief is the rail's; the Swarm tab and the usage blocks are folds under
// the Steps ledger, which go deeper than the rail.
//
// The header stays put and everything under it scrolls, panelRef being the one
// scroller; the composer sticks to its foot on the Chat tab. From `desk` up the rail is
// an island beside the session's own island with its own scroll, below that it is in the flow. A live session opens at the end of
// the conversation, a finished one at the top. Chat is the tab with no parameter;
// ?tab=steps|diff deep-link the others, and the old ?tab=timeline|diffs|swarm keep
// working. Live: session_updated merges header state; event_appended is attributed
// via its sessionId and appended (or, for refined durations, replaced in place).

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type MutableRefObject,
  type ReactNode,
} from 'react';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import type {
  NeedsYouItem,
  PendingSession,
  PermissionRequest,
  SessionDetail,
  SessionOutcome,
  WSMessage,
} from '../../api/types';
import {
  MOCK,
  extractSessionTasks,
  fetchSession,
  isPendingSession,
  patchSessionOutcome,
  renameSession,
  sendSessionMessage,
} from '../../api';
import { fmtCost, fmtTime, fmtTokens, projectLabel } from '../../lib/format';
import { usePanels } from '../../lib/panels';
import { useProjectColor } from '../../lib/projectColors';
import { safeHref } from '../../lib/safeHref';
import { accountLabel } from '../../lib/sessionAccount';
import { modelShortName, sessionModelFallback } from '../../lib/sessionModelChip';
import { topRateLimit } from '../../lib/sessionLink';
import { compactSpan, FLAG_CONTEXT_TOKENS, FLAG_LIMIT_PCT, rowState, type RowState } from '../../lib/sessionsView';
import { useNowMs } from '../../lib/sessionState';
import { ConflictBadge } from '../../lib/swarm';
import { useLiveUpdates } from '../../lib/ws';
import { ExplainPair } from '../../components/Explain';
import { KillButton, killSlotKind } from '../../components/KillButton';
import { OUTCOME_GLYPH, OutcomePicker } from '../../components/OutcomePicker';
import { DetailHeader } from '../../components/place/DetailHeader';
import { NumbersStrip, type NumberItem } from '../../components/place/NumbersStrip';
import { OverflowMenu, type OverflowMenuItem } from '../../components/OverflowMenu';
import { SessionLabelChips } from '../../components/SessionLabelChips';
import { SessionControls } from '../../components/SessionControls';
import { StopButton } from '../../components/StopButton';
import { TaskChip } from '../../components/TaskChip';
import { ErrorBox, Loading } from '../../components/ui';
import { Timeline } from './Timeline';
import { Diffs } from './Diffs';
import { useContinueFromHandoff } from '../sessions/CacheColdBadge';
import { ModelSwitchBadge } from '../sessions/ModelSwitchBadge';
import { ProcTreeChip } from '../../components/ProcTreeChip';
import { SwarmPanel } from '../sessions/SwarmPanel';
import { scrollToDiffGroup } from './diffJump';
import { Chat, type PendingSend } from './Chat';
import { CommandInput } from './CommandInput';
import { useMediaQuery } from '../../lib/useMediaQuery';
import { redirectChannel } from './redirectChannel';
import { SummaryChips } from './SummaryChips';
import { DetailRail } from './DetailRail';
import { PendingRunNotice } from './PendingRunNotice';
import { gateTier, SessionGate, usePendingRequest } from './SessionGate';
import { headerSentence } from './headerSentence';
import { SessionRail } from './SessionRail';
import { Chevron } from '../../components/Chevron';

/** What the open session offers the list's keys. On Sessions `e` calls only
 * `focusPrimary` (plan D-4): it moves focus onto the main action and never runs
 * it, so one stray key cannot allow a tool call. */
export interface PaneActions {
  primary?: () => void;
  secondary?: () => void;
  focusPrimary?: () => void;
}

type Tab = 'steps' | 'chat' | 'diff';

/** ?tab= deep links, the v3 names included; absent is Chat (D-8). */
export function parseTab(value: string | null): Tab {
  if (value === 'diff' || value === 'diffs') return 'diff';
  if (value === 'steps' || value === 'timeline' || value === 'swarm') return 'steps';
  return 'chat';
}

/** Is the reader at the conversation's end? `distance` is how far its foot lies below
 * the panel's bottom edge. A band, not "at or past": the rail runs on past the foot,
 * and someone reading it is not following the chat. A panel still at the top counts
 * however far up the foot is: a short conversation has nowhere else to be. */
export function parkedAtFoot(distance: number, scrollTop: number): boolean {
  return distance < 48 && (distance > -48 || scrollTop === 0);
}

const TERM_FOCUS_SCHEMES: readonly string[] = ['warp:'];

/** Context occupancy (tokens), matching advisor R9's danger line (the list's row
 * flag, FLAG_CONTEXT_TOKENS): a fat context is the fat-session cost driver. */
const CONTEXT_WARN = 150_000;
/** The link mod's context percentage at which the column turns red. */
const CONTEXT_PCT_ALARM = 55;

const TITLE_CLASS = 'text-[22px] leading-[1.25] font-semibold tracking-[-0.015em]';

const BUTTON =
  'rounded-[7px] border border-line-strong bg-transparent px-3 py-1.5 font-mono text-[11.5px] leading-[normal] whitespace-nowrap text-ink-2 transition-colors hover:border-ink-dim';
const BUTTON_RED =
  'rounded-[7px] border border-red bg-transparent px-3 py-1.5 font-mono text-[11.5px] leading-[normal] font-medium whitespace-nowrap text-red transition-colors hover:bg-red-bg';
const BUTTON_ACCENT =
  'rounded-[7px] border border-brand bg-transparent px-3 py-1.5 font-mono text-[11.5px] leading-[normal] font-medium whitespace-nowrap text-brand transition-colors hover:bg-brand-bg';

const STATE_TONE: Record<RowState, { text: string; dot: string }> = {
  needs: { text: 'text-brand', dot: 'animate-blink-dot bg-amber' },
  working: { text: 'text-green', dot: 'animate-blink-dot bg-green' },
  done: { text: 'text-ink-3', dot: 'bg-ink-3' },
  failed: { text: 'text-red', dot: 'bg-red' },
  stopped: { text: 'text-ink-faint', dot: 'bg-ink-faint' },
  pending: { text: 'text-brand', dot: 'bg-amber' },
};

/** Inline-editable session title. Click it (or `⋯ → rename`) to rename; Enter/blur
 * saves, Escape cancels. A blank value reverts to the ingested title. */
function TitleEditor({
  title,
  onRename,
  editing,
  setEditing,
}: {
  title: string | null;
  onRename: (raw: string) => void;
  editing: boolean;
  setEditing: (on: boolean) => void;
}): JSX.Element {
  const { t } = useLingui();
  // null: nothing typed yet, the field shows the title as it stands.
  const [draft, setDraft] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const value = draft ?? title ?? '';

  const begin = (): void => setEditing(true);
  useEffect(() => {
    if (editing) inputRef.current?.select();
    else setDraft(null);
  }, [editing]);

  const commit = (): void => {
    setEditing(false);
    if (value.trim() !== (title ?? '')) onRename(value);
  };

  if (editing) {
    return (
      <input
        ref={inputRef}
        value={value}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            commit();
          }
          if (e.key === 'Escape') {
            e.preventDefault();
            setEditing(false);
          }
        }}
        placeholder={t`session title…`}
        aria-label={t`session title`}
        maxLength={120}
        className={`mt-2 w-full rounded-[8px] border border-line-strong bg-field px-2 py-1 text-ink outline-none focus:border-ink-dim ${TITLE_CLASS}`}
      />
    );
  }
  return (
    <div className="group mt-2 flex items-start gap-2">
      <h2
        role="button"
        tabIndex={0}
        onClick={begin}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            begin();
          }
        }}
        data-tip={t`click to rename`}
        className={`m-0 cursor-text ${TITLE_CLASS} ${title === null ? 'text-ink-faint italic' : 'text-ink'}`}
      >
        {title ?? t`(untitled session)`}
      </h2>
      <button
        type="button"
        onClick={begin}
        aria-label={t`rename session`}
        data-tip={t`rename session`}
        className="mt-1 shrink-0 rounded-md border border-line px-1.5 py-0.5 font-mono text-[12px] leading-none text-ink-dim opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100"
      >
        ✎
      </button>
    </div>
  );
}

/** A button that opens a panel of its own; closes on Escape and outside clicks. */
function Menu({
  label,
  ariaLabel,
  children,
}: {
  label: string;
  ariaLabel: string;
  children: ReactNode;
}): JSX.Element {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return undefined;
    const onDown = (e: MouseEvent): void => {
      if (e.target instanceof Node && root.current?.contains(e.target) !== true) setOpen(false);
    };
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);
  return (
    <span ref={root} className="relative inline-flex">
      <button type="button" aria-expanded={open} aria-label={ariaLabel} onClick={() => setOpen((v) => !v)} className={BUTTON}>
        {label}
      </button>
      {open && (
        <div
          role="group"
          aria-label={ariaLabel}
          className="absolute top-[calc(100%+6px)] right-0 z-30 flex w-[320px] flex-col gap-2.5 rounded-[9px] border border-line-strong bg-surface p-3 shadow-[0_12px_30px_rgba(0,0,0,0.35)]"
        >
          {children}
        </div>
      )}
    </span>
  );
}

/** The state in one sentence: a dot, the bold lead in the state's colour, the rest
 * grey. Ticks each second only while a request's countdown is in it. */
function StateLine({
  detail,
  state,
  gate,
  request,
  now,
}: {
  detail: SessionDetail;
  state: RowState;
  gate: NeedsYouItem | undefined;
  request: PermissionRequest | null;
  now: string | null;
}): JSX.Element {
  const nowMs = useNowMs(request !== null ? 1000 : 15_000);
  const lastEvent = detail.events[detail.events.length - 1];
  const sentence = headerSentence({ detail, state, nowMs, lastEventAt: lastEvent?.ts ?? null, now, gate, request });
  const tone = STATE_TONE[state];
  return (
    <div data-testid="state-sentence" className="mt-2 flex items-start gap-2 text-[13.5px] leading-[1.5] text-ink-2">
      <span aria-hidden="true" className={`mt-[5px] inline-block h-[9px] w-[9px] shrink-0 rounded-full ${tone.dot}`} />
      <span>
        <b className={`font-semibold ${tone.text}`}>{sentence.lead}</b> {sentence.rest}
      </span>
    </div>
  );
}

/** A section under the ledger, closed until asked for: it fetches when opened. */
function Fold({
  label,
  open,
  onToggle,
  children,
}: {
  label: string;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}): JSX.Element {
  return (
    <div className="border-b border-line">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        className="flex w-full items-center justify-between py-2 font-mono text-[10px] tracking-[0.12em] text-ink-faint uppercase transition-colors hover:text-ink"
      >
        <span>{label}</span>
        <span aria-hidden="true"><Chevron open={open} /></span>
      </button>
      {open && <div className="pb-3">{children}</div>}
    </div>
  );
}

function TabButton({
  active,
  onClick,
  count,
  children,
}: {
  active: boolean;
  onClick: () => void;
  count: number;
  children: string;
}): JSX.Element {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      className={`-mb-px inline-flex items-center gap-1.5 border-b-2 px-3 py-2 text-[12.5px] leading-[normal] font-medium transition-colors focus-visible:rounded-t-sm focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand ${
        active ? 'border-brand text-ink' : 'border-transparent text-ink-3 hover:text-ink'
      }`}
    >
      {children}
      {count > 0 && <span className="font-mono text-[10px] text-ink-faint">{count}</span>}
    </button>
  );
}

function BackLink({ to }: { to: string }): JSX.Element {
  return (
    <Link to={to} className="mb-2 block pt-0.5 font-mono text-[11px] text-ink-faint hover:text-ink desk:hidden">
      <Trans>← sessions</Trans>
    </Link>
  );
}

/** A pending bubble is abandoned to `failed` if no matching turn arrives within
 * this window (also the spec's reconcile horizon). */
const PENDING_STALE_MS = 120_000;
const staleWindow = (p: PendingSend): number => p.staleMs ?? PENDING_STALE_MS;
/** Re-poll cadence while a spawned run has not written its transcript yet. */
const PENDING_RUN_POLL_MS = 2_000;

/** Demo-only (VITE_MOCK=1) seed so the offline Chat tab shows the two optimistic
 * states — one still sending, one failed with a retry affordance. `sentAt: now`
 * keeps the pending one from immediately going stale; the failed one is seeded
 * directly. Never used when MOCK is false (real sessions start with []). */
function mockPending(): PendingSend[] {
  const now = Date.now();
  return [
    // i18n-ignore — demo fixture (VITE_MOCK): a sample operator message, not UI copy
    { key: 'mock-pending', text: 'Also add a --dry-run flag to the backfill command.', state: 'pending', sentAt: now },
    // i18n-ignore — demo fixture (VITE_MOCK): a sample operator message, not UI copy
    { key: 'mock-failed', text: 'Re-run the migration against the staging snapshot.', state: 'failed', sentAt: now },
  ];
}

/** The `⋯` of the action bar: the rare actions. One that cannot run now says why. */
function SessionMenu({
  detail,
  state,
  extracting,
  onExtract,
  onStopProcess,
  stopReason,
  onRename,
}: {
  detail: SessionDetail;
  state: RowState;
  extracting: boolean;
  onExtract: () => void;
  onStopProcess: () => void;
  /** Why there is no process to stop; null when there is one. */
  stopReason: string | null;
  onRename: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const handoff = useContinueFromHandoff(detail);
  const items: OverflowMenuItem[] = [];
  // Finished, extract tasks stands on the bar itself.
  if (state !== 'done') {
    items.push({
      id: 'extract',
      label: extracting ? t`extracting…` : t`extract tasks`,
      onSelect: onExtract,
      disabledReason: extracting ? t`already running` : null,
    });
  }
  if (detail.cacheCold != null) {
    items.push({
      id: 'handoff',
      label: handoff.label,
      onSelect: handoff.run,
      disabledReason: handoff.busy ? t`being written` : null,
    });
  }
  items.push(
    { id: 'stop', label: t`stop process…`, tone: 'red', onSelect: onStopProcess, disabledReason: stopReason },
    { id: 'rename', label: t`rename`, onSelect: onRename },
  );
  return (
    <span className="inline-flex items-center gap-1.5">
      <OverflowMenu label={t`more for this session`} items={items} />
      {handoff.error !== null && (
        <span role="alert" className="font-mono text-[10.5px] text-red">
          {handoff.error}
        </span>
      )}
    </span>
  );
}

export function SessionPane({
  id,
  listHref,
  gate,
  onGateChanged,
  actions,
  now,
}: {
  /** Row id or session uuid: GET /api/sessions/{id} takes either. */
  id: string;
  /** Where the narrow back link returns to. */
  listHref: string;
  /** The queue's blocker for this session. */
  gate: NeedsYouItem | undefined;
  onGateChanged: () => void;
  actions: MutableRefObject<PaneActions>;
  /** The live last action of this session, from the list's WS feed. */
  now: string | null;
}): JSX.Element {
  const { t } = useLingui();
  const nowMs = useNowMs(15_000);
  const { hash } = useLocation();
  const { rail: railCollapsed } = usePanels();
  const colorFor = useProjectColor();
  const [detail, setDetail] = useState<SessionDetail | null>(null);
  // The 202 answer: a run the daemon spawned whose transcript is not ingested
  // yet. Rendered as "starting…" (and re-polled) instead of a 404 error.
  const [pendingRun, setPendingRun] = useState<PendingSession | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Optimistic echo of messages sent via the composer — shown immediately as
  // pending user bubbles until the real turn is ingested (dropped on match) or
  // the send fails (flipped to a retry affordance).
  const [pending, setPending] = useState<PendingSend[]>([]);
  const [searchParams, setSearchParams] = useSearchParams();
  const tab = parseTab(searchParams.get('tab'));
  const setTab = useCallback(
    (next: Tab): void => {
      setSearchParams(next === 'chat' ? {} : { tab: next }, { replace: true });
    },
    [setSearchParams],
  );
  // `⋯ → rename` and `⋯ → stop process…` open the title field and the confirm step.
  const [renaming, setRenaming] = useState(false);
  const [stopAsk, setStopAsk] = useState(false);
  // Bumped on this session's session_updated: the gate's request can settle between frames.
  const [gateRefresh, setGateRefresh] = useState(0);
  // The folds under the ledger.
  const [swarmOpen, setSwarmOpen] = useState(searchParams.get('tab') === 'swarm');
  const [usageOpen, setUsageOpen] = useState(false);

  const load = useCallback((): void => {
    fetchSession(id)
      .then((d) => {
        if (isPendingSession(d)) {
          setPendingRun(d);
          setError(null);
          return;
        }
        setPendingRun(null);
        setDetail(d);
        setError(null);
      })
      .catch((e: unknown) => setError(String(e)));
  }, [id]);

  // While the run is still starting, poll: the session_started frame below is the
  // fast path, this is the safety net (a WS reconnect can drop that one frame).
  // Stops on its own once the run ends without a transcript (`running` false).
  useEffect(() => {
    if (detail !== null || pendingRun === null || !pendingRun.running) return;
    const timer = setTimeout(load, PENDING_RUN_POLL_MS);
    return () => clearTimeout(timer);
  }, [detail, pendingRun, load]);

  // New turns (chat bubbles) are NOT carried on the WS bus — only session_updated
  // (header fields) and event_appended (timeline events) are. So a coalesced
  // refetch on any activity for THIS session pulls fresh turns within ~0.5s
  // instead of waiting for the 60s reconcile net.
  const detailIdRef = useRef<number | null>(null);
  useEffect(() => {
    detailIdRef.current = detail?.id ?? null;
  }, [detail]);
  const reloadTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const scheduleLoad = useCallback((): void => {
    if (reloadTimer.current !== null) clearTimeout(reloadTimer.current);
    reloadTimer.current = setTimeout(() => {
      reloadTimer.current = null;
      load();
    }, 500);
  }, [load]);
  useEffect(
    () => () => {
      if (reloadTimer.current !== null) clearTimeout(reloadTimer.current);
    },
    [],
  );

  useEffect(() => {
    setDetail(null);
    setPendingRun(null);
    // Real sessions always start clean; demo mode seeds two optimistic bubbles
    // (one sending, one failed) so the offline Chat tab shows both states.
    setPending(MOCK ? mockPending() : []);
    load();
  }, [load]);

  // Reconcile: drop any optimistic bubble once its real user turn is ingested —
  // matching role+text within a 2-minute window (Fusion reconcile-on-fetch). An
  // entry still unmatched past that window is flipped to `failed` (its retry
  // affordance re-sends): a resume that returned 202 but then died leaves no
  // turn to match, so the window is the only signal it never landed.
  useEffect(() => {
    if (detail === null) return;
    const userTexts = new Set(
      detail.turns
        .filter((turn) => turn.role === 'user' && turn.text !== null)
        .map((turn) => turn.text!.trim()),
    );
    setPending((prev) => {
      const nowAt = Date.now();
      let changed = false;
      const next: PendingSend[] = [];
      for (const p of prev) {
        const matched = nowAt - p.sentAt < staleWindow(p) && userTexts.has(p.text.trim());
        if (matched) {
          changed = true; // reconciled away
          continue;
        }
        if (p.state === 'pending' && nowAt - p.sentAt >= staleWindow(p)) {
          changed = true;
          next.push({ ...p, state: 'failed' });
          continue;
        }
        next.push(p);
      }
      return changed ? next : prev;
    });
  }, [detail]);

  // Drive the stale→failed transition even without new detail frames (an idle
  // failed resume produces no WS activity), re-evaluating once a pending bubble
  // could cross the window. Cheap: only runs while something is pending.
  useEffect(() => {
    const waiting = pending.filter((p) => p.state === 'pending');
    if (waiting.length === 0) return;
    const startedAt = Date.now();
    const nextDue = Math.min(...waiting.map((p) => p.sentAt + staleWindow(p) - startedAt));
    const timer = setTimeout(() => {
      const nowAt = Date.now();
      setPending((prev) =>
        prev.map((p) =>
          p.state === 'pending' && nowAt - p.sentAt >= staleWindow(p)
            ? { ...p, state: 'failed' }
            : p,
        ),
      );
    }, Math.max(0, nextDue) + 500);
    return () => clearTimeout(timer);
  }, [pending]);

  // A working session opens on "now", the newest chat at the conversation's foot.
  // Every other one opens at the top, so its header says how it ended, or holds the
  // gate that waits on the operator (D-11). Both on switching to Chat and on first
  // data load there. A link to the brief is the rail's to land (#handoff), and a file
  // link in the usage fold scrolls to that file's row on the Diff tab instead.
  // From `desk` up the rail is an island of its own beside the session's island
  // (Sessions hands PlaceLayout `bareDetail`), never a block inside its scroll.
  const railColumn = useMediaQuery('(min-width: 900px)');
  const panelRef = useRef<HTMLDivElement | null>(null);
  const conversationRef = useRef<HTMLDivElement | null>(null);
  // Where the panel stops with the conversation's foot on its own. Not scrollHeight:
  // the rail can run longer in the flow or wrap under it, and that end is not "now". Negative when it all fits, so a short chat leaves the header in view.
  const chatEndTop = useCallback((panel: HTMLDivElement): number => {
    const foot = conversationRef.current?.getBoundingClientRect().bottom ?? 0;
    return panel.scrollTop + foot - panel.getBoundingClientRect().bottom;
  }, []);
  const parked = useCallback(
    (panel: HTMLDivElement): boolean => parkedAtFoot(chatEndTop(panel) - panel.scrollTop, panel.scrollTop),
    [chatEndTop],
  );
  const diffTargetRef = useRef<string | null>(null);
  const [openDiff, setOpenDiff] = useState<string | null>(null);
  const [atBottom, setAtBottom] = useState(true);
  const loaded = detail !== null;
  const opensAtFoot = detail !== null && rowState(detail, nowMs, gate) === 'working';
  const toBrief = hash === '#handoff' && detail?.handoff != null;
  // Where the open jump left the panel, while nothing has moved it since.
  const jumpedTo = useRef<number | null>(null);
  useEffect(() => {
    const panel = panelRef.current;
    if (panel === null || !loaded) return;
    const target = diffTargetRef.current;
    if (tab === 'diff' && target !== null) {
      diffTargetRef.current = null;
      if (scrollToDiffGroup(panel, target)) return;
    }
    if (tab !== 'chat') return;
    if (!toBrief) panel.scrollTop = opensAtFoot ? chatEndTop(panel) : 0;
    jumpedTo.current = opensAtFoot && !toBrief ? panel.scrollTop : null;
    setAtBottom(parked(panel));
    // `opensAtFoot` intentionally omitted: a session that ends while it is open
    // must not throw the reader to the top.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, loaded]);

  // The queue can answer after the session: until then an active session reads as
  // working and takes the jump. Its gate is in the header, so go back up to it,
  // unless the reader has moved since.
  useEffect(() => {
    const panel = panelRef.current;
    if (gate === undefined || panel === null || jumpedTo.current === null) return;
    if (panel.scrollTop === jumpedTo.current) {
      panel.scrollTop = 0;
      setAtBottom(parked(panel));
    }
    jumpedTo.current = null;
  }, [gate, parked]);

  // Jump-to-latest (Chat tab): auto-FOLLOW new content only while the reader is
  // already parked at the conversation's foot (parkedAtFoot), so scrolling up to read
  // history, or down to the rail, is never yanked back. `atBottom` is the sole state;
  // the "↓ Latest" pill shows its inverse. This is additive to the jump above: it
  // reads scroll position and only scrolls on NEW content, so the two never fight.
  const scrollToLatest = useCallback((): void => {
    const panel = panelRef.current;
    if (panel !== null) panel.scrollTo({ top: chatEndTop(panel), behavior: 'smooth' });
  }, [chatEndTop]);
  const onPanelScroll = useCallback((): void => {
    const panel = panelRef.current;
    if (panel === null) return;
    setAtBottom(parked(panel));
  }, [parked]);
  // Follow on new turns/events/pending — but only when parked at the bottom. The
  // first content of a session is not news: opening it is the jump above's call.
  const turnCount = detail?.turns.length ?? 0;
  const eventCount = detail?.events.length ?? 0;
  const pendingCount = pending.length;
  const contentSeen = useRef<string | null>(null);
  useEffect(() => {
    const content = loaded ? `${String(turnCount)}:${String(eventCount)}:${String(pendingCount)}` : null;
    const grew = contentSeen.current !== null && content !== null && content !== contentSeen.current;
    contentSeen.current = content;
    if (grew) jumpedTo.current = null;
    if (!grew || tab !== 'chat' || !atBottom) return;
    const panel = panelRef.current;
    if (panel !== null) panel.scrollTop = chatEndTop(panel);
    // `atBottom` intentionally omitted from deps: follow fires on CONTENT change,
    // reading the latest atBottom via closure would re-run on every scroll tick.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, loaded, turnCount, eventCount, pendingCount]);

  const showDiffs = (path?: string): void => {
    // Already on the Diff tab: setTab is a no-op and the effect above never
    // re-runs, so jump straight away. Any other tab: park the target for the
    // effect that fires once the Diff panel is rendered.
    setOpenDiff(path ?? null);
    const panel = panelRef.current;
    if (tab === 'diff' && path !== undefined && panel !== null) {
      scrollToDiffGroup(panel, path);
      return;
    }
    diffTargetRef.current = path ?? null;
    setTab('diff');
  };

  // `redirect`, `resume with a reply` and `write my own` all land in the composer,
  // which is mounted only on the Chat tab: the effect finishes what a tab switch
  // starts.
  const composerRef = useRef<HTMLTextAreaElement>(null);
  const wantComposer = useRef(false);
  const openComposer = useCallback((): void => {
    wantComposer.current = true;
    if (tab === 'chat') composerRef.current?.focus();
    else setTab('chat');
  }, [tab, setTab]);
  useEffect(() => {
    if (tab !== 'chat' || !wantComposer.current || composerRef.current === null) return;
    wantComposer.current = false;
    composerRef.current.focus();
  }, [tab, loaded]);
  // With the composer off, `redirect` goes through the link mod's prompt instead.
  const [linkPrompt, setLinkPrompt] = useState(false);
  const openLinkPrompt = useCallback((): void => {
    setLinkPrompt(true);
    setTab('chat');
  }, [setTab]);
  // It opens under the conversation, out of view of the header that asked for it.
  useEffect(() => {
    if (linkPrompt && tab === 'chat') scrollToLatest();
  }, [linkPrompt, tab, scrollToLatest]);

  // `e` with no gate is the composer; SessionGate takes both keys while it is up.
  useEffect(() => {
    if (gate === undefined) actions.current = { primary: openComposer, focusPrimary: openComposer };
  }, [gate, openComposer, actions]);

  const onMessage = useCallback(
    (msg: WSMessage): void => {
      // The session this page is waiting for has just been ingested (the route
      // param is its uuid) — load the real detail. Any other session_started frame
      // carries nothing for an open detail view.
      if (msg.type === 'session_started') {
        if (msg.payload.sessionUuid === id || String(msg.payload.id) === id) load();
        return;
      }
      setDetail((prev) => {
        if (prev === null) return prev;
        if (msg.type === 'session_updated') {
          return msg.payload.id === prev.id ? { ...prev, ...msg.payload } : prev;
        }
        // Phase-2 permission_* messages are handled by the approvals UI (2.4),
        // not this detail view.
        if (msg.type !== 'event_appended') return prev;
        // event_appended: attributed directly via the payload's sessionId
        // (step-10 contract change). A known id is a re-broadcast of a refined
        // row (async subagent duration reconcile) — replace it in place.
        const { sessionId, event } = msg.payload;
        if (sessionId !== prev.id) return prev;
        const idx = prev.events.findIndex((e) => e.id === event.id);
        if (idx >= 0) {
          const events = prev.events.slice();
          events[idx] = event;
          return { ...prev, events };
        }
        return { ...prev, events: [...prev.events, event] };
      });
      // Either message type signals activity on a session — refetch turns for the
      // open one so new chat bubbles (ours and the agent's replies) appear live.
      const forThis =
        (msg.type === 'event_appended' && msg.payload.sessionId === detailIdRef.current) ||
        (msg.type === 'session_updated' && msg.payload.id === detailIdRef.current);
      if (forThis) scheduleLoad();
      if (msg.type === 'session_updated' && msg.payload.id === detailIdRef.current) setGateRefresh((n) => n + 1);
    },
    [scheduleLoad, load, id],
  );
  useLiveUpdates(onMessage, load);

  const onSent = useCallback((text: string, staleMs?: number): void => {
    setPending((p) => [
      ...p,
      { key: crypto.randomUUID(), text, state: 'pending', sentAt: Date.now(), staleMs },
    ]);
  }, []);

  // POST rejected: flip the most recent still-pending bubble with this text to
  // `failed` (match by text — the composer just created exactly one).
  const onSendFailed = useCallback((text: string, reason?: string): void => {
    setPending((p) => {
      const idx = p.map((e) => e.text === text && e.state === 'pending').lastIndexOf(true);
      const target = idx === -1 ? undefined : p[idx];
      if (target === undefined) return p;
      const next = p.slice();
      // Keep the server's reason on the bubble — it is the only place the
      // operator ever sees why the send was refused.
      next[idx] = { ...target, state: 'failed', reason };
      return next;
    });
  }, []);

  // Retry a failed bubble: reuse the SAME entry (reset to pending + fresh
  // window), re-POST, and re-fail it if the retry also rejects. Never appends a
  // second bubble.
  const onRetry = useCallback(
    (key: string): void => {
      let text: string | null = null;
      setPending((p) =>
        p.map((e) => {
          if (e.key !== key) return e;
          text = e.text;
          // Drop the stale reason while the retry is in flight, or the bubble
          // would read as failed-for-that-reason while it is actually sending.
          return { ...e, state: 'pending', sentAt: Date.now(), reason: undefined };
        }),
      );
      if (text === null || detail === null) return;
      sendSessionMessage(detail.id, text).catch((err: unknown) => {
        const reason = err instanceof Error ? err.message : String(err);
        setPending((p) => p.map((e) => (e.key === key ? { ...e, state: 'failed', reason } : e)));
      });
    },
    [detail],
  );

  // "Extract tasks": one paid model pass over this session, turning what it left
  // behind into suggested Triage cards. Manual by design — nothing here is
  // automatic, and the button is the only trigger the feature has.
  //
  // The request is held for the whole headless run (minutes), so `extracting`
  // drives a real pending state rather than an optimistic flash. The result is
  // a sentence, not a row the page can show: the cards land on the BOARD, and
  // they arrive there over the WS bus without this page doing anything.
  const [extracting, setExtracting] = useState(false);
  const [extractNote, setExtractNote] = useState<{ tone: 'ok' | 'err'; text: string } | null>(null);
  const runExtract = (): void => {
    if (detail === null || extracting) return;
    setExtracting(true);
    setExtractNote(null);
    extractSessionTasks(detail.id)
      .then((inserted) => {
        setExtractNote({
          tone: 'ok',
          text:
            inserted === 0
              ? t`No new tasks — this session had nothing left to suggest.`
              : plural(inserted, {
                  one: '# task suggested on the board.',
                  few: '# tasks suggested on the board.',
                  many: '# tasks suggested on the board.',
                  other: '# tasks suggested on the board.',
                }),
        });
      })
      .catch((e: unknown) => {
        setExtractNote({ tone: 'err', text: e instanceof Error ? e.message : String(e) });
      })
      .finally(() => setExtracting(false));
  };

  // Optimistic outcome toggle; revert on API failure.
  const setOutcome = (next: SessionOutcome | null): void => {
    if (detail === null) return;
    const prev = detail.outcome ?? null;
    setDetail({ ...detail, outcome: next });
    patchSessionOutcome(detail.id, next).catch(() => {
      setDetail((d) => (d === null ? d : { ...d, outcome: prev }));
    });
  };

  // Rename: blank clears the override (reverts to the ingested title). The
  // server's session_updated frame reconciles the effective title (incl. a
  // clear back to the ingested name, which the client can't compute); a
  // failure refetches the authoritative row.
  const rename = (raw: string): void => {
    if (detail === null) return;
    const next = raw.trim() === '' ? null : raw.trim();
    if (next !== null) setDetail({ ...detail, title: next });
    renameSession(detail.id, next).catch(() => {
      void load();
    });
  };

  // The permission request behind the gate: its expiry is the sentence's countdown.
  const request = usePendingRequest(
    detail === null || gate === undefined ? null : gate.requestId,
    detail?.projectSlug ?? '',
    gateRefresh,
  );

  const facts = useMemo(() => {
    if (detail === null) return null;
    let tokens = 0;
    let cost: number | null = null;
    for (const turn of detail.turns) {
      tokens += (turn.tokensIn ?? 0) + (turn.tokensOut ?? 0);
      if (turn.costUsd !== null) cost = (cost ?? 0) + turn.costUsd;
    }
    const errors = detail.events.filter(
      (e) =>
        e.type === 'error' ||
        e.status === 'error' ||
        e.status === 'denied' ||
        e.status === 'timeout',
    ).length;
    return { tokens, cost, errors };
  }, [detail]);

  if (error !== null) {
    return (
      <div className="px-4 pt-[22px] desk:px-7">
        <BackLink to={listHref} />
        <ErrorBox message={error} onRetry={load} />
      </div>
    );
  }
  if (detail === null && pendingRun !== null) {
    return (
      <div className="px-4 pt-[22px] desk:px-7">
        <BackLink to={listHref} />
        <PendingRunNotice run={pendingRun} onRetry={load} />
      </div>
    );
  }
  if (detail === null || facts === null) {
    return (
      <div className="px-4 pt-[22px] desk:px-7">
        <BackLink to={listHref} />
        <Loading label={t`session…`} />
      </div>
    );
  }

  const state = rowState(detail, nowMs, gate);
  const plan = detail.planGroup != null;
  const stepCount = detail.events.length;
  const chatCount = detail.turns.filter((turn) => turn.text !== null && turn.text !== '').length;
  const diffCount = new Set(detail.fileChanges.map((c) => c.filePath)).size;
  const model = detail.modelLast ?? detail.model;
  const moved = sessionModelFallback(detail);
  const account = accountLabel(detail);
  const contextPct = detail.link?.contextPct ?? null;
  const live = state === 'working' || state === 'pending';
  const finished = state === 'done' || state === 'failed' || state === 'stopped';
  // Duration while it runs, start → end once it is over.
  const span =
    finished && detail.endedAt !== null
      ? `${fmtTime(detail.startedAt)} → ${fmtTime(detail.endedAt)}`
      : compactSpan(nowMs - new Date(detail.startedAt).getTime());

  // The numbers strip, in a fixed order: tokens · cost · context · plan · errors ·
  // recovered · cold restarts. A zero column is left out; one past its threshold
  // is red, label included.
  const numbers: NumberItem[] = [];
  if (facts.tokens > 0) numbers.push({ label: t`tokens`, value: fmtTokens(facts.tokens) });
  if (facts.cost !== null && facts.cost > 0) numbers.push({ label: t`cost`, value: fmtCost(facts.cost), tone: 'brand' });
  if (contextPct !== null) {
    if (contextPct > 0) {
      numbers.push({
        label: t`context`,
        value: `${String(Math.round(contextPct))} %`,
        barPercent: contextPct,
        alarm: contextPct >= CONTEXT_PCT_ALARM,
      });
    }
  } else if ((detail.contextTokens ?? 0) > 0) {
    // No link mod: the window size is unknown, so tokens, no percentage and no bar.
    // The fat-session thresholds still warn: every turn re-reads this context.
    const ctx = detail.contextTokens ?? 0;
    numbers.push({
      label: t`context`,
      value: fmtTokens(ctx),
      tone: ctx >= CONTEXT_WARN ? 'amber' : 'default',
      alarm: ctx >= FLAG_CONTEXT_TOKENS,
    });
  }
  // The plan's limit is known only from the link mod.
  const limit = detail.link == null ? null : topRateLimit(detail.link.rateLimits);
  if (limit !== null && limit.percentUsed > 0) {
    numbers.push({
      label: t`plan`,
      value: `${String(Math.round(limit.percentUsed))} %`,
      barPercent: limit.percentUsed,
      alarm: limit.percentUsed >= FLAG_LIMIT_PCT,
    });
  }
  if (facts.errors > 0) numbers.push({ label: t`errors`, value: String(facts.errors), alarm: true });
  if (detail.recovered > 0) numbers.push({ label: t`recovered`, value: String(detail.recovered), tone: 'green' });
  if ((detail.coldRestarts ?? 0) > 0) numbers.push({ label: t`cold restarts`, value: String(detail.coldRestarts) });

  const redirect = redirectChannel(detail);
  const killable = killSlotKind(detail);
  // `⋯ → stop process…`: Kill for a PID that is alive, else the graceful Stop while
  // the session still reads as live (it needs no PID).
  const stopKind: 'kill' | 'stop' | null = killable === 'killable' ? 'kill' : live ? 'stop' : null;
  const stopReason =
    stopKind !== null ? null : killable === 'exited' ? t`the process already exited` : t`no process to stop`;
  const controllable = detail.link?.controllable === true;
  // Why Stop turn (and, with no composer either, send prompt) is off: grey, on the right.
  const barReason =
    !live || controllable
      ? null
      : detail.link == null
        ? t`no link mod on this session`
        : t`the link mod is not polling for commands`;
  const focusHref = safeHref(gate?.termFocusUrl ?? null, TERM_FOCUS_SCHEMES);
  const outcome = detail.outcome ?? null;
  const outcomeLabel = outcome === null ? t`outcome ▾` : t`outcome ${OUTCOME_GLYPH[outcome].glyph} ▾`;
  const extractButton = (
    <button
      type="button"
      onClick={runExtract}
      disabled={extracting}
      data-tip={t`run a model pass over this session and suggest board tasks from what it left behind`}
      className={`${BUTTON} disabled:cursor-progress disabled:opacity-60`}
    >
      {extracting ? t`extracting…` : t`extract tasks`}
    </button>
  );
  const outcomePicker = (
    <ExplainPair id="session-outcome">
      <OutcomePicker value={outcome} onChange={setOutcome} />
    </ExplainPair>
  );
  const placeholder =
    state === 'needs'
      ? t`reply · this resumes the session`
      : live
        ? t`queue a message · delivered after this step`
        : t`reply to resume from the saved conversation`;

  const rail = (
    <SessionRail
      detail={detail}
      state={state}
      nowMs={nowMs}
      costUsd={facts.cost}
      onShowSteps={() => setTab('steps')}
      onShowDiff={() => showDiffs()}
      column={railColumn}
    />
  );

  return (
    <div className="flex h-full min-h-0 desk:gap-2">
      <div
        data-testid="session-detail"
        className="flex h-full min-h-0 min-w-0 flex-1 flex-col desk:overflow-hidden desk:rounded-xl desk:border desk:border-line desk:bg-surface"
      >
        <DetailHeader flush>
          <BackLink to={listHref} />

          {/* The facts line: where it runs, on what, for how long, the task, the labels. */}
          <div
            data-testid="session-facts"
            className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[11px] leading-[normal] text-ink-faint"
          >
            <span className="inline-flex items-center gap-[5px]">
              <span
                aria-hidden="true"
                className="h-1.5 w-1.5 rounded-full"
                style={{ backgroundColor: colorFor(detail.projectSlug) }}
              />
              {projectLabel(detail.projectName, detail.projectSlug)}
            </span>
            <span aria-hidden="true">·</span>
            <span>{plan ? t`plan run` : t`session`}</span>
            {model !== null && (
              <>
                <span aria-hidden="true">·</span>
                {/* Both ends of a move: amber and "fell back to" are kept for a move
                    down, the thing that explains a weaker answer. */}
                {moved === null ? (
                  <span>{model}</span>
                ) : (
                  <span className={moved.fellBack ? 'text-amber' : undefined}>
                    {modelShortName(moved.from)} {moved.fellBack ? t`→ fell back to` : t`→ changed to`}{' '}
                    {modelShortName(moved.to)}
                  </span>
                )}
              </>
            )}
            <span aria-hidden="true">·</span>
            <span>{span}</span>
            {detail.gitBranch !== null && (
              <>
                <span aria-hidden="true">·</span>
                <span>{detail.gitBranch}</span>
              </>
            )}
            {/* Only a non-default subscription: on a one-account machine it would
                read "default" on every session. */}
            {account !== null && (
              <>
                <span aria-hidden="true">·</span>
                <span>{account}</span>
              </>
            )}
            {detail.taskExternalId != null && (
              <TaskChip
                externalId={detail.taskExternalId}
                linkSource={detail.taskLinkSource}
                confidence={detail.taskConfidence}
              />
            )}
            <SessionLabelChips uuid={detail.sessionUuid} />
          </div>

          <TitleEditor title={detail.title} onRename={rename} editing={renaming} setEditing={setRenaming} />

          {/* The state is said here and nowhere else in the header. */}
          <StateLine detail={detail} state={state} gate={gate} request={request} now={now} />

          {/* Alarms that act: renders nothing on most sessions. */}
          <div className="mt-2 flex flex-wrap items-center gap-2 empty:hidden">
            <ConflictBadge sessionId={detail.id} />
            <ModelSwitchBadge session={detail} />
            {/* The watchdog's sample of this running session's process tree. */}
            <ProcTreeChip tree={detail.procTree} focusable />
          </div>

          {stopAsk && stopKind !== null && (
            <div data-testid="stop-process" className="mt-2 flex flex-wrap items-center gap-2">
              {/* Stop vs Kill is explained once, here, at the confirm step. */}
              <ExplainPair id="kill-vs-stop">
                {stopKind === 'kill' ? (
                  <KillButton session={detail} confirmAtStart onCancel={() => setStopAsk(false)} />
                ) : (
                  <StopButton session={detail} confirmAtStart onCancel={() => setStopAsk(false)} />
                )}
              </ExplainPair>
            </div>
          )}

          {extractNote !== null && (
            <div
              role="status"
              className={`mt-2 flex items-start gap-2 rounded-[6px] border px-2 py-1 font-mono text-[11px] ${
                extractNote.tone === 'ok' ? 'border-green text-green' : 'border-red text-red'
              }`}
            >
              <span className="min-w-0 flex-1 break-words">{extractNote.text}</span>
              <button
                type="button"
                onClick={() => setExtractNote(null)}
                aria-label={t`dismiss`}
                className="shrink-0 opacity-70 transition-opacity hover:opacity-100"
              >
                ×
              </button>
            </div>
          )}

          {numbers.length > 0 && (
            <div data-testid="session-numbers" className="mt-4">
              <NumbersStrip items={numbers} />
            </div>
          )}

          {gate !== undefined && (
            <SessionGate
              key={`${gate.kind}:${String(gate.requestId)}`}
              item={gate}
              session={detail}
              onChanged={onGateChanged}
              onOpenComposer={redirect === 'link' ? openLinkPrompt : openComposer}
              canCompose={redirect !== null}
              onSent={onSent}
              actions={actions}
              request={request}
            />
          )}

          <div role="tablist" className="mt-[18px] flex flex-wrap items-center gap-0.5">
            <TabButton active={tab === 'chat'} onClick={() => setTab('chat')} count={chatCount}>
              {t`Chat`}
            </TabButton>
            <TabButton active={tab === 'steps'} onClick={() => setTab('steps')} count={stepCount}>
              {t`Steps`}
            </TabButton>
            <TabButton active={tab === 'diff'} onClick={() => setTab('diff')} count={diffCount}>
              {t`Diff`}
            </TabButton>
            <span className="min-w-2 flex-1" />
            {/* The action bar: this state's main action, a secondary or two, then `⋯`.
                Waiting on a permission, allow and deny are the gate card's above. */}
            <div data-testid="session-actions" className="inline-flex flex-wrap items-center gap-1.5 py-1">
              {live && (
                <>
                  <SessionControls
                    session={detail}
                    only="stop"
                    compact
                    stopClassName={`${BUTTON_RED} disabled:cursor-not-allowed disabled:opacity-50`}
                  />
                  <button
                    type="button"
                    disabled={redirect === null}
                    onClick={redirect === 'link' ? openLinkPrompt : openComposer}
                    className={`${BUTTON} disabled:cursor-not-allowed disabled:opacity-50`}
                  >
                    {t`send prompt`}
                  </button>
                </>
              )}
              {state === 'needs' && focusHref !== null && (
                <a href={focusHref} className={BUTTON}>
                  {t`open in terminal ↗`}
                </a>
              )}
              {(state === 'failed' || state === 'stopped') && (
                <button type="button" onClick={openComposer} className={BUTTON_ACCENT}>
                  {t`resume with a reply`}
                </button>
              )}
              {finished && (
                <Menu label={outcomeLabel} ariaLabel={t`session outcome`}>
                  {outcomePicker}
                </Menu>
              )}
              {state === 'done' && extractButton}
              <SessionMenu
                detail={detail}
                state={state}
                extracting={extracting}
                onExtract={runExtract}
                onStopProcess={() => setStopAsk(true)}
                stopReason={stopReason}
                onRename={() => setRenaming(true)}
              />
              {barReason !== null && <span className="font-mono text-[10.5px] text-ink-faint">{barReason}</span>}
            </div>
          </div>
        </DetailHeader>

        <div
          ref={panelRef}
          onScroll={tab === 'chat' ? onPanelScroll : undefined}
          className="min-h-0 flex-1 overflow-y-auto [-webkit-overflow-scrolling:touch]"
        >
          <div className={`flex flex-wrap items-start gap-7 px-4 pt-1 pb-10 desk:px-7 ${railCollapsed ? 'desk:gap-3' : ''}`}>
            <div ref={conversationRef} className="min-w-0 flex-[1_1_520px]">
              <div role="tabpanel">
                {tab === 'steps' && (
                  <>
                    <Timeline detail={detail} live={state === 'working'} gateTier={gate === undefined ? undefined : gateTier(gate, null)} />
                    <div className="mt-3 wide:hidden">
                      <SummaryChips events={detail.events} />
                    </div>
                    <div className="mt-3 border-t border-line">
                      <Fold label={t`swarm`} open={swarmOpen} onToggle={() => setSwarmOpen((on) => !on)}>
                        <SwarmPanel projectId={detail.projectId} projectSlug={detail.projectSlug} sender={detail} />
                      </Fold>
                      <Fold
                        label={t`usage · agents · skills · files`}
                        open={usageOpen}
                        onToggle={() => setUsageOpen((on) => !on)}
                      >
                        <DetailRail
                          sessionId={detail.id}
                          turns={detail.turns}
                          events={detail.events}
                          fileChanges={detail.fileChanges}
                          onShowDiffs={showDiffs}
                        />
                      </Fold>
                    </div>
                  </>
                )}
                {tab === 'chat' && <Chat detail={detail} pending={pending} onRetry={onRetry} gated={gate !== undefined} />}
                {tab === 'diff' && <Diffs changes={detail.fileChanges} openPath={openDiff} />}
              </div>
              {tab === 'chat' && !atBottom && (
                <button
                  type="button"
                  onClick={scrollToLatest}
                  aria-label={t`Jump to latest`}
                  className="sticky bottom-[72px] z-10 mx-auto flex w-max items-center gap-1.5 rounded-[8px] border border-line-strong bg-surface2 px-3 py-1.5 font-mono text-[11px] text-ink transition-colors hover:border-brand hover:text-brand focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand"
                >
                  <span aria-hidden="true">↓</span>
                  <Trans>Latest</Trans>
                </button>
              )}
              {tab === 'chat' && linkPrompt && redirect === 'link' && <SessionControls session={detail} promptOpen />}
              {tab === 'chat' && (
                <CommandInput
                  sessionId={detail.id}
                  procState={detail.procState}
                  resumeInFlight={detail.resumeInFlight ?? false}
                  linkControllable={detail.link?.controllable === true}
                  onSent={onSent}
                  onSendFailed={onSendFailed}
                  placeholder={placeholder}
                  inputRef={composerRef}
                />
              )}
            </div>
            {!railColumn && rail}
          </div>
        </div>
      </div>
      {railColumn && rail}
    </div>
  );
}
