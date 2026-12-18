# Phase 3 — Ingest: TodoWrite + session-card capture into Triage

**Repo:** /Volumes/Work/swarmery
**Branch:** `feat/board-capture-ingest` (off `dev`, after phase 1 merges)
**Depends on:** phase 1 (`insertCapturedTask`, provenance columns)
**Estimate:** 1 day

## Objective

While the ingest pipeline tails live session transcripts, capture tasks onto the Board as **suggested** cards (`board_column='triage'`, `origin='session'`, "from session" badge rendered in phase 5):

1. **TodoWrite items** — each todo in a `TodoWrite` tool call becomes one card, deduped forever by `capture_key`.
2. **Session-card fallback** — an interactive session that ends having produced **zero** captured todos gets one card built from its first user prompt.

Dispatched runs, subagent sidechains, and System-project sessions never produce cards.

## Design

### Capture module — new file `tools/swarmery/internal/ingest/capture.go`

Keep capture logic out of the main ingest loop body; the loop only calls two hooks. Study `internal/ingest/ingest.go` first to find:
- where assistant-turn `tool_use` blocks are decoded per JSONL line (the hook point for todos);
- where a session's status transitions to `completed`/`killed` (the hook point for the fallback card);
- how the ingest struct reaches `*sql.DB` and the notification `Bus` (`ingest/bus.go`, `NoteTaskUpdated` l.21).

**Hook A — `CaptureTodos(sessionRow, toolUseBlock)`:**
- Cheap gate FIRST: `if block.Name != "TodoWrite" { return }` — no JSON decode of `input` for other tools (hot path).
- Decode `input.todos[]` (`content`, `status`, `activeForm`).
- Skip the whole session when: it is a sidechain/subagent transcript; its project `isSystem` (see the System-project handling added 2026-07-27 in `internal/api`/ingest heal — reuse the same predicate); it has an explicit dispatch link (`tasks.dispatch_session_uuid = session uuid` exists, or `task_sessions` row with `link_source='explicit'`). Cache the skip decision per session in memory — one SQL check per session, not per line.
- For each todo: `capture_key = "todo:" + sessionUUID + ":" + sha1(normalizedContent)[:12]` (normalize: trim, collapse whitespace, lowercase). Call `api.insertCapturedTask` — wait: `insertCapturedTask` lives in package `api`; to avoid an ingest→api import cycle, MOVE the helper decision here: implement the insert in `internal/ingest/capture.go` as plain SQL matching phase 1's helper semantics, and have phase 1's `insertCapturedTask` shared via a small neutral package IF an import cycle exists (check: does `api` import `ingest` today? yes — `AttachBus(b *ingest.Bus)`). Therefore: put the canonical `InsertCapturedTask` in a new tiny package `internal/taskcap` (db-only, no deps) and have BOTH `api` (phase-1 helper) and `ingest` call it. If phase 1 already merged with the helper inside `api`, refactor-move it to `internal/taskcap` in this phase and update the phase-1 call site.
- Card fields: title = todo `content` truncated to 120 chars; prompt = todo content + `\n\n---\nCaptured from session <uuid>` + first user prompt excerpt (≤2000 chars) when available; project = session's project; `origin='session'`, `origin_session_id`, `board_column='triage'`.
- On real insert: publish `Notification{Type: NoteTaskUpdated, TaskID: id}` on the bus.

**Hook B — `CaptureSessionCard(sessionRow)`** (fired when session status becomes `completed` or `killed`):
- Same skip rules as Hook A, plus: skip if any `capture_key LIKE 'todo:<uuid>:%'` card exists for this session (todos already captured), skip if the session has zero assistant turns.
- `capture_key = "sess:" + sessionUUID` (idempotent by index).
- Title = first line of the first user prompt, truncated to 120 chars; prompt = full first user message (≤4000 chars) + provenance footer as above.

### Not in scope

- No automatic column movement (phase 4).
- No UI (phase 5).
- No LLM extraction (phase 6).

### Test fixtures

`tools/swarmery/testdata/fixtures/` already holds transcript JSONL fixtures — add: (a) a session with one TodoWrite call containing 3 todos; (b) the same TodoWrite replayed (updated statuses) — must not duplicate cards; (c) a dispatched session (uuid matching a task's `dispatch_session_uuid`) with todos — zero cards; (d) a todo-less session that completes — one `sess:` card.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Create branch feat/board-capture-ingest off dev (phase 1 merged — verify tasks.capture_key exists). Work only under tools/swarmery/.

Read first:
- tools/swarmery/internal/ingest/ingest.go — WHOLE file; locate (1) per-line tool_use decoding, (2) session status transition to completed/killed, (3) how *sql.DB and the Bus are reachable.
- tools/swarmery/internal/ingest/bus.go (NoteTaskUpdated)
- tools/swarmery/internal/api/tasks_board.go — insertCapturedTask from phase 1 (you will move its core to internal/taskcap)
- The System-project predicate (isSystem) added 2026-07-27 — grep for isSystem in internal/.
- tools/swarmery/testdata/fixtures/ — existing transcript fixture format and how ingest tests load them.

Tasks:
1. Create internal/taskcap with InsertCapturedTask(db, Input) (int64 id, bool inserted, error): source='queue', board_column='triage', normal priority, minted T-xxxxxx external id (move/copy newBoardExternalID logic or export it), ON CONFLICT(capture_key) DO NOTHING. Refactor the phase-1 api helper to delegate to it. No api<->ingest import cycle.
2. Create internal/ingest/capture.go with CaptureTodos and CaptureSessionCard per the phase doc: name-gate before JSON decode, per-session cached skip rules (sidechain, System project, explicit dispatch link), capture_key formats 'todo:<uuid>:<sha1-12>' and 'sess:<uuid>', card field mapping, bus publish on real insert only.
3. Wire the two hooks into the ingest loop at the located points. The hooks must be no-ops on any error path (log at debug, never fail ingest).
4. Add the four fixtures from the phase doc and ingest-level tests asserting: 3 cards from 3 todos; replay adds 0; dispatched session adds 0; todo-less completed session adds exactly 1 'sess:' card with title from the first user prompt.

Verify:
- cd tools/swarmery && make test
- git status in your worktree before finishing; conventional commit (feat(swarmery): ...).

Report back: exact hook locations (file:line), the taskcap API, fixture names, test names, and any deviation.
```

## TICK CONTRACT

Whoever executes this phase (agent **or** human in a manual session) MUST tick the acceptance-criteria checkboxes below in THIS file (`- [ ]` → `- [x]`) as each criterion is verified, in the same commit/session as the work. Do not report completion without ticking.

## Acceptance criteria

- [x] `internal/taskcap.InsertCapturedTask` exists; both `api` and `ingest` use it; no import cycle (`go vet ./...` clean). — `go list -deps ./internal/ingest` contains no `api`; phase 1's `insertCapturedTask` is now a thin delegate and `capturedTaskInput` an alias, so all phase-1 tests pass unmodified.
- [x] TodoWrite todos in a live-session fixture produce one Triage card each, `origin='session'`, `origin_session_id` set, correct `capture_key`; replaying the transcript produces zero new cards. — `TestCaptureTodosCreatesTriageCards` + `TestCaptureTodosReplayAddsNothing` (replay fixture jitters whitespace/case and advances statuses, so it also proves the normalization).
- [x] Dispatched-run, sidechain, and System-project sessions produce zero cards (tests for at least dispatched + System). — `…SkipsDispatchedSession` (2 subtests), `…SkipsSystemProject`, `…SkipsSidechain` (with a positive control). Skip decision cached per session, one SQL check per session rather than per line.
- [x] A completed session with no captured todos produces exactly one `sess:<uuid>` card; a session WITH captured todos produces no fallback card. — `TestCaptureSessionCardFallback`, `…SkippedWhenTodosCaptured`, `…OnStatusTicker`; **and** the `killed` half of Hook B, added in the fix round: `TestKillSession_CapturesSessionCard`.
- [x] Non-TodoWrite tool calls take the early-return path before any input JSON decode (verified by code review / benchmark note in the report). — the name check is literally the first statement of `captureTodos`; `TestCaptureTodosShortCircuitsNonTodoWrite` proves it structurally with a nil `tx` + invalid-JSON input (anything below the gate would nil-panic), then asserts the skip query never ran either. Reviewer confirmed the probe is not vacuous.
- [x] Each real insert publishes exactly one `task_updated`; replays publish none. — `taskcap` publishes nothing (callers own delivery); ingest publishes post-commit via `res.CapturedTaskIDs`; both call sites gate on `inserted`. Repeat-kill asserted to emit zero frames.
- [x] `make test` green; coverage floor met. — `go vet ./...` clean; full `go test ./...` zero FAIL lines; gated coverage **80.3%** vs floor 70.0.

## Completion Report

**Status:** Done — spec ✅ / quality ✅ (independent review; 1 Important finding fixed and re-reviewed, criterion 4 re-verified MET)
**Executed by:** @implementation-agent (leaf) + a fix executor → reconciled, re-verified and committed by the run-plan controller
**Date:** 2026-08-01
**Commit:** `00d4bc5` — feat(swarmery): capture session tasks onto the board as suggested cards (branch `swarm/plan-67`)

### What shipped

Live sessions now seed the Board. While ingest tails a transcript, each `TodoWrite` item becomes one suggested Triage card (`origin='session'`), and a session that ends having captured zero todos gets a single fallback card built from its first user prompt. Capture is permanently idempotent, and dispatched runs, sidechains and System-project sessions never produce cards.

| File | Change |
|---|---|
| `internal/taskcap/taskcap.go` (new) | +160 — `InsertCapturedTask`, `ValidOrigin`, `NewExternalID`; db-only, zero internal deps |
| `internal/ingest/capture.go` (new) | +353 — Hook A `captureTodos`, Hook B `CaptureSessionCard`, skip rules, key derivation |
| `internal/ingest/{ingest,pipeline,tail}.go` | +43 — hook call sites + `CapturedTaskIDs` plumbing, publish post-commit |
| `internal/api/tasks_board.go` | −91 net — phase-1 helper becomes a delegate to `taskcap` |
| `internal/api/prockill.go` | +27 — the `killed` half of Hook B (fix round) |
| tests + 4 fixtures | +1000 — `capture_test.go`, `taskcap_test.go`, `tasks_board_taskcap_test.go`, `prockill_capture_test.go` |

**The taskcap split is the load-bearing decision.** `api` already imports `ingest` (`AttachBus`), so `ingest` calling phase 1's helper directly would have been a cycle. `taskcap` takes a `DB` interface satisfied by both `*sql.DB` and `*sql.Tx`, which lets ingest capture *inside* the tail transaction while the API captures outside it.

### Verification (re-run by the controller on the reconciled tree)

- `go vet ./...` clean; full `go test ./...` zero FAIL lines; gated coverage **80.3%** vs floor 70.0.
- `TestKillSession_CapturesSessionCard` confirmed to actually run and pass (not skipped), standalone and under `-race`.

### Reconcile note (this phase's real risk)

The executor was force-isolated onto a base carrying a large multi-account ingest rework (`4fbc889`) that this branch does **not** have, so its hooks were written against newer ingest code. The controller reconciled hunk-by-hunk and had to adapt two test call sites to this branch's older API: `TailFile` (the newer base has an extra `originRoot` param; the test passed `""`, the default) and `Config.ProjectsRoots []string` → `ProjectsRoot string`. Both adaptations were independently reviewed as semantically faithful, and every hook was confirmed to have landed at the correct *semantic* location — not merely to have applied cleanly by line context.

### Deviations from the plan's design

1. **`killed` was initially unwired** — caught in review as a permanent structural hole (killed rows never re-enter `RecomputeStatuses`, whose query is `WHERE status IN ('active','idle')`). Fixed in a second round at the only site that can fire it, `prockill.go`, with an idempotency test. Criterion 4 re-verified MET.
2. **Rune-safe `clip` instead of the package's byte-wise `truncate`** for titles — a 120-byte cut lands mid-rune for Cyrillic and would store invalid UTF-8.
3. The doc's `isSystem` predicate **does not exist**; the real rule is `projects.path == ingest.SystemDir()`. Implemented as a local `isSystemProjectPath`, logic-identical to the two existing API call sites.

### Carried forward / deferred

- **Follow-up (Important, deliberately not fixed here):** `CaptureSessionCard` runs synchronously before `w.WriteHeader(202)` on the kill path, so an operator's kill ack is gated on up to 5 DB round-trips over a `SetMaxOpenConns(1)` pool. Capture errors are fully swallowed and cannot fail the kill, so this is latency, not correctness. Deferred on purpose: moving it to a goroutine (mirroring `escalateKill`) would force the deterministic test to poll, trading a real regression guarantee for a latency nicety. Fix location if prioritized: `prockill.go`, after `WriteHeader`.
- **Minor:** the `todo:<uuid>:%` LIKE patterns interpolate a session UUID without `ESCAPE`; unreachable given how UUIDs are generated.
- **Minor:** a mid-batch `InsertCapturedTask` error abandons the remaining todos in that `TodoWrite` block (offset still advances). Safe for the realistic schema/storage failure modes; a non-systemic per-row failure would drop the rest.
