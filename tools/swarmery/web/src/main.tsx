import type { MessageDescriptor } from '@lingui/core';
import { msg } from '@lingui/core/macro';
import { I18nProvider } from '@lingui/react';
import { Trans, useLingui } from '@lingui/react/macro';
import { lazy, StrictMode, Suspense, useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  createBrowserRouter,
  isRouteErrorResponse,
  Link,
  Navigate,
  Outlet,
  RouterProvider,
  useLocation,
  useParams,
  useRouteError,
} from 'react-router-dom';
import { App } from './App';
import { TooltipLayer } from './components/Tooltip';
import { WindowButtons } from './components/WindowButtons';
import { activate, i18n } from './i18n';
import { readLocale } from './i18n/locale';
import { PageSearchProvider } from './lib/pageSearch';
import { ProjectColorProvider } from './lib/projectColors';
import { ScopeProvider, useScope } from './lib/scope';
import { ThemeProvider } from './lib/theme';
import { UsageDataProvider } from './lib/usageData';
import { Loading } from './components/ui';
import { FleetPlaceRedirect } from './workspace/FleetPlaceRedirect';
import { ProjectDetailRedirect } from './workspace/ProjectDetailRedirect';
import { PLANS_ROUTE_PATHS } from './pages/plans/plansUrl';
import { Today } from './pages/today/Today';
import { InboxRedirect } from './pages/canwait/InboxRedirect';
import {
  consumeUnlockFragment,
  verifyStoredSession,
  watchSessionStorage,
  watchUnlockFragment,
} from './lib/dashboardSession';
import { watchPageViews } from './lib/pageViews';
import { desktopOverlayTitlebar, desktopSetLocale } from './lib/desktopBridge';
import { reloadForStaleBuild } from './lib/staleBuild';
import './index.css';

// An unlock ticket in the fragment (`swarmery open`, the notch menu) is read
// and stripped HERE, before the router below snapshots the location, and the
// first render waits for the exchange so the first write and the first socket
// already carry the session. Once it settles, a stored session is checked once
// (GET /api/session) so a dead one is dropped and the banner says so; the
// render does not wait on that check. An unlock URL opened later in this same
// tab is a hash navigation without a reload; watchUnlockFragment catches it.
const unlocked = consumeUnlockFragment();
void unlocked.then(() => verifyStoredSession());
watchUnlockFragment();
// A session another tab stored (the banner's Unlock button opens one) unlocks
// this tab too.
watchSessionStorage();
// Inside the desktop app, its tray menu and own screens speak the dashboard's
// language from the first render on (plan 097-desktop-app, FR-19).
desktopSetLocale(readLocale());
// On macOS the shell's background then runs up to the window's top edge.
void desktopOverlayTitlebar();

// Fleet pages are lazy: only the shell (App) and Today are in the entry chunk,
// so first load stays inside the budget. Each route element is wrapped in a
// Suspense boundary INSIDE the route (see pg), so the sidebar never unmounts.
const Approvals = lazy(() => import('./pages/Approvals').then((m) => ({ default: m.Approvals })));
const NeedsYou = lazy(() => import('./pages/NeedsYou').then((m) => ({ default: m.NeedsYou })));
const Overview = lazy(() => import('./pages/Overview').then((m) => ({ default: m.Overview })));
const Sessions = lazy(() => import('./pages/Sessions').then((m) => ({ default: m.Sessions })));
const SessionDetailPage = lazy(() =>
  import('./pages/SessionDetail').then((m) => ({ default: m.SessionDetailPage })),
);
const Settings = lazy(() => import('./pages/Settings').then((m) => ({ default: m.Settings })));
const Docs = lazy(() => import('./pages/Docs').then((m) => ({ default: m.Docs })));
const Architecture = lazy(() =>
  import('./pages/Architecture').then((m) => ({ default: m.Architecture })),
);
const Serena = lazy(() => import('./pages/Serena').then((m) => ({ default: m.Serena })));
const Graphify = lazy(() => import('./pages/Graphify').then((m) => ({ default: m.Graphify })));

// Health (Canvas v3 phase 5) absorbs /analytics and /retro as tabs. Lazy, and
// it lazy-loads those two pages itself (Analytics pulls in Recharts), so their
// weight stays out of the initial bundle.
const Health = lazy(() => import('./pages/health/Health').then((m) => ({ default: m.Health })));

// Learning (Canvas v3 phase 6) absorbs /lessons and /decisions as tabs. Lazy
// like Health; one component serves /learning and /p/:slug/learning.
const Learning = lazy(() =>
  import('./pages/learning/Learning').then((m) => ({ default: m.Learning })),
);

// Agent Hub (fusion phase 17) — lazy like Health so the fleet initial
// bundle stays unchanged. Serves both /agents (fleet) and /p/:slug/agents.
const AgentHub = lazy(() => import('./pages/AgentHub').then((m) => ({ default: m.AgentHub })));

// System Hub (fusion phase 18) — the catalog grouped by ROLE on the same
// HubShell. Lazy like the Agent Hub; serves /system-hub and /p/:slug/system-hub.
const SystemHub = lazy(() => import('./pages/SystemHub').then((m) => ({ default: m.SystemHub })));

// System shell — the single "System" destination hosting Agents/Toolkit/Hooks/
// Insights as tabs (embeds AgentHub + SystemHub). Lazy like the hubs it wraps;
// serves /system(/:tab) and /p/:slug/system(/:tab).
const SystemShell = lazy(() =>
  import('./pages/SystemShell').then((m) => ({ default: m.SystemShell })),
);

// Project-workspace mode (/p/:slug/…) is a whole subtree — lazy-load it so the
// fleet-mode initial bundle is unchanged (board/drawer weight loads on demand).
const WorkspaceShell = lazy(() =>
  import('./workspace/WorkspaceShell').then((m) => ({ default: m.WorkspaceShell })),
);
const ProjectOverview = lazy(() =>
  import('./pages/ProjectOverview').then((m) => ({ default: m.ProjectOverview })),
);
const ProjectSettings = lazy(() =>
  import('./pages/ProjectSettings').then((m) => ({ default: m.ProjectSettings })),
);
// Plans place: New plan · Plans · Board · Playbooks (each tab body lazy inside).
const PlansPlace = lazy(() =>
  import('./pages/plans/PlansPlace').then((m) => ({ default: m.PlansPlace })),
);
// Knowledge place (Canvas v3 phase 8): Memory · Architecture · Serena ·
// Graphify · Docs, each tab body lazy inside.
const Knowledge = lazy(() =>
  import('./pages/knowledge/Knowledge').then((m) => ({ default: m.Knowledge })),
);
// Code place: the project's folder tree (checkout + agent worktrees).
const CodePlace = lazy(() => import('./pages/code/CodePlace').then((m) => ({ default: m.CodePlace })));

/** Pathless root layout: shared providers (project scope + palette colors) for
 * BOTH the fleet App and the project-workspace shell, so they read one store.
 *
 * UsageDataProvider belongs HERE, not in App.tsx: the fleet shell and the
 * project-workspace shell are SIBLING routes under this layout, so a provider
 * mounted inside App.tsx would leave the workspace header's chip without a
 * poller (and re-poll from scratch on every mode switch). One mount here is what
 * makes "exactly one /api/usage poller app-wide" true. */
function RootProviders(): JSX.Element {
  return (
    <ScopeProvider>
      <PageSearchProvider>
        <UsageDataProvider>
          <Outlet />
        </UsageDataProvider>
        {/* One themed tooltip layer for the whole app — every `data-tip=` in
            any route draws through this node (see components/Tooltip.tsx). */}
        <TooltipLayer />
        {/* Desktop app on macOS: the strip under the window buttons that moves
            the window (index.css shows it only there). */}
        <div className="titlebar-strip" data-tauri-drag-region="" aria-hidden="true" />
        <WindowButtons />
      </PageSearchProvider>
    </ScopeProvider>
  );
}

/** A lazy route's Suspense fallback. The router table is built at module load,
 * before the locale's catalogs arrive, so it carries a message descriptor and
 * this component translates it at render time. */
function RouteLoading({ what }: { what: MessageDescriptor }): JSX.Element {
  const { i18n } = useLingui();
  return <Loading label={i18n._(what)} />;
}

/** Suspense boundary for a lazy fleet route element. */
function pg(node: JSX.Element): JSX.Element {
  return <Suspense fallback={<RouteLoading what={msg`loading…`} />}>{node}</Suspense>;
}

/** Suspense boundary for a lazy workspace route element. */
function ws(node: JSX.Element): JSX.Element {
  return <Suspense fallback={<RouteLoading what={msg`workspace…`} />}>{node}</Suspense>;
}

/** /p/:slug/approvals → the project's Needs you, on a permission. Waits for the
 * global scope to settle on this project first: on a cold visit
 * ProjectWorkspaceProvider calls setScope(slug) in the same commit, and its
 * setSearchParams (built from the pre-redirect query) would otherwise overwrite
 * ?tab=approvals with ?scope=. */
function ProjectApprovalsRedirect(): JSX.Element | null {
  const { slug = '' } = useParams<{ slug: string }>();
  const { scope } = useScope();
  if (scope !== slug) return null;
  return <Navigate to={`/p/${slug}/needs-you?tab=approvals`} replace />;
}

/** /p/:slug/{analytics,retro} → a Health tab. Same scope wait as
 * ProjectApprovalsRedirect, or the provider's ?scope= write drops ?tab=. */
function ProjectHealthRedirect({ tab }: { tab: 'cost' | 'agents' }): JSX.Element | null {
  const { slug = '' } = useParams<{ slug: string }>();
  const { scope } = useScope();
  if (scope !== slug) return null;
  return <Navigate to={`/p/${slug}/health?tab=${tab}`} replace />;
}

/** /p/:slug/<retired page> → a tab of a project place, keeping the rest of the
 * query (PlanningMode consumes ?idea=). Same scope wait as ProjectHealthRedirect.
 * Serves Plans (planning/board/playbooks) and Knowledge (memory/architecture/
 * serena/graphify). */
function ProjectTabRedirect({ place, tab }: { place: 'plans' | 'knowledge'; tab: string }): JSX.Element | null {
  const { slug = '' } = useParams<{ slug: string }>();
  const { search } = useLocation();
  // Snapshot the query of the first render: the workspace provider's
  // setScope rewrites the URL to ?scope=<slug> before scope settles, which
  // would drop ?idea= (PlanningMode's hand-off) from a later `search`.
  const [initialSearch] = useState(search);
  const { scope } = useScope();
  if (scope !== slug) return null;
  const q = new URLSearchParams(initialSearch);
  q.delete('scope');
  q.set('tab', tab);
  return <Navigate to={`/p/${slug}/${place}?${q.toString()}`} replace />;
}

/** Route-level error boundary. Without one, react-router replaces the whole SPA
 * with its default error screen — recoverable only by pressing Back — for any
 * unmatched path. That is reachable from ordinary content: lib/markdown.tsx
 * renders model-written text (chat, handoff briefs, plan docs, memory), and a
 * model can emit a link to a path this app does not route. Keep the shell.
 *
 * A lazy page whose chunk is gone (the daemon was upgraded under an open
 * window) lands here too, and only a full reload cures it. */
function RouteError(): JSX.Element {
  const error = useRouteError();
  useEffect(() => {
    reloadForStaleBuild(error);
  }, [error]);
  const status = isRouteErrorResponse(error) ? error.status : null;
  return (
    <div className="px-6 py-16 text-center">
      <div className="font-mono text-[11px] tracking-[0.14em] text-ink-faint uppercase">
        {status === 404 ? <Trans>not found</Trans> : <Trans>something broke</Trans>}
      </div>
      <p className="mt-2 text-[13px] text-ink-dim">
        {status === 404 ? (
          <Trans>That link does not point anywhere in this dashboard.</Trans>
        ) : (
          <Trans>This view failed to render.</Trans>
        )}
      </p>
      <Link to="/" className="mt-4 inline-block font-mono text-[11px] text-brand hover:underline">
        <Trans>← back to the overview</Trans>
      </Link>
    </div>
  );
}

const router = createBrowserRouter([
  {
    element: <RootProviders />,
    errorElement: <RouteError />,
    children: [
      {
        path: '/',
        element: <App />,
        children: [
          // Today (Canvas v3 phase 4): the loop map over the old command deck.
          { index: true, element: <Today detail={pg(<Overview />)} /> },
          // The Inbox is retired: its old addresses land in Needs you or on
          // Learning (pages/canwait/InboxRedirect). Approvals moved to Needs you
          // (handoff §3), which offers always-allow; the old page keeps rules +
          // history at approvals/manage.
          { path: 'inbox/*', element: <InboxRedirect /> },
          { path: 'approvals', element: <Navigate to="/needs-you?tab=approvals" replace /> },
          { path: 'approvals/manage', element: pg(<Approvals />) },
          // Needs you: every session blocker, oldest first (GET /api/needs-you).
          { path: 'needs-you', element: pg(<NeedsYou />) },
          { path: 'sessions', element: pg(<Sessions />) },
          { path: 'sessions/:id', element: pg(<SessionDetailPage />) },
          // Settings (Canvas v3 phase 8) absorbs the project list as a tab; the
          // "no last project → /projects" fallback lands there through this.
          { path: 'projects', element: <Navigate to="/settings?tab=projects" replace /> },
          // Legacy detail route → redirect into project-workspace mode.
          { path: 'projects/:id', element: <ProjectDetailRedirect /> },
          // Health (Canvas v3 phase 5): the retired pages land on their tab.
          {
            path: 'health',
            element: (
              <Suspense fallback={<RouteLoading what={msg`health…`} />}>
                <Health />
              </Suspense>
            ),
          },
          { path: 'analytics', element: <Navigate to="/health?tab=cost" replace /> },
          { path: 'retro', element: <Navigate to="/health?tab=agents" replace /> },
          // Learning (Canvas v3 phase 6): the retired pages land on their tab.
          {
            path: 'learning',
            element: (
              <Suspense fallback={<RouteLoading what={msg`learning…`} />}>
                <Learning />
              </Suspense>
            ),
          },
          { path: 'lessons', element: <Navigate to="/learning?tab=lessons" replace /> },
          { path: 'decisions', element: <Navigate to="/learning" replace /> },
          // Agent Hub — roster (/agents) + selected agent (/agents/:id). One
          // component serves both; the :id is the selected registry agent.
          {
            path: 'agents',
            element: (
              <Suspense fallback={<RouteLoading what={msg`agents…`} />}>
                <AgentHub />
              </Suspense>
            ),
          },
          {
            path: 'agents/:id',
            element: (
              <Suspense fallback={<RouteLoading what={msg`agents…`} />}>
                <AgentHub />
              </Suspense>
            ),
          },
          // System Hub — catalog roster (/system-hub), a category
          // (/system-hub/:category) and a selected item
          // (/system-hub/:category/:id). One component serves all three.
          {
            path: 'system-hub',
            element: (
              <Suspense fallback={<RouteLoading what={msg`system…`} />}>
                <SystemHub />
              </Suspense>
            ),
          },
          {
            path: 'system-hub/:category',
            element: (
              <Suspense fallback={<RouteLoading what={msg`system…`} />}>
                <SystemHub />
              </Suspense>
            ),
          },
          {
            path: 'system-hub/:category/:id',
            element: (
              <Suspense fallback={<RouteLoading what={msg`system…`} />}>
                <SystemHub />
              </Suspense>
            ),
          },
          // System — single destination, tabs Agents/Skills/Plugins/Hooks/
          // Routines/Insights. Splat so the shell can own /system/:tab (+
          // /system/agents/:id); it redirects the retired /system/toolkit.
          {
            path: 'system/*',
            element: (
              <Suspense fallback={<RouteLoading what={msg`system…`} />}>
                <SystemShell />
              </Suspense>
            ),
          },
          {
            path: 'system',
            element: (
              <Suspense fallback={<RouteLoading what={msg`system…`} />}>
                <SystemShell />
              </Suspense>
            ),
          },
          { path: 'routines', element: <Navigate to="/system/routines" replace /> },
          // Project places have no fleet page: these addresses land on the last
          // project, or the project list (never the not-found screen).
          { path: 'plans/*', element: <FleetPlaceRedirect /> },
          { path: 'knowledge', element: <FleetPlaceRedirect /> },
          { path: 'code', element: <FleetPlaceRedirect /> },
          // The fill handle below marks embedded pages: the shell stops
          // scrolling and the page fills the leftover height, scrolling inside
          // its own pane instead of under a second scrollbar (lib/fillRoute.ts).
          // Document-shaped routes (Planning included) stay unmarked.
          { path: 'serena', element: pg(<Serena />), handle: { fill: true } },
          { path: 'graphify', element: pg(<Graphify />), handle: { fill: true } },
          { path: 'architecture', element: pg(<Architecture />), handle: { fill: true } },
          // Global settings (session mode): appearance + notifications +
          // auto-approve note + daemon/health. Project settings stays scoped at
          // /p/:slug/settings — do NOT add this to the project subtree.
          { path: 'settings', element: pg(<Settings />) },
          { path: 'docs', element: pg(<Docs />), handle: { fill: true } },
          { path: 'docs/:slug', element: pg(<Docs />), handle: { fill: true } },
        ],
      },
      {
        // Project-workspace mode: its own shell (header + rescoped sidebar +
        // status bar), lazy-loaded. Nothing moves OUT of fleet mode — these
        // routes WRAP the same APIs scoped to :slug.
        path: '/p/:slug',
        element: ws(<WorkspaceShell />),
        children: [
          { index: true, element: ws(<Today detail={ws(<ProjectOverview />)} />) },
          // Plans deep links: /plans plus /plans/:plan[/phase/:seq[/:phaseTab] |
          // /details/:planTab | /details/revisions/:revId] — the URL is the
          // Plans selection (pages/plans/plansUrl.ts). Same element on every
          // path: react-router keys nothing here, so moving between them
          // re-renders PlansPlace instead of remounting it.
          ...PLANS_ROUTE_PATHS.map((path) => ({ path, element: ws(<PlansPlace />) })),
          { path: 'planning', element: <ProjectTabRedirect place="plans" tab="new" /> },
          { path: 'board', element: <ProjectTabRedirect place="plans" tab="board" /> },
          { path: 'playbooks', element: <ProjectTabRedirect place="plans" tab="playbooks" /> },
          // Code: a fill route — the tree and the viewer scroll inside their own panes.
          { path: 'code', element: ws(<CodePlace />), handle: { fill: true } },
          { path: 'sessions', element: pg(<Sessions />) },
          { path: 'sessions/:id', element: pg(<SessionDetailPage />) },
          { path: 'needs-you', element: pg(<NeedsYou />) },
          { path: 'inbox/*', element: <InboxRedirect /> },
          { path: 'approvals', element: <ProjectApprovalsRedirect /> },
          { path: 'approvals/manage', element: ws(<Approvals />) },
          { path: 'health', element: ws(<Health />) },
          { path: 'analytics', element: <ProjectHealthRedirect tab="cost" /> },
          { path: 'retro', element: <ProjectHealthRedirect tab="agents" /> },
          { path: 'learning', element: ws(<Learning />) },
          // Agent Hub, project-scoped (rollups narrowed to :slug via the route).
          { path: 'agents', element: ws(<AgentHub />) },
          { path: 'agents/:id', element: ws(<AgentHub />) },
          // System Hub, project-scoped (EFFECTIVE view: enabled packs + project
          // overrides; template resolution + rollups narrowed to :slug).
          { path: 'system-hub', element: ws(<SystemHub />) },
          { path: 'system-hub/:category', element: ws(<SystemHub />) },
          { path: 'system-hub/:category/:id', element: ws(<SystemHub />) },
          // System shell (tabs), project-scoped — the workspace "System" item.
          { path: 'system', element: ws(<SystemShell />) },
          { path: 'system/*', element: ws(<SystemShell />) },
          // Knowledge (Canvas v3 phase 8): a fill route — its tab bodies scroll
          // inside their own pane. The retired project pages land on their tab;
          // the fleet /serena, /graphify, /architecture and /docs above are NOT
          // redirected (glossary deep links resolve to /docs/:slug).
          { path: 'knowledge', element: ws(<Knowledge />), handle: { fill: true } },
          { path: 'memory', element: <ProjectTabRedirect place="knowledge" tab="memory" /> },
          { path: 'architecture', element: <ProjectTabRedirect place="knowledge" tab="architecture" /> },
          { path: 'serena', element: <ProjectTabRedirect place="knowledge" tab="serena" /> },
          { path: 'graphify', element: <ProjectTabRedirect place="knowledge" tab="graphify" /> },
          { path: 'settings', element: ws(<ProjectSettings />) },
        ],
      },
    ],
  },
]);

const rootEl = document.getElementById('root');
if (!rootEl) {
  throw new Error('missing #root element');
}

function renderApp(el: HTMLElement): void {
  createRoot(el).render(
    <StrictMode>
      <I18nProvider i18n={i18n}>
        <ThemeProvider>
          <ProjectColorProvider>
            <RouterProvider router={router} />
          </ProjectColorProvider>
        </ThemeProvider>
      </I18nProvider>
    </StrictMode>,
  );
}

// The production bundle carries message ids only, so the active locale's
// catalogs must be loaded before the first render. A failed chunk load falls
// back to English rather than leaving the dashboard blank.
const initialLocale = readLocale();
const i18nReady = activate(initialLocale)
  .catch((err: unknown) => {
    console.warn(`i18n: failed to load the "${initialLocale}" catalogs, falling back to English`, err);
    return activate('en');
  })
  .catch((err: unknown) => console.error('i18n: failed to load the English catalogs', err));
// consumeUnlockFragment never rejects; allSettled keeps the render unconditional.
void Promise.allSettled([i18nReady, unlocked]).then(() => {
  renderApp(rootEl);
  // After the unlock, so the first page is counted too.
  watchPageViews(router);
});
