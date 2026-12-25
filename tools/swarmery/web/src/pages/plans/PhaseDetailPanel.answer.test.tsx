// @vitest-environment jsdom
//
// Where the phase page takes the operator to answer what holds the phase. The
// answer form lives in the phase's state block, above every tab, so a link to a
// tab can only point at the page the operator is on — a dead "answer it →".
// Every "answer" on the phase page — the blocker banner, the head's action —
// therefore acts in place: it scrolls the state block's answer controls into
// view and focuses the first one, or, for hand checks, switches to Criteria. It
// never links, and never to /needs-you. (plan phase 2, D-3: Story is now
// Overview; every hold still answers there, via `phaseAnswerTab`.)
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/plans/PhaseDetailPanel.answer.test.tsx`.
// web/tsconfig.json EXCLUDES *.test.tsx — treat the types here as documentation.

import { cleanup, configure, fireEvent, render, screen, waitFor, within } from '../../test/render';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Epic, EpicPhase, NeedsYouDecision, PhaseState } from '../../api/types';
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

/** null: the state request never answers (the block stays loading). */
let phaseState: PhaseState | null = DECISION_STATE;

beforeEach(() => {
  phaseState = DECISION_STATE;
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
      if (/\/phases\/11\/state$/.test(url)) {
        return phaseState === null ? new Promise<Response>(() => undefined) : Promise.resolve(response(phaseState));
      }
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

/** The phase's selected tab (the plan list has tabs of its own). */
function phaseTab(): HTMLElement {
  return within(screen.getByRole('tablist', { name: 'phase details tabs' })).getByRole('tab', { selected: true });
}

/** The first answer control in the state block: the first option of the choice. */
async function firstAnswerControl(): Promise<HTMLElement> {
  const group = await screen.findByRole('radiogroup', { name: 'Pick an answer' });
  const first = group.querySelector<HTMLElement>('input');
  if (first === null) throw new Error('no answer control');
  expect(group.closest('#phase-answer')).not.toBeNull();
  return first;
}

describe('phase page — where an open decision is answered', () => {
  it('on Story, a guard stop: the banner is a button that focuses the answer, not a link to the page itself', async () => {
    epics = [epic([phase({ guardDecision: STOP })])];
    render(<PlansAt path={STORY} />);
    const banner = await screen.findByRole('button', { name: /the guard stop waits on your answer/ });
    expect(banner.textContent).toContain('answer it →');
    expect(banner.textContent).not.toContain('Needs you');
    expect(screen.queryByRole('link', { name: /the guard stop waits on your answer/ })).toBeNull();
    const first = await firstAnswerControl();
    expect(document.activeElement).not.toBe(first);
    fireEvent.click(banner);
    expect(document.activeElement).toBe(first);
    noNeedsYouLinks();
  });

  it('the head action is a button on every tab, and focuses the same control', async () => {
    epics = [epic([phase({ guardDecision: STOP })])];
    render(<PlansAt path={`${LIST}/phase/1/criteria`} />);
    const first = await firstAnswerControl();
    const answer = await screen.findByRole('button', { name: 'Answer it' });
    expect(screen.queryByRole('link', { name: 'Answer it' })).toBeNull();
    fireEvent.click(answer);
    expect(document.activeElement).toBe(first);
    // It stays on the tab it was on: the block heads every tab.
    expect(phaseTab().textContent).toContain('Criteria');
    noNeedsYouLinks();
  });

  it('a review decision: banner and head action focus the answer', async () => {
    epics = [epic([phase({ reviewDecision: { ...STOP, trigger: undefined, freeText: false } })])];
    render(<PlansAt path={STORY} />);
    const banner = await screen.findByRole('button', { name: /the phase waits on your answer/ });
    const first = await firstAnswerControl();
    fireEvent.click(banner);
    expect(document.activeElement).toBe(first);
    (document.activeElement as HTMLElement).blur();
    fireEvent.click(screen.getByRole('button', { name: 'Answer it' }));
    expect(document.activeElement).toBe(first);
    noNeedsYouLinks();
  });

  it('hand checks only: the banner switches to the Criteria tab while the state loads', async () => {
    // With the state in, the banner focuses the block's checklist instead.
    phaseState = null;
    epics = [epic([phase({ manualOpen: 2 })])];
    render(<PlansAt path={STORY} />);
    const banner = await screen.findByRole('button', { name: /manual checks only you can close/ });
    expect(banner.textContent).toContain('tick criteria →');
    expect(phaseTab().textContent).toContain('Overview');
    fireEvent.click(banner);
    await waitFor(() => expect(phaseTab().textContent).toContain('Criteria'));
    noNeedsYouLinks();
  });
});
