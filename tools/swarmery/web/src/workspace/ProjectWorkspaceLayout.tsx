// Project-workspace layout (fusion phase 4): the frame of project mode. The one
// Sidebar (components/Sidebar.tsx — Canvas v3) scoped to this project, with
// the project tabs above the page; a StatusBar at the bottom, and an <Outlet/> for
// the active tab. The ten places come from lib/nav.ts, shared with the fleet
// shell; pages a place absorbs (Serena / Graphify / Architecture under
// Knowledge, Board / Playbooks / Planning under Plans, Retro under Health) stay
// routed and highlight their place — see the route table in main.tsx.
//
// One board query lives here (useBoard) and is shared with the Board page and
// the StatusBar through WorkspaceBoardContext, so the card, the counts, and the
// drawer never diverge. Wrapped fleet pages scope to the project via the global
// ScopeContext, which ProjectContext drives from the :slug — no page is forked.

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type CSSProperties } from 'react';
import { Outlet, useLocation } from 'react-router-dom';
import { MobileNav, Sidebar, useSidebarSignals } from '../components/Sidebar';
import { ProjectTabs } from '../components/ProjectTabs';
import { VcsAuthBanner } from '../components/VcsAuthBanner';
import { useFillRoute } from '../lib/fillRoute';
import { useProjectColor } from '../lib/projectColors';
import { visitProjectTab } from '../lib/projectTabs';
import {
  TerminalDock,
  dockCoversPage,
  emptyDock,
  openProjectTerminalWithInput,
  openWorktreeTerminal,
  toggleDock,
  type DockState,
} from '../terminal/TerminalDock';
import { migrateDock } from '../terminal/layout';
import { ProjectWorkspaceProvider, useProjectWorkspace } from './ProjectContext';
import { StatusBar } from './StatusBar';
import { boardCounts } from './boardModel';
import { useBoard, type BoardState } from './useBoard';

const WorkspaceBoardContext = createContext<BoardState | null>(null);

/** The shared board state for the current workspace. Throws if used outside a
 * ProjectWorkspaceLayout (a wiring bug, surfaced loudly). */
export function useWorkspaceBoard(): BoardState {
  const ctx = useContext(WorkspaceBoardContext);
  if (ctx === null) throw new Error('useWorkspaceBoard must be used inside ProjectWorkspaceLayout');
  return ctx;
}

/** Lets deep children (TaskModal) open a terminal in a task's worktree. Null
 * outside a workspace layout — callers guard on it before rendering the action. */
const WorkspaceTerminalContext = createContext<((taskLabel: string, worktreePath: string) => void) | null>(null);

/** The "open a worktree terminal" callback, or null when unavailable. */
export function useWorkspaceTerminal(): ((taskLabel: string, worktreePath: string) => void) | null {
  return useContext(WorkspaceTerminalContext);
}

/** Lets deep children (the plan phase's restore-access list) open a new
 * project-root terminal with a command typed but not run (TermTab.input). Null
 * outside a workspace layout or before the project path resolves. */
const WorkspaceTerminalInputContext = createContext<((input: string) => void) | null>(null);

/** The "open a project terminal with this command typed" callback, or null. */
export function useWorkspaceTerminalInput(): ((input: string) => void) | null {
  return useContext(WorkspaceTerminalInputContext);
}

// Per-project persistence of the dock (open + tabs + split layout, with each
// group's active tab). Height/font live in TerminalDock's own keys; this stores
// the tab set so a reload restores it.
function dockKey(slug: string): string {
  return `swarmery.term.dock.${slug}`;
}
/**
 * The project's saved dock, as a v2 state: a v1 value (`{open, tabs, activeId}`,
 * saved before splits) becomes one group holding every tab; garbage → empty.
 */
export function loadDock(slug: string): DockState {
  try {
    const raw = localStorage.getItem(dockKey(slug));
    if (raw === null) return emptyDock();
    return migrateDock(JSON.parse(raw));
  } catch {
    return emptyDock();
  }
}

/** Sub-path of the active workspace tab (e.g. "/board"), for the switcher to
 * preserve across a project switch. "" when on the Overview index. */
function activeSubPath(pathname: string, slug: string): string {
  const prefix = `/p/${slug}`;
  const rest = pathname.startsWith(prefix) ? pathname.slice(prefix.length) : '';
  // Only keep a known first segment; deep ids (e.g. /sessions/123) collapse to
  // the tab root so switching projects lands on a valid scoped list.
  const seg = rest.split('/').filter(Boolean)[0];
  return seg === undefined ? '' : `/${seg}`;
}

function WorkspaceInner(): JSX.Element {
  const { slug, projectId, project } = useProjectWorkspace();
  const colorFor = useProjectColor();
  const { pathname, search } = useLocation();
  const board = useBoard(projectId);
  // Does the active route own its vertical scroll? Declared on the route itself
  // (main.tsx `handle: { fill: true }`), never matched on the pathname here.
  const fill = useFillRoute();
  // The badges count this project's waiting decisions, not the fleet's.
  const { needsYouCount, sessionsNeedCount, liveSessions } = useSidebarSignals(slug);

  // The project's tab follows the operator through its pages.
  const tabSlug = project?.slug;
  useEffect(() => {
    if (tabSlug !== undefined) visitProjectTab(tabSlug, pathname + search);
  }, [tabSlug, pathname, search]);

  const counts = useMemo(() => boardCounts(board.tasks), [board.tasks]);
  const subPath = activeSubPath(pathname, slug);

  // Terminal dock state — restored per project from localStorage and re-seeded
  // when the selected project changes.
  const [dock, setDock] = useState<DockState>(() => loadDock(slug));
  useEffect(() => {
    setDock(loadDock(slug));
  }, [slug]);
  useEffect(() => {
    localStorage.setItem(dockKey(slug), JSON.stringify(dock));
  }, [slug, dock]);

  // A maximized dock covers the page column. CSS-only state (D-3): never
  // persisted, dropped on a project switch and when the last tab closes.
  const [maximized, setMaximized] = useState(false);
  useEffect(() => {
    setMaximized(false);
  }, [slug]);
  const hasTabs = dock.tabs.length > 0;
  useEffect(() => {
    if (!hasTabs) setMaximized(false);
  }, [hasTabs]);
  const pageCovered = dockCoversPage(dock, maximized);

  const projectPath = project?.path ?? '';
  // StatusBar toggle: opens a first project-root terminal if none exist, else
  // just flips the dock's visibility.
  const toggleTerminal = useCallback(() => {
    setDock((prev) => toggleDock(prev, projectPath));
  }, [projectPath]);
  const openWorktree = useCallback((taskLabel: string, worktreePath: string) => {
    setDock((prev) => openWorktreeTerminal(prev, taskLabel, worktreePath));
  }, []);
  const openWithInput = useCallback(
    (input: string) => {
      setDock((prev) => openProjectTerminalWithInput(prev, projectPath, input));
    },
    [projectPath],
  );

  const statusBar = {
    counts,
    projectId: project?.id ?? null,
    terminalOpen: dock.open && hasTabs,
    terminalCount: dock.tabs.length,
    onToggleTerminal: projectPath === '' ? undefined : toggleTerminal,
  };

  return (
    <WorkspaceBoardContext.Provider value={board}>
    <WorkspaceTerminalContext.Provider value={openWorktree}>
    <WorkspaceTerminalInputContext.Provider value={projectPath === '' ? null : openWithInput}>
      {/* The sidebar runs the full height (Swarmery v4); the dock and the status
          bar sit under the page, beside it. */}
      <div
        className="app-shell flex min-h-0 flex-1 desk:gap-2 desk:p-2 desk:pb-0"
        style={{ '--shell-tint': colorFor(project?.slug ?? slug) } as CSSProperties}
      >
        <Sidebar
          slug={slug}
          needsYouCount={needsYouCount}
          sessionsNeedCount={sessionsNeedCount}
          liveSessions={liveSessions}
        />
        <div className="flex min-h-0 min-w-0 flex-1 flex-col pb-[calc(62px+env(safe-area-inset-bottom))] desk:pb-0">
          <ProjectTabs currentSlug={slug} subPath={subPath} />
          {/* `hidden` (display:none) under a maximized dock: the Outlet stays
              mounted, so every page keeps its state. */}
          <main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden" hidden={pageCovered}>
            {/* The code-host sign-in banner: renders nothing while the daemon
                can act on the project's remote (or there is none). */}
            <VcsAuthBanner projectId={projectId} />
            {/* Fill routes (lib/fillRoute.ts) own their own scroll — this
                container hands it over. Every other route keeps the
                byte-identical scroller it has always had. */}
            <div
              // The scroll-handoff container in THIS shell (the outer <main> is
              // unconditionally overflow-hidden here). Same marker as the global
              // shell so one harness assertion covers both — scripts/screenshot.mjs.
              data-shell-scroller=""
              className={
                fill
                  ? 'flex min-h-0 flex-1 flex-col overflow-hidden'
                  : 'flex min-h-0 flex-1 flex-col overflow-y-auto'
              }
            >
              <Outlet />
            </div>
          </main>
          <TerminalDock
            projectSlug={slug}
            projectPath={projectPath}
            state={dock}
            onChange={setDock}
            maximized={maximized}
            onMaximizedChange={setMaximized}
          />
          <StatusBar {...statusBar} />
        </div>
      </div>
      {/* The phone's nav (the sidebar is hidden < desk); the status bar has no
          room there and moves under More. */}
      <MobileNav slug={slug} needsYouCount={needsYouCount}>
        <StatusBar {...statusBar} inMenu />
      </MobileNav>
    </WorkspaceTerminalInputContext.Provider>
    </WorkspaceTerminalContext.Provider>
    </WorkspaceBoardContext.Provider>
  );
}

export function ProjectWorkspaceLayout(): JSX.Element {
  return (
    <ProjectWorkspaceProvider>
      <WorkspaceInner />
    </ProjectWorkspaceProvider>
  );
}
