# Phase 1 — Entrypoint capture + awaiting_reply detector
Status: Pending
**Covers:** SC-1, SC-2
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/needs-you-p1-awaiting-detector` off `main` · **Depends on:** — · **Parallel with:** phase 2 · **Estimate:** 0.5–1 day

## Goal

Sessions that ended their turn and wait for a plain-text operator reply get `sessions.status='awaiting_reply'`; it clears on the next transcript batch; headless runs never enter it.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/store/migrations/0095_session_entrypoint.sql` (number: see README "Migration numbers")
- Create `tools/swarmery/internal/store/migrate_session_entrypoint_test.go`
- Modify `tools/swarmery/internal/ingest/record.go` (add `Entrypoint string \`json:"entrypoint"\``)
- Modify `tools/swarmery/internal/ingest/ingest.go` (stamp entrypoint in the session upsert ~L350 INSERT and ~L448 UPDATE)
- Modify `tools/swarmery/internal/ingest/status.go` (Thresholds.AwaitAfter + detector pass)
- Create `tools/swarmery/internal/ingest/awaiting_test.go`
- Modify `tools/swarmery/internal/procwatch/ticker.go` (IN-lists at L39 and L138 add `'awaiting_reply'`)
- Modify `tools/swarmery/cmd/swarmery/main.go` (`pipelineFlagsWithRoots`, ~L443: `--awaiting-after` flag)
- Modify `tools/swarmery/internal/api/handlers.go` sessionDTO only if it enumerates statuses (grep first)
- Modify `tools/swarmery/web/src/api/types.ts:17` (`SessionStatus` += `'awaiting_reply'`), `web/src/lib/sessionsView.ts` (maps at ~L21/L29/L94), `web/src/pages/Sessions.tsx:312`, `web/src/pages/SessionDetail.tsx:71`, `web/src/pages/Plans.tsx:1866`, `web/src/lib/sessionState.ts` (treat `awaiting_reply` as `running`), `web/src/components/SessionCard.tsx:152` (tone `waiting`) — only so the type-checker stays green

## Implementation Details

Migration (additive, no backfill):
```sql
-- entrypoint: the transcript envelope's `entrypoint` ('cli' | 'sdk-cli' | 'claude-desktop' | …).
-- '' = unknown (rows ingested before this column). 'sdk-cli' = headless -p / SDK run.
ALTER TABLE sessions ADD COLUMN entrypoint TEXT NOT NULL DEFAULT '';
```
Ingest: collect the first non-empty `r.Entrypoint` of the batch (same place `cwd`/`branch` are collected); UPDATE uses `entrypoint = CASE WHEN entrypoint = '' THEN ? ELSE entrypoint END` (first-wins, like `account`).

Detector — add to `Thresholds`: `AwaitAfter time.Duration` (default `3 * time.Minute`, `orDefaults` fills it). In `RecomputeStatuses` widen the scan to `status IN ('active','idle','awaiting_reply')` and add `entrypoint` to the SELECT. Per row, after computing the time-based `want`:
```go
// awaitingCandidate: interactive, alive-or-unknown, quiet ≥ AwaitAfter.
if entrypoint != "sdk-cli" && procState.String != procwatch.StateDead &&
	age >= t.AwaitAfter && want != "completed" && lastTurnAwaitsReply(db, id) {
	want = "awaiting_reply"
}
// an awaiting row with an alive process never ages to completed (existing cap applies)
```
`lastTurnAwaitsReply(db, sessionID) bool` is ONE query: the newest main-thread turn (`agent_name IS NULL`, `ORDER BY seq DESC LIMIT 1`) has `role='assistant' AND stop_reason='end_turn'`; AND no `events` row for the session with `type IN ('tool_call','subagent_start','skill_use') AND status IS NULL` whose `turn_id` is that turn; AND no `permission_requests` row `status='pending'` for the session. Unknown-liveness rows (`proc_state` NULL/unknown) still close to `completed` after `Idle` (existing branch wins because `want == "completed"` is excluded above).

Interplay to preserve: ingest upsert already overwrites any status except `waiting_approval|killed` (`ingest.go:451`) — do NOT add `awaiting_reply` to that protected list; that is how it clears on the next user message. `pipeline.recomputeStatuses` already publishes `session_updated` for each change — no new WS type.

Flag: `fs.DurationVar(&cfg.Thresholds.AwaitAfter, "awaiting-after", 3*time.Minute, "quiet time after an end_turn before an interactive session counts as awaiting the operator's reply")`.

## Copy-paste Agent Prompt

```
You are implementing phase 1 of the needs-you-queue plan in /Volumes/Work/swarmery
(Go daemon tools/swarmery). Work in a fresh worktree: git worktree add ../swarmery-p1 -b feat/needs-you-p1-awaiting-detector main

READ FIRST (conventions): tools/swarmery/internal/ingest/status.go, tools/swarmery/internal/ingest/ingest.go
(L300-470 session upsert, L570-640 assistant/stop_reason), tools/swarmery/internal/ingest/record.go,
tools/swarmery/internal/ingest/status_liveness_test.go (test style), tools/swarmery/internal/procwatch/ticker.go,
tools/swarmery/internal/store/migrations/0090_session_launch_account.sql + migrate_session_launch_account_test.go,
tools/swarmery/web/src/lib/sessionState.ts, tools/swarmery/web/src/lib/sessionsView.ts.
Plan doc with the design: this phase doc (Implementation Details).

TASKS
1. Migration: take the next free number (0095 reserved; check main AND `git ls-tree --name-only origin/perf/overview-series tools/swarmery/internal/store/migrations/`); add sessions.entrypoint TEXT NOT NULL DEFAULT ''. Add a migrate test mirroring migrate_session_launch_account_test.go.
2. Ingest: parse `entrypoint` in record.go; stamp it first-wins on INSERT and UPDATE. Test: a batch with entrypoint "sdk-cli" stores it; a later batch with "cli" does not overwrite.
3. Detector: Thresholds.AwaitAfter + lastTurnAwaitsReply + RecomputeStatuses changes as designed. Tests in internal/ingest/awaiting_test.go (table-driven) covering: (a) cli + end_turn + quiet 4m + proc running → awaiting_reply; (b) same but sdk-cli → idle; (c) last turn stop_reason tool_use → idle; (d) open tool_call event → idle; (e) pending permission_request → not awaiting; (f) quiet 1m → not awaiting; (g) proc dead → never awaiting; (h) awaiting row + new ingest batch with a user prompt → status leaves awaiting_reply; (i) awaiting row, proc NULL, quiet > 30m → completed; (j) awaiting row, proc running, quiet 3h → stays awaiting_reply.
4. procwatch/ticker.go: add 'awaiting_reply' to both IN-lists; test that a dead pid flips an awaiting_reply row to completed.
5. main.go: --awaiting-after flag.
6. Web type-only: add 'awaiting_reply' to SessionStatus and every exhaustive Record/map so `npm run build` passes; sessionState() returns 'running' for it; SessionCard tone 'waiting'. No new UI (phase 5). Formatter: biome only, NEVER npx prettier.
7. grep -rn "'active','idle'" tools/swarmery/internal and decide per hit whether awaiting_reply belongs; list each decision in the Completion Report.

DO NOT: add a '?' heuristic gate; touch internal/approvals; add a WS event type; implement any reply delivery.

VERIFY (run each, paste output tail):
  go -C /Volumes/Work/swarmery-p1/tools/swarmery test ./internal/ingest ./internal/procwatch ./internal/store
  make -C /Volumes/Work/swarmery-p1/tools/swarmery test
  npm --prefix /Volumes/Work/swarmery-p1/tools/swarmery/web run build
  npm --prefix /Volumes/Work/swarmery-p1/tools/swarmery/web test

TICK CONTRACT: at start flip this doc's `Status:` to `In progress`. Before your first edit, add a
`kind: posterior` yaml block beside the prior in `## Forecast`. The moment a task's verification passes,
edit THIS phase doc (by the path your execution contract gave you) and flip each Acceptance Criteria
checkbox it satisfies `- [ ]` → `- [x]` — one edit per task, never batched. When the last box is ticked,
fill `## Completion Report` (≤50 lines): what shipped, commits, verification output, deviations, a
"Where reality diverged" paragraph if the posterior missed, and the three MANDATORY fields
**Blocked calls**, **Delegation cost**, **What would have made this cheaper** — exact wording in
/Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md;
each is written out even when empty ("none" / "Nothing, it was already minimal").

REPORT BACK: branch, commit SHAs, migration number used, test counts, the IN-list decisions from task 7.
Commit with conventional commits (feat(swarmery): …); do not push or open a PR unless told.
```

## Dependencies

None. Runs in parallel with phase 2 (different migration number, different packages).

## Acceptance Criteria

- [x] Migration file adding `sessions.entrypoint` exists and `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/store` passes (collision test included).
- [x] Ingest stamps entrypoint first-wins; test in `internal/ingest` proves `sdk-cli` is not overwritten by a later `cli` batch.
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/ingest -run Awaiting` passes with all ten cases (a)–(j).
- [x] `grep -n "awaiting_reply" /Volumes/Work/swarmery/tools/swarmery/internal/procwatch/ticker.go` shows both IN-lists; dead-pid test passes.
- [x] `grep -n "awaiting-after" /Volumes/Work/swarmery/tools/swarmery/cmd/swarmery/main.go` returns the flag.
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` exits 0 with `'awaiting_reply'` in `web/src/api/types.ts`.
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0.

## Notes

`stop_sequence` (164 last turns in the sample) is not treated as awaiting — it is what headless runs with sentinels end on. Pre-migration sessions have `entrypoint=''` and are eligible only through the liveness rule.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T12:00:00Z
areas: [internal/ingest, internal/procwatch, internal/store, cmd/swarmery, web/src/lib]
files: [internal/ingest/status.go, internal/ingest/ingest.go, internal/ingest/record.go, internal/procwatch/ticker.go, internal/store/migrations/0095_session_entrypoint.sql]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["status IN-lists elsewhere silently exclude awaiting_reply", "turns.agent_name NULL assumption for main thread"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-06T00:00:00Z
areas: [internal/ingest, internal/procwatch, internal/store, internal/wtjanitor, cmd/swarmery, web/src/lib, web/src/pages, web/src/components, web/src/api]
files: [internal/store/migrations/0095_session_entrypoint.sql, internal/store/migrate_session_entrypoint_test.go, internal/ingest/record.go, internal/ingest/ingest.go, internal/ingest/status.go, internal/ingest/awaiting_test.go, internal/procwatch/ticker.go, internal/procwatch/ticker_test.go, internal/wtjanitor/liveness.go, cmd/swarmery/main.go, web/src/api/types.ts, web/src/lib/sessionsView.ts, web/src/lib/sessionState.ts, web/src/pages/Sessions.tsx, web/src/pages/SessionDetail.tsx, web/src/pages/Plans.tsx, web/src/components/SessionCard.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["make test may hang on planrun TestHealStale (known pre-existing)", "wtjanitor nonTerminalStatuses is a status list the grep in task 7 misses — would treat awaiting_reply as terminal", "proc_state NULL + awaiting must still close to completed after Idle"]
confidence: 0.8
```

## Completion Report

**Shipped** — `awaiting_reply` session status. Commit `565fd468` on `feat/needs-you-p1-awaiting-detector`, PR #470 (open). 13 files modified (+154/−43), 6 new (migration `0095_session_entrypoint.sql`, `ingest/awaiting_test.go`, `procwatch/ticker_awaiting_test.go`, `store/migrate_session_entrypoint_test.go`, `wtjanitor/liveness_test.go`, `web/src/lib/sessionState.test.ts`).

**Verification**
- `go test ./internal/ingest -run Awaiting -v` — all cases (a)–(j) plus pre-migration cases pass; (h) end to end through `TailFile`.
- `go test ./internal/ingest ./internal/procwatch ./internal/wtjanitor ./internal/store` — ok (after review fix).
- `make -C tools/swarmery test` on the committed tree, quiet machine — exit 0, 94 packages ok. An earlier loaded run failed only `dispatch` `TestRunPlaybook_ResolvesTheProjectsAccountAndEstate` and `toolproc` `TestProcessExitBecomesFailed` (untouched packages; both pass alone).
- Web `npm run build` exit 0, `npm test` 664 passed, biome lint clean (executor run; the review fix touched Go only).
- `scan-flavor.sh` ✓ clean. Review: first pass FAIL (1 Important), re-review PASS.

**Deviations**
- `RecomputeStatuses` drains its cursor before the per-row checks (single-connection store would deadlock on a nested query).
- `wtjanitor/liveness.go` treats `awaiting_reply` as live (not in the plan; without it the janitor could reclaim a waiting session's checkout).
- Web `STATUSES` gained `awaiting_reply` → an "awaiting reply" filter chip on Sessions.
- Review fix (controller): the gate now requires `entrypoint != '' || procAlive` so an unknown entrypoint with unknown liveness stays `idle`, as README decision 2 says; the snippet's "alive-or-unknown" comment was wrong for that case.

**Deferred / follow-ups**
- `acctops/move.go:202` lets an awaiting session with no known process be moved (unchanged from `idle`) — for phase 3.
- `status.go` `UPDATE sessions SET status = ? WHERE id = ?` has no compare-and-set on the scanned status; pre-existing race, widened slightly by the per-row queries.
- No test row for `''` + `orphaned` → awaiting (covered only through `procAlive`).

**Where reality diverged** — the posterior added `wtjanitor` and the web pages to the prior's file list; the cursor-drain fix and the controller's gate fix were not foreseen.

**Blocked calls**
- The worktree guard refused the executor's git calls on `/Volumes/Work/swarmery-wt-needs-you-p1`; the harness isolated it in its own worktree, and the controller reconciled the diff onto the planned worktree (same base `aeb4ae64`).
- Two heredoc file writes and a bash loop refused for the executor; redone with Edit and single commands.
- The controller's first reviewer spawn was refused once by the architecture-freshness hook; re-spawned.

**Delegation cost**
- implementation-agent: ~20.7 min wall-clock (hit the 120-turn limit, resumed once to collect verification and write the report).
- code-reviewer (review): ~2.5 min. code-reviewer (re-review): ~0.3 min.

**What would have made this cheaper** — telling the executor up front that it runs in a harness worktree and needs `node_modules` symlinked would have saved the turns it spent discovering both and kept it under its turn limit.
