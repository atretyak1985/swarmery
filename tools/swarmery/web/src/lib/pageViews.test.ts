import { createMemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SESSION_STORAGE_KEY, resetDashboardSessionForTests } from './dashboardSession';
import { patternOf, watchPageViews } from './pageViews';

const routes = [
  {
    children: [
      { path: '/', children: [{ index: true }, { path: 'sessions/:id' }, { path: 'retro' }] },
      { path: '/p/:slug', children: [{ index: true }, { path: 'health' }] },
    ],
  },
];

const fetchMock = vi.fn(async (..._args: unknown[]) => new Response(null, { status: 204 }));
const reported = (): unknown[] =>
  fetchMock.mock.calls.map(([, init]) => JSON.parse(String((init as RequestInit).body)));

describe('page views', () => {
  beforeEach(() => {
    resetDashboardSessionForTests();
    localStorage.setItem(SESSION_STORAGE_KEY, 'token');
    fetchMock.mockClear();
    vi.stubGlobal('fetch', fetchMock);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    localStorage.clear();
    resetDashboardSessionForTests();
  });

  it('SC-7 reports the pattern once per opening, never the address', async () => {
    const router = createMemoryRouter(routes, { initialEntries: ['/p/secret-project/health?tab=cost'] });
    const stop = watchPageViews(router);
    await router.navigate('/p/secret-project/health?tab=agents');
    await router.navigate('/sessions/42?q=private');
    await router.navigate('/');
    stop();
    await router.navigate('/p/secret-project');
    expect(reported()).toEqual([{ page: '/p/:slug/health' }, { page: '/sessions/:id' }, { page: '/' }]);
  });

  it('leaves out addresses that are not in the list', async () => {
    const router = createMemoryRouter(routes, { initialEntries: ['/retro'] });
    watchPageViews(router);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('sends nothing without a dashboard session', () => {
    localStorage.clear();
    resetDashboardSessionForTests();
    watchPageViews(createMemoryRouter(routes, { initialEntries: ['/'] }));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('swallows a report that fails', async () => {
    const unhandled = vi.fn();
    process.on('unhandledRejection', unhandled);
    fetchMock.mockRejectedValueOnce(new Error('offline'));
    watchPageViews(createMemoryRouter(routes, { initialEntries: ['/'] }));
    await new Promise((done) => setTimeout(done, 0));
    process.off('unhandledRejection', unhandled);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(unhandled).not.toHaveBeenCalled();
  });

  it('reads the root as /', () => {
    expect(patternOf([{ route: {} }, { route: { path: '/' } }, { route: {} }])).toBe('/');
  });
});
