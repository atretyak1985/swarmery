// The one sidebar (Swarmery v4 handoff §2, 196px), rendered by BOTH shells: the
// fleet shell (App.tsx, scope = All projects) and the project shell
// (workspace/ProjectWorkspaceLayout.tsx, scope = the :slug). The rail's
// title is the scope's name, a heading and no control: projects are opened and
// switched above the page (ProjectTabs). On desktop there is no top header: usage
// and an unreachable daemon show in the rail's footer (HealthFooter). Below `desk` the rail is hidden and
// each shell keeps its compact header, so all of that stays reachable.
//
// Rows come from lib/nav.ts — ten rows in three groups (main, Improve, the
// bottom cluster). Project-only places (Plans, Knowledge) read like any other row
// under All projects and resolve through the last-visited project, so muscle
// memory never breaks. Two badges, both for what blocks: Needs you (everything
// blocked on the operator, sessions and phases) and Sessions (the sessions in
// that state). What can wait carries no badge: it sits below Needs you's queue. Sessions shows a live dot while it has no badge.
//
// The sidebar also owns the global keyboard: ⌘K / Ctrl+K and the palette it
// opens, 1–4, t and the panel keys [ ] \, so they work the same in both shells. The
// palette renders OUTSIDE the <nav>: the rail is display:none below `desk`, and a
// fixed overlay inside a hidden parent would never paint.
//
// Collapsed (lib/panels.ts) the rail is 56px of icon buttons (phase 3, D-13):
// every label, the language and theme switches, the Improve eyebrow and the
// footer go. The badge moves onto the icon's corner (D-4): the design clips it
// there, and the Needs you count must never be lost.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { fetchSessions } from '../api';
import type { NeedsYouItem, NeedsYouKind, WSMessage } from '../api/types';
import { ProjectTile } from './ProjectTile';
import { NavIcon } from './NavIcon';
import { PanelIcon } from './PanelIcon';
import { projectInitial, projectLabel } from '../lib/format';
import { loadLastProject } from '../lib/lastProject';
import { NAV_PLACES, PLACES, placesIn, resolvePlaceHref, type Place, type PlaceId } from '../lib/nav';
import { PANEL_EASE, setListBadge, togglePanel, usePanels } from '../lib/panels';
import { findProject } from '../lib/projectSlug';
import { useScope } from '../lib/scope';
import { useTheme } from '../lib/theme';
import { useGlobalKeys } from '../lib/useGlobalKeys';
import { useLiveUpdates } from '../lib/ws';
import { useNeedsYou } from '../lib/useNeedsYou';
import { CommandPalette } from './CommandPalette';
import { HealthFooter } from './HealthFooter';

export interface SidebarSignals {
  /** The Needs you badge: everything blocked on the operator (useNeedsYou). */
  needsYouCount: number;
  /** The Sessions badge: distinct sessions waiting on the operator. */
  sessionsNeedCount: number;
  /** At least one session is running or waiting on the operator. */
  liveSessions: boolean;
}

/** The kinds that mean a live session is held up by the operator. A failure, a
 * phase item and a stalled phase are in the queue without being such a session. */
const SESSION_BLOCKERS: ReadonlySet<NeedsYouKind> = new Set([
  'approval',
  'question',
  'prod_deploy_local',
  'awaiting_reply',
]);

/** One session can hold several requests at once, so the count is by session. */
export function sessionsNeedingYou(items: readonly NeedsYouItem[]): number {
  return new Set(items.filter((i) => SESSION_BLOCKERS.has(i.kind)).map((i) => i.sessionId)).size;
}

/**
 * The sidebar's live signals. REST is the source of truth (mount + reconnect
 * resync); the shared WS stream is the low-latency hint in between
 * (docs/ws-protocol.md).
 */
export function useSidebarSignals(scope: string | null = null): SidebarSignals {
  const [live, setLive] = useState(false);
  const needsYou = useNeedsYou(scope);

  const syncLive = useCallback((): void => {
    // One active session lights the dot, so a one-row page of active sessions
    // answers it (same filter as stats.go activeSessions: status 'active',
    // archived projects excluded, plus soft-hidden rows). NOT stats/overview:
    // its 14-day series runs ~60 queries and, on the daemon's single DB
    // connection, stalled every other page while it ran — and this fires on
    // every page load and 2 s after every session update. Its
    // `waiting_approval` was a constant 0, so nothing is lost.
    // Scoped like the badges: inside a project the dot answers for that
    // project's list, which another project's live session must not light.
    fetchSessions(scope === null ? { status: 'active' } : { project: scope, status: 'active' }, { limit: 1 })
      .then((r) => setLive(r.sessions.length > 0))
      .catch(() => setLive(false));
  }, [scope]);
  useEffect(syncLive, [syncLive]);

  // Session lifecycle messages are frequent (every turn updates the row), so
  // the live-dot recount is debounced rather than run per message.
  const liveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (liveTimer.current !== null) clearTimeout(liveTimer.current);
    },
    [],
  );
  const onMessage = useCallback(
    (msg: WSMessage): void => {
      if (msg.type === 'session_started' || msg.type === 'session_updated') {
        if (liveTimer.current !== null) clearTimeout(liveTimer.current);
        liveTimer.current = setTimeout(syncLive, 2000);
      }
      // Other message types are the pages' concern — ignore here.
    },
    [syncLive],
  );
  // Reconnect / 60s reconcile: every WS-driven signal may have drifted.
  useLiveUpdates(onMessage, syncLive);

  return {
    needsYouCount: needsYou.count,
    sessionsNeedCount: sessionsNeedingYou(needsYou.items),
    liveSessions: live,
  };
}

/** Global ⌘K / Ctrl+K → command palette. Window-level so it works from any
 * focused element; preventDefault stops the browser's own search shortcut. */
function usePaletteShortcut(toggle: () => void): void {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent): void => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        toggle();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [toggle]);
}

export function Sidebar({
  slug,
  needsYouCount = 0,
  sessionsNeedCount = 0,
  liveSessions,
  children,
}: {
  /** The project scope (/p/:slug), or null for All projects (the fleet shell). */
  slug: string | null;
  needsYouCount?: number;
  sessionsNeedCount?: number;
  liveSessions: boolean;
  /** Shell-specific extras rendered above the bottom cluster. */
  children?: ReactNode;
}): JSX.Element {
  const { t } = useLingui();
  const { projects } = useScope();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const { toggle: toggleTheme } = useTheme();
  const { nav: collapsed } = usePanels();
  const [paletteOpen, setPaletteOpen] = useState(false);
  const togglePalette = useCallback(() => setPaletteOpen((prev) => !prev), []);
  usePaletteShortcut(togglePalette);
  useGlobalKeys({
    onPlace: (index) => {
      const place = placesIn('main')[index];
      if (place !== undefined) navigate(resolvePlaceHref(place, slug, slug === null ? loadLastProject() : null));
    },
    onTheme: toggleTheme,
    onPanelNav: () => togglePanel('nav'),
    onPanelList: () => togglePanel('list'),
    onPanelRail: () => togglePanel('rail'),
  });

  const activePlace = PLACES.find((place) => place.match(pathname));
  const activeBadge =
    activePlace === undefined ? null : badgeFor(activePlace, needsYouCount, sessionsNeedCount);
  useEffect(() => setListBadge(activeBadge), [activeBadge]);

  const row = (place: Place): JSX.Element => (
    <SidebarRow
      key={place.id}
      place={place}
      slug={slug}
      active={place.match(pathname)}
      badge={badgeFor(place, needsYouCount, sessionsNeedCount)}
      live={place.id === 'sessions' && liveSessions && sessionsNeedCount === 0}
      compact={collapsed}
    />
  );
  // The mark is the current project's initial; under All projects it is the
  // product's own.
  const currentProject = findProject(projects, slug);
  const markSource = currentProject !== null ? projectLabel(currentProject.name, currentProject.slug) : (slug ?? 'S');
  const mark = projectInitial(markSource) || 'S';
  const navToggleLabel = collapsed ? t`expand sidebar · [` : t`collapse sidebar · [`;

  return (
    <>
      {/* The rail's header stays outside the scroller: the project menu is
          wider than the rail and an overflow container would clip it. */}
      <nav
        aria-label={t`primary`}
        className={`hidden shrink-0 flex-col pt-1.5 transition-[width] desk:flex ${
          collapsed ? 'w-[56px] px-2' : 'w-[196px] px-0.5'
        } ${PANEL_EASE}`}
      >
        <div
          className={`flex px-1.5 pt-0.5 ${collapsed ? 'flex-col items-center gap-1' : 'items-center justify-between gap-2'}`}
        >
          {collapsed ? (
            // Collapsed, the mark is the whole header and the way back out: it
            // expands the rail, so no panel icon sits under it.
            <button
              type="button"
              onClick={() => togglePanel('nav')}
              aria-label={navToggleLabel}
              data-tip={navToggleLabel}
              className="grid h-10 w-10 place-items-center rounded-lg font-mono text-[24px] leading-none font-extrabold tracking-[-0.02em] text-ink transition-colors hover:text-brand"
            >
              {mark}
            </button>
          ) : (
            <>
              {/* The scope's name is the rail's title, no control: projects are
                  opened from the "+" after the tabs (ProjectTabs). */}
              <div className="flex min-w-0 flex-1 items-center gap-[7px] whitespace-nowrap">
                {/* The project's tile; All projects is no project and keeps a grey dot. */}
                {slug === null ? (
                  <span aria-hidden="true" className="h-[7px] w-[7px] shrink-0 rounded-full bg-ink-dim" />
                ) : (
                  <ProjectTile
                    slug={currentProject?.slug ?? slug}
                    label={markSource}
                    className="h-[22px] w-[22px] rounded-md text-[13px]"
                  />
                )}
                {/* Larger than a row, and it starts with a capital whatever case
                    the project's slug is written in. */}
                <span
                  data-testid="rail-title"
                  className="min-w-0 truncate font-mono text-[16px] leading-[normal] font-bold tracking-[-0.02em] text-ink"
                >
                  {slug === null ? t`All projects` : markSource.charAt(0).toUpperCase() + markSource.slice(1)}
                </span>
              </div>
              <span className="flex shrink-0 items-center gap-0.5">
                <button
                  type="button"
                  onClick={() => togglePanel('nav')}
                  aria-label={navToggleLabel}
                  data-tip={navToggleLabel}
                  className="grid h-6 w-6 place-items-center rounded-md text-ink-3 transition-colors hover:bg-base-sel hover:text-ink"
                >
                  <PanelIcon side="left" />
                </button>
              </span>
            </>
          )}
        </div>
        <div className="mt-4 flex min-h-0 flex-1 flex-col overflow-y-auto">
          <div className={`flex flex-col ${collapsed ? 'gap-1' : 'gap-px'}`}>{placesIn('main').map(row)}</div>
          <div className={`flex flex-col ${collapsed ? 'mt-2 gap-1' : 'mt-[18px] gap-px'}`}>
            {/* Section eyebrow — the mono micro-label idiom, rail-sized. Collapsed,
                the label has no room and a rule marks the section instead. */}
            {collapsed ? (
              <div role="separator" className="mb-1 h-px bg-line" />
            ) : (
              <div className="px-2 pb-1.5 font-mono text-[11px] leading-[normal] tracking-[0.12em] text-ink-3 uppercase">
                <Trans>Improve</Trans>
              </div>
            )}
            {placesIn('improve').map(row)}
          </div>
          {!collapsed && children}
          <div className={`mt-auto flex flex-col pt-[18px] ${collapsed ? 'gap-1' : 'gap-px'}`}>
            {placesIn('bottom').map(row)}
            <button
              type="button"
              onClick={togglePalette}
              aria-haspopup="dialog"
              aria-label={collapsed ? t`Search & actions` : undefined}
              data-tip={t`jump to anything, or type a task and dispatch it`}
              className={`flex items-center text-[13px] leading-[normal] font-medium text-ink-3 transition-colors hover:bg-base-sel/50 hover:text-ink ${
                collapsed ? 'h-10 w-10 justify-center rounded-lg' : 'w-full gap-2 rounded-md px-2 py-1.5'
              }`}
            >
              <span aria-hidden="true" className="shrink-0">
                <NavIcon name="search" size={collapsed ? 20 : 16} />
              </span>
              {!collapsed && (
                <>
                  <span className="flex-1 text-left">
                    <Trans>Search &amp; actions</Trans>
                  </span>
                  {/* i18n-ignore — the shortcut as printed on the keyboard */}
                  <span aria-hidden="true" className="shrink-0 font-mono text-[11px] text-ink-3">
                    ⌘K
                  </span>
                </>
              )}
            </button>
            <HealthFooter compact={collapsed} />
          </div>
        </div>
      </nav>
      {paletteOpen && <CommandPalette slug={slug} onClose={() => setPaletteOpen(false)} />}
    </>
  );
}

/** The numeric badge of a row, hidden at zero; System never gets one. */
function badgeFor(place: Place, needsYouCount: number, sessionsNeedCount: number): number | null {
  const count = place.id === 'needs-you' ? needsYouCount : place.id === 'sessions' ? sessionsNeedCount : 0;
  return count > 0 ? count : null;
}

function SidebarRow({
  place,
  slug,
  active,
  badge,
  live,
  compact,
}: {
  place: Place;
  slug: string | null;
  active: boolean;
  badge: number | null;
  live: boolean;
  /** The collapsed rail: icon only, the badge on its corner. */
  compact: boolean;
}): JSX.Element {
  const { t } = useLingui();
  const viaLastProject = slug === null && place.projectOnly;
  const label = place.label;
  // Amber is for what blocks; both badged rows do.
  const urgent = place.id === 'needs-you' || place.id === 'sessions';
  const iconTone = active && place.section !== 'bottom' ? 'text-ink' : 'text-ink-3';
  const waiting =
    badge === null
      ? null
      : plural(badge, { one: '# waiting', few: '# waiting', many: '# waiting', other: '# waiting' });
  const hint = viaLastProject ? t`${label} — opens in a project` : undefined;
  return (
    <Link
      to={resolvePlaceHref(place, slug, viaLastProject ? loadLastProject() : null)}
      aria-current={active ? 'page' : undefined}
      // The label is gone from the collapsed row, and an aria-label replaces the
      // row's content, so it has to carry the count and the live dot as well.
      aria-label={
        compact ? [label, waiting, live ? t`live sessions` : null].filter((part) => part !== null).join(' · ') : undefined
      }
      data-tip={compact ? (hint ?? label) : undefined}
      title={compact ? undefined : hint}
      className={`relative flex shrink-0 items-center text-[13px] leading-[normal] font-medium transition-colors ${
        compact ? 'h-10 w-10 justify-center rounded-lg' : 'gap-2 rounded-md px-2 py-1.5'
      } ${active ? 'bg-base-sel text-ink' : 'text-ink-3 hover:bg-base-sel/50 hover:text-ink'}`}
    >
      <span aria-hidden="true" className={`shrink-0 ${compact ? '' : 'w-4 text-center'} ${iconTone}`}>
        <NavIcon name={place.id} size={compact ? 20 : 16} />
      </span>
      {!compact && <span className="min-w-0 flex-1 truncate">{label}</span>}
      {badge !== null && (
        <span
          aria-label={compact ? undefined : (waiting ?? undefined)}
          className={`rounded-full font-mono font-bold ${
            compact
              ? 'absolute -top-1 -right-1 flex h-[15px] min-w-[15px] items-center justify-center border-[1.5px] border-base px-[3px] text-[11px] leading-none'
              : 'px-1.5 text-[11px] leading-4'
          } ${urgent ? 'bg-brand-bg text-brand' : compact ? 'bg-line-strong text-ink' : 'bg-base-sel text-ink-dim'}`}
        >
          {badge}
        </span>
      )}
      {live && (
        <span
          role="img"
          aria-label={t`live sessions`}
          className={`h-[6px] w-[6px] shrink-0 animate-pulse-dot rounded-full bg-green ${
            compact ? 'absolute top-1 right-1' : 'ml-auto'
          }`}
        />
      )}
    </Link>
  );
}

/** The bottom bar's own places, in table order; every other one is under More. Four and
 * More fit a 390px phone with their longest label, Ukrainian included. */
const BOTTOM_BAR: ReadonlySet<PlaceId> = new Set<PlaceId>(['plans', 'sessions', 'needs-you', 'health']);

const BOTTOM_ITEM =
  'flex min-w-0 flex-1 flex-col items-center gap-[3px] rounded-lg px-0.5 py-1 text-center text-[11px] leading-tight transition-colors focus-visible:-outline-offset-2';
const bottomTone = (active: boolean): string => (active ? 'font-medium text-ink' : 'text-ink-faint hover:text-ink');

function MobileBottomNav({
  slug,
  needsYouCount,
  children,
}: {
  slug: string | null;
  needsYouCount: number;
  children?: ReactNode;
}): JSX.Element {
  const { t } = useLingui();
  const { pathname } = useLocation();
  const last = slug === null ? loadLastProject() : null;
  const [open, setOpen] = useState(false);
  const navRef = useRef<HTMLElement>(null);
  const moreRef = useRef<HTMLButtonElement>(null);
  const more = NAV_PLACES.filter((p) => !BOTTOM_BAR.has(p.id));

  useEffect(() => setOpen(false), [pathname]);
  useEffect(() => {
    if (!open) return undefined;
    const onDown = (e: PointerEvent): void => {
      if (e.target instanceof Node && navRef.current?.contains(e.target) !== true) setOpen(false);
    };
    const onKey = (e: KeyboardEvent): void => {
      if (e.key !== 'Escape') return;
      setOpen(false);
      moreRef.current?.focus();
    };
    document.addEventListener('pointerdown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('pointerdown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  return (
    <nav
      ref={navRef}
      aria-label={t`primary (mobile)`}
      className="fixed inset-x-0 bottom-0 z-20 border-t border-line bg-bg desk:hidden"
    >
      {open && (
        <div
          id="mobile-nav-more"
          className="absolute inset-x-2 bottom-full mb-2 rounded-xl border border-line-strong bg-surface p-2 shadow-[0_16px_34px_rgba(0,0,0,0.3)]"
        >
          <div className="grid grid-cols-2 gap-1">
            {more.map((place) => {
              const active = place.match(pathname);
              return (
                <Link
                  key={place.id}
                  to={resolvePlaceHref(place, slug, last)}
                  // The place already open has no route change to close the panel.
                  onClick={() => setOpen(false)}
                  aria-current={active ? 'page' : undefined}
                  className={`flex min-h-11 items-center gap-2.5 rounded-lg px-3 text-[13px] font-medium transition-colors ${
                    active ? 'bg-surface2 text-ink' : 'text-ink-2 hover:bg-surface2'
                  }`}
                >
                  <span aria-hidden="true">
                    <NavIcon name={place.id} size={16} />
                  </span>
                  {place.label}
                </Link>
              );
            })}
          </div>
          {children}
        </div>
      )}
      <div className="flex px-1 pt-2 pb-[calc(8px+env(safe-area-inset-bottom))]">
        {NAV_PLACES.filter((p) => BOTTOM_BAR.has(p.id)).map((place) => {
          const active = place.match(pathname);
          return (
            <Link
              key={place.id}
              to={resolvePlaceHref(place, slug, last)}
              aria-current={active ? 'page' : undefined}
              className={`${BOTTOM_ITEM} ${bottomTone(active)}`}
            >
              <span className="relative leading-none" aria-hidden="true">
                <NavIcon name={place.id} size={20} />
                {badgeFor(place, needsYouCount, 0) !== null && (
                  <span className="absolute -top-0.5 -right-1.5 h-[6px] w-[6px] rounded-full bg-amber" />
                )}
              </span>
              {place.label}
            </Link>
          );
        })}
        <button
          ref={moreRef}
          type="button"
          aria-expanded={open}
          aria-controls={open ? 'mobile-nav-more' : undefined}
          onClick={() => setOpen((v) => !v)}
          className={`${BOTTOM_ITEM} ${bottomTone(open || more.some((p) => p.match(pathname)))}`}
        >
          <svg aria-hidden="true" viewBox="0 0 20 20" width={20} height={20} fill="currentColor">
            <circle cx="4" cy="10" r="1.6" />
            <circle cx="10" cy="10" r="1.6" />
            <circle cx="16" cy="10" r="1.6" />
          </svg>
          {t({ message: 'More', context: 'the bottom nav button that opens the other places' })}
        </button>
      </div>
    </nav>
  );
}

/**
 * The mobile nav (below `desk`), fed by the same nav.ts model: a fixed bottom bar,
 * the same in both shells. `slug` points its places at one project.
 */
export function MobileNav({
  slug,
  needsYouCount = 0,
  children,
}: {
  slug: string | null;
  needsYouCount?: number;
  /** What follows the places under More. */
  children?: ReactNode;
}): JSX.Element {
  return (
    <MobileBottomNav slug={slug} needsYouCount={needsYouCount}>
      {children}
    </MobileBottomNav>
  );
}
