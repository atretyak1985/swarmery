// @vitest-environment jsdom
//
// The planning wizard belongs to ONE project. Switching the project tab keeps the
// route element, so without its own identity per project the page carried project A's
// error, idea and busy flag — and A's late status response — onto project B.

import { act, cleanup, fireEvent, render, screen, waitFor } from '../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PlanningMode } from './PlanningMode';

const A = { slug: 'alpha', project: { id: 1, slug: 'alpha', name: 'Alpha' }, projectId: 1, loading: false };
const B = { slug: 'beta', project: { id: 2, slug: 'beta', name: 'Beta' }, projectId: 2, loading: false };
let current = A;

vi.mock('../workspace/ProjectContext', () => ({ useProjectWorkspace: () => current }));
vi.mock('../lib/ws', () => ({ useLiveUpdates: () => undefined }));
vi.mock('../lib/markdown', () => ({
  Markdown: ({ children }: { children?: string }) => <div>{children}</div>,
}));

const idle = {
  planningSessionId: 0, active: false, sessionUuid: '', sessionId: null, startedAt: null, status: '',
  stage: '', currentQuestion: null, runningPlan: null, rawReply: null, history: [], planDir: null,
  mode: '', model: '', effort: '', reviseTaskId: null, lastError: null,
};
const NO_HOME = 'project has no plans home';
const IDEA = 'describe what you want to build';

/** POSTs per project; the answers each test can override. */
let posts: string[] = [];
let respond: (url: string, method: string) => Promise<Response>;

function reply(status: number, body: unknown): Response {
  return { ok: status < 400, status, json: () => Promise.resolve(body) } as Response;
}

const page = (): JSX.Element => (
  <MemoryRouter>
    <PlanningMode />
  </MemoryRouter>
);

const ideaBox = (): HTMLTextAreaElement => screen.getByLabelText(IDEA) as HTMLTextAreaElement;
const startButton = (): HTMLButtonElement =>
  screen.getByRole('button', { name: 'Start planning' }) as HTMLButtonElement;

beforeEach(() => {
  current = A;
  posts = [];
  localStorage.clear();
  respond = (url, method) =>
    Promise.resolve(method === 'POST' ? reply(202, { sessionUuid: 'u' }) : reply(200, /planning$/.test(url) ? idle : []));
  vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => {
    const method = init?.method ?? 'GET';
    if (method === 'POST') posts.push(String(input));
    return respond(String(input), method);
  });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('switching projects on the planning page', () => {
  it("does not carry one project's refusal or idea onto another, and keeps each draft", async () => {
    const base = respond;
    respond = (url, method) =>
      method === 'POST' && url.includes('/projects/1/') ? Promise.resolve(reply(409, { error: NO_HOME })) : base(url, method);
    const view = render(page());
    await screen.findByLabelText(IDEA);
    fireEvent.change(ideaBox(), { target: { value: 'idea for alpha' } });
    fireEvent.click(startButton());
    await screen.findByText(NO_HOME);

    current = B;
    view.rerender(page());
    await screen.findByLabelText(IDEA);
    expect(screen.queryByText(NO_HOME)).toBeNull();
    expect(ideaBox().value).toBe('');

    current = A;
    view.rerender(page());
    await screen.findByLabelText(IDEA);
    expect(ideaBox().value).toBe('idea for alpha');
  });

  it('starts a planner in a second project while the first start is still pending', async () => {
    const base = respond;
    respond = (url, method) =>
      method === 'POST' && url.includes('/projects/1/') ? new Promise(() => undefined) : base(url, method);
    const view = render(page());
    await screen.findByLabelText(IDEA);
    fireEvent.change(ideaBox(), { target: { value: 'one' } });
    fireEvent.click(startButton());

    current = B;
    view.rerender(page());
    await screen.findByLabelText(IDEA);
    fireEvent.change(ideaBox(), { target: { value: 'two' } });
    expect(startButton().disabled).toBe(false);
    fireEvent.click(startButton());
    await waitFor(() => expect(posts).toEqual(['/api/projects/1/planning', '/api/projects/2/planning']));
  });

  it("ignores the first project's status when it arrives after the switch", async () => {
    let late: (r: Response) => void = () => undefined;
    const base = respond;
    respond = (url, method) =>
      method === 'GET' && url.includes('/projects/1/')
        ? new Promise<Response>((resolve) => {
            late = resolve;
          })
        : base(url, method);
    const view = render(page());
    current = B;
    view.rerender(page());
    await screen.findByLabelText(IDEA);
    await act(async () => {
      late(reply(200, { ...idle, active: true, status: 'generating', sessionUuid: 'u-alpha', startedAt: new Date().toISOString() }));
      await new Promise((r) => setTimeout(r, 0));
    });
    expect(screen.queryByLabelText(IDEA)).not.toBeNull();
  });
});
