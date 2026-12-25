// App shell: the one Sidebar (components/Sidebar.tsx — Swarmery v4: wordmark and
// switches, the scope's name, eleven places from lib/nav.ts, ⌘K, usage and
// health at the bottom) in its All-projects state, beside <main>, which owns the
// scroll. There is no top header on desktop. Below `desk` the sidebar is hidden,
// so a compact header keeps the wordmark, the switches, usage and daemon status,
// and a flat fixed bottom nav is fed by the same nav model.
//
// The badges come from useSidebarSignals; the shell fetches none of its own.

import { useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Outlet } from 'react-router-dom';
import { MOCK } from './api';
import { AccountReadyBanner } from './components/AccountReadyBanner';
import { DashboardLockedBanner } from './components/DashboardLockedBanner';
import { ProjectTabs } from './components/ProjectTabs';
import { NewProjectButton } from './components/NewProjectButton';
import { MobileHeader } from './components/MobileHeader';
import { MobileNav, Sidebar, useSidebarSignals } from './components/Sidebar';
import { useFillRoute } from './lib/fillRoute';
import { loadPrefs, useBrowserNotifications, type NotifyPrefs } from './lib/notifications';
import { NotifyPrefsContext } from './lib/notifyPrefsContext';

/* The global project-scope dropdown no longer lives in this rail. It was a
 * shell-level control for a page-level filter: it sat above the nav on every
 * screen, including ones it could not filter, and on Sessions it had to be
 * hidden outright. The scope control now renders inside the filter row of the
 * page that uses it (pages/Sessions.tsx → ScopeChip), driving the same
 * useScope() context. */

export function App(): JSX.Element {
  // ScopeProvider + PageSearchProvider now live one level up (RootProviders in
  // main.tsx) so the fleet App and the project-workspace shell share one project
  // store and one page-search context (each searchable page renders its own
  // PageSearchInput now — the header no longer carries the search box).
  return <AppShell />;
}

function AppShell(): JSX.Element {
  // Browser notifications (control-plane v2): prefs from localStorage, the
  // hook rides the same shared WS connection as the sidebar signals below.
  const [notifyPrefs, setNotifyPrefs] = useState<NotifyPrefs>(loadPrefs);
  useBrowserNotifications(notifyPrefs);
  // Does the active route own its vertical scroll? Declared on the route itself
  // (main.tsx `handle: { fill: true }`), never matched on the pathname here.
  const fill = useFillRoute();
  const { needsYouCount, sessionsNeedCount, liveSessions } = useSidebarSignals();
  const { t } = useLingui();

  return (
    <NotifyPrefsContext.Provider value={{ prefs: notifyPrefs, setPrefs: setNotifyPrefs }}>
    {/* overflow-hidden: this shell IS the viewport, so the document itself must
        never scroll — the scroller is <main> below (or the page, on fill routes).
        Same guard as workspace/WorkspaceShell.tsx. */}
    <div className="app-shell flex h-dvh flex-col overflow-hidden desk:p-2 desk:pb-0">
      {/* Below `desk` only; on desktop all of it lives on the sidebar. The page-search box
          lives in each searchable page's body, ⌘K is owned by the Sidebar. */}
      <MobileHeader homeLabel={t`swarmery home`} newProject />

      {/* Readiness signal for the scoped project's effective account — renders
          nothing (no wrapper at all) when unscoped or the account is fine, so
          the header rhythm is unchanged in the common case. */}
      <DashboardLockedBanner />
      <AccountReadyBanner />

      <div className="flex min-h-0 flex-1 desk:gap-2">
        {/* Desktop sidebar (196px, desk and up) in its All-projects state. */}
        <Sidebar
          slug={null}
          needsYouCount={needsYouCount}
          sessionsNeedCount={sessionsNeedCount}
          liveSessions={liveSessions}
        >
          {!MOCK && (
            <div className="mt-[18px] px-2">
              <NewProjectButton />
            </div>
          )}
        </Sidebar>

        {/* Fill routes (lib/fillRoute.ts) own their own scroll: the inner div
            hands it over — overflow-hidden plus the flex/min-h-0 chain the page
            needs to size itself against the leftover height. Every other route
            keeps the byte-identical scroller it has always had. The mobile
            bottom-nav inset applies in both modes.
            [-webkit-overflow-scrolling:touch] belongs to whatever scrolls, so it
            drops here and moves onto the page's own pane in the page phases.
            <main> itself is always overflow-hidden, exactly like the workspace
            shell's own <main> (workspace/ProjectWorkspaceLayout.tsx) — so a route
            that renders straight into <Outlet/> (e.g. PlaceLayout, no wrapper of
            its own) lands one level BELOW data-shell-scroller in both shells,
            never sharing its depth with it (scripts/screenshot.mjs's
            assertNoNestedVerticalScroll relies on that one extra level). */}
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <ProjectTabs currentSlug={null} />
        <main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
          <div
            // Marks the container whose overflow the fill flag flips, in BOTH
            // modes. The two shells hand off scroll at the same depth now (a div
            // inside <main>, never <main> itself), so the screenshot harness
            // needs one selector that finds the right node in either — see
            // assertShellScroll in scripts/screenshot.mjs.
            data-shell-scroller=""
            className={
              fill
                ? 'flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden pb-[calc(62px+env(safe-area-inset-bottom))] desk:pb-0'
                : 'min-w-0 flex-1 overflow-y-auto pb-[calc(62px+env(safe-area-inset-bottom))] [-webkit-overflow-scrolling:touch] desk:pb-0'
            }
          >
            <Outlet />
          </div>
        </main>
        </div>
      </div>

      {/* Mobile bottom nav */}
      <MobileNav slug={null} needsYouCount={needsYouCount}>
        {!MOCK && (
          <div className="mt-2 border-t border-line pt-2 sm:hidden">
            <NewProjectButton />
          </div>
        )}
      </MobileNav>
    </div>
    </NotifyPrefsContext.Provider>
  );
}
