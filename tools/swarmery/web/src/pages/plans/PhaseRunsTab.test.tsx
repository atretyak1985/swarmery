// @vitest-environment jsdom
//
// The Runs tab's own body (plan phase 4, SC-5): a timeline plus a table, one
// row per run, with the phase's review ledger — ReviewStateLedger /
// ReviewFindings / ImplicitDecisions — rendered under the run that owns it
// (phase.runSessionUuid), not under every run.
//
// web/tsconfig.json EXCLUDES *.test.tsx — treat the types here as documentation.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, within } from '../../test/render';
import type { EpicPhase, Session } from '../../api/types';
import { PhaseRunsTab } from './PhaseRunsTab';

vi.mock('../../lib/ws', () => ({ useLiveUpdates: () => undefined }));

// The live run card (plan 001 phase 12) reads the live session's detail and
// the phase's changed files; both are stubbed so no test touches the network.
const fetchSessionMock = vi.fn();
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  fetchSession: (...args: unknown[]) => fetchSessionMock(...args),
}));
const fetchPhaseFilesMock = vi.fn();
vi.mock('../../api/phasereport', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/phasereport')>()),
  fetchPhaseFiles: (...args: unknown[]) => fetchPhaseFilesMock(...args),
}));

beforeEach(() => {
  fetchSessionMock.mockResolvedValue({ events: [], turns: [] });
  fetchPhaseFilesMock.mockResolvedValue({ files: null, measuredAt: '', live: false, reason: '' });
});

afterEach(() => {
  cleanup();
  fetchSessionMock.mockReset();
  fetchPhaseFilesMock.mockReset();
});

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

describe('PhaseRunsTab — mockup timeline, table and live card (phase 12)', () => {
  const NOW = new Date('2026-12-01T10:40:00Z').getTime();
  const threeRuns = (): Session[] => [
    run({ sessionUuid: 'u-1', title: 'tests', startedAt: '2026-12-01T10:00:00Z', endedAt: '2026-12-01T10:06:00Z', costUsd: 0.4, tokens: 58_000 }),
    run({ sessionUuid: 'u-2', title: 'impl', startedAt: '2026-12-01T10:07:00Z', endedAt: '2026-12-01T10:16:00Z', costUsd: 0.9, tokens: 121_000 }),
    run({ sessionUuid: 'u-3', title: 'impl live', startedAt: '2026-12-01T10:15:00Z', endedAt: null, status: 'active', costUsd: 1.8, tokens: 233_000 }),
  ];
  const tddPhase = (over: Partial<EpicPhase> = {}): EpicPhase =>
    phase({ tddMode: 'on', testWriter: { commit: '9d863e6' }, runSessionUuid: 'u-3', ...over } as Partial<EpicPhase>);

  function renderTab(runs: Session[], ph: EpicPhase = tddPhase()): void {
    render(
      <MemoryRouter>
        <PhaseRunsTab taskId={9} phase={ph} sessions={runs} now={NOW} terms={null} onDocChanged={vi.fn()} />
      </MemoryRouter>,
    );
  }

  it('the timeline card has one row per run with its role label, five time ticks and the totals note', () => {
    fetchSessionMock.mockResolvedValue({ events: [], turns: [] });
    fetchPhaseFilesMock.mockResolvedValue({ files: [], measuredAt: '', live: true, reason: '' });
    renderTab(threeRuns());
    const card = screen.getByRole('heading', { name: 'Run timeline' }).closest('section') as HTMLElement;
    const rows = within(card).getAllByTestId('timeline-row');
    expect(rows.map((r) => r.getAttribute('data-label'))).toEqual(['#1 test-first', '#2 implementation', '#3 implementation']);
    expect(within(card).getAllByTestId('timeline-tick')).toHaveLength(5);
    // 6m + 9m + 25m (running to now) = 40m; $0.40 + $0.90 + $1.80; 412k tokens.
    expect(within(card).getByTestId('runs-totals').textContent).toBe('40m · $3.10 · 412K tokens');
  });

  it('the table names each run by role, with a colour square', () => {
    fetchSessionMock.mockResolvedValue({ events: [], turns: [] });
    fetchPhaseFilesMock.mockResolvedValue({ files: [], measuredAt: '', live: true, reason: '' });
    renderTab(threeRuns());
    const rows = screen.getAllByTestId('run-row');
    expect(rows[0]?.textContent).toContain('#1 test-first');
    expect(rows[0]?.querySelector('[data-run-square]')).not.toBeNull();
  });

  it('shows the live-run card with the activity and changed files while a run is live', async () => {
    fetchSessionMock.mockResolvedValue({
      events: [
        { id: 1, turnId: 1, ts: '2026-12-01T10:16:00Z', type: 'tool_call', toolName: 'Read', parentEventId: null, status: 'ok', durationMs: 1, payload: {} },
        { id: 2, turnId: 1, ts: '2026-12-01T10:39:00Z', type: 'tool_call', toolName: 'Bash', parentEventId: null, status: 'ok', durationMs: 1, payload: {} },
      ],
      turns: [{ id: 1, seq: 2, role: 'assistant', text: 'Output reads well.' }],
    });
    fetchPhaseFilesMock.mockResolvedValue({
      files: [{ path: 'internal/planmigrate/apply.go', added: 212, removed: 0 }],
      measuredAt: '2026-12-01T10:39:00Z',
      live: true,
      reason: '',
    });
    renderTab(threeRuns());
    const card = await screen.findByTestId('live-run-card');
    expect(within(card).getByRole('heading', { name: 'Run #3 now' })).toBeTruthy();
    expect(await within(card).findByText('internal/planmigrate/apply.go')).toBeTruthy();
    expect(within(card).getByText('+212')).toBeTruthy();
    expect(await within(card).findByText(/Output reads well\./)).toBeTruthy();
    // 25 minutes since the run started → 13 two-minute buckets.
    expect(within(card).getAllByTestId('activity-bar')).toHaveLength(13);
  });

  it('shows no live-run card once every run has ended', () => {
    const runs = threeRuns().map((r) => (r.endedAt === null ? { ...r, endedAt: '2026-12-01T10:38:00Z', status: 'completed' as const } : r));
    renderTab(runs as Session[]);
    expect(screen.queryByTestId('live-run-card')).toBeNull();
    expect(fetchSessionMock).not.toHaveBeenCalled();
  });
});
