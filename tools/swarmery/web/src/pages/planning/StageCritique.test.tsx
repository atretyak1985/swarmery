// @vitest-environment jsdom
//
// The critique card of the plan stage's review stop (plan 101, phase 3): the
// answer of a fresh critic to "what is weakest in this plan", read through
//   GET  /api/projects/{id}/planning/critique → {critique: null | {…}}
//   POST /api/projects/{id}/planning/critique → 202 ("run again")
// `../../api` is NOT mocked, `fetch` is, so the tests pin the wire.

import { cleanup, fireEvent, render, screen, waitFor } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { StageCritique } from './StageCritique';

vi.mock('../../lib/ws', () => ({ useLiveUpdates: () => undefined }));

type Wire = Record<string, unknown>;

const POINT_README = {
  number: 1,
  what: 'The rollout has no way back once the column is dropped',
  evidence: ['README.md:42', 'internal/store/migrate.go:118'],
  cost: 'A failed deploy loses the export history',
  change: 'Keep the old column for one release and drop it in a later phase',
  confidence: 'high',
  file: 'README.md',
  returnable: true,
};
const POINT_DATA = {
  number: 2,
  what: 'The data model names no index for the export query',
  evidence: ['data-model.md:7'],
  cost: 'A 100k-row export scans the table',
  change: 'Add an index on (project_id, created_at)',
  confidence: 'medium',
  file: 'data-model.md',
  returnable: true,
};
const POINT_SPEC = {
  number: 3,
  what: 'SC-2 cannot be measured as written',
  evidence: ['spec.md:12'],
  cost: 'The phase can never be ticked honestly',
  change: 'Name the row count and the time limit',
  confidence: 'low',
  file: 'spec.md',
  returnable: false,
};

function critique(over: Wire): Wire {
  return {
    status: 'done',
    points: [],
    notChecked: '',
    rawReply: '',
    detail: '',
    stale: false,
    taken: [],
    sessionUuid: 'crit-uuid-1',
    startedAt: '2026-12-26T10:00:00Z',
    finishedAt: null,
    ...over,
  };
}

const STATES: Record<string, Wire | null> = {
  running: critique({ status: 'running', points: [] }),
  done: critique({
    status: 'done',
    points: [POINT_README, POINT_DATA, POINT_SPEC],
    notChecked: 'The CI workflow files were not read',
    finishedAt: '2026-12-26T10:03:00Z',
  }),
  failed: critique({
    status: 'failed',
    detail: 'the reply has no fenced json block',
    rawReply: 'I think the plan is mostly fine, but…',
    finishedAt: '2026-12-26T10:03:00Z',
  }),
  cancelled: critique({ status: 'cancelled', finishedAt: '2026-12-26T10:01:00Z' }),
  none: null,
  stale: critique({
    status: 'done',
    stale: true,
    points: [POINT_README, POINT_DATA],
    finishedAt: '2026-12-26T10:03:00Z',
  }),
};

let calls: { url: string; init: RequestInit | undefined }[] = [];
let current: Wire | null = null;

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
      if (/\/api\/projects\/3\/planning\/critique$/.test(url)) {
        if (method === 'POST') return json({ critique: critique({ status: 'running' }) }, 202);
        return json({ critique: current });
      }
      return json([]);
    }),
  );
}

const onChosenChange = vi.fn();
const onOpenFile = vi.fn();

function mount(state: keyof typeof STATES, chosen: number[] = []): void {
  current = STATES[state] ?? null;
  render(
    <MemoryRouter>
      <StageCritique
        projectId={3}
        planFiles={['README.md', 'data-model.md', 'spec.md']}
        chosen={chosen}
        onChosenChange={onChosenChange}
        onOpenFile={onOpenFile}
      />
    </MemoryRouter>,
  );
}

async function card(): Promise<HTMLElement> {
  return screen.findByRole('region', { name: /what is weakest/i });
}

beforeEach(() => {
  stubFetch();
  onChosenChange.mockReset();
  onOpenFile.mockReset();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('critique card — the six states', () => {
  // SC-3: a running critic is one line with a link to its session.
  it('SC-3: running shows one line and a link to the critic session', async () => {
    mount('running');
    await card();
    expect(await screen.findByText(/critic is reading the plan/i)).toBeTruthy();
    const link = screen.getByRole('link', { name: /session/i });
    expect(link.getAttribute('href')).toContain('crit-uuid-1');
    expect(screen.queryAllByRole('checkbox')).toHaveLength(0);
  });

  // SC-3: a finished critique lists its points, then what it did not check.
  it('SC-3: done shows the points and "Not checked"', async () => {
    mount('done');
    await card();
    expect(await screen.findByText(POINT_README.what)).toBeTruthy();
    expect(screen.getByText(POINT_DATA.what)).toBeTruthy();
    expect(screen.getByText(POINT_SPEC.what)).toBeTruthy();
    expect(screen.getByText(/not checked/i)).toBeTruthy();
    expect(screen.getByText(/CI workflow files were not read/)).toBeTruthy();
    // The confidence is a word.
    expect(screen.getAllByText(/high confidence/i).length).toBeGreaterThan(0);
    // A group with a legend.
    expect(screen.getByRole('group', { name: /points/i })).toBeTruthy();
  });

  // SC-4: the first point starts open; the others are one click away.
  it('SC-4: the first point is open, the second opens on a click', async () => {
    mount('done');
    await card();
    expect(await screen.findByText(POINT_README.change)).toBeTruthy();
    expect(screen.queryByText(POINT_DATA.change)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: new RegExp(POINT_DATA.what.slice(0, 20)) }));
    expect(await screen.findByText(POINT_DATA.change)).toBeTruthy();
  });

  // SC-4: evidence naming a plan file opens it; evidence naming code is text.
  it('SC-4: plan-file evidence opens the file; code evidence is plain text', async () => {
    mount('done');
    await card();
    fireEvent.click(await screen.findByRole('button', { name: 'README.md:42' }));
    expect(onOpenFile).toHaveBeenCalledWith('README.md');
    expect(screen.queryByRole('button', { name: 'internal/store/migrate.go:118' })).toBeNull();
    expect(screen.getByText('internal/store/migrate.go:118')).toBeTruthy();
  });

  // SC-5: choosing a point reports its number.
  it('SC-5: ticking a point reports its number', async () => {
    mount('done');
    await card();
    const boxes = await screen.findAllByRole('checkbox');
    fireEvent.click(boxes[1] as HTMLElement);
    expect(onChosenChange).toHaveBeenCalledWith([2]);
  });

  // SC-6: a failed critic says why, offers a new run, and folds the raw reply.
  it('SC-6: failed shows the reason, "Run again" and the raw reply folded', async () => {
    mount('failed');
    await card();
    expect(await screen.findByText(/no fenced json block/)).toBeTruthy();
    const raw = screen.getByText(/I think the plan is mostly fine/);
    expect(raw.closest('details')).not.toBeNull();
    const again = screen.getByRole('button', { name: /run again/i });
    fireEvent.click(again);
    await waitFor(() => {
      expect(calls.filter((c) => c.init?.method === 'POST' && c.url.endsWith('/planning/critique'))).toHaveLength(1);
    });
  });

  // SC-6: a cancelled critic is one line and a button to run it.
  it('SC-6: cancelled shows one line and "Run the critic"', async () => {
    mount('cancelled');
    await card();
    expect(await screen.findByRole('button', { name: /run the critic/i })).toBeTruthy();
    expect(screen.getByText(/cancelled/i)).toBeTruthy();
    expect(screen.queryAllByRole('checkbox')).toHaveLength(0);
  });

  // SC-6: no critique yet is one line and a button to run it.
  it('SC-6: none shows one line and "Run the critic"', async () => {
    mount('none');
    await card();
    expect(await screen.findByRole('button', { name: /run the critic/i })).toBeTruthy();
    expect(screen.queryAllByRole('checkbox')).toHaveLength(0);
  });

  // SC-7: a critique of an older version of the plan says so above the
  // points, offers a new run, and its points stay selectable.
  it('SC-7: stale says the plan changed, offers "Run again", points stay selectable', async () => {
    mount('stale');
    await card();
    expect(await screen.findByText(/the plan changed after this was written/i)).toBeTruthy();
    expect(screen.getByRole('button', { name: /run again/i })).toBeTruthy();
    const boxes = screen.getAllByRole('checkbox');
    expect(boxes).toHaveLength(2);
    expect((boxes[0] as HTMLInputElement).disabled).toBe(false);
  });

  // The state is announced politely.
  it('announces the state through aria-live="polite"', async () => {
    mount('running');
    const region = await card();
    expect(region.querySelector('[aria-live="polite"]')).not.toBeNull();
  });
});

describe('critique card — a point about a spec-stage file', () => {
  // SC-5: returnable:false has no checkbox and says to fix it by hand.
  it('SC-5: returnable:false renders no checkbox and names its file', async () => {
    mount('done');
    await card();
    expect(await screen.findByText(POINT_SPEC.what)).toBeTruthy();
    // Three points, two of them returnable.
    expect(screen.getAllByRole('checkbox')).toHaveLength(2);
    expect(screen.getByText(/fix this in/i).textContent).toMatch(/spec\.md/);
    expect(screen.getByText(/by hand/i)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^spec\.md$/ }));
    expect(onOpenFile).toHaveBeenCalledWith('spec.md');
  });
});
