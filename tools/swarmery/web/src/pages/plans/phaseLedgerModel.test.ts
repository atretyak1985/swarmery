// What one ledger line says. The claims: what waits on the operator outranks every
// other stage, even on a done phase; the note names the decision rather than the
// status; a cost is the sum of the phase's own runs and unknown stays unknown; the
// open phase is the running one, else the next that can run, and never a blocked one.

import { describe, expect, it } from 'vitest';
import type { EpicPhase, NeedsYouDecision, Session } from '../../api/types';
import { phaseStatus } from './planModel';
import {
  executorBlocked,
  phaseCost,
  phaseCostBand,
  phaseGlyph,
  phaseNote,
  phaseRuns,
  phaseStage,
  sessionGlyph,
} from './phaseLedgerModel';

function phase(over: Partial<EpicPhase> = {}): EpicPhase {
  return {
    id: 1,
    seq: 1,
    dependsOn: [],
    checkboxesDone: 0,
    checkboxesTotal: 3,
    manualOpen: 0,
    landOpen: 0,
    runBranch: '',
    runState: 'idle',
    runOutcome: 'idle',
    runStartedAt: null,
    docUpdatedAt: null,
    docStatus: null,
    boardColumn: null,
    completionState: 'incomplete',
    decisionHold: null,
    landing: null,
    surprise: null,
    reopens: [],
    ...over,
  } as unknown as EpicPhase;
}

const done = phase({ completionState: 'complete', checkboxesDone: 3 });
const manual = phase({ checkboxesDone: 2, manualOpen: 1 });
const guard = { decisionId: 'D-9', trigger: 'criterion-impossible' } as NeedsYouDecision;

const stage = (p: EpicPhase): string => phaseStage(p, phaseStatus(p, new Set()));
const glyph = (p: EpicPhase): string => phaseGlyph(p, phaseStatus(p, new Set()));
const note = (p: EpicPhase, deps: number[] = [], elapsed = '', change: string | null = 'PR'): string =>
  phaseNote(p, phaseStatus(p, new Set()), deps, elapsed, change);

describe('phaseStage', () => {
  it('walks the design stages', () => {
    expect(stage(done)).toBe('landed');
    expect(stage(phase({ runState: 'running' }))).toBe('exec');
    expect(stage(phase({ verifyRunning: true }))).toBe('review');
    expect(stage(phase({ landing: { state: 'pr_open' } as EpicPhase['landing'] }))).toBe('review');
    expect(stage(manual)).toBe('manual');
    expect(stage(phase())).toBe('none');
  });
  it('lets a decision outrank even a done phase', () => {
    expect(stage({ ...done, reviewDecision: guard })).toBe('decision');
    expect(stage(phase({ guardDecision: guard }))).toBe('decision');
  });
  // Phase 11: a merged phase whose verification could not conclude (or never
  // graded) is not complete per the gate, but it already landed — its stage
  // comes from the landing, the same as a phase still moving through pr_open.
  it('reads a merged-but-unverified phase as review, never none', () => {
    const merged = phase({
      completionState: 'unverified',
      checkboxesDone: 3,
      landing: { state: 'merged', prNumber: 311 } as EpicPhase['landing'],
    });
    expect(stage(merged)).toBe('review');
  });
});

describe('phaseGlyph', () => {
  it('keeps a phase moving through landing at working: its stage reads review', () => {
    for (const state of ['pushed', 'pr_open']) {
      expect(glyph(phase({ landing: { state } } as unknown as Partial<EpicPhase>))).toBe('working');
    }
  });

  it('ranks what blocks over what runs', () => {
    expect(glyph(phase({ runState: 'running', guardDecision: guard }))).toBe('needs');
    expect(glyph(phase({ runState: 'running' }))).toBe('working');
    expect(glyph(done)).toBe('done');
    expect(glyph(phase({ runState: 'failed' }))).toBe('failed');
    expect(glyph(phase({ runState: 'blocked' }))).toBe('stopped');
    expect(glyph(phase())).toBe('pending');
  });

  // Phase 11: a merged phase never reads 'pending' (the glyph behind "Not
  // started") just because its verdict could not settle the gate.
  it('keeps a merged-but-unverified phase at working, never pending', () => {
    const merged = phase({
      completionState: 'unverified',
      checkboxesDone: 3,
      landing: { state: 'merged', prNumber: 311 } as EpicPhase['landing'],
    });
    expect(glyph(merged)).toBe('working');
  });
});

describe('phaseNote', () => {
  it('names the decision a phase waits on', () => {
    expect(note(phase({ guardDecision: guard }))).toBe('guard stopped the run · D-9 · criterion-impossible');
    expect(note(phase({ guardDecision: { decisionId: 'D-2' } as NeedsYouDecision }))).toBe('guard stopped the run · D-2');
  });
  it('says who can close a manual phase', () => {
    expect(note(manual)).toBe('1 criterion [MANUAL] — only you can close it');
    expect(note(phase({ checkboxesDone: 0, manualOpen: 3 }))).toBe('3 criteria [MANUAL] — only you can close them');
  });
  it('reads a landed phase with its change request, in the host’s word', () => {
    const merged = { ...done, landing: { state: 'merged', prNumber: 311 } as EpicPhase['landing'] };
    expect(note(merged)).toBe('landed · PR #311');
    expect(note(merged, [], '', null)).toBe('landed · #311');
    expect(note(done)).toBe('landed');
  });
  it('reads a merged phase with an accepted inconclusive verdict as landed, same as a pass', () => {
    const acceptedInconclusive = {
      ...phase({ completionState: 'complete', checkboxesDone: 3 }),
      landing: { state: 'merged', prNumber: 77 } as EpicPhase['landing'],
    };
    expect(stage(acceptedInconclusive)).toBe('landed');
    expect(note(acceptedInconclusive)).toBe('landed · PR #77');
  });
  it('keeps a merged phase with an unaccepted inconclusive verdict off the landed stage', () => {
    const unaccepted = {
      ...phase({ completionState: 'unverified', checkboxesDone: 3, verifyVerdict: 'inconclusive' }),
      landing: { state: 'merged', prNumber: 77 } as EpicPhase['landing'],
    } as unknown as EpicPhase;
    expect(stage(unaccepted)).not.toBe('landed');
    expect(note(unaccepted)).toBe('verification could not conclude');
  });
  it('counts how often a phase came back', () => {
    const once = { ...done, reopens: [{}] } as unknown as EpicPhase;
    const twice = { ...done, reopens: [{}, {}] } as unknown as EpicPhase;
    expect(note(once)).toBe('landed · came back once');
    expect(note(twice)).toBe('landed · came back 2 times');
  });
  it('tolerates a phase with no reopens field', () => {
    expect(note({ ...done, reopens: undefined } as unknown as EpicPhase)).toBe('landed');
  });
  it('reads a pending phase by what it waits on', () => {
    expect(note(phase({ dependsOn: [3] }), [3])).toBe('starts when 3 lands');
    expect(note(phase())).toBe('not started');
    expect(note(phase({ runState: 'running' }), [], '18m')).toBe('running · 18m');
  });
  it('reads a skipped phase as skipped, not as waiting on its dependency', () => {
    expect(note(phase({ dependsOn: [80], docStatus: 'skipped' }), [80])).toBe('skipped');
  });
});

describe('phaseRuns / phaseCost', () => {
  const run = (id: number, phaseId: number | null, costUsd: number | null, startedAt: string): Session =>
    ({
      id,
      costUsd,
      startedAt,
      planGroup: { role: phaseId === null ? 'controller' : 'phase', phaseId },
    }) as unknown as Session;
  const all = [
    run(1, 7, 2, '2026-10-02T00:00:00Z'),
    run(2, 7, null, '2026-10-01T00:00:00Z'),
    run(3, 8, 5, '2026-10-01T00:00:00Z'),
    run(4, null, 9, '2026-10-01T00:00:00Z'),
  ];
  it('keeps the phase’s own runs, oldest first, and no controller', () => {
    expect(phaseRuns(all, 7).map((s) => s.id)).toEqual([2, 1]);
    expect(phaseRuns(null, 7)).toEqual([]);
  });
  it('sums what is priced and keeps unknown unknown', () => {
    expect(phaseCost(phaseRuns(all, 7))).toBe(2);
    expect(phaseCost([run(5, 7, null, '')])).toBeNull();
    expect(phaseCost([])).toBeNull();
  });
});

describe('phaseCostBand', () => {
  it('gives a verdict only where the daemon has one', () => {
    expect(phaseCostBand(phase())).toBeNull();
    expect(phaseCostBand(phase({ surprise: { index: 0 } as EpicPhase['surprise'] }))).toBe('on plan');
  });
});

describe('sessionGlyph', () => {
  it('reads a run the way the lists read a session', () => {
    expect(sessionGlyph('active')).toBe('working');
    expect(sessionGlyph('waiting_approval')).toBe('needs');
    expect(sessionGlyph('completed')).toBe('done');
    expect(sessionGlyph('killed')).toBe('stopped');
  });
});

describe('executorBlocked', () => {
  const ended = '2026-11-24T18:00:00Z';
  const blocked = (over: Partial<EpicPhase> = {}): EpicPhase =>
    phase({
      runOutcome: 'noop',
      runEndedAt: ended,
      docUpdatedAt: '2026-11-24T17:59:50Z',
      completionReport: '\n**Blocked — premise mismatch, no work performed.**\n\nThis worktree checks out the wrong repo.',
      ...over,
    });

  it('a no-progress run whose report opens with a refusal is blocked', () => {
    expect(executorBlocked(blocked())).toBe(true);
    expect(executorBlocked(blocked({ completionReport: '**Status: PHASE BLOCKED — not attempted.**' }))).toBe(true);
    expect(executorBlocked(blocked({ completionReport: 'Заблоковано: фаза операторська.' }))).toBe(true);
  });

  it('an edit to the doc after the run brings the retry back', () => {
    expect(executorBlocked(blocked({ docUpdatedAt: '2026-11-24T18:05:00Z' }))).toBe(false);
  });

  it('a blocker mentioned below the first line is not a refusal', () => {
    expect(executorBlocked(blocked({ completionReport: 'Shipped the parser.\n\nBlocked on CI for the rest.' }))).toBe(false);
  });

  it('only a no-progress run counts', () => {
    expect(executorBlocked(blocked({ runOutcome: 'failed' }))).toBe(false);
    expect(executorBlocked(blocked({ runOutcome: 'partial' }))).toBe(false);
    expect(executorBlocked(blocked({ completionReport: null }))).toBe(false);
  });
});

// A whole-plan run never stamps the phase's own run fields: the phase it is on is
// known only from executorState, which the daemon derives from the doc's Status line.
describe('a phase a whole-plan run is on', () => {
  it('reads working, in exec, with a note that names the run', () => {
    const p = phase({ docStatus: 'in_progress', executorState: 'running', checkboxesDone: 1 });
    const status = phaseStatus(p, new Set());
    expect(phaseGlyph(p, status)).toBe('working');
    expect(phaseStage(p, status)).toBe('exec');
    expect(phaseNote(p, status, [], '', null)).toBe('the plan run is on it · 1 of 3 criteria');
  });

  it('reads stopped when its doc says blocked', () => {
    const p = phase({ docStatus: 'blocked', executorState: 'blocked' });
    const status = phaseStatus(p, new Set());
    expect(phaseGlyph(p, status)).toBe('stopped');
    expect(phaseNote(p, status, [], '', null)).toContain('blocked');
  });
});
