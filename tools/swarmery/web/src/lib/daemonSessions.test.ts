// @vitest-environment jsdom
import { renderHook } from '../test/render';
import { describe, expect, it, vi } from 'vitest';
import type { Session } from '../api/types';
import { useOperatorSessions } from './daemonSessions';

vi.mock('./scope', () => {
  const scope = { projects: [{ slug: 'system', isSystem: true }, { slug: 'orders-api', isSystem: false }] };
  return { useScope: () => scope };
});

const ALL = [{ id: 1, projectSlug: 'system' }, { id: 2, projectSlug: 'orders-api' }] as Session[];
const ids = (scoped: boolean): number[] => renderHook(() => useOperatorSessions(ALL, scoped)).result.current.map((s) => s.id);

describe('useOperatorSessions', () => {
  it('leaves the daemon’s own sessions out of the page about everything', () => {
    expect(ids(false)).toEqual([2]);
  });
  it('keeps every session of a page scoped to one project', () => {
    expect(ids(true)).toEqual([1, 2]);
  });
});
