// @vitest-environment jsdom
//
// The classifier's label queue on Learning → Classifier (it left the Inbox). The
// claims:
//
//   1. A fetched queue renders one group per session; an option click posts that
//      option as ground truth, and "✓ right" posts every answer of the group (SC-1).
//   2. An audit sample marks the agent's option "· agent says" and shows the
//      agreement line; answering it reloads the triage audit (SC-2).
//   3. skip posts nothing; an empty queue says "Nothing to check.".
//   4. The queue narrows to the page's project scope.
//   5. The Inbox no longer fetches lesson candidates or the label queue, and
//      emits no lesson or classifier item (SC-1, SC-3).
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/learning/ClassifierQueue.test.tsx`.

import { act, cleanup, fireEvent, render, renderHook, screen, waitFor } from '../../test/render';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as decisions from '../../api/decisions';
import type { QueueItem } from '../../api/decisions';
import * as lessons from '../../api/lessons';
import * as triage from '../../api/triage';
import type { TriageVerdict } from '../../api/triage';
import { useLaterItems } from '../canwait/useLaterItems';
import { ClassifierQueue } from './ClassifierQueue';

vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return {
    ...real,
    fetchApprovals: vi.fn(async () => []),
    fetchRecommendations: vi.fn(async () => ({ recommendations: [] })),
    fetchProjectRecommendations: vi.fn(async () => ({ recommendations: [] })),
    fetchProposals: vi.fn(async () => ({ proposals: [] })),
  };
});

vi.mock('../../api/lessons', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/lessons')>();
  return { ...real, fetchLessons: vi.fn(async () => []), fetchRetirements: vi.fn(async () => []) };
});

vi.mock('../../api/alerts', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/alerts')>();
  return { ...real, fetchAlerts: vi.fn(async () => []) };
});

vi.mock('../../api/reviews', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/reviews')>();
  return { ...real, fetchUnackedPlanReviews: vi.fn(async () => []) };
});

vi.mock('../../api/decisions', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/decisions')>();
  return { ...real, fetchLabelQueue: vi.fn(), postGroundTruth: vi.fn(async () => undefined) };
});

vi.mock('../../api/triage', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api/triage')>();
  return {
    ...real,
    fetchActiveTriageRun: vi.fn(async () => null),
    fetchTriageRun: vi.fn(async () => null),
    fetchTriageVerdicts: vi.fn(async () => []),
    fetchTriageAudit: vi.fn(async () => ({ answered: 0, agree: 0, byQuestion: [] })),
    acceptTriageVerdict: vi.fn(async () => ({})),
  };
});

vi.mock('../../lib/ws', () => ({ useLiveUpdates: () => undefined }));

const NOW = Date.now();

function question(id: number, over: Partial<QueueItem> = {}): QueueItem {
  return {
    id,
    questionId: 'd2.task_type',
    subject: 's1',
    sessionUuid: 's1',
    sessionTitle: 'Admin verification screens',
    answer: 'feature',
    confidence: 1,
    createdAt: new Date(NOW - 4 * 86400_000).toISOString(),
    options: ['feature', 'bugfix'],
    ...over,
  };
}

function verdict(over: Partial<TriageVerdict>): TriageVerdict {
  return {
    id: 51,
    runId: 7,
    kind: 'classifier',
    class: '',
    ref: '9',
    itemKey: '',
    title: 'Admin verification screens',
    value: 'bugfix',
    reason: '',
    payload: null,
    prior: null,
    state: 'sample',
    createdAt: new Date(NOW - 3600_000).toISOString(),
    decidedAt: null,
    projectId: null,
    ...over,
  };
}

function serve(byState: Partial<Record<string, TriageVerdict[]>>): void {
  vi.mocked(triage.fetchTriageVerdicts).mockImplementation(async (states) =>
    states.flatMap((st) => byState[st] ?? []),
  );
}

function renderQueue(scope: string | null = null): void {
  render(
    <MemoryRouter>
      <ClassifierQueue scope={scope} />
    </MemoryRouter>,
  );
}

async function settle(): Promise<void> {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(decisions.fetchLabelQueue).mockResolvedValue([question(9)]);
  vi.mocked(decisions.postGroundTruth).mockResolvedValue(undefined);
  vi.mocked(triage.fetchTriageVerdicts).mockResolvedValue([]);
  vi.mocked(triage.fetchTriageAudit).mockResolvedValue({ answered: 0, agree: 0, byQuestion: [] });
});

afterEach(cleanup);

describe('ClassifierQueue', () => {
  it('renders a fetched group; an option click posts that option as ground truth (SC-1)', async () => {
    renderQueue();
    expect(await screen.findByText(/Admin verification screens/)).toBeTruthy();
    expect(document.getElementById('classifier-queue')).not.toBeNull();
    expect(decisions.fetchLabelQueue).toHaveBeenCalledWith('all', null);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'bugfix' }));
    });
    expect(decisions.postGroundTruth).toHaveBeenCalledWith(9, 'bugfix');
    expect(decisions.postGroundTruth).toHaveBeenCalledTimes(1);
  });

  it('"✓ right" posts every answer of the group (SC-1)', async () => {
    vi.mocked(decisions.fetchLabelQueue).mockResolvedValue([
      question(9),
      question(10, { questionId: 'd2.outcome', answer: 'shipped', options: ['shipped', 'failed'] }),
    ]);
    renderQueue();
    const right = await screen.findByRole('button', { name: /^✓ right, all 2/ });
    await act(async () => {
      fireEvent.click(right);
    });
    expect(decisions.postGroundTruth).toHaveBeenCalledWith(9, 'feature');
    expect(decisions.postGroundTruth).toHaveBeenCalledWith(10, 'shipped');
    expect(decisions.postGroundTruth).toHaveBeenCalledTimes(2);
  });

  it('a sample verdict marks the agent option and shows the agreement line (SC-2)', async () => {
    serve({ sample: [verdict({})] });
    vi.mocked(triage.fetchTriageAudit).mockResolvedValue({ answered: 10, agree: 9, byQuestion: [] });
    renderQueue();
    expect(await screen.findByRole('button', { name: /bugfix.*agent says/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'feature' })).toBeTruthy();
    expect(await screen.findByText('agent matched you on 9 of 10')).toBeTruthy();
  });

  it('answering a sampled question reloads the triage audit (SC-2)', async () => {
    serve({ sample: [verdict({})] });
    vi.mocked(triage.fetchTriageAudit).mockResolvedValue({ answered: 10, agree: 9, byQuestion: [] });
    renderQueue();
    expect(await screen.findByText('agent matched you on 9 of 10')).toBeTruthy();
    const before = vi.mocked(triage.fetchTriageAudit).mock.calls.length;
    vi.mocked(triage.fetchTriageAudit).mockResolvedValue({ answered: 11, agree: 10, byQuestion: [] });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'feature' }));
    });
    await settle();
    expect(decisions.postGroundTruth).toHaveBeenCalledWith(9, 'feature');
    expect(vi.mocked(triage.fetchTriageAudit).mock.calls.length).toBeGreaterThan(before);
    await waitFor(() => expect(screen.queryByText('agent matched you on 9 of 10')).toBeNull());
    expect(triage.acceptTriageVerdict).not.toHaveBeenCalled();
  });

  it('skip hides the group and posts nothing: a wrong answer is worse than none', async () => {
    renderQueue();
    const skip = await screen.findByRole('button', { name: /^skip/ });
    await act(async () => {
      fireEvent.click(skip);
    });
    expect(screen.queryByText(/Admin verification screens/)).toBeNull();
    expect(screen.getByText('Nothing to check.')).toBeTruthy();
    expect(decisions.postGroundTruth).not.toHaveBeenCalled();
  });

  it('says "Nothing to check." for an empty queue', async () => {
    vi.mocked(decisions.fetchLabelQueue).mockResolvedValue([]);
    renderQueue();
    expect(await screen.findByText('Nothing to check.')).toBeTruthy();
  });

  it('narrows the queue to the project scope', async () => {
    renderQueue('shop');
    await waitFor(() => expect(decisions.fetchLabelQueue).toHaveBeenCalledWith('all', 'shop'));
  });

  it('links each group to its session', async () => {
    renderQueue();
    const link = await screen.findByRole('link', { name: /open session/ });
    expect(link.getAttribute('href')).toBe('/sessions/s1');
  });
});

describe('useLaterItems without the label queue and lesson candidates', () => {
  it('makes no fetchLessons / fetchLabelQueue call and emits no lesson or classifier item (SC-1, SC-3)', async () => {
    vi.mocked(lessons.fetchLessons).mockResolvedValue([{ id: 5 } as lessons.Lesson]);
    const { result } = renderHook(() => useLaterItems(null));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(lessons.fetchLessons).not.toHaveBeenCalled();
    expect(decisions.fetchLabelQueue).not.toHaveBeenCalled();
    const kinds = result.current.items.map((i) => i.kind as string);
    expect(kinds).not.toContain('lesson');
    expect(kinds).not.toContain('classifier');
  });
});
