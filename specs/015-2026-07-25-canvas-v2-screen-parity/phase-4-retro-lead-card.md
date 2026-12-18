# Phase 4 — Retro editorial lead card

**Repo/branch:** `swarmery` · `feat/retro-lead-card` (worktree — parallel-safe) · **Depends-on:** none · **Estimate:** ~0.25 day

## Objective

Add the design's **editorial lead card** to Retro (`Canvas v2.dc.html:816-826`) and place it
first, above `RecommendationsRail`. Everything else in Retro already matches the design.

## The gap

Design lead card (`:816-826`): a bordered card with a **Fraunces headline** (`retroLead`,
e.g. "Your agents shipped 12 tasks — 3 needed a human rescue.") + a one-line sub
(`retroLeadSub`) on the left, and a **KPI cluster** on the right (`retroKpis`: label +
Fraunces value + colored delta arrow + sub).

Current Retro renders `<HealthStrip>` (`Retro.tsx:728`) — plain `StatCard`s with delta
arrows, and it sits **after** `RecommendationsRail` + `ProposalsRail` (`Retro.tsx:1236-1254`).
`HealthStrip` already computes every number the lead card needs (runs, success, err, cost,
deltas from `RetroAgentsResp`).

## Changes

1. Add a `RetroLeadCard` component: left = Fraunces headline synthesized from
   `RetroAgentsResp` (e.g. total runs + rescued/failed count) + sub; right = the same KPIs
   `HealthStrip` shows, restyled to the design's cluster (`font-display` value + delta arrow).
   Reuse `HealthStrip`'s existing derivations — extract the KPI math into a shared helper or
   have `RetroLeadCard` wrap it; do not recompute independently.
2. Render `RetroLeadCard` **immediately after `RangeControls`** (before `RecommendationsRail`),
   matching the design. Keep `RecommendationsRail`, `ProposalsRail`, scorecards, lessons,
   estimation, friction exactly as-is.
3. Decide `HealthStrip`'s fate: either fold it into `RetroLeadCard`'s KPI cluster (preferred —
   avoids duplicate KPI rows) or keep it and make the lead card headline-only. Preferred: the
   lead card subsumes the strip.
4. Tokens only: Fraunces = `font-display`, mono = `font-mono`, amber = `text-brand`,
   green = `text-green`, red = `text-red`.

## Agent prompt (copy-paste)

> Repo: `/Volumes/Work/swarmery/tools/swarmery`, branch `feat/retro-lead-card`.
> **Read first:** `Temp/swarmery/project/Canvas v2.dc.html:816-826` (lead card target),
> `web/src/pages/Retro.tsx` (esp. `HealthStrip` `:728`, `StatCard` `:705`, and the render
> `:1210-1254`), `web/src/index.css` tokens.
> **Tasks:**
> 1. Build `RetroLeadCard` from `RetroAgentsResp`: Fraunces headline + sub on the left, KPI
>    cluster on the right (reuse `HealthStrip`'s KPI math — extract a helper, don't duplicate).
> 2. Render it right after `RangeControls`, before `RecommendationsRail`.
> 3. Fold `HealthStrip` into the lead card (remove the separate strip) so KPIs aren't shown twice.
> 4. Leave all other Retro sections untouched.
> **Verify:** `cd web && npm run build` (`tsc --noEmit`) → `cd .. && make build`. Hard-refresh
> Retro; confirm the Fraunces lead card is first and KPIs aren't duplicated. Check light mode.
> **Report back:** the headline copy chosen + `tsc` result.

## Acceptance criteria

- [ ] Fraunces lead card renders first (after range controls), before the rails.
- [ ] KPI numbers match what `HealthStrip` showed; not duplicated.
- [ ] All existing Retro rails/sections intact and functional.
- [ ] Tokens only; light mode legible; `tsc --noEmit` clean; `make build` green.
