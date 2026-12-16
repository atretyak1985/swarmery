// @vitest-environment jsdom
//
// Health (Canvas v3 phase 5). The claims:
//
//   1. `?tab=advisor` opens the Advisor group and renders the retro advisor
//      section; the place carries one range control and seven accordion groups,
//      the first open by default and only ever one.
//   2. Changing the range rewrites `?days=` and refetches with the new from/to.
//   3. The overview's decision rows link to Needs you's section of what can wait
//      and to Learning's Proof group,
//      in the fleet and in a project.
//   4. The embedded Retro (Agents) and Analytics (Cost) render no range row of
//      their own: exactly one range control on the page.
//
// Runs with the rest of the web suite: `npm test` (vitest, also a swarmery-ci
// step). On its own: `npx vitest run src/pages/health`.

import { cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../../api';
import * as phaseReportApi from '../../api/phasereport';
import * as triageApi from '../../api/triage';
import type { TriageRun } from '../../api/triage';
import { addDays, isoDay } from '../../lib/format';
import { Health } from './Health';

// Health embeds Retro and Analytics through React.lazy. On a cold, loaded run
// their first dynamic import (and its transform) can outlast a findBy* budget,
// leaving a tab on its Suspense fallback. Import both once up front, in the
// hook's own budget: lazy() then resolves from the module cache.
beforeAll(async () => {
  await Promise.all([import('../Retro'), import('../Analytics')]);
});

vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return {
    ...real,
    fetchRetroAgents: vi.fn(),
    fetchRetroFriction: vi.fn(),
    fetchRecommendations: vi.fn(),
    fetchProposals: vi.fn(),
    fetchHealth: vi.fn(),
    unmuteFrictionGroup: vi.fn(),
  };
});

vi.mock('../../api/phasereport', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/phasereport')>();
  return { ...real, fetchPhaseRunsReport: vi.fn() };
});

vi.mock('../../api/triage', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/triage')>();
  return {
    ...real,
    fetchActiveTriageRun: vi.fn(),
    fetchTriageRun: vi.fn(),
    startTriageRun: vi.fn(),
  };
});

const agentsResp = {
  from: '2026-09-15',
  to: '2026-09-28',
  approx: false,
  main: { cost_usd: 10, tokens_out: 0, errors: 0 },
  agents: [
    {
      agent: 'implementation-agent',
      runs: 60,
      sessions: 20,
      cost_usd: 30,
      tokens_out: 0,
      errors: 6,
      error_rate: 0.1,
      avg_ms: null,
      p95_ms: null,
      success_rate: null,
      re_dispatch_rate: null,
      eval: null,
      prev: { runs: 60, errors: 30, error_rate: 0.5, cost_usd: 20 },
    },
  ],
};

const frictionResp = {
  denied_tools: [{ tool: 'Bash', denied: 7, calls: 12, has_rule: false }],
  error_groups: [{ key: 'k', example: 'TestRender failed', count: 4, last_ts: new Date().toISOString(), sessions: ['a'] }],
  approvals: { resolved: 0, avg_resolve_sec: null, wait_total_min: 0, pending: 0 },
  approx: false,
};

function rec(id: number, status: string): Record<string, unknown> {
  return {
    id,
    rule: 'R2',
    target_kind: 'agent',
    target: 'x',
    title: `rec ${String(id)}`,
    detail: '',
    evidence: {},
    baseline: null,
    status,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  };
}

/** A group header of the accordion: its label, then its count. */
function groupHeader(name: string): HTMLElement {
  return screen.getByRole('tab', { name: new RegExp(`^${name.toLowerCase()}\\s*\\d*$`) });
}

function LocationProbe(): JSX.Element {
  const loc = useLocation();
  return <div data-testid="loc">{`${loc.pathname}${loc.search}`}</div>;
}

function renderAt(url: string): void {
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route
          path="/health"
          element={
            <>
              <Health />
              <LocationProbe />
            </>
          }
        />
        <Route
          path="/p/:slug/health"
          element={
            <>
              <Health />
              <LocationProbe />
            </>
          }
        />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  // Anything the embedded pages fetch beyond the four mocks fails fast and
  // lands in their own catch branches.
  vi.stubGlobal('fetch', vi.fn(async () => Promise.reject(new Error('offline in test'))));
  vi.mocked(api.fetchRetroAgents).mockResolvedValue(agentsResp as never);
  vi.mocked(api.fetchRetroFriction).mockResolvedValue(frictionResp as never);
  vi.mocked(api.fetchRecommendations).mockResolvedValue({
    recommendations: [rec(1, 'proposed'), rec(2, 'verified'), rec(3, 'verified'), rec(4, 'accepted')],
  } as never);
  vi.mocked(api.fetchProposals).mockResolvedValue({
    proposals: [{ id: 9, status: 'proposed' }],
  } as never);
  // The daemon is unreachable unless a test says otherwise: no auto mode row.
  vi.mocked(api.fetchHealth).mockRejectedValue(new Error('offline in test'));
  // No triage run is in flight unless a test says otherwise.
  vi.mocked(triageApi.fetchActiveTriageRun).mockResolvedValue(null);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.unstubAllGlobals();
});

describe('Health', () => {
  it('?tab=phaseruns shows the Phase runs tab over the strip’s range, with from/to inputs', async () => {
    const today = isoDay();
    vi.mocked(phaseReportApi.fetchPhaseRunsReport).mockResolvedValue({
      from: '',
      to: '',
      rows: [{ key: 'reopens', label: 'reopened phases', n: 1, estimated: false }],
      fallbackRows: { n: 0, byOutcome: {} },
      notes: [],
    });
    renderAt('/health?tab=phaseruns&days=30');
    expect(groupHeader('Phase runs').getAttribute('aria-selected')).toBe('true');
    await waitFor(() =>
      expect(phaseReportApi.fetchPhaseRunsReport).toHaveBeenCalledWith(addDays(today, -29), today),
    );
    expect((screen.getByLabelText('from') as HTMLInputElement).value).toBe(addDays(today, -29));
    expect((screen.getByLabelText('to') as HTMLInputElement).value).toBe(today);
    expect(await screen.findByRole('rowheader', { name: 'reopened phases' })).toBeTruthy();
  });

  it('opens the Advisor group from ?tab=advisor: eight groups, one open, one range', async () => {
    renderAt('/health?tab=advisor');
    const list = within(screen.getByRole('region', { name: 'Health' }));
    expect(list.getAllByRole('tab')).toHaveLength(8);
    expect(list.getAllByRole('tab', { selected: true })).toHaveLength(1);
    expect(groupHeader('Advisor').getAttribute('aria-selected')).toBe('true');
    expect(groupHeader('Overview').getAttribute('aria-selected')).toBe('false');
    // The retro advisor section (lazy) renders its recommendations rail.
    expect(await screen.findByText('Recommendations')).toBeTruthy();
    await waitFor(() => expect(groupHeader('Advisor').textContent).toContain('2'));
    expect(screen.getAllByRole('radiogroup')).toHaveLength(1);
  });

  it('refetches with the new from/to when the range changes', async () => {
    const today = isoDay();
    renderAt('/health');
    await waitFor(() =>
      expect(api.fetchRetroAgents).toHaveBeenCalledWith({ from: addDays(today, -13), to: today }),
    );
    fireEvent.click(screen.getByRole('radio', { name: '30 d' }));
    await waitFor(() =>
      expect(api.fetchRetroAgents).toHaveBeenLastCalledWith({ from: addDays(today, -29), to: today }),
    );
    expect(screen.getByTestId('loc').textContent).toBe('/health?days=30');
    expect(screen.getByRole('radio', { name: '30 d' }).getAttribute('aria-checked')).toBe('true');
  });

  it('links the decision cells to Needs you and Learning proof [SC-7]', async () => {
    renderAt('/health');
    const waiting = await screen.findByRole('link', { name: /waiting on you/i });
    expect(waiting.getAttribute('href')).toBe('/needs-you?section=later');
    await waitFor(() => expect(waiting.textContent).toContain('1 Advisor finding · 1 agent rewrite to approve'));
    const because = screen.getByRole('link', { name: /because of you/i });
    expect(because.getAttribute('href')).toBe('/learning?tab=proof');
    expect(because.textContent).toContain('2 changes verified · 1 gathering proof');
    // The list's mono line: 60 runs, 10 % failed, down from 50 %.
    await waitFor(() => expect(screen.getByText('60 runs · 14 d · 10 % failed, down from 50 %')).toBeTruthy());
  });

  it('links the waiting cell into the project under /p/:slug [SC-7]', async () => {
    renderAt('/p/shop/health');
    const waiting = await screen.findByRole('link', { name: /waiting on you/i });
    expect(waiting.getAttribute('href')).toBe('/p/shop/needs-you?section=later');
  });

  it('renders the overview: one sentence, its numbers and the failed share by agent', async () => {
    renderAt('/health');
    expect(
      await screen.findByText(
        'The fleet is failing half as often as the 14 days before; almost all of the change is implementation-agent.',
      ),
    ).toBeTruthy();
    expect(screen.getByRole('heading', { level: 2, name: '60 runs in 14 days, 10 % failed — down from 50 %.' })).toBeTruthy();
    expect(screen.getByText('failed share by agent')).toBeTruthy();
  });

  it('opens the friction you can remove from the second row, with always allow', async () => {
    renderAt('/health');
    fireEvent.click(await screen.findByRole('button', { name: /Friction you can remove today/ }));
    expect(await screen.findByRole('button', { name: 'always allow Bash' })).toBeTruthy();
    expect(screen.getByText(/Same error 4 times in this window/)).toBeTruthy();
    expect(screen.getByTestId('loc').textContent).toBe('/health?item=removable');
  });

  it('opens one agent of the Agents group as a page', async () => {
    renderAt('/health?tab=agents&item=agent:implementation-agent');
    expect(
      await screen.findByRole('heading', { name: 'implementation-agent: 10 % of 60 runs failed, down from 50 %.' }),
    ).toBeTruthy();
    expect(screen.getByRole('button', { name: 'propose a change' })).toBeTruthy();
  });

  it('shows the auto mode permission check on the overview, alerting into Needs you [SC-7]', async () => {
    vi.mocked(api.fetchHealth).mockResolvedValue({
      status: 'ok',
      version: '0.2.1',
      db_size_bytes: 1,
      watching: true,
      autoModeClassifier: {
        noVerdictLastHour: 9,
        sessionsLastHour: 2,
        lastAt: new Date().toISOString(),
        alerting: true,
      },
    });
    renderAt('/p/shop/health');
    const row = await screen.findByRole('status', { name: 'Auto mode permission check' });
    expect(row.textContent).toContain('9 checks got no verdict in the last hour · in 2 sessions');
    expect(within(row).getByRole('link', { name: /alerting/ }).getAttribute('href')).toBe(
      '/p/shop/needs-you?section=later&kind=alerts',
    );
  });

  it('renders no auto mode row when the daemon does not report the field', async () => {
    vi.mocked(api.fetchHealth).mockResolvedValue({ status: 'ok', version: '0.2.0', db_size_bytes: 1, watching: true });
    renderAt('/health');
    await screen.findByRole('link', { name: /waiting on you/i });
    expect(screen.queryByRole('status', { name: 'Auto mode permission check' })).toBeNull();
  });

  it('keeps exactly one range control on the Agents tab', async () => {
    renderAt('/health?tab=agents');
    expect(await screen.findByText(/Agent scorecards/)).toBeTruthy();
    expect(screen.getAllByRole('radiogroup')).toHaveLength(1);
    expect(screen.queryByRole('button', { name: '14d' })).toBeNull();
    expect(screen.queryByRole('heading', { name: 'Retro' })).toBeNull();
  });

  it('keeps exactly one range control on the Cost tab', async () => {
    renderAt('/health?tab=cost');
    expect(await screen.findByText('Metric', {}, { timeout: 5000 })).toBeTruthy();
    expect(screen.getAllByRole('radiogroup')).toHaveLength(1);
    expect(screen.queryByRole('button', { name: '14d' })).toBeNull();
    expect(screen.queryByRole('heading', { name: 'Analytics' })).toBeNull();
  });
});

describe('standalone pages keep their own range row without props', () => {
  it('Retro with no props still renders its H1, presets and every section', async () => {
    const { Retro } = await import('../Retro');
    render(
      <MemoryRouter>
        <Retro />
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Retro' })).toBeTruthy();
    expect(screen.getByRole('button', { name: '14d' })).toBeTruthy();
    expect(await screen.findByText(/Agent scorecards/)).toBeTruthy();
    expect(await screen.findByText('Recommendations')).toBeTruthy();
    expect(await screen.findByText(/Friction board/)).toBeTruthy();
  });

  it('Retro with a section renders only that section', async () => {
    const { Retro } = await import('../Retro');
    render(
      <MemoryRouter>
        <Retro section="friction" range={{ from: '2026-09-01', to: '2026-09-28' }} />
      </MemoryRouter>,
    );
    expect(await screen.findByText(/Friction board/)).toBeTruthy();
    expect(screen.queryByRole('heading', { name: 'Retro' })).toBeNull();
    expect(screen.queryByText(/Agent scorecards/)).toBeNull();
    expect(screen.queryByText('Recommendations')).toBeNull();
    expect(api.fetchRetroAgents).not.toHaveBeenCalled();
    expect(api.fetchRetroFriction).toHaveBeenCalledWith({ from: '2026-09-01', to: '2026-09-28' });
  });

  it('Analytics with no props still renders its H1 and date presets', async () => {
    const { Analytics } = await import('../Analytics');
    render(
      <MemoryRouter>
        <Analytics />
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'Analytics' })).toBeTruthy();
    expect(screen.getByRole('button', { name: '14d' })).toBeTruthy();
  });
});

describe('friction triage', () => {
  const now = new Date().toISOString();
  const group = (key: string, example: string, count: number, triage?: object): object => ({
    key,
    example,
    count,
    last_ts: now,
    sessions: [],
    ...(triage !== undefined ? { triage } : {}),
  });
  const triagedResp = {
    ...frictionResp,
    error_groups: [
      group('m', 'muted failure', 9, {
        state: 'muted',
        reason: 'flaky upstream, nothing to fix',
        mutedUntil: '2026-08-10T00:00:00Z',
      }),
      group('t', 'tracked failure', 8, { state: 'tracked', recommendationId: 5 }),
      group('f', 'fix proposed failure', 7, { state: 'fix_proposed', recommendationId: 6 }),
      group('u', 'plain untriaged failure', 4),
      group('u2', 'explicit untriaged failure', 2, { state: 'untriaged' }),
    ],
  };

  beforeEach(() => {
    vi.mocked(api.fetchRetroFriction).mockResolvedValue(triagedResp as never);
    vi.mocked(api.unmuteFrictionGroup).mockResolvedValue(undefined);
  });

  function rowOrder(): string[] {
    return screen
      .getAllByRole('button')
      .filter((b) => b.hasAttribute('aria-expanded'))
      .map((b) => b.textContent ?? '')
      .filter((t) => t.includes('failure'));
  }

  it('renders each state as a chip and lists untriaged groups first', async () => {
    renderAt('/health?tab=friction');
    expect(await screen.findByText(/noise · until/)).toBeTruthy();
    expect(screen.getByText('tracked')).toBeTruthy();
    expect(screen.getByText('fix proposed')).toBeTruthy();
    const order = rowOrder();
    expect(order).toHaveLength(5);
    expect(order[0]).toContain('plain untriaged failure');
    expect(order[1]).toContain('explicit untriaged failure');
    expect(order[2]).toContain('fix proposed failure');
    expect(order[3]).toContain('tracked failure');
    expect(order[4]).toContain('muted failure');
    // Both untriaged rows, with and without a triage block, carry no chip.
    expect(order[0]).not.toMatch(/tracked|fix proposed|noise/);
    expect(order[1]).not.toMatch(/tracked|fix proposed|noise/);
  });

  it('shows the reason of a muted group once its row is expanded', async () => {
    renderAt('/health?tab=friction');
    const row = (await screen.findByText(/noise · until/)).closest('button') as HTMLElement;
    expect(screen.queryByText(/flaky upstream/)).toBeNull();
    fireEvent.click(row);
    expect(screen.getByText(/flaky upstream, nothing to fix/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'not noise: muted failure' })).toBeTruthy();
  });

  it('links tracked groups to the scoped Needs you advisor findings [SC-7]', async () => {
    renderAt('/p/shop/health?tab=friction');
    const row = (await screen.findByText('tracked')).closest('button') as HTMLElement;
    fireEvent.click(row);
    expect(screen.getByRole('link', { name: /open in Needs you/ }).getAttribute('href')).toBe(
      '/p/shop/needs-you?section=later&kind=advisor',
    );
  });

  it('links to the fleet Needs you advisor findings outside a project [SC-7]', async () => {
    renderAt('/health?tab=friction');
    const row = (await screen.findByText('fix proposed')).closest('button') as HTMLElement;
    fireEvent.click(row);
    expect(screen.getByRole('link', { name: /open in Needs you/ }).getAttribute('href')).toBe(
      '/needs-you?section=later&kind=advisor',
    );
  });

  it('unmutes with the group key; the panel and the tab count both show the fresh server state', async () => {
    renderAt('/health?tab=friction');
    fireEvent.click((await screen.findByText(/noise · until/)).closest('button') as HTMLElement);
    // After the unmute the server reports the group as untriaged.
    vi.mocked(api.fetchRetroFriction).mockResolvedValue({
      ...triagedResp,
      error_groups: [group('m', 'muted failure', 9), ...triagedResp.error_groups.slice(1)],
    } as never);
    fireEvent.click(screen.getByRole('button', { name: 'not noise: muted failure' }));
    await waitFor(() => expect(api.unmuteFrictionGroup).toHaveBeenCalledWith('m'));
    // The panel (Retro's own state) lost the chip …
    await waitFor(() => expect(screen.queryByText(/noise · until/)).toBeNull());
    // … and the tab count (Health's own state) gained the group: 1 denial + 3 untriaged.
    await waitFor(() => expect(groupHeader('Friction').textContent).toMatch(/4/));
  });

  it('disables every "not noise" button while one unmute is in flight', async () => {
    let release = (): void => undefined;
    vi.mocked(api.unmuteFrictionGroup).mockReturnValue(
      new Promise<void>((resolve) => {
        release = resolve;
      }),
    );
    vi.mocked(api.fetchRetroFriction).mockResolvedValue({
      ...frictionResp,
      error_groups: [
        group('m', 'muted failure', 9, { state: 'muted' }),
        group('m2', 'other muted failure', 3, { state: 'muted' }),
      ],
    } as never);
    renderAt('/health?tab=friction');
    await screen.findAllByText('noise');
    const row = (example: string): HTMLElement =>
      screen
        .getAllByRole('button')
        .find((b) => b.hasAttribute('aria-expanded') && b.querySelector('[data-chevron]') !== null && (b.textContent ?? '').trim().startsWith(example)) as HTMLElement;
    fireEvent.click(row('muted failure'));
    fireEvent.click(screen.getByRole('button', { name: 'not noise: muted failure' }));
    fireEvent.click(row('other muted failure'));
    const other = screen.getByRole('button', { name: 'not noise: other muted failure' }) as HTMLButtonElement;
    expect(other.disabled).toBe(true);
    fireEvent.click(other);
    expect(api.unmuteFrictionGroup).toHaveBeenCalledTimes(1);
    release();
    await waitFor(() => expect(other.disabled).toBe(false));
  });

  it('treats a state this client does not know as untriaged: no chip, listed first, counted', async () => {
    vi.mocked(api.fetchRetroFriction).mockResolvedValue({
      ...frictionResp,
      error_groups: [
        group('t', 'tracked failure', 8, { state: 'tracked', recommendationId: 5 }),
        group('s', 'snoozed failure', 5, { state: 'snoozed' }),
      ],
    } as never);
    renderAt('/health?tab=friction');
    expect(await screen.findByText('tracked')).toBeTruthy();
    expect(screen.queryByText('fix proposed')).toBeNull();
    const order = rowOrder();
    expect(order[0]).toContain('snoozed failure');
    expect(order[0]).not.toMatch(/tracked|fix proposed|noise/);
    // 1 uncovered denial + the group whose state is unknown.
    await waitFor(() => expect(groupHeader('Friction').textContent).toMatch(/2/));
  });

  it('shows an alert and does not refetch when the unmute fails', async () => {
    vi.mocked(api.unmuteFrictionGroup).mockRejectedValue(new Error('no active mute'));
    renderAt('/health?tab=friction');
    fireEvent.click((await screen.findByText(/noise · until/)).closest('button') as HTMLElement);
    const before = vi.mocked(api.fetchRetroFriction).mock.calls.length;
    fireEvent.click(screen.getByRole('button', { name: 'not noise: muted failure' }));
    expect((await screen.findByRole('alert')).textContent).toContain('no active mute');
    expect(vi.mocked(api.fetchRetroFriction).mock.calls.length).toBe(before);
  });

  it('does not offer a muted top group on the overview', async () => {
    renderAt('/health?item=removable');
    expect(await screen.findByText(/Same error 4 times in this window/)).toBeTruthy();
    expect(screen.queryByText(/Same error 9 times in this window/)).toBeNull();
  });

  it('counts only untriaged groups and uncovered denials on the Friction tab', async () => {
    renderAt('/health');
    // 1 uncovered denial + 2 untriaged groups; muted, tracked and fix_proposed are out.
    await waitFor(() => expect(groupHeader('Friction').textContent).toMatch(/3/));
    expect(groupHeader('Friction').textContent).not.toMatch(/[4-9]/);
  });
});

describe('friction triage trigger', () => {
  const now = new Date().toISOString();
  function triageRun(over: Partial<TriageRun> = {}): TriageRun {
    return {
      id: 7,
      trigger: 'operator',
      scopeProjectId: null,
      kinds: ['friction', 'agent'],
      status: 'running',
      total: 3,
      done: 1,
      applied: 0,
      suggested: 0,
      skipped: 0,
      failed: 0,
      rejected: 0,
      costUsd: 0,
      sessionUuids: [],
      error: '',
      startedAt: now,
      finishedAt: null,
      ...over,
    };
  }

  /** The strip has counted the fixture's one untriaged group and Health holds its one agent row. */
  async function ready(): Promise<void> {
    expect(await screen.findByText('1 untriaged group · agents are checked by rule')).toBeTruthy();
    await waitFor(() => expect(groupHeader('Agents').textContent).toMatch(/1/));
  }

  it('starts a friction + agent run capped at untriaged groups + agent rows, fleet-wide', async () => {
    vi.mocked(triageApi.startTriageRun).mockResolvedValue({ id: 7 });
    vi.mocked(triageApi.fetchActiveTriageRun).mockResolvedValueOnce(null).mockResolvedValue(triageRun());
    renderAt('/health?tab=friction');
    await ready();
    fireEvent.click(screen.getByRole('button', { name: 'run triage' }));
    // 1 untriaged group + 1 agent row.
    await waitFor(() =>
      expect(triageApi.startTriageRun).toHaveBeenCalledWith(null, { kinds: ['friction', 'agent'], cap: 2 }),
    );
    // Progress shows while the run is active, and no second run is offered.
    expect((await screen.findByRole('status')).textContent).toBe('triage running · 1 of 3');
    expect(screen.queryByRole('button', { name: 'run triage' })).toBeNull();
  });

  it('starts the run in the project under /p/:slug', async () => {
    vi.mocked(triageApi.startTriageRun).mockResolvedValue({ id: 7 });
    vi.mocked(triageApi.fetchActiveTriageRun).mockResolvedValueOnce(null).mockResolvedValue(triageRun());
    renderAt('/p/shop/health?tab=friction');
    await ready();
    fireEvent.click(screen.getByRole('button', { name: 'run triage' }));
    await waitFor(() =>
      expect(triageApi.startTriageRun).toHaveBeenCalledWith('shop', { kinds: ['friction', 'agent'], cap: 2 }),
    );
  });

  it('refetches friction when the run ends: the result shows and the tab count follows the server', async () => {
    vi.mocked(triageApi.startTriageRun).mockResolvedValue({ id: 7 });
    // A fast run: over before the first poll.
    vi.mocked(triageApi.fetchTriageRun).mockResolvedValue(
      triageRun({ status: 'ok', done: 2, total: 2, applied: 1, finishedAt: now }),
    );
    renderAt('/health?tab=friction');
    await ready();
    // 1 uncovered denial + 1 untriaged group.
    expect(groupHeader('Friction').textContent).toMatch(/2/);
    const before = vi.mocked(api.fetchRetroFriction).mock.calls.length;
    // The run muted the group: the server reports it so.
    vi.mocked(api.fetchRetroFriction).mockResolvedValue({
      ...frictionResp,
      error_groups: [{ ...frictionResp.error_groups[0], triage: { state: 'muted', mutedUntil: now } }],
    } as never);
    fireEvent.click(screen.getByRole('button', { name: 'run triage' }));
    expect((await screen.findByText(/agent closed 1/)).textContent).toBe('agent closed 1 · left 0 suggestions');
    // Health's copy and the embedded Retro panel's copy are both refetched.
    await waitFor(() => expect(vi.mocked(api.fetchRetroFriction).mock.calls.length).toBe(before + 2));
    await waitFor(() => expect(groupHeader('Friction').textContent).not.toMatch(/2/));
    expect(groupHeader('Friction').textContent).toMatch(/1/);
    expect(await screen.findByText(/noise · until/)).toBeTruthy();
    expect(screen.getByText('no untriaged groups · agents are checked by rule')).toBeTruthy();
  });

  it('a 409 follows the active run: its progress shows, nothing else starts, no error', async () => {
    vi.mocked(triageApi.startTriageRun).mockRejectedValue(new triageApi.TriageBusyError(3));
    vi.mocked(triageApi.fetchActiveTriageRun)
      .mockResolvedValueOnce(null)
      .mockResolvedValue(triageRun({ id: 3, kinds: ['classifier'], done: 4, total: 9 }));
    renderAt('/health?tab=friction');
    await ready();
    fireEvent.click(screen.getByRole('button', { name: 'run triage' }));
    expect((await screen.findByRole('status')).textContent).toBe('triage running · 4 of 9');
    expect(triageApi.startTriageRun).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('shows a run already in flight when the tab opens', async () => {
    vi.mocked(triageApi.fetchActiveTriageRun).mockResolvedValue(triageRun({ done: 2, total: 5 }));
    renderAt('/health?tab=friction');
    expect((await screen.findByRole('status')).textContent).toBe('triage running · 2 of 5');
    expect(screen.queryByRole('button', { name: 'run triage' })).toBeNull();
  });

  it('is absent on the other tabs and asks nothing about runs there', async () => {
    renderAt('/health?tab=agents');
    expect(await screen.findByText(/Agent scorecards/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'run triage' })).toBeNull();
    cleanup();
    renderAt('/health?item=removable');
    expect(await screen.findByText(/Same error 4 times in this window/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'run triage' })).toBeNull();
    expect(triageApi.fetchActiveTriageRun).not.toHaveBeenCalled();
  });
});
