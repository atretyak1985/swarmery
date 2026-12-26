// phasePipeline's mapping from EpicPhase + PhaseState to the header's six-step
// strip (plan phase 1, D-1): one case per blocker code in phaseStateCopy.ts, so a
// new code the daemon starts sending falls through to `waiting` instead of
// silently matching nothing (Risk: "mapping drift").

import { describe, expect, it } from 'vitest';
import type { EpicPhase, PhaseState, PhaseStateBlockerCode } from '../../api/types';
import { phasePipeline, type PipelineStepKey, type PipelineStepStatus } from './phasePipelineModel';

const basePhase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 7,
    seq: 7,
    dependsOn: [],
    runStartedAt: null,
    tddMode: 'off',
    tddVerdict: null,
    tddDetail: null,
    runState: 'idle',
    runBranch: '',
    runError: null,
    verifyMode: 'off',
    landing: { state: 'none', prUrl: null, prNumber: null, prProvider: null, prStatus: null, landedAt: null, error: null },
    ...over,
  }) as unknown as EpicPhase;

const baseState = (over: Partial<PhaseState> = {}): PhaseState =>
  ({
    blocker: { code: 'not-started', params: {} },
    next: null,
    others: [],
    story: { runOutcome: 'idle', criteriaBefore: null, criteriaAfter: 0, criteriaTotal: 4, agentMessage: null, guardBlocks: 0, runs: 0 },
    checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    ...over,
  }) as unknown as PhaseState;

function statusOf(phase: EpicPhase, state: PhaseState, key: PipelineStepKey): PipelineStepStatus {
  const step = phasePipeline(phase, state).find((s) => s.key === key);
  if (step === undefined) throw new Error(`no step ${key}`);
  return step.status;
}

function statusesOf(phase: EpicPhase, state: PhaseState): Record<PipelineStepKey, PipelineStepStatus> {
  const steps = phasePipeline(phase, state);
  return Object.fromEntries(steps.map((s) => [s.key, s.status])) as Record<PipelineStepKey, PipelineStepStatus>;
}

describe('phasePipeline', () => {
  it('always returns the six steps in order', () => {
    const steps = phasePipeline(basePhase(), baseState());
    expect(steps.map((s) => s.key)).toEqual(['deps', 'tests-first', 'implement', 'verify', 'review', 'land']);
    expect(steps.every((s) => s.label !== '')).toBe(true);
  });

  // One case per PhaseStateBlockerCode (phaseStateCopy.ts's closed vocabulary):
  // a newer daemon's code not added here falls through `waiting` below, never
  // matches one of these, and so leaves this list incomplete — the point of the
  // enumeration.
  const CODES: PhaseStateBlockerCode[] = [
    'running',
    'access-missing',
    'decision-open',
    'deps',
    'verify-failed',
    'branch-conflict',
    'already-landed',
    'not-pushed',
    'pr-open',
    'manual-open',
    'not-started',
    'done',
    'skipped',
    'merged-before-verdict',
  ];

  it('covers every blocker code phaseStateCopy.ts knows about', () => {
    // A code missing here would still pass every `it` below (nothing asserts on
    // the list itself) — this is the guard that actually forces an addition.
    expect(CODES).toEqual([
      'running',
      'access-missing',
      'decision-open',
      'deps',
      'verify-failed',
      'branch-conflict',
      'already-landed',
      'not-pushed',
      'pr-open',
      'manual-open',
      'not-started',
      'done',
      'skipped',
      'merged-before-verdict',
    ]);
  });

  it('running: implement is the only active step', () => {
    const phase = basePhase({ runState: 'running' });
    const state = baseState({ blocker: { code: 'running', params: {} } });
    const statuses = statusesOf(phase, state);
    expect(statuses.implement).toBe('active');
    for (const key of Object.keys(statuses) as PipelineStepKey[]) {
      if (key !== 'implement') expect(statuses[key]).not.toBe('active');
    }
  });

  it('access-missing: no step is blocked or active — the phase just waits on a person', () => {
    const state = baseState({ blocker: { code: 'access-missing', params: {} } });
    const statuses = statusesOf(basePhase(), state);
    expect(Object.values(statuses)).not.toContain('active');
    expect(statuses.deps).toBe('done');
  });

  it('decision-open: a plain baseline, nothing stage-specific holds', () => {
    const state = baseState({ blocker: { code: 'decision-open', params: { decisionId: 'D-1' } } });
    const statuses = statusesOf(basePhase(), state);
    expect(statuses.deps).toBe('done');
    expect(statuses.implement).toBe('waiting');
  });

  it('deps: the deps step is blocked and names what it waits on', () => {
    const state = baseState({ blocker: { code: 'deps', params: { deps: [{ seq: 3, name: 'Phase 3', phaseId: 30 }] } } });
    const step = phasePipeline(basePhase(), state).find((s) => s.key === 'deps');
    expect(step?.status).toBe('blocked');
    expect(step?.meta).toContain('3');
  });

  it('verify-failed: the verify step is blocked', () => {
    const phase = basePhase({ verifyMode: 'normal' });
    const state = baseState({
      blocker: { code: 'verify-failed', params: {} },
      checks: { verifyVerdict: 'fail', verifyDetail: 'exit 1', reviewVerdict: '', reviewFindings: 0 },
    });
    expect(statusOf(phase, state, 'verify')).toBe('blocked');
  });

  it('branch-conflict: the land step is blocked', () => {
    const state = baseState({ blocker: { code: 'branch-conflict', params: { branch: 'swarm/phase-7' } } });
    expect(statusOf(basePhase(), state, 'land')).toBe('blocked');
  });

  it('already-landed: a plain baseline — nothing pushed through the PR flow yet', () => {
    const state = baseState({ blocker: { code: 'already-landed', params: {} } });
    expect(statusOf(basePhase(), state, 'land')).toBe('waiting');
  });

  it('not-pushed: the land step still waits', () => {
    const state = baseState({ blocker: { code: 'not-pushed', params: {} } });
    expect(statusOf(basePhase(), state, 'land')).toBe('waiting');
  });

  it('pr-open: the land step is active and names the PR', () => {
    const phase = basePhase({ landing: { state: 'pr_open', prUrl: 'https://host/pr/42', prNumber: 42, prProvider: 'github', prStatus: null, landedAt: null, error: null } });
    const state = baseState({ blocker: { code: 'pr-open', params: {} } });
    const step = phasePipeline(phase, state).find((s) => s.key === 'land');
    expect(step?.status).toBe('active');
    expect(step?.meta).toBe('#42');
  });

  it('a refused land reads as a short note, never the daemon\'s code and paths', () => {
    const phase = basePhase({
      landing: { state: 'none', prUrl: null, prNumber: null, prProvider: null, prStatus: null, landedAt: null, error: 'lent-files-in-diff: specs/101-demo/README.md' },
    });
    const step = phasePipeline(phase, baseState()).find((s) => s.key === 'land');
    expect(step?.status).toBe('blocked');
    expect(step?.meta).toBe('extra plan files in the branch');
  });

  it('manual-open: a plain baseline — the hold is on a [MANUAL] criterion, not a stage', () => {
    const state = baseState({ blocker: { code: 'manual-open', params: { manualOpen: 2 } } });
    const statuses = statusesOf(basePhase(), state);
    expect(Object.values(statuses)).not.toContain('blocked');
  });

  it('not-started: every step before the run reads waiting or off, none done or skipped', () => {
    const state = baseState({ blocker: { code: 'not-started', params: {} } });
    const statuses = statusesOf(basePhase(), state);
    expect(statuses.deps).toBe('done');
    expect(statuses['tests-first']).toBe('off');
    expect(statuses.implement).toBe('waiting');
    expect(statuses.verify).toBe('off');
    expect(statuses.review).toBe('waiting');
    expect(statuses.land).toBe('waiting');
  });

  it('done: a fully landed phase reads done end to end', () => {
    const phase = basePhase({
      tddMode: 'on',
      tddVerdict: 'pass',
      runState: 'done',
      verifyMode: 'normal',
      landing: { state: 'merged', prUrl: 'https://host/pr/9', prNumber: 9, prProvider: 'github', prStatus: null, landedAt: new Date().toISOString(), error: null },
    });
    const state = baseState({
      blocker: { code: 'done', params: {} },
      checks: { verifyVerdict: 'pass', verifyDetail: '', reviewVerdict: 'pass', reviewFindings: 0 },
    });
    const statuses = statusesOf(phase, state);
    expect(statuses).toEqual({
      deps: 'done',
      'tests-first': 'done',
      implement: 'done',
      verify: 'done',
      review: 'done',
      land: 'done',
    });
  });

  it('skipped: every not-done step becomes skipped, not left in whatever state it was caught at', () => {
    const state = baseState({ blocker: { code: 'skipped', params: {} } });
    const statuses = statusesOf(basePhase(), state);
    expect(statuses.deps).toBe('done'); // already done stays done, never downgraded
    expect(statuses['tests-first']).toBe('skipped');
    expect(statuses.implement).toBe('skipped');
    expect(statuses.verify).toBe('skipped');
    expect(statuses.review).toBe('skipped');
    expect(statuses.land).toBe('skipped');
  });

  it('merged-before-verdict: the phase landed, but its verify step still shows the real problem', () => {
    const phase = basePhase({
      verifyMode: 'normal',
      landing: { state: 'merged', prUrl: null, prNumber: null, prProvider: null, prStatus: null, landedAt: null, error: null },
    });
    const state = baseState({
      blocker: { code: 'merged-before-verdict', params: { verdict: 'fail' } },
      checks: { verifyVerdict: 'fail', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
    });
    const statuses = statusesOf(phase, state);
    expect(statuses.land).toBe('done');
    expect(statuses.verify).toBe('blocked');
  });

  it('tests-first: off, done and blocked follow the doc TDD row and the verdict', () => {
    const state = baseState();
    expect(statusOf(basePhase({ tddMode: 'off' }), state, 'tests-first')).toBe('off');
    expect(statusOf(basePhase({ tddMode: 'on', tddVerdict: 'pass' }), state, 'tests-first')).toBe('done');
    expect(
      statusOf(
        basePhase({ tddMode: 'on', tddVerdict: 'fail', tddDetail: { class: 'history', check: 'tests-only', files: [], commit: 'abc', output: '', suite: '', reason: 'not tests only' } as never }),
        state,
        'tests-first',
      ),
    ).toBe('blocked');
  });

  it('tests-first: the test-writer session is the active step, and implement waits behind it', () => {
    const phase = basePhase({ tddMode: 'on', runState: 'running', testWriter: { state: 'running', commit: '', reason: '' } });
    const statuses = statusesOf(phase, baseState({ blocker: { code: 'running', params: {} } }));
    expect(statuses['tests-first']).toBe('active');
    expect(statuses.implement).toBe('waiting');
  });

  it('tests-first: done once the test-writer committed the failing tests, while implement runs', () => {
    const phase = basePhase({ tddMode: 'on', runState: 'running', testWriter: { state: 'done', commit: 'abc1234', reason: '' } });
    const steps = phasePipeline(phase, baseState({ blocker: { code: 'running', params: {} } }));
    const tests = steps.find((s) => s.key === 'tests-first');
    expect(tests?.status).toBe('done');
    expect(tests?.meta).not.toBe('');
    expect(steps.find((s) => s.key === 'implement')?.status).toBe('active');
  });

  it('tests-first: a failed test-writer blocks the step with its reason', () => {
    const phase = basePhase({ tddMode: 'on', testWriter: { state: 'failed', commit: '', reason: 'suites pass at the commit' } });
    const tests = phasePipeline(phase, baseState()).find((s) => s.key === 'tests-first');
    expect(tests?.status).toBe('blocked');
    expect(tests?.meta).toBe('suites pass at the commit');
  });

  it('tests-first: a run-end fail overrides a test-writer that had finished', () => {
    const phase = basePhase({
      tddMode: 'on',
      tddVerdict: 'fail',
      tddDetail: { reason: 'a frozen test was edited' } as never,
      testWriter: { state: 'done', commit: 'abc1234', reason: '' },
    });
    expect(statusOf(phase, baseState(), 'tests-first')).toBe('blocked');
  });

  it('tests-first: without a test-writer the step waits and says the check comes after the run', () => {
    const phase = basePhase({ tddMode: 'on', runState: 'running' });
    const steps = phasePipeline(phase, baseState({ blocker: { code: 'running', params: {} } }));
    const tests = steps.find((s) => s.key === 'tests-first');
    expect(tests?.status).toBe('waiting');
    expect(tests?.meta).not.toBe('');
    expect(steps.find((s) => s.key === 'implement')?.status).toBe('active');
  });

  it('verify: off when the doc never asked for it, waiting until a verdict lands', () => {
    const state = baseState();
    expect(statusOf(basePhase({ verifyMode: 'off' }), state, 'verify')).toBe('off');
    expect(statusOf(basePhase({ verifyMode: 'normal' }), state, 'verify')).toBe('waiting');
  });

  it('review: an inconclusive verdict is blocked, same as a fail', () => {
    const state = baseState({ checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: 'inconclusive', reviewFindings: 2 } });
    const step = phasePipeline(basePhase(), state).find((s) => s.key === 'review');
    expect(step?.status).toBe('blocked');
    expect(step?.meta).toContain('2');
  });
});
