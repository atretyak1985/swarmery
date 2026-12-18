# Phase 2 — ProjectOverview UI rebuild

**Repo/branch:** `swarmery` · `feat/project-overview-parity` · **Depends-on:** Phase 1 · **Estimate:** ~1 day

## Objective

Rebuild `web/src/pages/ProjectOverview.tsx` to match the design's editorial project
home (`Canvas v2.dc.html:1017-1105`), replacing the rehomed old-ProjectDetail body.

## Design — section-by-section (design line → build)

1. **Header** (`:1020-1026`) — Fraunces name + `managed` chip + pack chips + `Actions ▾`
   + path line with last-activity. **Keep** current header (`ProjectName`, `PluginBadge`,
   pack chips, `ProjectActions` at `ProjectOverview.tsx:207-233`) — it already matches.
2. **Hero sentence** (`:1027`) — Fraunces 26px editorial line, e.g. "Shipped **4 tasks**
   this week — and asked you **19 times** to do it." Build from `thisWeek` (tasks shipped)
   + approvals-asked. `font-display text-[26px]`, amber/green spans via `text-brand`/`text-green`.
3. **"Right now"** (`:1029-1037`) — section rule + grid of live tiles from `rightNow`
   (dot + label + value + sub). `grid-cols-[repeat(auto-fit,minmax(150px,1fr))]`.
4. **"This week"** (`:1039-1048`) — grid of tiles from `thisWeek`: value + colored delta
   + sub. Delta color from `deltaTone`.
5. **"Where work sits"** (`:1050-1062`) — funnel bars + stall note + `open board →` link.
   Reuse `/api/stats/funnel?project={slug}` (the `FunnelBar` shape already exists in
   `Analytics.tsx:354`; extract/share it). Link to `/p/{slug}/board`.
6. **Insights** (`:1064-1075`) — **keep** existing `InsightsCard` (`ProjectOverview.tsx:79-171`)
   verbatim; it already matches, incl. `all recommendations in Retro →`.
7. **Capability** (`:1077-1093`) — cards per component category (agents/skills/commands/hooks)
   with a scrollable item list + count/metric. Replace the flat `ComponentList` chips
   (`ProjectOverview.tsx:31-54`) — same data (`components` from `fetchProject`), card layout.
8. **"Needs attention"** (`:1095-1104`) — rows from `attention` (dot + text + action button
   linking to `href`).

Fetch: one `fetchProjectOverview(slug)` (new, add to `web/src/api/index.ts` + a type in
`web/src/api/types.ts`) for §2-4,8; keep `fetchProject` for §1,7; funnel via existing
`fetchFunnel({project: slug})`. Telemetry-only projects (no plugin) still hide Capability
(current `managed` guard, `ProjectOverview.tsx:203,248`).

## Agent prompt (copy-paste)

> Repo: `/Volumes/Work/swarmery/tools/swarmery`, branch `feat/project-overview-parity`
> (Phase 1 endpoint merged). **Read first:** `Temp/swarmery/project/Canvas v2.dc.html:1017-1105`
> (the target — read the inline styles for exact sizes/colors), current
> `web/src/pages/ProjectOverview.tsx` (keep header + `InsightsCard`), `web/src/pages/Analytics.tsx:354`
> (`FunnelBar` to reuse), `web/src/api/index.ts` + `types.ts` (fetch + type conventions),
> `web/src/index.css` (`@theme` tokens: `font-display`, `font-mono`, `text-brand`, `text-green`).
> **Tasks:**
> 1. Add `fetchProjectOverview(slug)` + response type mirroring Phase 1's JSON.
> 2. Rebuild `ProjectOverview.tsx` with sections 2-8 above, keeping header + InsightsCard.
> 3. Extract `FunnelBar` to a shared component (or import) so Analytics + ProjectOverview
>    share it; drive it from `fetchFunnel({project: slug})`.
> 4. Use only design tokens (no hex literals) — Fraunces = `font-display`, mono = `font-mono`.
> **Verify:** `cd tools/swarmery && cd web && npm run build` (must pass `tsc --noEmit`),
> then `cd .. && make build`. Load `http://127.0.0.1:7777`, open a managed project, hard-refresh,
> and compare against the design section for each block. Also check a telemetry-only project
> (Capability hidden) and light mode (`data-mode='light'`).
> **Report back:** screenshot-free written diff vs design per section, and `tsc` result.

## Acceptance criteria

- [x] All 8 sections render; header + Insights unchanged in behavior.
- [ ] Hero sentence + "This week" show **real** numbers/deltas from Phase 1.
- [ ] "Where work sits" funnel is project-scoped and links to the board.
- [ ] Capability is cards (not chips); telemetry-only projects hide it.
- [ ] No hex literals — tokens only; light mode legible.
- [ ] `tsc --noEmit` clean; `make build` green.
