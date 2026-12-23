// The model of what can wait (Canvas v3 phase 3, artboards 1b/2b) — pure, no
// React. Born as the Inbox page's; the page is retired and Needs you's lower
// section and Today's Learn stage read it now.
//
// Five sources each hold something that waits on the operator: pending
// approvals, advisor recommendations, agent-change proposals, lesson
// retirements, and alerts — the findings that mean work is stopped right now (an
// account the daemon has paused, or Claude Code's auto mode permission check not
// answering) — plus, sixth, the plan branch reviews not yet acknowledged. Lesson
// candidates are decided on Learning → Lessons. There is no endpoint for it: useLaterItems fetches the lists and this module normalises
// them into one InboxItem shape, one sort order and one set of groups. An
// approval can still be normalised here, but nothing fetches one for this model
// any more: approvals block a session and are decided in Needs you's queue.
//
// Wording follows the code → UI dictionary (lib/glossary.ts UI_TERMS): a
// context line says "off-plan", never the code name `surprise`.

import { plural, t } from '@lingui/core/macro';
import { ACCOUNT_BREAKER_RULE, AUTO_MODE_NO_VERDICT_RULE, type Alert } from '../../api/alerts';
import type { RetireReason, RetirementProposal } from '../../api/lessons';
import { countFindings, type Review, type ReviewVerdict } from '../../api/reviews';
import type { AgentChangeProposal, PermissionRequest, Recommendation } from '../../api/types';
import { questionsOf, requestSummary } from '../../lib/approvals';

export type InboxKind = 'approval' | 'advisor' | 'proposal' | 'retire' | 'alert' | 'review';

export const INBOX_KINDS: readonly InboxKind[] = ['approval', 'advisor', 'proposal', 'retire', 'alert', 'review'];

interface InboxItemBase {
  /** Stable across refetches: `<kind>:<source id>`. */
  key: string;
  title: string;
  /** Mono context line under the title (list) / after the kind label (detail). */
  context: string;
  /** When the decision started waiting. */
  ageIso: string;
  /** Sorted first: pending approvals (they expire) and alerts (they stop work). */
  urgent: boolean;
  expiresIso?: string;
  project?: string;
}

/** One decision. `raw` is the source row, typed per kind. */
export type InboxItem = InboxItemBase &
  (
    | { kind: 'approval'; raw: PermissionRequest }
    | { kind: 'advisor'; raw: Recommendation }
    | { kind: 'proposal'; raw: AgentChangeProposal }
    | { kind: 'retire'; raw: RetirementProposal }
    | { kind: 'alert'; raw: Alert }
    | { kind: 'review'; raw: Review }
  );

/** URL value of `?tab=` — plural words, as the redirects and 1b/2b say them.
 * `lessons` is gone: the page hands that link to Learning. */
export type InboxTabId =
  | 'all'
  | 'approvals'
  | 'advisor'
  | 'proposals'
  | 'retire'
  | 'alerts'
  | 'reviews';

/** Tab order and wording follow 1b/2b; `kind` is what the tab filters to.
 * Labels are getters so each read goes through the active locale. */
export const INBOX_TABS: readonly { id: InboxTabId; label: string; kind?: InboxKind }[] = [
  {
    id: 'all',
    get label() {
      return t`all`;
    },
  },
  {
    id: 'approvals',
    get label() {
      return t`approvals`;
    },
    kind: 'approval',
  },
  {
    id: 'advisor',
    get label() {
      return t`advisor`;
    },
    kind: 'advisor',
  },
  {
    id: 'proposals',
    get label() {
      return t`agent changes`;
    },
    kind: 'proposal',
  },
  {
    id: 'retire',
    get label() {
      return t`retire a lesson?`;
    },
    kind: 'retire',
  },
  {
    id: 'alerts',
    get label() {
      return t`alerts`;
    },
    kind: 'alert',
  },
  {
    id: 'reviews',
    get label() {
      return t`reviews`;
    },
    kind: 'review',
  },
];

/** Per-kind presentation: label after the dot, and the dot / label colour token.
 * Labels are getters so each read goes through the active locale. */
export const KIND_META: Record<InboxKind, { label: string; dot: string; text: string }> = {
  approval: {
    get label() {
      return t`approval`;
    },
    dot: 'bg-amber',
    text: 'text-amber',
  },
  advisor: {
    get label() {
      return t`advisor noticed`;
    },
    dot: 'bg-blue',
    text: 'text-blue',
  },
  proposal: {
    get label() {
      return t`agent change`;
    },
    dot: 'bg-ink-dim',
    text: 'text-ink-3',
  },
  retire: {
    get label() {
      return t`stop using a lesson?`;
    },
    dot: 'bg-red',
    text: 'text-red',
  },
  alert: {
    get label() {
      return t`alert`;
    },
    dot: 'bg-red',
    text: 'text-red',
  },
  review: {
    get label() {
      return t`plan review`;
    },
    dot: 'bg-brand',
    text: 'text-brand',
  },
};

/** Plain-language retirement reasons (never the enum), read through the active locale. */
export const RETIRE_REASON_UI: Record<RetireReason, string> = {
  get ineffective() {
    return t`not helping`;
  },
  get stale() {
    return t`out of date`;
  },
  get unused_60d() {
    return t`unused for 60 days`;
  },
  get superseded() {
    return t`replaced by a newer lesson`;
  },
};

export interface InboxSources {
  approvals?: readonly PermissionRequest[] | undefined;
  recommendations?: readonly Recommendation[] | undefined;
  proposals?: readonly AgentChangeProposal[] | undefined;
  retirements?: readonly RetirementProposal[] | undefined;
  alerts?: readonly Alert[] | undefined;
  reviews?: readonly Review[] | undefined;
}

function approvalItem(r: PermissionRequest): InboxItem {
  const questions = questionsOf(r);
  const title =
    questions !== null
      ? `${r.toolName} · ${plural(questions.length, { one: '# question', few: '# questions', many: '# questions', other: '# questions' })}`
      : `${r.toolName} · ${requestSummary(r)}`;
  const sessionId = String(r.sessionId);
  return {
    key: `approval:${String(r.id)}`,
    kind: 'approval',
    title,
    context: t`session ${sessionId}`,
    ageIso: r.requestedAt,
    urgent: r.status === 'pending',
    expiresIso: r.expiresAt,
    raw: r,
  };
}

function advisorItem(r: Recommendation): InboxItem {
  return {
    key: `advisor:${String(r.id)}`,
    kind: 'advisor',
    title: r.title,
    context: `${r.rule} · ${r.target}`,
    ageIso: r.created_at,
    urgent: false,
    raw: r,
  };
}

function proposalItem(p: AgentChangeProposal): InboxItem {
  const path = p.target_path !== '' ? p.target_path : p.agent_path;
  const agent = p.agent;
  return {
    key: `proposal:${String(p.id)}`,
    kind: 'proposal',
    title: t`Change to ${agent}`,
    context: path === '' ? p.target_kind : path,
    ageIso: p.created_at,
    urgent: false,
    raw: p,
  };
}

function retireItem(p: RetirementProposal): InboxItem {
  const lessonTitle = p.title;
  return {
    key: `retire:${String(p.id)}`,
    kind: 'retire',
    title: t`Stop using “${lessonTitle}”?`,
    context: RETIRE_REASON_UI[p.reason] ?? p.reason,
    ageIso: p.proposedAt,
    urgent: false,
    raw: p,
  };
}

/** Whether an alert is an open account breaker — the one alert with an action. */
export function isAccountBreaker(a: Alert): a is Alert & { account: string } {
  return a.rule === ACCOUNT_BREAKER_RULE && a.account !== undefined && a.account !== '';
}

/**
 * Title and context line of an alert that has no action, by rule. The alert's
 * own sentence (`message`) is the detail's body, so the title stays short. A
 * rule missing here falls back to its message and target.
 */
const ALERT_RULE_UI: Readonly<Record<string, { title: string; context: string } | undefined>> = {
  [AUTO_MODE_NO_VERDICT_RULE]: {
    get title() {
      return t`Permission checks are getting no verdict`;
    },
    get context() {
      return t`Claude Code auto mode`;
    },
  },
};

/**
 * An alert is urgent by definition, whatever its severity: work is stopped
 * while it is open. A paused account's quota alert also expires — the breaker
 * closes itself at `resetsAt`.
 */
function alertItem(a: Alert): InboxItem {
  const account = isAccountBreaker(a) ? a.account : null;
  const ui = ALERT_RULE_UI[a.rule];
  const base = {
    key: `alert:${String(a.id)}`,
    kind: 'alert' as const,
    title: account === null ? (ui?.title ?? a.message) : t`Account ${account} is paused`,
    context:
      account === null ? (ui?.context ?? a.target) : a.kind === 'quota' ? t`usage limit` : t`sign-in or access`,
    ageIso: a.openedAt ?? a.detectedAt,
    urgent: true,
    raw: a,
  };
  return a.resetsAt === undefined || a.resetsAt === '' ? base : { ...base, expiresIso: a.resetsAt };
}

/** The verdict in the operator's words — the card's badge and its context line. */
export const REVIEW_VERDICT_UI: Record<ReviewVerdict, string> = {
  pass: 'passed',
  fail: 'failed',
  inconclusive: 'inconclusive',
};

/** "2 findings" / "no findings" — P0/P1 lines counted client-side. */
export function findingsLabel(findings: string): string {
  const n = countFindings(findings);
  return n === 0 ? 'no findings' : `${String(n)} finding${n === 1 ? '' : 's'}`;
}

/**
 * A plan branch review waits until it is acknowledged; it blocks nothing, so it
 * is never urgent. It is dated by when the reviewer started.
 */
function reviewItem(r: Review): InboxItem {
  const plan = r.planTitle === '' ? t`plan #${{ id: String(r.taskId) }}` : r.planTitle;
  return {
    key: `review:${String(r.id)}`,
    kind: 'review',
    title: r.scope === 'live' ? t`Browser check: ${plan}` : t`Plan review: ${plan}`,
    context: `${REVIEW_VERDICT_UI[r.verdict] ?? r.verdict} · ${findingsLabel(r.findings)}`,
    ageIso: r.startedAt,
    urgent: false,
    ...(r.projectSlug === '' ? {} : { project: r.projectSlug }),
    raw: r,
  };
}

/** Normalise every available source; a missing source contributes nothing. */
export function toItems(src: InboxSources): InboxItem[] {
  return [
    ...(src.approvals ?? []).map(approvalItem),
    ...(src.recommendations ?? []).map(advisorItem),
    ...(src.proposals ?? []).map(proposalItem),
    ...(src.retirements ?? []).map(retireItem),
    ...(src.alerts ?? []).map(alertItem),
    ...(src.reviews ?? []).map(reviewItem),
  ];
}

/**
 * Urgent first ("expires soon"), soonest expiry at the top; then the rest
 * ("when you have a minute") oldest-first, so nothing starves at the bottom.
 */
export function sortItems(items: readonly InboxItem[]): InboxItem[] {
  const urgent = items
    .filter((i) => i.urgent)
    .sort((a, b) => (a.expiresIso ?? a.ageIso).localeCompare(b.expiresIso ?? b.ageIso));
  const rest = items.filter((i) => !i.urgent).sort((a, b) => a.ageIso.localeCompare(b.ageIso));
  return [...urgent, ...rest];
}

/** The kinds of what can wait, in list order: an alert stops work, so it leads. */
const GROUP_ORDER: readonly InboxKind[] = ['alert', 'advisor', 'proposal', 'retire', 'review'];

export interface InboxGroup {
  kind: InboxKind;
  items: InboxItem[];
}

/** One group per kind, in list order; a kind with nothing waiting is left out. */
export function groupByKind(items: readonly InboxItem[]): InboxGroup[] {
  return GROUP_ORDER.map((kind) => ({ kind, items: items.filter((i) => i.kind === kind) })).filter(
    (g) => g.items.length > 0,
  );
}

/** The list's filter, on the row's title and its summary. */
export function filterItems(items: readonly InboxItem[], query: string): InboxItem[] {
  const q = query.trim().toLowerCase();
  if (q === '') return [...items];
  return items.filter((i) => i.title.toLowerCase().includes(q) || i.context.toLowerCase().includes(q));
}

/** Compact age: "42 s", "12 min", "2 h", "1 d". */
export function ageLabel(iso: string, now: number = Date.now()): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const sec = Math.max(0, Math.round((now - t) / 1000));
  if (sec < 60) return `${String(sec)} s`;
  if (sec < 3600) return `${String(Math.floor(sec / 60))} min`;
  if (sec < 86400) return `${String(Math.floor(sec / 3600))} h`;
  return `${String(Math.floor(sec / 86400))} d`;
}

/** Time left until `iso` as m:ss ("1:18"); "expired" once it has passed. */
export function expiresInLabel(iso: string, now: number = Date.now()): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const sec = Math.round((t - now) / 1000);
  if (sec <= 0) return 'expired';
  if (sec >= 3600) return `${String(Math.floor(sec / 3600))} h`;
  return `${String(Math.floor(sec / 60))}:${String(sec % 60).padStart(2, '0')}`;
}
