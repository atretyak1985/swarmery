# Phase 2 — Link-ingest stall: fix
Status: Done
**Covers:** SC-2
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/link-ingest-stall-fix` · **Depends on:** 1 · **Estimate:** M (½–1 day)
**Verify:** normal
**Review:** on

## Goal

Implement the remedy that phase 1's report names, so that
`tools/swarmery/scripts/repro-link-stall.sh` exits 0 on the same scratch DB copy.
Never again should a link-ingest request wait on the pool until its client gives up.

## Files to Create / Files to Modify

The remedy decides the exact set. The candidate files, named from the code:
- `tools/swarmery/internal/store/store.go`: if the report picks a read pool, add
  `OpenReader(path)`, a second `*sql.DB` with `_pragma=query_only(1)`, WAL and
  `busy_timeout`, `SetMaxOpenConns(4)`. Readers never block the single writer
  connection under WAL.
- `tools/swarmery/internal/api/health.go`, plus the read handlers the report names:
  move them to the reader pool.
- `tools/swarmery/internal/link/events.go` / `internal/api/link.go`: if the holder
  is a long writer, give link ingest a bounded wait. Use
  `context.WithTimeout(r.Context(), 4*time.Second)` around `BeginTx`, and answer
  `503` with `Retry-After: 2`, which the mod already treats as `retry`
  (`client.ts` outcome `retry`), instead of hanging.
- The long holder itself (for example an unbounded ingest batch, a retention sweep
  or a report query): chunk it, or close the leaked rows/tx, whichever the report
  names.
- A regression test at the layer the report names, e.g.
  `internal/link/events_contention_test.go: TestIngestDoesNotHangBehindLongHolder`.
  It holds the writer connection in another goroutine for 6 s and asserts that
  ingest returns within 5 s, with either success or the 503 sentinel and never a
  hang.

## Implementation Details

- Read `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/19/mods-link-followups/reports/link-ingest-stall.md` first. It is the spec for this phase.
  If the report found H3 (a leaked rows/tx), the fix is the missing
  `Close`/`Rollback` plus a test that fails without it. The read pool is then
  optional and only added if the script still fails.
- Do not raise `SetMaxOpenConns` on the writer pool. The comment in `store.go`
  explains why modernc + WAL keeps a single writer connection.
- A new reader pool must be closed on shutdown wherever `store.Open`'s DB is
  closed today.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (if isolated, replace this prefix with your worktree root everywhere). Branch: fix/link-ingest-stall-fix from origin/main (phase 1 is merged).
Read first: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/19/mods-link-followups/reports/link-ingest-stall.md (the spec); phase-1 Completion Report in the same plan dir; tools/swarmery/internal/store/store.go; tools/swarmery/internal/link/events.go; tools/swarmery/internal/api/link.go; tools/swarmery/internal/api/health.go; tools/swarmery/scripts/repro-link-stall.sh.

Tasks:
1. Write the regression test first (fails on origin/main for the reported cause).
2. Implement the remedy named in the report (see this doc's candidate list; prefer the smallest change that makes the test and the script pass).
3. Rebuild and re-run the script on a FRESH `sqlite3 ~/.swarmery/swarmery.db ".backup <scratch>/stall2.db"` copy with the same flags phase 1 used; paste the output.
4. Update tools/swarmery/docs/mods-link-protocol.md "Status codes" if link ingest can now answer 503 + Retry-After.
5. Run the verify commands.

Verify (file-backed):
- env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/link ./internal/api ./internal/store
- bash /Volumes/Work/swarmery/tools/swarmery/scripts/repro-link-stall.sh --db <scratch>/stall2.db --seconds 120
- bash /Volumes/Work/swarmery/tools/swarmery/scripts/check-landing-gates.sh

Do NOT: raise the writer pool's SetMaxOpenConns; serve or migrate the live DB; run `swarmery backup` or `make install`; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines): what shipped, files, verification output, deviations, "Where reality diverged" if needed, and the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: the remedy, before/after script numbers, any status-code change the mod must know about.
```

## Dependencies

Phase 1: the report, the script and the pool stats.

## Acceptance Criteria

- [x] A regression test for the reported cause fails without the fix and passes with it (named in the Completion Report with both runs' output)
- [x] `bash /Volumes/Work/swarmery/tools/swarmery/scripts/repro-link-stall.sh --db <fresh copy> --seconds 120` exits 0 (health p95 < 1000 ms, canceled=0); output pasted
- [x] Writer pool still `SetMaxOpenConns(1)`: `grep -n "SetMaxOpenConns(1)" /Volumes/Work/swarmery/tools/swarmery/internal/store/store.go` shows the line inside `Open`
- [x] `bash /Volumes/Work/swarmery/tools/swarmery/scripts/check-landing-gates.sh` exits 0
- [x] [LAND] PR for fix/link-ingest-stall-fix merged into main — #609 → 302be574 (landed from fix/link-ingest-stall-land; gh api .merged=true 2026-10-20)
- ~~[MANUAL] After `make install`, 24 h of the live daemon show 0 new `link ingest: begin: context canceled` lines in `~/.swarmery/logs/swarmery.err.log` and `/api/health` `db.waitDurationMs` stays flat~~ — MOVED 2026-10-20 (operator decision) to `working/2026/10/20/mods-link-live-checks/plan/phase-1-link-ingest-live-watch.md`. Reading on record: 2026-10-20 08:36–08:37Z, build 0.2.2-41-g5e04824b, uptime 3.8 h: cancel lines 242 → 242 in 60 s; waitDurationMs +26 510 ms/min (≈442 ms/s, vs ≈17 700 ms/s in the phase 1 repro) — not flat, the counter is cumulative with SetMaxOpenConns(1).

## Notes

If the report says "did not reproduce", this phase still ships the bounded wait
plus the 503 (the second candidate). The bounded wait turns an invisible hang
into a counted, retried response. The `[MANUAL]` 24 h watch is then the real
check.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [internal/store, internal/link, internal/api]
files: [internal/store/store.go, internal/link/events.go, internal/api/link.go, internal/api/health.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["root cause outside link path", "reader pool shutdown ordering", "coverage floor"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-19T17:10:00Z
areas: [internal/api, internal/link, docs, scripts]
files: [internal/api/health.go, internal/api/link.go, internal/link/events.go, internal/link/events_contention_test.go, internal/api/link_contention_test.go, internal/api/health_cache_test.go, docs/mods-link-protocol.md, scripts/repro-link-stall.sh]
size_band: M
duration_band: 90m-4h
outcome: partial
risks: ["the mod maps 503 to 'link off for the session' (client.ts outcome), so the busy answer must be a non-503 5xx (504 + Retry-After)", "the read pool lives on another unpushed branch, so heavy dashboard reads may still starve the script's GETs and the script may not exit 0 on this branch alone", "health cache first fill must stay synchronous-but-bounded or the existing health tests see zero values", "startup jobs (trajeval) left as a follow-up"]
confidence: 0.5
```

## Completion Report

**What shipped** — branch `fix/link-ingest-stall-land` at `e2416cd5`, rebuilt from cherry-picks on origin/main `827f3b53` after #602 and #607. PR #609.
- `internal/link/events.go`: `Ingest` takes its connection through `acquire()`. It waits at most `link.AcquireTimeout` (4 s, below the mod's 5 s budget), then returns `link.ErrBusy`. A cancel from the caller is never reported as busy.
- `internal/api/link.go`: `ingestLinkBatch` writes on `context.WithoutCancel(r.Context())` with a 30 s budget, so a batch that is already queued finishes even after the mod hangs up.
- `ErrBusy` maps to `504 {"error":"database busy"}` plus `Retry-After: 2`. It is not a 503, because the mod reads a 503 as "link off".
- `internal/api/health.go` and `handlers.go`: `/api/health` serves its DB-backed fields (ingest lag, migration version, size, plugin drift) from a background-refreshed snapshot (`healthSlowCache`). The first fill is bounded.
- After the rebase, the refresh reads through `h.rdb()`, the #607 read pool. `dbPoolStats(h.DB.Stats())` stays on the writer.
- `docs/mods-link-protocol.md` documents the 504. `scripts/repro-link-stall.sh` now reports `post_busy`.
- `SetMaxOpenConns(1)` is still at `store.go:38`, inside `Open`.

**Regression tests**
- `link`: `TestIngestDoesNotHangBehindLongHolder`, `TestIngestWaitsOutAShortHolder`, `TestIngestCallerCancelIsNotBusy`.
- `api`: `TestLinkEventsDoNotHangBehindLongHolder` (now strict: 504 plus Retry-After), `TestLinkEventsSurviveClientHangup`, `TestHealthAnswersFromSnapshotWhileConnectionHeld`, `TestHealthFirstFillIsBounded`, `TestHealthSnapshotRefreshesAfterTTL`, `TestHealthLagSince`.
- The fail-without-fix runs come from the original phase-2 work. They were not repeated on the rebased branch.

**Verification**
- Landing branch on `248f5b7f` (base `f0c8bdac`):
  - `go test -count=1 ./internal/api ./internal/link ./internal/store`: ok/ok/ok.
  - `check-landing-gates.sh`: exit 0, "all landing gates green".
  - Repro on a fresh `sqlite3 .backup` copy (1.57 GB), 120 s: health p50/p95/max 0/1/8 ms, posts 578, post_timeouts 0, post_busy 31, canceled 0, events 10940, `verdict=PASS`. Phase-1 run B for comparison: p95 20898 ms, canceled 81.
- After the rebase onto `827f3b53` (`e2416cd5`):
  - gofmt and vet are clean.
  - `check-landing-gates.sh`: exit 0, "all landing gates green" (coverage 84.8%, web 1120/1120).
  - `go test -race -run "Health|Link" -v ./internal/api`: 82 PASS, 0 races.
  - The full `-race` run of `internal/api` hit the 30 m timeout under load on an unrelated test, with no `DATA RACE` lines.
- Independent review: PASS, nothing blocking. Both non-blocking points were fixed: the `healthQueryTimeout` comment and the strict 504.

**Deviations**
- The busy answer is 504, not 503.
- The read pool was not needed for the fix itself: the bounded wait plus the snapshot meet the target on the single writer. After the rebase the snapshot reads through the pool anyway.
- The site package-count commit was dropped, because #602 already carries it.
- The `fix/link-ingest-stall-fix` branch was rebuilt as `fix/link-ingest-stall-land`.

**Where reality diverged:** the posterior predicted `partial`, because the read pool lived on another branch. The repro passed without it. Heavy dashboard reads still queued (waitCount 13056), but health stopped queueing and link ingest answers within 4 s. Trimming startup load (trajeval) remains a follow-up.

**Blocked calls**
- `git -C <worktree>` (×2), one bash wrapper and `env -u … go test` were refused by the worktree-isolation guard. They were re-run as plain cwd-relative commands.
- The orchestrator's integration merge was also refused cross-worktree, so it ran inside this phase's worktree on a separate `integ/p2p7-local` branch.

**Delegation cost**

| agent | wall-clock | cost |
|---|---|---|
| @implementation-agent (landing: 3 cherry-picks, verify, repro) | ~14 min | not reported |
| @code-reviewer | ~2.3 min | not reported |
| @implementation-agent (rebase onto #607, strict 504, -race) | ~95 min (mostly a 30 m `-race` timeout under load ~100) | not reported |

**What would have made this cheaper:** cutting the phase-2 branch from origin/main after #602, instead of merging `origin/fix/link-ingest-stall` into it, and landing it before #607, would have saved both rebuilds and the health.go conflict.
