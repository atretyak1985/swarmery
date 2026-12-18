# Canvas v2 — Screen Parity (ProjectOverview · Analytics · Retro)

**Task-id:** `2026-07-25-canvas-v2-screen-parity`
**Repo:** `swarmery` — `tools/swarmery` (Go daemon + React SPA, `go:embed`)
**Owner:** atretyak · **Started:** 2026-07-25 · **Status:** archived

## Objective

Bring three screens of the control-plane SPA to pixel/functional parity with the
Claude Design **Canvas v2** handoff (`/Volumes/Work/swarmery/Temp/swarmery/project/Canvas v2.dc.html`).
The rest of the app (~24 screens) already matches; these three diverge:

| Screen | Current match | Root cause | Design section |
|---|---|---|---|
| **ProjectOverview** (`web/src/pages/ProjectOverview.tsx`) | ~30% ❌ | It is the **old ProjectDetail body** rehomed (stats grid + component chips + recent sessions). The editorial project home was never built. | `Canvas v2.dc.html:1017-1105` |
| **Analytics** (`web/src/pages/Analytics.tsx`) | ~85% 🟡 | Feature-rich but **reordered**: the `CommandCenter` block (SDLC funnel + Playbooks) sits above the design's hero headline, and the funnel is not in the design's Analytics at all. | `Canvas v2.dc.html:628-767` |
| **Retro** (`web/src/pages/Retro.tsx`) | ~90% ✅ | Nearly complete; only the **editorial lead card** (Fraunces sentence + KPIs) is missing — rendered instead as a plain `HealthStrip`, and placed after the rails rather than first. | `Canvas v2.dc.html:802-931` |

> **Context that shrank the scope:** a stale launchd daemon (built 15:00, HEAD 16:10)
> was serving a pre-first-pass-tile / pre-trajectory-chips build, which is part of
> why Analytics/Retro "looked wrong". `make install` on 2026-07-25 ~16:44 refreshed
> it (daemon PID 70948, health 200). Analytics/Retro work below is genuine design
> divergence that survives the refresh, not staleness.

## Key architecture decisions (grounded in the codebase)

1. **Reuse project-scoped stats endpoints; add only what's missing.** `statsFunnel`,
   `statsProductivity`, `statsAutonomy` (`internal/api/stats_uplift.go:53,196,353`)
   already accept a `project` query param — the Analytics scope path proves it
   (`internal/api/analytics_test.go:431`). ProjectOverview reuses `/api/stats/funnel?project=`
   for "Where work sits" and `/api/stats/overview` (`internal/api/overview.go`,
   route `routes.go:50`) for live state. Only **"This week" deltas** and
   **"Needs attention"** need a new project-scoped aggregate.
2. **One new endpoint, not five.** Add `GET /api/projects/{id}/overview` in a new
   `internal/api/project_overview.go` that returns `{ rightNow, thisWeek (with prev-7d
   deltas), funnel, attention }` in a single call — the page makes one fetch, matching
   the design's single editorial view. Keep `fetchProject` (components) as-is for the
   Capability section.
3. **Delta math is real, not faked.** The design's "This week … vs previous 7 d"
   (`Canvas v2.dc.html:1039-1048`) needs true prev-window comparison. `Analytics.tsx`
   `HeroInsight` currently fakes it (`prevTotal = rangeTotal * 0.78`, line 144) — the
   new endpoint computes both windows server-side so the number is honest.
4. **Analytics reflow is layout-only, no backend.** Reorder existing components to the
   design's flow (controls → hero headline+KPIs → single Productivity card → 4 KPI tiles
   → chart → breakdown/cross-tab → tools). The SDLC-funnel + Playbooks `CommandCenter`
   block is **not** in the design's Analytics — move it out (it belongs on ProjectOverview /
   Command Deck), don't delete the code.
5. **Retro is a two-part polish:** add a Fraunces lead card (`retroLead` + `retroKpis`,
   `Canvas v2.dc.html:816-826`) and move it above `RecommendationsRail`. `HealthStrip`
   (`Retro.tsx:728`) already computes the KPI numbers — restyle, don't recompute.
6. **Design tokens are already ported** (`web/src/index.css` `@theme`). No token work;
   Fraunces = `font-display`, JetBrains Mono = `font-mono`, amber = `text-brand`.

## Phase sequencing

| Phase | Doc | Repo area | Depends on | Parallelizable |
|---|---|---|---|---|
| 1 | `phase-1-project-overview-backend.md` | `internal/api`, `internal/store` | — | with P4 |
| 2 | `phase-2-project-overview-ui.md` | `web/src/pages/ProjectOverview.tsx` | P1 | no |
| 3 | `phase-3-analytics-reflow.md` | `web/src/pages/Analytics.tsx` | — | with P1/P4 |
| 4 | `phase-4-retro-lead-card.md` | `web/src/pages/Retro.tsx` | — | with P1/P3 |

**Critical path:** P1 → P2. P3 and P4 are independent front-end reflows and can run in
parallel with P1 (and each other) in isolated worktrees.

## Cross-cutting risks

- **`make build` embeds the SPA.** Every UI change needs `cd tools/swarmery && make build`
  (runs `tsc --noEmit` + vite) before it is visible; `make install` to see it live.
  Verify with a hard-refresh — stale-binary confusion already cost one round.
- **Coverage floor 70%** (`swarmery-ci.yml`, excludes `web`, `cmd`, `docsfs`). New Go in
  `project_overview.go` needs a `_test.go` sibling or it drags the gate.
- **Scope/archive semantics.** New project endpoint must honor archived-project exclusion
  (see `archive_scope_test.go`) and the `project` scope filter.
- **No fabricated metrics.** Follow the house rule already visible in `Analytics.tsx`
  (labels estimates as `est`, says "runs only" where $ is unknown). "This week" deltas and
  "Needs attention" counts must be real or explicitly `—`.

## Definition of Done

- [ ] `ProjectOverview.tsx` renders the design's sections: header+managed/pack chips,
      editorial hero sentence, "Right now" tiles, "This week" (real deltas), "Where work
      sits" funnel + open-board link, Insights (kept), Capability cards, "Needs attention".
- [ ] `GET /api/projects/{id}/overview` returns real data, archived-safe, with a Go test.
- [ ] Analytics matches the design's section order; the funnel/Playbooks block no longer
      precedes the hero. `tsc --noEmit` clean.
- [ ] Retro shows the Fraunces lead card first; all existing rails intact.
- [ ] `make build` green (tsc + vite), `make test` green (vet + go test, coverage ≥70%).
- [ ] Neutrality scan clean (`bash scripts/scan-flavor.sh`).
- [ ] Visual check against `Canvas v2.dc.html` for all three (hard-refresh on fresh binary).
