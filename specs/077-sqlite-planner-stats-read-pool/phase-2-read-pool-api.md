# Phase 2: Read pool + hot API GETs

- **Repo:** `/Volumes/Work/swarmery` → worktree `/Volumes/Work/swarmery-wt/sqlite-read-pool`
- **Branch:** `feat/store-read-pool` from `origin/main`
- **Depends on:** — (independent of Phase 1)
- **Estimate:** M (4–6 h)

## Objective

The API's hot GET endpoints read through a separate pool of read-only connections, so they don't queue behind the single write connection while ingest, the labeler or a prune hold it.

## Design

### `store.OpenReader`

`tools/swarmery/internal/store/store.go`, next to `OpenNoMigrate`:

```go
// ReaderConns bounds the read pool. WAL lets these read concurrently with the
// single writer from Open; four covers the dashboard's parallel page loads
// without multiplying page caches.
const ReaderConns = 4

// OpenReader opens a read-only pool on an existing database: Open's DSN plus
// query_only, so any write through it fails with SQLITE_READONLY instead of
// silently competing with the writer. Not mode=ro — see OpenNoMigrate on -shm.
// It applies no migration; the daemon opens it after Open has migrated.
func OpenReader(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("open sqlite reader: %w", err)
	}
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=query_only(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite reader: %w", err)
	}
	db.SetMaxOpenConns(ReaderConns)
	db.SetMaxIdleConns(ReaderConns)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open sqlite reader: %w", err)
	}
	return db, nil
}
```

Update the comment beside `db.SetMaxOpenConns(1)` in `Open` (`store.go:36-38`): the writer stays single-connection deliberately; the daemon's reads go through `OpenReader`.

### `api.Handler`

`tools/swarmery/internal/api/handlers.go:26`: add `RO *sql.DB` next to `DB`, plus:

```go
// rdb is the handle a read-only request reads through: the read pool when the
// daemon attached one, the single writer otherwise (tests, CLI paths).
func (h *Handler) rdb() *sql.DB {
	if h.RO != nil {
		return h.RO
	}
	return h.DB
}
```

`api.NewServer(db, watching)` (`internal/api/server.go:46`) stays as it is; add `api.AttachReader(ro *sql.DB)` in the same style as `AttachInboxTTL`/`AttachProjectsRoots` (a package-level var that `NewServer` copies into `h.RO`). In `cmdServe`, after `store.Open` (`main.go:1833`): `ro, err := store.OpenReader(*dbPath)` (on error, log a warning and run without the pool), `defer ro.Close()`, then `api.AttachReader(ro)` before `api.NewServer` (`main.go:2776`).

### What moves

Only the reads in the GET handlers polled by the SPA and notch, each one after an audit:

1. `listSessions`, `getSession` (`GET /api/sessions`, `GET /api/sessions/{id}`)
2. the approvals list (`GET /api/approvals`) and `GET /api/usage`, which notch polls
3. `statsToday`, `statsOverview` (`internal/api/overview.go:66`, together with `seriesAggregates`)
4. `health` (`GET /api/health`)
5. `listProjects`, `getProject`

**Audit rule per handler:** follow every call from the handler body (helpers, `h.Provision.*`, `h.Improve.*`, services). If anything on that path writes (Exec/Begin/INSERT/UPDATE/heal), that write stays on `h.DB`, and only the pure reads move to `h.rdb()`. If the reads and writes are interleaved inside one transaction, the handler doesn't move; record it in the report. Services keep `h.DB`; only reads in `internal/api` itself move.

## Agent prompt

```text
Repo: /Volumes/Work/swarmery. Create a worktree:
  git -C /Volumes/Work/swarmery fetch origin
  git -C /Volumes/Work/swarmery worktree add /Volumes/Work/swarmery-wt/sqlite-read-pool -b feat/store-read-pool origin/main
Work only in that worktree. One git or exploration command per Bash call. Commit early (the janitor can delete an uncommitted worktree).

Read first:
- tools/swarmery/internal/store/store.go (Open, OpenNoMigrate, the -shm comment)
- tools/swarmery/internal/api/handlers.go (Handler struct), server.go (NewServer), routes.go (GET routes), the Attach* functions in internal/api
- tools/swarmery/cmd/swarmery/main.go cmdServe (~1742; store.Open ~1833; api.NewServer ~2776)
- The phase doc: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/19/sqlite-planner-stats-read-pool/plan/phase-2-read-pool-api.md

Tasks:
1. Add store.OpenReader + ReaderConns as in the doc's Design section; update the comment at Open's SetMaxOpenConns(1).
2. internal/store tests:
   a. TestOpenReaderRejectsWrites: Open → OpenReader on the same path; an INSERT through the reader returns an error that contains "readonly" (case-insensitive).
   b. TestOpenReaderNotBlockedByWriter: in the writer, BEGIN IMMEDIATE + an INSERT, no commit; in a goroutine, SELECT count(*) through the reader must return within 1 s (context.WithTimeout) and must NOT see the uncommitted row; after COMMIT, the reader sees it.
   c. TestOpenReaderMissingFile: a missing path returns an error and creates no file.
3. api: the RO field, rdb(), AttachReader; wire it in cmdServe (on an OpenReader error: log.Printf warning and continue without RO).
4. Move the reads of the handlers listed in the doc's "What moves" section to h.rdb(), handler by handler, following the audit rule. For each handler, one line in the report: handler | moved/partial/not moved | why.
5. internal/api test TestHotGetsServeWhileWriterHeld: a temp store with Open + OpenReader, a Handler with DB and RO; hold the writer in an open transaction (BEGIN IMMEDIATE via db.Conn); GET /api/sessions through httptest must return 200 within 1 s. Check that the same test with RO=nil fails on the timeout (into the report; don't commit that variant).
6. cd tools/swarmery && gofmt -l ./internal ./cmd (empty) && go vet ./... && go test ./internal/store/ ./internal/api/ -timeout 30m
7. make build && make test
8. Smoke run of the built binary on a COPY of the store (never the live one): sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro" "VACUUM INTO '<scratchpad>/smoke.db'"; ./swarmery serve --db <scratchpad>/smoke.db --port 7790 --no-ingest (check the flags in cmdServe); curl each moved endpoint, all must return 200; stop the process.
9. Commit (conventional: "feat(store): serve the dashboard's hot reads from a read-only pool so they stop queueing behind the writer"). Do NOT push or open a PR.

Report back: the per-handler audit table; test outputs; the smoke curl results; the make build/test tail; the commit SHA; deviations.
```

## Acceptance criteria

- [x] `store.OpenReader` exists with `query_only(1)` and `SetMaxOpenConns(ReaderConns=4)`; `store.Open` still has `SetMaxOpenConns(1)`
- [x] `TestOpenReaderRejectsWrites`, `TestOpenReaderNotBlockedByWriter` and `TestOpenReaderMissingFile` pass
- [x] `api.Handler.RO` + `rdb()` + `AttachReader` exist; `cmdServe` opens the reader after `store.Open` and degrades to no pool on error
- [x] The per-handler audit table (moved/partial/not moved + reason) for the 9 handlers in "What moves" is in the Completion Report
- [x] `TestHotGetsServeWhileWriterHeld` passes; with `RO=nil` it fails on the timeout (output in the report)
- [x] Smoke run on a copy of the store: every moved endpoint returns 200
- [x] `make build` and `make test` exit 0 (tail in the report)
- [x] A local commit on `feat/store-read-pool`; nothing pushed

## Completion Report

Shipped on `feat/store-read-pool` (worktree `/Volumes/Work/swarmery-wt/sqlite-read-pool`), two local commits, nothing pushed. Phase 3 continues on this branch.

- `10e1fefe` feat(store): serve the dashboard's hot reads from a read-only pool:
  - `internal/store/store.go`: `ReaderConns = 4` and `OpenReader` (`query_only(1)`, not `mode=ro`; refuses a missing file); the comment on `Open`'s `SetMaxOpenConns(1)` now explains why the writer stays single.
  - `internal/store/reader_test.go`: the three store tests.
  - `internal/api/server.go`: `readPool`, `AttachReader` and `Handler.rdb()`; `NewServer` copies the pool into `h.RO`.
  - `internal/api/handlers.go`: the `RO` field.
  - `cmd/swarmery/main.go`: `store.OpenReader` after `store.Open`; on error, a `warning: store: read pool unavailable…` line and the daemon continues on the writer.
  - 26 reads moved to `h.rdb()`.
- `9370b971` test(api): `internal/api/read_pool_test.go` `TestHotGetsServeWhileWriterHeld`; the test caught two more reads in `/api/health`, and `health.go` now sends `automode.Count`/`automode.Alerting` through `rdb()`.

**Handler audit.** Every `h.DB` line in each handler and its helpers was read by hand; a static walk had already found no `Exec`/`Begin`. A moved helper that another path calls after its own write still sees that write, because under WAL a new read transaction sees everything committed.

| Handler | Result | Why |
|---|---|---|
| `listSessions` | moved (1 read) | a single SELECT |
| `getSession` (+ `pendingSession`) | moved (6) | 5 SELECTs plus a pending-session lookup; no writes |
| `listApprovals` | moved (1) | SELECT |
| `usage` → `usedTokensSince` | moved (1) | SELECT; in the test configuration the estimate path doesn't touch the DB at all |
| `statsToday` (`activeSessions`, `windowAggregates`) | moved (5) | SELECTs |
| `statsOverview` (+ `seriesAggregates`) | moved (4) | SELECTs |
| `health` (+ `migrationVersion`, `ingestLagSec`, `pluginDriftCounts`, `automode.Count/Alerting`) | moved (6) | SELECTs; the last two were found by the test |
| `listProjects` | moved (1) | SELECT |
| `getProject` (+ `recentSessions`, `markOnboardedOne`) | moved (3) | SELECTs; despite its name, `markOnboardedOne` only reads |

**Verification:**
- **Store tests:** `TestOpenReaderRejectsWrites`, `TestOpenReaderNotBlockedByWriter` and `TestOpenReaderMissingFile` PASS.
- **`TestHotGetsServeWhileWriterHeld`:** PASS in 0.76 s. With `AttachReader(nil)` (not committed), 8 of 9 endpoints fail with `context deadline exceeded … — it still reads through the writer`; `/api/usage` doesn't touch the DB in that configuration.
- **Smoke on a copy of the live store** (1.36 GB, migration 118), with the handlers in-process through `NewServer`, every endpoint returns 200:

| | sessions | session | approvals | usage | today | overview | health | projects | project |
|---|---|---|---|---|---|---|---|---|---|
| free writer | 107 ms | 14 ms | 2 ms | 1 ms | 56 ms | 760 ms | 49 ms | 269 ms | 21 ms |
| writer held (`BEGIN IMMEDIATE`) | 214 ms | 11 ms | 2 ms | 0 ms | 5 ms | 129 ms | 31 ms | 142 ms | 44 ms |

- **Formatting and vet:** `gofmt -l` is empty and `go vet` is clean.
- **Marketplace gates:** `scan-flavor` ✓ clean; `apply-counts` exit 0; `check-coverage` problems=0; `validate-agent-refs` problems=0.
- **`make build && make test`** on `9370b971`: `exit=0`, 109 `ok` (`internal/api` 570.5 s, `internal/store` 48.9 s, `cmd/swarmery` 40.9 s).

**Deviation:** the smoke run did not use `./swarmery serve --db <copy>`. The daemon on a copy would also start the worktree janitor (which acts on real worktrees on disk), routines, the dispatcher, plan-run adoption and landpoll (`gh`). Instead, the same `api.NewServer` with the pool ran in-process on the copy; it's the same handler code, with no background loops.

**Not done:** the push, the PR and `make install` (operator). `-wal` growth under the pool is measured in Phase 4.

**Landed (closeout 2026-10-19):** phases 2 and 3 landed together as PR #607 "feat(store): serve hot API reads and the D2 labeler from a read-only pool". It was squash-merged into main as `827f3b53` at 2026-10-19T14:45:29Z; `gh api …/pulls/607 --jq .merged` → `true`. The branch is `feat/store-read-pool-land`: cherry-picks of `10e1fefe`, `9370b971` and `cf27419e` onto origin/main `f0c8bdac`. They applied cleanly, and `dbPoolStats(h.DB.Stats())` stays on the writer.
- **Independent review:** PASS, nothing blocking. One non-blocking note: `internal/decide/read_pool_test.go` stays green if the three `d2.go` reads are reverted, so that test does not pin the routing.
- **Integration gate:** run by @verification-agent on main + #605 + #606 + #607. `make build` and `make test` exited 0 with every package ok. run-suites reported 44 passed, 0 failed. scan-flavor was clean, and the docgen and agent-ref checks passed.
