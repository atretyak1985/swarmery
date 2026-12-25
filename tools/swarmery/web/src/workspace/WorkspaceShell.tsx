// Workspace shell (fusion phase 4): the top-level chrome for project mode, around
// the ProjectWorkspaceLayout. On desktop that chrome is the sidebar alone
// (Swarmery v4); below `desk`, where the sidebar is hidden, a slim header keeps
// the wordmark linking back to the fleet, the switches and daemon health. It is a
// SIBLING of the fleet <App/> (the same Sidebar scoped to the project + status
// bar), not nested inside it, so project mode is a distinct full-screen surface
// rather than a page within the fleet frame. Shared providers (ScopeProvider) live
// one level up in RootProviders so both surfaces read the same project store.
//
// The way back to the fleet is the "+" menu after the project tabs ("All projects →")
// or the wordmark — the Sessions/Projects mode toggle was retired (Canvas v3).

import { useLingui } from '@lingui/react/macro';
import { AccountReadyBanner } from '../components/AccountReadyBanner';
import { DashboardLockedBanner } from '../components/DashboardLockedBanner';
import { MobileHeader } from '../components/MobileHeader';
import { ProjectWorkspaceLayout } from './ProjectWorkspaceLayout';

export function WorkspaceShell(): JSX.Element {
  const { t } = useLingui();
  return (
    // overflow-hidden: a shell that IS the viewport must never scroll the
    // document — the scroller lives inside (ProjectWorkspaceLayout's
    // [data-shell-scroller], or the page itself on fill routes). Without it a
    // sub-pixel row height (a .5 boundary) rounds
    // up and the whole app gains a 1px document scroll.
    <div className="flex h-dvh flex-col overflow-hidden">
      <MobileHeader homeLabel={t`back to all projects`} />
      {/* Same component, same placement as the fleet shell (App.tsx), so a
          route change between shells never loses the readiness signal. */}
      <div className="shell-banners shrink-0">
        <DashboardLockedBanner />
        <AccountReadyBanner />
      </div>
      <ProjectWorkspaceLayout />
    </div>
  );
}
