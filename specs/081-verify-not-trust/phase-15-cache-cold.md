# Phase 15 — Cache-cold prediction + cold_restart fact
Status: Done
**Covers:** SC-16, SC-21
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-15-cache-cold` · **Depends on:** 1 · **Estimate:** M (1 day)
**Verify:** normal
**Review:** on

## Goal

Two signals for the same cost (D17, D35): a prediction — on the daemon tick a live session whose footprint (tokens_in + cache_read + cache_write of its newest assistant turn, the same measure `handoff` uses) is ≥ `handoff.Threshold` and whose last turn ended more than `cacheColdMinutes[kind]` ago gets a «cache cold» badge with a «continue from handoff» action; and a fact — ingest marks a turn `cold_restart` when, after such a pause, its `cache_write_5m + cache_write_1h ≥ 0.8 × previous footprint` with `cache_read ≈ 0`. `kind` is `api` when the session's account is API-key based, else `subscription` (Claude Code writes 1 h cache, migration 0075). Validation on the last 30 days: the marks coincide with the expensive-after-pause turns. Closes wave 4: `### Post material` (Kim, Falkowski, Hodges, Hassid).

## Files to Create

- `tools/swarmery/internal/cachecold/predict.go`, `predict_test.go` — `Candidates(db, now, cfg) []Cold{SessionUUID, IdleMinutes, Footprint, Kind}`.
- `tools/swarmery/internal/cachecold/confirm.go`, `confirm_test.go` — `IsColdRestart(prev, cur Turn, cfg) bool`.
- `tools/swarmery/internal/store/migrations/NNNN_turns_cold_restart.sql` — `ALTER TABLE turns ADD COLUMN cold_restart INTEGER NOT NULL DEFAULT 0`; `session_cache_cold(session_uuid, since, kind, footprint, cleared_at)`.
- `tools/swarmery/cmd/swarmery` subcommand `cachecold-backfill --since 30d` (idempotent) and `tools/swarmery/scripts/cachecold-report.sh` (prints per-day counts of cold restarts and their cost from a DB path).
- `tools/swarmery/web/src/pages/sessions/CacheColdBadge.tsx` + test.

## Files to Modify

- `tools/swarmery/internal/ingest/*` — after storing an assistant turn, evaluate `IsColdRestart` against the previous assistant turn of the session; set the flag in the same transaction.
- `tools/swarmery/internal/handoff/handoff.go` — expose `Footprint(turn)`; the «continue from handoff» action links to the existing brief when present and triggers generation otherwise (reuse the existing candidate path).
- Daemon tick in `cmd/swarmery` — `cachecold.Candidates` every 60 s; upsert `session_cache_cold`; clear when a new turn arrives.
- `tools/swarmery/internal/api/sessions.go` — `cacheCold` on the session payload; `coldRestarts` count on session detail.
- `tools/swarmery/internal/claudeacct` or `accounts-usage` — a helper that tells `api` vs `subscription` for a session's account (API key present in the account's config dir / env → api).
- `tools/swarmery/web/src/pages/Sessions.tsx`, `SessionDetail.tsx` — badge + action, cold-restart marks in the turn list (inline).

## Implementation Details

- Thresholds from `guards.Load().CacheColdMinutes` (subscription 60, api 5).
- Prediction never fires for ended sessions; the fact never requires the prediction.
- The 0.8 factor is a constant in `confirm.go` with a comment; the backfill reports how many marks each factor 0.7/0.8/0.9 would yield so the operator can calibrate.
- Validation data: `scripts/cachecold-report.sh /tmp/swarmery-copy.db` output goes into the Completion Report next to the list of expensive-after-pause turns from the limits-post script (same SQL window).

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-15-cache-cold from main (phase 1 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/handoff/handoff.go (Threshold, footprint, ActivityWin, candidate selection); tools/swarmery/internal/ingest (turn insert path); tools/swarmery/internal/store/migrations/0075_turns_cache_write_ttl.sql; tools/swarmery/internal/guards/guards.go; tools/swarmery/internal/claudeacct (account kinds); tools/swarmery/internal/api/sessions.go; tools/swarmery/web/src/pages/Sessions.tsx and SessionDetail.tsx; tools/swarmery/docs/jsonl-format.md §6.

Tasks:
1. Migration NNNN_turns_cold_restart.sql (+ session_cache_cold).
2. internal/cachecold: Candidates (prediction) and IsColdRestart (fact) with tests: idle 70 min subscription → candidate; idle 30 min subscription → not; idle 6 min api → candidate; a turn after the pause with cache_write ≥ 0.8×footprint and cache_read 0 → cold_restart; a warm continuation → not.
3. ingest: set turns.cold_restart in the tail transaction; test.
4. Tick: Candidates every 60 s → upsert session_cache_cold; clear on new turn; API cacheCold + coldRestarts; account kind helper (api vs subscription).
5. Subcommand cachecold-backfill --since 30d (idempotent; prints counts for factors 0.7/0.8/0.9) and scripts/cachecold-report.sh (sqlite3 -readonly; per-day counts + summed cost_usd of cold_restart turns).
6. Web: CacheColdBadge with "continue from handoff" (links to the existing brief or triggers generation); cold-restart marks in SessionDetail turn list; uk+en; vitest.
7. Validation: copy the live DB (cp ~/.swarmery/swarmery.db /tmp/vnt15.db), run the backfill and the report on the copy, and paste the per-day table plus the factor comparison into the Completion Report; state whether the marks coincide with the expensive-after-pause turns (same window: pause > threshold, next-turn cost_usd in the top decile).
8. Completion Report: `### Post material` — the numbers above, first-request figures from phase 14 if merged, what the thresholds turned out to be; credits: Neo Kim, Alejandro Falkowski, Deonna Hodges, Ruben Hassid.

Verify:
- cd tools/swarmery && go test ./internal/cachecold/... ./internal/ingest/... ./internal/api/... ./internal/handoff/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- bash tools/swarmery/scripts/cachecold-report.sh /tmp/vnt15.db

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines) including ### Post material.

Report back with commits, test output, the validation table. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (`guards.json`). Independent of the critical path.

## Acceptance Criteria

- [x] migration applies; `Candidates` and `IsColdRestart` tests pass for the five cases in the prompt
- [x] ingest sets `cold_restart` in the tail transaction (test); tick upserts/clears `session_cache_cold` (test with fake clock)
- [x] session payload carries `cacheCold` and `coldRestarts`; account kind helper distinguishes api/subscription (test)
- [x] badge with «continue from handoff» on Sessions; cold-restart marks in SessionDetail; `npm test` + `npm run build` green
- [x] `cachecold-backfill` idempotent; `cachecold-report.sh` runs on a DB path and prints per-day counts and cost
- [x] on the 30-day live copy the report's marks coincide with the expensive-after-pause turns (table + statement in the Completion Report); factor comparison recorded
- [x] Completion Report contains `### Post material` with the four credited authors
- [x] [LAND] PR for feat/vnt-15-cache-cold merged into main

## Notes

- Warnings only; no `/clear`, no automatic handoff generation beyond the existing candidate path (idea boundary).

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/cachecold, tools/swarmery/internal/ingest, tools/swarmery/internal/handoff, tools/swarmery/internal/api, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/cachecold/predict.go, tools/swarmery/internal/cachecold/confirm.go, tools/swarmery/internal/ingest/tail.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["account kind not derivable for legacy sessions (default subscription)", "ingest tail transaction already carries phase-5 scanning; keep both cheap"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-10-22T19:55:00Z
areas: [tools/swarmery/internal/cachecold, tools/swarmery/internal/ingest, tools/swarmery/internal/handoff, tools/swarmery/internal/claudeacct, tools/swarmery/internal/api, tools/swarmery/internal/store/migrations, tools/swarmery/cmd/swarmery, tools/swarmery/scripts, tools/swarmery/web/src]
files: [tools/swarmery/internal/cachecold/predict.go, tools/swarmery/internal/cachecold/confirm.go, tools/swarmery/internal/cachecold/backfill.go, tools/swarmery/internal/ingest/ingest.go, tools/swarmery/internal/claudeacct/kind.go, tools/swarmery/internal/api/session_cache_cold.go, tools/swarmery/internal/api/handoff_generate.go, tools/swarmery/internal/store/migrations/0122_turns_cold_restart.sql, tools/swarmery/cmd/swarmery/cachecold_cli.go, tools/swarmery/scripts/cachecold-report.sh, tools/swarmery/web/src/pages/sessions/CacheColdBadge.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["import cycle: ingest must call cachecold, claudeacct imports ingest — cachecold stays a leaf and ingest gets the account-kind resolver injected (SetCacheCold)", "migration number: origin/main already holds 0120/0121, so this branch takes 0122 even though its base stops at 0119", "timer status reads 'completed' after 30 min, so 'live' must come from proc_state/link, not sessions.status alone — subscription TTL is 60 min", "no endpoint triggers handoff generation today; 'continue from handoff' needs a POST that reuses handoff.Generate", "no limits-post script exists (phase 14 unmerged): the expensive-after-pause list comes from the report script's own SQL", "the 2 GB live DB copy may be slow; validation numbers depend on it"]
confidence: 0.55
```

## Completion Report

**Shipped.** Leaf package `internal/cachecold`: `IsColdRestart` (the fact), `Candidates` (the prediction), `Sync` (the 60 s tick: upsert/clear `session_cache_cold`), `Backfill`. Migration `0122_turns_cold_restart.sql` (`turns.cold_restart`, partial index, `session_cache_cold`). Ingest marks new main-thread assistant turns in the tail transaction and clears the open prediction on any new main-thread turn. `claudeacct.BillingKind` tells api from subscription (settings.json `env.ANTHROPIC_API_KEY`/`apiKeyHelper`, profile `primaryApiKey`, the daemon env for the inherited account); the daemon injects it via `ingest.SetCacheCold`. API: `cacheCold` on every session payload (list, detail, WS), `coldRestarts` + per-turn `coldRestart` on detail, `POST /api/sessions/{id}/handoff`. `handoff.Footprint` + `handoff.Eligible`. CLI `swarmery cachecold-backfill [--since 30d]`, `scripts/cachecold-report.sh <db> [days] [ttl]`. Web: `pages/sessions/CacheColdBadge.tsx` (chip + «continue from handoff») in the session rows and the detail header, inline cold-restart marks in the Chat turn list, a `cold restarts` header stat, HandoffCard opens on `#handoff`; uk+en.

**Commits:** `3291ca55` cachecold + 0122 · `40b0faf9` ingest marks · `6c087fbb` tick, CLI, report, billing kind, API, handoff · `740688aa` test declarations (WS key, pending-uuid exemption) · `22a875b6` web.

**Verification.** The doc's `go test ./internal/cachecold/... ./internal/ingest/... ./internal/api/... ./internal/handoff/... -timeout 30m`: cachecold ok 1.5s, ingest ok 22.7s, handoff ok 3.3s, api FAIL only `TestPhaseRun_OptionalBody_StartsRunAsBefore` (env, see Found); the same run with `SWARMERY_ROUTE_PHASERUN` unset: api ok 311s, cmd/swarmery ok 20s, claudeacct ok 20s, store ok 40s. `npm run build` exit 0; `npm test` 110 files / 1160 tests passed. `check-migration-numbers.sh --base origin/main`: ✓ 1 added, above 0121. shellcheck clean.

**Validation (30-day copy, `sqlite3 .backup` of the live store → /tmp/vnt15.db, window from 2026-09-22T20:10Z).** Backfill: 39,525 main-thread turns evaluated, **144 cold restarts, $489.01**; re-run: `rows changed: 0`. Factor comparison: 0.7 → 144 / $489.01 · 0.8 → 144 / $489.01 · 0.9 → 144 / $489.01. Per day (count/$): 09-23 3/6.55 · 09-24 3/8.57 · 09-25 3/10.77 · 09-26 3/3.38 · 09-27 4/11.94 · 09-28 11/24.97 · 09-29 8/35.52 · 09-30 2/10.90 · 10-01 2/1.57 · 10-02 3/6.66 · 10-03 3/3.41 · 10-04 6/10.47 · 10-05 8/23.03 · 10-06 4/26.35 · 10-07 4/27.36 · 10-08 9/79.37 · 10-09 9/39.18 · 10-10 7/52.79 · 10-11 1/16.31 · 10-12 2/1.71 · 10-13 4/12.77 · 10-14 5/9.02 · 10-15 5/7.88 · 10-17 3/2.60 · 10-18 2/0.85 · 10-19 15/22.42 · 10-20 5/12.16 · 10-21 2/1.97 · 10-22 8/18.54 · total 144/489.01.
**Statement:** the marks coincide with the expensive-after-pause turns (pause > 60 min, cost in the window's top decile, ≥ $0.3105): 150 such turns, **144 marked (96 %), 0 marks outside the set**. The 6 unmarked all shrank their context after the pause (e.g. turn 229999: previous footprint 935k, re-wrote 68k — a compaction, not a cold re-write). The same report window drives both lists, since no limits-post script exists (below).

**Deviations.** (1) "cache_read ≈ 0" does not hold on real data: a cold turn still reads the account-wide shared prefix (system prompt + tools, measured 23k–35k; only 10 of 151 paused turns read 0). The rule is read ≤ max(40k, 0.1 × prev footprint) and written ≥ 0.8 × (prev footprint − read); previous contexts ≤ 40k are never marked. (2) Zero-usage `<synthetic>` assistant stubs (API error/interrupt) are skipped as predecessor and as newest turn — they hid 8 of the first run's 16 misses (134 → 144 marks). (3) Fact and prediction use main-thread turns only (subagents run on their own caches). (4) "Live" = status active/idle/awaiting_reply (the ticker caps a proc-alive session at idle), proc not dead, not headless `sdk-cli`. (5) Migration is 0122, not 0120: origin/main already holds 0120/0121. (6) `internal/api/sessions.go` does not exist: the tail lives in `session_cache_cold.go` + `handlers.go`; the badge renders in `SessionCard` (what `Sessions.tsx` lists). (7) No endpoint generated a brief on request: the new POST returns the existing brief, else runs `handoff.Eligible` (the candidate query without the 2 h activity window) and one `handoff.Generate`; 409 for a non-candidate, 503 with handoff off. (8) No limits-post script exists (phase 14 unmerged), so the expensive-after-pause list is the report's own SQL. (9) `handoff.Footprint` takes a `cachecold.Turn`; the formula lives in the leaf because of the ingest import cycle.

**Deferrals / Found.** `TestPhaseRun_OptionalBody_StartsRunAsBefore` fails whenever `SWARMERY_ROUTE_PHASERUN=active` is inherited from the daemon env (the router picks haiku); it passes with the variable unset and has nothing to do with this phase. The detail rail (and so `#handoff`) only shows at ≥ 1280 px. Every account in the window resolved to subscription, so the 5-min API TTL is untested on live data.

**Blocked calls:** none. **Delegation cost:** none (no subagents). **What would have made this cheaper:** the plan stating the measured shape of a cold turn (the shared prefix, synthetic stubs) instead of "cache_read ≈ 0", and naming the session payload file that exists.

**Where reality diverged.** Forecast L / 90m–4h / done held. What changed was the rule itself (above) after the first look at the data, plus a synthetic-stub fix found by the validation's own miss list.

### Post material

- On the operator's store, 30 days: **144 cold restarts cost $489.01** — 0.36 % of 39.5k main-thread turns, but 8.3 % of their $5,917 spend. 96 % of the expensive turns after a pause (top-decile cost, pause past the 1 h subscription TTL) were exactly these re-writes, and every mark was one of them.
- A "cold" turn still reads ~25–35k tokens: the system prompt and tools shared across the account's sessions. What expires is the session's own context, and that is what gets re-written.
- Thresholds as shipped: TTL subscription 60 min / API 5 min (`guards.json`); badge from a 150k footprint (`handoff.Threshold`); fact factor 0.8 — 0.7 and 0.9 mark the same 144 turns, so the read bound (shared prefix ≤ 40k) is what actually discriminates.
- First-request figures from phase 14: not available (phase 14 is not merged).
- Credits: Neo Kim, Alejandro Falkowski, Deonna Hodges, Ruben Hassid.
