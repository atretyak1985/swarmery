// The single navigation model (Canvas v3, artboards 2a/2b): twelve places in one
// sidebar, shared by the fleet shell (App.tsx), the project shell
// (workspace/ProjectWorkspaceLayout.tsx) and both mobile navs. It replaces the
// two per-shell nav arrays and the Sessions/Projects mode toggle.
//
// A place is a DESTINATION, not a route: each one claims every page it absorbs
// (Health owns /analytics and /retro, Knowledge owns memory/architecture/serena/
// graphify, …), so the sidebar highlights the right row on every routed
// path. `match` is checked against the path with any `/p/:slug` prefix removed,
// so one table serves both shells. nav.test.ts asserts every path routed in
// main.tsx is claimed by exactly one place — add a route, extend a `segments`.
//
// Health is /health since phase 5 (/analytics and /retro redirect into it),
// Learning is /learning since phase 6 (/lessons and /decisions redirect into
// it), Knowledge is /p/:slug/knowledge since phase 8, whose System absorbs
// /routines and whose Settings absorbs /projects. Docs is its own fleet place
// above System: it documents swarmery itself, not what a project knows, so it
// left Knowledge's tabs. Needs you (/needs-you) is the session-blocker queue:
// approvals, questions, local-only prod deploys, sessions awaiting a typed
// reply, recent failures (GET /api/needs-you), with what can wait below them.
// The Inbox is no longer a place: its old paths redirect into Needs you or
// Learning (pages/canwait/InboxRedirect), and Needs you claims them.
// Code (/p/:slug/code) browses the project's checkout and its agents' worktrees.

import type { MessageDescriptor } from '@lingui/core';
import { msg } from '@lingui/core/macro';
import { i18n } from '../i18n';

export type PlaceId =
  | 'today'
  | 'needs-you'
  | 'sessions'
  | 'plans'
  | 'code'
  | 'health'
  | 'learning'
  | 'knowledge'
  | 'docs'
  | 'system'
  | 'settings';

export type PlaceSection = 'main' | 'improve' | 'bottom';

export interface Place {
  id: PlaceId;
  /** The sidebar label in the active locale (read through i18n on every access,
   * so a locale switch shows up on the next render). */
  readonly label: string;
  section: PlaceSection;
  /** Routed and reachable (the sidebar logo opens it) but without a row of its
   * own in the sidebar or the mobile navs. */
  hidden: boolean;
  /** Only meaningful inside one project (Plans, Knowledge): under All projects
   * the row renders dimmed and resolves through the last-visited project. */
  projectOnly: boolean;
  /** Target for a scope — `slug` null = All projects (the fleet shell). */
  href: (slug: string | null) => string;
  /** Does this place own `pathname` (fleet `/x` or project `/p/:slug/x`)? */
  match: (pathname: string) => boolean;
}

/** First path segment after an optional `/p/:slug` prefix; "" for the index. */
export function placeSegment(pathname: string): string {
  const parts = pathname.split('/').filter(Boolean);
  const rest = parts[0] === 'p' ? parts.slice(2) : parts;
  return rest[0] ?? '';
}

interface PlaceDef {
  id: PlaceId;
  label: MessageDescriptor;
  section: PlaceSection;
  projectOnly: boolean;
  /** Sub-path of the place's landing page ("" = the scope's index). */
  path: string;
  /** No row in the sidebar or the mobile navs; the place still owns its routes. */
  hidden?: boolean;
  /** The place is fleet-only today: its href ignores the project scope. */
  fleetOnly?: boolean;
  /** First path segments this place owns ("" = the index route). */
  segments: readonly string[];
}

/** First path segment of the retired Inbox: no place of its own, its redirect
 * route (main.tsx `inbox/*`) still has to be claimed by one. */
const RETIRED_INBOX = `inbox`;

const DEFS: readonly PlaceDef[] = [
  // The index page keeps its route and its place, without a row: the sidebar
  // logo is the way in.
  { id: 'today', label: msg`Dashboard`, section: 'main', projectOnly: false, path: '', hidden: true, segments: [''] },
  // The project's source tree (checkout + agent worktrees), read-only.
  { id: 'code', label: msg`Code`, section: 'main', projectOnly: true, path: 'code', segments: ['code'] },
  {
    id: 'plans',
    label: msg`Plans`,
    section: 'main',
    projectOnly: true,
    path: 'plans',
    segments: ['planning', 'plans', 'board', 'playbooks'],
  },
  { id: 'sessions', label: msg`Sessions`, section: 'main', projectOnly: false, path: 'sessions', segments: ['sessions'] },
  // Needs you owns /approvals too: it redirects here, and approvals/manage keeps
  // the rules + history page. The retired Inbox's paths redirect here as well.
  {
    id: 'needs-you',
    label: msg`Needs you`,
    section: 'main',
    projectOnly: false,
    path: 'needs-you',
    segments: ['needs-you', 'approvals', RETIRED_INBOX],
  },
  { id: 'health', label: msg`Health`, section: 'improve', projectOnly: false, path: 'health', segments: ['health', 'analytics', 'retro'] },
  {
    id: 'learning',
    label: msg`Learning`,
    section: 'improve',
    projectOnly: false,
    path: 'learning',
    segments: ['learning', 'lessons', 'decisions'],
  },
  {
    id: 'knowledge',
    label: msg`Knowledge`,
    section: 'improve',
    projectOnly: true,
    path: 'knowledge',
    // /p/:slug/{memory,architecture,serena,graphify} redirect into knowledge
    // (phase 8); the fleet /serena, /graphify, /architecture pages stay routed
    // and stay claimed here.
    segments: ['knowledge', 'memory', 'architecture', 'serena', 'graphify'],
  },
  // Fleet-wide docs about swarmery itself: /docs and /docs/:slug (glossary deep
  // links) exist only in the fleet shell, so the row ignores the project scope.
  { id: 'docs', label: msg`Docs`, section: 'bottom', projectOnly: false, path: 'docs', fleetOnly: true, segments: ['docs'] },
  {
    id: 'system',
    label: msg`System`,
    section: 'bottom',
    projectOnly: false,
    path: 'system',
    segments: ['system', 'system-hub', 'agents', 'routines'],
  },
  { id: 'settings', label: msg`Settings`, section: 'bottom', projectOnly: false, path: 'settings', segments: ['settings', 'projects'] },
];

function toPlace(def: PlaceDef): Place {
  return {
    id: def.id,
    get label() {
      return i18n._(def.label);
    },
    section: def.section,
    hidden: def.hidden === true,
    projectOnly: def.projectOnly,
    href: (slug) => {
      // A project-only place has no fleet page: without a project it lands on
      // the project list, where the operator picks one.
      if (slug === null && def.projectOnly) return '/projects';
      if (slug === null || def.fleetOnly === true) return def.path === '' ? '/' : `/${def.path}`;
      return def.path === '' ? `/p/${slug}` : `/p/${slug}/${def.path}`;
    },
    match: (pathname) => def.segments.includes(placeSegment(pathname)),
  };
}

export const PLACES: readonly Place[] = DEFS.map(toPlace);

/** The places that get a row: what the sidebar and the mobile navs list. */
export const NAV_PLACES: readonly Place[] = PLACES.filter((p) => !p.hidden);

/** Rows of one sidebar section, in table order. */
export function placesIn(section: PlaceSection): readonly Place[] {
  return NAV_PLACES.filter((p) => p.section === section);
}

/** The place owning `pathname`, or null for an unrouted path. */
export function activePlace(pathname: string): Place | null {
  return PLACES.find((p) => p.match(pathname)) ?? null;
}

/**
 * Where a sidebar row navigates. Under All projects (`slug` null) a
 * project-only place resolves through the last-visited project, so the row
 * keeps working instead of disappearing; with no project ever opened it falls
 * back to the project list (`place.href(null)`).
 */
export function resolvePlaceHref(place: Place, slug: string | null, lastProject: string | null): string {
  if (slug === null && place.projectOnly && lastProject !== null) return place.href(lastProject);
  return place.href(slug);
}
