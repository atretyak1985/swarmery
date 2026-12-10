// @vitest-environment jsdom
//
// useAcceptVerify (verify-inconclusive-lifecycle phase 2): accept an
// inconclusive verdict without a re-grade. The hook posts the operator's reason
// to POST …/verify/accept, reloads the page on 200 and surfaces the server's own
// refusal message on a 409. Driven through the real api client with only the
// transport stubbed, so the URL and the body are asserted too.

import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useAcceptVerify } from './useAcceptVerify';

vi.mock('../../lib/dashboardSession', () => ({ apiFetch: vi.fn() }));
import { apiFetch } from '../../lib/dashboardSession';

const fetchMock = vi.mocked(apiFetch);

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

beforeEach(() => {
  fetchMock.mockReset();
});

describe('useAcceptVerify', () => {
  it('posts the reason to …/verify/accept and reloads on 200', async () => {
    fetchMock.mockResolvedValueOnce(
      json(200, { phaseId: 11, verifyAcceptedAt: '2026-12-10T14:03:00Z', verifyAcceptReason: 'checked by hand' }),
    );
    const onAccepted = vi.fn();
    const onRefused = vi.fn();
    const onStart = vi.fn();
    const { result } = renderHook(() => useAcceptVerify({ onStart, onAccepted, onRefused }));

    act(() => result.current.start(7, 11, '  checked by hand  '));
    expect(result.current.busy.has(11)).toBe(true);
    expect(onStart).toHaveBeenCalledWith(7);

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe('/api/epics/7/phases/11/verify/accept');
    expect(init?.method).toBe('POST');
    expect(JSON.parse(String(init?.body))).toEqual({ reason: 'checked by hand' });
    expect(onAccepted).toHaveBeenCalledTimes(1);
    expect(onRefused).not.toHaveBeenCalled();
    expect(result.current.busy.has(11)).toBe(false);
  });

  it('surfaces the server refusal message on 409 and does not reload', async () => {
    fetchMock.mockResolvedValueOnce(json(409, { error: 'the verdict is not inconclusive' }));
    const onAccepted = vi.fn();
    const onRefused = vi.fn();
    const { result } = renderHook(() => useAcceptVerify({ onAccepted, onRefused }));

    act(() => result.current.start(7, 11, 'checked by hand'));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(onAccepted).not.toHaveBeenCalled();
    expect(onRefused).toHaveBeenCalledTimes(1);
    const [taskId, err] = onRefused.mock.calls[0] ?? [];
    expect(taskId).toBe(7);
    expect(err).toBeInstanceOf(Error);
    expect((err as Error).message).toBe('the verdict is not inconclusive');
    expect(result.current.busy.has(11)).toBe(false);
  });
});
