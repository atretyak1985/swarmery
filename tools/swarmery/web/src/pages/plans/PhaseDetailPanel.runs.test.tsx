// @vitest-environment jsdom
//
// How the phase page reaches the phase's sessions. The header's state sentence
// carries a live-run link whenever the phase has a run session — also while the
// phase waits on an answer, when the head's primary is "answer it" (plan phase 9
// moved this out of the actions row and into the state sentence itself). The
// Runs tab (D-4, plan phase 2) is where the run list itself lives; its own tab
// label carries the count (plan phase 9 dropped the header's separate clickable
// count — the pipeline card's note is plain text, same as the mockup's).
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/plans/PhaseDetailPanel.runs.test.tsx`.
// web/tsconfig.json EXCLUDES *.test.tsx — treat the types here as documentation.

import { cleanup, configure, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase, NeedsYouDecision, PhaseState, Session } from '../../api/types';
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

const STATE_BASE: Omit<PhaseState, 'blocker' | 'next'> = {
  others: [],
  story: { runOutcome: 'partial', criteriaBefore: 0, criteriaAfter: 1, criteriaTotal: 3, agentMessage: null, guardBlocks: 0, runs: 1 },
  checks: { verifyVerdict: '', verifyDetail: '', reviewVerdict: '', reviewFindings: 0 },
};

/** GET …/phases/11/state: an open decision with options, answered in the block. */
const DECISION_STATE: PhaseState = {
  ...STATE_BASE,
  blocker: {
    code: 'decision-open',
    params: { decisionId: 'D-7', source: 'stop', trigger: 'protected-path', question: 'Allow the protected edit?' },
  },
  next: {
    id: 'answer-decision',
    enabled: true,
    options: [
      { id: 'allow-add-to-scope', consequence: 'keeps-branch' },
      { id: 'reject', consequence: 'drops-branch' },
    ],
  },
};

let phaseState: PhaseState = DECISION_STATE;

function run(id: number, title: string, startedAt: string): Session {
  return {
    id,
    projectId: 3,
    projectSlug: 'swarmery',
    projectName: 'swarmery',
    sessionUuid: `u-${String(id)}`,
    model: 'opus',
    gitBranch: null,
    cwd: null,
    status: 'completed',
    startedAt,
    endedAt: null,
    title,
    source: 'jsonl',
    planGroup: { taskId: 77, title: 'plan', role: 'phase', phaseId: 11, phaseSeq: 1, phaseName: 'Backend' },
  } as Session;
}

let sessions: Session[] = [];

beforeEach(() => {
  phaseState = DECISION_STATE;
  sessions = [run(1, 'first run', '2026-12-04T10:00:00Z'), run(2, 'second run', '2026-12-04T11:00:00Z')];
  Element.prototype.scrollIntoView = vi.fn();
  localStorage.clear();
  // The phase header opens folded; these claims read its unfolded numbers.
  localStorage.setItem('swarmery.phaseHeaderCollapsed', '0');
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      const response = (body: unknown, status = 200): Response =>
        ({ ok: status < 400, status, json: () => Promise.resolve(body) }) as Response;
      if (url.startsWith('/api/epics?')) return Promise.resolve(response(epics));
      if (url.startsWith('/api/sessions?')) return Promise.resolve(response({ sessions, nextCursor: null }));
      if (/\/phases\/11\/state$/.test(url)) return Promise.resolve(response(phaseState));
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

const STORY = `${LIST}/phase/1`;
/** `Watch live` while the agent works, `Open the run` once it does not. */
const LIVE_LINK = /^(Watch live|Open the run) →$/;

function phaseTab(): HTMLElement {
  return within(screen.getByRole('tablist', { name: 'phase details tabs' })).getByRole('tab', { selected: true });
}

describe('phase page — reaching the phase sessions', () => {
  it('the live-run link is in the state sentence while the phase waits on an answer', async () => {
    epics = [epic([phase({ runState: 'running', runSessionUuid: 'u-2', guardDecision: STOP })])];
    render(<PlansAt path={STORY} />);
    await screen.findByRole('button', { name: 'Answer it' });
    const open = screen.getByRole('link', { name: LIVE_LINK });
    expect(open.getAttribute('href')).toContain('u-2');
  });

  it('the live-run link stays on a finished phase', async () => {
    phaseState = { ...STATE_BASE, blocker: { code: 'done', params: {} }, next: { id: 'none', enabled: false } } as PhaseState;
    epics = [epic([phase({ runState: 'done', runSessionUuid: 'u-1' })])];
    render(<PlansAt path={STORY} />);
    const open = await screen.findByRole('link', { name: LIVE_LINK });
    expect(open.getAttribute('href')).toContain('u-1');
  });

  it('no run session, no live-run link', async () => {
    epics = [epic([phase({ runSessionUuid: null, guardDecision: STOP })])];
    render(<PlansAt path={STORY} />);
    await screen.findByRole('button', { name: 'Answer it' });
    expect(screen.queryByRole('link', { name: LIVE_LINK })).toBeNull();
  });

  // Plan phase 9 dropped the header's own clickable runs count (the mockup's
  // pipeline-card note is plain text); the Runs tab — its own label carrying
  // the count — is how the run table is reached now.
  it('the Runs tab carries the count and shows the run table', async () => {
    epics = [epic([phase({ guardDecision: STOP })])];
    render(<PlansAt path={STORY} />);
    // The count attaches once /api/sessions resolves, a render pass after the
    // tab itself first appears — wait for the count, not just the tab.
    await waitFor(() => expect(screen.getByRole('tab', { name: /Runs/ }).textContent).toContain('2'));
    const tab = screen.getByRole('tab', { name: /Runs/ });
    fireEvent.click(tab);
    await waitFor(() => expect(phaseTab().textContent).toContain('Runs'));
    const table = await waitFor(() => screen.getByRole('table'));
    const rows = within(table).getAllByTestId('run-row');
    expect(rows).toHaveLength(2);
    const links = within(table).getAllByRole('link');
    expect(links.map((a) => a.getAttribute('href') ?? '').join(' ')).toMatch(/u-1.*u-2/);
  });

  it('with no runs, the Runs tab carries no count', async () => {
    sessions = [];
    epics = [epic([phase({ guardDecision: STOP })])];
    render(<PlansAt path={STORY} />);
    await screen.findByRole('button', { name: 'Answer it' });
    expect(screen.getByRole('tab', { name: 'Runs' }).textContent).toBe('Runs');
  });
});
