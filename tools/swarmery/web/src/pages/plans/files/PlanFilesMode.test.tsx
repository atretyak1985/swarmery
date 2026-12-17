// @vitest-environment jsdom
//
// The plan page's Files mode (sdd-repo-specs phase 5), driven the way an
// operator drives it: the REAL Plans route tree (PLANS_ROUTE_PATHS under
// /p/:slug, each rendering <PlansPlace/>) in a memory data router, the daemon
// faked at the fetch boundary — `GET /api/epics/<id>/files` lists the plan
// dir, any request carrying `?path=<p>` answers that file's content.
//
// What is asserted (SC-8, SC-9):
//   - the header's «Phases | Files» switch hides the phase list and shows the
//     plan's file tree, and switches back;
//   - opening two files from the tree keeps both as tabs; the open file sits to
//     the left of (ahead of) the tree;
//   - `/plans/<id>/files/<path>` opens that file, nested folders included;
//   - the tabs survive a switch back to Phases and a full remount;
//   - the retired `details/plan|spec|edit` addresses land in Files mode by
//     replace.
//
// On its own: `npx vitest run src/pages/plans/files`.

import { act, cleanup, configure, fireEvent, render, screen, waitFor } from '../../../test/render';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase } from '../../../api/types';
import { PlansPlace } from '../PlansPlace';
import { PLANS_ROUTE_PATHS } from '../plansUrl';

configure({ asyncUtilTimeout: 3000 });

beforeAll(async () => {
  await import('../../Plans');
});

vi.mock('../../../workspace/ProjectContext', async () => {
  const { useParams } = await import('react-router-dom');
  return {
    useProjectWorkspace: () => {
      const { slug = 'swarmery' } = useParams<{ slug: string }>();
      return { slug, project: { id: 3, slug, name: slug }, projectId: 3, loading: false };
    },
  };
});

vi.mock('../../../lib/ws', () => ({ useLiveUpdates: () => undefined }));

// Markdown pulls mermaid/katex; none of it is under test. Raw text is enough to
// tell which file is open.
vi.mock('../../../lib/markdown', () => ({
  Markdown: ({ children }: { children?: string }) => <div>{children}</div>,
}));

const BASE = '/p/swarmery/plans';

const phase = (over: Partial<EpicPhase> = {}): EpicPhase => ({
  id: 1,
  seq: 1,
  name: 'phase',
  docPath: '/ws/plan/phase-1.md',
  docRelPath: 'phase-1.md',
  dependsOn: [],
  checkboxesDone: 0,
  checkboxesTotal: 3,
  docStatus: null,
  docUpdatedAt: null,
  completionReport: null,
  activatedAt: null,
  boardTaskExternalId: null,
  boardTaskId: null,
  boardColumn: null,
  runState: 'idle',
  runSessionUuid: null,
  runModel: null,
  runModels: [],
  runModelFellBack: false,
  docModel: null,
  runStartedAt: null,
  runError: null,
  runOutcome: 'idle',
  runEndedAt: null,
  runCheckboxesBefore: null,
  verifyMode: 'off',
  verifyVerdict: null,
  verifyDetail: null,
  completionState: 'incomplete',
  completionBlockers: [],
  ...over,
});

function epic(taskId: number, externalId: string, title: string): Epic {
  return {
    taskId,
    externalId,
    projectId: 3,
    projectSlug: 'swarmery',
    title,
    status: 'active',
    startedAt: null,
    planDir: `/ws/${externalId}/plan`,
    hasSummary: false,
    hasSpec: false,
    spec: null,
    phases: [1, 2, 3].map((seq) =>
      phase({ id: taskId * 10 + seq, seq, name: `${title} ${String(seq)}`, docRelPath: `phase-${String(seq)}.md` }),
    ),
    rollup: { done: 0, total: 9, pct: 0, incompletePhases: 3 },
    planRun: null,
    cardExternalId: null,
    linkedSessions: [],
  } as Epic;
}

// One plan per test that holds tab state, so no test can inherit another's tabs.
const A = epic(1, '2026-12-01-plan-alpha', 'Alpha');
const B = epic(2, '2026-12-02-plan-beta', 'Beta');
const C = epic(3, '2026-12-03-plan-gamma', 'Gamma');
const D = epic(4, '2026-12-04-plan-delta', 'Delta');

const MOD = '2026-12-10T10:00:00Z';
/** The plan dir every plan answers with: three root docs and one nested file. */
const FILES = [
  { path: 'README.md', type: 'file', size: 120, modTime: MOD, editable: true },
  { path: 'spec.md', type: 'file', size: 80, modTime: MOD, editable: true },
  { path: 'research.md', type: 'file', size: 60, modTime: MOD, editable: true },
  { path: 'contracts', type: 'dir', size: 0, modTime: MOD, editable: false },
  { path: 'contracts/a.md', type: 'file', size: 40, modTime: MOD, editable: true },
];

/** The file names a tab can carry, as the tree shows them. */
const NAMES = ['README.md', 'spec.md', 'research.md', 'a.md'];

const contentOf = (path: string): string => `# content of ${path}\n\nbody of ${path}\n`;

function stubFetch(): void {
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      const json = (body: unknown, status = 200): Promise<Response> =>
        Promise.resolve({ ok: status < 400, status, json: () => Promise.resolve(body) } as Response);
      if (url.startsWith('/api/epics?')) return json([A, B, C, D]);
      if (url.startsWith('/api/sessions?')) return json({ sessions: [], nextCursor: null });
      if (/\/api\/epics\/\d+\/files(\?|$)/.test(url)) return json({ files: FILES, truncated: false });
      const path = new URL(url, 'http://localhost').searchParams.get('path');
      if (path !== null) {
        const known = FILES.some((f) => f.type === 'file' && f.path === path);
        return known ? json({ path, content: contentOf(path) }) : json({ error: 'doc not found' }, 404);
      }
      if (/\/revisions$/.test(url)) return json({ revisions: [] });
      return json([]);
    }),
  );
}

const ROUTES = [
  { path: '/p/:slug', children: PLANS_ROUTE_PATHS.map((path) => ({ path, element: <PlansPlace /> })) },
  { path: '/elsewhere', element: <div>elsewhere</div> },
];

type Router = ReturnType<typeof createMemoryRouter>;

function mount(...entries: string[]): Router {
  const router = createMemoryRouter(ROUTES, { initialEntries: entries, initialIndex: entries.length - 1 });
  render(<RouterProvider router={router} />);
  return router;
}

const at = (r: Router): string => `${r.state.location.pathname}${r.state.location.search}`;

async function settled(r: Router, href: string): Promise<void> {
  await waitFor(() => {
    expect(at(r), `settled → ${href}`).toBe(href);
  });
}

/** The «Phases | Files» switch's side named `word` — whatever control role it
 * takes, matched on its letters alone (icons and spacing ignored). */
const SWITCH_ROLES = ['tab', 'radio', 'button', 'link', 'switch', 'menuitemradio'] as const;
function modeSwitch(word: 'phases' | 'files'): HTMLElement {
  const letters = (s: string): string => s.replace(/[^\p{L}]+/gu, '').toLowerCase();
  const hits = SWITCH_ROLES.flatMap((role) => screen.queryAllByRole(role, { name: (n) => letters(n) === word }));
  if (hits.length === 0) throw new Error(`no "${word}" side of the Phases | Files switch`);
  return hits[0]!;
}

/** The open-file tabs, as the file names they carry (sorted). */
function openTabs(): string[] {
  return screen
    .queryAllByRole('tab')
    .map((t) => NAMES.find((n) => (t.textContent ?? '').includes(n)))
    .filter((n): n is string => n !== undefined)
    .sort();
}

/** The selected open-file tab's file name. */
function selectedFileTab(): string | null {
  const sel = screen
    .queryAllByRole('tab')
    .filter((t) => t.getAttribute('aria-selected') === 'true')
    .map((t) => NAMES.find((n) => (t.textContent ?? '').includes(n)))
    .find((n) => n !== undefined);
  return sel ?? null;
}

/** A phase row of the plan's phase list. */
const phaseRow = (title: string, seq: number): HTMLElement | null =>
  screen.queryByRole('link', { name: `${title} ${String(seq)}` });

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  stubFetch();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
});

describe('SC-8 — the «Phases | Files» switch', () => {
  // SC-8: Files hides the phase list and shows the plan's file tree.
  it('SC-8: switching to Files hides the phase list and shows the file tree', async () => {
    const r = mount(`${BASE}/${A.externalId}`);
    await waitFor(() => {
      expect(phaseRow('Alpha', 1)).not.toBeNull();
    });
    expect(screen.queryByText('research.md')).toBeNull();

    fireEvent.click(await waitFor(() => modeSwitch('files')));

    await waitFor(() => {
      expect(r.state.location.pathname.startsWith(`${BASE}/${A.externalId}/files`)).toBe(true);
    });
    await screen.findByText('research.md');
    expect(phaseRow('Alpha', 1)).toBeNull();
    expect(phaseRow('Alpha', 2)).toBeNull();
  });

  // SC-8: Phases brings the phase list back and hides the tree.
  it('SC-8: switching back to Phases shows the phase list again', async () => {
    const r = mount(`${BASE}/${B.externalId}/files/README.md`);
    await screen.findByText('research.md');
    expect(phaseRow('Beta', 1)).toBeNull();

    fireEvent.click(modeSwitch('phases'));

    await waitFor(() => {
      expect(phaseRow('Beta', 1)).not.toBeNull();
    });
    expect(r.state.location.pathname.includes('/files')).toBe(false);
    expect(screen.queryByText('research.md')).toBeNull();
  });
});

describe('SC-8 — a files address opens that file', () => {
  // SC-8: /files/<nested path> restores the open file from the URL alone.
  it('SC-8: /files/contracts/a.md opens that nested file on its own tab', async () => {
    const r = mount(`${BASE}/${C.externalId}/files/contracts/a.md`);
    await screen.findByText(/content of contracts\/a\.md/);
    await waitFor(() => {
      expect(selectedFileTab()).toBe('a.md');
    });
    expect(at(r)).toBe(`${BASE}/${C.externalId}/files/contracts/a.md`);
    expect(phaseRow('Gamma', 1)).toBeNull();
  });

  // SC-8: picking a file in the tree puts its path in the address.
  it('SC-8: opening a file from the tree moves the address to /files/<path>', async () => {
    const r = mount(`${BASE}/${D.externalId}/files/README.md`);
    await screen.findByText(/content of README\.md/);
    fireEvent.click(await screen.findByText('research.md'));
    await settled(r, `${BASE}/${D.externalId}/files/research.md`);
    await screen.findByText(/content of research\.md/);
  });

  // SC-8: the file is on the left, the tree on the right — the open file
  // comes ahead of the tree.
  it('SC-8: the open file sits ahead of (left of) the file tree', async () => {
    mount(`${BASE}/${A.externalId}/files/README.md`);
    const content = await screen.findByText(/content of README\.md/);
    const treeEntry = await screen.findByText('research.md');
    expect(content.compareDocumentPosition(treeEntry) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});

describe('SC-8 — open files are kept as tabs', () => {
  // SC-8: two files opened from the tree are two tabs.
  it('SC-8: opening a second file from the tree gives two tabs', async () => {
    mount(`${BASE}/${A.externalId}/files/README.md`);
    await screen.findByText(/content of README\.md/);
    await waitFor(() => {
      expect(openTabs()).toEqual(['README.md']);
    });

    fireEvent.click(await screen.findByText('spec.md'));

    await screen.findByText(/content of spec\.md/);
    await waitFor(() => {
      expect(openTabs()).toEqual(['README.md', 'spec.md']);
    });
    expect(selectedFileTab()).toBe('spec.md');
  });

  // SC-8: the other tab switches back to its file.
  it('SC-8: clicking the first tab shows its file again', async () => {
    mount(`${BASE}/${B.externalId}/files/README.md`);
    await screen.findByText(/content of README\.md/);
    fireEvent.click(await screen.findByText('spec.md'));
    await screen.findByText(/content of spec\.md/);

    const readmeTab = screen.getAllByRole('tab').find((t) => (t.textContent ?? '').includes('README.md'));
    expect(readmeTab).toBeDefined();
    fireEvent.click(readmeTab!);

    await screen.findByText(/content of README\.md/);
    await waitFor(() => {
      expect(selectedFileTab()).toBe('README.md');
    });
  });

  // SC-8: going back to Phases does not close the tabs.
  it('SC-8: Phases → Files keeps both tabs', async () => {
    mount(`${BASE}/${C.externalId}/files/README.md`);
    await screen.findByText(/content of README\.md/);
    fireEvent.click(await screen.findByText('spec.md'));
    await waitFor(() => {
      expect(openTabs()).toEqual(['README.md', 'spec.md']);
    });

    fireEvent.click(modeSwitch('phases'));
    await waitFor(() => {
      expect(phaseRow('Gamma', 1)).not.toBeNull();
    });

    fireEvent.click(modeSwitch('files'));
    await waitFor(() => {
      expect(openTabs()).toEqual(['README.md', 'spec.md']);
    });
    expect(phaseRow('Gamma', 1)).toBeNull();
  });

  // SC-8: the tabs survive the page being unmounted and mounted again.
  it('SC-8: the tabs are restored after a remount', async () => {
    mount(`${BASE}/${D.externalId}/files/README.md`);
    await screen.findByText(/content of README\.md/);
    fireEvent.click(await screen.findByText('spec.md'));
    await waitFor(() => {
      expect(openTabs()).toEqual(['README.md', 'spec.md']);
    });

    await act(async () => {
      cleanup();
    });
    expect(openTabs()).toEqual([]);

    mount(`${BASE}/${D.externalId}/files/README.md`);
    await screen.findByText(/content of README\.md/);
    await waitFor(() => {
      expect(openTabs()).toEqual(['README.md', 'spec.md']);
    });
  });
});

describe('SC-9 — the retired plan-doc addresses land in Files mode', () => {
  // SC-9: details/plan → files/README.md, by replace.
  it('SC-9: /details/plan is replaced by /files/README.md', async () => {
    const r = mount('/elsewhere', `${BASE}/${A.externalId}/details/plan`);
    await settled(r, `${BASE}/${A.externalId}/files/README.md`);
    expect(r.state.historyAction).toBe('REPLACE');
    await screen.findByText(/content of README\.md/);
  });

  // SC-9: details/spec → files/spec.md, by replace.
  it('SC-9: /details/spec is replaced by /files/spec.md', async () => {
    const r = mount('/elsewhere', `${BASE}/${B.externalId}/details/spec`);
    await settled(r, `${BASE}/${B.externalId}/files/spec.md`);
    expect(r.state.historyAction).toBe('REPLACE');
    await screen.findByText(/content of spec\.md/);
  });

  // SC-9: details/edit → files/README.md, by replace.
  it('SC-9: /details/edit is replaced by /files/README.md', async () => {
    const r = mount('/elsewhere', `${BASE}/${C.externalId}/details/edit`);
    await settled(r, `${BASE}/${C.externalId}/files/README.md`);
    expect(r.state.historyAction).toBe('REPLACE');
    await screen.findByText(/content of README\.md/);
  });
});
