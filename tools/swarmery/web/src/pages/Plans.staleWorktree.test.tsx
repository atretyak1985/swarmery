// @vitest-environment jsdom
//
// SC-4 (plan 098 phase 3): a phase run refused with cannot-stack over a leftover
// worktree opens the modal that explains it, and resolving it retries the SAME
// run. Over the wire: `../api` is not mocked, so the real runEpicPhase parses the
// 409 body's `worktree` and the real resolveStaleWorktree sends the POST.
//
// On its own: `npx vitest run src/pages/Plans.staleWorktree.test.tsx`.

import { cleanup, fireEvent, render, screen, waitFor, within } from '../test/render';
import { confirmPlainRun } from '../test/phaseRun';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase } from '../api/types';
import { Plans } from './Plans';
import { PLANS_ROUTE_PATHS } from './plans/plansUrl';
import { phaseLink, RUN_PHASE } from '../test/planPhase';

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
vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));
vi.mock('../lib/markdown', () => ({
  Markdown: ({ children }: { children?: string }) => <div>{children}</div>,
}));

const phase = (over: Partial<EpicPhase> = {}): EpicPhase =>
  ({
    id: 11,
    seq: 1,
    name: 'Backend',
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
  }) as EpicPhase;

const EPIC: Epic = {
  taskId: 77,
  externalId: '2026-10-09-landing',
  projectId: 3,
  projectSlug: 'swarmery',
  title: 'Landing',
  status: 'active',
  startedAt: '2026-10-09T09:00:00Z',
  planDir: '/ws/plan',
  hasSummary: false,
  hasSpec: false,
  spec: null,
  // Phase 1 finished on its own run branch (never merged); phase 2 depends on it.
  phases: [
    phase({
      checkboxesDone: 3,
      completionState: 'complete',
      completionReport: 'done',
      runState: 'done',
      runOutcome: 'completed',
      runSessionUuid: 'u-11',
    }),
    phase({ id: 12, seq: 2, name: 'Frontend', docPath: '/ws/plan/phase-2.md', docRelPath: 'phase-2.md', dependsOn: [1] }),
  ],
  rollup: { done: 3, total: 6, pct: 50, incompletePhases: 1 },
  planRun: null,
  cardExternalId: null,
  linkedSessions: [],
};

const WORKTREE = {
  path: '/wts/swarmery/phase-12',
  branch: 'swarm/phase-12',
  stackedOn: 'swarm/phase-11',
  forkPoint: '1111111111111111111111111111111111111111',
  missingTip: 'abcdef0123456789abcdef0123456789abcdef01',
  commitsAhead: 1,
  dirtyFiles: 8,
};
const MESSAGE = 'worktree acquire: the run cannot be started on its dependency branch: a leftover worktree';

let calls: { url: string; init: RequestInit | undefined }[] = [];
let refusal: Record<string, unknown> = {};
let runCount = 0;

function stubFetch(): void {
  calls = [];
  runCount = 0;
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      calls.push({ url, init });
      const json = (body: unknown, status = 200): Promise<Response> =>
        Promise.resolve({ ok: status < 400, status, json: () => Promise.resolve(body) } as Response);
      if (url.includes('/docs?')) return json({ path: 'doc.md', content: '## Goal\n' });
      if (url.startsWith('/api/epics?')) return json([EPIC]);
      if (/\/phases\/\d+\/run$/.test(url)) {
        runCount++;
        return runCount === 1 ? json(refusal, 409) : json({ status: 'running', sessionUuid: 'u-12' }, 202);
      }
      if (/\/phases\/\d+\/worktree\/resolve$/.test(url))
        return json({ action: 'continue', branch: WORKTREE.branch, committed: true, wipCommit: 'aa', mergeCommit: 'bb' });
      return json([]);
    }),
  );
}

beforeEach(() => {
  refusal = { error: 'cannot-stack', code: 'cannot-stack', message: MESSAGE, worktree: WORKTREE };
  stubFetch();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const runCalls = (): typeof calls => calls.filter((c) => /\/phases\/\d+\/run$/.test(c.url));

describe('the cannot-stack refusal over a leftover worktree', () => {
  it('opens the modal; resolving it runs the same phase a 2nd time with the same arguments', async () => {
    render(<PlansAtRoute />);
    fireEvent.click(await phaseLink(2));
    fireEvent.click(await screen.findByRole('button', { name: RUN_PHASE }));
    confirmPlainRun();

    const dialog = await screen.findByRole('dialog', { name: 'A worktree from the previous run is left over' });
    expect(within(dialog).getByText('commits: 1')).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: /Continue from this work/ }));

    await waitFor(() => expect(runCalls()).toHaveLength(2));
    const resolve = calls.find((c) => c.url.endsWith('/worktree/resolve'));
    expect(resolve?.url).toBe('/api/epics/77/phases/12/worktree/resolve');
    expect(resolve?.init?.body).toBe('{"action":"continue"}');
    const [first, second] = runCalls();
    expect(second?.url).toBe(first?.url);
    expect(second?.init?.body).toBe(first?.init?.body);
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: 'A worktree from the previous run is left over' })).toBeNull(),
    );
  });

  it('without a worktree object (an older daemon) shows the message and no modal', async () => {
    refusal = { error: 'cannot-stack', code: 'cannot-stack', message: MESSAGE };
    render(<PlansAtRoute />);
    fireEvent.click(await phaseLink(2));
    fireEvent.click(await screen.findByRole('button', { name: RUN_PHASE }));
    confirmPlainRun();

    await screen.findByText(MESSAGE);
    expect(screen.queryByRole('dialog', { name: 'A worktree from the previous run is left over' })).toBeNull();
    expect(runCalls()).toHaveLength(1);
  });
});
