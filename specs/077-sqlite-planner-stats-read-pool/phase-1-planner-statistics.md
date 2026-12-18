# Phase 1: Planner statistics (`PRAGMA optimize`)

- **Repo:** `/Volumes/Work/swarmery` → worktree `/Volumes/Work/swarmery-wt/sqlite-optimize`
- **Branch:** `fix/store-planner-statistics` from `origin/main`
- **Depends on:** —
- **Estimate:** S (2–3 h)

## Objective

Give SQLite's planner statistics (`sqlite_stat1`) so it stops picking low-selectivity indexes, and keep them fresh while the daemon runs.

## Design

`tools/swarmery/internal/store/optimize.go` (new):

```go
package store

import (
	"context"
	"database/sql"
	"fmt"
)

// Optimize refreshes the query planner's statistics. Without sqlite_stat1 the
// planner guesses between indexes and has picked low-selectivity ones
// (idx_events_status_ts over idx_events_session, idx_decisions_question over
// idx_decisions_subject), holding the single connection for seconds per query.
//
// startup=true runs `PRAGMA optimize=0x10002` (0x10000: analyze every table
// that may benefit, not only ones queried by this connection), bounded by
// analysis_limit so a cold run on a large store stays well under a second
// (measured 2026-10-19: full ANALYZE 0.66 s on 1.35 GB; limit=400 0.11 s).
func Optimize(ctx context.Context, db *sql.DB, startup bool) error {
	if _, err := db.ExecContext(ctx, `PRAGMA analysis_limit=400`); err != nil {
		return fmt.Errorf("analysis_limit: %w", err)
	}
	q := `PRAGMA optimize`
	if startup {
		q = `PRAGMA optimize=0x10002`
	}
	if _, err := db.ExecContext(ctx, q); err != nil {
		return fmt.Errorf("optimize: %w", err)
	}
	return nil
}
```

Wiring in `cmdServe` (`tools/swarmery/cmd/swarmery/main.go:1742`), right after `db, err := store.Open(*dbPath)` (`:1833`) and its error check:

```go
optStart := time.Now()
if err := store.Optimize(context.Background(), db, true); err != nil {
	log.Printf("warning: store: optimize on startup: %v", err)
} else {
	log.Printf("store: optimize (startup) %s", time.Since(optStart).Round(time.Millisecond))
}
```

Periodic run: a goroutine on the shutdown context `ctx` (created later in `cmdServe` with `signal.NotifyContext`), every 6 h, calling `store.Optimize(ctx, db, false)` and logging `store: optimize (periodic) <dur>`. Use the same goroutine pattern as `runLandpoll`. Not `time.Ticker` alone: after macOS sleep the ticker doesn't catch up, which is acceptable here.

Do **not** touch `store.Open`, `store.OpenNoMigrate` or `store.Backup`. Do **not** remove the `+col` hints in `internal/decide`.

## Agent prompt

```text
Repo: /Volumes/Work/swarmery. Create a worktree:
  git -C /Volumes/Work/swarmery fetch origin
  git -C /Volumes/Work/swarmery worktree add /Volumes/Work/swarmery-wt/sqlite-optimize -b fix/store-planner-statistics origin/main
Work only in that worktree. One git or exploration command per Bash call.

Read first:
- tools/swarmery/internal/store/store.go (Open, OpenNoMigrate: note the -shm comment)
- tools/swarmery/cmd/swarmery/main.go cmdServe (from line ~1742; store.Open ~1833; runLandpoll usage ~2795)
- tools/swarmery/internal/decide/d2_evidence.go gitActivityQuery and d2.go d2CandidatesQuery (the +col hints, which stay)
- The phase doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/19/sqlite-planner-stats-read-pool/plan/phase-1-planner-statistics.md

Tasks:
1. Check the SQLite version modernc bundles: a test or a scratch program calling `SELECT sqlite_version()`. PRAGMA optimize=0x10002 needs ≥ 3.46. Write the version into the Completion Report. If it's older, use `ANALYZE` with analysis_limit=400 instead of optimize=0x10002 and say so in the report.
2. Add internal/store/optimize.go with Optimize(ctx, db, startup) as in the doc's Design section.
3. Add internal/store/optimize_test.go:
   a. TestOptimizeWritesPlannerStats: store.Open on t.TempDir(), insert ≥ 200 events rows across 20 sessions (most with status='ok'), call Optimize(ctx, db, true), assert `SELECT count(*) FROM sqlite_stat1 WHERE tbl='events'` > 0.
   b. TestOptimizePicksSessionIndexForEvents: on the same seeded DB after Optimize, EXPLAIN QUERY PLAN for
      SELECT payload FROM events WHERE session_id=? AND type='tool_call' AND tool_name='Bash' AND status='ok'
      must contain "idx_events_session". Check that the same test without the Optimize call shows a different index (write the result into the report; don't commit that variant).
4. Wire Optimize into cmdServe: startup call + log line, plus a periodic goroutine every 6 h on the shutdown ctx (see the doc's Design section).
5. Plan diff on a copy of the live store (READ-ONLY to the live store):
   S=<scratchpad>; sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro" "VACUUM INTO '$S/pre.db'"; cp $S/pre.db $S/post.db; sqlite3 $S/post.db "PRAGMA analysis_limit=400; PRAGMA optimize=0x10002;"
   For each hot query (the SQL in api statsOverview/seriesAggregates in internal/api/overview.go, listSessions in internal/api, d2CandidatesQuery(3), gitActivityQuery, all loadD2Facts queries in internal/decide/d2_rules.go), run EXPLAIN QUERY PLAN on pre.db and post.db with real-looking parameters, and time each query on both copies. Table: query | plan pre | plan post | time pre | time post. Any query that got slower than 1.5x pre is a blocker: report it, don't commit.
6. cd tools/swarmery && gofmt -l ./internal/store ./cmd/swarmery (empty) && go vet ./... && go test ./internal/store/ ./internal/decide/
7. make build && make test (use -timeout 30m; it's in the Makefile since #585).
8. Commit (conventional: "fix(store): give the query planner statistics so it stops guessing between indexes"). Do NOT push or open a PR. Report the branch and SHA.

Report back: the SQLite version; the plan-diff table; outputs of steps 6–7 (tail); the commit SHA; deviations.
```

## Acceptance criteria

- [x] The SQLite version bundled by modernc is recorded in the Completion Report, and the choice between `optimize=0x10002` and `ANALYZE` follows from it
- [x] `internal/store/optimize.go` exists; `store.Open`, `OpenNoMigrate` and `Backup` are unchanged (`git diff origin/main -- tools/swarmery/internal/store/store.go` is empty)
- [x] `TestOptimizeWritesPlannerStats` and `TestOptimizePicksSessionIndexForEvents` pass; without the Optimize call, the second test shows an index other than `idx_events_session` (output in the report)
- [x] `cmdServe` calls `store.Optimize(..., true)` after `store.Open` and logs `store: optimize (startup) <dur>`; a periodic goroutine runs every 6 h on the shutdown ctx
- [x] The hot-query plan-diff table (pre/post `ANALYZE` on a copy of the live store) is in the Completion Report; no query got slower than 1.5x
- [x] The `+col` hints in `internal/decide/d2.go` and `d2_evidence.go` are unchanged; their plan tests pass
- [x] `make build` and `make test` exit 0 (tail of output in the report)
- [x] A local commit on `fix/store-planner-statistics`; nothing pushed

## Completion Report

Shipped on `fix/store-planner-statistics` (worktree `/Volumes/Work/swarmery-wt/sqlite-optimize`), two local commits, nothing pushed:

- `d6b1daa0` fix(store): give the query planner statistics: `internal/store/optimize.go` (`Optimize(ctx, db, startup)`: `analysis_limit=400` plus `PRAGMA optimize=0x10002` at startup and plain `PRAGMA optimize` periodically, both on one `db.Conn`); `internal/store/optimize_test.go`; `cmd/swarmery/optimize.go` (`runStoreOptimize`, every 6 h on the shutdown ctx) plus `optimize_test.go`; `cmd/swarmery/main.go` (startup call after `store.migrate`, log `store: optimize (startup) <dur>`).
- `ebc7a462` perf(store): index turns(started_at): `internal/store/migrations/0118_turns_started_at.sql` and `migrate_0118_test.go`.

**SQLite version:** `sqlite_version()` = **3.53.4** (modernc v1.60.1), so `optimize=0x10002` is available and no `ANALYZE` fallback is needed.

**Regression proof of the tests:**
- Without the `Optimize` call: `TestOptimizePicksSessionIndexForEvents` → `plan = "SEARCH events USING INDEX idx_events_status_ts (status=?)"`, the same bad plan as on the live store.
- `TestMigrate0118AddsTurnsStartedAtIndex` without the index: `SCAN p | SEARCH s USING COVERING INDEX idx_sessions_project | SEARCH t USING INDEX sqlite_autoindex_turns_1`, the same regression plan as on the live copy.

**Plan diff:** copies of the live store (1.35 GB, `VACUUM INTO`); `pre` = no statistics, `post` = after `optimize=0x10002` (0.92 s, 132 rows in `sqlite_stat1`), `idx` = post + migration 0118 (index built in 4.1 s, +4.7 MB). Timings are medians from the real functions and handlers (temporary harness, not committed).

| Query | pre | post | idx |
|---|---|---|---|
| `d2CandidatesQuery` (with `+`) | 22–72 ms | 46 ms | 15–55 ms |
| the same **without `+`** (as before #586) | **51.5–53.2 s**, `idx_decisions_question` | 14 ms, `idx_decisions_subject` | 14–40 ms |
| `gitActivityQuery` ×10 (with `+`) | 0.14–0.19 s | 0.20 s | plan identical; times noisy (page cache) |
| the same **without `+`** (as before #584) | **21.6–23.7 s**, `idx_events_status_ts` | 0.11 s, `idx_events_session` | 0.12 s |
| `loadD2Facts` ×10 (largest sessions) | 0.18–0.42 s | 0.14 s | 0.15–0.42 s |
| `cost_by_model` (overview), warm | 0.016 s | **0.040 s (2.4×)** | **0.002 s** |
| `cost_by_model`, cold | 1.5–2.4 s | **3.6–5.1 s** | 0.002 s |
| 14-day series over turns, warm | 0.007 s | 0.009 s | 0.010 s |
| `GET /api/stats/overview` (7 samples, warm) | 148–406 ms | — | 82–152 ms |
| `GET /api/sessions` | 22–40 ms | — | 25–35 ms |
| `GET /api/projects` | 69–73 ms | — | 59–71 ms |
| `GET /api/stats/today`, `/approvals`, `/usage`, `/health` | ≤ 42 ms | — | ≤ 52 ms, within noise |

**Deviation (approved by the operator 2026-10-19):** statistics alone made `cost_by_model` 2.4× slower. The planner switched from a sequential `SCAN t` to projects → sessions → `sqlite_autoindex_turns_1` with a rowid lookup for `model`, which breaks the 1.5× criterion. Fixed by migration 0118 (`idx_turns_started_at`) in the same PR rather than by a `CROSS JOIN` hint; with it there are no regressions.

**Verification:**
- `gofmt -l` is empty and `go vet` is clean.
- `go test ./internal/store/` → ok.
- `make build && make test` on `ebc7a462` → `exit=0`, 109 `ok` (`internal/api` 583 s, `internal/decide` 128 s, `internal/store` 99 s).
- The first run on `d6b1daa0` had one failure, `TestTraceEnvKeepsNotARepo` (`internal/claudeacct`, untouched by this change). Run on its own: 3/3 PASS, a load flake.

**Not done in this phase:** the push, the PR, and `make install` (operator). Migration 0118 runs on the live store when the daemon starts after install (~4 s).

