# Phase 4 — Capture lifecycle sync: auto-move accepted cards to In Review

**Repo:** /Volumes/Work/swarmery
**Branch:** `feat/board-capture-lifecycle` (off `dev`, after phase 3 merges)
**Depends on:** phase 3 (capture hooks, `origin`/`origin_session_id`)
**Estimate:** 0.5 day

## Objective

Once the user accepts a captured card into **In Progress**, the daemon tracks the source session and auto-moves the card to **In Review** on either signal (user chose "both"):

- **Signal 1:** the source todo's TodoWrite status flips to `completed`.
- **Signal 2:** the source session's status becomes `completed` or `killed`.

Rework stays fully manual: from In Review the user drags the card back (to `in_progress` or `todo`) or to `done`. No auto-feedback, no auto-dispatch — a captured card dragged to `todo` becomes dispatchable through the existing dispatcher path, which is the intended rework-by-agent escape hatch.

## Design

### Scope guard (the whole safety story)

Auto-move applies ONLY to rows where **all** hold: `origin != 'manual'`, `board_column = 'in_progress'`, `origin_session_id` matches the signaling session. Dispatcher-owned cards (`origin='manual'`, moved by `dispatch/service.go` exit routing) are never touched — the two state machines stay disjoint by the `origin` column.

### Implementation — extend `internal/ingest/capture.go` (phase 3 file)

**Signal 1** — inside `CaptureTodos`: phase 3 already decodes every TodoWrite replay. When a todo's status is `completed`, look up the card by its `capture_key` (`todo:<uuid>:<sha1-12>` — same normalization); if found and in `in_progress`, move it:

```go
// moveCapturedToReview moves one captured card in_progress → in_review; no-op otherwise.
func moveCapturedToReview(db *sql.DB, captureKey string) (moved bool, taskID int64, err error)
```

`UPDATE tasks SET board_column='in_review', column_moved_at=<now RFC3339> WHERE capture_key=? AND board_column='in_progress' AND origin != 'manual'` — then, if `changes()==1`, publish `NoteTaskUpdated`. Single UPDATE = race-safe against a concurrent user drag (last write wins, WS frame reconciles the UI; the 60s reconcile net in `web/src/lib/ws.ts` l.85–88 covers dropped frames).

**Signal 2** — inside `CaptureSessionCard`'s trigger point (session → `completed`/`killed`): before the fallback-card logic, sweep all cards of that session:

`UPDATE tasks SET board_column='in_review', column_moved_at=? WHERE origin_session_id=? AND board_column='in_progress' AND origin != 'manual'` — collect affected ids (SELECT first, then UPDATE, inside one transaction) and publish one `task_updated` per moved card.

### Interaction notes

- `legalTransition` (`internal/api/tasks_board.go` l.99–107) governs only HTTP PATCH; these daemon-side UPDATEs bypass it deliberately (same pattern as dispatcher moves). `in_progress → in_review` is legal anyway.
- Cards still in `triage`/`todo` when the session ends are left where they are — suggestions don't expire.
- `done`/`archived` cards are never resurrected (the WHERE clause guarantees it).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Create branch feat/board-capture-lifecycle off dev (phase 3 merged — internal/ingest/capture.go exists). Work only under tools/swarmery/.

Read first:
- tools/swarmery/internal/ingest/capture.go (phase 3: CaptureTodos, CaptureSessionCard, skip rules, capture_key format)
- tools/swarmery/internal/api/tasks_board.go l.99–107 (legalTransition — HTTP-only, for context)
- tools/swarmery/internal/dispatch/service.go exit routing (~l.656–700) — the pattern for daemon-side column moves + publish
- Phase 3 test fixtures under tools/swarmery/testdata/fixtures/

Tasks:
1. Implement moveCapturedToReview(db, captureKey) per the phase doc (single guarded UPDATE, publish on changes()==1) and call it from CaptureTodos for todos with status 'completed'.
2. Implement the session-end sweep in the CaptureSessionCard trigger path: SELECT ids then guarded UPDATE in one tx for origin_session_id=? AND board_column='in_progress' AND origin != 'manual'; publish task_updated per moved id.
3. Tests: (a) todo completed → card in in_progress moves to in_review, column_moved_at stamped, one publish; (b) todo completed while card in triage → no move, no publish; (c) session killed with two accepted cards + one triage card → exactly the two move; (d) origin='manual' card with a matching origin_session_id (construct directly in SQL) never moves; (e) replaying the completed-todo transcript after the move → zero additional publishes.

Verify:
- cd tools/swarmery && make test
- git status in your worktree before finishing; conventional commit (feat(swarmery): ...).

Report back: test names and confirmation that dispatcher-owned tasks are provably excluded (point to the WHERE clause + test d).
```

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] Completed source todo moves its accepted (`in_progress`) card to `in_review` with `column_moved_at` stamped and exactly one `task_updated` publish; idempotent on transcript replay. — `moveCapturedToReview` (`capture.go:246`), a single guarded UPDATE gated on `RowsAffected`; `TestCompletedTodoMovesAcceptedCardToReview`, `TestCompletedTodoMoveIsIdempotent`, `TestCompletedTodoMovesAcceptedCardFromTranscript`.
- [x] Session end (`completed`/`killed`) sweeps all of that session's accepted captured cards to `in_review`; cards in `triage`/`todo`/`done`/`archived` untouched. — `SweepSessionToReview` (`capture.go:317`), SELECT-then-UPDATE in one tx; `TestSweepSessionToReviewMovesOnlyAcceptedCards` (table over every other column + another session), `…OnStatusTicker`, `TestKillSession_SweepsAcceptedCardsToReview`.
- [x] `origin='manual'` rows are never auto-moved (explicit test). — `AND origin != 'manual'` in all three statements; `TestAutoMoveNeverTouchesDispatcherOwnedCards`. **Mutation-verified twice independently** (first reviewer and controller): stripping the conjunct turns the test red.
- [x] Manual rework path verified in tests at the API level: PATCH `in_review → in_progress` and `in_review → todo` both succeed (existing `legalTransition` permits them — regression assert). — `TestBoardReworkOutOfInReview` drives a real `httptest` server (not a bare helper), plus `TestLegalTransitionPermitsReworkOutOfInReview`.
- [x] `make test` green; coverage floor met. — `go vet ./...` clean; full `go test ./...` zero FAIL lines; gated coverage **80.3%** vs floor 70.0.

## Completion Report

**Status:** Done — spec ✅ / quality ✅ (independent review; 1 **Critical** found, fixed, and re-reviewed APPROVED)
**Executed by:** @implementation-agent (leaf) + a fix executor → reconciled, independently mutation-verified and committed by the run-plan controller
**Date:** 2026-08-01
**Commit:** `07ddd1f` — feat(swarmery): auto-move accepted capture cards to In Review (branch `swarm/plan-67`)

### What shipped

Accepted captured cards now follow their source session automatically. Once a user drags a suggested card into **In Progress**, it moves itself to **In Review** on either signal: the source todo flipping to `completed`, or the source session going terminal (`completed`/`killed`). Rework stays fully manual.

| File | Change |
|---|---|
| `internal/ingest/capture.go` | +178 — `moveCapturedToReview` (signal 1, on the tx handle) and `SweepSessionToReview` (signal 2, own tx, post-commit) |
| `internal/ingest/{ingest,pipeline,tail}.go` | +41 — signal-2 call site on the `completed` transition; moved cards ride the existing `capturedTaskIDs` publish channel |
| `internal/api/prockill.go` | +17 — signal-2 call site on the `killed` path |
| tests (3 new files) | +735 — lifecycle, kill-path, and API rework regression |

### The safety story (this phase's entire point)

The capture and dispatcher state machines must stay disjoint. That takes **two** conjuncts on all three auto-move statements, not one:

```sql
WHERE … AND board_column = 'in_progress' AND origin != 'manual' AND worktree_path IS NULL
```

`origin != 'manual'` alone was **not sufficient**, and review caught it as a Critical. On the plan's own documented rework path — card dragged `in_review → todo`, then re-admitted by the dispatcher — the row keeps `origin='session'`, `origin_session_id` and `capture_key` forever: `admit()` never clears them and the board PATCH handler explicitly refuses to patch them. A transcript re-tail or the source session going terminal would then flip a **live dispatcher run** (`status='running'`, worktree held) to `in_review`, losing the dispatcher's own run.

`worktree_path IS NULL` closes it, and is the right discriminator rather than a proxy: the dispatcher itself defines a live slot as exactly `worktree_path IS NOT NULL AND board_column='in_progress'` (`liveWorktreeCount`), so with the column already pinned the new conjunct is that set's exact complement. `admit()` writes `board_column` and `worktree_path` in ONE statement, so there is no NULL window; every path that leaves a worktree in place while moving off `in_progress` changes the column in the same statement. `dispatch_session_uuid` was rejected (never cleared — means "ever dispatched", so `HealStale` would permanently disqualify a card) and `status != 'running'` was rejected (a second writer in `api/epic_lifecycle.go`; `HealStale` resets status but leaves `worktree_path` set).

### Verification (re-run by the controller on this tree)

- `go vet ./...` clean; full `go test ./...` zero FAIL lines; gated coverage **80.3%** vs floor 70.0.
- **Mutation-verified by the controller independently**, not taken on report: replacing `AND worktree_path IS NULL` with `AND 1=1` in a /tmp copy turns the guard test red — `completed todos announced [1 2], want exactly [2]` and `sweep returned [1 2], want exactly [2]`. The re-reviewer additionally inverted the predicate to `IS NOT NULL` and confirmed the positive controls catch that too, so the tests are not tautological.

### Deviations from the plan's design

1. **`moveCapturedToReview(q dbtx, …)` takes an interface, not the doc's `*sql.DB`.** Signal 1 runs inside the tail transaction and `store.Open` caps the pool at one connection — a `*sql.DB` query there deadlocks. `dbtx` is satisfied by both `*sql.Tx` and `*sql.DB`, mirroring phase 3's `taskcap.DB`.
2. **Signal 2 lives in a new exported `SweepSessionToReview` rather than inside `CaptureSessionCard`** as the Design text says. Verified necessary: `CaptureSessionCard` early-returns as soon as the session has any `todo:` card — precisely the case where the sweep matters most. Reviewer ruled this a justified improvement.
3. **`worktree_path IS NULL` added to all three predicates** — not in the plan at all; it is the Critical fix above.

### Carried forward / deferred

- **Minor:** a regression of the `dbtx` discipline manifests as a test *hang* rather than a fast failure (caught eventually by `go test`'s 10-minute timeout). Acceptable, but a context-bounded query would give an instant signal if CI cost matters.
- **Minor:** the new guard can produce false *negatives* only — a card genuinely holding a dispatcher worktree that a user hand-drags back to `in_progress` will not auto-move. It can never let an auto-move race a live run, which is the safe failure direction.
