// The classifier's label queue model — pure, no React. Moved here from the
// Inbox with the queue itself: answers the local model gave, waiting for the
// operator to check them on Learning → Classifier.
//
// Questions are grouped per session (they are answered together), and the
// triage agent's open verdicts (`suggested` / `sample`) land on the group that
// holds their decision: a classifier verdict's `ref` is a decision id.

import { plural } from '@lingui/core/macro';
import type { QueueItem } from '../../api/decisions';
import type { TriageVerdict } from '../../api/triage';

/** What the triage agent left on a group. */
export interface ClassifierSuggestion {
  verdictIds: number[];
  /** Audit sample: the agent's label is shown, the operator still answers. */
  sample: boolean;
  /** decision id → the agent's answer. */
  answers: Record<number, string>;
}

/** One session's questions, answered together. */
export interface ClassifierGroup {
  /** Stable across refetches: `classifier:<session uuid>`. */
  key: string;
  sessionUuid: string;
  title: string;
  /** "2 questions · grouped". */
  context: string;
  /** The oldest question dates the group. */
  ageIso: string;
  questions: readonly QueueItem[];
  suggestion?: ClassifierSuggestion;
}

/** One group per session, in the queue's first-seen order. */
export function groupClassifier(queue: readonly QueueItem[]): ClassifierGroup[] {
  const bySession = new Map<string, QueueItem[]>();
  for (const q of queue) {
    const list = bySession.get(q.sessionUuid);
    if (list === undefined) bySession.set(q.sessionUuid, [q]);
    else list.push(q);
  }
  return [...bySession.entries()].map(([uuid, group]) => {
    const sessionTitle = group[0]?.sessionTitle ?? '';
    return {
      key: `classifier:${uuid}`,
      sessionUuid: uuid,
      title: sessionTitle === '' ? uuid.slice(0, 8) : sessionTitle,
      context: plural(group.length, {
        one: '# question · grouped',
        few: '# questions · grouped',
        many: '# questions · grouped',
        other: '# questions · grouped',
      }),
      ageIso: group.map((q) => q.createdAt).sort()[0] ?? '',
      questions: group,
    };
  });
}

function isOpenClassifierVerdict(v: TriageVerdict): boolean {
  return v.kind === 'classifier' && (v.state === 'suggested' || v.state === 'sample');
}

/**
 * Pair the agent's open classifier verdicts with the groups that hold their
 * decision. Any other kind or state attaches nothing; a group without a verdict
 * comes back as is.
 */
export function attachClassifierSuggestions(
  groups: readonly ClassifierGroup[],
  verdicts: readonly TriageVerdict[],
): ClassifierGroup[] {
  const byRef = new Map<string, TriageVerdict[]>();
  for (const v of verdicts.filter(isOpenClassifierVerdict)) {
    const list = byRef.get(v.ref);
    if (list === undefined) byRef.set(v.ref, [v]);
    else list.push(v);
  }
  if (byRef.size === 0) return [...groups];
  return groups.map((g) => {
    const matched: TriageVerdict[] = [];
    const answers: Record<number, string> = {};
    for (const q of g.questions) {
      for (const v of byRef.get(String(q.id)) ?? []) {
        matched.push(v);
        answers[q.id] = v.value;
      }
    }
    if (matched.length === 0) return g;
    return {
      ...g,
      suggestion: { verdictIds: matched.map((v) => v.id), sample: matched.every((v) => v.state === 'sample'), answers },
    };
  });
}
