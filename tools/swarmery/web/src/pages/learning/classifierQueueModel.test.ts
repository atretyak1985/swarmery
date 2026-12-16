// @vitest-environment jsdom
//
// The classifier's label queue model (moved from the Inbox model with the queue
// itself): questions group per session, the agent's open verdicts land on the
// group that holds their decision, answers per decision.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/learning/classifierQueueModel.test.ts`.

import { describe, expect, it } from 'vitest';
import type { QueueItem } from '../../api/decisions';
import type { TriageVerdict } from '../../api/triage';
import { attachClassifierSuggestions, groupClassifier } from './classifierQueueModel';

function queue(id: number, session: string, createdAt: string): QueueItem {
  return {
    id,
    questionId: `d2.q${String(id)}`,
    subject: session,
    sessionUuid: session,
    sessionTitle: `session ${session}`,
    answer: 'feature',
    confidence: 1,
    createdAt,
    options: ['feature', 'bugfix'],
  };
}

function verdict(over: Partial<TriageVerdict> & Pick<TriageVerdict, 'id' | 'ref'>): TriageVerdict {
  return {
    runId: 1,
    kind: 'classifier',
    class: '',
    itemKey: '',
    title: '',
    value: 'feature',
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

describe('groupClassifier', () => {
  it('makes one group per session, dated by its oldest question (SC-1)', () => {
    const groups = groupClassifier([
      queue(1, 'a', '2026-09-24T10:00:00Z'),
      queue(2, 'b', '2026-09-24T11:00:00Z'),
      queue(3, 'a', '2026-09-23T10:00:00Z'),
    ]);
    expect(groups).toHaveLength(2);
    expect(groups[0]?.key).toBe('classifier:a');
    expect(groups[0]?.sessionUuid).toBe('a');
    expect(groups[0]?.title).toBe('session a');
    expect(groups[0]?.context).toBe('2 questions · grouped');
    expect(groups[0]?.ageIso).toBe('2026-09-23T10:00:00Z');
    expect(groups[0]?.questions.map((q) => q.id)).toEqual([1, 3]);
    expect(groups[0]?.suggestion).toBeUndefined();
  });

  it('titles a session without a title by its short id', () => {
    const [g] = groupClassifier([{ ...queue(1, 'abcdef1234567890', '2026-09-24T10:00:00Z'), sessionTitle: '' }]);
    expect(g?.title).toBe('abcdef12');
  });

  it('an empty queue is no group', () => {
    expect(groupClassifier([])).toEqual([]);
  });
});

describe('attachClassifierSuggestions', () => {
  const groups = groupClassifier([
    queue(20, 's1', '2026-09-26T10:00:00Z'),
    queue(21, 's1', '2026-09-26T10:00:00Z'),
    queue(30, 's2', '2026-09-26T10:00:00Z'),
  ]);
  const byKey = (out: ReturnType<typeof groupClassifier>, key: string) => out.find((g) => g.key === key);

  it('puts one suggestion on a group, answers per decision, from one matching verdict (SC-2)', () => {
    const out = attachClassifierSuggestions(groups, [
      verdict({ id: 5, ref: '21', value: 'bugfix', state: 'sample' }),
    ]);
    const s = byKey(out, 'classifier:s1')?.suggestion;
    expect(s).toMatchObject({ verdictIds: [5], sample: true, answers: { 21: 'bugfix' } });
    expect(s?.answers).not.toHaveProperty('20');
    expect(byKey(out, 'classifier:s2')?.suggestion).toBeUndefined();
  });

  it('fills answers for both decisions of a group', () => {
    const out = attachClassifierSuggestions(groups, [
      verdict({ id: 5, ref: '20', value: 'feature' }),
      verdict({ id: 6, ref: '21', value: 'bugfix' }),
    ]);
    const s = byKey(out, 'classifier:s1')?.suggestion;
    expect(s?.verdictIds).toEqual([5, 6]);
    expect(s?.answers).toEqual({ 20: 'feature', 21: 'bugfix' });
    expect(s?.sample).toBe(false);
  });

  it('ignores verdicts of other kinds and verdicts no longer open', () => {
    const out = attachClassifierSuggestions(groups, [
      verdict({ id: 7, kind: 'lesson', ref: '20' }),
      verdict({ id: 8, ref: '21', state: 'applied' }),
      verdict({ id: 9, ref: '30', state: 'stale' }),
    ]);
    expect(out.every((g) => g.suggestion === undefined)).toBe(true);
    expect(byKey(out, 'classifier:s1')).toBe(groups[0]);
  });
});
