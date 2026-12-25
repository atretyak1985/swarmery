// @vitest-environment jsdom
//
// Plans deep links (plans-deep-links phase 1): the URL is the Plans place's
// selection. These tests mount the REAL route tree main.tsx mounts —
// PLANS_ROUTE_PATHS under /p/:slug, each rendering <PlansPlace/> — in a data
// router (createMemoryRouter + RouterProvider), and drive it the way an
// operator does: open a URL, click, press Back (`router.navigate(-1)`).
//
// What only a mounted router can prove, and so what is asserted here:
//   - a URL opens exactly the state it names (SC-1, SC-2, SC-3);
//   - every click is ONE history entry and Back retraces them (SC-4);
//   - every automatic correction is a REPLACE — Back from its result leaves the
//     Plans place instead of bouncing (SC-5), including the legacy numeric
//     `?task=`/`?plan=` hand-off, which must also keep `?scope=` (SC-7);
//   - `?status=` names the group `/plans` lands in, and a plan's group follows it (SC-6);
//   - moving between the child routes re-renders the page, it does not remount
//     it (the epics are fetched once for a whole click-and-Back sequence).
//
// Runs with the rest of the web suite: `npm test` (vitest, also a swarmery-ci
// step). On its own: `npx vitest run src/pages/Plans.deepLink.test.tsx`.
// web/tsconfig.json EXCLUDES *.test.tsx, and vitest transpiles without type
// checking, so NOTHING type-checks this file — treat its types as documentation.

import { act, cleanup, configure, fireEvent, render, screen, waitFor, within } from '../test/render';
import { createBrowserRouter, createMemoryRouter, RouterProvider } from 'react-router-dom';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase, PlanRevision } from '../api/types';
import { PlansPlace } from './plans/PlansPlace';
import { PLANS_ROUTE_PATHS } from './plans/plansUrl';

// The Plans page mounts the whole PlansPlace tree, and on a loaded machine its
// first render can outlast Testing Library's 1 s default, so every waitFor and
// findBy* in this file gets a longer budget. Still under vitest's 5 s test
// timeout. Vitest isolates each test file, so this doesn't leak into others.
configure({ asyncUtilTimeout: 3000 });

// PlansPlace loads Plans through React.lazy. On a cold, loaded run the first
// dynamic import (and its transform) alone can outlast that budget, leaving the
// first tests stuck on the `plans…` fallback. Import it once up front, in the
// hook's own budget: lazy() then resolves from the module cache.
beforeAll(async () => {
  await import('./Plans');
});

// The project follows the URL's :slug, as the real ProjectWorkspaceProvider
// does — so a /p/<slug> change switches projectId on the very next render while
// Plans stays mounted. `a` is an alias of project 3 (the default), `b` is 4.
const PROJECT_IDS = vi.hoisted((): Record<string, number> => ({ swarmery: 3, a: 3, b: 4 }));
vi.mock('../workspace/ProjectContext', async () => {
  const { useParams } = await import('react-router-dom');
  return {
    useProjectWorkspace: () => {
      const { slug = 'swarmery' } = useParams<{ slug: string }>();
      const id = PROJECT_IDS[slug] ?? 3;
      return { slug, project: { id, slug, name: slug }, projectId: id, loading: false };
    },
  };
});

// The live socket is not part of any claim here.
vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));

// Markdown pulls mermaid/katex; none of it is under test and all of it is slow.
vi.mock('../lib/markdown', () => ({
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

function epic(taskId: number, externalId: string, title: string, over: Partial<Epic> = {}): Epic {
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
    ...over,
  };
}

const A = epic(1, '2026-09-01-plan-alpha', 'Alpha');
const B = epic(2, '2026-09-02-plan-beta', 'Beta');
const DONE = epic(3, '2026-08-01-done-plan', 'Shipped', {
  status: 'done',
  phases: [phase({ id: 31, seq: 1, name: 'Shipped 1', checkboxesDone: 3, completionState: 'complete' })],
  rollup: { done: 3, total: 3, pct: 100, incompletePhases: 0 },
});

const revision = (id: number, status: PlanRevision['status'], reason: string): PlanRevision => ({
  id,
  status,
  origin: 'operator_revise',
  reason,
  createdAt: '2026-09-02T10:00:00Z',
  files: [],
});
/** Beta's revisions: one staged (the "open" one) and one decided. */
const BETA_REVISIONS = [revision(41, 'staged', 'tighten phase 2'), revision(40, 'applied', 'an older change')];

let epics: Epic[] = [];
let epicFetches = 0;
/** Per-project epic lists; a project absent here gets `epics`. */
let epicsByProject: Record<number, Epic[]> = {};
/** Per-plan revision lists (by taskId); Beta (2) defaults to BETA_REVISIONS, others to []. */
let revisionsByTask: Record<number, PlanRevision[]> = {};
/** A POST /api/epics/<id>/revisions answers 409 naming this open revision. */
let openRevisionOnStart: number | null = null;
/** Ids a plan had before `swarmery migrate-plans` moved it → its externalId now
 * (what GET /api/tasks/<old id> answers through task_aliases). */
let aliases: Record<string, string> = {};
/** Every id GET /api/tasks/<id> was asked for. */
let taskLookups: string[] = [];
/** Fetches held open until `release(key)`: `epics:<projectId>` or `revisions:<taskId>`. */
const held = new Set<string>();
let waiting: { key: string; resolve: () => void }[] = [];

async function release(key: string): Promise<void> {
  held.delete(key);
  const go = waiting.filter((w) => w.key === key);
  waiting = waiting.filter((w) => w.key !== key);
  await act(async () => {
    for (const w of go) w.resolve();
  });
}

function stubFetch(): void {
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const response = (body: unknown, status = 200): Response =>
        ({ ok: status < 400, status, json: () => Promise.resolve(body) }) as Response;
      const json = (body: unknown): Promise<Response> => Promise.resolve(response(body));
      /** Answer now, or — when `key` is held — at release, with the body as of then. */
      const gated = (key: string, body: () => unknown): Promise<Response> =>
        held.has(key)
          ? new Promise<Response>((res) => {
              waiting.push({ key, resolve: () => res(response(body())) });
            })
          : json(body());
      if (url.startsWith('/api/epics?')) {
        epicFetches += 1;
        const projectId = Number(new URLSearchParams(url.slice(url.indexOf('?'))).get('projectId'));
        return gated(`epics:${String(projectId)}`, () => epicsByProject[projectId] ?? epics);
      }
      if (url.startsWith('/api/sessions?')) return json({ sessions: [], nextCursor: null });
      const revs = /\/api\/epics\/(\d+)\/revisions$/.exec(url);
      if (revs !== null) {
        const taskId = Number(revs[1]);
        if (init?.method === 'POST') {
          return Promise.resolve(
            response({ error: 'a revision is already open', revisionId: openRevisionOnStart ?? undefined }, 409),
          );
        }
        return gated(`revisions:${String(taskId)}`, () => ({
          revisions: revisionsByTask[taskId] ?? (taskId === 2 ? BETA_REVISIONS : []),
        }));
      }
      const rev = /\/api\/revisions\/(\d+)$/.exec(url);
      if (rev !== null) {
        const all = [...BETA_REVISIONS, ...Object.values(revisionsByTask).flat()];
        const r = all.find((x) => x.id === Number(rev[1]));
        return json({ revision: r, files: [] });
      }
      const task = /^\/api\/tasks\/([^/?]+)$/.exec(url);
      if (task !== null) {
        const ref = decodeURIComponent(task[1]);
        taskLookups.push(ref);
        const to = aliases[ref];
        if (to !== undefined) return json({ externalId: to });
        return Promise.resolve(response({ error: 'task not found' }, 404));
      }
      if (/\/docs\?path=/.test(url)) return json({ path: 'doc.md', content: '# doc\n' });
      return json([]);
    }),
  );
}

const ROUTES = [
  { path: '/p/:slug', children: PLANS_ROUTE_PATHS.map((path) => ({ path, element: <PlansPlace /> })) },
  { path: '/elsewhere', element: <div>elsewhere</div> },
];

type Router = ReturnType<typeof createMemoryRouter>;

/** Mount at the last of `entries` (earlier ones are history to go Back into). */
function mount(...entries: string[]): Router {
  const router = createMemoryRouter(ROUTES, { initialEntries: entries, initialIndex: entries.length - 1 });
  render(<RouterProvider router={router} />);
  return router;
}

const at = (r: Router): string => `${r.state.location.pathname}${r.state.location.search}`;

async function back(r: Router): Promise<void> {
  await act(async () => {
    await r.navigate(-1);
  });
}

/** The plan-list items: every link inside a list group. */
function listItems(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>('[data-plan-group] a')];
}
function listItem(title: string): HTMLElement {
  const item = listItems().find((b) => b.textContent?.includes(title));
  if (item === undefined) throw new Error(`no plan list item "${title}"`);
  return item;
}
function selectedPlan(): string | null {
  return listItems().find((b) => b.getAttribute('aria-current') === 'true')?.textContent ?? null;
}
function selectedTab(tablist: string): string | null {
  const list = screen.getByRole('tablist', { name: tablist });
  return within(list)
    .getAllByRole('tab')
    .find((t) => t.getAttribute('aria-selected') === 'true')?.textContent ?? null;
}
/** The list group the selected plan sits in. */
function selectedGroup(): string | null {
  const row = listItems().find((b) => b.getAttribute('aria-current') === 'true');
  return row?.closest<HTMLElement>('[data-plan-group]')?.dataset.planGroup ?? null;
}
function phasePanel(): HTMLElement | null {
  return screen.queryByRole('region', { name: /^(Beta|Shipped) [0-9]+$/ });
}

async function settled(r: Router, href: string): Promise<void> {
  await waitFor(() => {
    expect(at(r), `settled → ${href}`).toBe(href);
  });
}

beforeEach(() => {
  epics = [A, B, DONE];
  epicFetches = 0;
  epicsByProject = {};
  revisionsByTask = {};
  openRevisionOnStart = null;
  aliases = {};
  taskLookups = [];
  held.clear();
  waiting = [];
  localStorage.clear();
  stubFetch();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe('SC-1 — a plan URL selects that plan and its group', () => {
  it('opens a non-first Active plan directly, with no correction', async () => {
    const r = mount(`${BASE}/${B.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    expect(selectedGroup()).toBe('active');
    expect(at(r)).toBe(`${BASE}/${B.externalId}`);
    expect(phasePanel()).toBeNull();
  });

  it('opens a Done plan in the Done group', async () => {
    const r = mount(`${BASE}/${DONE.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Shipped');
    });
    expect(selectedGroup()).toBe('done');
    expect(at(r)).toBe(`${BASE}/${DONE.externalId}`);
  });

  it('an unknown plan falls back (replace) to the first Active plan', async () => {
    const r = mount('/elsewhere', `${BASE}/2026-01-01-gone`);
    await settled(r, `${BASE}/${A.externalId}`);
    expect(r.state.historyAction).toBe('REPLACE');
  });
});

describe('SC-15 — a link minted before migrate-plans moved the plan opens it under its new id', () => {
  it('replaces the old plan id with the canonical one, keeping the phase and tab, with no stale notice', async () => {
    aliases = { '2026-08-20-old-beta': B.externalId };
    const r = mount('/elsewhere', `${BASE}/2026-08-20-old-beta/phase/2/criteria`);
    await settled(r, `${BASE}/${B.externalId}/phase/2/criteria`);
    expect(r.state.historyAction).toBe('REPLACE');
    const d = await screen.findByRole('region', { name: 'Beta 2' });
    expect(within(d).getByRole('tab', { name: /^Criteria/ }).getAttribute('aria-selected')).toBe('true');
    expect(screen.queryByText(/not found/)).toBeNull();
    expect(taskLookups).toEqual(['2026-08-20-old-beta']);
  });

  it('an old id no plan answers to falls back to the first Active plan with the notice', async () => {
    const r = mount('/elsewhere', `${BASE}/2026-01-01-gone`);
    await settled(r, `${BASE}/${A.externalId}`);
    expect(r.state.historyAction).toBe('REPLACE');
    expect(await screen.findByText(/Plan 2026-01-01-gone not found/)).toBeTruthy();
  });
});

describe('SC-2 — a phase URL opens the phase panel on that tab', () => {
  it('/phase/<seq>/<tab> opens that phase on that tab', async () => {
    const r = mount(`${BASE}/${B.externalId}/phase/2/criteria`);
    const d = await screen.findByRole('region', { name: 'Beta 2' });
    expect(within(d).getByRole('tab', { name: /^Criteria/ }).getAttribute('aria-selected')).toBe('true');
    expect(at(r)).toBe(`${BASE}/${B.externalId}/phase/2/criteria`);
  });

  it('/phase/<seq> alone is Overview', async () => {
    mount(`${BASE}/${B.externalId}/phase/3`);
    const d = await screen.findByRole('region', { name: 'Beta 3' });
    expect(within(d).getByRole('tab', { name: 'Overview' }).getAttribute('aria-selected')).toBe('true');
  });

  it('hides the plan header while the phase is open, which takes the whole column', async () => {
    mount(`${BASE}/${B.externalId}/phase/3`);
    const d = await screen.findByRole('region', { name: 'Beta 3' });
    expect(within(d).getByRole('heading', { level: 1, name: 'Beta 3' })).toBeTruthy();
    // Neither the full header's <h2> nor a condensed plan bar stands above the
    // phase — the phase's own cards carry <h2> titles, inside its region.
    expect(screen.queryAllByRole('heading', { level: 2 }).filter((h) => !d.contains(h))).toEqual([]);
    // The plan is named once, in the phase's own breadcrumb.
    expect(screen.queryAllByRole('button', { name: new RegExp(B.title) }).filter((h) => !d.contains(h))).toEqual([]);
  });

  it('the open plan\'s row leads from a phase page back to all its phases', async () => {
    const r = mount(`${BASE}/${B.externalId}/phase/3`);
    await screen.findByRole('region', { name: 'Beta 3' });
    fireEvent.click(screen.getByRole('link', { name: new RegExp(B.title) }));
    await settled(r, `${BASE}/${B.externalId}`);
    expect(screen.queryByRole('region', { name: 'Beta 3' })).toBeNull();
  });

  it('an invalid tab string is canonicalised to Overview by replace', async () => {
    const r = mount('/elsewhere', `${BASE}/${B.externalId}/phase/2/bogus`);
    await settled(r, `${BASE}/${B.externalId}/phase/2`);
    expect(r.state.historyAction).toBe('REPLACE');
    await screen.findByRole('region', { name: 'Beta 2' });
  });

  it('/phase/<seq>/edit canonicalises to Document, done or not (edit was never its own tab)', async () => {
    const r = mount(`${BASE}/${DONE.externalId}/phase/1/edit`);
    await settled(r, `${BASE}/${DONE.externalId}/phase/1/doc`);
    const d = await screen.findByRole('region', { name: 'Shipped 1' });
    expect(within(d).getByRole('tab', { name: 'Document' }).getAttribute('aria-selected')).toBe('true');
  });

  it('an unknown seq drops to the plan (replace)', async () => {
    const r = mount('/elsewhere', `${BASE}/${B.externalId}/phase/9`);
    await settled(r, `${BASE}/${B.externalId}`);
    expect(r.state.historyAction).toBe('REPLACE');
    expect(phasePanel()).toBeNull();
  });

  it('/phase/<seq>/review canonicalises to Runs (the state block\'s detail half, D-4)', async () => {
    const r = mount(`${BASE}/${B.externalId}/phase/2/review`);
    await settled(r, `${BASE}/${B.externalId}/phase/2/runs`);
    const d = await screen.findByRole('region', { name: 'Beta 2' });
    expect(within(d).getByRole('tab', { name: /^Runs/ }).getAttribute('aria-selected')).toBe('true');
  });
});

describe('SC-3 — a details URL opens plan details on that tab / that revision', () => {
  it('/details/<tab> opens plan details on that tab', async () => {
    const r = mount(`${BASE}/${B.externalId}/details/plain`);
    await waitFor(() => {
      expect(selectedTab('plan details tabs')).toBe('In plain words');
    });
    expect(at(r)).toBe(`${BASE}/${B.externalId}/details/plain`);
  });

  it('/details/revisions opens the Revisions tab', async () => {
    mount(`${BASE}/${B.externalId}/details/revisions`);
    await waitFor(() => {
      expect(selectedTab('plan details tabs')).toMatch(/^Revisions/);
    });
    await screen.findByText('an older change');
    expect(document.querySelector('[aria-current="true"][data-revision-id]')).toBeNull();
  });

  it('/details/revisions/<revId> expands that decided revision', async () => {
    const r = mount(`${BASE}/${B.externalId}/details/revisions/40`);
    await waitFor(() => {
      expect(document.querySelector('[data-revision-id="40"]')?.getAttribute('aria-current')).toBe('true');
    });
    expect(selectedTab('plan details tabs')).toMatch(/^Revisions/);
    // Expanded: its reason is no longer clamped to three lines.
    expect(screen.getByText('an older change').className).not.toContain('line-clamp-3');
    expect(document.querySelector('[data-revision-id="41"]')?.getAttribute('aria-current')).toBeNull();
    expect(at(r)).toBe(`${BASE}/${B.externalId}/details/revisions/40`);
  });

  it('/details/revisions/<revId> marks the staged (open) revision', async () => {
    mount(`${BASE}/${B.externalId}/details/revisions/41`);
    await waitFor(() => {
      expect(document.querySelector('[data-revision-id="41"]')?.getAttribute('aria-current')).toBe('true');
    });
  });

  it('an unknown revId drops to the Revisions tab (replace)', async () => {
    const r = mount('/elsewhere', `${BASE}/${B.externalId}/details/revisions/999`);
    await settled(r, `${BASE}/${B.externalId}/details/revisions`);
    expect(r.state.historyAction).toBe('REPLACE');
  });

  it('Summary on an incomplete plan canonicalises to In plain words (replace)', async () => {
    const r = mount(`${BASE}/${B.externalId}/details/summary`);
    await settled(r, `${BASE}/${B.externalId}/details/plain`);
    expect(selectedTab('plan details tabs')).toBe('In plain words');
  });
});

describe('SC-9 — the retired Plan tab: its fallback is now In plain words', () => {
  // SC-9 retired the Plan tab that Summary on an incomplete plan used to fall back
  // to. The canonicalisation is still a replace; it lands on In plain words, and
  // the details tab bar no longer offers a Plan tab.
  it('Summary on an incomplete plan canonicalises to Plan (replace)', async () => {
    const r = mount('/elsewhere', `${BASE}/${B.externalId}/details/summary`);
    await settled(r, `${BASE}/${B.externalId}/details/plain`);
    expect(r.state.historyAction).toBe('REPLACE');
    const tabs = within(screen.getByRole('tablist', { name: 'plan details tabs' })).getAllByRole('tab');
    expect(tabs.map((t) => t.textContent)).not.toContain('Plan');
  });
});

describe('SC-4 — every click is one history entry; Back retraces them', () => {
  it('A → B → phase 3 → Criteria, then Back ×3 = Overview → panel closed → A', async () => {
    const r = mount('/elsewhere', BASE);
    await settled(r, `${BASE}/${A.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Alpha');
    });

    fireEvent.click(listItem('Beta'));
    await settled(r, `${BASE}/${B.externalId}`);

    fireEvent.click(screen.getByRole('link', { name: 'Beta 3' }));
    await settled(r, `${BASE}/${B.externalId}/phase/3`);
    const d = await screen.findByRole('region', { name: 'Beta 3' });

    fireEvent.click(within(d).getByRole('tab', { name: /^Criteria/ }));
    await settled(r, `${BASE}/${B.externalId}/phase/3/criteria`);
    expect(r.state.historyAction).toBe('PUSH');

    await back(r);
    await settled(r, `${BASE}/${B.externalId}/phase/3`);
    await waitFor(() => {
      expect(within(screen.getByRole('region', { name: 'Beta 3' })).getByRole('tab', { name: 'Overview' }).getAttribute('aria-selected')).toBe('true');
    });

    await back(r);
    await settled(r, `${BASE}/${B.externalId}`);
    await waitFor(() => {
      expect(phasePanel()).toBeNull();
    });
    expect(selectedPlan()).toContain('Beta');

    await back(r);
    await settled(r, `${BASE}/${A.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Alpha');
    });

    // One more Back leaves the Plans place: the /plans → A correction replaced,
    // it did not push.
    await back(r);
    await settled(r, '/elsewhere');
  });

  it('leaving the phase panel and ↑/↓ stepping are one entry each', async () => {
    const r = mount(`${BASE}/${B.externalId}/phase/2/criteria`);
    const d = await screen.findByRole('region', { name: 'Beta 2' });
    fireEvent.keyDown(document, { key: 'ArrowDown' }); // the panel listens on document
    await settled(r, `${BASE}/${B.externalId}/phase/3/criteria`);
    expect(d).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: new RegExp(`${B.title}$`) }));
    await settled(r, `${BASE}/${B.externalId}`);
    await back(r);
    await settled(r, `${BASE}/${B.externalId}/phase/3/criteria`);
    await back(r);
    await settled(r, `${BASE}/${B.externalId}/phase/2/criteria`);
  });

  it('re-clicking the selected plan adds no entry and keeps its open details', async () => {
    const r = mount(`${BASE}/${B.externalId}/details/plain`);
    await waitFor(() => {
      expect(selectedTab('plan details tabs')).toBe('In plain words');
    });
    fireEvent.click(listItem('Beta'));
    await waitFor(() => {
      expect(r.state.historyAction).toBe('REPLACE');
    });
    expect(at(r)).toBe(`${BASE}/${B.externalId}/details/plain`);
    expect(selectedTab('plan details tabs')).toBe('In plain words');
  });

  it('the child-route moves re-render the page — they do not remount it', async () => {
    const r = mount(BASE);
    await settled(r, `${BASE}/${A.externalId}`);
    fireEvent.click(listItem('Beta'));
    await settled(r, `${BASE}/${B.externalId}`);
    fireEvent.click(screen.getByRole('link', { name: 'Beta 1' }));
    const d = await screen.findByRole('region', { name: 'Beta 1' });
    fireEvent.click(within(d).getByRole('tab', { name: /^Forecast/ }));
    await settled(r, `${BASE}/${B.externalId}/phase/1/forecast`);
    await back(r);
    await back(r);
    await settled(r, `${BASE}/${B.externalId}`);
    // One fetch per plan opened — the list carries the open plan's completion
    // reports only, so /plans, its correction to Alpha, and Beta each ask once —
    // and none for the phase, tab and Back moves inside Beta: a remount would
    // refetch the epics there.
    expect(epicFetches).toBe(3);
  });
});

describe('SC-5 — corrections replace; Back never bounces', () => {
  it('/plans → first Active plan by replace; Back leaves the place', async () => {
    const r = mount('/elsewhere', BASE);
    await settled(r, `${BASE}/${A.externalId}`);
    expect(r.state.historyAction).toBe('REPLACE');
    await back(r);
    await settled(r, '/elsewhere');
    // No bounce: nothing navigates us back into the Plans place.
    await new Promise((res) => setTimeout(res, 50));
    expect(at(r)).toBe('/elsewhere');
  });

  it('the correction does not grow the browser history (window.history.length)', async () => {
    window.history.replaceState(null, '', `${BASE}?scope=swarmery`);
    const before = window.history.length;
    const router = createBrowserRouter(ROUTES);
    render(<RouterProvider router={router} />);
    await waitFor(() => {
      expect(window.location.pathname).toBe(`${BASE}/${A.externalId}`);
    });
    expect(window.location.search).toBe('?scope=swarmery');
    expect(window.history.length).toBe(before);

    // An operator click, by contrast, is exactly one entry.
    await waitFor(() => {
      expect(listItems().length).toBeGreaterThan(0);
    });
    fireEvent.click(listItem('Beta'));
    await waitFor(() => {
      expect(window.location.pathname).toBe(`${BASE}/${B.externalId}`);
    });
    expect(window.history.length).toBe(before + 1);
    router.dispose();
    window.history.replaceState(null, '', '/');
  });
});

describe('SC-6 — ?status= still lands in a group', () => {
  it('?status=done lands on the first Done plan by replace; Back returns to the Active plan', async () => {
    const r = mount(`${BASE}/${B.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    await act(async () => {
      await r.navigate(`${BASE}?status=done`);
    });
    await settled(r, `${BASE}/${DONE.externalId}`);
    expect(r.state.historyAction).toBe('REPLACE');
    await waitFor(() => {
      expect(selectedPlan()).toContain('Shipped');
    });
    expect(selectedGroup()).toBe('done');

    await back(r);
    await settled(r, `${BASE}/${B.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    expect(selectedGroup()).toBe('active');
  });

  it('an empty ?status=archived shows the empty state and stays put', async () => {
    const r = mount(`${BASE}?status=archived`);
    await screen.findByText('no archived plans');
    await new Promise((res) => setTimeout(res, 50));
    expect(at(r)).toBe(`${BASE}?status=archived`);
  });

  it('an archived plan moves to the Archived group and keeps its own URL', async () => {
    epics = [A, { ...B, status: 'archived' }, DONE];
    const r = mount(`${BASE}/${B.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    expect(selectedGroup()).toBe('archived');
    expect(at(r)).toBe(`${BASE}/${B.externalId}`);
  });

  it('the list holds one status at a time, and picking it lands on its first plan', async () => {
    mount(`${BASE}/${A.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Alpha');
    });
    expect(listItem('Beta').closest<HTMLElement>('[data-plan-group]')?.dataset.planGroup).toBe('active');
    expect(screen.queryByRole('link', { name: /Shipped/ })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'plan status' }), { target: { value: 'done' } });
    await waitFor(() => {
      expect(selectedPlan()).toContain('Shipped');
    });
    expect(listItem('Shipped').closest<HTMLElement>('[data-plan-group]')?.dataset.planGroup).toBe('done');
  });
});

describe('SC-7 — the numeric ?task= / ?plan= hand-off resolves by replace', () => {
  it('?task=<id> → the plan, keeping ?scope=', async () => {
    const r = mount('/elsewhere', `${BASE}?task=2&scope=swarmery`);
    await settled(r, `${BASE}/${B.externalId}?scope=swarmery`);
    expect(r.state.historyAction).toBe('REPLACE');
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    await back(r);
    await settled(r, '/elsewhere');
  });

  it('?plan=<id>&phase=<seq> → that phase on Overview, keeping ?scope=', async () => {
    const r = mount(`${BASE}?plan=2&phase=3&scope=swarmery`);
    await settled(r, `${BASE}/${B.externalId}/phase/3?scope=swarmery`);
    const d = await screen.findByRole('region', { name: 'Beta 3' });
    expect(within(d).getByRole('tab', { name: 'Overview' }).getAttribute('aria-selected')).toBe('true');
  });

  it('?task=<id>&tab=revisions → the Revisions tab, keeping ?scope=', async () => {
    const r = mount(`${BASE}?task=2&tab=revisions&scope=swarmery`);
    await settled(r, `${BASE}/${B.externalId}/details/revisions?scope=swarmery`);
    await waitFor(() => {
      expect(selectedTab('plan details tabs')).toMatch(/^Revisions/);
    });
  });

  it('a Done plan’s id lands in the Done group', async () => {
    const r = mount(`${BASE}?task=3`);
    await settled(r, `${BASE}/${DONE.externalId}`);
    await waitFor(() => {
      expect(selectedGroup()).toBe('done');
    });
  });

  it('an unknown id falls back to the first Active plan', async () => {
    const r = mount(`${BASE}?task=999&scope=swarmery`);
    await settled(r, `${BASE}/${A.externalId}?scope=swarmery`);
  });
});

describe('PlansPlace — a plan path is the Plans tab', () => {
  it('drops a stray ?tab= on a plan path (replace) and shows the Plans body', async () => {
    const r = mount(`${BASE}/${B.externalId}?tab=board&scope=swarmery`);
    await settled(r, `${BASE}/${B.externalId}?scope=swarmery`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    expect(screen.queryByRole('tab', { name: /New plan/ })).toBeNull();
  });
});

describe('a project switch never judges the new URL against the old project’s epics', () => {
  // Plans stays mounted across /p/:slug changes and projectId follows the slug at
  // once, while the loaded epics are still the previous project's until the new
  // fetch lands. Nothing — correction, ?task= resolver, selection — may act in
  // that window, or it rewrites the new URL and, on Back, loses the old entry.
  it('/p/a/plans/<A2> → /p/b/plans → Back lands on /p/a/plans/<A2> again', async () => {
    const GAMMA = epic(5, '2026-09-05-plan-gamma', 'Gamma', { projectId: 4, projectSlug: 'b' });
    const DELTA = epic(6, '2026-09-06-plan-delta', 'Delta', { projectId: 4, projectSlug: 'b' });
    epicsByProject = { 3: [A, B], 4: [GAMMA, DELTA] };
    const A2 = `/p/a/plans/${B.externalId}`;

    const r = mount(A2);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });

    // The ProjectSwitcher's push; project b's epics are still in flight.
    held.add('epics:4');
    await act(async () => {
      await r.navigate('/p/b/plans');
    });
    await new Promise((res) => setTimeout(res, 50));
    expect(at(r)).toBe('/p/b/plans');

    await release('epics:4');
    await settled(r, `/p/b/plans/${GAMMA.externalId}`);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Gamma');
    });

    // Back: now project b's list is the stale one while a's refetch is out.
    held.add('epics:3');
    await back(r);
    await new Promise((res) => setTimeout(res, 50));
    expect(at(r)).toBe(A2);

    await release('epics:3');
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    expect(at(r)).toBe(A2);
  });

  it('a slower fetch for a project already left does not land over the current one', async () => {
    const GAMMA = epic(5, '2026-09-05-plan-gamma', 'Gamma', { projectId: 4, projectSlug: 'b' });
    epicsByProject = { 3: [A, B], 4: [GAMMA] };
    const A2 = `/p/a/plans/${B.externalId}`;
    const r = mount(A2);
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });

    held.add('epics:4');
    await act(async () => {
      await r.navigate('/p/b/plans');
    });
    await back(r); // leave b before its fetch lands
    await waitFor(() => {
      expect(selectedPlan()).toContain('Beta');
    });
    await release('epics:4'); // b's rows arrive late — they must be dropped
    await new Promise((res) => setTimeout(res, 50));
    expect(at(r)).toBe(A2);
    expect(selectedPlan()).toContain('Beta');
    expect(screen.queryByText('Gamma')).toBeNull();
  });
});

describe('"review the open revision →" links a revision the loaded list does not have yet', () => {
  it('keeps /details/revisions/<id> while the reload is out, then marks it', async () => {
    // Alpha's list loads empty; the 409 then names revision 77, staged meanwhile.
    openRevisionOnStart = 77;
    const r = mount(`${BASE}/${A.externalId}`);
    fireEvent.click(await screen.findByRole('button', { name: 'plan actions' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Revise plan' }));
    const modal = screen.getByRole('dialog', { name: 'Revise this plan' });
    fireEvent.change(within(modal).getByLabelText('what should change, and why'), {
      target: { value: 'tighten phase 2' },
    });
    fireEvent.click(within(modal).getByRole('button', { name: 'Start revision' }));
    const link = await within(modal).findByRole('button', { name: 'review the open revision →' });

    revisionsByTask = { 1: [revision(77, 'staged', 'tighten phase 2')] };
    held.add('revisions:1');
    fireEvent.click(link);
    await settled(r, `${BASE}/${A.externalId}/details/revisions/77`);
    // The stale (empty) list must not correct the new id away.
    await new Promise((res) => setTimeout(res, 50));
    expect(at(r)).toBe(`${BASE}/${A.externalId}/details/revisions/77`);

    await release('revisions:1');
    await waitFor(() => {
      expect(document.querySelector('[data-revision-id="77"]')?.getAttribute('aria-current')).toBe('true');
    });
    expect(at(r)).toBe(`${BASE}/${A.externalId}/details/revisions/77`);
  });
});
