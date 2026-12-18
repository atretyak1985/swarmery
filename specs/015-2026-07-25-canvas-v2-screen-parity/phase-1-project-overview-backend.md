# Phase 1 — ProjectOverview backend aggregate

**Repo/branch:** `swarmery` · `feat/project-overview-parity` (worktree ok) · **Depends-on:** none · **Estimate:** ~0.5 day

## Objective

Add a single project-scoped endpoint that feeds the redesigned ProjectOverview
(`Canvas v2.dc.html:1017-1105`) the data it needs that current endpoints don't
already serve: **live "Right now" state**, **"This week" metrics with real prev-7d
deltas**, and **"Needs attention"** items. Reuse existing endpoints for the funnel and
components — do not duplicate them.

## Design

New file `internal/api/project_overview.go`, route in `internal/api/routes.go`
(next to the other `GET /api/projects/{id}/…` handlers, ~line 30):

```go
mux.HandleFunc("GET /api/projects/{id}/overview", h.projectOverview)
```

Response shape (JSON, camelCase to match `web/src/api/types.ts` conventions):

```jsonc
{
  "rightNow":  [ { "label": "running", "value": 2, "sub": "sessions", "tone": "green" }, … ],  // live counts
  "thisWeek":  [ { "label": "tasks shipped", "value": "4", "delta": "+2", "deltaTone": "green", "sub": "vs prev 7d" }, … ],
  "attention": [ { "text": "3 sessions blocked on approval > 1h", "action": "Review", "href": "/approvals", "tone": "amber" }, … ]
}
```

Data sources (all already exist — read them, don't reinvent):
- **rightNow**: session states for the project — mirror `internal/api/overview.go` /
  `statsOverview` logic, filtered by project id. Running / blocked-on-approval / done-today.
- **thisWeek**: two windows `[to-6d, to]` and `[to-13d, to-7d]`; per metric compute
  current, previous, and delta. Metrics: tasks shipped (board done in range — see
  `statsFunnel` `doneInRange`, `stats_uplift.go:353`), cost (sum priced turns for
  project — see `mergeProjectRollups`, `analytics.go:685`), sessions, approvals asked.
- **attention**: derive from existing signals — blocked approvals (`approvals.go`),
  failing/paused board tasks (`tasks_board.go`), denied tools (`retro.go` friction).
  Empty array is valid (renders nothing).

Honor archived-project exclusion (pattern in `archive_scope_test.go`) and return 404 for
unknown id (match `getProject`).

## Agent prompt (copy-paste)

> Repo: `/Volumes/Work/swarmery/tools/swarmery`, branch `feat/project-overview-parity`.
> **Read first:** `internal/api/routes.go` (route table), `internal/api/overview.go`
> (`statsOverview`), `internal/api/stats_uplift.go:353` (`statsFunnel`, `doneInRange`),
> `internal/api/analytics.go:685` (`mergeProjectRollups`), `internal/api/project_health.go`
> (`getProject`/`projectsHealth` handler shape), `internal/api/archive_scope_test.go`
> (archived exclusion pattern).
> **Tasks:**
> 1. Create `internal/api/project_overview.go` with `func (h *Handler) projectOverview(w, r)`
>    returning the `{rightNow, thisWeek, attention}` shape above. Reuse existing store
>    queries; add store methods only if no equivalent exists.
> 2. Register `GET /api/projects/{id}/overview` in `routes.go`.
> 3. Compute `thisWeek` deltas as real current-vs-previous 7-day windows (no `*0.78` fakes).
> 4. Add `internal/api/project_overview_test.go`: seed a project with sessions + board
>    tasks, assert rightNow counts, a non-zero delta, archived exclusion, and 404 for
>    unknown id.
> **Verify:** `cd /Volumes/Work/swarmery/tools/swarmery && make test` (vet + go test, must
> stay ≥70% coverage) and `go test ./internal/api -run ProjectOverview -v`.
> **Report back:** the endpoint path, the JSON shape actually returned, and coverage delta.

## Acceptance criteria

- [x] `GET /api/projects/{id}/overview` returns `rightNow`, `thisWeek` (with real deltas),
      `attention`.
- [x] Archived projects excluded; unknown id → 404.
- [x] `internal/api/project_overview_test.go` covers happy path + archived + 404.
- [x] `make test` green, coverage ≥ 70% (api package: 77.8%; pre-existing failures in toolproc + usage_test unrelated to this change).
- [x] No fabricated numbers — a metric with no data serializes as `—`/null, not a guess.

## Completion Report

Status: [x] Done
Completed by: @implementation-agent
Date: 2026-07-25
Changes made:
- `tools/swarmery/internal/api/project_overview.go`: new handler + DTOs (overviewTile, weekMetric, attentionItem, projectOverviewDTO); 3 rightNow tiles (running/awaiting approval/done today), 4 thisWeek metrics (tasks shipped/sessions/cost/approvals asked) with real current-vs-prev 7d deltas, 3 attention signal types (stale approvals/paused tasks/failed tasks).
- `tools/swarmery/internal/api/routes.go`: registered `GET /api/projects/{id}/overview` next to the other `{id}` project sub-routes.
- `tools/swarmery/internal/api/project_overview_test.go`: 4 test cases (happy path counts + delta assertions, archived 404, unknown-id 404, paused-task attention item).
Issues / deviations:
- Branch: worktree was on `worktree-agent-adff0240778688a3f`; cherry-picked to `feat/project-overview-parity` in the main checkout.
- Pre-existing test failures (not introduced by this change): `TestUsageHTTP` (internal/api), `TestStartParsesDashboardURL` / `TestStartParsesDashboardURLHostname` (internal/toolproc) — confirmed pre-existing by stash-test on base HEAD.
Next step ready: Yes — Phase 2 (ProjectOverview UI) can now consume `GET /api/projects/{id}/overview`.
