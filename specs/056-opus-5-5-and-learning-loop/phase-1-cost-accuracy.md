# Phase 1 — Cost accuracy: 1h cache writes, fast mode, re-ingest

**Covers:** SC-1, SC-2

## Context

Verified 2026-09-23 on `main` @ `2151242`:
- `tools/swarmery/internal/ingest/record.go:43-47` reads only `cache_creation_input_tokens`.
- `tools/swarmery/config/pricing.json:7` says transcripts do not split 5m/1h and 5m dominates. Wrong on both counts: `tools/swarmery/docs/jsonl-format.md:225` shows `"cache_creation":{"ephemeral_1h_input_tokens":6935,"ephemeral_5m_input_tokens":0}` — Claude Code writes 1h cache.
- Opus 5.5: cache write 5m $5/M, 1h $8/M, read $0.20/M. Every 1h write is under-billed by 37.5%.
- `usage.speed` ("standard"/"fast", `jsonl-format.md:228`) is never read; `claude-opus-5-5-fast` rows only match ids that contain `-fast`, so fast turns bill at standard rate.
- The split is not stored, so `swarmery recost` cannot repair history; a full re-ingest is needed.

## Steps

- [x] **1.1** Record baseline in the Completion Report: total cost last 30 days, total cache_write tokens, from the current DB.
- [x] **1.2** Parse `usage.cache_creation.ephemeral_5m_input_tokens` / `ephemeral_1h_input_tokens` in `record.go`; when the object is absent, attribute all of `cache_creation_input_tokens` to 5m (old transcripts). Add `cache_write_5m_tokens`, `cache_write_1h_tokens` columns on `turns` (migration), keep the legacy total column.
- [x] **1.3** Add `cache_write_1h` to every model row in `pricing.json` (2x input for current models; Opus 5.5 = 8.0), fix the note on line 7, and price both buckets in `cost.EnrichTurn` and `recost`.
- [x] **1.4** Parse `usage.speed`, store `turns.speed`; in `cost.PriceFor`/`EnrichTurn` and `recost`, look up `<model>-fast` when speed is `fast` (after the existing `[1m]` strip).
- [x] **1.5** Tests: fixture turn with 1h-only cache is priced at $8/M on 5.5; mixed 5m/1h turn; legacy turn without `cache_creation`; fast turn priced from the `-fast` row; the existing `TestOpus55NotMispricedAsOpus5` still passes.
- [x] **1.6** Rebuild the index (`swarmery backfill --rebuild` or equivalent) on the operator machine; record after-numbers and the delta in the Completion Report.

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, make transcript cost accurate for
> Opus 5.5. Read docs/jsonl-format.md (usage section), internal/ingest/record.go,
> internal/cost/*, config/pricing.json and the `recost` command. Implement steps
> 1.2–1.5 of this doc exactly: TTL-split cache-write parsing and storage with a
> migration, a `cache_write_1h` price per model (Opus 5.5 = 8.0 $/M), `usage.speed`
> parsing with `<model>-fast` lookup in both EnrichTurn and recost. Keep old
> transcripts priced exactly as before. Done means: `make test` green, coverage
> floor held, new tests from step 1.5 present and passing. Stop and ask only if
> the migration would drop or rewrite existing columns.

## Acceptance criteria

- `go test ./internal/ingest ./internal/cost/...` green with the new cases.
- A 1h-only 5.5 turn with 1,000,000 cache-write tokens costs $8.00.
- `pricing.json` note no longer claims 5m dominance.
- Before/after 30-day totals recorded below.

## Completion Report

**Status:** all steps done. 1.2–1.5 shipped headless; 1.1 and 1.6 were run on the
operator machine on 2026-09-24 (see "Live rebuild" at the end of this report).

**What shipped**

- `internal/ingest/record.go` — parses `usage.cache_creation.ephemeral_{5m,1h}_input_tokens`
  and `usage.speed`. No `cache_creation` object (every pre-split transcript) → the
  whole flat total goes to the 5m bucket, so old history prices exactly as before.
- `internal/store/migrations/0075_turns_cache_write_ttl.sql` — three additive
  `ALTER TABLE turns ADD COLUMN` (`cache_write_5m_tokens`, `cache_write_1h_tokens`,
  `speed`). Nothing dropped or rewritten; the legacy total column is kept.
- `config/pricing.json` — `cache_write_1h` on all 15 model rows (Opus 5.5 = 8.0);
  the `_meta` note that claimed 5m dominance is replaced with the §6 evidence.
- `internal/cost/cost.go` — `PriceForSpeed` resolves `<model>-fast` AFTER the id
  resolves to its pricing key. Appending `-fast` to a raw dated id would have
  longest-prefix-matched back onto standard rates while looking like a hit.
- `internal/cost/recost.go` — reads the new columns; NULL rows take the legacy branch.
- Tests: `cost_ttl_test.go`, `cache_write_ttl_test.go`, `migrate_0075_test.go`.

**Commit:** `56e38bd` on `swarm/plan-546` (9 files, +731/−50, plus the review fix below).

**Verification (run by the controller in its own tree, not taken from the executor)**

- `go build ./...` → exit 0.
- `go test ./internal/ingest/... ./internal/cost/... ./internal/store/...` → all `ok`.
- `go test ./...` → 77 packages ok. One unrelated flake, `internal/systemspawn`
  `TestRunReportsATimeoutAsSuch`, passed on `-count=3` re-run — a timing-sensitive
  spawn test, not a phase-1 regression.
- Criterion 2 proven, not asserted: `TestOpus55OneHourCacheWrite` prices a
  1h-only 1,000,000-token Opus 5.5 turn at exactly $8.00 against the embedded
  `config.PricingJSON`, with a $5.00 legacy control beside it. PASS.
- Criterion 3: `config/pricing.json:7` no longer claims 5m dominance. PASS.
- Gated coverage (CI recipe) reported by the executor: `total: 82.3%` vs the 70% floor.

**Review** — spec PASS, quality PASS. One Minor finding was fixed in-tree rather
than waived: `cacheWriteSplit` billed only the buckets it knows, so a future
`ephemeral_1d_input_tokens` would have vanished from the bill entirely — the same
silent under-bill this phase exists to remove. The remainder is now attributed to
5m (cheapest rate, conservative) with a regression case pinning it.

**Deviations**

- New columns follow the doc's names (`cache_write_5m_tokens`) rather than the
  surrounding `tokens_cache_write` convention. Deliberate; flagged, not renamed.
- `PriceForSpeed` was added beside `PriceFor` instead of widening the existing
  signature, so no current caller changed.
- Beyond the doc: a missing `cache_write_1h` price falls back to the 5m rate with
  a warning, and a fast turn with no `-fast` row falls back to standard with a
  warning. A zero would have priced 1h writes at $0.

**Carried into step 1.6 (important, found by review)** — `swarmery backfill --rebuild`
as named in the doc does not exist, and re-ingest alone cannot repair history:
`ingest.upsertTurn` returns `created=false` for an existing turn and the
`cost.EnrichTurn` block runs only `if created`. Pre-existing rows would keep NULL
split, NULL speed and their old `cost_usd`. Only a from-scratch DB rebuild repairs
history. Step 1.6 must be rewritten around that before the operator runs it.

**Follow-ups (out of scope, recorded)** — `internal/api/analytics.go:549` still
charges the whole cache-write total at the 5m rate in the savings estimator;
`internal/ctxhogs/ctxhogs.go:81` keeps a private usage struct reading only the
flat total (a context-size analyser, not a pricing path).

**Unverified**

- The 14 non-Opus `cache_write_1h` values are derived from the doc's "2× input"
  rule, not checked against the pricing page. Confirm per model on
  platform.claude.com. `[LOW-CONFIDENCE]`
- Whether `usage.speed` ever carries a value other than `standard`/`fast`.
- Migration 0075 against a real populated production DB — only `t.TempDir()` DBs
  were exercised. Take a `swarmery backup` snapshot before installing.
- Before/after 30-day cost totals (steps 1.1/1.6) — needs the live DB.

**Blocked calls:** none. The harness force-isolated the executor into its own
worktree (`agent-a1b758764e6c8dd1c`); its base commit was verified equal to
`2151242` and its nine changed files were reconciled into the run worktree before
review, so review and verification ran against the reconciled tree.

**Delegation cost:** implementation executor — 144,648 tokens, 94 tool calls,
~45 min wall clock. Code reviewer — 85,802 tokens, 19 tool calls, ~3 min.
Dollar cost not reported by the platform.

**What would have made this cheaper:** naming the real rebuild command in step 1.6
up front would have saved the review the detour that uncovered `upsertTurn`'s
`if created` guard.

**Live rebuild (1.1, 1.6), 2026-09-24, operator machine**

`swarmery backfill --rebuild` does not exist, and a plain replay did not help:
`upsertTurn` matched an existing turn and returned early, so pre-0075 rows never
learned their split. Fixed in `2ad8845` (replay fills a still-NULL split and
speed, never overwrites a known one; `TestRebuildTextBackfillsCacheWriteSplit`,
which fails without the fix). Procedure:

1. Backup `~/.swarmery/swarmery.pre-0087-2026-09-24.db` (migration 74).
2. `make install` (`swarmery-v0.2.0-596-g2ad8845`) → live DB at migration 87.
3. `swarmery backfill --rebuild-text` twice (850 + 812 transcripts; 3 and 41
   `SQLITE_BUSY` skips against the running daemon, absorbed by the second pass),
   then `--projects-root ~/.claude-work/projects` (85 transcripts, 0 errors):
   the second account's root is not in the default roots.
4. `swarmery recost`: 136,675 turns examined, 130,051 priced, 498 unpriced
   (`<synthetic>`), 6,126 user turns.

| 30 days to 2026-09-24 08:10Z | Before (baseline, 1.1) | After (1.6) |
|---|---|---|
| Turns | 66,683 | 66,732 (ingest continued) |
| Cost, all turns | $8,909.63 | $9,362.88 |
| Cost, same turn ids (≤ 182,293) | $8,910.21 | $9,361.51 |
| Cache-write tokens (flat) | 263,950,700 | 264,005,232 |
| of which 5m / 1h | unknown | 164,043,280 / 99,953,363 |
| Assistant turns still without a split | all | 1 |
| Fast-mode turns | not parsed | 0 |

**Delta:** +$451.30 (+5.1%) on the same turns. 38% of cache-write tokens were 1h
writes billed at the 5m rate. By model (after): Opus 5 $6,978, Fable 5.1 $1,391,
Fable 5 $606, Sonnet 5 $308, Opus 5.5 $73.

Follow-up: `backfill --rebuild-text` reads only the default projects root; a
multi-account machine must pass each config dir's root by hand.

