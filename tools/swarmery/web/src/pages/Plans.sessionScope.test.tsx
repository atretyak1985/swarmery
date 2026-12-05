// @vitest-environment jsdom
//
// The plan-sessions column, unscoped (plan-sessions phase filter, phase 2).
//
// The phase-scoping half of this suite (opening a phase narrowed the column
// to that phase's own sessions, via the Runs tab) is retired by plan phase 5:
// the Runs tab is gone, and a phase's own runs now show inside its own state
// block (PhaseStateBlock's "Запуски: N ▸" list, reusing RunRow) instead of in
// this column. `EpicDetail.tsx` hides the column entirely while a phase page
// is open (`hidden={onPhasePage}`) — there is no route left to reach the
// scoped column, so that half of the suite is deleted rather than chasing a
// behaviour this plan intentionally moved elsewhere. `scopePlanSessions`
// itself (the pure function) keeps its own direct unit suite in
// `src/lib/planSessionScope.test.ts`, untouched by this.
//
// What is left here — the column with no phase open — is the only state this
// module's own tests do not already cover elsewhere: that it shows every row
// of the plan with a bare count and no scope toggle, names sessions by role,
// and never leaks a card's service-prompt title.
//
// Runs with the rest of the web suite: `npm test` (vitest, also a swarmery-ci
// step). On its own: `npx vitest run src/pages/Plans.sessionScope.test.tsx`.
// web/tsconfig.json EXCLUDES *.test.tsx, and vitest transpiles without type
// checking, so NOTHING type-checks this file — treat its types as documentation.

import { cleanup, fireEvent, render, screen, waitFor, within } from '../test/render';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase, LinkedSession, Session, SessionPlanGroup } from '../api/types';
import { Plans } from './Plans';
import { PLANS_ROUTE_PATHS } from './plans/plansUrl';

/** Plans reads its selection from the route (plans-deep-links phase 1), so it
 * mounts under the real /p/:slug/plans… child paths, not a bare router. */
function PlansAtRoute(): JSX.Element {
  return (
    <MemoryRouter initialEntries={['/p/swarmery/plans']}>
      <Routes>
        {PLANS_ROUTE_PATHS.map((p) => (
          <Route key={p} path={`/p/:slug/${p}`} element={<Plans />} />
        ))}
      </Routes>
    </MemoryRouter>
  );
}

vi.mock('../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({
    slug: 'swarmery',
    project: { id: 3, slug: 'swarmery', name: 'swarmery' },
    projectId: 3,
    loading: false,
  }),
}));

// The live socket is not part of any claim here, and opening one in jsdom would
// only add a timer to clean up.
vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));

// Markdown pulls mermaid/katex; none of it is under test and all of it is slow.
vi.mock('../lib/markdown', () => ({
  Markdown: ({ children }: { children?: string }) => <div>{children}</div>,
}));

const TASK_ID = 77;
const PHASE_1 = 11;

const phase = (over: Partial<EpicPhase> = {}): EpicPhase => ({
  id: PHASE_1,
  seq: 1,
  name: 'Scope model',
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
  runSessionUuid: 'uuid-2',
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

/** The one row the column cannot place on a phase by heuristic OR by field. */
const OPERATOR_LINK: LinkedSession = {
  sessionUuid: 'operator-0000-0000-0000',
  linkSource: 'heuristic',
  confidence: 0.6,
  costUsd: null,
  startedAt: '2026-09-20T08:00:00Z',
  endedAt: null,
};

const epic = (over: Partial<Epic> = {}): Epic => ({
  taskId: TASK_ID,
  externalId: '2026-09-20-plan-sessions-phase-filter',
  projectId: 3,
  projectSlug: 'swarmery',
  title: 'plan-sessions phase filter',
  status: 'active',
  startedAt: '2026-09-20T09:00:00Z',
  planDir: '/ws/plan',
  hasSummary: false,
  hasSpec: false,
  spec: null,
  phases: [phase()],
  rollup: { done: 0, total: 3, pct: 0, incompletePhases: 1 },
  planRun: null,
  cardExternalId: null,
  linkedSessions: [OPERATOR_LINK],
  ...over,
});

function group(over: Partial<SessionPlanGroup> = {}): SessionPlanGroup {
  return {
    taskId: TASK_ID,
    title: 'plan-sessions phase filter',
    role: 'phase',
    phaseId: PHASE_1,
    phaseSeq: 1,
    phaseName: 'Scope model',
    ...over,
  };
}

function session(id: number, title: string, planGroup: SessionPlanGroup, startedAt: string): Session {
  return {
    id,
    projectId: 3,
    projectSlug: 'swarmery',
    projectName: 'swarmery',
    sessionUuid: `uuid-${String(id)}`,
    model: 'opus',
    gitBranch: null,
    cwd: null,
    status: 'completed',
    startedAt,
    endedAt: null,
    // The service-prompt-shaped title a card must never show.
    title: `You are ${title} for an approved implementation plan…`,
    source: 'jsonl',
    planGroup,
  };
}

const SESSIONS: Session[] = [
  session(1, 'the controller', group({ role: 'controller', phaseId: null, phaseSeq: null }), '2026-09-20T09:00:00Z'),
  session(2, 'the executor', group(), '2026-09-20T09:05:00Z'),
  session(3, 'a subagent', group(), '2026-09-20T09:09:00Z'),
];

/** 3 grouped sessions + 1 linked-only row. */
const TOTAL = SESSIONS.length + 1;

let epics: Epic[] = [];

function stubFetch(): void {
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) => {
      const url = String(input);
      const json = (body: unknown): Promise<Response> =>
        Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(body) } as Response);
      if (url.startsWith('/api/epics?')) return json(epics);
      if (url.startsWith('/api/sessions?')) return json({ sessions: SESSIONS, nextCursor: null });
      if (/\/docs\?path=/.test(url)) return json({ path: 'phase.md', content: '# phase\n' });
      return json([]);
    }),
  );
}

/** The column under test. */
function column(): HTMLElement {
  return screen.getByLabelText('plan sessions');
}

/** The cards currently rendered, in DOM order — never a prompt title. */
function cards(): HTMLElement[] {
  return within(column()).queryAllByRole('listitem');
}

function cardTexts(): string[] {
  return cards().map((li) => li.textContent ?? '');
}

/** No card ever shows the start of a service prompt. */
function expectNoPromptLeak(): void {
  for (const text of cardTexts()) {
    expect(text).not.toContain('You are');
  }
}

/** Mount the page and wait for the column to have loaded its sessions. */
async function mountPlans(): Promise<void> {
  render(<PlansAtRoute />);
  // Folded under the ledger until the operator opens it.
  fireEvent.click(await screen.findByRole('button', { name: 'sessions' }));
  await waitFor(() => {
    expect(cardTexts().some((t) => t.includes('plan run'))).toBe(true);
  });
}

function queryScopeToggle(): HTMLElement | null {
  return screen.queryByRole('button', { name: /^session scope:/ });
}

beforeEach(() => {
  epics = [epic()];
  localStorage.clear();
  stubFetch();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe('plan sessions column — no phase open', () => {
  it('shows every row of the plan and a bare count, with no scope toggle', async () => {
    await mountPlans();
    const texts = cardTexts();
    expect(texts).toHaveLength(TOTAL);
    expect(texts[0]).toContain('plan run');
    expect(texts.some((t) => t.includes('inferred session'))).toBe(true);
    expectNoPromptLeak();
    expect(queryScopeToggle()).toBeNull();
    expect(within(column()).getByText(String(TOTAL))).toBeTruthy();
  });
});
