// @vitest-environment jsdom
//
// ResourcesTab: the host meters render with aria values, the Swarmery rows
// and totals show, the Spotlight hint appears only when mdworker is present,
// and the pool section follows swarmery.pool.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SystemResources } from '../../api/systemResources';
import * as api from '../../api/systemResources';
import { cleanup, render, screen, within } from '../../test/render';
import { ResourcesTab } from './ResourcesTab';

vi.mock('../../api/systemResources', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/systemResources')>();
  return { ...actual, fetchSystemResources: vi.fn() };
});

const BASE: SystemResources = {
  host: {
    numCpu: 10,
    load: [1.2, 1.5, 1.4],
    cpuBusyPct: 23.5,
    ram: { totalMb: 32768, availMb: 18000, usedMb: 14768 },
    swap: { usedMb: 0, totalMb: 2048 },
    disk: { freeMb: 200_000, totalMb: 500_000 },
  },
  swarmery: {
    daemon: { cpuPct: 4.2, rssMb: 180 },
    sessions: [{ uuid: 'u1', kind: 'phase', cpuPct: 10, rssMb: 300, procs: 3, workers: 2 }],
    totals: { cpuPct: 14.2, rssMb: 480 },
    storage: { dbMb: 120, walMb: 2, worktreesMb: 900, worktreesSampledAt: '2026-01-01T00:00:00Z' },
    pool: null,
  },
  other: [{ name: 'chrome', count: 12, cpuPct: 40, rssMb: 2000 }],
  history: [
    { at: '2026-01-01T00:00:00Z', load1: 1, cpuBusyPct: 10, ramAvailMb: 18000, swarmeryCpuPct: 4, swarmeryRssMb: 400 },
    { at: '2026-01-01T00:00:10Z', load1: 1.2, cpuBusyPct: 23.5, ramAvailMb: 18000, swarmeryCpuPct: 14.2, swarmeryRssMb: 480 },
  ],
};

function renderTab(): ReturnType<typeof render> {
  return render(
    <MemoryRouter>
      <ResourcesTab />
    </MemoryRouter>,
  );
}

afterEach(cleanup);
beforeEach(() => {
  vi.mocked(api.fetchSystemResources).mockReset();
});

describe('ResourcesTab', () => {
  it('renders the host meters with aria values, Swarmery rows and totals', async () => {
    vi.mocked(api.fetchSystemResources).mockResolvedValue(BASE);
    renderTab();

    const cpuMeter = await screen.findByRole('meter', { name: 'CPU' });
    expect(cpuMeter.getAttribute('aria-valuenow')).toBe('24');
    expect(cpuMeter.getAttribute('aria-valuemin')).toBe('0');
    expect(cpuMeter.getAttribute('aria-valuemax')).toBe('100');
    expect(screen.getByRole('meter', { name: 'RAM' })).toBeTruthy();
    expect(screen.getByRole('meter', { name: 'Swap' })).toBeTruthy();
    expect(screen.getByRole('meter', { name: 'Disk free' })).toBeTruthy();

    const table = screen.getByText('What Swarmery itself is using').closest('table') ?? screen.getAllByRole('table')[0];
    expect(table).toBeTruthy();
    expect(screen.getByText('phase')).toBeTruthy();
    const totalsRow = screen.getByTestId('totals-row');
    expect(within(totalsRow).getByText('14.2 %')).toBeTruthy();
    expect(screen.getByTestId('storage-row')).toBeTruthy();
  });

  it('shows the Spotlight hint only when mdworker is present', async () => {
    vi.mocked(api.fetchSystemResources).mockResolvedValue({
      ...BASE,
      other: [...BASE.other, { name: 'mdworker_shared', count: 2, cpuPct: 90, rssMb: 300 }],
    });
    renderTab();
    expect(await screen.findByText(/Spotlight is indexing/)).toBeTruthy();
  });

  it('hides the Spotlight hint when no mdworker process is reported', async () => {
    vi.mocked(api.fetchSystemResources).mockResolvedValue(BASE);
    renderTab();
    await screen.findByTestId('other-chrome');
    expect(screen.queryByText(/Spotlight is indexing/)).toBeNull();
  });

  it('renders the pool section only when swarmery.pool is present', async () => {
    vi.mocked(api.fetchSystemResources).mockResolvedValue(BASE);
    renderTab();
    await screen.findByTestId('totals-row');
    expect(screen.queryByText('Change limits →')).toBeNull();
  });

  it('shows the server error', async () => {
    vi.mocked(api.fetchSystemResources).mockRejectedValue(new Error('resources: host read failed'));
    renderTab();
    expect((await screen.findByRole('alert')).textContent).toContain('resources: host read failed');
  });
});
