// @vitest-environment jsdom
//
// SC-17: approving the wizard's third stop can send the plan for review. With
// the daemon's plan branch mode on, the status of a wizard whose plan sits in
// the project's specs/ says so (`planPrOffer`), and the third stop — and only
// the third — carries a "open the plan's PR into main" checkbox, on by default.
// Its value travels in the approve call ({"openPr": bool}). Without the offer
// (setting off, an ignored plan) there is no checkbox and approve posts as it
// always did.
//
// Through the page the operator uses (PlanningMode) and the wire: `../../api`
// is NOT mocked, `fetch` is.

import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PlanningMode } from '../PlanningMode';

vi.mock('../../workspace/ProjectContext', () => ({
  useProjectWorkspace: () => ({
    slug: 'acme',
    project: { id: 3, slug: 'acme', name: 'acme' },
    projectId: 3,
    loading: false,
  }),
}));

vi.mock('../../lib/ws', () => ({ useLiveUpdates: () => undefined }));

vi.mock('../../lib/markdown', () => ({
  Markdown: ({ children }: { children?: string }) => <div>{children}</div>,
}));

const PLAN_DIR = '/code/acme/specs/003-bulk-export';

function statusAt(stage: string, offer: boolean | undefined): Record<string, unknown> {
  return {
    planningSessionId: 11,
    active: false,
    sessionUuid: 'u-staged-pr',
    sessionId: 42,
    startedAt: '2026-12-18T10:00:00Z',
    status: 'awaiting_review',
    stage,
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
    ...(offer === undefined ? {} : { planPrOffer: offer }),
  };
}

const files = {
  files: [
    { path: 'README.md', type: 'file', size: 40, modTime: '2026-12-18T10:01:00Z', editable: true },
    { path: 'spec.md', type: 'file', size: 40, modTime: '2026-12-18T10:01:00Z', editable: true },
    { path: 'phase-1-core.md', type: 'file', size: 40, modTime: '2026-12-18T10:01:00Z', editable: true },
  ],
  truncated: false,
};

let calls: { url: string; init: RequestInit | undefined }[] = [];

function stubFetch(status: Record<string, unknown>): void {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      calls.push({ url, init });
      const method = init?.method ?? 'GET';
      const json = (body: unknown, code = 200): Promise<Response> =>
        Promise.resolve({
          ok: true,
          status: code,
          json: () => Promise.resolve(body),
          text: () => Promise.resolve(JSON.stringify(body)),
        } as Response);
      if (method === 'POST' && /\/planning\/stage\/approve$/.test(url)) return json({ status: 'done' });
      if (/\/api\/projects\/3\/planning\/files(\?|$)/.test(url)) return json(files);
      const doc = /\/api\/projects\/3\/planning\/doc\?path=([^&]+)/.exec(url);
      if (doc !== null && method === 'GET') {
        return json({ path: decodeURIComponent(doc[1] ?? ''), content: '# doc\n' });
      }
      if (/\/api\/projects\/3\/planning$/.test(url) && method === 'GET') return json(status);
      return json([]);
    }),
  );
}

async function mount(stage: string, offer: boolean | undefined): Promise<void> {
  stubFetch(statusAt(stage, offer));
  render(
    <MemoryRouter>
      <PlanningMode />
    </MemoryRouter>,
  );
  await screen.findByRole('button', { name: /^approve/i });
}

function prBox(): HTMLInputElement | null {
  return screen.queryByRole('checkbox', { name: /plan.*pr|pr.*plan/i }) as HTMLInputElement | null;
}

function approveBody(): Record<string, unknown> | undefined {
  const post = calls.find((c) => c.init?.method === 'POST' && c.url.endsWith('/planning/stage/approve'));
  if (post === undefined) return undefined;
  const raw = post.init?.body;
  return raw === undefined || raw === null ? {} : (JSON.parse(String(raw)) as Record<string, unknown>);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('the plan PR checkbox at the wizard\'s stops', () => {
  it('SC-17: the third stop offers it, on by default', async () => {
    await mount('phases', true);
    const box = prBox();
    expect(box).not.toBeNull();
    expect(box?.checked).toBe(true);
  });

  it('SC-17: approving with the box on sends openPr: true', async () => {
    await mount('phases', true);
    fireEvent.click(screen.getByRole('button', { name: /^approve/i }));
    await waitFor(() => {
      expect(approveBody()).toBeDefined();
    });
    expect(approveBody()?.openPr).toBe(true);
  });

  it('SC-17: approving with the box cleared sends openPr: false', async () => {
    await mount('phases', true);
    const box = prBox();
    expect(box).not.toBeNull();
    fireEvent.click(box as HTMLInputElement);
    expect(box?.checked).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: /^approve/i }));
    await waitFor(() => {
      expect(approveBody()).toBeDefined();
    });
    expect(approveBody()?.openPr).toBe(false);
  });

  it('SC-17: the first and second stops carry no checkbox', async () => {
    await mount('spec', true);
    expect(prBox()).toBeNull();
    cleanup();
    vi.unstubAllGlobals();
    await mount('plan', true);
    expect(prBox()).toBeNull();
  });

  it('SC-17: without the offer (setting off, ignored plan) there is no checkbox and approve sends no openPr', async () => {
    await mount('phases', undefined);
    expect(prBox()).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /^approve/i }));
    await waitFor(() => {
      expect(approveBody()).toBeDefined();
    });
    expect(approveBody()?.openPr).toBeUndefined();
  });

  it('SC-17: an offer of false shows no checkbox either', async () => {
    await mount('phases', false);
    expect(prBox()).toBeNull();
  });
});
