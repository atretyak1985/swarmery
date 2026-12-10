// @vitest-environment jsdom
//
// Settings → This machine → Daemon (settings registry, Phase 4). The claims:
//
//   1. Groups render in the registry's order, the kill switch pinned first in
//      its group with its warning line.
//   2. Groups start collapsed: no row is visible until its group is opened.
//   3. The search box filters over env name and description, and opens the
//      groups that still have a match.
//   4. "Changed from default only" is on when any key is changed, and hides
//      the default-valued keys until it is switched off.
//   5. A locked key has no editor, says "set via environment only" and gives
//      the reason; a pool key links to Resources instead.
//   6. A secret shows set / unset only — never its value.
//   7. Save PUTs the value and the row's source chip becomes `stored`.
//   8. An invalid int blocks the save, with the reason on the row.
//   9. A pendingRestart key raises the restart banner with the command.
//  10. The project / phase block lists the catalogue read-only, with links.

import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DaemonSetting, DaemonSettings as DaemonSettingsPayload, SettingsCatalog } from '../../api/daemonSettings';
import * as client from '../../api/daemonSettings';
import { cleanup, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { DaemonSettings } from './DaemonSettings';

vi.mock('../../api/daemonSettings', async (importActual) => {
  const actual = await importActual<typeof import('../../api/daemonSettings')>();
  return {
    ...actual,
    fetchDaemonSettings: vi.fn(),
    putDaemonSetting: vi.fn(),
    deleteDaemonSetting: vi.fn(),
    fetchDaemonSettingsLog: vi.fn(),
    fetchSettingsCatalog: vi.fn(),
  };
});

const api = vi.mocked(client);

function setting(over: Partial<DaemonSetting> & Pick<DaemonSetting, 'env' | 'group'>): DaemonSetting {
  return {
    type: 'string',
    enum: [],
    description: '',
    effective: '',
    source: 'default',
    stored: null,
    envSet: false,
    editable: true,
    secret: false,
    set: false,
    reload: 'live',
    pendingRestart: false,
    poolKey: '',
    ...over,
  };
}

const ROWS: DaemonSetting[] = [
  setting({
    env: 'SWARMERY_CLAUDE_BIN',
    group: 'paths',
    description: 'Path of the claude binary the daemon spawns.',
    effective: '/opt/bin/claude',
    source: 'env',
    envSet: true,
    editable: false,
    set: true,
    reload: 'restart',
  }),
  setting({
    env: 'SWARMERY_EVAL_CONTOUR',
    group: 'verification',
    type: 'bool',
    description: 'Whether the eval contour runs.',
    effective: 'on',
    set: true,
  }),
  setting({
    env: 'SWARMERY_MAX_SESSIONS',
    group: 'resources',
    type: 'int',
    description: 'Concurrent sessions the pool admits.',
    effective: '6',
    source: 'stored',
    stored: '6',
    editable: false,
    set: true,
    poolKey: 'sessions.max',
  }),
  setting({
    env: 'SWARMERY_NOTIFY_URL',
    group: 'notifications',
    description: 'Webhook URL notifications are POSTed to.',
    effective: '',
    source: 'env',
    envSet: true,
    editable: false,
    secret: true,
    set: true,
    reload: 'restart',
  }),
  setting({
    env: 'SWARMERY_QUALITY_GATES',
    group: 'verification',
    type: 'bool',
    description: 'Kill switch for the proportional quality gates.',
    effective: 'on',
    set: true,
  }),
  setting({
    env: 'SWARMERY_QUOTA_FLOOR',
    group: 'resources',
    type: 'float',
    description: 'Percent of quota headroom below which a run is refused.',
    effective: '15',
    source: 'stored',
    stored: '15',
    set: true,
  }),
  setting({
    env: 'SWARMERY_RESCRUB_BATCH',
    group: 'retention',
    type: 'int',
    description: 'Rows the background rescrub reads per batch.',
    effective: '500',
    set: true,
    reload: 'restart',
  }),
  setting({
    env: 'SWARMERY_USAGE_OAUTH',
    group: 'resources',
    type: 'bool',
    description: 'Switches the OAuth usage surface.',
    effective: '',
    editable: false,
    secret: true,
    set: false,
  }),
];

function payload(rows: DaemonSetting[] = ROWS): DaemonSettingsPayload {
  return { values: rows, warnings: [] };
}

const CATALOG: SettingsCatalog = {
  project: [
    {
      key: 'quality',
      group: 'project',
      type: 'object',
      enum: [],
      description: 'The project-wide quality level.',
      default: '',
      link: 'project-settings#quality',
    },
  ],
  phase: [
    {
      key: '**TDD:**',
      group: 'phase',
      type: 'enum',
      enum: ['on', 'off'],
      description: 'Whether the phase is written test-first.',
      default: 'off',
      link: 'plan-format#header-rows',
    },
  ],
  warnings: [],
};

function renderIt(): void {
  render(
    <MemoryRouter>
      <DaemonSettings />
    </MemoryRouter>,
  );
}

const row = (env: string): HTMLElement => screen.getByTestId(`daemon-setting-${env}`);
const groupButton = (name: string): HTMLElement => screen.getByRole('button', { name: new RegExp(`^${name}\\b`, 'i') });
const changedOnly = (): HTMLElement => screen.getByRole('checkbox', { name: /changed from default only/i });

async function ready(): Promise<void> {
  await screen.findByRole('searchbox', { name: /search daemon settings/i });
}

/** Switches "changed only" off so default-valued keys are listed too. */
function showAll(): void {
  const box = changedOnly() as HTMLInputElement;
  if (box.checked) fireEvent.click(box);
}

beforeEach(() => {
  api.fetchDaemonSettings.mockResolvedValue(payload());
  api.fetchDaemonSettingsLog.mockResolvedValue([]);
  api.fetchSettingsCatalog.mockResolvedValue(CATALOG);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('DaemonSettings', () => {
  it('renders one group per registry group in order, the kill switch pinned first with its warning', async () => {
    renderIt();
    await ready();
    showAll();
    const names = screen
      .getAllByTestId('daemon-settings-group')
      .map((g) => g.getAttribute('data-group'));
    expect(names).toEqual(['verification', 'notifications', 'paths', 'retention', 'resources']);

    fireEvent.click(groupButton('verification'));
    const group = screen.getAllByTestId('daemon-settings-group').find((g) => g.getAttribute('data-group') === 'verification');
    const rows = within(group as HTMLElement).getAllByTestId(/^daemon-setting-/);
    expect(rows[0]?.getAttribute('data-testid')).toBe('daemon-setting-SWARMERY_QUALITY_GATES');
    expect(within(rows[0] as HTMLElement).getByText(/turns every quality gate off for all projects/i)).toBeTruthy();
  });

  it('starts with every group collapsed', async () => {
    renderIt();
    await ready();
    showAll();
    for (const g of screen.getAllByTestId('daemon-settings-group')) {
      expect(within(g).getByRole('button', { expanded: false })).toBeTruthy();
    }
    expect(screen.queryByTestId('daemon-setting-SWARMERY_RESCRUB_BATCH')).toBeNull();
    fireEvent.click(groupButton('retention'));
    expect(row('SWARMERY_RESCRUB_BATCH')).toBeTruthy();
    expect(groupButton('retention').getAttribute('aria-expanded')).toBe('true');
  });

  it('filters by env name and description, opening the groups that match', async () => {
    renderIt();
    await ready();
    showAll();
    fireEvent.change(screen.getByRole('searchbox', { name: /search daemon settings/i }), {
      target: { value: 'rescrub' },
    });
    expect(row('SWARMERY_RESCRUB_BATCH')).toBeTruthy();
    expect(screen.queryByTestId('daemon-setting-SWARMERY_QUOTA_FLOOR')).toBeNull();
    expect(screen.queryByRole('button', { name: /^resources\b/i })).toBeNull();

    // A description match counts too.
    fireEvent.change(screen.getByRole('searchbox', { name: /search daemon settings/i }), {
      target: { value: 'webhook' },
    });
    expect(row('SWARMERY_NOTIFY_URL')).toBeTruthy();
    expect(screen.queryByTestId('daemon-setting-SWARMERY_RESCRUB_BATCH')).toBeNull();
  });

  it('"changed from default only" starts on when a key is changed and hides default-valued keys', async () => {
    renderIt();
    await ready();
    expect((changedOnly() as HTMLInputElement).checked).toBe(true);
    // retention holds only a default-valued key, so the whole group is hidden.
    expect(screen.queryByRole('button', { name: /^retention\b/i })).toBeNull();
    fireEvent.click(groupButton('resources'));
    expect(row('SWARMERY_QUOTA_FLOOR')).toBeTruthy();
    expect(screen.queryByTestId('daemon-setting-SWARMERY_USAGE_OAUTH')).toBeNull();

    fireEvent.click(changedOnly());
    expect(groupButton('retention')).toBeTruthy();
    expect(row('SWARMERY_USAGE_OAUTH')).toBeTruthy();
  });

  it('shows a locked key without an editor, with the reason; a pool key links to Resources', async () => {
    renderIt();
    await ready();
    fireEvent.click(groupButton('paths'));
    const locked = row('SWARMERY_CLAUDE_BIN');
    expect(within(locked).getByText(/set via environment only/i)).toBeTruthy();
    expect(within(locked).queryByRole('textbox')).toBeNull();
    expect(within(locked).queryByRole('button', { name: /save/i })).toBeNull();
    const reason = within(locked).getByTitle(/binaries, paths, trust and credentials/i);
    expect(reason).toBeTruthy();
    expect(within(locked).getByText('/opt/bin/claude')).toBeTruthy();
    expect(within(locked).getByText('env')).toBeTruthy();
    expect(within(locked).getByText('restart')).toBeTruthy();

    fireEvent.click(groupButton('resources'));
    const pool = row('SWARMERY_MAX_SESSIONS');
    expect(within(pool).queryByRole('textbox')).toBeNull();
    const link = within(pool).getByRole('link', { name: /resources/i });
    expect(link.getAttribute('href')).toBe('/settings?tab=resources');
  });

  it('shows a secret as set / unset only, never its value', async () => {
    renderIt();
    await ready();
    showAll();
    fireEvent.click(groupButton('notifications'));
    const url = row('SWARMERY_NOTIFY_URL');
    expect(within(url).getByTestId('secret-state').textContent).toBe('set');
    expect(within(url).queryByRole('textbox')).toBeNull();

    fireEvent.click(groupButton('resources'));
    const oauth = row('SWARMERY_USAGE_OAUTH');
    expect(within(oauth).getByTestId('secret-state').textContent).toBe('unset');
    expect(within(oauth).queryByRole('textbox')).toBeNull();
  });

  it('saves through PUT and moves the source chip to stored', async () => {
    api.putDaemonSetting.mockResolvedValue({
      ...(ROWS.find((r) => r.env === 'SWARMERY_RESCRUB_BATCH') as DaemonSetting),
      effective: '700',
      source: 'stored',
      stored: '700',
    });
    renderIt();
    await ready();
    showAll();
    fireEvent.click(groupButton('retention'));
    const before = row('SWARMERY_RESCRUB_BATCH');
    expect(within(before).getByTestId('setting-source-chip').getAttribute('data-source')).toBe('default');

    fireEvent.change(within(before).getByRole('textbox', { name: /SWARMERY_RESCRUB_BATCH/ }), {
      target: { value: '700' },
    });
    fireEvent.click(within(before).getByRole('button', { name: /save/i }));

    await waitFor(() => expect(api.putDaemonSetting).toHaveBeenCalledWith('SWARMERY_RESCRUB_BATCH', '700'));
    await waitFor(() =>
      expect(
        within(row('SWARMERY_RESCRUB_BATCH')).getByTestId('setting-source-chip').getAttribute('data-source'),
      ).toBe('stored'),
    );
    // A stored value can be reset.
    expect(within(row('SWARMERY_RESCRUB_BATCH')).getByRole('button', { name: /reset/i })).toBeTruthy();
  });

  it('blocks the save of an invalid int and says why', async () => {
    renderIt();
    await ready();
    showAll();
    fireEvent.click(groupButton('retention'));
    const r = row('SWARMERY_RESCRUB_BATCH');
    fireEvent.change(within(r).getByRole('textbox', { name: /SWARMERY_RESCRUB_BATCH/ }), {
      target: { value: 'abc' },
    });
    const save = within(r).getByRole('button', { name: /save/i }) as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect(within(r).getByText(/whole number/i)).toBeTruthy();
    fireEvent.click(save);
    expect(api.putDaemonSetting).not.toHaveBeenCalled();
  });

  it('raises the restart banner with the command when a key is pending a restart', async () => {
    api.fetchDaemonSettings.mockResolvedValue(
      payload(
        ROWS.map((r) =>
          r.env === 'SWARMERY_RESCRUB_BATCH'
            ? { ...r, source: 'stored' as const, stored: '900', effective: '900', pendingRestart: true }
            : r,
        ),
      ),
    );
    renderIt();
    await ready();
    const banner = screen.getByTestId('daemon-restart-banner');
    expect(within(banner).getByText(/SWARMERY_RESCRUB_BATCH/)).toBeTruthy();
    expect(within(banner).getByText(/launchctl kickstart -k gui\/\$\(id -u\)\/com\.swarmery\.daemon/)).toBeTruthy();
    expect(within(banner).getByText(/systemctl --user restart swarmery\.service/)).toBeTruthy();
    expect(within(banner).queryByRole('button')).toBeNull();
  });

  it('has no restart banner while nothing is pending', async () => {
    renderIt();
    await ready();
    expect(screen.queryByTestId('daemon-restart-banner')).toBeNull();
  });

  it('lists the project and phase catalogue read-only, with links and the override order', async () => {
    renderIt();
    await ready();
    const block = await screen.findByTestId('settings-catalog');
    expect(within(block).getByText(/default → machine → project → phase/)).toBeTruthy();
    expect(within(block).getByText('quality')).toBeTruthy();
    expect(within(block).getByText('**TDD:**')).toBeTruthy();
    expect(within(block).queryByRole('textbox')).toBeNull();
    expect(within(block).queryByRole('button', { name: /save/i })).toBeNull();
    const hrefs = within(block)
      .getAllByRole('link')
      .map((a) => a.getAttribute('href'));
    expect(hrefs).toContain('/settings?tab=projects');
    expect(hrefs).toContain('/docs/settings');
  });
});
