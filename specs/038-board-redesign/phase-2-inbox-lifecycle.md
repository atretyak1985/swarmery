# Phase 2 — Inbox lifecycle

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/board-inbox-lifecycle`
**Depends on:** —
**Estimate:** 1.5 days

## Objective

Captured cards become suggestions with a lifecycle instead of permanent debt: a TTL sweeper auto-archives idle captured cards, a bulk-amnesty endpoint clears the existing 248-card graveyard, and every triage card gets three one-click exits — **Run**, **Plan** (into Planning Mode, prefilled), **Dismiss**.

## Design

### 2.1 TTL sweeper — `internal/taskcap/sweep.go` (new file)

```go
// SweepStaleInbox archives captured cards that sat untouched in triage for
// longer than ttl. Only non-manual cards are eligible: a human-written card
// is a commitment, a captured one is a suggestion. worktree_path IS NULL
// guards the same invariant as ingest's sweepers — never touch a card the
// dispatcher owns.
func SweepStaleInbox(db *sql.DB, ttl time.Duration, now time.Time) (int64, error) {
    cutoff := now.Add(-ttl).UTC().Format("2006-01-02T15:04:05.000Z")
    res, err := db.Exec(`
        UPDATE tasks
           SET board_column='archived', status='cancelled',
               column_moved_at=?, archived_at=?
         WHERE source='queue' AND board_column='triage'
           AND origin IN ('session','llm')
           AND worktree_path IS NULL
           AND COALESCE(column_moved_at, created_at) < ?`,
        now.UTC().Format("2006-01-02T15:04:05.000Z"),
        now.UTC().Format("2006-01-02T15:04:05.000Z"), cutoff)
    if err != nil {
        return 0, err
    }
    return res.RowsAffected()
}
```

Match the exact timestamp format the store already uses for `column_moved_at` (see `internal/api/tasks_board.go` PATCH handler — reuse its formatter/helper if one exists rather than the literal above).

> **Corrected during execution (2026-08-11):** the original design keyed the cutoff on `column_moved_at` alone — but `InsertCapturedTask` never writes that column, so every captured card has NULL there and `NULL < cutoff` is NULL: the sweeper would have archived **zero** cards. The shipped predicate keys on `COALESCE(column_moved_at, created_at)` (shared constant `taskcap.StaleInboxWhere`, consumed by both the sweeper and the amnesty handler so they can never drift).

Wire an hourly ticker in `cmd/swarmery/main.go` next to the existing background loops (the 30-minute ticker at ~line 1235 is the pattern to copy); TTL from env `SWARMERY_INBOX_TTL` (Go duration, default `336h` = 14 days, `0` disables). Log one line only when the sweep archived something.

### 2.2 Bulk amnesty — `POST /api/board/tasks/bulk-archive`

Handler in `internal/api/tasks_board.go`, route in `internal/api/routes.go` next to the other board routes (~line 131), wrapped in `requireLocalOrigin` like every board write:

```
POST /api/board/tasks/bulk-archive
{ "projectId": 12,            // optional; omitted = all projects
  "column": "triage",          // required; only "triage" accepted for now
  "before": "2026-08-04T00:00:00Z",  // required; column_moved_at cutoff
  "dryRun": true }             // count only, no writes
→ 200 { "matched": 231, "archived": 0 }
```

Same WHERE shape as the sweeper (including `origin IN ('session','llm')` and `worktree_path IS NULL`) plus the `projectId`/`before` narrowing. Non-dry-run emits one `task_updated` WS frame per archived id **or** — cheaper and acceptable — a single full-refetch signal; check how `useBoard.ts` reconciles (it refetches on reconnect and 60s tick; emitting nothing and letting the response trigger a client refetch is fine, document the choice in the handler comment).

### 2.3 Quick actions — UI

`web/src/workspace/TaskCard.tsx`: cards in `triage` render a compact action row:

- **Run** → `patchBoardTask(id, { boardColumn: 'todo' })` (the existing dispatch trigger — no new backend).
- **Plan** → `navigate('/p/' + projectSlug + '/planning?idea=' + encodeURIComponent(title + '\n\n' + prompt))`.
- **Dismiss** → `patchBoardTask(id, { boardColumn: 'archived' })`.

`web/src/pages/PlanningMode.tsx`: on mount, if the intake is idle (state `''`/`cancelled`) and `?idea=` is present in the URL, prefill the `idea` state (~line 70) with it and focus `ideaRef`; strip the param after consuming so a reload doesn't re-prefill.

`web/src/pages/Board.tsx`: when the triage column holds > 50 cards, render an amnesty banner: "N captured cards older than 7 days — Archive them". Clicking runs the bulk endpoint with `dryRun:true` first, shows the matched count in a confirm step, then executes. Add `bulkArchiveBoardTasks` to `web/src/api.ts` next to `patchBoardTask` (~line 956).

### 2.4 Surface staleness (already computed, never rendered)

`boardTaskDTO` already ships `staleness`/`stalenessReason` (`internal/api/tasks_board.go`, `annotateStaleness`). `TaskCard.tsx` renders a muted `stalenessReason` line on triage cards when present — this is the "why is this still here" hint that makes Dismiss an informed click.

> **Premise found false during execution (2026-08-11, confirmed by review):** `staleness.Classify` returns `KindLive` for any non-`running` status and `annotateStaleness` skips `KindLive` — a triage card is `queued`, so `stalenessReason` is structurally always empty there. The render line shipped as speced (harmless, dead today) rather than inventing a new heuristic in-phase. Follow-up filed: derive an inbox-specific staleness reason ("captured N days ago from session X, untouched") for queued triage cards.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/board-inbox-lifecycle cut from origin/main. Other agents commit to this checkout — stage explicit paths only.

Read first:
- tools/swarmery/internal/taskcap/taskcap.go (origins set, InsertCapturedTask, capture invariants)
- tools/swarmery/internal/ingest/capture.go (moveCapturedToReview / SweepSessionToReview — the worktree_path IS NULL guard you must mirror)
- tools/swarmery/internal/api/tasks_board.go (PATCH handler + timestamp formatting + boardTaskDTO), internal/api/routes.go (~line 131, requireLocalOrigin pattern)
- tools/swarmery/cmd/swarmery/main.go (~lines 1180–1260, existing background tickers)
- tools/swarmery/web/src/workspace/TaskCard.tsx, web/src/pages/Board.tsx, web/src/pages/PlanningMode.tsx (idea state ~line 70), web/src/api.ts (patchBoardTask ~956)
- The design in this doc (sections 2.1–2.4) — follow it exactly.

Tasks, in order:
1. TDD internal/taskcap/sweep.go per section 2.1: failing test first (in-memory sqlite via the store test helpers — see how taskcap_test.go builds its DB) covering: archives an idle session-origin triage card past TTL; leaves manual cards, non-triage cards, cards with worktree_path, and fresh cards untouched. go test ./internal/taskcap -v to FAIL, implement, PASS.
2. Wire the hourly ticker in cmd/swarmery/main.go with SWARMERY_INBOX_TTL (default 336h, 0 disables). Follow the surrounding tickers' shutdown pattern exactly.
3. TDD the bulk-archive handler per section 2.2 (route + handler + dryRun). Tests cover: dryRun counts without writing; real run archives and reports; column != "triage" → 400; missing before → 400. go test ./internal/api -run BulkArchive -v.
4. UI per sections 2.3–2.4: TaskCard triage action row (Run / Plan / Dismiss) + stalenessReason line; PlanningMode ?idea= prefill (consume + strip the param); Board amnesty banner with dry-run confirm; api.ts bulkArchiveBoardTasks.
5. Verify: cd tools/swarmery && go vet ./... && go test ./internal/taskcap ./internal/api. Do NOT run make test (pre-existing planrun TestHealStale hang). cd web && npm run build.
6. Commit conventionally (feat(swarmery): …), push, open PR to main titled "feat(swarmery): board inbox lifecycle — TTL sweep, amnesty, quick actions".
7. Do NOT run the amnesty against the live daemon — that is an operator step recorded in the acceptance criteria, not the executor's.

Report back: test names added, ticker wiring location, any deviation with reason.
```

## Acceptance criteria

- [x] `SweepStaleInbox` archives only `origin IN ('session','llm')` triage cards idle past TTL with `worktree_path IS NULL`; covered by tests for all four exclusion rules.
- [x] Hourly ticker wired in `cmd/swarmery/main.go`; `SWARMERY_INBOX_TTL=0` disables it; default 14 days.
- [x] `POST /api/board/tasks/bulk-archive` exists, localhost-only, `dryRun` counts without writing, rejects non-triage columns; covered by handler tests.
- [x] Triage cards show Run / Plan / Dismiss; Plan lands in Planning Mode with the idea textarea prefilled and the URL param consumed.
- [x] `stalenessReason` is visible on triage cards when set.
- [x] Amnesty banner appears above 50 triage cards and requires a dry-run-count confirm step.
- [x] `go vet` + targeted tests green; `npm run build` green; PR to `main` opened.
- [x] Operator step: amnesty executed against the live board (dry-run count checked first); triage column under 20 cards afterwards.

## Completion Report

**Status: DONE** — implemented 2026-08-11, independent review SPEC APPROVED / QUALITY APPROVED, PR [#216](https://github.com/atretyak1985/swarmery/pull/216) (`feat/board-inbox-lifecycle`, commits `61d4700` backend + `c27f242` web) open against `main`.

**What shipped**
- `internal/taskcap/sweep.go`: hourly TTL sweeper (`SWARMERY_INBOX_TTL`, default 336h, 0 disables; ticker at `cmd/swarmery/main.go:1255`), archives captured (`session`/`llm`) triage cards idle past TTL, never touches manual cards or dispatcher-owned rows.
- `POST /api/board/tasks/bulk-archive` (localhost-only): explicit `before` cutoff, `dryRun` counts without writing, triage-only. Shares the predicate with the sweeper via `taskcap.StaleInboxWhere` / `InboxIdleSince` constants — the two paths cannot drift (reviewer's standout finding; `TestBulkArchiveExclusions` mirrors `TestSweepStaleInboxExclusions` case-for-case).
- Triage quick actions on `TaskCard`: **Run** (→ todo/dispatch), **Plan** (→ `/p/<slug>/planning?idea=…`, PlanningMode prefills and strips the param), **Dismiss** (→ archived). Amnesty banner on Board above 50 triage cards with a dry-run-count confirm step.
- Bonus fix: pre-existing `TaskCard` keydown bug (outer `role="button"` `preventDefault()` made every nested control keyboard-unreachable).

**Verification:** 15 new tests (taskcap 3 tests/8 cases, api 5, vitest 7); `go vet ./...` clean; targeted packages green (reviewer re-ran independently); `npm run build` green.

**Deviations (all accepted by review as justified):** predicate keys on `COALESCE(column_moved_at, created_at)` — the doc's literal SQL would have archived **zero** cards (captured rows never get `column_moved_at`); design note corrected in §2.1. `ttl<=0` guarded inside the sweeper. Banner also requires ≥1 eligible card.

**Deferred / follow-ups:**
1. ~~Operator step~~ **DONE 2026-08-11**: daemon redeployed (`0.2.0-214-g4018a4f`, migration 51); amnesty dry-run matched 237 → executed 237 archived; triage now 12 cards (target <20 met).
2. §2.4 premise false: `stalenessReason` is structurally empty on `queued` triage cards (`staleness.Classify` → KindLive for non-running). Follow-up: inbox-specific idle reason ("captured N days ago, untouched").
3. New ticker (and the pre-existing 24h/30m loops) has no `ctx.Done()` graceful-shutdown select — inherited pattern, fix all three together.
4. PlanningMode `?idea=` seed gates on `wizardOpen`, not the doc's literal idle-states list — behaviorally fine (reviewer), noted for the record.

**Re-verification (2026-08-11, second executor dispatch):** a later headless run was dispatched against this phase and found it already complete — PR [#216](https://github.com/atretyak1985/swarmery/pull/216) still OPEN on `feat/board-inbox-lifecycle` with exactly the two reported commits (`61d4700`, `c27f242`) and all 13 files (sweeper + tests, amnesty handler + tests, ticker wiring, TaskCard/Board/PlanningMode/api.ts). No code was re-executed or duplicated; the only unticked criterion remains the operator-only live-board amnesty, which the phase doc explicitly forbids the executor from running and which requires merge + deploy first.
