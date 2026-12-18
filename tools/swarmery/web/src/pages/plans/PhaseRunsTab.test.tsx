// @vitest-environment jsdom
//
// The Runs tab's own body (plan phase 4, SC-5): a timeline plus a table, one
// row per run, with the phase's review ledger — ReviewStateLedger /
// ReviewFindings / ImplicitDecisions — rendered under the run that owns it
// (phase.runSessionUuid), not under every run.
//
// web/tsconfig.json EXCLUDES *.test.tsx — treat the types here as documentation.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, within } from '../../test/render';
import type { EpicPhase, Session } from '../../api/types';
import { PhaseRunsTab } from './PhaseRunsTab';

afterEach(cleanup);

function run(over: Partial<Session> = {}): Session {
  return {
    id: 1,
    projectId: 3,
    projectSlug: 'swarmery',
    sessionUuid: 'u-1',
    model: 'opus',
    modelLast: 'opus',
    modelChanged: false,
    modelFellBack: false,
    gitBranch: null,
    cwd: null,
    status: 'completed',
    startedAt: '2026-12-01T10:00:00Z',
    endedAt: '2026-12-01T10:10:00Z',
    title: 'first run',
    source: 'jsonl',
    costUsd: 1.2,
    tokens: 15000,
    planGroup: { taskId: 9, title: 'plan', role: 'phase', phaseId: 11, phaseSeq: 1, phaseName: 'Backend' },
    ...over,
  } as unknown as Session;
}

function phase(over: Partial<EpicPhase> = {}): EpicPhase {
  return {
    id: 11,
    seq: 1,
    name: 'Backend',
    checkboxesDone: 3,
    checkboxesTotal: 3,
    runCheckboxesBefore: 1,
    manualOpen: 0,
    landOpen: 0,
    runBranch: 'swarm/phase-1',
    runState: 'done',
    runSessionUuid: 'u-2',
    runOutcome: 'completed',
    reviewBlocks: [
      {
        round: '1',
        verdict: 'FAIL',
        complete: true,
        scopeLeft: [],
        checkedCallers: [],
        resolves: [],
        unparsable: false,
        source: 'daemon',
        writtenAt: '2026-12-01T10:15:00Z',
        findings: [
          { id: 'P1', type: 'bug', file: 'a.go', line: 10, criterion: '', evidence: 'oops, a bug', note: '', testCaught: false, resolvedBy: null },
        ],
      },
    ],
    legacyReview: false,
    reviewHold: '',
    reviewDecision: null,
    declaredDecisions: [],
    undeclaredDecisions: [],
    landing: null,
    ...over,
  } as unknown as EpicPhase;
}

describe('PhaseRunsTab', () => {
  it('one <tr> per run in <tbody>', () => {
    const runs = [
      run({ sessionUuid: 'u-1', title: 'first run', startedAt: '2026-12-01T10:00:00Z', endedAt: '2026-12-01T10:10:00Z' }),
      run({ sessionUuid: 'u-2', title: 'second run', startedAt: '2026-12-01T10:20:00Z', endedAt: '2026-12-01T10:30:00Z' }),
      run({ sessionUuid: 'u-3', title: 'third run', startedAt: '2026-12-01T10:40:00Z', endedAt: null, status: 'active' }),
    ];
    render(
      <MemoryRouter>
        <PhaseRunsTab
          taskId={9}
          phase={phase()}
          sessions={runs}
          now={new Date('2026-12-01T10:50:00Z').getTime()}
          terms={null}
          onDocChanged={vi.fn()}
        />
      </MemoryRouter>,
    );
    const table = screen.getByRole('table');
    const tbody = table.querySelector('tbody');
    expect(tbody).not.toBeNull();
    const rows = within(tbody as HTMLElement).getAllByTestId('run-row');
    expect(rows).toHaveLength(3);
  });

  it('review findings render under the run with the matching session, not the others', () => {
    const runs = [
      run({ sessionUuid: 'u-1', title: 'first run', startedAt: '2026-12-01T10:00:00Z', endedAt: '2026-12-01T10:10:00Z' }),
      run({ sessionUuid: 'u-2', title: 'second run', startedAt: '2026-12-01T10:20:00Z', endedAt: '2026-12-01T10:30:00Z' }),
    ];
    render(
      <MemoryRouter>
        <PhaseRunsTab
          taskId={9}
          phase={phase({ runSessionUuid: 'u-2' })}
          sessions={runs}
          now={new Date('2026-12-01T10:40:00Z').getTime()}
          terms={null}
          onDocChanged={vi.fn()}
        />
      </MemoryRouter>,
    );
    const owner = screen.getByTestId('run-ledger-u-2');
    expect(within(owner).getByText('oops, a bug')).toBeTruthy();
    expect(screen.queryByTestId('run-ledger-u-1')).toBeNull();
  });

  it('with no runs, the tab says so and renders no table', () => {
    render(
      <MemoryRouter>
        <PhaseRunsTab taskId={9} phase={phase()} sessions={[]} now={Date.now()} terms={null} onDocChanged={vi.fn()} />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('table')).toBeNull();
  });
});
