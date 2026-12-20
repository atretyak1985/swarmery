// The list's grouped-and-merged presentation (plan 097 phase 2, mockup
// needs-you.html): what a blocking row says it blocks, and how the Can-wait
// section folds repeating advisor findings into one entry.

import { plural, t } from '@lingui/core/macro';
import type { Epic, EpicPhase, NeedsYouItem, Recommendation } from '../api/types';
import type { InboxItem } from './canwait/laterModel';

/** The phase actions a blocking row runs itself, no round trip through the
 *  phase page — same set PhaseNextStep already offers from the card. */
export const LAND_STEPS: ReadonlySet<string> = new Set(['push-pr', 'open-pr', 'close-phase', 'merge-pr']);

/** The row's impact line: red when it stops a phase other phases wait on, grey
 *  otherwise, '' when there is nothing to say. */
export interface ImpactLine {
  text: string;
  alarm: boolean;
}

const NO_IMPACT: ImpactLine = { text: '', alarm: false };

/**
 * Every phase, fleet-wide, that depends — directly or through another phase —
 * on `phaseId`, inside the one epic that owns it. Phases outside that epic
 * never depend on it (dependsOn is epic-local), so only its own phases matter.
 */
function dependentCount(epic: Epic, phaseId: number): number {
  const dependents = new Map<number, number[]>();
  for (const p of epic.phases) {
    for (const dep of p.dependsOn) dependents.set(dep, [...(dependents.get(dep) ?? []), p.id]);
  }
  const seen = new Set<number>();
  const stack = [...(dependents.get(phaseId) ?? [])];
  while (stack.length > 0) {
    const id = stack.pop();
    if (id === undefined || seen.has(id)) continue;
    seen.add(id);
    stack.push(...(dependents.get(id) ?? []));
  }
  return seen.size;
}

/**
 * `impactLine(item, epics)`: a phase an open decision holds names how many
 * other phases wait on it (transitively, via the epic DTO Plans already
 * fetches); a phase whose only step left is landing says so quietly; anything
 * else has no impact of its own to report.
 */
export function impactLine(item: NeedsYouItem, epics: readonly Epic[]): ImpactLine {
  if (item.kind !== 'phase' || item.phase === undefined || item.state === undefined) return NO_IMPACT;
  const { blocker, next } = item.state;
  if (blocker.code === 'decision-open') {
    const epic = epics.find((e) => e.externalId === item.phase?.planExternalId);
    const n = epic === undefined ? 0 : dependentCount(epic, item.phase.phaseId);
    return n > 0
      ? { text: t`the phase is stopped · blocks ${plural(n, { one: '# phase', other: '# phases' })}`, alarm: true }
      : { text: t`the phase is stopped`, alarm: true };
  }
  if (next !== null && next !== undefined && LAND_STEPS.has(next.id)) {
    return { text: t`all green — waits only on you`, alarm: false };
  }
  return NO_IMPACT;
}

/** A merge-only phase row: the card's own push-and-PR action belongs on the
 *  row too, run from there without opening the card. Whether that button is
 *  enabled is the card's own rule (R1-1, needsYouListModel.isQuickLandable's
 *  caller reads `item.state?.next?.enabled` for that, same as the card). */
export function isQuickLandable(item: NeedsYouItem): boolean {
  const id = item.kind === 'phase' ? item.state?.next?.id : undefined;
  return id === 'push-pr' || id === 'open-pr';
}

/**
 * `unblockedPhases(epic, phaseId)`: the phases, in this epic, whose own
 * `dependsOn` directly names `phaseId` — what the decision card's unblock
 * sentence names as starting once the answer lands and the phase merges
 * (D-3: the epic DTO's `dependsOn`, no new endpoint). Sorted by `seq`, the
 * order the sentence reads them in.
 */
export function unblockedPhases(epic: Epic, phaseId: number): EpicPhase[] {
  return epic.phases.filter((p) => p.dependsOn.includes(phaseId)).sort((a, b) => a.seq - b.seq);
}

/** The row's kind pill: a phase an open decision holds and a failed session are
 *  red, a phase whose only step is landing is blue, everything else the brand
 *  colour — the mockup's three-colour scheme generalised over every kind. */
export type RowTone = 'red' | 'blue' | 'brand';

export function rowTone(item: NeedsYouItem): RowTone {
  if (item.kind === 'failed') return 'red';
  if (item.kind !== 'phase') return 'brand';
  const blocker = item.state?.blocker;
  const nextId = item.state?.next?.id;
  if (blocker?.code === 'decision-open') return 'red';
  if (nextId !== undefined && LAND_STEPS.has(nextId)) return 'blue';
  return 'brand';
}

/** The row's outlined kind pill (mockup list column): what kind of thing waits,
 *  in one word, in the row's tone. A card's eyebrow carries the same pill. */
export interface KindPill {
  label: string;
  tone: RowTone;
}

export function kindPill(item: NeedsYouItem): KindPill {
  const tone = rowTone(item);
  switch (item.kind) {
    case 'phase':
      return {
        label: tone === 'red' ? t`decision` : tone === 'blue' ? t`merge` : t`phase`,
        tone,
      };
    case 'question':
      return { label: t`question`, tone };
    case 'approval':
      return { label: t`permission`, tone };
    case 'failed':
      return { label: t`failure`, tone };
    case 'stalled_phase':
      return { label: t`stalled`, tone };
    case 'awaiting_reply':
      return { label: t`reply`, tone };
    case 'prod_deploy_local':
      return { label: t`deploy`, tone };
    case 'worktree_cleanup':
      return { label: t`cleanup`, tone };
  }
}

/** One advisor-finding entry inside a merged repeat. */
export interface MergedRepeatEntry {
  name: string;
  n: number;
}

/** A run of advisor findings sharing one rule, folded into a single row. */
export interface MergedRepeat {
  key: string;
  kind: 'advisor-merged';
  title: string;
  summary: string;
  entries: readonly MergedRepeatEntry[];
}

/** A row the Can-wait section can show: an ordinary item or a merged repeat. */
export type LaterRow = InboxItem | MergedRepeat;

export function isMergedRepeat(row: LaterRow): row is MergedRepeat {
  return row.kind === 'advisor-merged';
}

/** The evidence passthrough's occurrence count; 1 when the shape is unknown, so
 *  a finding with no count still shows up as one, not zero. */
function occurrences(r: Recommendation): number {
  const evidence = r.evidence as { count?: unknown } | null;
  const n = evidence?.count;
  return typeof n === 'number' && Number.isFinite(n) ? n : 1;
}

function groupByRule(later: readonly InboxItem[]): Map<string, InboxItem[]> {
  const byRule = new Map<string, InboxItem[]>();
  for (const it of later) {
    if (it.kind !== 'advisor') continue;
    const list = byRule.get(it.raw.rule);
    if (list === undefined) byRule.set(it.raw.rule, [it]);
    else list.push(it);
  }
  return byRule;
}

/**
 * The rule names `mergeRepeats` folds into one row (2 or more occurrences) —
 * lets the page resolve an old per-finding key (`?item=`, j/k) to its merged
 * row instead of a finding that is no longer rendered on its own (R1-2).
 */
export function mergedRules(later: readonly InboxItem[]): ReadonlySet<string> {
  const byRule = groupByRule(later);
  return new Set([...byRule].filter(([, items]) => items.length >= 2).map(([rule]) => rule));
}

/**
 * `mergeRepeats(laterItems)`: advisor findings that share a rule (the same kind
 * of recurring error, e.g. T1) fold into one entry — a heading with the type
 * count and the total, one line per original finding and its own count — so
 * 214 repeats of the same handful of errors no longer read as 214 separate
 * decisions. A rule seen once stays its own row; every other kind passes
 * through untouched.
 */
export function mergeRepeats(later: readonly InboxItem[]): readonly LaterRow[] {
  const byRule = groupByRule(later);

  const merged = new Map<string, MergedRepeat>();
  for (const [rule, items] of byRule) {
    if (items.length < 2) continue;
    const entries = items
      .map((it) => ({ name: it.title, n: it.kind === 'advisor' ? occurrences(it.raw) : 1 }))
      .sort((a, b) => b.n - a.n);
    const total = entries.reduce((sum, e) => sum + e.n, 0);
    merged.set(rule, {
      key: `advisor-merged:${rule}`,
      kind: 'advisor-merged',
      title: t`Repeating tool errors`,
      summary: `${String(plural(entries.length, { one: '# type', other: '# types' }))} · ${String(plural(total, { one: '# time', other: '# times' }))} · ${t`advisor noticed`}`,
      entries,
    });
  }

  const seen = new Set<string>();
  const out: LaterRow[] = [];
  for (const it of later) {
    if (it.kind === 'advisor') {
      const rule = it.raw.rule;
      const one = merged.get(rule);
      if (one !== undefined) {
        if (seen.has(rule)) continue;
        seen.add(rule);
        out.push(one);
        continue;
      }
    }
    out.push(it);
  }
  return out;
}
