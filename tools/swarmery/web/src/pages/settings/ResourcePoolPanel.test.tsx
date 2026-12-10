// @vitest-environment jsdom
//
// Settings → Resources. The claims:
//
//   1. Usage: sessions, workers and memory each show limit, reserved, used (not
//      for sessions) and free; an off rule shows "off"; overReserved raises the
//      banner and the warnings are listed under it.
//   2. Holders: each row shows its reservation beside its actual usage; a null
//      actual is "—"; actual above the budget is amber. Unpooled sessions get
//      their own table, and an empty state while the field is absent.
//   3. Refusals: at most 20, newest first, each with resource, free and requested.
//   4. Editor: one source badge per value, Reset on stored rows only, a 422 shown
//      inline on its row with the key and bounds; a save refetches everything.
//   5. Preset + log: the button is disabled with nothing to change, the confirm
//      lists the differing keys, apply POSTs and refetches; log rows show stored
//      and in-force old → new and the origin.
//   6. /settings?tab=resources renders the panel; the pool is polled every 5 s
//      and the poll stops on unmount.

import { act, cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  PoolHolder,
  PoolRecommended,
  PoolRefusal,
  PoolSettingChange,
  PoolSettings,
  ResourcePoolStatus,
} from '../../api/resourcePool';
import * as client from '../../api/resourcePool';
import { ThemeProvider } from '../../lib/theme';
import { Settings } from '../Settings';
import { POLL_MS, ResourcePoolPanel } from './ResourcePoolPanel';

vi.mock('../../api/resourcePool', async (importActual) => {
  const actual = await importActual<typeof import('../../api/resourcePool')>();
  return {
    ...actual,
    fetchResourcePool: vi.fn(),
    fetchPoolSettings: vi.fn(),
    fetchPoolSettingsLog: vi.fn(),
    fetchPoolRecommended: vi.fn(),
    putPoolSetting: vi.fn(),
    deletePoolSetting: vi.fn(),
    applyPoolRecommended: vi.fn(),
  };
});

const api = vi.mocked(client);

const NOW = Date.now();
const iso = (secondsAgo: number): string => new Date(NOW - secondsAgo * 1000).toISOString();

function holder(over: Partial<PoolHolder> = {}): PoolHolder {
  return {
    key: 'phaserun:7',
    engine: 'phaserun',
    id: 7,
    uuid: 'uuid-7',
    kind: 'phase',
    workers: 2,
    memMb: 2048,
    budgetWorkers: 2,
    budgetMemMb: 2048,
    requested: null,
    source: '',
    since: iso(600),
    actual: { procs: 5, workers: 1, rssMb: 700, sampledAt: iso(10) },
    ...over,
  };
}

function status(over: Partial<ResourcePoolStatus> = {}): ResourcePoolStatus {
  return {
    limits: { maxSessions: 6, workers: 8, memMb: 16384, workersOff: false, memOff: false },
    sessions: { limit: 6, reserved: 2, free: 4 },
    workers: { limit: 8, reserved: 3, used: 1, free: 5 },
    memory: { limit: 16384, reserved: 4096, used: 700, free: 12288 },
    overReserved: false,
    holders: [holder()],
    refusals: [],
    warnings: [],
    ...over,
  };
}

const SETTINGS: PoolSettings = {
  machine: { numCPU: 10, ramMb: 32768 },
  values: [
    {
      key: 'sessions.max',
      effective: '6',
      source: 'stored',
      stored: '6',
      envVar: 'SWARMERY_SESSIONS_MAX',
      min: '1',
      max: '32',
      unit: '',
    },
    {
      key: 'pool.workers',
      effective: '8',
      source: 'env',
      stored: null,
      envVar: 'SWARMERY_POOL_WORKERS',
      min: '1',
      max: '10',
      unit: 'workers',
    },
    {
      key: 'pool.mem_mb',
      effective: '16384',
      source: 'default',
      stored: null,
      envVar: 'SWARMERY_POOL_MEM_MB',
      min: '1024',
      max: '32768',
      unit: 'MB',
    },
  ],
  warnings: [],
};

const LOG: PoolSettingChange[] = [
  {
    id: 2,
    key: 'sessions.max',
    oldValue: null,
    newValue: '6',
    oldEffective: '4',
    newEffective: '6',
    origin: 'api',
    changedAt: iso(60),
  },
  {
    id: 1,
    key: 'pool.workers',
    oldValue: '3',
    newValue: null,
    oldEffective: '3',
    newEffective: '8',
    origin: 'preset',
    changedAt: iso(3600),
  },
];

const NO_DIFF: PoolRecommended = { values: { 'pool.workers': '8' }, differs: [] };

beforeEach(() => {
  vi.clearAllMocks();
  api.fetchResourcePool.mockResolvedValue(status());
  api.fetchPoolSettings.mockResolvedValue(SETTINGS);
  api.fetchPoolSettingsLog.mockResolvedValue(LOG);
  api.fetchPoolRecommended.mockResolvedValue(NO_DIFF);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

function renderPanel(): ReturnType<typeof render> {
  return render(
    <MemoryRouter>
      <ResourcePoolPanel />
    </MemoryRouter>,
  );
}

async function ready(): Promise<void> {
  await screen.findByTestId('usage-sessions');
  await screen.findByTestId('setting-sessions.max');
}

function cells(testId: string): string[] {
  return within(screen.getByTestId(testId))
    .getAllByRole('cell')
    .map((c) => c.textContent ?? '');
}

describe('ResourcePoolPanel — usage', () => {
  it('shows limit, reserved, used and free for workers and memory; sessions have no used', async () => {
    renderPanel();
    await ready();
    expect(cells('usage-sessions')).toEqual(['6', '2', '—', '4']);
    expect(cells('usage-workers')).toEqual(['8', '3', '1', '5']);
    expect(cells('usage-memory')).toEqual(['16384 MB (16.0 GB)', '4096 MB (4.0 GB)', '700 MB', '12288 MB (12.0 GB)']);
  });

  it('shows "off" for a rule that is off', async () => {
    api.fetchResourcePool.mockResolvedValue(
      status({ limits: { maxSessions: 6, workers: 0, memMb: 0, workersOff: true, memOff: true } }),
    );
    renderPanel();
    await ready();
    expect(cells('usage-workers')).toEqual(['off']);
    expect(cells('usage-memory')).toEqual(['off']);
    expect(cells('usage-sessions')).toEqual(['6', '2', '—', '4']);
  });

  it('raises the over-reserved banner and lists the warnings', async () => {
    renderPanel();
    await ready();
    expect(screen.queryByText(/reserved exceeds the limit/)).toBeNull();
    cleanup();
    api.fetchResourcePool.mockResolvedValue(status({ overReserved: true, warnings: ['pool.workers above the CPUs'] }));
    renderPanel();
    await ready();
    expect(screen.getByText('reserved exceeds the limit — new sessions are refused until runs finish')).toBeTruthy();
    expect(screen.getByText('pool.workers above the CPUs')).toBeTruthy();
  });
});

describe('ResourcePoolPanel — holders and unpooled', () => {
  it('shows each reservation beside its actual usage, "—" for a null actual', async () => {
    api.fetchResourcePool.mockResolvedValue(
      status({
        holders: [
          holder({ requested: { workers: 4, memMb: 4096 }, source: 'phase-doc' }),
          holder({ key: 'dispatch:3', engine: 'dispatch', id: 3, uuid: '', kind: 'task', actual: null }),
        ],
      }),
    );
    renderPanel();
    await ready();
    const first = cells('holder-phaserun:7');
    expect(first[1]).toBe('phase');
    expect(first[2]).toBe('2 / 2048 MB (2.0 GB)'); // reserved
    expect(first[3]).toBe('2 / 2048 MB (2.0 GB)'); // budget
    expect(first[4]).toBe('4 / 4096 MB (4.0 GB) · phase-doc'); // requested
    expect(first[5]).toMatch(/^5 procs · 1 workers · 700 MB · \d+ s ago$/); // actual
    const link = within(screen.getByTestId('holder-phaserun:7')).getByRole('link', { name: 'phaserun #7' });
    expect(link.getAttribute('href')).toBe('/sessions/uuid-7');

    const second = cells('holder-dispatch:3');
    expect(second[0]).toBe('dispatch #3');
    expect(within(screen.getByTestId('holder-dispatch:3')).queryByRole('link')).toBeNull();
    expect(second[4]).toBe('—');
    expect(second[5]).toBe('—');
  });

  it('tints an actual usage above the budget amber', async () => {
    api.fetchResourcePool.mockResolvedValue(
      status({ holders: [holder({ actual: { procs: 9, workers: 4, rssMb: 700, sampledAt: iso(5) } })] }),
    );
    renderPanel();
    await ready();
    const over = within(screen.getByTestId('holder-phaserun:7')).getByText(/9 procs/);
    expect(over.getAttribute('data-over')).toBe('true');
    expect(over.className).toContain('text-amber');
  });

  it('shows "none" while unpooled is absent, and its own table without a reserved column once present', async () => {
    renderPanel();
    await ready();
    expect(screen.getByText('Not governed by the pool')).toBeTruthy();
    expect(screen.getByText('none')).toBeTruthy();
    cleanup();
    api.fetchResourcePool.mockResolvedValue(
      status({ unpooled: [holder({ key: 'ext:1', engine: 'interactive', id: 1, uuid: 'u-1', kind: 'session' })] }),
    );
    renderPanel();
    await ready();
    expect(screen.queryByText('none')).toBeNull();
    expect(cells('holder-ext:1')).toHaveLength(5);
    expect(cells('holder-phaserun:7')).toHaveLength(6);
  });
});

describe('ResourcePoolPanel — refusals', () => {
  it('lists at most 20, newest first, each with resource, free and requested', async () => {
    const refusals: PoolRefusal[] = Array.from({ length: 25 }, (_, i) => ({
      at: iso(100 + i * 10), // i = 0 is the newest
      key: `phaserun:${String(i)}`,
      kind: 'phase',
      resource: i % 2 === 0 ? 'workers' : 'memory',
      free: i,
      requested: i + 3,
    }));
    // Shuffle so the order on screen is the panel's, not the fixture's.
    api.fetchResourcePool.mockResolvedValue(status({ refusals: [...refusals].reverse() }));
    renderPanel();
    await ready();
    const rows = screen.getAllByTestId('refusal');
    expect(rows).toHaveLength(20);
    const first = within(rows[0] as HTMLElement)
      .getAllByRole('cell')
      .map((c) => c.textContent);
    expect(first.slice(1)).toEqual(['phase', 'phaserun:0', 'workers', '0 / 3']);
    const last = within(rows[19] as HTMLElement)
      .getAllByRole('cell')
      .map((c) => c.textContent);
    expect(last.slice(2)).toEqual(['phaserun:19', 'memory', '19 / 22']);
  });

  it('shows the empty state when nothing was refused', async () => {
    renderPanel();
    await ready();
    expect(screen.getByText('no refusals since the daemon started')).toBeTruthy();
  });

  it('renders a pressure refusal\'s own reason instead of free/requested', async () => {
    const refusals: PoolRefusal[] = [
      {
        at: iso(5),
        key: 'phaserun:9',
        kind: 'phase',
        resource: 'pressure',
        free: 0,
        requested: 0,
        detail: 'machine busy (load 41/24)',
      },
    ];
    api.fetchResourcePool.mockResolvedValue(status({ refusals }));
    renderPanel();
    await ready();
    const row = screen.getByTestId('refusal');
    expect(within(row).getByText('pressure')).toBeTruthy();
    expect(within(row).getByTestId('refusal-detail').textContent).toBe('machine busy (load 41/24)');
  });
});

describe('ResourcePoolPanel — settings editor', () => {
  it('shows one source badge per value and Reset only on stored rows', async () => {
    renderPanel();
    await ready();
    const badges = screen.getAllByTestId('source-badge');
    expect(badges.map((b) => b.getAttribute('data-source'))).toEqual(['stored', 'env', 'default']);
    expect(badges.map((b) => b.textContent)).toEqual(['stored', 'env SWARMERY_POOL_WORKERS', 'default']);
    expect(within(screen.getByTestId('setting-sessions.max')).getByRole('button', { name: 'Reset' })).toBeTruthy();
    expect(within(screen.getByTestId('setting-pool.workers')).queryByRole('button', { name: 'Reset' })).toBeNull();
    expect(within(screen.getByTestId('setting-pool.mem_mb')).queryByRole('button', { name: 'Reset' })).toBeNull();
    expect(within(screen.getByTestId('setting-pool.workers')).getByText('1–10 workers')).toBeTruthy();
    expect(screen.getByTestId('pool-machine').textContent).toBe('this machine: 10 CPUs · 32768 MB (32.0 GB) RAM');
  });

  it('shows a 422 inline on its row with the key and bounds, other rows untouched', async () => {
    api.putPoolSetting.mockRejectedValue(
      new client.PoolSettingError({
        error: 'out of range',
        code: 'setting-out-of-bounds',
        key: 'pool.workers',
        min: '1',
        max: '10',
        unit: 'workers',
      }),
    );
    renderPanel();
    await ready();
    const row = screen.getByTestId('setting-pool.workers');
    fireEvent.change(within(row).getByLabelText('pool.workers'), { target: { value: '99' } });
    fireEvent.click(within(row).getByRole('button', { name: 'Save' }));
    const alert = await within(row).findByRole('alert');
    expect(alert.textContent).toBe('pool.workers: out of range (1–10 workers)');
    expect(api.putPoolSetting).toHaveBeenCalledWith('pool.workers', '99');
    expect(within(screen.getByTestId('setting-sessions.max')).queryByRole('alert')).toBeNull();
    expect(within(screen.getByTestId('setting-pool.mem_mb')).queryByRole('alert')).toBeNull();
    // A refused write refetches nothing.
    expect(api.fetchPoolSettings).toHaveBeenCalledTimes(1);
  });

  it('refetches settings, the log and the pool after a successful save and a reset', async () => {
    api.putPoolSetting.mockResolvedValue({ ...SETTINGS.values[1], effective: '4', source: 'stored', stored: '4' } as never);
    api.deletePoolSetting.mockResolvedValue(SETTINGS.values[0] as never);
    renderPanel();
    await ready();
    const poolCalls = api.fetchResourcePool.mock.calls.length;
    const row = screen.getByTestId('setting-pool.workers');
    fireEvent.change(within(row).getByLabelText('pool.workers'), { target: { value: '4' } });
    fireEvent.click(within(row).getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(api.fetchPoolSettings).toHaveBeenCalledTimes(2));
    expect(api.fetchPoolSettingsLog).toHaveBeenCalledTimes(2);
    expect(api.fetchResourcePool.mock.calls.length).toBeGreaterThan(poolCalls);

    fireEvent.click(within(screen.getByTestId('setting-sessions.max')).getByRole('button', { name: 'Reset' }));
    await waitFor(() => expect(api.fetchPoolSettings).toHaveBeenCalledTimes(3));
    expect(api.deletePoolSetting).toHaveBeenCalledWith('sessions.max');
    expect(api.fetchPoolSettingsLog).toHaveBeenCalledTimes(3);
  });
});

describe('ResourcePoolPanel — preset and change log', () => {
  it('disables the preset button when nothing differs', async () => {
    renderPanel();
    await ready();
    const button = screen.getByRole('button', { name: 'Apply recommended preset' }) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
  });

  it('confirms with the differing keys, then POSTs and refetches', async () => {
    api.fetchPoolRecommended.mockResolvedValue({
      values: { 'pool.workers': '6', 'pool.mem_mb': '12288', 'sessions.max': '6' },
      differs: ['pool.workers', 'pool.mem_mb'],
    });
    api.applyPoolRecommended.mockResolvedValue(SETTINGS);
    renderPanel();
    await ready();
    const button = (await screen.findByRole('button', { name: 'Apply recommended preset' })) as HTMLButtonElement;
    await waitFor(() => expect(button.disabled).toBe(false));
    fireEvent.click(button);
    const confirm = screen.getByRole('group', { name: 'confirm the recommended preset' });
    expect(within(confirm).getAllByTestId('preset-diff').map((li) => li.textContent)).toEqual([
      'pool.workers: 8 → 6',
      'pool.mem_mb: 16384 → 12288',
    ]);
    expect(api.applyPoolRecommended).not.toHaveBeenCalled();
    fireEvent.click(within(confirm).getByRole('button', { name: 'Apply' }));
    await waitFor(() => expect(api.applyPoolRecommended).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(api.fetchPoolSettings).toHaveBeenCalledTimes(2));
    expect(api.fetchPoolSettingsLog).toHaveBeenCalledTimes(2);
    expect(api.fetchPoolRecommended).toHaveBeenCalledTimes(2);
    await waitFor(() => expect(screen.queryByRole('group', { name: 'confirm the recommended preset' })).toBeNull());
  });

  it('lists the change log with stored and in-force old → new and the origin', async () => {
    renderPanel();
    await ready();
    const rows = await screen.findAllByTestId('change');
    expect(rows).toHaveLength(2);
    const texts = rows.map((r) =>
      within(r)
        .getAllByRole('cell')
        .slice(1)
        .map((c) => c.textContent),
    );
    expect(texts[0]).toEqual(['sessions.max', 'unset → 6', '4 → 6', 'api']);
    expect(texts[1]).toEqual(['pool.workers', '3 → unset', '3 → 8', 'preset']);
  });
});

describe('ResourcePoolPanel — route and refresh', () => {
  it('renders on /settings?tab=resources', async () => {
    render(
      <ThemeProvider>
        <MemoryRouter initialEntries={['/settings?tab=resources']}>
          <Settings />
        </MemoryRouter>
      </ThemeProvider>,
    );
    expect(screen.getByRole('heading', { name: 'Resources' })).toBeTruthy();
    await ready();
    expect(api.fetchResourcePool).toHaveBeenCalled();
  });

  it('polls the pool every 5 s while mounted and stops on unmount', async () => {
    vi.useFakeTimers();
    const { unmount } = renderPanel();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(api.fetchResourcePool).toHaveBeenCalledTimes(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(POLL_MS);
    });
    expect(api.fetchResourcePool).toHaveBeenCalledTimes(2);
    // Settings are not polled.
    expect(api.fetchPoolSettings).toHaveBeenCalledTimes(1);
    unmount();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(POLL_MS * 3);
    });
    expect(api.fetchResourcePool).toHaveBeenCalledTimes(2);
  });
});
