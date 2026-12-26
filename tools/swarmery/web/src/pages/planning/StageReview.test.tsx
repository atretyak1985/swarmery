// @vitest-environment jsdom
//
// The staged wizard's review stop on the planning page (SC-10, FR-2): when the
// planner closes a stage the wizard sits in `awaiting_review`, and the page
// shows the files that stage wrote, an Approve and a Return button, and a
// remark box that a selected fragment of the open file can be quoted into.
//
// Every claim is made through the page the operator uses (PlanningMode) and
// the WIRE it talks to: `../../api` is NOT mocked, `fetch` is. So the tests
// pin the routes the daemon already serves —
//   GET  /api/projects/{id}/planning/files
//   GET  /api/projects/{id}/planning/doc?path=
//   POST /api/projects/{id}/planning/stage/approve
//   POST /api/projects/{id}/planning/stage/return {remark, critiquePoints?}
//   GET  /api/projects/{id}/planning/critique (plan stage only, plan 101)
// — and say nothing about how the screen is put together.

import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PlanningMode } from '../PlanningMode';

vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({
    slug: 'swarmery',
    project: { id: 3, slug: 'swarmery', name: 'swarmery' },
    projectId: 3,
    loading: false,
  }),
}));

vi.mock('../../lib/ws', () => ({ useLiveUpdates: () => undefined }));

// Markdown pulls mermaid/katex; plain text keeps the doc body one text node.
vi.mock('../../lib/markdown', () => ({
  Markdown: ({ children }: { children?: string }) => <div>{children}</div>,
}));

const PLAN_DIR = '/ws/swarmery/workspace/working/2026/12/17/bulk-export/plan';
const FRAGMENT = 'streams a CSV of every report row';
const SPEC_BODY = `# Spec\n\nThe export ${FRAGMENT} without paging.\n`;

/** The wizard stopped after the spec stage, waiting for the operator. */
const reviewStatus = {
  planningSessionId: 11,
  active: false,
  sessionUuid: 'u-staged-1',
  sessionId: 42,
  startedAt: '2026-12-17T10:00:00Z',
  status: 'awaiting_review',
  stage: 'spec',
  currentQuestion: null,
  runningPlan: { title: 'Bulk export', description: 'CSV export of reports' },
  rawReply: null,
  history: [],
  planDir: PLAN_DIR,
  mode: 'plan',
  model: 'claude-opus-5-5',
  effort: 'high',
  reviseTaskId: null,
  lastError: null,
};

const specStageFiles = [
  { path: 'research.md', type: 'file', size: 40, modTime: '2026-12-17T10:01:00Z', editable: true },
  { path: 'spec.md', type: 'file', size: 60, modTime: '2026-12-17T10:01:00Z', editable: true },
  { path: 'checklists', type: 'dir', size: 0, modTime: '2026-12-17T10:01:00Z', editable: false },
  { path: 'checklists/requirements.md', type: 'file', size: 30, modTime: '2026-12-17T10:01:00Z', editable: true },
];

const stageFiles = {
  files: [
    { path: 'research.md', type: 'file', size: 40, modTime: '2026-12-17T10:01:00Z', editable: true },
    { path: 'spec.md', type: 'file', size: 60, modTime: '2026-12-17T10:01:00Z', editable: true },
    { path: 'checklists', type: 'dir', size: 0, modTime: '2026-12-17T10:01:00Z', editable: false },
    {
      path: 'checklists/requirements.md',
      type: 'file',
      size: 30,
      modTime: '2026-12-17T10:01:00Z',
      editable: true,
    },
  ],
  truncated: false,
};

const docs: Record<string, string> = {
  'research.md': '# Research\n\nNothing surprising.\n',
  'spec.md': SPEC_BODY,
  'checklists/requirements.md': '# Requirements\n\n- [ ] ok\n',
};

let calls: { url: string; init: RequestInit | undefined }[] = [];
/** What GET …/planning returns; a test swaps it for another stage. */
let statusBody: Record<string, unknown> = reviewStatus;
/** What GET …/planning/critique answers: an HTTP status and a body. */
let critiqueReply: { status: number; body: unknown } = { status: 200, body: { critique: null } };

function stubFetch(): void {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      calls.push({ url, init });
      const method = init?.method ?? 'GET';
      const json = (body: unknown, status = 200): Promise<Response> =>
        Promise.resolve({
          ok: status < 400,
          status,
          json: () => Promise.resolve(body),
          text: () => Promise.resolve(JSON.stringify(body)),
        } as Response);
      if (method === 'POST' && /\/planning\/stage\/(approve|return)$/.test(url)) {
        return json({ status: 'proceeding' }, 202);
      }
      if (/\/api\/projects\/3\/planning\/critique$/.test(url)) {
        if (method === 'POST') return json({ critique: { ...critiqueOf('running') } }, 202);
        return json(critiqueReply.body, critiqueReply.status);
      }
      if (/\/api\/projects\/3\/planning\/files(\?|$)/.test(url)) return json(stageFiles);
      const doc = /\/api\/projects\/3\/planning\/doc\?path=([^&]+)/.exec(url);
      if (doc !== null && method === 'GET') {
        const path = decodeURIComponent(doc[1] ?? '');
        return json({ path, content: docs[path] ?? '' });
      }
      if (/\/api\/projects\/3\/planning$/.test(url) && method === 'GET') return json(statusBody);
      return json([]);
    }),
  );
}

function postsTo(suffix: string): { url: string; init: RequestInit | undefined }[] {
  return calls.filter((c) => c.init?.method === 'POST' && c.url.endsWith(suffix));
}

const CRITIQUE_POINTS = [
  {
    number: 1,
    what: 'The rollout has no way back once the column is dropped',
    evidence: ['README.md:42'],
    cost: 'A failed deploy loses the export history',
    change: 'Keep the old column for one release',
    confidence: 'high',
    file: 'README.md',
    returnable: true,
  },
  {
    number: 2,
    what: 'The data model names no index for the export query',
    evidence: ['data-model.md:7'],
    cost: 'A 100k-row export scans the table',
    change: 'Add an index on (project_id, created_at)',
    confidence: 'medium',
    file: 'data-model.md',
    returnable: true,
  },
  {
    number: 3,
    what: 'SC-2 cannot be measured as written',
    evidence: ['spec.md:12'],
    cost: 'The phase can never be ticked honestly',
    change: 'Name the row count and the time limit',
    confidence: 'low',
    file: 'spec.md',
    returnable: false,
  },
];

/** A critique wire body in one of the six states (none = null). */
function critiqueOf(state: string): Record<string, unknown> | null {
  if (state === 'none') return null;
  const base = {
    status: state === 'stale' ? 'done' : state,
    points: state === 'done' || state === 'stale' ? CRITIQUE_POINTS : [],
    notChecked: state === 'done' ? 'The CI workflow files were not read' : '',
    rawReply: state === 'failed' ? 'not json at all' : '',
    detail: state === 'failed' ? 'the reply has no fenced json block' : '',
    stale: state === 'stale',
    taken: [],
    sessionUuid: 'crit-uuid-1',
    startedAt: '2026-12-26T10:00:00Z',
    finishedAt: state === 'running' ? null : '2026-12-26T10:03:00Z',
  };
  return base;
}

const planStageFiles = {
  files: [
    { path: 'README.md', type: 'file', size: 80, modTime: '2026-12-17T10:05:00Z', editable: true },
    { path: 'data-model.md', type: 'file', size: 40, modTime: '2026-12-17T10:05:00Z', editable: true },
    ...stageFiles.files,
  ],
  truncated: false,
};

/** The wizard stopped after the plan stage, with the critique in `state`. */
async function mountPlanStop(state: string): Promise<void> {
  statusBody = { ...reviewStatus, stage: 'plan' };
  critiqueReply = { status: 200, body: { critique: critiqueOf(state) } };
  stageFiles.files = planStageFiles.files;
  render(
    <MemoryRouter>
      <PlanningMode />
    </MemoryRouter>,
  );
  await screen.findAllByText(/README\.md/);
  await screen.findByRole('region', { name: /what is weakest/i });
}

function critiqueGets(): number {
  return calls.filter((c) => (c.init?.method ?? 'GET') === 'GET' && c.url.endsWith('/planning/critique')).length;
}

async function mountReview(): Promise<void> {
  render(
    <MemoryRouter>
      <PlanningMode />
    </MemoryRouter>,
  );
  await screen.findAllByText(/spec\.md/);
}

function approveButton(): HTMLButtonElement {
  return screen.getByRole('button', { name: /^approve/i }) as HTMLButtonElement;
}

function returnButton(): HTMLButtonElement {
  return screen.getByRole('button', { name: /^return/i }) as HTMLButtonElement;
}

function remarkBox(): HTMLTextAreaElement | HTMLInputElement {
  return screen.getByLabelText(/remark/i) as HTMLTextAreaElement | HTMLInputElement;
}

/** The text node of the rendered doc that holds `needle`. */
function textNodeWith(needle: string): Text | null {
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
    if ((n.textContent ?? '').includes(needle)) return n as Text;
  }
  return null;
}

/** Select `needle` inside the rendered doc the way a mouse drag would. */
function selectFragment(needle: string): void {
  const node = textNodeWith(needle);
  if (node === null) throw new Error(`"${needle}" is not on screen`);
  const at = (node.textContent ?? '').indexOf(needle);
  const range = document.createRange();
  range.setStart(node, at);
  range.setEnd(node, at + needle.length);
  const sel = window.getSelection();
  sel?.removeAllRanges();
  sel?.addRange(range);
  const host = node.parentElement ?? document.body;
  fireEvent.mouseDown(host);
  fireEvent.mouseUp(host);
  document.dispatchEvent(new Event('selectionchange'));
}

/** Open spec.md in the stage's file view and wait for its body. */
async function openSpec(): Promise<void> {
  const entries = screen.getAllByText(/^spec\.md$/);
  fireEvent.click(entries[0] as HTMLElement);
  await waitFor(() => {
    expect(textNodeWith(FRAGMENT)).not.toBeNull();
  });
}

beforeEach(() => {
  stageFiles.files = specStageFiles;
  statusBody = reviewStatus;
  critiqueReply = { status: 200, body: { critique: null } };
  stubFetch();
});

afterEach(() => {
  cleanup();
  window.getSelection()?.removeAllRanges();
  vi.unstubAllGlobals();
});

describe('staged wizard review stop', () => {
  // SC-10: the stop shows the files the stage just wrote, from the wizard's plan dir.
  it('SC-10: lists the files the stage wrote', async () => {
    await mountReview();
    expect(calls.some((c) => /\/api\/projects\/3\/planning\/files/.test(c.url))).toBe(true);
    expect(screen.getAllByText(/research\.md/).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/requirements\.md/).length).toBeGreaterThan(0);
  });

  // SC-10: opening a stage file shows its content, read through planning/doc.
  it('SC-10: opens a stage file and shows its content', async () => {
    await mountReview();
    await openSpec();
    expect(calls.some((c) => c.url.includes('/api/projects/3/planning/doc?path=spec.md'))).toBe(true);
  });

  // SC-10: both decisions are on screen at the stop.
  it('SC-10: offers Approve and Return', async () => {
    await mountReview();
    expect(approveButton()).toBeTruthy();
    expect(returnButton()).toBeTruthy();
    expect(approveButton().disabled).toBe(false);
  });

  // SC-10: a return without a remark would give the planner nothing to fix.
  it('SC-10: Return is disabled until the remark has text', async () => {
    await mountReview();
    expect(returnButton().disabled).toBe(true);
    fireEvent.change(remarkBox(), { target: { value: '   ' } });
    expect(returnButton().disabled).toBe(true);
    fireEvent.change(remarkBox(), { target: { value: 'name the error budget' } });
    expect(returnButton().disabled).toBe(false);
  });

  // SC-10: Approve calls the approve route — and nothing else.
  it('SC-10: Approve posts to planning/stage/approve', async () => {
    await mountReview();
    fireEvent.click(approveButton());
    await waitFor(() => {
      expect(postsTo('/api/projects/3/planning/stage/approve')).toHaveLength(1);
    });
    expect(postsTo('/api/projects/3/planning/stage/return')).toHaveLength(0);
  });

  // SC-10: Return calls the return route with the operator's remark.
  it('SC-10: Return posts the remark to planning/stage/return', async () => {
    await mountReview();
    fireEvent.change(remarkBox(), { target: { value: 'name the error budget in the criteria' } });
    fireEvent.click(returnButton());
    await waitFor(() => {
      expect(postsTo('/api/projects/3/planning/stage/return')).toHaveLength(1);
    });
    const body = JSON.parse(String(postsTo('/api/projects/3/planning/stage/return')[0]?.init?.body)) as {
      remark?: string;
    };
    expect(body.remark).toContain('name the error budget in the criteria');
    expect(postsTo('/api/projects/3/planning/stage/approve')).toHaveLength(0);
  });

  // SC-10: a fragment selected in the file view lands in the remark as a quote
  // that names its file.
  it('SC-10: quoting a selected fragment adds "> fragment" and "— file" to the remark', async () => {
    await mountReview();
    await openSpec();
    selectFragment(FRAGMENT);
    fireEvent.click(screen.getByRole('button', { name: /quote/i }));
    await waitFor(() => {
      expect(remarkBox().value).toContain(`> ${FRAGMENT}`);
    });
    expect(remarkBox().value).toContain('— spec.md');
  });

  // SC-10: the quote is added to what the operator already wrote, not over it,
  // and a quoted remark is enough to send the stage back.
  it('SC-10: a quote keeps the typed remark and enables Return', async () => {
    await mountReview();
    await openSpec();
    fireEvent.change(remarkBox(), { target: { value: 'too vague:' } });
    selectFragment(FRAGMENT);
    fireEvent.click(screen.getByRole('button', { name: /quote/i }));
    await waitFor(() => {
      expect(remarkBox().value).toContain(`> ${FRAGMENT}`);
    });
    expect(remarkBox().value).toContain('too vague:');
    expect(returnButton().disabled).toBe(false);
  });
});

describe('the critique at the plan stop (plan 101)', () => {
  // SC-5: chosen points alone are enough to send the stage back.
  it('SC-5: points alone enable the return and the body holds the chosen numbers', async () => {
    await mountPlanStop('done');
    expect(returnButton().disabled).toBe(true);
    expect(screen.getByText(/returning needs a remark or a point/i)).toBeTruthy();
    const boxes = await screen.findAllByRole('checkbox', { name: /point/i });
    expect(boxes).toHaveLength(2);
    fireEvent.click(boxes[0] as HTMLElement);
    fireEvent.click(boxes[1] as HTMLElement);
    expect(returnButton().disabled).toBe(false);
    expect(returnButton().textContent).toMatch(/return with 2 points/i);
    fireEvent.click(returnButton());
    await waitFor(() => {
      expect(postsTo('/api/projects/3/planning/stage/return')).toHaveLength(1);
    });
    const body = JSON.parse(String(postsTo('/api/projects/3/planning/stage/return')[0]?.init?.body)) as {
      remark?: string;
      critiquePoints?: number[];
    };
    expect(body.critiquePoints).toEqual([1, 2]);
    expect(body.remark ?? '').toBe('');
    // The points are never pasted into the remark box.
    expect(remarkBox().value).toBe('');
  });

  // SC-5: a remark without points sends no critiquePoints.
  it('SC-5: a remark alone sends no critiquePoints', async () => {
    await mountPlanStop('done');
    fireEvent.change(remarkBox(), { target: { value: 'tighten the rollout' } });
    fireEvent.click(returnButton());
    await waitFor(() => {
      expect(postsTo('/api/projects/3/planning/stage/return')).toHaveLength(1);
    });
    const body = JSON.parse(String(postsTo('/api/projects/3/planning/stage/return')[0]?.init?.body)) as {
      remark?: string;
      critiquePoints?: number[];
    };
    expect(body.remark).toBe('tighten the rollout');
    expect(body.critiquePoints ?? []).toEqual([]);
  });

  // SC-6: the critic never blocks the decision.
  it.each(['running', 'done', 'failed', 'cancelled', 'none', 'stale'])(
    'SC-6: Approve is enabled while the critique is %s',
    async (state) => {
      await mountPlanStop(state);
      expect(approveButton().disabled).toBe(false);
    },
  );

  // SC-3: the critique belongs to the plan stage only.
  it.each(['spec', 'phases'])('SC-3: stage %s makes 0 critique requests', async (stage) => {
    statusBody = { ...reviewStatus, stage };
    critiqueReply = { status: 200, body: { critique: critiqueOf('done') } };
    render(
      <MemoryRouter>
        <PlanningMode />
      </MemoryRouter>,
    );
    await screen.findByRole('button', { name: /^approve/i });
    await new Promise((r) => setTimeout(r, 50));
    expect(critiqueGets()).toBe(0);
    expect(screen.queryByRole('region', { name: /what is weakest/i })).toBeNull();
  });

  // SC-3: an older daemon without the route shows no card and keeps the page.
  it('SC-3: a 404 from an older daemon shows no card', async () => {
    statusBody = { ...reviewStatus, stage: 'plan' };
    critiqueReply = { status: 404, body: { error: 'not found' } };
    stageFiles.files = planStageFiles.files;
    render(
      <MemoryRouter>
        <PlanningMode />
      </MemoryRouter>,
    );
    await screen.findAllByText(/README\.md/);
    await waitFor(() => {
      expect(critiqueGets()).toBeGreaterThan(0);
    });
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole('region', { name: /what is weakest/i })).toBeNull();
    expect(approveButton().disabled).toBe(false);
    expect(screen.getByText(/returning needs a remark$/i)).toBeTruthy();
  });
});
