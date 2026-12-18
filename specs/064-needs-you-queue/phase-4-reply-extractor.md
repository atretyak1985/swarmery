# Phase 4 — Flag-gated Haiku reply extractor
Status: Pending
**Covers:** SC-3
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/needs-you-p4-extractor` off `main` (after phase 3 merged) · **Depends on:** 3 · **Parallel with:** 5, 6 · **Estimate:** 0.5–1 day

## Goal

When enabled, a session's transition into `awaiting_reply` triggers ONE cheap Haiku call that extracts `{question, options[2..3], recommended}`; cached per (session, last assistant turn), capped per day, surfaced as `suggestion` on `GET /api/needs-you`. Off by default; advisory only.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/store/migrations/0097_reply_extracts.sql` (+ `internal/store/migrate_reply_extracts_test.go`)
- Create `tools/swarmery/internal/replyextract/replyextract.go`, `replyextract_test.go`
- Modify `tools/swarmery/internal/ingest/pipeline.go` (`recomputeStatuses` ~L341: call `p.cfg.OnAwaitingReply(c.ID)` for changes to `awaiting_reply`) and `ingest.Config` (new field beside `OnSessionTerminal`)
- Modify `tools/swarmery/cmd/swarmery/main.go` (flags + wiring)
- Modify `tools/swarmery/internal/api/needs_you.go` (fill `Suggestion` from the cache) + its test

## Implementation Details

Migration:
```sql
CREATE TABLE reply_extracts (
  id          INTEGER PRIMARY KEY,
  session_id  INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  turn_id     INTEGER NOT NULL,           -- the assistant turn the question came from (cache key)
  status      TEXT NOT NULL CHECK(status IN ('ok','error')),
  question    TEXT, options_json TEXT, recommended TEXT,
  model       TEXT NOT NULL, error TEXT,
  created_at  TEXT NOT NULL,
  UNIQUE(session_id, turn_id)
);
CREATE INDEX idx_reply_extracts_created ON reply_extracts(created_at);
```
(`ON DELETE CASCADE` + index: the retention prune runs with `foreign_keys=ON`; an unindexed FK wedged the daemon before — see migration 0073.)

`replyextract` package, modelled on `internal/decide/claude.go`:
```go
type Extractor struct {
	DB       *sql.DB
	Run      func(ctx context.Context, prompt string) (string, error) // nil ⇒ spawn
	DailyCap int           // default 40
	Timeout  time.Duration // default 60s
	sem      chan struct{} // capacity 1: one extraction at a time
}
func (e *Extractor) OnAwaitingReply(sessionID int64) // non-blocking: try-acquire sem, else drop (next transition retries)
// spawn: claudebin.Resolve(); exec.CommandContext(ctx, bin, "-p", "--model", route.ModelHaiku,
//   "--effort", "low", "--output-format", "text", "--setting-sources", "project,local");
//   systemspawn.Attach(cmd); systemspawn.Run(ctx, cmd, prompt)
```
Flow: resolve newest main-thread assistant turn (id, text); if a `reply_extracts` row exists for (session, turn) → return (cache hit); if rows created since UTC midnight ≥ DailyCap → log once per day, return; take the last 4,000 chars of text; prompt asks for strict JSON `{"question":"…","options":["…","…"],"recommended":"…"}` (options 0–3, recommended must be one of options or ""); parse with the `{`…`}` slice technique from `decide/claude.go`; validate (question ≤300 chars, options ≤3 each ≤120 chars); store `ok` or `error` (error rows count toward the cap and are not retried for that turn). The spawned run is `sdk-cli`, so phase 1's detector never flags it.

Flags: `--reply-extract` (bool, default false; help text states the last assistant message is sent to the Claude API), `--reply-extract-daily-cap` (int, 40). When false, `OnAwaitingReply` is left nil — nothing is constructed.

Needs-you: LEFT JOIN `reply_extracts` on (session_id, newest main-thread assistant turn id) with `status='ok'` → `suggestion`.

## Copy-paste Agent Prompt

```
You are implementing phase 4 of the needs-you-queue plan in /Volumes/Work/swarmery (tools/swarmery).
Phases 1-3 are merged. Fresh worktree: git worktree add ../swarmery-p4 -b feat/needs-you-p4-extractor main

READ FIRST: tools/swarmery/internal/decide/claude.go (headless haiku pattern), tools/swarmery/internal/systemspawn/run.go,
tools/swarmery/internal/systemspawn/systemspawn.go, tools/swarmery/internal/route/policy.go (ModelHaiku L253),
tools/swarmery/internal/ingest/pipeline.go (recomputeStatuses, OnSessionTerminal wiring), tools/swarmery/internal/store/migrations/0073_*.sql
(FK index lesson), tools/swarmery/internal/api/needs_you.go.
Design: this phase doc.

TASKS
1. Migration (0097 reserved; re-check main + open branches; take next free) + migrate test.
2. replyextract package with injected Run. Tests with a fake Run: (a) first transition → one call, row ok, fields parsed;
   (b) second transition, same turn → zero calls (cache); (c) new assistant turn → one more call; (d) cap reached → zero calls;
   (e) malformed model output → row error, not retried; (f) concurrent OnAwaitingReply while one runs → dropped, no second call;
   (g) prompt sent contains at most 4000 chars of turn text.
3. Pipeline hook OnAwaitingReply (nil-safe) + test that a status change to awaiting_reply invokes it exactly once.
4. main.go flags; default off → assert in a cmd-level or wiring test that no Extractor is built when the flag is false
   (if cmd/swarmery is hard to test, expose a small constructor func in replyextract and test that instead).
5. needs_you.go suggestion join + test.

DO NOT: enable by default; call the model on any path other than the transition; use model aliases (use route.ModelHaiku);
deliver replies to sessions; add a web UI (phase 5 renders suggestion when non-null).

VERIFY:
  go -C /Volumes/Work/swarmery-p4/tools/swarmery test ./internal/replyextract ./internal/ingest ./internal/api ./internal/store
  make -C /Volumes/Work/swarmery-p4/tools/swarmery test

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first edit;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: branch, SHAs, migration number, the exact prompt text, test list. No push/PR unless told.
```

## Dependencies

Phase 3 (needs-you endpoint) merged; transitively phase 1.

## Acceptance Criteria

- [x] Migration creating `reply_extracts` with `ON DELETE CASCADE` and `UNIQUE(session_id, turn_id)` exists; `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/store` passes.
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/replyextract` passes cases (a)–(g).
- [x] `grep -n "route.ModelHaiku" /Volumes/Work/swarmery/tools/swarmery/internal/replyextract/replyextract.go` matches.
- [x] `grep -n "reply-extract" /Volumes/Work/swarmery/tools/swarmery/cmd/swarmery/main.go` shows both flags with default `false` and `40`; the default-off test passes.
- [x] `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api -run NeedsYou` passes including a non-null `suggestion` case.
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0.

## Notes

Cost: one Haiku call per awaiting transition, ≤4k chars input; at the default cap of 40/day that is a small fraction of a dollar. Advisory only — the web never auto-sends a suggestion.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T12:00:00Z
areas: [internal/replyextract, internal/ingest, internal/api, internal/store, cmd/swarmery]
files: [internal/replyextract/replyextract.go, internal/store/migrations/0097_reply_extracts.sql, internal/ingest/pipeline.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["cmd/swarmery wiring untestable", "retention prune needs the new table listed"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-06T00:00:00Z
areas: [internal/replyextract, internal/ingest, internal/api, internal/store, cmd/swarmery]
files: [internal/store/migrations/0099_reply_extracts.sql, internal/store/migrate_reply_extracts_test.go, internal/replyextract/replyextract.go, internal/replyextract/replyextract_test.go, internal/ingest/pipeline.go, internal/ingest/pipeline_test.go, internal/api/needs_you.go, internal/api/needs_you_test.go, cmd/swarmery/main.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["make test flakes in untouched packages under shared-machine load", "needs-you join must key on the same 'newest non-empty main-thread assistant turn' as the extractor or the suggestion never shows"]
confidence: 0.75
notes: "Retention prune does not delete sessions (only events/turns), so the prior's 'prune needs the new table' risk does not apply; turn_id deliberately carries no FK to turns. cmd wiring tested via an exported replyextract.Hook(enabled,…) constructor returning nil when off."
```

## Completion Report

**Shipped** — flag-gated Haiku reply extractor. On a session's transition into `awaiting_reply` it asks `claude-haiku-4-5-20251001` once per (session, turn) for `{question, options[≤3], recommended}`, stores it in `reply_extracts`, and `GET /api/needs-you` returns it as `suggestion`. Off by default (`--reply-extract=false`; `--reply-extract-daily-cap` default 40, `0` also disables). Branch `feat/needs-you-p4-extractor-agent` (base `3f4fc0bc`), 11 files, +1003/−23. New: `internal/replyextract/replyextract.go` (323) + test (365), migration `0099_reply_extracts.sql` + test. Modified: `cmd/swarmery/main.go`, `internal/ingest/pipeline.go` (`Config.OnAwaitingReply`), `internal/api/needs_you.go` (+ test), `claudeflags/spawnsites_test.go`, `runcore/seams_census_test.go`. Commit and PR: pending operator approval.

**Verification** (tree `/Volumes/Work/swarmery/.claude/worktrees/agent-af50b6c4e41a5d69c`)
- Controller re-run, `-count=1`: `replyextract`, `store`, `ingest`, `claudeflags`, `runcore`, `api -run NeedsYou` — all ok.
- Executor: `go test ./internal/replyextract` cases (a)–(g), also `-race`, coverage 87.4%; `make -C tools/swarmery test` exit 0, 95 packages ok (first run caught a real census failure, fixed; `toolproc TestLogTailCap` load flake passed alone).
- Review: PASS on spec and quality — off by default means no goroutine or spawn; cap and cache checks serialised under a one-slot semaphore; strict output parsing (JSON only, length caps, `recommended` ∈ options); spawn mirrors `internal/decide/claude.go`; ticker never blocks.

**Deviations**
- Migration 0099, not 0097 (operator instruction: 0098 landed on main from #472).
- Registered the new spawn site in `claudeflags/spawnsites_test.go` and the G7 seams census (12 → 13) — both tripwires require it.
- `--reply-extract-daily-cap 0` disables the extractor; constructor named `New`.
- Migration has no separate `session_id` index (the `UNIQUE(session_id, turn_id)` autoindex serves the FK check, proven by EXPLAIN) and no FK on `turn_id` (prune deletes turns, never via this table).

**Deferred / follow-ups**
- The seams census asks for the G7 table in the account-switch estate plan to be updated (workspace doc, not edited) — operator call.
- A session dropped while another extraction holds the slot gets no suggestion for that turn (planned: next transition retries); the UI already treats `suggestion` as optional.

**Blocked calls**
- Executor: `git -C` refused by the worktree guard; a piped `for-each-ref` loop refused (split up); a heredoc append refused (used Edit).
- Controller: none.

**Delegation cost**
- implementation-agent: ~17.3 min wall-clock.
- code-reviewer: ~1.0 min.

**What would have made this cheaper** — naming the two spawn-site tripwire tests in the phase doc would have saved one failed full `make test` run (~5 min).
