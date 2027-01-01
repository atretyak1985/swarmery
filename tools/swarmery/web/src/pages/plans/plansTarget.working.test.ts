// Which tab of the plan list a fully ticked plan sits in: Active while anything of
// it still works, Done once nothing does.

import { describe, expect, it } from 'vitest';
import type { Epic, EpicPhase } from '../../api/types';
import { planFilterOf } from './plansTarget';

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    seq: 1,
    dependsOn: [],
    checkboxesDone: 3,
    checkboxesTotal: 3,
    runState: 'done',
    boardColumn: null,
    completionState: 'complete',
    ...over,
  }) as EpicPhase;

const plan = (over: Partial<Epic> = {}): Epic =>
  ({ status: 'active', planRun: null, phases: [phase()], ...over }) as Epic;

const planRun = (runState: string): Epic['planRun'] => ({ runState }) as Epic['planRun'];

describe('planFilterOf — a complete plan that still works', () => {
  it('keeps a plan with a live plan run in Active', () => {
    expect(planFilterOf(plan({ planRun: planRun('running') }))).toBe('active');
  });

  it('keeps a plan with a phase sent back and running in Active', () => {
    expect(planFilterOf(plan({ phases: [phase(), phase({ seq: 2, runState: 'running' })] }))).toBe('active');
  });

  it('keeps a plan with a phase being verified in Active', () => {
    expect(planFilterOf(plan({ phases: [phase({ verifyRunning: true })] }))).toBe('active');
  });

  it('moves the plan to Done once nothing of it works', () => {
    expect(planFilterOf(plan())).toBe('done');
    expect(planFilterOf(plan({ planRun: planRun('done') }))).toBe('done');
    expect(planFilterOf(plan({ planRun: planRun('failed') }))).toBe('done');
  });

  it('leaves an archived plan in Archived', () => {
    expect(planFilterOf(plan({ status: 'archived', planRun: planRun('running') }))).toBe('archived');
  });
});
