// Page views: tells the daemon which page was opened, as its route PATTERN
// ("/p/:slug/health"), so the counts in the local database (GET /api/page-views)
// say which pages are used. Nothing else is sent: no slug, id, query or title.
// A report that fails is dropped without a trace in the interface.

import { MOCK } from '../api';
import { apiFetch, getSession } from './dashboardSession';

/** The pages that are counted. Addresses that only redirect are left out. The
 * daemon keeps the same list (pageViewPatterns in internal/api/page_views.go)
 * and refuses anything else; a Go test compares the two. */
export const PAGE_PATTERNS: ReadonlySet<string> = new Set([
  '/',
  '/agents',
  '/agents/:id',
  '/approvals/manage',
  '/architecture',
  '/docs',
  '/docs/:slug',
  '/graphify',
  '/health',
  '/learning',
  '/needs-you',
  '/p/:slug',
  '/p/:slug/agents',
  '/p/:slug/agents/:id',
  '/p/:slug/approvals/manage',
  '/p/:slug/code',
  '/p/:slug/health',
  '/p/:slug/knowledge',
  '/p/:slug/learning',
  '/p/:slug/needs-you',
  '/p/:slug/plans',
  '/p/:slug/plans/:plan',
  '/p/:slug/plans/:plan/details/:planTab',
  '/p/:slug/plans/:plan/details/revisions/:revId',
  '/p/:slug/plans/:plan/files/*',
  '/p/:slug/plans/:plan/phase/:seq',
  '/p/:slug/plans/:plan/phase/:seq/:phaseTab',
  '/p/:slug/sessions',
  '/p/:slug/sessions/:id',
  '/p/:slug/settings',
  '/p/:slug/system',
  '/p/:slug/system-hub',
  '/p/:slug/system-hub/:category',
  '/p/:slug/system-hub/:category/:id',
  '/p/:slug/system/*',
  '/serena',
  '/sessions',
  '/sessions/:id',
  '/settings',
  '/system',
  '/system-hub',
  '/system-hub/:category',
  '/system-hub/:category/:id',
  '/system/*',
]);

interface RouteMatch {
  route: { path?: string | undefined };
}

interface RouterState {
  location: { pathname: string };
  navigation: { state: string };
  matches: readonly RouteMatch[];
}

/** The part of react-router's router this module uses. */
export interface PageViewRouter {
  state: RouterState;
  subscribe(listener: (state: RouterState) => void): () => void;
}

/** The pattern of the matched route: its branch's paths joined. */
export function patternOf(matches: readonly RouteMatch[]): string {
  const parts = matches.flatMap(({ route }) => (route.path ?? '').split('/').filter(Boolean));
  return `/${parts.join('/')}`;
}

async function report(page: string): Promise<void> {
  try {
    await apiFetch('/api/page-views', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ page }),
    });
  } catch {
    // Not worth telling anyone: the count is one short.
  }
}

/** Reports the page the router shows now and each one it moves to. Moving within
 * one address (a tab or a filter in the query) is not a new opening. Returns the
 * unsubscribe function. */
export function watchPageViews(router: PageViewRouter): () => void {
  let last: string | null = null;
  const note = (state: RouterState): void => {
    const { pathname } = state.location;
    if (state.navigation.state !== 'idle' || pathname === last) return;
    last = pathname;
    const page = patternOf(state.matches);
    // Without a session the write would be refused and raise the locked banner.
    if (MOCK || !PAGE_PATTERNS.has(page) || getSession() === null) return;
    void report(page);
  };
  note(router.state);
  return router.subscribe(note);
}
