// The Today feed (handoff §3) — pure, no React. What happened, newest first,
// in two groups: Today and Yesterday. There is no events endpoint: the feed is
// derived from what the page already fetches (Canvas v3 D3, plan D-5), so each
// source answers one kind of event:
//
//   needs-you queue → a session or a phase asked for the operator
//   sessions        → started, finished, failed, stopped, went quiet
//   epics           → a phase run started or ended
//   what can wait   → an Advisor finding, an agent change proposed (useLaterItems)
//
// A thing is told once. A session the queue already holds is its needs-you event,
// and a phase run's session is its phase event: both would otherwise say the same
// thing twice, one line apart.
//
// What the panels beside the feed show right now (Waiting on you, Live now) is left
// out of it through `shown`: one screen names a thing once.
//
// Every event carries `to`, the entity it opens. A session blocker opens the
// session, whose gate card decides it; a phase blocker opens the phase; what can
// wait opens its own row in Needs you's lower section.

import { t } from '@lingui/core/macro';
import type { Epic, EpicPhase, NeedsYouItem, Session } from '../../api/types';
import type { GlyphState } from '../../components/place/StateGlyph';
import { addDays, isoDay, projectLabel } from '../../lib/format';
import { itemGlyph, itemKey, itemPreview, phaseHeldByDecision, phaseItemHref } from '../../lib/needsYou';
import { planRowLabel, rowState } from '../../lib/sessionsView';
import type { InboxItem } from '../canwait/laterModel';
import { plansPath } from '../plans/plansUrl';

export interface FeedEvent {
  key: string;
  /** When it happened; the feed sorts on this. */
  at: string;
  state: GlyphState;
  title: string;
  summary: string;
  to: string;
}

export interface FeedLinks {
  session: (id: number) => string;
  needsYou: string;
}

export interface FeedInputs {
  sessions: readonly Session[];
  needs: readonly NeedsYouItem[];
  epics: readonly Epic[];
  /** What can wait (useLaterItems): Needs you's lower section. */
  later: readonly InboxItem[];
  links: FeedLinks;
  /** Keys of the events a panel on the same screen already shows. */
  shown?: ReadonlySet<string>;
  nowMs: number;
}

export interface FeedGroups {
  today: FeedEvent[];
  yesterday: FeedEvent[];
}

type ProjectLabel = (slug: string) => string;

const joinParts = (parts: readonly (string | null | undefined)[]): string =>
  parts.filter((p) => p != null && p !== '').join(' · ');

/** The links of a scope: null is All projects. */
export function feedLinks(slug: string | null, session: (id: number) => string): FeedLinks {
  const root = slug === null ? '' : `/p/${slug}`;
  return { session, needsYou: `${root}/needs-you` };
}

/** Where a blocker is answered: a phase in its own details, anything else its
 * own decision in Needs you. */
export function blockerHref(item: NeedsYouItem, links: FeedLinks): string {
  return phaseItemHref(item) ?? `${links.needsYou}?item=${encodeURIComponent(itemKey(item))}`;
}

const phaseTitle = (seq: string, plan: string): string => t`Phase ${seq} · ${plan}`;

/** Who it is about; what it did leads the summary, where the ellipsis cannot take it. */
function needsTitle(item: NeedsYouItem): string {
  return item.phase === undefined ? item.sessionName : phaseTitle(String(item.phase.seq), item.phase.planTitle);
}

/** Event keys, so the page can leave out what a panel beside the feed already shows. */
export const needsKey = (item: NeedsYouItem): string => `needs:${itemKey(item)}`;
export const sessionKey = (id: number): string => `session:${String(id)}`;
export const phaseKey = (id: number): string => `phase:${String(id)}`;

function needsVerb(item: NeedsYouItem): string {
  switch (item.kind) {
    case 'approval':
      return t`asked for a permission`;
    case 'prod_deploy_local':
      return t`asked for a destructive permission`;
    case 'question':
      return t`asked a question`;
    case 'awaiting_reply':
      return t`waits for your reply`;
    case 'failed':
      return t`failed`;
    case 'stalled_phase':
      return t`stalled`;
    case 'phase':
      return t`waits on you`;
    case 'worktree_cleanup':
      return t`worktrees to clean up`;
  }
}

/** The feed tells what happened, so a blocker's own kind glyph gives way: a
 * session asking reads as `needs`, a guard stop as the failure it was. */
function needsState(item: NeedsYouItem): GlyphState {
  if (phaseHeldByDecision(item)) return 'failed';
  const glyph = itemGlyph(item);
  return glyph === 'permission' || glyph === 'question' ? 'needs' : glyph;
}

function needsEvent(item: NeedsYouItem, project: ProjectLabel, links: FeedLinks): FeedEvent {
  const preview = itemPreview(item);
  const detail = preview !== '' ? preview : item.question;
  return {
    key: needsKey(item),
    at: item.blockingSince,
    state: needsState(item),
    title: needsTitle(item),
    summary: joinParts([needsVerb(item), project(item.projectSlug), detail]),
    to: blockerHref(item, links),
  };
}

function sessionEvent(s: Session, nowMs: number, project: ProjectLabel, links: FeedLinks): FeedEvent {
  const state = rowState(s, nowMs);
  const name = s.planGroup != null ? planRowLabel(s) : (s.title ?? t`Untitled session`);
  const base = { key: sessionKey(s.id), at: s.endedAt ?? s.startedAt, state, title: name, to: links.session(s.id) };
  const told = (verb: string): string => joinParts([verb, project(s.projectSlug), s.gitBranch]);
  switch (state) {
    case 'working':
      return { ...base, at: s.startedAt, summary: told(t`started`) };
    case 'needs':
      return { ...base, summary: told(t`waits on you`) };
    case 'pending':
      return { ...base, summary: told(t`went quiet`) };
    case 'failed':
      return { ...base, summary: told(t`failed`) };
    case 'stopped':
      return { ...base, summary: told(t`stopped`) };
    case 'done':
      return { ...base, summary: told(t`finished`) };
  }
}

function phaseEvent(e: Epic, p: EpicPhase, project: ProjectLabel): FeedEvent | null {
  const base = {
    key: phaseKey(p.id),
    title: phaseTitle(String(p.seq), e.title),
    to: plansPath(e.projectSlug, { plan: e.externalId, detail: { kind: 'phase', seq: p.seq, tab: 'overview' } }),
  };
  const told = (verb: string): string => joinParts([verb, project(e.projectSlug), p.name]);
  if (p.runState === 'running' && p.runStartedAt !== null) {
    return { ...base, at: p.runStartedAt, state: 'working', summary: told(t`started`) };
  }
  if (p.runEndedAt === null) return null;
  const at = p.runEndedAt;
  switch (p.runOutcome) {
    case 'completed':
      return { ...base, at, state: 'done', summary: told(t`finished`) };
    case 'partial':
      return { ...base, at, state: 'stopped', summary: told(t`finished in part`) };
    case 'noop':
      return { ...base, at, state: 'stopped', summary: told(t`stopped with nothing done`) };
    case 'failed':
      return { ...base, at, state: 'failed', summary: told(t`failed`) };
    default:
      return null;
  }
}

function laterTitle(item: InboxItem): string | null {
  const { title } = item;
  switch (item.kind) {
    case 'advisor':
      return t`Advisor noticed: ${title}`;
    case 'retire':
      return t`Lesson may have stopped helping: ${title}`;
    case 'alert':
    case 'review':
      return title;
    // Approvals are the needs-you queue's.
    default:
      return null;
  }
}

function laterEvent(item: InboxItem, links: FeedLinks): FeedEvent | null {
  const title = laterTitle(item);
  if (title === null) return null;
  return {
    key: `later:${item.key}`,
    at: item.ageIso,
    state: item.kind === 'alert' ? 'failed' : 'done',
    title,
    summary: item.context,
    to: `${links.needsYou}?section=later&item=${encodeURIComponent(item.key)}`,
  };
}

const notNull = <T,>(v: T | null): v is T => v !== null;

/** Every event the sources hold, newest first. */
export function buildFeed({ sessions, needs, epics, later, links, shown, nowMs }: FeedInputs): FeedEvent[] {
  const names = new Map(sessions.map((s) => [s.projectSlug, s.projectName ?? null]));
  const project: ProjectLabel = (slug) => projectLabel(names.get(slug) ?? null, slug);
  const told = new Set(needs.map((n) => n.sessionId));
  const heldPhases = new Set(needs.flatMap((n) => (n.phase === undefined ? [] : [n.phase.phaseId])));
  const phaseRuns = new Set(epics.flatMap((e) => e.phases.map((p) => p.runSessionUuid)));
  const events = [
    ...needs.map((n) => needsEvent(n, project, links)),
    ...sessions
      .filter((s) => !told.has(s.id) && !phaseRuns.has(s.sessionUuid))
      .map((s) => sessionEvent(s, nowMs, project, links)),
    ...epics.flatMap((e) =>
      e.phases.filter((p) => !heldPhases.has(p.id)).map((p) => phaseEvent(e, p, project)),
    ),
    ...later.map((i) => laterEvent(i, links)),
  ].filter(notNull);
  return events
    .filter((e) => shown?.has(e.key) !== true)
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

/** The two days the feed shows; anything older is left to its own place. */
export function groupFeed(events: readonly FeedEvent[], nowMs: number): FeedGroups {
  const today = isoDay(new Date(nowMs));
  const yesterday = addDays(today, -1);
  const of = (day: string): FeedEvent[] => events.filter((e) => isoDay(new Date(e.at)) === day);
  return { today: of(today), yesterday: of(yesterday) };
}

/** The list's filter: the title or the summary. */
export function filterFeed(events: readonly FeedEvent[], query: string): FeedEvent[] {
  const q = query.trim().toLowerCase();
  if (q === '') return [...events];
  return events.filter((e) => e.title.toLowerCase().includes(q) || e.summary.toLowerCase().includes(q));
}
