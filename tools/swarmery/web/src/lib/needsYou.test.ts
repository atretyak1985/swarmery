// Pure "Needs you" helpers (lib/needsYou.ts). No DOM.
// web/tsconfig.json EXCLUDES *.test.ts, so treat the casts as documentation.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/lib/needsYou.test.ts`.

import { describe, expect, it } from 'vitest';
import type { NeedsYouItem, NeedsYouKind, PhaseState, PhaseStateCode } from '../api/types';
import {
  dismissKey,
  filterItems,
  groupItems,
  phaseHeldByDecision,
  itemGlyph,
  itemKicker,
  itemPreview,
  itemTitle,
  kindLabel,
  oldestFirst,
  phaseAnswerableHere,
  phaseItemHref,
  phaseReason,
  phaseWaits,
  REPLY_QUOTE_MAX,
  replyPrefix,
  replyWithOption,
  stripPhasePrefix,
  visibleItems,
} from './needsYou';

function item(patch: Partial<NeedsYouItem> = {}): NeedsYouItem {
  return {
    kind: 'awaiting_reply',
    sessionId: 7,
    sessionUuid: 'u-7',
    sessionName: 'orders refactor',
    projectSlug: 'shop',
    requestId: null,
    toolName: '',
    preview: 'Should I keep the old endpoint?',
    question: 'Should I keep the old endpoint or remove it?',
    asksQuestion: true,
    blockingSince: '2026-10-06T10:00:00Z',
    blockingSeconds: 120,
    termFocusUrl: null,
    suggestion: null,
    ...patch,
  };
}

describe('replyPrefix', () => {
  it('quotes the question under the session name and leaves a blank line for the reply', () => {
    expect(replyPrefix(item())).toBe('[orders refactor] Re: Should I keep the old endpoint or remove it?\n\n');
  });

  it('prefers the suggestion question over the raw paragraph', () => {
    const entry = item({ suggestion: { question: 'Keep the old endpoint?', options: ['keep', 'remove'], recommended: 'keep' } });
    expect(replyPrefix(entry)).toBe('[orders refactor] Re: Keep the old endpoint?\n\n');
  });

  it('falls back to the raw question when the suggestion question is empty', () => {
    const entry = item({ suggestion: { question: '', options: [], recommended: '' } });
    expect(replyPrefix(entry)).toContain('Re: Should I keep the old endpoint or remove it?');
  });

  it('falls back to the preview when there is no question at all', () => {
    expect(replyPrefix(item({ question: '' }))).toBe('[orders refactor] Re: Should I keep the old endpoint?\n\n');
  });

  it('trims and clips the quoted question to 300 characters', () => {
    const long = `  ${'x'.repeat(REPLY_QUOTE_MAX + 50)}  `;
    const out = replyPrefix(item({ question: long }));
    expect(REPLY_QUOTE_MAX).toBe(300);
    expect(out).toBe(`[orders refactor] Re: ${'x'.repeat(300)}\n\n`);
  });

  it('appends an option after the prefix', () => {
    expect(replyWithOption(item(), 'remove it')).toBe(
      '[orders refactor] Re: Should I keep the old endpoint or remove it?\n\nremove it',
    );
  });
});

describe('kindLabel', () => {
  it('names every kind as a word (artboard 3b)', () => {
    const cases: [NeedsYouKind, string][] = [
      ['approval', 'Permission'],
      ['question', 'Question'],
      ['phase', 'Phase'],
      ['prod_deploy_local', 'Confirm in terminal'],
      ['awaiting_reply', 'Awaiting reply'],
      ['failed', 'Session failed'],
      ['stalled_phase', 'Phase stalled'],
      ['worktree_cleanup', 'Worktree cleanup'],
    ];
    for (const [k, label] of cases) expect(kindLabel(k), k).toBe(label);
  });
});

const PHASE = { taskId: 7, planExternalId: 'p', planTitle: 'Orders', phaseId: 4, seq: 3, name: 'Rollout' };

function state(code: PhaseStateCode, enabled = true): PhaseState {
  return {
    blocker: { code },
    next: { id: 'merge-pr', enabled },
    others: [],
    story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
    checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
  };
}

function phaseItem(code: PhaseStateCode, patch: Partial<NeedsYouItem> = {}): NeedsYouItem {
  return item({
    kind: 'phase',
    sessionId: 0,
    sessionName: 'Orders · Phase 3: Rollout',
    preview: 'English reason from the daemon',
    phase: PHASE,
    state: state(code),
    ...patch,
  });
}

describe('phase items', () => {
  it('say the reason from the blocker code, not the daemon preview', () => {
    const cases: [PhaseStateCode, string][] = [
      ['decision-open', 'A decision waits for your answer'],
      ['verify-failed', 'Verification failed — retry the phase'],
      ['branch-conflict', 'The run branch stands in the way of a retry'],
      ['already-landed', 'Already on the default branch — close the phase'],
      ['not-pushed', 'Only the landing is left — push and open a PR'],
      ['pr-open', 'The PR is open — merge it'],
      ['manual-open', 'Only hand checks are left'],
      ['deps', 'Waits on you in the phase'],
    ];
    for (const [code, reason] of cases) {
      expect(phaseReason(phaseItem(code)), code).toBe(reason);
      expect(itemKicker(phaseItem(code)), code).toBe(reason);
      expect(itemPreview(phaseItem(code)), code).toBe(reason);
    }
    expect(phaseReason(item())).toBe('');
    expect(itemKicker(item())).toBe('Awaiting reply');
  });

  it('are titled plan · phase N — name', () => {
    expect(itemTitle(phaseItem('pr-open'))).toBe('Orders · phase 3 — Rollout');
    expect(itemTitle(phaseItem('pr-open', { phase: { ...PHASE, planTitle: '', name: 'Phase 3 — Rollout' } }))).toBe(
      'phase 3 — Rollout',
    );
  });

  // The card's «open phase →» opens the phase on the tab that holds the action:
  // every decision and landing step lives in the state block that heads Story; a
  // hand check opens on Criteria.
  it('link to the phase tab that holds the action', () => {
    const decision = (source: string): NeedsYouItem =>
      phaseItem('decision-open', {
        state: { ...state('decision-open'), blocker: { code: 'decision-open', params: { decisionId: 'D-1', source } } },
      });
    expect(phaseItemHref(decision('stop'))).toBe('/p/shop/plans/p/phase/3');
    expect(phaseItemHref(decision('review'))).toBe('/p/shop/plans/p/phase/3');
    expect(phaseItemHref(decision('plan'))).toBe('/p/shop/plans/p/phase/3');
    for (const code of ['pr-open', 'not-pushed', 'already-landed', 'branch-conflict'] as const) {
      expect(phaseItemHref(phaseItem(code)), code).toBe('/p/shop/plans/p/phase/3');
    }
    expect(phaseItemHref(phaseItem('manual-open'))).toBe('/p/shop/plans/p/phase/3/criteria');
    expect(phaseItemHref(phaseItem('verify-failed'))).toBe('/p/shop/plans/p/phase/3');
    expect(phaseItemHref(phaseItem('pr-open'))).not.toContain('needs-you');
    expect(phaseItemHref(phaseItem('pr-open', { phase: { ...PHASE, planExternalId: '' } }))).toBeNull();
    expect(phaseItemHref(item({ kind: 'stalled_phase', phase: PHASE }))).toBeNull();
  });

  // What the Needs you card finishes itself: a decision with options to pick, and
  // the landing steps it runs. Everything else is finished elsewhere.
  it('are answerable here for a decision with options and a push / PR / close', () => {
    const withNext = (code: PhaseStateCode, next: PhaseState['next'], params?: Record<string, unknown>): NeedsYouItem =>
      phaseItem(code, { state: { ...state(code), blocker: params === undefined ? { code } : { code, params }, next } });
    const options = [{ id: 'a' }, { id: 'b' }];
    expect(phaseAnswerableHere(withNext('decision-open', { id: 'answer-decision', enabled: true, options }, { decisionId: 'D-1' }))).toBe(true);
    // A plan decision carries no options: it is taken on its planning turn.
    expect(phaseAnswerableHere(withNext('decision-open', { id: 'answer-decision', enabled: true, options: [] }, { decisionId: 'D-2' }))).toBe(false);
    expect(phaseAnswerableHere(withNext('decision-open', { id: 'answer-decision', enabled: true, options }))).toBe(false);
    for (const id of ['push-pr', 'open-pr', 'close-phase'] as const) {
      expect(phaseAnswerableHere(withNext('not-pushed', { id, enabled: true })), id).toBe(true);
    }
    for (const id of ['merge-pr', 'manual-tick', 'retry', 'restore-access', 'wait'] as const) {
      expect(phaseAnswerableHere(withNext('pr-open', { id, enabled: true })), id).toBe(false);
    }
    expect(phaseAnswerableHere(withNext('done', null))).toBe(false);
    expect(phaseAnswerableHere(item({ kind: 'approval' }))).toBe(false);
  });

  it('say the PR checks failed when the action is return-ci, not "merge it"', () => {
    const red = phaseItem('pr-open', { state: { ...state('pr-open'), blocker: { code: 'pr-open', params: { ci: 'failure' } }, next: { id: 'return-ci', enabled: true } } });
    expect(phaseReason(red)).toBe("The PR's checks failed — return it to the agent");
    expect(phaseReason(phaseItem('pr-open'))).toBe('The PR is open — merge it');
  });

  it('keep red for a phase an open decision holds alone', () => {
    const codes: PhaseStateCode[] = ['decision-open', 'verify-failed', 'pr-open', 'manual-open'];
    expect(codes.filter((c) => phaseHeldByDecision(phaseItem(c)))).toEqual(['decision-open']);
    expect(phaseHeldByDecision(item({ kind: 'approval' }))).toBe(false);
  });

  it('take their glyph from the blocker', () => {
    expect(itemGlyph(phaseItem('decision-open'))).toBe('guard');
    expect(itemGlyph(phaseItem('manual-open'))).toBe('manual');
    expect(itemGlyph(phaseItem('verify-failed'))).toBe('failed');
    expect(itemGlyph(phaseItem('pr-open'))).toBe('pending');
    expect(itemGlyph(item({ kind: 'approval' }))).toBe('permission');
  });

  it('wait only when their action is disabled', () => {
    expect(phaseWaits(phaseItem('pr-open', { state: state('pr-open', false) }))).toBe(true);
    expect(phaseWaits(phaseItem('pr-open'))).toBe(false);
    expect(phaseWaits(item())).toBe(false);
  });
});

describe('itemTitle', () => {
  it('removes a doubled prefix the phase name carries itself', () => {
    const entry = item({
      kind: 'stalled_phase',
      sessionName: 'Orders · Phase 3: Phase 3 — Rollout',
      phase: { ...PHASE, name: 'Phase 3 — Phase 3 — Rollout' },
    });
    expect(itemTitle(entry)).toBe('Rollout');
    expect(stripPhasePrefix('Phase 3: Rollout')).toBe('Rollout');
    expect(stripPhasePrefix('phase 12 - Rollout')).toBe('Rollout');
  });

  it('never empties a name that is only a prefix', () => {
    expect(stripPhasePrefix('Phase 3 —')).toBe('Phase 3 —');
  });

  it('falls back to the session name tail when the phase block is missing', () => {
    const entry = item({ kind: 'stalled_phase', sessionName: 'Orders · Phase 4: Sync', phase: undefined });
    expect(itemTitle(entry)).toBe('Sync');
    expect(itemTitle(item({ kind: 'stalled_phase', sessionName: 'nightly' }))).toBe('nightly');
  });

  it('names a session kind by its session, even when it stalls a phase', () => {
    expect(itemTitle(item({ kind: 'approval', sessionName: 'verifier of sync', phase: PHASE }))).toBe('verifier of sync');
    expect(itemTitle(item({ kind: 'awaiting_reply' }))).toBe('orders refactor');
  });
});

describe('itemPreview', () => {
  it('keeps the queue preview for every kind but a phase', () => {
    expect(itemPreview(item())).toBe('Should I keep the old endpoint?');
    expect(itemPreview(item({ kind: 'stalled_phase', preview: 'no turns' }))).toBe('no turns');
  });
});

describe('groupItems', () => {
  it('puts what is finished elsewhere in its own group and leaves an empty group out', () => {
    const kinds: NeedsYouKind[] = ['phase', 'approval', 'failed', 'question'];
    const groups = groupItems(kinds.map((kind) => item({ kind })));
    expect(groups.map((g) => [g.id, g.items.map((i) => i.kind)])).toEqual([
      ['decide', ['approval', 'question']],
      ['open', ['phase', 'failed']],
    ]);
    expect(groupItems([item({ kind: 'approval' })]).map((g) => g.id)).toEqual(['decide']);
  });

  it('puts a phase the card finishes in Decide here, the rest in Open & tick by hand', () => {
    const push = phaseItem('not-pushed', { sessionName: 'push', state: { ...state('not-pushed'), next: { id: 'push-pr', enabled: true } } });
    const merge = phaseItem('pr-open', { sessionName: 'merge' });
    const groups = groupItems([merge, push]);
    expect(groups.map((g) => [g.id, g.items.map((i) => i.sessionName)])).toEqual([
      ['decide', ['push']],
      ['open', ['merge']],
    ]);
  });
});

describe('filterItems', () => {
  it('matches the title or the summary, whatever the case', () => {
    const items = [item({ sessionName: 'Rate limiter', preview: '' }), item({ sessionName: 'x', preview: 'DROP columns' })];
    expect(filterItems(items, 'rate')).toHaveLength(1);
    expect(filterItems(items, 'drop')).toHaveLength(1);
    expect(filterItems(items, '  ')).toHaveLength(2);
  });

  it('matches the row title and the reason of a phase', () => {
    const entry = phaseItem('pr-open', { sessionName: 'Orders · Phase 3: x', preview: '' });
    expect(filterItems([entry], 'rollout')).toHaveLength(1);
    expect(filterItems([entry], 'merge it')).toHaveLength(1);
  });
});

describe('dismissKey', () => {
  it('is kind:sessionId:blockingSince', () => {
    expect(dismissKey(item())).toBe('awaiting_reply:7:2026-10-06T10:00:00Z');
  });

  it('changes when the same session blocks again', () => {
    expect(dismissKey(item({ blockingSince: '2026-10-06T11:00:00Z' }))).not.toBe(dismissKey(item()));
  });

  it('keys a worktree_cleanup item by its proposal: two repositories proposed in one run stay apart', () => {
    const cleanup = (id: number): NeedsYouItem =>
      item({
        kind: 'worktree_cleanup',
        sessionId: 0,
        cleanup: { id, repoRoot: `/work/r${String(id)}`, candidates: [], withoutProof: 0 },
      });
    expect(dismissKey(cleanup(3))).toBe('worktree_cleanup:cleanup-3:2026-10-06T10:00:00Z');
    expect(dismissKey(cleanup(3))).not.toBe(dismissKey(cleanup(4)));
  });
});

describe('visibleItems / oldestFirst', () => {
  it('drops dismissed episodes only', () => {
    const a = item();
    const b = item({ blockingSince: '2026-10-06T11:00:00Z' });
    expect(visibleItems([a, b], new Set([dismissKey(a)]))).toEqual([b]);
  });

  it('sorts the oldest blocker first and keeps same-instant order', () => {
    const newer = item({ sessionId: 1, blockingSince: '2026-10-06T11:00:00Z' });
    const older = item({ sessionId: 2, blockingSince: '2026-10-06T09:00:00Z' });
    const tieA = item({ sessionId: 3, kind: 'approval', blockingSince: '2026-10-06T10:00:00Z' });
    const tieB = item({ sessionId: 4, kind: 'failed', blockingSince: '2026-10-06T10:00:00Z' });
    expect(oldestFirst([newer, tieA, tieB, older]).map((i) => i.sessionId)).toEqual([2, 3, 4, 1]);
  });

  it('puts a phase whose action waits after everything else, however old', () => {
    const waiting = phaseItem('pr-open', { sessionId: 9, state: state('pr-open', false), blockingSince: '2026-10-01T00:00:00Z' });
    const newer = item({ sessionId: 1, blockingSince: '2026-10-06T11:00:00Z' });
    const older = item({ sessionId: 2, blockingSince: '2026-10-06T09:00:00Z' });
    expect(oldestFirst([waiting, newer, older]).map((i) => i.sessionId)).toEqual([2, 1, 9]);
  });
});
