// @vitest-environment jsdom
//
// Where the phase page sends the operator to answer what holds the phase. The
// Needs you queue lists a phase only as a link back into it (needs-you-from-
// phasestate, phase 4), so every "answer" on the phase page — the blocker
// banner, the head's action, the Story tab's decision row — must lead to the
// tab that holds the form: Review for a guard stop or a review decision. A link
// to /needs-you would loop: the queue row only returns here.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/plans/PhaseDetailPanel.answer.test.tsx`.
// web/tsconfig.json EXCLUDES *.test.tsx — treat the types here as documentation.

import { cleanup, configure, render, screen, waitFor } from '../../test/render';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase, NeedsYouDecision } from '../../api/types';
import { Plans } from '../Plans';
import { PLANS_ROUTE_PATHS } from './plansUrl';

configure({ asyncUtilTimeout: 3000 });

const PLAN = '2026-12-04-queue-from-state';
const LIST = `/p/swarmery/plans/${PLAN}`;

function PlansAt({ path }: { path: string }): JSX.Element {
  return (
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        {PLANS_ROUTE_PATHS.map((p) => (
          <Route key={p} path={`/p/:slug/${p}`} element={<Plans />} />
        ))}
      </Routes>
    </MemoryRouter>
  );
}

vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({
    slug: 'swarmery',
    project: { id: 3, slug: 'swarmery', name: 'swarmery' },
    projectId: 3,
    loading: false,
  }),
}));
vi.mock('../../lib/ws', () => ({ useLiveUpdates: () => undefined }));
vi.mock('../../lib/markdown', () => ({
  Markdown: ({ children }: { children?: string }) => <div>{children}</div>,
}));

const STOP: NeedsYouDecision = {
  taskId: 77,
  phaseId: 11,
  decisionId: 'D-7',
  question: 'Allow the protected edit?',
  options: [],
  guard: {},
  trigger: 'protected-path',
  reason: 'The criterion needs a protected file.',
  freeText: true,
} as unknown as NeedsYouDecision;

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 11,
    seq: 1,
    name: 'Backend',
    docPath: '/ws/plan/phase-1.md',
    docRelPath: 'phase-1.md',
    dependsOn: [],
    checkboxesDone: 1,
    checkboxesTotal: 3,
    docStatus: null,
    docUpdatedAt: null,
    completionReport: null,
    activatedAt: null,
    boardTaskExternalId: null,
    boardTaskId: null,
    boardColumn: null,
    runState: 'done',
    runSessionUuid: 'u-1',
    runModel: null,
    runModels: [],
    runModelFellBack: false,
    docModel: null,
    runStartedAt: '2026-12-04T10:00:00Z',
    runError: null,
    runEvents: [],
    runOutcome: 'partial',
    runEndedAt: '2026-12-04T10:20:00Z',
    runCheckboxesBefore: 0,
    verifyMode: 'normal',
    verifyVerdict: null,
    verifyDetail: '',
    completionState: 'incomplete',
    completionBlockers: [],
    forecasts: [],
    forecastLints: [],
    surprise: null,
    reopens: [],
    canReverify: false,
    verifyRunning: false,
    manualOpen: 0,
    landOpen: 0,
    ...over,
  }) as EpicPhase;

const epic = (phases: EpicPhase[]): Epic => ({
  taskId: 77,
  externalId: PLAN,
  projectId: 3,
  projectSlug: 'swarmery',
  title: 'Needs you from phase state',
  status: 'active',
  startedAt: '2026-12-04T09:00:00Z',
  planDir: '/ws/plan',
  hasSummary: false,
  hasSpec: false,
  spec: null,
  phases,
  rollup: { done: 1, total: 3, pct: 33, incompletePhases: 1 },
  planRun: null,
  cardExternalId: null,
  linkedSessions: [],
});

let epics: Epic[] = [];

beforeEach(() => {
  localStorage.clear();
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      const response = (body: unknown, status = 200): Response =>
        ({ ok: status < 400, status, json: () => Promise.resolve(body) }) as Response;
      if (url.startsWith('/api/epics?')) return Promise.resolve(response(epics));
      // The Review tab's branch diff: none here, the decision is what is tested.
      if (/\/phases\/\d+\/review$/.test(url))
        return Promise.resolve(response({ error: 'no run branch', code: 'no-run-branch' }, 409));
      if (/\/docs\?path=/.test(url)) return Promise.resolve(response({ path: 'phase-1.md', content: '# doc\n' }));
      return Promise.resolve(response([]));
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
});

const REVIEW = `${LIST}/phase/1/review`;

/** No "answer" link on the page leads to the Needs you queue. (The plan head's
 *  "N phases wait on a decision" banner may: it lists several phases.) */
function noNeedsYouLinks(): void {
  for (const a of document.querySelectorAll<HTMLAnchorElement>('a[href]')) {
    const text = a.textContent ?? '';
    if (/answer/.test(text) && /\/needs-you(\?|$)/.test(a.getAttribute('href') ?? '')) {
      throw new Error(`"${a.textContent ?? ''}" links to ${a.getAttribute('href') ?? ''}`);
    }
  }
}

describe('phase page — where an open decision is answered', () => {
  it('a guard stop: banner, head action and Story row all lead to the Review tab', async () => {
    epics = [epic([phase({ guardDecision: STOP })])];
    render(<PlansAt path={`${LIST}/phase/1/story`} />);
    const banner = await screen.findByRole('link', { name: /the guard stop waits on your answer/ });
    expect(banner.getAttribute('href')).toBe(REVIEW);
    expect(banner.textContent).toContain('answer it →');
    expect(banner.textContent).not.toContain('Needs you');
    expect(screen.getByRole('link', { name: 'answer it' }).getAttribute('href')).toBe(REVIEW);
    // The Story tab's decision row.
    expect(screen.getByRole('link', { name: /^answer it →$/ }).getAttribute('href')).toBe(REVIEW);
    noNeedsYouLinks();
  });

  it('a review decision: banner and head action lead to the Review tab', async () => {
    epics = [epic([phase({ reviewDecision: { ...STOP, trigger: undefined, freeText: false } })])];
    render(<PlansAt path={`${LIST}/phase/1/story`} />);
    const banner = await screen.findByRole('link', { name: /the phase waits on your answer/ });
    expect(banner.getAttribute('href')).toBe(REVIEW);
    expect(screen.getByRole('link', { name: 'answer it' }).getAttribute('href')).toBe(REVIEW);
    noNeedsYouLinks();
  });

  it('on the Review tab itself the head action is left out', async () => {
    epics = [epic([phase({ guardDecision: STOP })])];
    render(<PlansAt path={REVIEW} />);
    await screen.findByRole('link', { name: /the guard stop waits on your answer/ });
    await waitFor(() => expect(screen.queryByRole('link', { name: 'answer it' })).toBeNull());
    noNeedsYouLinks();
  });
});
