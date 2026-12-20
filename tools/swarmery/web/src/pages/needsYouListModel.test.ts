// needsYouListModel (plan 097 phase 2). The claims:
//
//   1. impactLine counts phases that transitively depend on an open decision's
//      phase, and says nothing alarming once the only step left is landing.
//   2. mergeRepeats folds advisor findings sharing a rule into one entry with a
//      type/total summary and one line per finding; a rule seen once stays its
//      own row, and every other kind passes through untouched.

import { describe, expect, it } from 'vitest';
import '../i18n';
import type { Epic, NeedsYouItem, Recommendation } from '../api/types';
import type { InboxItem } from './canwait/laterModel';
import {
  impactLine,
  isMergedRepeat,
  isQuickLandable,
  mergedRules,
  mergeRepeats,
  rowTone,
  unblockedPhases,
} from './needsYouListModel';

const NOW = Date.now();
const iso = (offsetMin: number): string => new Date(NOW + offsetMin * 60_000).toISOString();

const PHASE = { taskId: 7, planExternalId: 'p', planTitle: 'Plan', phaseId: 4, seq: 4, name: 'Rollout' };

function phaseItem(patch: Partial<NeedsYouItem> = {}): NeedsYouItem {
  return {
    kind: 'phase',
    sessionId: 0,
    sessionUuid: '',
    sessionName: 'Plan · Phase 4: Rollout',
    projectSlug: 'shop',
    requestId: null,
    toolName: '',
    preview: '',
    question: '',
    asksQuestion: false,
    blockingSince: iso(-60),
    blockingSeconds: 3600,
    termFocusUrl: null,
    suggestion: null,
    phase: PHASE,
    state: {
      blocker: { code: 'decision-open', params: { decisionId: 'D-1' } },
      next: { id: 'answer-decision', enabled: true, options: [{ id: 'a', label: 'A' }] },
      others: [],
      story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
      checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    },
    ...patch,
  };
}

function epicWith(phases: { id: number; dependsOn: number[] }[]): Epic {
  return {
    taskId: 7,
    externalId: 'p',
    projectId: 1,
    projectSlug: 'shop',
    title: 'Plan',
    status: 'active',
    startedAt: null,
    planDir: 'specs/001-plan',
    hasSummary: false,
    hasSpec: false,
    spec: null,
    phases: phases.map((p) => ({
      id: p.id,
      seq: p.id,
      name: `Phase ${String(p.id)}`,
      docPath: '',
      docRelPath: '',
      dependsOn: p.dependsOn,
      checkboxesDone: 0,
      checkboxesTotal: 1,
      landOpen: 0,
      runBranch: '',
      manualOpen: 0,
      docStatus: null,
      docUpdatedAt: null,
      completionReport: null,
      activatedAt: null,
      boardTaskExternalId: null,
    })),
    rollup: {} as Epic['rollup'],
    planRun: null,
    cardExternalId: null,
    linkedSessions: [],
  } as unknown as Epic;
}

describe('impactLine', () => {
  it('counts phases 5, 6 and 7 depending (transitively) on phase 4 as "blocks 3 phases"', () => {
    const epic = epicWith([
      { id: 4, dependsOn: [] },
      { id: 5, dependsOn: [4] },
      { id: 6, dependsOn: [5] },
      { id: 7, dependsOn: [5] },
      { id: 8, dependsOn: [] }, // unrelated — never counted
    ]);
    const line = impactLine(phaseItem(), [epic]);
    expect(line.alarm).toBe(true);
    expect(line.text).toContain('3 phases');
  });

  it('says only that the phase is stopped when nothing depends on it', () => {
    const epic = epicWith([{ id: 4, dependsOn: [] }]);
    const line = impactLine(phaseItem(), [epic]);
    expect(line.alarm).toBe(true);
    expect(line.text).not.toMatch(/\d/);
  });

  it('is calm (no alarm) once the only step left is landing', () => {
    const item = phaseItem({
      state: {
        blocker: { code: 'not-pushed', params: { branch: 'swarm/phase-4' } },
        next: { id: 'push-pr', enabled: true },
        others: [],
        story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
        checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
      },
    });
    const line = impactLine(item, []);
    expect(line.alarm).toBe(false);
    expect(line.text).not.toBe('');
  });

  it('has nothing to say for a kind that is not a phase', () => {
    const item: NeedsYouItem = {
      kind: 'approval',
      sessionId: 1,
      sessionUuid: 'u',
      sessionName: 's',
      projectSlug: 'shop',
      requestId: 1,
      toolName: 'Bash',
      preview: '',
      question: '',
      asksQuestion: false,
      blockingSince: iso(-5),
      blockingSeconds: 300,
      termFocusUrl: null,
      suggestion: null,
    };
    expect(impactLine(item, [])).toEqual({ text: '', alarm: false });
  });
});

describe('rowTone / isQuickLandable', () => {
  it('is red for a phase an open decision holds', () => {
    expect(rowTone(phaseItem())).toBe('red');
  });

  it('is blue, and quick-landable, for a phase only waiting on push + PR', () => {
    const item = phaseItem({
      state: {
        blocker: { code: 'not-pushed', params: {} },
        next: { id: 'push-pr', enabled: true },
        others: [],
        story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
        checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
      },
    });
    expect(rowTone(item)).toBe('blue');
    expect(isQuickLandable(item)).toBe(true);
  });

  it('is brand for everything else, and never quick-landable', () => {
    const item = phaseItem({
      state: {
        blocker: { code: 'manual-open', params: {} },
        next: { id: 'manual-tick', enabled: true },
        others: [],
        story: { runOutcome: '', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 0, agentMessage: null, guardBlocks: 0, runs: 1 },
        checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
      },
    });
    expect(rowTone(item)).toBe('brand');
    expect(isQuickLandable(item)).toBe(false);
  });
});

describe('unblockedPhases', () => {
  it('lists only the phases naming phaseId directly in dependsOn, by seq', () => {
    const epic = epicWith([
      { id: 4, dependsOn: [] },
      { id: 7, dependsOn: [4] },
      { id: 6, dependsOn: [4] },
      { id: 5, dependsOn: [6] }, // depends on 6, not 4 directly — not listed
      { id: 8, dependsOn: [] },
    ]);
    expect(unblockedPhases(epic, 4).map((p) => p.seq)).toEqual([6, 7]);
  });

  it('is empty when nothing depends on the phase', () => {
    const epic = epicWith([{ id: 4, dependsOn: [] }]);
    expect(unblockedPhases(epic, 4)).toEqual([]);
  });
});

function rec(patch: Partial<Recommendation>): Recommendation {
  return {
    id: 1,
    rule: 'T1',
    target_kind: 'tool',
    target: 'Bash',
    title: 'Bash: exit 1',
    detail: '',
    evidence: { count: 1 },
    baseline: null,
    status: 'proposed',
    created_at: iso(-60),
    updated_at: iso(-60),
    ...patch,
  } as Recommendation;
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

describe('mergeRepeats', () => {
  it('merges six T1 findings into one entry totalling 214', () => {
    const counts = [71, 52, 38, 24, 17, 12];
    const items = counts.map((n, i) => advisorItem(rec({ id: i + 1, title: `Error ${String(i)}`, evidence: { count: n } })));
    const merged = mergeRepeats(items);
    expect(merged).toHaveLength(1);
    const [only] = merged;
    if (only === undefined || !isMergedRepeat(only)) throw new Error('expected a merged repeat');
    expect(only.entries).toHaveLength(6);
    expect(only.entries.reduce((sum, e) => sum + e.n, 0)).toBe(214);
    expect(only.summary).toContain('214');
  });

  it('leaves a rule seen once as its own row, and other kinds untouched', () => {
    const single = advisorItem(rec({ id: 9, rule: 'R2' }));
    const other: InboxItem = {
      key: 'proposal:1',
      kind: 'proposal',
      title: 'Change to agent',
      context: 'agents/x.md',
      ageIso: iso(-10),
      urgent: false,
      raw: {} as never,
    };
    const merged = mergeRepeats([single, other]);
    expect(merged).toEqual([single, other]);
    expect(merged.every((r) => !isMergedRepeat(r))).toBe(true);
  });
});

describe('mergedRules (R1-2)', () => {
  it('names a rule folded into one row, not a rule seen once', () => {
    const counts = [71, 52];
    const merged = counts.map((n, i) => advisorItem(rec({ id: i + 1, rule: 'T1', evidence: { count: n } })));
    const single = advisorItem(rec({ id: 9, rule: 'R2' }));
    expect(mergedRules([...merged, single])).toEqual(new Set(['T1']));
  });
});
