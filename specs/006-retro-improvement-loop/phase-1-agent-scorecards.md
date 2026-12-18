# Phase 1 — Agent Scorecards + Friction Board (SQL-only)

- **Repo**: /Volumes/Work/swarmery (module `tools/swarmery`)
- **Branch**: `feat/retro-scorecards` (from fresh `main`)
- **Depends on**: nothing
- **Estimate**: ~1 day

## Objective

New sidebar section `Retro` (`/retro`) built purely on data already in SQLite: a per-agent health scorecard grid, a system-health strip, and a "friction board" (most-denied tools with one-click auto-approve rule creation, top recurring error groups, approval-wait stats). No schema changes.

## Design

### Backend — `internal/api/retro.go` (+ `retro_test.go`)

**Endpoint 1: `GET /api/retro/agents?from=YYYY-MM-DD&to=YYYY-MM-DD&project=<id>`**

Response:

```json
{
  "from": "2026-06-21", "to": "2026-07-21", "approx": false,
  "agents": [{
    "agent": "context-gatherer",
    "runs": 42, "sessions": 30,
    "cost_usd": 1.83, "tokens_out": 91234,
    "errors": 5, "error_rate": 0.119,
    "avg_ms": 41000, "p95_ms": 122000,
    "success_rate": 0.84,
    "prev": { "runs": 38, "error_rate": 0.21, "cost_usd": 2.4 }
  }]
}
```

Data sources (all existing patterns — reuse, don't re-derive):

- `runs` / `avg_ms` / `p95_ms`: events where `type='subagent_start'`, grouped by `json_extract(payload,'$.subagent_type')`, durations exactly as `statsTools` computes per-tool timing (`internal/api/tools.go:75–163`) but filtered to the Agent tool and grouped by subagent type. Follow `breakdownRuns` (`analytics.go:752`) for the grouping key normalization.
- `cost_usd` / `tokens_out`: fold `turns.agent_name` via `agentKey()` — reuse `agentTurnTotals()` (`analytics.go:829`).
- `errors` / `error_rate`: count events with `status='error'` inside sidechain turns of that agent (join `events.turn_id → turns.id` where `turns.agent_name` folds to the agent) divided by `runs`.
- `success_rate`: reuse `agentOutcomeRates()` (`analytics.go:870`).
- `prev`: run the same aggregates for the preceding window of equal length (`from - (to-from+1) … from-1`) — same approach as the Analytics hero "vs prev" delta.
- `approx`: reuse `hasRolledUpDays()` (`analytics.go:395`).

Implementation shape: one exported handler `retroAgents`, private helpers `retroAgentWindow(dr dateRange, pf string, pargs []any) (map[string]*retroAgentRow, error)` called twice (current + prev). Exclude the `"main"` fold key from the grid (orchestrator isn't a subagent) but return it as a separate top-level `"main"` object so the UI can show orchestrator cost in the health strip.

**Endpoint 2: `GET /api/retro/friction?from&to&project=`**

Response:

```json
{
  "denied_tools": [{ "tool": "Bash", "denied": 14, "calls": 210, "has_rule": false }],
  "error_groups": [{ "key": "...", "example": "...", "count": 9, "last_ts": "...", "sessions": ["<uuid>"] }],
  "approvals": { "resolved": 12, "avg_resolve_sec": 340, "wait_total_min": 68, "pending": 2 }
}
```

- `denied_tools`: same query skeleton as `statsTools` denied counting (`tools.go:101–135`), top 10 by `denied` desc, `denied > 0` only. `has_rule` = EXISTS row in `approval_rules` where `enabled=1` and `tool_pattern` equals the tool name or starts with `tool + "("`.
- `error_groups`: reuse the grouping loop from `statsErrors` (`errors.go:116`) — extract it into a shared package-level helper `errorGroups(dr dateRange, pf string, pargs []any, limit int)` used by both handlers rather than copy-pasting.
- `approvals`: reuse the permission-request span computation from `statsDurations` (`internal/api/durations.go`).

**Routes** (`internal/api/routes.go`, next to the `/api/stats/*` block at :49–57):

```go
mux.HandleFunc("GET /api/retro/agents", h.retroAgents)
mux.HandleFunc("GET /api/retro/friction", h.retroFriction)
```

**Tests** (`internal/api/retro_test.go`): fixture DB seeded the same way `analytics_test.go` does — sessions + turns with `agent_name` set, `subagent_start` events with `payload.subagent_type`, error events, denied tool events, one approval_rules row. Table-driven cases: (a) per-agent aggregation & fold ("core:x" → "x", NULL → "main" excluded from grid), (b) prev-window math, (c) `has_rule` matching both `Bash` and `Bash(*)` patterns, (d) empty range returns empty arrays not nulls.

### Frontend — `web/src/pages/Retro.tsx`

- **Route**: `web/src/main.tsx` — lazy-load exactly like Analytics (`main.tsx:20`): `const Retro = lazy(() => import('./pages/Retro').then(m => ({ default: m.Retro })))`, route path `/retro`.
- **Nav**: `web/src/App.tsx:216` items array, after Analytics: `{ to: '/retro', glyph: '↺', label: 'Retro' }` (also renders in the mobile bottom nav automatically since both maps iterate `items`).
- **Types**: add `RetroAgentsResp`, `RetroAgentRow`, `RetroFrictionResp` to `web/src/api/types.ts` mirroring the JSON above.
- **Page layout** (follow Overview/Analytics idioms — range presets 7/14/30/90d like `Analytics.tsx`, project scope from the existing header scope):
  1. **Health strip** — orchestrator (`main`) cost + total runs + total errors for the range, each with vs-prev arrow.
  2. **Scorecard grid** — one card per agent: name, runs (+prev delta), error_rate (red >0.2, amber >0.1), success_rate, cost_usd, p95 duration. Sort by runs desc. Card click → `/analytics?` is out of scope; plain cards.
  3. **Friction board** — three columns: denied tools table with a `+ rule` button per row (`POST /api/approval-rules` with `{tool_pattern: tool, action: 'approve', note: 'created from Retro friction board'}` — same call Approvals page makes; hide button when `has_rule`), top error groups (reuse the expandable row pattern from Overview's error drill-down), approvals wait stats.
- Loading/error states: follow the `Analytics.tsx` fetch pattern (abortable fetch per range change, skeleton rows).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/retro-scorecards off fresh main. Work only inside tools/swarmery.

Read first:
- tools/swarmery/internal/api/analytics.go (agentKey :115, agentTurnTotals :829, agentOutcomeRates :870, hasRolledUpDays :395, breakdownRuns :752)
- tools/swarmery/internal/api/tools.go (denied/timing aggregation :75–163)
- tools/swarmery/internal/api/errors.go (normalizeErrKey :56, statsErrors :116)
- tools/swarmery/internal/api/durations.go, routes.go, analytics_test.go (fixture seeding pattern)
- tools/swarmery/web/src/main.tsx (:20 lazy route), web/src/App.tsx (:216 nav items), web/src/pages/Analytics.tsx (range controls + fetch pattern), web/src/api/types.ts

Tasks:
1. Create internal/api/retro.go with handlers retroAgents (GET /api/retro/agents) and retroFriction (GET /api/retro/friction) per the JSON contracts in plan/phase-1-agent-scorecards.md. Extract the error-group loop from statsErrors into a shared helper errorGroups(...) and use it from both statsErrors and retroFriction. Register both routes in routes.go.
2. Create internal/api/retro_test.go: fixture-DB table-driven tests covering per-agent aggregation + fold, prev-window, has_rule pattern matching (Bash and Bash(*)), empty-range shape.
3. Add RetroAgentsResp/RetroAgentRow/RetroFrictionResp to web/src/api/types.ts.
4. Create web/src/pages/Retro.tsx (health strip, scorecard grid, friction board with + rule button posting to /api/approval-rules); lazy-register /retro in main.tsx; add { to: '/retro', glyph: '↺', label: 'Retro' } to the items array in App.tsx.
5. Verify: cd tools/swarmery && make test (all green) && cd web && npm run build (tsc clean). Run go test ./internal/api -run TestRetro -v and paste output.

Report back: files changed, test output excerpt, any deviation from the contracts above with rationale. Do NOT touch plugins/**, do NOT add migrations in this phase.
```

## Acceptance criteria

- [ ] `GET /api/retro/agents` returns per-agent rows with runs/cost/error_rate/success_rate/p95 and `prev` block; `main` excluded from `agents`, present top-level
- [ ] `GET /api/retro/friction` returns denied_tools (with correct `has_rule`), error_groups, approvals block
- [ ] `go test ./internal/api -run TestRetro` passes; overall `make test` green; CI coverage ≥ 70%
- [ ] `/retro` page renders all three sections; `+ rule` creates an approval rule and the row flips to `has_rule`
- [ ] `Retro` appears in desktop sidebar and mobile bottom nav; `npm run build` passes with `tsc --noEmit` clean
