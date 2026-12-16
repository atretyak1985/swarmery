// @vitest-environment jsdom
//
// useLaterItems: what can wait, for Needs you's lower section and Today's Learn
// stage. The claims:
//
//   1. It never fetches approvals and never emits an approval item: those block
//      a session and Needs you's own queue lists them (SC-7).
//   2. Its five sources aggregate into one sorted list, and a failed source is
//      reported by its kind instead of blanking the rest.
//
// Runs with the rest of the web suite: `npm test`. On its own:
// `npx vitest run src/pages/canwait/useLaterItems.test.ts`.

import { renderHook, waitFor } from '../../test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../../api';
import * as lessons from '../../api/lessons';
import { useLaterItems } from './useLaterItems';

vi.mock('../../api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api')>()),
  fetchApprovals: vi.fn(async () => [{ id: 1 }]),
  fetchRecommendations: vi.fn(),
  fetchProjectRecommendations: vi.fn(),
  fetchProposals: vi.fn(),
}));

vi.mock('../../api/lessons', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/lessons')>()),
  fetchRetirements: vi.fn(),
}));

vi.mock('../../api/alerts', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/alerts')>()),
  fetchAlerts: vi.fn(async () => []),
}));

vi.mock('../../api/reviews', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/reviews')>()),
  fetchUnackedPlanReviews: vi.fn(async () => []),
}));

vi.mock('../../lib/ws', () => ({ useLiveUpdates: () => undefined }));

const REC = {
  id: 6,
  rule: 'R2',
  target: 'implementation-agent',
  title: 'implementation-agent fails 3× the fleet',
  detail: '',
  created_at: '2026-10-01T10:00:00Z',
};

const RETIRE = {
  id: 8,
  title: 'Index every FK child column',
  guidance: '',
  reason: 'ineffective',
  detail: '',
  proposedAt: '2026-09-30T10:00:00Z',
  autoRetireAt: null,
};

beforeEach(() => {
  vi.mocked(api.fetchRecommendations).mockResolvedValue({ recommendations: [REC] } as never);
  vi.mocked(api.fetchProjectRecommendations).mockResolvedValue({ recommendations: [REC] } as never);
  vi.mocked(api.fetchProposals).mockResolvedValue({ proposals: [] } as never);
  vi.mocked(lessons.fetchRetirements).mockResolvedValue([RETIRE] as never);
});

afterEach(() => vi.clearAllMocks());

describe('useLaterItems', () => {
  it('never fetches approvals and emits no approval item [SC-7]', async () => {
    const { result } = renderHook(() => useLaterItems(null));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(api.fetchApprovals).not.toHaveBeenCalled();
    expect(result.current.items.map((i) => i.key)).toEqual(['retire:8', 'advisor:6']);
    expect(result.current.errors).toEqual([]);
  });

  it('narrows advisor findings to the project scope', async () => {
    const { result } = renderHook(() => useLaterItems('shop'));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(api.fetchProjectRecommendations).toHaveBeenCalledWith('shop', 'proposed');
    expect(api.fetchRecommendations).not.toHaveBeenCalled();
  });

  it('reports a failed source by its kind and keeps the rest', async () => {
    vi.mocked(api.fetchProposals).mockRejectedValue(new Error('boom'));
    const { result } = renderHook(() => useLaterItems(null));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.errors).toEqual(['proposal']);
    expect(result.current.items).toHaveLength(2);
  });
});
