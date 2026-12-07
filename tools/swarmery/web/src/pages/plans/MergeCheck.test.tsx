// @vitest-environment jsdom
//
// The pr-open next step: a merge merged on the host must not keep showing
// "Merge pull request" until the daemon's next poll. "Check now" reads the
// change request at once, and so does coming back to the dashboard tab.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, cleanup, fireEvent, render, screen } from '../../test/render';
import { LandError } from '../../api';
import { AUTO_CHECK_GAP_MS, MergeCheck } from './MergeCheck';
import { waitText } from './phaseStateCopy';

const mocks = vi.hoisted(() => ({ refreshPhaseLanding: vi.fn() }));

vi.mock('../../api', async (importOriginal) => {
  const real = await importOriginal<typeof import('../../api')>();
  return { ...real, refreshPhaseLanding: mocks.refreshPhaseLanding };
});


afterEach(() => {
  cleanup();
  vi.useRealTimers();
});
beforeEach(() => {
  mocks.refreshPhaseLanding.mockReset().mockResolvedValue({ state: 'merged' });
});

const flush = async (): Promise<void> => {
  await act(async () => {
    await Promise.resolve();
  });
};

describe('MergeCheck', () => {
  it('names a never-read status as unread, not as running checks', () => {
    expect(waitText('status-unread')).toBe('status not read yet');
    expect(waitText('status-unread')).not.toBe(waitText('ci-pending'));
  });

  it('"Check now" reads the change request and refetches the state', async () => {
    const onChanged = vi.fn();
    render(<MergeCheck taskId={3} phaseId={7} onChanged={onChanged} />);
    fireEvent.click(screen.getByRole('button', { name: 'Check now' }));
    await flush();
    expect(mocks.refreshPhaseLanding).toHaveBeenCalledWith(3, 7);
    expect(onChanged).toHaveBeenCalledTimes(1);
  });

  it('shows why a manual read failed', async () => {
    mocks.refreshPhaseLanding.mockRejectedValue(new LandError(422, { error: 'gh is not authenticated', hint: 'run gh auth login' }, 'refresh failed'));
    render(<MergeCheck taskId={3} phaseId={7} onChanged={() => {}} />);
    fireEvent.click(screen.getByRole('button', { name: 'Check now' }));
    await flush();
    expect(screen.getByRole('alert').textContent).toContain('gh is not authenticated');
  });

  it('reads once when the operator comes back to the tab, at most every AUTO_CHECK_GAP_MS', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    const onChanged = vi.fn();
    render(<MergeCheck taskId={3} phaseId={7} onChanged={onChanged} />);

    // A return fires both events: one read.
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
      window.dispatchEvent(new Event('focus'));
    });
    await flush();
    expect(mocks.refreshPhaseLanding).toHaveBeenCalledTimes(1);
    expect(onChanged).toHaveBeenCalledTimes(1);

    act(() => {
      window.dispatchEvent(new Event('focus'));
    });
    await flush();
    expect(mocks.refreshPhaseLanding).toHaveBeenCalledTimes(1);

    vi.setSystemTime(Date.now() + AUTO_CHECK_GAP_MS + 1);
    act(() => {
      window.dispatchEvent(new Event('focus'));
    });
    await flush();
    expect(mocks.refreshPhaseLanding).toHaveBeenCalledTimes(2);
  });

  it('keeps an automatic read failure quiet', async () => {
    mocks.refreshPhaseLanding.mockRejectedValue(new Error('offline'));
    render(<MergeCheck taskId={3} phaseId={7} onChanged={() => {}} />);
    act(() => {
      window.dispatchEvent(new Event('focus'));
    });
    await flush();
    expect(screen.queryByRole('alert')).toBeNull();
  });
});
