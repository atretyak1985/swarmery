// @vitest-environment jsdom
//
// plansUrl — the plan page's Files mode in the URL scheme (sdd-repo-specs
// phase 5). `/p/<slug>/plans/<id>/files/<path>` names one open plan file, the
// path keeping its sub-folders as real path segments; the old plan-doc tabs
// `details/plan|spec|edit` are retired and lead into Files mode instead.
//
// Every href is matched against the REAL route paths with react-router's own
// matcher (PLANS_ROUTE_PATHS, the same tree main.tsx mounts), then parsed and
// rebuilt — so the router's splat/decoding is in the loop, not a hand split.
//
// On its own: `npx vitest run src/pages/plans/plansUrl.files.test.ts`.

import { matchRoutes } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import {
  PLAN_DETAIL_TAB_IDS,
  PLANS_ROUTE_PATHS,
  parsePlansRoute,
  plansHref,
  plansPath,
  type ParsedPlansRoute,
  type PlansTarget,
} from './plansUrl';

const SLUG = 'swarmery';
const EXT = '2026-12-01-sdd-repo-specs';
const BASE = `/p/${SLUG}/plans/${EXT}`;

const ROUTES = [{ path: '/p/:slug', children: PLANS_ROUTE_PATHS.map((path) => ({ path })) }];

function parseHref(href: string): ParsedPlansRoute {
  const url = new URL(href, 'http://localhost');
  const matches = matchRoutes(ROUTES, url.pathname);
  expect(matches, `no Plans route matches ${url.pathname}`).not.toBeNull();
  const leaf = matches![matches!.length - 1]!;
  expect(leaf.params.slug).toBe(SLUG);
  return parsePlansRoute(leaf.params, url.search);
}

function targetOf(r: ParsedPlansRoute): PlansTarget {
  const t: PlansTarget = { plan: r.plan };
  if (r.status !== null) t.status = r.status;
  if (r.detail !== null) t.detail = r.detail;
  return t;
}

describe('SC-8 — /plans/<id>/files/<path> parses and rebuilds without loss', () => {
  // SC-8: a nested plan file keeps its folders as path segments, both ways.
  it('SC-8: /files/contracts/a.md round-trips (parse → build) unchanged', () => {
    const href = `${BASE}/files/contracts/a.md`;
    const parsed = parseHref(href);
    expect(parsed.plan).toBe(EXT);
    expect(parsed.legacy).toBeNull();
    expect(parsed.detail).not.toBeNull();
    expect(JSON.stringify(parsed.detail)).toContain('contracts/a.md');
    expect(plansPath(SLUG, targetOf(parsed))).toBe(href);
  });

  // SC-8: a root-level file round-trips too.
  it('SC-8: /files/README.md round-trips unchanged', () => {
    const href = `${BASE}/files/README.md`;
    const parsed = parseHref(href);
    expect(JSON.stringify(parsed.detail)).toContain('README.md');
    expect(plansPath(SLUG, targetOf(parsed))).toBe(href);
  });

  // SC-8: a deeper path keeps every folder.
  it('SC-8: a two-level path round-trips unchanged', () => {
    const href = `${BASE}/files/research/notes/interview-1.md`;
    const parsed = parseHref(href);
    expect(JSON.stringify(parsed.detail)).toContain('research/notes/interview-1.md');
    expect(plansPath(SLUG, targetOf(parsed))).toBe(href);
  });

  // SC-8: the files address is a plan location like any other — merging the
  // current search keeps ?scope= and drops nothing of the path.
  it('SC-8: plansHref keeps ?scope= on a files address', () => {
    const parsed = parseHref(`${BASE}/files/contracts/a.md`);
    expect(plansHref(SLUG, targetOf(parsed), '?scope=swarmery')).toBe(`${BASE}/files/contracts/a.md?scope=swarmery`);
  });
});

describe('SC-9 — the retired plan-doc tabs lead into Files mode', () => {
  // SC-9: details/plan → the README in Files mode.
  it('SC-9: /details/plan resolves to /files/README.md', () => {
    const parsed = parseHref(`${BASE}/details/plan`);
    expect(parsed.plan).toBe(EXT);
    expect(plansPath(SLUG, targetOf(parsed))).toBe(`${BASE}/files/README.md`);
  });

  // SC-9: details/spec → spec.md in Files mode.
  it('SC-9: /details/spec resolves to /files/spec.md', () => {
    const parsed = parseHref(`${BASE}/details/spec`);
    expect(plansPath(SLUG, targetOf(parsed))).toBe(`${BASE}/files/spec.md`);
  });

  // SC-9: details/edit → the README in Files mode (editing happens there).
  it('SC-9: /details/edit resolves to /files/README.md', () => {
    const parsed = parseHref(`${BASE}/details/edit`);
    expect(plansPath(SLUG, targetOf(parsed))).toBe(`${BASE}/files/README.md`);
  });
});

describe('SC-9 — PLAN_DETAIL_TAB_IDS lists only the tabs the details panel keeps', () => {
  // SC-9: plan/spec/edit moved to Files mode; plain/summary/revisions remain.
  it('SC-9: has no plan, spec or edit and still has plain, summary and revisions', () => {
    const ids = [...PLAN_DETAIL_TAB_IDS] as string[];
    for (const gone of ['plan', 'spec', 'edit']) expect(ids).not.toContain(gone);
    for (const kept of ['plain', 'summary', 'revisions']) expect(ids).toContain(kept);
  });
});
