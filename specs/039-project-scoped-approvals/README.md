# Plan — Project-scoped approvals in the fleet sidebar

**Started:** 2026-08-10 · **Status:** archived

task-id: `2026-08-10-project-scoped-approvals`

## Objective

Today pending permission approvals are visible only on the fleet `/approvals` page,
as one global, unscoped count. Add project-scoped visibility to the **fleet sidebar**
(`tools/swarmery/web/src/App.tsx`): a badge/count for the currently selected project
plus an expandable, actionable (approve/deny) list of that project's pending
approvals, live-updating over the existing shared WebSocket.

Repo: `/Volumes/Work/swarmery-wt-approvals` (worktree, branch `feat/project-scoped-approvals`
off `main` @ `d33072b`). Code under `tools/swarmery/`. Baseline `go build ./...` and
`cd web && npm run build` both exit 0.

## Architecture decisions (grounded in the codebase)

1. **Backend filter lives entirely inside `listApprovals`** (`internal/api/approvals.go:283-324`) as a local query string with an unconditional `INNER JOIN sessions s … JOIN projects p …` plus `scopeFilter(r)` (`internal/api/scope.go`). `permissionRequestSelect`/`scanPermissionRequest`/`permissionRequestByID` (`approvals.go:52-73`) are **never** touched — they also back the resolve response and both WS broadcast frames (`internal/api/ws.go:160-170`).
2. **No DTO change.** `permissionRequestDTO`/`PermissionRequest` are frozen by `internal/api/ws_test.go:53-58,349-364`'s golden key-set test; this exact addition (`projectId`) was proposed and DEFERRED at `web/CONTRACT-REQUESTS.md:150-191`. The sidebar resolves `sessionId → project` client-side instead (decision 4).
3. **`p.archived = 0` is deliberately NOT applied** (unlike `stats.go:96-97`) — a pending approval blocks a live agent even in an archived project; hiding it would strand it.
4. **Live updates resolve project membership client-side.** `PermissionRequest` carries only `sessionId`; `pages/Approvals.tsx:515-522,600-605,643-644` already does this inline via a lazy `/api/sessions` join. Phase 2 extracts it into `web/src/lib/sessionProjects.ts` (`useSessionProjectIndex`) so the sidebar and `Approvals.tsx` share one implementation.
5. **Sidebar section is additive, never a filter.** Per the invariant at `pages/Overview.tsx:1008` ("a pending approval must never be invisible"), the panel renders only when a project is selected, alongside the existing unscoped nav badge (unchanged), with a "N more in other projects →" link to `/approvals`.
6. **Insertion point:** `App.tsx`'s desktop `<nav>`, as a sibling after `sections.filter().map()` closes (`:323`) and before the `bottomItems` div (`:325`) — desktop-only by construction (mobile's flat `NavItem[]` array is untouched).
7. **`useScope().scope` passes verbatim to `?project=`** (REST); WS row filtering compares against `scopeProject.slug` (`lib/scope.tsx:33-40` contract) — deliberately different values, must not be conflated.
8. **Project-workspace rail (`/p/:slug`) is out of scope for the core feature** (D11) — Phase 5 adds it as an independently droppable phase reusing `Approvals` unchanged (it self-scopes via `useScope()`, which `ProjectContext` drives from `:slug`).

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Backend `?project=` filter + Go test | `phase-1-backend-scope-filter.md` | — |
| 2 | Frontend API layer + shared session→project hook | `phase-2-api-layer-shared-hook.md` | 1 |
| 3 | Sidebar UI — scoped badge + expandable list (read-only) | `phase-3-sidebar-ui.md` | 2 |
| 4 | Sidebar inline approve/deny actions | `phase-4-sidebar-actions.md` | 3 |
| 5 | Project-workspace rail (optional, droppable) | `phase-5-project-rail-optional.md` | — |

## Critical path

Phase 1 → Phase 2 → Phase 3 → Phase 4 (sequential; Phase 4 depends on the component
Phase 3 creates). Phase 5 has no dependency on the others — reuses `Approvals.tsx`
unchanged — and may run in parallel or be dropped entirely.

Estimated critical path: 2h + 2.5h + 3h + 2.5h = **~10h** (MEDIUM confidence — each
phase estimate is an analogous-task guess against similarly-sized `scopeFilter`
additions and sidebar components already in this codebase; see each phase doc for
its own basis/confidence).

## Cross-cutting risks

> Reviewed by tech-lead Phase 3.6 pre-mortem — see `../phases/03.6-premortem.md`.
> Two iterations were applied to this plan (R3 rate-limit in `phase-3`, R4 live-seam check
> assigned to Phase 5). R1 was retired on measured evidence.

- **R1 — INNER JOIN correctness. RETIRED (VERIFIED).** Measured on the live 221-row DB: `orphan_no_session=0`, `sessions_null_project=0`, `orphan_no_project=0`, `inner_join_survivors=221=total`. The JOIN is lossless. Phase 1's test locks it in.
- **R2 — WS session→project resolution races.** A brand-new session's first `permission_requested` can arrive before `/api/sessions` has it. Phase 3 falls back to a refetch (never a silent drop) — see its Implementation Details.
- **R3 — Unknown-session refetch storm (pre-mortem).** `/api/sessions` returns only the newest 100 of ~1400 sessions, so approvals on older sessions are permanently unresolvable and would re-fire 2 requests per WS frame. Phase 3's miss path is rate-limited to once per `MISS_COOLDOWN_MS`.
- **R4 — Live integration seam (pre-mortem).** Mock mode bypasses Go; the Go test renders no UI. Phase 5 must seed pending rows via the hook endpoint and verify browser → daemon → JOIN → panel end-to-end, then clean up. `pending_now` on the live DB is 0, so this cannot be observed by accident.
- **R3 — No test safety net on `App.tsx` nav.** 7 web test files exist, none touch nav arrays. Browser verification via the copy-paste prompts carries the correctness weight for Phases 3-4.
- **R4 — `exactOptionalPropertyTypes`.** Every new optional prop in Phases 2-4 must be typed `T | undefined`, not bare `T?`, per `web/tsconfig.json`.
- **R5 — Coverage floor.** Repo-wide `go test ./...` cannot run locally (`planrun.TestHealStale` hangs); Phase 1 verifies with the scoped command list only.

## Definition of Done

- `GET /api/approvals?project=<slug|id|name>` filters to that project's approvals;
  unscoped calls (`Overview.tsx`, `internal/console/httpclient.go:49`) are unaffected.
- Fleet sidebar shows a scoped pending-approvals section only when a project is
  selected, with a live count, expandable list, inline approve/deny, and a link to
  the rest when other projects have pending rows.
- `go build ./...`, `go test ./internal/api ./internal/approvals ./internal/store`,
  `go test -cover ./internal/api` (≥70%), `cd web && npm run build` (incl.
  `tsc --noEmit`) all pass on every phase.
- No change to `permissionRequestDTO`, `PermissionRequest`, `docs/ws-protocol.md`,
  or `docs/hooks-protocol.md`.

## Progress checklist

- [x] Phase 1 — Backend `?project=` filter + Go test — `e2a4e45`
- [x] Phase 2 — Frontend API layer + shared session→project hook — `c5d69ee`
- [x] Phase 3 — Sidebar UI (read-only) — `2278d8e`
- [x] Phase 4 — Sidebar inline actions — `7c9f788`
- [ ] Phase 5 — Project-workspace rail (optional, droppable — not started)

Phase 5 stays unticked deliberately: it was scoped as independently droppable and was not
executed. Ticking it to "close out" the plan would misreport shipped scope.

## Quality gates

- Every phase: verification commands in its Copy-paste Agent Prompt must pass
  before its Acceptance Criteria are ticked.
- `tech-lead` Phase 3.6 pre-mortem reviews this plan before Phase 4 execution begins.
- Never run unscoped `go test ./...` or `make test` (pre-existing hang).
