// @vitest-environment jsdom
//
// Project settings carry the system settings too. The claims:
//
//   1. Both groups are listed: the project's own rows and every row of /settings.
//   2. The project group is open by default; `?tab=<a system row>` opens System.
//   3. A system row shows its detail without waiting for the project to load.

import { cleanup, fireEvent, render, screen } from '../../test/render';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '../../lib/theme';
import { ProjectSettings } from '../ProjectSettings';

const fetchProject = vi.hoisted(() => vi.fn());
vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  fetchProject,
}));
vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({ projectId: 7, loading: false }),
}));
vi.mock('../../theme/ThemePicker', () => ({ ThemePickerPanel: () => <div>theme picker</div> }));
vi.mock('../../components/AccountsSection', () => ({ AccountsSection: () => <div>accounts list</div> }));
vi.mock('../../components/ConnectorsSection', () => ({ ConnectorsSection: () => <div>connectors list</div> }));
vi.mock('../../components/LanguagePicker', () => ({ LanguagePicker: () => <div>language picker</div> }));
vi.mock('../../components/Explain', () => ({
  ExplainPair: ({ children }: { children: ReactNode }) => <>{children}</>,
}));
vi.mock('./WorktreesPanel', () => ({ WorktreesPanel: () => <div>worktrees list</div> }));
vi.mock('./ResourcePoolPanel', () => ({ ResourcePoolPanel: () => <div>resource pool</div> }));
vi.mock('../../components/settings/DaemonSettings', () => ({ DaemonSettings: () => <div>daemon settings block</div> }));
vi.mock('../Projects', () => ({ Projects: () => <div>project list</div> }));
vi.mock('../../components/ProjectActions', () => ({ ProjectActions: () => <div>project actions</div> }));
vi.mock('../../lib/health', () => ({
  useHealth: () => ({ health: null, unreachable: false }),
  versionLabel: () => 'v',
  versionTitle: () => 'v',
}));
vi.mock('../../lib/notifyPrefsContext', () => ({
  useNotifyPrefs: () => ({
    prefs: { approvalRequested: false, sessionFinished: false, sessionError: false },
    setPrefs: vi.fn(),
  }),
}));

function renderAt(url: string): void {
  render(
    <ThemeProvider>
      <MemoryRouter initialEntries={[url]}>
        <ProjectSettings />
      </MemoryRouter>
    </ThemeProvider>,
  );
}

afterEach(() => {
  cleanup();
  fetchProject.mockReset();
});

describe('ProjectSettings', () => {
  it('opens on the project and offers the System group beside it', async () => {
    fetchProject.mockResolvedValue({ project: { id: 7, slug: 'shop', name: 'Shop', path: '/code/shop', plugin: null } });
    renderAt('/p/shop/settings');
    expect(await screen.findByText('project actions')).toBeTruthy();
    expect(screen.getByRole('button', { name: /System/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /System/ }));
    for (const title of ['Appearance', 'Palette', 'Language', 'Accounts', 'Notifications', 'This machine', 'Resources', 'Keyboard']) {
      expect(screen.getByText(title)).toBeTruthy();
    }
    fireEvent.click(screen.getByText('Language'));
    expect(screen.getByText('language picker')).toBeTruthy();
  });

  it('lands on a system row from the URL, before the project has loaded', () => {
    fetchProject.mockReturnValue(new Promise(() => undefined));
    renderAt('/p/shop/settings?tab=palette');
    expect(screen.getByText('theme picker')).toBeTruthy();
  });
});
