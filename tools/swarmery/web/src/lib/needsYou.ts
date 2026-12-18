// Pure helpers for the "Needs you" queue (GET /api/needs-you; pages/NeedsYou.tsx).
// No React, no storage, no network — the page and useNeedsYou own those.

import { i18n, type MessageDescriptor } from '@lingui/core';
import { msg, t } from '@lingui/core/macro';
import type { NeedsYouItem, NeedsYouKind, PhaseStateCode } from '../api/types';
import type { GlyphState } from '../components/place/StateGlyph';
import type { PhaseTab } from '../pages/plans/PhasePanel';
import { plansPath } from '../pages/plans/plansUrl';

/** The quoted question is clipped so a pasted reply stays readable. */
export const REPLY_QUOTE_MAX = 300;

/**
 * The head of a copied reply: `[<session name>] Re: <question>` and a blank
 * line, ready for the operator to type the answer under. A phase-4 suggestion
 * question wins over the raw last paragraph; the preview is the last resort.
 */
export function replyPrefix(item: NeedsYouItem): string {
  const q = (item.suggestion?.question || item.question || item.preview).trim().slice(0, REPLY_QUOTE_MAX);
  return `[${item.sessionName}] Re: ${q}\n\n`;
}

/** The copied reply with one suggested option already filled in. */
export function replyWithOption(item: NeedsYouItem, option: string): string {
  return `${replyPrefix(item)}${option}`;
}

// The kind as a word (artboard 3b): the row's first line and the pane's eyebrow.
// No badge and no colour of its own; only a phase held by a decision is red.
const KIND_LABELS: Record<NeedsYouKind, MessageDescriptor> = {
  approval: msg`Permission`,
  stalled_phase: msg`Phase stalled`,
  question: msg`Question`,
  prod_deploy_local: msg`Confirm in terminal`,
  awaiting_reply: msg`Awaiting reply`,
  failed: msg`Session failed`,
  phase: msg`Phase`,
  worktree_cleanup: msg`Worktree cleanup`,
};

/** The kind's label in the active locale (looked up at call time). */
export function kindLabel(k: NeedsYouKind): string {
  return i18n._(KIND_LABELS[k]);
}

// Why a `phase` item is listed: its state's blocker, in the operator's words.
// Only the codes the queue lists (internal/api needsYouPhaseCodes) are written
// out; any other reads as the generic line.
const PHASE_REASONS: Partial<Record<PhaseStateCode, MessageDescriptor>> = {
  'decision-open': msg`A decision waits for your answer`,
  'verify-failed': msg`Verification failed — retry the phase`,
  'branch-conflict': msg`The run branch stands in the way of a retry`,
  'already-landed': msg`Already on the default branch — close the phase`,
  'not-pushed': msg`Only the landing is left — push and open a PR`,
  'pr-open': msg`The PR is open — merge it`,
  'manual-open': msg`Only hand checks are left`,
};

/** The reason a `phase` item is listed; '' for every other kind. */
export function phaseReason(item: NeedsYouItem): string {
  if (item.kind !== 'phase') return '';
  const code = item.state?.blocker.code;
  if (code === 'pr-open' && item.state?.next?.id === 'return-ci') return i18n._(msg`The PR's checks failed — return it to the agent`);
  const reason = code === undefined ? undefined : PHASE_REASONS[code];
  return reason === undefined ? i18n._(msg`Waits on you in the phase`) : i18n._(reason);
}

/** The row's mono first line: the reason for a phase, else the kind as a word. */
export function itemKicker(item: NeedsYouItem): string {
  return item.kind === 'phase' ? phaseReason(item) : kindLabel(item.kind);
}

/** A phase an open decision holds (a guard stop among them): the one row whose
 *  word is red, the most urgent phase on Today and a failure in its feed. */
export function phaseHeldByDecision(item: NeedsYouItem): boolean {
  return item.kind === 'phase' && item.state?.blocker.code === 'decision-open';
}

/** The phase tab for the card's «open phase →». Every action — a decision, a
 *  landing step, a branch in the way — lives in the phase's state block, which
 *  heads every tab, so it opens on Overview; only a hand check opens on
 *  Criteria, where its box is ticked. */
export function phaseItemTab(item: NeedsYouItem): PhaseTab {
  return item.state?.blocker.code === 'manual-open' ? 'criteria' : 'overview';
}

/**
 * A `phase` item's phase details, on the tab that holds the action (phaseItemTab):
 * the card's «open phase →», and where a phase the card cannot finish is acted on.
 * null for any other item, or a phase without a plan id to address.
 */
export function phaseItemHref(item: NeedsYouItem): string | null {
  if (item.kind !== 'phase' || item.phase === undefined || item.phase.planExternalId === '') return null;
  return plansPath(item.projectSlug, {
    plan: item.phase.planExternalId,
    detail: { kind: 'phase', seq: item.phase.seq, tab: phaseItemTab(item) },
  });
}

/** Kinds that are about a plan phase, so the phase names the row. */
const PHASE_KINDS: ReadonlySet<NeedsYouKind> = new Set<NeedsYouKind>(['stalled_phase', 'phase']);

const PHASE_PREFIX = /^\s*phase\s+\d+\s*[—–:.-]\s*/i;

/** `Phase 3 — Rollout` → `Rollout`; a repeated prefix goes too. Never empties a name. */
export function stripPhasePrefix(name: string): string {
  let rest = name.trim();
  while (PHASE_PREFIX.test(rest)) rest = rest.replace(PHASE_PREFIX, '');
  return rest === '' ? name.trim() : rest;
}

/** A phase's name without the `Phase N —` prefix, else the `<plan> · Phase N: <name>`
 * tail of the session name. */
function phaseName(item: NeedsYouItem): string {
  const name = item.phase?.name ?? '';
  if (name.trim() !== '') return stripPhasePrefix(name);
  const cut = item.sessionName.lastIndexOf(' · ');
  const tail = cut < 0 ? item.sessionName : item.sessionName.slice(cut + 3);
  return PHASE_PREFIX.test(tail) ? stripPhasePrefix(tail) : item.sessionName;
}

/**
 * The row's title. A `phase` item is `<plan> · phase N — <name>`: its card is
 * titled by the question or the action, so the row names the plan and phase. A stalled phase is named
 * by its phase alone (the plan and number are in the detail's where line). Every
 * other kind is its session (or, for a cleanup, its repository).
 */
export function itemTitle(item: NeedsYouItem): string {
  if (!PHASE_KINDS.has(item.kind)) return item.sessionName;
  const name = phaseName(item);
  if (item.kind !== 'phase' || item.phase === undefined) return name;
  const seq = String(item.phase.seq);
  const head = t`phase ${seq} — ${name}`;
  return item.phase.planTitle === '' ? head : `${item.phase.planTitle} · ${head}`;
}

/** The row's grey hint: a phase's reason, else the queue's own preview. */
export function itemPreview(item: NeedsYouItem): string {
  return item.kind === 'phase' ? phaseReason(item) : item.preview;
}

/** Decide here, or open another screen and finish it there (handoff §3). */
export type NeedsYouGroupId = 'decide' | 'open';

/** Kinds always finished on another screen. A `phase` item depends on its next
 *  action (phaseAnswerableHere). */
const OPEN_ELSEWHERE: ReadonlySet<NeedsYouKind> = new Set<NeedsYouKind>(['stalled_phase', 'failed']);

/** The phase actions the Needs you card runs itself; the card is the confirmation. */
const LAND_HERE: ReadonlySet<string> = new Set(['push-pr', 'open-pr', 'close-phase']);

/**
 * A `phase` item the Needs you card finishes itself: an open decision with options
 * to pick (answered inline), or a landing step it runs (push, open the PR, close
 * the phase). Anything else — a merge on the code host, a hand check, access to
 * restore, a plan decision taken on its planning turn — is finished elsewhere and
 * the card links there.
 */
export function phaseAnswerableHere(item: NeedsYouItem): boolean {
  if (item.kind !== 'phase' || item.state === undefined) return false;
  const { blocker, next } = item.state;
  if (next === null) return false;
  if (blocker.code === 'decision-open') {
    return next.id === 'answer-decision' && typeof blocker.params?.decisionId === 'string' && (next.options?.length ?? 0) > 0;
  }
  return LAND_HERE.has(next.id);
}

function finishedElsewhere(item: NeedsYouItem): boolean {
  return item.kind === 'phase' ? !phaseAnswerableHere(item) : OPEN_ELSEWHERE.has(item.kind);
}

export interface NeedsYouGroup {
  id: NeedsYouGroupId;
  items: NeedsYouItem[];
}

/** The list's groups in order; a group with nothing in it is left out. */
export function groupItems(items: readonly NeedsYouItem[]): NeedsYouGroup[] {
  const groups: NeedsYouGroup[] = [
    { id: 'decide', items: items.filter((i) => !finishedElsewhere(i)) },
    { id: 'open', items: items.filter(finishedElsewhere) },
  ];
  return groups.filter((g) => g.items.length > 0);
}

const GLYPHS: Record<NeedsYouKind, GlyphState> = {
  approval: 'permission',
  stalled_phase: 'stopped',
  question: 'question',
  prod_deploy_local: 'permission',
  awaiting_reply: 'question',
  failed: 'failed',
  phase: 'pending',
  worktree_cleanup: 'pending',
};

/** A phase item's glyph follows its blocker: a decision is a guard stop, a hand
 *  check is manual, a failed verification failed, the rest wait on a landing. */
const PHASE_GLYPHS: Partial<Record<PhaseStateCode, GlyphState>> = {
  'decision-open': 'guard',
  'verify-failed': 'failed',
  'manual-open': 'manual',
};

/** The list row's state glyph. */
export function itemGlyph(item: NeedsYouItem): GlyphState {
  if (item.kind === 'phase') {
    const code = item.state?.blocker.code;
    return (code === undefined ? undefined : PHASE_GLYPHS[code]) ?? GLYPHS.phase;
  }
  return GLYPHS[item.kind];
}

/** A row's identity in the list; one session can hold several requests at once. */
export function itemKey(item: NeedsYouItem): string {
  return `${dismissKey(item)}:${String(item.requestId)}`;
}

/** The list's filter: the session, the row's title or its one-line summary. */
export function filterItems(items: readonly NeedsYouItem[], query: string): NeedsYouItem[] {
  const q = query.trim().toLowerCase();
  if (q === '') return [...items];
  return items.filter((i) =>
    [i.sessionName, itemTitle(i), i.preview, itemPreview(i)].some((s) => s.toLowerCase().includes(q)),
  );
}

/**
 * Identity of one blocking episode. A dismissed item comes back when the same
 * session blocks again: a new episode carries a new `blockingSince`. A
 * `phase` item is keyed by its phase and a `worktree_cleanup` item by its
 * proposal (the sessionId of both is always 0).
 */
export function dismissKey(item: NeedsYouItem): string {
  const who =
    item.phase !== undefined
      ? `phase-${String(item.phase.phaseId)}`
      : item.cleanup !== undefined
        ? `cleanup-${String(item.cleanup.id)}`
        : String(item.sessionId);
  return `${item.kind}:${who}:${item.blockingSince}`;
}

/** Items not dismissed by this browser. */
export function visibleItems(
  items: readonly NeedsYouItem[],
  dismissed: ReadonlySet<string>,
): NeedsYouItem[] {
  return items.filter((it) => !dismissed.has(dismissKey(it)));
}

/** A phase whose action cannot be taken yet (a PR whose checks still run). */
export function phaseWaits(item: NeedsYouItem): boolean {
  return item.kind === 'phase' && item.state?.next != null && !item.state.next.enabled;
}

/**
 * Oldest blocker first, every phase whose action waits after the rest — the
 * server's order (sortNeedsYou). Stable, so the server's same-instant tie-break
 * (approval < stalled_phase < question < prod_deploy_local < awaiting_reply <
 * failed < phase < …) holds.
 */
export function oldestFirst(items: readonly NeedsYouItem[]): NeedsYouItem[] {
  const at = (it: NeedsYouItem): number => {
    const t = Date.parse(it.blockingSince);
    return Number.isNaN(t) ? Number.POSITIVE_INFINITY : t;
  };
  return [...items].sort((a, b) => Number(phaseWaits(a)) - Number(phaseWaits(b)) || at(a) - at(b));
}
