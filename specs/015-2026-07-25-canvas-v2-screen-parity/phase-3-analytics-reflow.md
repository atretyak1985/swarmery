# Phase 3 — Analytics reflow to design order

**Repo/branch:** `swarmery` · `feat/analytics-reflow` (worktree — parallel-safe) · **Depends-on:** none · **Estimate:** ~0.5 day

## Objective

Reorder `web/src/pages/Analytics.tsx` to the design's flow (`Canvas v2.dc.html:628-767`).
**Layout-only** — no backend, no new features, no removed features (move code, don't delete).

## The mismatch

Design order (`:628-767`):
`header+range → controls (Metric/By/preset/date) → hero headline card (Fraunces + top
driver/mover + KPI row) → single Productivity card (LOC + language bars) → ccKpis grid (4
tiles) → Export CSV → stacked chart + legend → session KPI cards → Breakdown | Cross-tab →
Tools`.

Current order (`Analytics.tsx:1355-1555`):
`header → controls → **CommandCenter** (SDLC funnel + Productivity + Playbooks + 4 KPI tiles)
→ Export CSV → hero → durations → chart → breakdown|crosstab → tools → FirstPassTile`.

Two problems: (a) the hero headline is buried **below** a large block; (b) the
`CommandCenter`'s **SDLC funnel + Playbooks** are **not in the design's Analytics** — they
belong on ProjectOverview / Command Deck.

## Changes

1. Move `<HeroInsight>` / `<CacheHero>` (`Analytics.tsx:1413-1418`) to render **immediately
   after `<Controls>`** (before anything else).
2. From `CommandCenter` (`Analytics.tsx:423-593`), keep on Analytics only: the **Productivity
   card** and the **4 `TipStatCard` KPIs** (Autonomy / Tasks done / Cost per task / Cache hit).
   Move the **`FunnelBar`** and **Playbooks** blocks out of the Analytics render path (the
   `FunnelBar` component is reused by Phase 2 — leave it exported; just stop rendering it here).
   Simplest: split `CommandCenter` into `<ProductivityAndKpis>` (kept) and drop the funnel/
   playbooks from Analytics.
3. Resulting Analytics order: controls → hero → Productivity card → 4 KPIs → Export CSV →
   chart+legend → session/duration cards → Breakdown|Cross-tab → Tools → FirstPassTile.
   (`FirstPassTile` is a v2 addition with no design slot — keep it last; it's fine.)
4. Do **not** touch `HeroInsight`'s fake-delta internals in this phase (Phase 1 fixes the
   real delta source for ProjectOverview; Analytics hero delta stays as-is unless trivial).

## Agent prompt (copy-paste)

> Repo: `/Volumes/Work/swarmery/tools/swarmery`, branch `feat/analytics-reflow`.
> **Read first:** `Temp/swarmery/project/Canvas v2.dc.html:628-767` (target order),
> `web/src/pages/Analytics.tsx` (esp. the `Analytics()` render `:1355-1555` and
> `CommandCenter` `:423-593`).
> **Tasks:**
> 1. Render `HeroInsight`/`CacheHero` right after `Controls`.
> 2. Stop rendering the SDLC `FunnelBar` and Playbooks inside Analytics; keep only the
>    Productivity card + 4 `TipStatCard` KPIs. Keep `FunnelBar` exported (Phase 2 reuses it).
> 3. Match the design's section order exactly (list above).
> 4. No backend calls added/removed beyond what the kept components already fetch; if the
>    funnel/playbooks fetches are now unused on this page, drop those calls to avoid dead requests.
> **Verify:** `cd web && npm run build` (`tsc --noEmit` must pass) → `cd .. && make build`.
> Hard-refresh Analytics; confirm hero headline is the first card under the controls and no
> SDLC funnel appears. Check light mode.
> **Report back:** the final render order and `tsc` result.

## Acceptance criteria

- [ ] Hero headline card is the first element under the controls.
- [ ] No SDLC funnel / Playbooks block on Analytics; Productivity + 4 KPIs retained.
- [ ] All existing panels (chart, legend, breakdown, cross-tab, tools, first-pass) still work.
- [ ] No dead network requests; `tsc --noEmit` clean; `make build` green.
