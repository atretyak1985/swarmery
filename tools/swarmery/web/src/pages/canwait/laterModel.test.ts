// @vitest-environment jsdom
//
// The model of what can wait (Canvas v3 phase 3): every source normalises,
// urgent items sort first by expiry, the rest oldest-first, and the agent's
// suggestions attach to their items. Classifier questions grouping per session
// moved with the label queue to learning/classifierQueueModel.test.ts; lesson
// candidates are not a kind here.
//
// Runs with the rest of the web suite: `npm test` (vitest, also a swarmery-ci
// step). On its own: `npx vitest run src/pages/canwait/laterModel.test.ts`.

import { describe, expect, it } from 'vitest';
import type { Alert } from '../../api/alerts';
import type { RetirementProposal } from '../../api/lessons';
import type { AgentChangeProposal, PermissionRequest, Recommendation } from '../../api/types';
import type { TriageVerdict } from '../../api/triage';
import {
  INBOX_KINDS,
  INBOX_TABS,
  ageLabel,
  attachSuggestions,
  expiresInLabel,
  sortItems,
  toItems,
  type InboxItem,
} from './laterModel';

function approval(id: number, requestedAt: string, expiresAt: string, input: unknown = { command: 'ls' }): PermissionRequest {
  return {
    id,
    sessionId: 10 + id,
    toolName: 'Bash',
    requestJson: JSON.stringify({ tool_name: 'Bash', tool_input: input }),
    status: 'pending',
    requestedAt,
    resolvedAt: null,
    resolvedVia: null,
    reason: null,
    expiresAt,
  };
}

function rec(id: number, created: string): Recommendation {
  return {
    id,
    rule: 'R2',
    target_kind: 'agent',
    target: 'implementation-agent',
    title: 'implementation-agent fails 3× the fleet',
    detail: 'Most failures are one thing.',
    evidence: {},
    baseline: null,
    status: 'proposed',
    created_at: created,
    updated_at: created,
  } as Recommendation;
}

function proposal(id: number, created: string): AgentChangeProposal {
  return {
    id,
    recommendation_id: null,
    agent: 'implementation-agent',
    agent_path: 'agents/implementation-agent.md',
    target_kind: 'agent',
    target_path: '',
    base_sha256: '',
    diff: '+ a line',
    rationale: 'tool hygiene',
    status: 'proposed',
    error: null,
    pr_url: null,
    created_at: created,
    decided_at: null,
  } as AgentChangeProposal;
}

function retirement(id: number, proposedAt: string): RetirementProposal {
  return {
    id,
    lessonId: 2,
    title: 'Index every FK child column',
    guidance: 'Index them.',
    areaGlobs: [],
    reason: 'ineffective',
    detail: 'no measured drop',
    evidence: {},
    state: 'proposed',
    proposedAt,
    decidedAt: null,
    autoRetireAt: null,
    effectiveness: null,
  };
}

describe('toItems', () => {
  it('normalises every source into one shape', () => {
    const items = toItems({
      approvals: [approval(1, '2026-09-27T10:00:00Z', '2026-09-27T10:05:00Z')],
      recommendations: [rec(3, '2026-09-25T10:00:00Z')],
      proposals: [proposal(4, '2026-09-24T10:00:00Z')],
      retirements: [retirement(6, '2026-09-22T10:00:00Z')],
    });
    expect(items.map((i) => i.kind)).toEqual(['approval', 'advisor', 'proposal', 'retire']);
    expect(items.map((i) => i.key)).toEqual(['approval:1', 'advisor:3', 'proposal:4', 'retire:6']);
    expect(items[0]?.urgent).toBe(true);
    expect(items.slice(1).every((i) => !i.urgent)).toBe(true);
    // Code → UI dictionary: the retirement reason is plain language.
    expect(items[3]?.context).toBe('not helping');
  });

  it('has no lesson or classifier kind or tab: those are decided on Learning (SC-1, SC-3)', () => {
    const kinds: readonly string[] = INBOX_KINDS;
    expect(kinds).not.toContain('lesson');
    expect(kinds).not.toContain('classifier');
    const tabs = INBOX_TABS.map((tab) => tab.id as string);
    expect(tabs).not.toContain('lessons');
    expect(tabs).not.toContain('classifier');
  });

  it('titles an AskUserQuestion approval by its question count', () => {
    const r = { ...approval(1, '2026-09-27T10:00:00Z', '2026-09-27T10:05:00Z'), toolName: 'AskUserQuestion' };
    r.requestJson = JSON.stringify({
      tool_name: 'AskUserQuestion',
      tool_input: {
        questions: [
          { question: 'Which?', header: 'Pick', options: [{ label: 'a', description: '' }, { label: 'b', description: '' }], multiSelect: false },
          { question: 'And?', header: 'More', options: [{ label: 'c', description: '' }, { label: 'd', description: '' }], multiSelect: false },
        ],
      },
    });
    expect(toItems({ approvals: [r] })[0]?.title).toBe('AskUserQuestion · 2 questions');
  });

  it('treats a missing source as empty', () => {
    expect(toItems({ retirements: undefined })).toEqual([]);
  });
});

describe('alerts', () => {
  const breaker = (id: number, kind: 'auth' | 'quota', resetsAt?: string): Alert => ({
    id,
    rule: 'account_breaker_open',
    target: 'account:work',
    severity: 'error',
    message: 'Claude refused this account. Runs on it are paused until a probe succeeds.',
    detectedAt: '2026-09-27T09:00:00Z',
    account: 'work',
    kind,
    reason: "Claude refused this account's access",
    openedAt: '2026-09-27T09:00:00Z',
    ...(resetsAt === undefined ? {} : { resetsAt }),
  });

  it('normalises a paused account into an urgent alert item', () => {
    const [auth, quota] = toItems({ alerts: [breaker(1, 'auth'), breaker(2, 'quota', '2026-09-27T14:00:00Z')] });
    expect(auth?.kind).toBe('alert');
    expect(auth?.key).toBe('alert:1');
    expect(auth?.title).toBe('Account work is paused');
    expect(auth?.context).toBe('sign-in or access');
    expect(auth?.urgent).toBe(true);
    // An auth pause does not end on its own; a quota pause does, at its reset.
    expect(auth?.expiresIso).toBeUndefined();
    expect(quota?.context).toBe('usage limit');
    expect(quota?.expiresIso).toBe('2026-09-27T14:00:00Z');
  });

  it('sorts a paused account ahead of the calm queue', () => {
    const items = toItems({
      retirements: [retirement(3, '2026-09-20T10:00:00Z')],
      alerts: [breaker(1, 'auth')],
    });
    expect(sortItems(items).map((i) => i.key)).toEqual(['alert:1', 'retire:3']);
  });

  it('keeps an alert that is not an account breaker, with its own message', () => {
    const other: Alert = {
      id: 9,
      rule: 'some_future_rule',
      target: 'thing:1',
      severity: 'error',
      message: 'Something needs you.',
      detectedAt: '2026-09-27T09:00:00Z',
    };
    const [item] = toItems({ alerts: [other] });
    expect(item?.title).toBe('Something needs you.');
    expect(item?.context).toBe('thing:1');
    expect(item?.ageIso).toBe('2026-09-27T09:00:00Z');
  });

  it('gives an auto mode outage a short title, keeps it urgent and never expiring', () => {
    const outage: Alert = {
      id: 5,
      rule: 'auto_mode_no_verdict',
      target: 'auto-mode-classifier',
      severity: 'warn',
      message:
        "9 permission checks got no verdict in the last 10 minutes across 2 sessions — Claude Code's server-side classifier is failing; affected sessions pause until it recovers.",
      detectedAt: '2026-09-28T06:39:00Z',
    };
    const [item] = toItems({ alerts: [outage] });
    expect(item?.key).toBe('alert:5');
    expect(item?.title).toBe('Permission checks are getting no verdict');
    expect(item?.context).toBe('Claude Code auto mode');
    // A warn alert sorts with the other alerts: work is stopped while it is open.
    expect(item?.urgent).toBe(true);
    expect(item?.expiresIso).toBeUndefined();
    expect(item?.ageIso).toBe('2026-09-28T06:39:00Z');
  });
});

describe('sortItems', () => {
  it('puts urgent approvals first by expiry, the rest oldest-first', () => {
    const items = toItems({
      approvals: [
        approval(1, '2026-09-27T10:00:00Z', '2026-09-27T10:09:00Z'),
        approval(2, '2026-09-27T10:01:00Z', '2026-09-27T10:02:00Z'),
      ],
      retirements: [retirement(3, '2026-09-26T10:00:00Z')],
      recommendations: [rec(4, '2026-09-20T10:00:00Z')],
    });
    expect(sortItems(items).map((i) => i.key)).toEqual(['approval:2', 'approval:1', 'advisor:4', 'retire:3']);
  });
});

function verdict(over: Partial<TriageVerdict> & Pick<TriageVerdict, 'id' | 'kind' | 'ref'>): TriageVerdict {
  return {
    runId: 1,
    class: '',
    itemKey: '',
    title: '',
    value: 'accept',
    reason: 'because',
    payload: null,
    prior: null,
    state: 'suggested',
    createdAt: '2026-10-05T09:00:00Z',
    decidedAt: null,
    projectId: null,
    ...over,
  };
}

describe('attachSuggestions', () => {
  const items = toItems({
    recommendations: [rec(11, '2026-09-26T10:00:00Z'), rec(12, '2026-09-26T11:00:00Z')],
    retirements: [retirement(6, '2026-09-22T10:00:00Z')],
    proposals: [proposal(4, '2026-09-26T10:00:00Z')],
  });
  const byKey = (out: InboxItem[], key: string): InboxItem => out.find((i) => i.key === key) as InboxItem;

  it('matches an advisor recommendation by id and leaves the others unchanged', () => {
    const out = attachSuggestions(items, [verdict({ id: 1, kind: 'advisor', ref: '12', value: 'dismiss' })]);
    expect(byKey(out, 'advisor:12').suggestion).toEqual({
      verdictIds: [1],
      value: 'dismiss',
      reason: 'because',
      sample: false,
    });
    expect(byKey(out, 'advisor:11').suggestion).toBeUndefined();
    expect(byKey(out, 'advisor:11')).toBe(items.find((i) => i.key === 'advisor:11'));
  });

  it('matches an advisor recommendation and carries the fix-card', () => {
    const out = attachSuggestions(items, [
      verdict({ id: 2, kind: 'advisor', ref: '11', value: 'fix-card', payload: { title: 'T', prompt: 'P' } }),
    ]);
    expect(byKey(out, 'advisor:11').suggestion?.card).toEqual({ title: 'T', prompt: 'P' });
  });

  it('matches a retirement proposal by id', () => {
    const out = attachSuggestions(items, [verdict({ id: 3, kind: 'retire', ref: '6', value: 'keep' })]);
    expect(byKey(out, 'retire:6').suggestion?.value).toBe('keep');
  });

  it('does not cross kinds: a lesson or classifier verdict never lands on an item with the same id', () => {
    const out = attachSuggestions(items, [
      verdict({ id: 4, kind: 'lesson', ref: '11' }),
      verdict({ id: 5, kind: 'classifier', ref: '6' }),
    ]);
    expect(byKey(out, 'advisor:11').suggestion).toBeUndefined();
    expect(byKey(out, 'retire:6').suggestion).toBeUndefined();
  });

  it('attaches nothing for verdicts that are no longer open', () => {
    const out = attachSuggestions(items, [
      verdict({ id: 7, kind: 'advisor', ref: '11', state: 'stale' }),
      verdict({ id: 8, kind: 'advisor', ref: '12', state: 'applied' }),
    ]);
    expect(out.every((i) => i.suggestion === undefined)).toBe(true);
  });
});

describe('labels', () => {
  const now = Date.parse('2026-09-27T12:00:00Z');
  it('formats ages and countdowns', () => {
    expect(ageLabel('2026-09-27T11:59:18Z', now)).toBe('42 s');
    expect(ageLabel('2026-09-27T10:00:00Z', now)).toBe('2 h');
    expect(ageLabel('2026-09-26T11:00:00Z', now)).toBe('1 d');
    expect(expiresInLabel('2026-09-27T12:01:18Z', now)).toBe('1:18');
    expect(expiresInLabel('2026-09-27T11:00:00Z', now)).toBe('expired');
  });
});
