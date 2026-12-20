// @vitest-environment jsdom
//
// The Forecast and actual tab rebuilt around one table (plan phase 5, D-5):
// forecast vs actual vs deviation for size, duration, outcome, areas and
// files, with every date rendered relative/localized — never the raw ISO the
// doc's "In plain words" section calls out as today's defect.

import { cleanup, render, screen, within } from '../../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../../api/phasereport';
import type { EpicPhase, PhaseForecast, PhaseSurprise } from '../../api/types';
import { PhaseForecastTab } from './PhaseForecastTab';

vi.mock('../../api/phasereport', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/phasereport')>();
  return { ...actual, fetchPhaseFiles: vi.fn() };
});

function forecast(over: Partial<PhaseForecast> = {}): PhaseForecast {
  return {
    kind: 'posterior',
    writtenAt: '2026-10-09T10:00:00Z',
    areas: ['apps/api/src/modules/bids'],
    files: ['apps/api/src/modules/bids/*.ts'],
    sizeBand: 'M',
    durationBand: '30-90m',
    outcome: 'done',
    risks: [],
    confidence: 0.8,
    postHoc: false,
    postHocReason: '',
    docHash: 'h',
    ...over,
  };
}

function surprise(over: Partial<PhaseSurprise> = {}): PhaseSurprise {
  return {
    index: 0.2,
    top: 'size_miss',
    components: { size_miss: 0.5 },
    weights: { size_miss: 0.15 },
    detail: {
      forecastKind: 'posterior',
      forecastPostHoc: false,
      forecastAreas: ['apps/api/src/modules/bids'],
      actualAreas: ['apps/api/src/modules/bids'],
      unexpectedAreas: [],
      missedAreas: [],
      matchedAreas: ['apps/api/src/modules/bids'],
      forecastSize: 'M',
      actualSize: 'L',
      sizeDistance: 1,
      forecastDuration: '30-90m',
      actualDuration: '30-90m',
      actualDurationS: 3600,
      durationDistance: 0,
      forecastOutcome: 'done',
      actualOutcome: 'completed',
      testFailuresUnexpected: 0,
      confidence: 0.8,
      majorMiss: false,
    },
    revision: null,
    summary: 'surprise 0.20 — top: size_miss',
    phaseId: 12,
    sessionUuid: 'sess-1',
    forecastDocHash: 'h',
    actualsSource: 'run-end',
    notifiedAt: null,
    autoVerifyAt: null,
    computedAt: '2026-10-09T11:00:00Z',
    ...over,
  };
}

function phase(over: Partial<EpicPhase> = {}): EpicPhase {
  return {
    id: 12,
    seq: 2,
    name: 'Line-item CRUD',
    checkboxesDone: 4,
    checkboxesTotal: 4,
    runCheckboxesBefore: 0,
    runOutcome: 'completed',
    runState: 'done',
    runError: null,
    runModel: null,
    docModel: null,
    runStartedAt: '2026-10-09T10:00:00Z',
    runEndedAt: '2026-10-09T11:00:00Z',
    docUpdatedAt: null,
    completionReport: null,
    forecasts: [forecast()],
    forecastLints: [],
    surprise: surprise(),
    landing: {
      state: 'none',
      prUrl: null,
      prNumber: null,
      prProvider: null,
      prStatus: null,
      landedAt: null,
      error: null,
    },
    ...over,
  } as unknown as EpicPhase;
}

const ISO_TIMESTAMP = /\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/;

afterEach(cleanup);
beforeEach(() => {
  vi.mocked(api.fetchPhaseFiles).mockReset();
});

describe('PhaseForecastTab', () => {
  it('renders a table with the size/duration/outcome/areas/files/confidence rows, no raw ISO timestamp', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({
      files: [{ path: 'apps/api/src/modules/bids/handler.ts', added: 10, removed: 2 }],
      measuredAt: '2026-10-09T11:00:05Z',
      live: false,
      reason: '',
    });
    const { container } = render(<PhaseForecastTab taskId={1} phase={phase()} />);
    const table = await screen.findByRole('table');
    const rows = within(table)
      .getAllByRole('row')
      .map((r) => r.textContent ?? '');
    for (const want of [/size/i, /duration/i, /outcome/i, /areas/i, /files/i, /confidence/i]) {
      expect(rows.some((r) => want.test(r))).toBe(true);
    }
    expect(container.textContent ?? '').not.toMatch(ISO_TIMESTAMP);
  });

  it('marks a changed file as planned, an untouched forecast file as not-yet-touched, and an extra file as unplanned', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({
      files: [{ path: 'apps/api/src/modules/unexpected.ts', added: 1, removed: 0 }],
      measuredAt: '2026-10-09T11:00:05Z',
      live: false,
      reason: '',
    });
    render(<PhaseForecastTab taskId={1} phase={phase()} />);
    expect(await screen.findByText('apps/api/src/modules/unexpected.ts')).toBeTruthy();
    expect(screen.getByText('apps/api/src/modules/bids/*.ts')).toBeTruthy();
  });

  it('renders nothing extra when the phase declares no forecast at all', () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({ files: null, measuredAt: '', live: false, reason: '' });
    render(<PhaseForecastTab taskId={1} phase={phase({ forecasts: [], surprise: null })} />);
    expect(screen.queryByRole('table')).toBeNull();
  });

  // Round 2 fix (review R1-1): the old Report tab showed the forecast's own
  // prior/posterior columns and forecastLints whenever a run is unscored —
  // losing that when the table was added would mean "nothing shown today is
  // lost" no longer held for an unscored phase.
  it('still shows the forecast columns and a forecastLint message for an unscored phase', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({ files: null, measuredAt: '', live: false, reason: '' });
    render(
      <PhaseForecastTab
        taskId={1}
        phase={phase({
          surprise: null,
          forecastLints: [{ kind: 'posterior', code: 'bad-confidence', message: 'confidence is out of range' }],
        })}
      />,
    );
    expect(await screen.findByText(/confidence is out of range/)).toBeTruthy();
    expect(screen.getByText(/written/i)).toBeTruthy();
  });

  // Round 2 fix (review R1-2): files:null must say WHY, not read as "pending".
  it('shows "not measured" and the reason when the files endpoint could not diff a finished run', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({ files: null, measuredAt: '', live: true, reason: 'worktree gone' });
    render(<PhaseForecastTab taskId={1} phase={phase()} />);
    expect(await screen.findByText(/not measured/i)).toBeTruthy();
    expect(screen.getByText(/worktree gone/)).toBeTruthy();
  });
});

describe('PhaseForecastTab — mockup two columns (phase 13)', () => {
  const H = 3_600_000;
  function done(seq: number, ms: number): EpicPhase {
    return phase({
      id: 200 + seq,
      seq,
      forecasts: [forecast({ sizeBand: 'M' })],
      runState: 'done',
      runStartedAt: '2026-10-01T10:00:00Z',
      runEndedAt: new Date(Date.parse('2026-10-01T10:00:00Z') + ms).toISOString(),
    });
  }

  it('the table has the four headers, the forecast date in the second', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({ files: [], measuredAt: '2026-10-09T11:00:05Z', live: false, reason: '' });
    render(<PhaseForecastTab taskId={1} phase={phase()} />);
    const table = await screen.findByRole('table');
    const heads = within(table)
      .getAllByRole('columnheader')
      .map((h) => h.textContent ?? '');
    expect(heads).toEqual(['What', 'Forecast (09.10)', 'Actual now', 'Deviation']);
  });

  it('shows the files card with its legend and one marked row per planned glob and unplanned file', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({
      files: [
        { path: 'apps/api/src/modules/bids/handler.ts', added: 3, removed: 1 },
        { path: 'apps/api/src/extra.ts', added: 1, removed: 0 },
      ],
      measuredAt: '2026-10-09T11:00:05Z',
      live: false,
      reason: '',
    });
    render(<PhaseForecastTab taskId={1} phase={phase()} />);
    const card = (await screen.findByRole('heading', { name: 'Files: plan vs change' })).closest('section') as HTMLElement;
    expect(within(card).getByText('planned and changed')).toBeTruthy();
    expect(within(card).getByText('planned, not touched yet')).toBeTruthy();
    expect(within(card).getByText('changed outside the plan')).toBeTruthy();
    const rows = within(card).getAllByTestId('plan-file-row');
    expect(rows.map((r) => [r.getAttribute('data-status'), r.textContent])).toEqual([
      ['planned-changed', '●apps/api/src/modules/bids/*.ts'],
      ['unplanned', '◆apps/api/src/extra.ts'],
    ]);
  });

  it('puts the risks and similar-phases cards in the aside', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({
      files: [{ path: 'apps/api/src/modules/bids/handler.ts', added: 3, removed: 1 }],
      measuredAt: '2026-10-09T11:00:05Z',
      live: false,
      reason: '',
    });
    const me = phase({ forecasts: [forecast({ sizeBand: 'M', risks: ['apps/api/src/modules/bids handler may race', 'nobody checks the cache'] })] });
    render(<PhaseForecastTab taskId={1} phase={me} planPhases={[done(1, 1 * H), done(3, 2 * H), me]} />);
    const aside = await screen.findByTestId('forecast-aside');
    const risks = within(aside).getByRole('heading', { name: 'Risks from the forecast' }).closest('section') as HTMLElement;
    const statuses = within(risks).getAllByTestId('risk-row').map((r) => r.getAttribute('data-status'));
    expect(statuses).toEqual(['touched', 'unchecked']);
    const similar = within(aside).getByRole('heading', { name: 'Similar phases before' }).closest('section') as HTMLElement;
    expect(similar.textContent).toMatch(/Median 1h 30m/);
    expect(within(similar).getAllByTestId('similar-dot')).toHaveLength(2);
  });

  it('keeps the raw prior in a closed details element and no longer renders the summary', async () => {
    vi.mocked(api.fetchPhaseFiles).mockResolvedValue({ files: null, measuredAt: '', live: false, reason: '' });
    const { container } = render(
      <PhaseForecastTab taskId={1} phase={phase({ surprise: null, completionReport: 'Shipped the thing.' })} doc="# Phase\n" />,
    );
    await screen.findByRole('table');
    const raw = container.querySelector('details[data-testid="raw-forecast"]') as HTMLDetailsElement | null;
    expect(raw).not.toBeNull();
    expect(raw?.open).toBe(false);
    expect(within(raw as HTMLElement).getByText(/written/i)).toBeTruthy();
    expect(screen.queryByText('Shipped the thing.')).toBeNull();
    expect(screen.queryByText(/acceptance criteria met/)).toBeNull();
  });
});
