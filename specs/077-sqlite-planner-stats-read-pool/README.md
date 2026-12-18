# SQLite planner statistics + a separate read pool for the daemon

**Started:** 2026-10-19 · **Status:** archived

## Objective

Stop background work from turning into API outages. On 2026-10-19 two D2 labeler queries froze `/api/sessions` for minutes (30 s timeouts), and #584 and #586 fixed them one at a time with unary `+col` hints. The class of bug is still open, for two reasons:

1. **The planner has no statistics.** The store has never run `ANALYZE`, so `sqlite_stat1` doesn't exist. SQLite picks among indexes by guessing, and it regularly picks a low-selectivity index (`status`, `question_id`) over a highly selective one (`session_id`, `subject`).
2. **One connection for everything.** `store.Open` sets `db.SetMaxOpenConns(1)` (`tools/swarmery/internal/store/store.go:38`). Every query (ingest writes, the labeler, scanners, every HTTP handler, the permission hooks) queues on the same connection. A single slow read becomes a delay for the whole API.

After #586, the API still answers in 3–12.6 s while the labeler runs (measured 11:15–11:18). The target is under 1 s.

## Evidence (measured 2026-10-19, live store, 1.35 GB)

| Measurement | Result |
|---|---|
| `VACUUM INTO` copy of the store | 9.9 s |
| `ANALYZE` with `PRAGMA analysis_limit=400` | 0.106 s, 133 rows in `sqlite_stat1` |
| Full `ANALYZE` | 0.659 s |
| `events WHERE session_id=? AND type=? AND tool_name=? AND status=?`, no statistics | `SEARCH events USING INDEX idx_events_status_ts (status=?)` (the bad plan behind #584) |
| Same query after `ANALYZE` | `SEARCH events USING INDEX idx_events_session (session_id=?)` (correct with no hint) |
| `api.Handler` GET routes that call `Exec`/`Begin` directly in their own body | 0 of 121 (indirect writes through services are not audited yet; see Phase 2) |
| API latency during the first labeler run after #586 | max 12.6 s; after the run, avg 0.32 s, max 1.1 s (n=30) |

## Key architecture decisions

- **D1. `PRAGMA optimize=0x10002` on daemon start, plus a plain `PRAGMA optimize` periodically**, rather than a one-off `ANALYZE` in a migration. `optimize` re-analyzes only tables whose row counts have changed significantly, so it stays cheap. A migration would capture the statistics once and they would go stale as the store grows. It is called from `cmdServe` (`tools/swarmery/cmd/swarmery/main.go:1742`, right after `store.Open` at `:1833`), not from `store.Open`: Open is used by about 15 CLI commands and `swarmery backup`, and those must not touch statistics.
- **D2. Keep the existing `+col` hints** (`internal/decide/d2_evidence.go` `gitActivityQuery`, `internal/decide/d2.go` `d2CandidatesQuery`) and their plan tests. The tests run on an empty database without statistics, so the hints are what keep them green. Statistics are a second layer of defense, not a replacement.
- **D3. A separate read pool**, `store.OpenReader(path)`: the same DSN as `Open` plus `_pragma=query_only(1)`, with `SetMaxOpenConns(4)`. The writer stays single-connection: modernc + WAL serialize writes anyway, and code that relies on one writer connection (the "collect, then write" pattern in `internal/wsingest/wsingest.go:847`, `internal/api/tools_dash.go:212`, the bounded prune transaction in `internal/prune/prune.go:97`) keeps working without changes. Under WAL, readers on other connections don't block the writer and see committed data, so read-after-write between a POST and the next GET still works: the POST commits before it responds.
- **D4. Not `mode=ro`.** The comment on `store.OpenNoMigrate` (`store.go:51-55`) explains that a read-only connection cannot create the `-shm` file, so it fails on a cleanly closed store. `query_only(1)` gives the same guarantee (any write returns `SQLITE_READONLY`) without that failure mode.
- **D5. Opt-in routing, not a global swap.** `api.Handler` gets a `RO *sql.DB` field and a `func (h *Handler) rdb() *sql.DB` method that falls back to `h.DB` when `RO == nil`, so tests and CLI paths are unchanged. GET handlers are moved one at a time, starting with the ones the dashboard and notch poll. Background readers (the D2 labeler) get the same opt-in field.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallelizable |
|---|---|---|---|---|
| 1 | Planner statistics (`PRAGMA optimize`) | `phase-1-planner-statistics.md` | — | yes, with 2 |
| 2 | Read pool + hot API GETs | `phase-2-read-pool-api.md` | — | yes, with 1 |
| 3 | Background readers on the read pool | `phase-3-background-readers.md` | 2 | no |
| 4 | Live latency verification | `phase-4-live-verification.md` | 1, 3 | no |

**Critical path:** 2 → 3 → 4. Phase 1 is small, can ship as its own PR first, and gives about half the effect on its own (bad plans go away).

## Cross-cutting risks

- **ANALYZE can flip a good plan to a bad one.** Mitigation: Phase 1 compares `EXPLAIN QUERY PLAN` for the hot-query list on a copy of the store before and after `ANALYZE`, and the PR lists every difference.
- **A GET handler that writes indirectly** (through a service: heal, a lazy cache, `Provision.Latest`) would get `SQLITE_READONLY` on the read pool. Mitigation: Phase 2 audits every handler it moves, including the service calls; `query_only` makes such a bug loud (an error) rather than silent.
- **WAL checkpoint starvation.** A long read on the pool keeps the checkpoint from resetting the WAL, so `-wal` grows. Mitigation: Phase 4 records the `-wal` size before and after; a WAL over 64 MB after an hour is a regression.
- **Memory.** Every connection has its own page cache (about 2 MB by default), so four readers add about 8 MB. Acceptable.
- **Shared checkout.** Other sessions commit to `main` in parallel. Each phase works in its own worktree under `/Volumes/Work/swarmery-wt/<slug>`.

## Definition of Done

- The live store has `sqlite_stat1`. The daemon logs a `store: optimize` line at start-up and on every periodic tick.
- `/api/sessions` and `/api/approvals` answer from the read pool. A test proves that a GET returns in under 1 s while the write connection is held by an open transaction.
- The D2 labeler reads through the read pool.
- Live measurement over a full labeler run: `/api/sessions` p95 < 1 s, max < 3 s, 0 timeouts. Baseline: max 12.6 s.
- `make build && make test` pass in each PR; the gates are pasted into the PR template.
