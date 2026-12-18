# Phase 5 — Group sessions by the plan that spawned them

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery` + `tools/swarmery/web`) |
| **Branch** | `feat/sessions-grouped-by-plan` |
| **Depends on** | — |
| **Estimate** | 4–6 h |

## Objective

On the Sessions page, sessions spawned by a plan run appear under that plan, so an
operator can see a plan's whole fan-out (controller → phase runs → subagents) as one unit
instead of a flat list of near-identical prompt previews.

## Background (verified 2026-07-29)

The Sessions page currently renders a flat, newest-first list. Several rows differ only by
a truncated prompt (`You are executing ONE phase of an approved implementation plan…`),
which makes it impossible to tell which plan they belong to.

The grouping key already exists and is already populated. `sessions.git_branch` holds the
run branch for every headless run:

```
uuid      git_branch        cwd                                              status
cf3e521c  swarm/phase-1280  …/worktrees/-Volumes-Work-swarmery/phase-1280    idle
6d49ac55  swarm/phase-1279  …/worktrees/-Volumes-Work-swarmery/phase-1279    completed
c1337e69  swarm/plan-71     …/worktrees/-Volumes-Work-swarmery/plan-71       completed
a44395f7  swarm/plan-72     …/worktrees/-Volumes-Work-swarmery/plan-72       completed
```

The naming is deterministic and owned by the daemon:
`planrun/service.go:241` builds `"plan-" + taskID`, `phaserun/service.go:225` builds
`"phase-" + phaseID`, and both are prefixed `swarm/` by `worktree.branchName`
(`worktree.go:96`). So:

- `swarm/plan-<n>` → `n` is `epic_phases.workspace_task_id` (the workspace task holding the plan);
- `swarm/phase-<n>` → `n` is `epic_phases.id`, from which `workspace_task_id` is one join.

No new column and no new ingest path is required. `sessions.parent_uuid` exists but is
NULL in practice (the schema comment says *"no observed JSONL source"*), so it must not be
used as the grouping key.

**Ordering note:** Phase 1 of this plan introduces `epic_phases.run_branch`. If Phase 1
lands first, prefer joining on `run_branch` rather than reconstructing `'swarm/phase-' || id`,
because a re-index can move the row id. If Phase 1 has not landed, the reconstruction is
correct for current data — implement it behind one helper so the switch is a one-line change.

## Design

### 5.1 API: resolve the owning plan per session

`h.listSessions` lives at `internal/api/handlers.go:502`. Extend the session DTO with an
optional group descriptor:

```go
// nil for an ordinary interactive session.
type sessionPlanDTO struct {
    TaskID    int64  `json:"taskId"`     // workspace task holding the plan
    Title     string `json:"title"`      // plan title, for the group header
    PhaseID   *int64 `json:"phaseId"`    // set when this session ran ONE phase
    PhaseSeq  *int   `json:"phaseSeq"`
    PhaseName *string `json:"phaseName"`
    Role      string `json:"role"`       // "controller" | "phase"
}
```

Resolve it in SQL, not per-row in Go — the list endpoint is on the hot path. Two
`LEFT JOIN`s keyed off `sessions.git_branch`: one for the `swarm/plan-<taskId>` form
against the workspace task, one for the `swarm/phase-<phaseId>` form against `epic_phases`
(then to its task). Sessions whose `git_branch` is NULL or outside `swarm/` get `null`.

Guard the integer parse: `swarm/plan-abc` must yield `null`, not an error.

### 5.2 API: subagent sessions

Subagent transcripts are ingested from
`…/worktrees/<projectSlug>-plan-71/<uuid>/subagents/agent-*.jsonl`, so their `cwd` sits
under the run's worktree even when `git_branch` is unset. Add a fallback: when
`git_branch` yields no group, derive the branch from the last path segment of `cwd`
matching `(plan|phase)-<digits>`. Implement it as one helper shared with 5.1 and cover
both inputs with tests.

### 5.3 Web: grouped rendering

`web/src/pages/Sessions.tsx` owns the list; the DTO types live in `web/src/api/types.ts`
and the fetch helper in `web/src/api.ts`.

- Add a **Group by plan** toggle, defaulting **on** when at least one session in the
  current result set has a plan group; otherwise the list stays flat.
- Grouped view: one collapsible header per plan — plan title, a link to
  `/p/<project>/plans` anchored at that plan, and a count of sessions by status
  (`active` / `idle` / `done`), reusing the existing status vocabulary at the top of the page.
- Inside a group, order controller first, then phase sessions by `phaseSeq`, then the rest
  by start time descending. Label each row with `#<phaseSeq> <phaseName>` instead of the
  truncated prompt when the group descriptor supplies them — that is the whole point of
  the phase.
- Ungrouped sessions collect under a final **Other sessions** section; never hide them.

Keep the existing filter chips (`active`, `waiting`, `idle`, `done`, `killed`) working in
both views — filtering happens before grouping.

## Agent prompt (copy-paste)

> You are implementing Phase 5 of the plan at
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/29/plan-run-recovery-and-phase-status/plan/`.
> This phase is independent of the others and may be implemented at any time. If Phase 1
> of this plan is already merged, read its `run_branch` column note in the Background
> section and join on that column instead of reconstructing the branch name.
>
> Repo: `/Volumes/Work/swarmery`. Branch `feat/sessions-grouped-by-plan` off `dev`.
>
> **Read first:**
> - `plan/phase-5-group-sessions-by-plan.md` (this doc)
> - `tools/swarmery/internal/api/handlers.go` around line 502 (`listSessions`) and the
>   session DTO it builds
> - `tools/swarmery/internal/api/sessions_page_test.go` and `sessions_agg_test.go` for the
>   established test idiom
> - `tools/swarmery/internal/planrun/service.go` line 241 and
>   `internal/phaserun/service.go` line 225 (branch naming), `internal/worktree/worktree.go`
>   line 96 (`branchName`)
> - `tools/swarmery/web/src/pages/Sessions.tsx`, `web/src/api.ts`, `web/src/api/types.ts`
> - Confirm the live shape yourself before coding:
>   `sqlite3 -readonly ~/.swarmery/swarmery.db "select session_uuid,git_branch,cwd from sessions where git_branch like 'swarm/%' limit 10;"`
>
> **Tasks**
> 1. Extend the session DTO with the optional plan-group descriptor from the Design section.
> 2. Resolve it in the `listSessions` query with LEFT JOINs on `sessions.git_branch`, for
>    both `swarm/plan-<id>` and `swarm/phase-<id>` forms. A non-numeric suffix yields null,
>    not an error.
> 3. Add the `cwd`-based fallback for subagent sessions, as one helper shared with task 2.
> 4. Go tests: a plan-controller session groups to its plan; a phase session groups to the
>    same plan and carries `phaseSeq`/`phaseName`; a subagent session under the run's
>    worktree groups via the `cwd` fallback; an interactive session gets `null`;
>    `swarm/plan-abc` gets `null`.
> 5. `web/src/api/types.ts` + `api.ts`: type the new field.
> 6. `Sessions.tsx`: the Group-by-plan toggle, group headers, in-group ordering, the
>    `#<seq> <name>` row label, and the **Other sessions** section — as specified above.
>    Filters apply before grouping.
>
> **Verification**
> ```bash
> cd /Volumes/Work/swarmery/tools/swarmery
> go vet ./... && go test ./...
> go test ./internal/api -run Session -v
> cd web && npm run build
> ```
> Then, after `make install`, open `http://localhost:7777/sessions` and confirm the plan-72
> and plan-71 runs group under their plans.
>
> **Report back**: the final SQL for the group resolution, the DTO JSON shape, the test
> names, and both verification summaries. Do not add a column to `sessions` — if you
> conclude one is unavoidable, stop and report why instead of adding it.

## Acceptance criteria

- [x] The session DTO carries an optional plan-group descriptor with `taskId`, `title`,
      `role`, and — for phase sessions — `phaseId`, `phaseSeq`, `phaseName`.
- [x] The group is resolved inside the `listSessions` query (no per-row follow-up query).
- [x] Both `swarm/plan-<id>` and `swarm/phase-<id>` forms resolve; a non-numeric suffix
      yields `null` rather than an error.
- [x] Subagent sessions group via the shared `cwd` fallback.
- [x] No column added to the `sessions` table; `parent_uuid` is not used as the key.
- [x] The five Go test cases listed in the prompt exist and pass.
- [x] Sessions page has a Group-by-plan toggle, on by default when any session in the
      result set has a group.
- [x] Grouped view: controller first, then phases by `phaseSeq`, then the rest by start
      time descending; rows show `#<seq> <name>` when available.
- [x] Ungrouped sessions appear under **Other sessions**; none are hidden.
- [x] Status filters apply before grouping and work in both views.
- [x] `go vet ./... && go test ./...` passes; `cd web && npm run build` passes.
