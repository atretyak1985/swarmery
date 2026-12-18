# Phase 2 — Retention on a schedule
Status: Done (6/6 criteria)
**Covers:** SC-2, SC-3
Repo: `/Volumes/Work/swarmery` · Branch: `feat/memory-p2-retention` (worktree off `main`) · Depends on: — · Estimate: 0.5 day

## Goal
Make forgetting automatic: the daemon prunes telemetry daily under a configurable window, and
the SessionEnd hook rotates the file-based logs nobody rotates today.

## Files to Create
- `tools/swarmery/internal/prune/schedule.go` + `schedule_test.go` — `RetentionDays()` env parsing (default 60, 0 disables, <14 → 14 with a warning) and `Tick(db, now, days)`.
- `scripts/tests/session-summary-rotation.test.sh` — rotation test with fixture files of forged mtimes.

## Files to Modify
- `tools/swarmery/internal/prune/prune.go` — `Run(db, cutoff, dryRun)` gains an `Options{Vacuum bool}` variant (`RunWithOptions`); `Run` keeps VACUUM for the CLI.
- `tools/swarmery/cmd/swarmery/main.go:1630-1645` — extend the daily maintenance goroutine to call `prune.Tick` after `PruneRevisions`; log `retention prune: sessions=%d turns=%d events=%d file_changes=%d rollups=%d (cutoff %s)` and `retention prune: disabled` when days=0.
- `tools/swarmery/config/` — surface `RetentionDays` in the config struct and `swarmery config` output if such a listing exists.
- `plugins/core/hooks/session-summary.sh:251-273` — after the existing 30-day session-json rotation, add rotation of `${WS_ROOT}/metrics/*.jsonl` (+30d), `${WS_ROOT}/logs/trace-*.jsonl` (+30d), and `/tmp/claude-session-*.jsonl` (+7d), each guarded with `-type f` and `|| true`.
- `tools/swarmery/README.md` / `docs/` retention paragraph; `plugins/core/README.md` hook row.
- `plugins/core/.claude-plugin/plugin.json` minor bump + marketplace `metadata.version`.

## Implementation Details
- `RetentionDays()` reads `SWARMERY_RETENTION_DAYS`; empty → 60; non-integer → 60 with a warning; `0` → disabled; `1..13` → 14 with a warning citing `internal/api/project_health.go:12-14`.
- `Tick` computes `cutoff = now.AddDate(0,0,-days)` and calls `RunWithOptions(db, cutoff, false, Options{Vacuum:false})`; the daemon never VACUUMs its own WAL under load. Errors are logged, never fatal.
- Keep the CLI path in `main.go:647-690` unchanged except a hint in `--help`: "the daemon also prunes daily; see SWARMERY_RETENTION_DAYS".
- Rotation in the hook must not touch `${WS_ROOT}/sessions` twice or any `working/` task dir. `/tmp/claude-session-*.jsonl` is the statusline substrate: only files older than 7 days go.
- Dry-run inventory: as part of task 4, run `swarmery prune --dry-run --older-than 60d` against a copy of the live DB (`swarmery backup` migrates the source DB — copy the file with `cp`, never back up) and paste the table into the Completion Report, together with `du -sh graphify-out/2026-07-*` as the deferred-cleanup evidence.

## Copy-paste Agent Prompt
```
Repo /Volumes/Work/swarmery. Worktree + branch feat/memory-p2-retention off main. Read first:
CLAUDE.md, tools/swarmery/internal/prune/prune.go, tools/swarmery/internal/prune/revisions.go,
tools/swarmery/cmd/swarmery/main.go lines 640-700 and 1620-1650, tools/swarmery/internal/api/project_health.go
lines 1-30, plugins/core/hooks/session-summary.sh lines 240-280, scripts/tests/post-tool-observe.test.sh.

Tasks:
1. prune: add Options{Vacuum bool} + RunWithOptions; Run delegates with Vacuum:true. Test both.
2. prune/schedule.go: RetentionDays() and Tick(db, now, days) per Implementation Details; table
   test for env parsing (empty, "60", "0", "7", "abc") and a Tick test on a fixture store with
   sessions on both sides of the cutoff (rows pruned, headers kept pruned=1, no VACUUM call).
3. main.go: call prune.Tick inside the existing daily maintenance goroutine after PruneRevisions.
4. Run the dry-run inventory against a cp of the live DB and record it (see details).
5. session-summary.sh: add the three rotations; write scripts/tests/session-summary-rotation.test.sh
   using `touch -t` fixtures older/newer than the windows; assert old files gone, new kept,
   working/ untouched.
6. Docs + core minor bump + marketplace version. Conventional commits, explicit paths, PR to main.

Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/prune/
  go vet -C /Volumes/Work/swarmery/tools/swarmery ./cmd/swarmery/
  bash /Volumes/Work/swarmery/scripts/tests/session-summary-rotation.test.sh
  shellcheck -S error /Volumes/Work/swarmery/plugins/core/hooks/session-summary.sh
  bash /Volumes/Work/swarmery/scripts/scan-flavor.sh

TICK CONTRACT: the platform renders this doc live. Flip Status: to In progress at start. The
moment a task's verification passes, edit THIS phase doc (the path the execution contract gave
you) and flip the matching Acceptance Criteria box - [ ] → - [x], one edit per task, never
batched. When the last box is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, and the one-sentence
"What would have made this cheaper"; ≤50 lines).

Report back: PR URL, go test output, the dry-run inventory table, rotation test output.
```

## Dependencies
None. Parallel group A. Phase 3 builds on the `main.go` maintenance goroutine shape this phase leaves.

## Acceptance Criteria
- [x] `RunWithOptions` exists, `Run` still VACUUMs, and `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/prune/ -run 'Options|Vacuum'` is green.
- [x] `RetentionDays` env table test and `Tick` fixture test green — `go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/prune/ -run 'Retention|Tick'`.
- [x] `main.go` daily goroutine calls `prune.Tick`; `go vet` on `./cmd/swarmery/` clean; daemon log line format documented in the Completion Report with a real line from a local run.
- [x] Dry-run inventory table (per-table counts at 60d) and `du -sh graphify-out/2026-07-*` pasted into the Completion Report.
- [x] `bash /Volumes/Work/swarmery/scripts/tests/session-summary-rotation.test.sh` green and `shellcheck -S error` on `session-summary.sh` exits 0.
- [x] core `plugin.json` minor bumped, marketplace version matches, `scan-flavor.sh` `✓ clean`.

## Notes
Do not schedule `agent-work.sh cleanup` from the daemon: the workspace is a separate private
repo the daemon only reads (`internal/wsingest` is read-only by design). Rotation stays in the
SessionEnd hook, which already owns the workspace write path.

## Completion Report

**Status: shipped, 6/6 criteria. Commit `a9d829c` on `swarm/plan-530`.**

### What shipped
- `internal/prune/schedule.go` — `RetentionDays()` (empty→60, `0`→disabled, `1..13`→14 + warning citing `project_health.go`, non-integer→60 + warning) and `Tick()`, which calls `RunWithOptions(..., Options{Vacuum:false})`.
- `internal/prune/prune.go` — `Options{Vacuum bool}` + `RunWithOptions`; `Run` still VACUUMs for the CLI.
- `cmd/swarmery/main.go` — retention rides the **existing** daily maintenance goroutine (one ticker, not two); window resolved once at startup; errors logged, never fatal.
- `plugins/core/hooks/session-summary.sh` — rotates `metrics/session-*.jsonl` and `logs/trace-*.jsonl` at 30d, `/tmp/claude-session-*.jsonl` at 7d.
- Tests: `schedule_test.go`, `prune_cap_test.go`, `prune_undatable_test.go`, `scripts/tests/session-summary-rotation.test.sh` (29 assertions). Core 3.3.0 → **3.4.0**.

### Two hazards found that the plan did not anticipate
1. **Pre-existing: retention had never actually worked.** 4 of 43,446 events carry `ts=''`; `date('')` is NULL; `daily_rollups.day` is `NOT NULL` — so `rollupInsert` rolled back *every* non-dry-run prune. `--dry-run` never hit it because dry-run skips the INSERT. Captured verbatim: `error: retention prune: rollup insert: constraint failed: NOT NULL constraint failed: daily_rollups.day (1299)`. Undatable rows are now excluded from all three grains, still deleted, and **counted** (`UndatableTurns/Events/Sessions`) so the loss is visible instead of silent.
2. **Critical, caught in review: the design would have wedged the operator's daemon.** The store runs `SetMaxOpenConns(1)`, and the first tick fired inline at startup against ingest replay — one unbounded transaction deleting 34k turns / 43k events while every HTTP handler queued behind it. Observed: 5 min at 78–98% CPU on the 833 MB store with no log line; killing it rolls everything back, so a restart loop makes zero forward progress. Fixed both ways: `MaxSessionsPerPass=300` bounds a pass (with a truthful `Capped` flag via a `LIMIT cap+1` probe), and `FirstTickDelay=5m` defers the first pass.

### Verification (controller-run, reconciled tree)
```
go test ./internal/prune/ -count=1     -> ok 1.516s
go vet ./cmd/swarmery/ ; go build ./... -> rc=0
session-summary-rotation                -> 29 passed, 0 failed
shellcheck -S error (hook + test)       -> rc=0
scan-flavor.sh                          -> clean
```
**Live daemon lines, captured from a real run** (throwaway DB, port 7896, operator's :7777 untouched):
```
retention prune: sessions=0 turns=0 events=0 file_changes=0 rollups=0 (cutoff 2026-07-20T10:10:47.658Z)
retention prune: disabled                                    # SWARMERY_RETENTION_DAYS=0
warn: SWARMERY_RETENTION_DAYS=7 is below the 14-day floor ... — using 14 days   # cutoff 2026-09-04
```
Started 13:05:44, prune line at 13:10:47 — **5m03s**, confirming `FirstTickDelay` end to end.

### Dry-run inventory at 60d (copy of the live DB; `cp`, never `swarmery backup`)
| table | count |
|---|---|
| sessions marked | 191 |
| turns | 34,228 |
| events | 43,446 |
| file_changes | 4,559 |

`du -sh graphify-out/2026-07-*` → **7.2M** + **13M** — reported, not deleted (no documented owner; deferred per the plan README).

### Deviations
- `tools/swarmery/config/` skipped: it is an 11-line `go:embed` shim for `pricing.json`, with no config struct and no `swarmery config` subcommand — the doc's "if such a listing exists" condition is unmet. Verified, not evaded.
- The metrics sweep matches only `session-*.jsonl`, not `*.jsonl`: `bash-shape-guard.jsonl` and `gate-bypasses.jsonl` are single append-only audit files an mtime sweep would delete 30 days after their last write. Narrowing documented in the hook header and pinned by a test.
- Added a `CLAUDE_SESSION_TMP` seam (defaults to `/tmp`) so the test suite cannot delete real files.
- `swarmery prune --dry-run` now reports the **bounded slice**, not the whole backlog; `tools/swarmery/README.md` gained an honest backlog-sizing recipe (a plain `sqlite3 SELECT` — `swarmery backup` was rejected because `Backup`→`Open`→`Migrate` mutates the live DB, and `?mode=ro` fails on a cleanly-closed WAL store).

### DEFERRED
- The two `graphify-out/2026-07-*` snapshot dirs (20 MB) — reported above, not deleted, per the plan.
- No `--no-vacuum` CLI flag: the internal `Options{Vacuum:false}` path exists and is tested, but a meaningful CLI test needs `cmdPrune` restructured (it reads env, probes :7777, opens a real DB). The per-pass VACUUM cost is documented instead.

### Blocked calls
- The isolation guard refused every `git -C` against the controller worktree for two executors; they used plain file reads/writes instead, and the controller ran all git operations. No work lost.
- Executor 1 was force-isolated to a worktree at base `722cb84` (pre-Phase-1), so it bumped core from 3.2.3 straight to 3.4.0. Reconciled by copying only its 8 source files and `sed`-ing 3.3.0→3.4.0 in the two manifests, after confirming its manifest diff was the version line alone.
- Executor 1 also hit the 120-turn limit mid-task and was resumed via SendMessage with a narrowed budget.

### Delegation cost
- `@core:implementation-agent` (implement) — 12m50s + 1m42s resume, 316,176 tokens, 153 tool uses.
- `@core:code-reviewer` (review 1) — 6m15s, 105,297 tokens, 21 tool uses.
- `@core:implementation-agent` (fix round 1, 6 findings) — 11m07s, 147,184 tokens, 82 tool uses.
- `@core:code-reviewer` (re-review 1) — 4m40s, 99,850 tokens, 21 tool uses.
- `@core:implementation-agent` (fix round 2, 4 findings) — 11m06s, 153,537 tokens, 96 tool uses.
- `@core:code-reviewer` (re-review 2) — 1m39s, 60,521 tokens, 14 tool uses.

### What would have made this cheaper
Handing the first executor the single-connection constraint (`store.go:38 SetMaxOpenConns(1)`) up front would have made the cap and the startup delay part of the original design instead of a Critical review finding that cost two full fix rounds.
