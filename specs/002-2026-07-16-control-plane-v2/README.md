# Control Plane v2 — Multi-Project UX, Search, Notifications, Analytics, Insights, Ops

**Started:** 2026-07-16 · **Status:** archived

**Task-id:** 2026-07-16-control-plane-v2
**Repo:** swarmery (`tools/swarmery` — Go + React control plane), branch `worktree-control-plane-v2` (worktree `.claude/worktrees/control-plane-v2`, base `origin/main`)
**Status:** implemented 2026-07-16 — all 6 phases landed, per-phase spec+quality review passed; final whole-branch review pending

## Objective

Close the top product gaps identified in the 2026-07-16 research pass, from the perspective of a developer running multiple Claude Code projects: global project scoping, full-text search over session history, approval/session notifications with auto-approve rules, deeper analytics (cache efficiency, tools, durations, error drill-down), a promotion/drift detector supporting the repo's graduation rule, and operational hygiene (pagination, retention, CSV export, session outcomes).

## Key architecture decisions (grounded in the codebase)

- **FTS5 external-content index** over `turns.text` (`internal/store/migrations/0012_fts.sql`) with content-scoped triggers (`AFTER UPDATE OF text` — `turns.text` has exactly one writer in `internal/ingest/ingest.go`); verified working on `modernc.org/sqlite`. Search endpoint `internal/api/search.go` quotes user terms (FTS injection-safe) and uses escaped `LIKE` for sessions/files/projects.
- **Scope predicate centralized** in `internal/api/scope.go` (`projectScopePredicate` + `scopeFilter`) after review caught 5 inline copies; every stats/analytics/list endpoint accepts `?project=<slug|id>`.
- **Auto-approve rules** (`internal/approvals/rules.go`): deny-by-default pattern engine — exact tool match or `Tool(argGlob)` over a closed arg allow-list (`toolarg.go`); `AskUserQuestion` rejected at parse AND eval; auto-approvals still write audit rows with `resolved_via='rule'` through the existing `resolveLocked` path.
- **Webhook notifier** (`internal/notify`): buffered-channel worker, never blocks ingest; generic/ntfy/telegram templates; wired to the status ticker via `ingest.Config.OnSessionTerminal` (ingest stays decoupled from notify).
- **Retention** (`internal/prune`): single-tx rollup-then-delete driven by one shared `candidateSet` SQL; rollups land in the pre-existing `daily_rollups` table; analytics unions rollups for pruned days (exact for cost/tokens × project grain, `approx: true` elsewhere). VACUUM failure after commit is a warning, not an error.
- **Insights compute layer** (`internal/api/system_insights.go`): 7 fixed queries, no migration; shared SQL fragment consts guarantee summary counts match the full compute byte-for-byte; plugin composite names joined via `g.name = g.plugin_name || ':' || l.name` (matches `sysscan/registry.go`); diffs redacted server-side and truncated at 64 KB.
- **Sessions pagination**: keyset cursor (`started_at DESC, id DESC`, base64url token), envelope `{sessions, nextCursor}`; frontend infinite scroll guarded by a generation counter (`genRef`) against stale in-flight pages.

## Phase sequencing (execution order = migration order)

| # | Phase (plan doc) | Migration | Depends on | Parallelizable |
|---|------------------|-----------|------------|----------------|
| 1 | 02-search-fts | 0012 | — | after 0012 lands, any |
| 2 | 03-notifications | 0013 | — | with 3–6 conceptually |
| 3 | 06-ops-hygiene | 0014 | envelope change before 01 touched Sessions.tsx | |
| 4 | 01-global-project-scope | 0015 | scopeFilter consumed by 5–6 | |
| 5 | 04-analytics-uplift | — | 01 (scope), 06 (rollup union) | |
| 6 | 05-promotion-detector | — | 01 (?level rename in System) | |

Critical path: 06 → 01 → 04 (sessions envelope → scope helper → scoped analytics). Executed sequentially on one branch to avoid conflicts; later plans adapted to earlier drift (documented per-plan in implementer reports).

## Cross-cutting risks

- **Migration order is append-only** (0012–0015); executing plans out of this order on a fresh clone is fine (runner tolerates gaps) but never renumber.
- **`Bash(git *)` auto-approve patterns are prefix matches** — `git status && rm -rf /` matches; mitigated by mandatory audit rows + documented in migration SQL, rules.go and the UI help text.
- **Prune retention < 14d** would null prev-week cost in `/api/projects/health` while Analytics still shows it from rollups (documented in `project_health.go` header).
- **System page URL param rename** `?scope=` → `?level=` silently breaks old bookmarks (release-note item).

## Definition of Done

- [x] All 6 plans implemented task-by-task (TDD; one conventional commit per task)
- [x] Per-plan spec-compliance review ✅ ×6
- [x] Per-plan code-quality review with fix loop → approved ×6 (fix commits: 04225c2, 686b953, 04d5b76, 600134f, 32d2bcf, 4de41eb)
- [x] `go vet ./...` + `go test ./...` green; `tsc --noEmit` + `npm run build` clean at every gate
- [ ] Final whole-branch review
- [ ] Full suite final run + branch finish (merge/PR decision)

## Deferred (review-noted, non-blocking)

- CommandPalette: bump `reqSeq` in the empty-query branch (stale-results cosmetic).
- Shared `<Modal>` extraction (4th duplicate shell in ErrorDrilldown); `analytics.go` (1120 lines) split into `analytics_cache.go` etc.; `Analytics.tsx` (1008) panel extraction.
- Insights badge: duplicate-slug overcount asymmetry (projects.slug not UNIQUE); reconnect-reconcile resync for the System badge.
- `/api/projects` fetched uncached by 3 components; candidate for a tiny shared cache.
- Health endpoint could union rollups for `costPrevWeekUsd`.
