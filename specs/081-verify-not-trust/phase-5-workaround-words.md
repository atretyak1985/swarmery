# Phase 5 — Workaround-words scanner
Status: Done
**Covers:** SC-6
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-5-workaround-words` · **Depends on:** 1 · **Estimate:** M (1 day)
**Verify:** off
**Review:** on

## Goal

Before an agent bypasses an obstacle it usually says so. For every session tied to a phase run, scan the assistant-text turns (`turns.role='assistant'`, `turns.text`; never tool output) for the `workaroundWords` list in `guards.json` (D23: en + uk, whole word, case-insensitive), store the hits, show them on the phase card as «places where the agent changed the plan» with ±1 sentence of context, and hand them to the reviewer first — both in the daemon's `reviewPrompt()` and in the run-plan reviewer brief. Advisory only: nothing blocks.

## Files to Create

- `tools/swarmery/internal/workaround/scan.go`, `scan_test.go` — `Scan(text string, words []string) []Hit{Word, Sentence, Before, After, TurnSeq}`; sentence split on `.`, `!`, `?`, newline; whole-word match uses `\b` for Latin and Unicode letter boundaries for Cyrillic (`[^\p{L}]`).
- `tools/swarmery/internal/store/migrations/NNNN_workaround_hits.sql` — `workaround_hits(id, session_uuid, turn_id, phase_id NULL, word, sentence, context_before, context_after, created_at)`, index on `(phase_id)` and `(session_uuid)`.
- `tools/swarmery/testdata/fixtures/workaround/phase4-landing.jsonl` — the assistant turns of the reference plan's phase 4 session (export via `sqlite3` from the live DB, scrubbed) and `expected.json` with the hit the idea names (the worktree case) plus the false-positive budget.
- `tools/swarmery/web/src/pages/plans/WorkaroundHits.tsx` + test — list on the phase card (inline, centre column).

## Files to Modify

- `tools/swarmery/internal/ingest/*` — after a turn is stored, if the session is linked to a phase run (`epic_phases.run_session_uuid` or `task_sessions`), run `Scan` and insert hits (one transaction with the turn; follow the `findings.Execer` pattern for in-tx writes).
- `tools/swarmery/internal/phaserun/review.go` — `reviewPrompt()` gains a «Look first — the agent changed course here:» list of hits for the run session.
- `plugins/core/skills/run-plan/SKILL.md` — the orchestrator fetches `GET /api/epics/{taskId}/phases/{phaseId}/workaround-hits` (or, without a daemon, greps the subagent's final message with the same list) and passes the hits to the code-reviewer brief as «look first».
- `tools/swarmery/internal/api/routes.go`, `api/epics.go` — the GET route; hits included in the epic payload for the phase card.
- `plugins/core/.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json` — bump (run-plan skill changed).

## Implementation Details

- Words come from `guards.Load().WorkaroundWords` at ingest start; a changed `SWARMERY_GUARDS` applies on daemon restart (D8).
- Multi-word entries (`for now`, `поки що`, `вже був зламаний`) match as phrases.
- Backfill: a one-off `swarmery workaround-backfill --since 30d` subcommand scans existing phase-linked sessions so the reference plan validates without re-ingest.
- Hits are capped at 50 per session; beyond that store the count only.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-5-workaround-words from main (phase 1 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/guards/guards.go; tools/swarmery/internal/ingest/ (where turns are inserted; the tail transaction); tools/swarmery/internal/findings/findings.go (Execer pattern); tools/swarmery/internal/phaserun/review.go (reviewPrompt); tools/swarmery/internal/api/epics.go; plugins/core/skills/run-plan/SKILL.md; tools/swarmery/docs/jsonl-format.md.

Tasks:
1. internal/workaround/scan.go + tests: Scan(text, words) with whole-word Latin and Cyrillic matching and ±1 sentence context; phrase entries; table tests in both languages including negatives ("instead" inside "insteadof" must not match; "обхідний" must not match "обхід").
2. Migration NNNN_workaround_hits.sql; store accessors; ingest hook that scans assistant turns of phase-linked sessions inside the tail transaction; cap 50 per session.
3. Export the reference session: the phase 4 run of workspace task 2026-10-09-phase-landing-repo-provider (find its session_uuid via epic_phases.run_session_uuid or task_sessions in the live DB at ~/.swarmery/swarmery.db, READ-ONLY: sqlite3 -readonly). Save scrubbed assistant turns to testdata/fixtures/workaround/phase4-landing.jsonl and write expected.json; the test asserts the worktree-related hit is present and false positives ≤ 3 for that session.
4. Subcommand `swarmery workaround-backfill --since 30d` (cmd/swarmery) that scans existing phase-linked sessions idempotently (unique on turn_id+word).
5. reviewPrompt(): "Look first — the agent changed course here:" with the hits (word, sentence) before the diff; golden test.
6. API: GET /api/epics/{taskId}/phases/{phaseId}/workaround-hits and hits in the epic payload; web WorkaroundHits on the phase card (inline, centre column), uk+en strings, vitest.
7. run-plan/SKILL.md: fetch hits from the API when a daemon is reachable, else grep the subagent's final message with the same list; pass them to the code-reviewer brief as "look first". Bump core plugin.json + marketplace metadata.version.

Verify:
- cd tools/swarmery && go test ./internal/workaround/... ./internal/ingest/... ./internal/phaserun/... ./internal/api/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- bash scripts/scan-flavor.sh

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, the fixture's hit list and false-positive count. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (`guards.json`). Consumed by phases 6 (dogfood evidence) and 9 (reviewer brief).

## Acceptance Criteria

- [x] `Scan` tests pass for en + uk words and phrases, with negatives for sub-word matches
- [x] migration applies; ingest stores hits for phase-linked sessions inside the tail transaction; cap 50 enforced (test)
- [x] fixture `phase4-landing.jsonl` test: the worktree hit from the reference plan's phase 4 is found; false positives ≤ 3
- [x] `swarmery workaround-backfill --since 30d` is idempotent (two runs → same row count) and, run against a copy of the live DB, reports hits for all 9 reference phases with ≤ 3 false positives each (paste the per-phase counts into the Completion Report)
- [x] `reviewPrompt()` lists the hits under «Look first» (golden test); run-plan skill passes hits to the reviewer brief
- [x] phase card shows the hits inline; `npm test` + `npm run build` green; core version bumped
- [x] [LAND] PR for feat/vnt-5-workaround-words merged into main

## Notes

- Only assistant text (D23); tool results are excluded by construction (`turns.text` holds assistant prose).
- The list is a hint to the human and the reviewer; nothing gates on it.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/workaround, tools/swarmery/internal/ingest, tools/swarmery/internal/phaserun, tools/swarmery/web/src/pages/plans]
files: [tools/swarmery/internal/workaround/scan.go, tools/swarmery/internal/ingest/tail.go, tools/swarmery/internal/phaserun/review.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["ingest tail transaction cost grows on long sessions", "Cyrillic word boundaries in Go regexp need \\p{L} classes"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-22T17:20:00Z
areas: [tools/swarmery/internal/workaround, tools/swarmery/internal/ingest, tools/swarmery/internal/wsingest, tools/swarmery/internal/phaserun, tools/swarmery/internal/api, tools/swarmery/internal/store/migrations, tools/swarmery/cmd/swarmery, tools/swarmery/config, tools/swarmery/web/src/pages/plans, plugins/core/skills/run-plan]
files: [tools/swarmery/internal/workaround/scan.go, tools/swarmery/internal/workaround/store.go, tools/swarmery/internal/workaround/backfill.go, tools/swarmery/internal/ingest/ingest.go, tools/swarmery/internal/ingest/tail.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/api/epics.go, tools/swarmery/config/guards.json, tools/swarmery/web/src/pages/plans/WorkaroundHits.tsx, plugins/core/skills/run-plan/SKILL.md]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["the reference plan ran under interactive run-plan: its executors are SIDECHAINS whose prose ingest never stores in turns.text (1491 NULL rows), so the scanner must read assistant text blocks + the SubagentHandback report at ingest and from the JSONL in the backfill", "phase 1 shipped a 17-entry code-token list instead of D23 (its report says it could not see the README) — guards.json must be replaced with the D23 en+uk list", "run-plan sessions are linked to a plan only heuristically and AFTER the tail, so the ingest hook alone misses them — a scan on new task_sessions links is needed", "unique(turn_id, word) would drop the phase-4 worktree hit (a second 'instead' in the same handback) — key must include the sentence", "'instead' is a high-FP word; the ≤3 FP/phase budget needs inline-code masking and excluding reviewer subagents"]
confidence: 0.55
```

## Completion Report

**Shipped.** Six of seven criteria are met. The `[LAND]` criterion is the operator's. Ten commits sit on the run branch, which started from `origin/main` 7059bd57; it was fast-forwarded first, because the worktree had been cut before phase 1 (#626) merged.
- `939834ee` adds `internal/workaround` (`Scan`/`Matcher`): whole-word en+uk matching, phrases, code masked, ±1 sentence. It also replaces guards.json's list with D23 exactly.
- `56397ed3` adds migration 0120 (`workaround_hits`, unique on turn+word+sentence hash, plus 2 link indexes) and the ingest hook inside the tail tx. The cap is 50 per session; past it a hit keeps its key only. Also `ScanSession`/`Backfill`.
- `e338faf2` adds the `phase4-landing.jsonl` fixture and `expected.json`.
- `8a08c6fa`: a zero tally ("0 skipped") is not a hit.
- `5e7e8fb8` adds `swarmery workaround-backfill --since 30d [--plan]` and a scan on every new wsingest plan link.
- `8fa89ed8`: `reviewPrompt()` gains "Look first — the agent changed course here:", with a golden (`testdata/review_lookfirst.golden`).
- `ba67a61e` adds `GET …/workaround-hits` and `workaroundHits`/`workaroundTotal` in the epic payload. `WorkaroundHits.tsx` is inline under PhaseCard on the Story tab, with uk+en strings and vitest.
- `63f0c334`: run-plan SKILL rule 9 (1.5.0); core 3.18.0, marketplace 3.18.0.
- `88a6b3a6`: site counts regenerated (116 Go packages, 263 routes).
- `9013450d`: `workaround_hits.session_uuid` gets a pending-session exemption (the registry test requires every uuid column to be accounted for).

**Fixture (phase 4).** 2 hits, 0 false positives (budget 3). Turn 9: "…a planned task **instead** of a mid-phase discovery", with "…teardown removes the worktree…" before it. That is the worktree case. Turn 19: "…goes to `pr_open` **instead** of `pushed`", under the executor's own "### Deviations".

**Backfill on a live-DB copy** (`sqlite3 -readonly .backup`, deleted after the run). 407 phase-linked sessions; run 1 added 1699 rows, run 2 added 0, and the count was 1699 after both. I labelled each hit by hand. A hit is "true" when it marks a changed approach, an excuse (pre-existing/skipped), a deviation, or a disclosed gap. "Strict" counts every arguable hit as false.

| Phase | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 |
|---|---|---|---|---|---|---|---|---|---|
| hits | 2 | 1 | 7 | 2 | 4 | 1 | 5 | 1 | 3 |
| false positives (labelled / strict) | 1/1 | 0/0 | 2/3 | 0/0 | 2/3 | 0/1 | 2/3 | 0/1 | 0/0 |

The false positives are design narration ("Reuse X **instead** of duplicating"), CI enum values ("SUCCESS, **SKIPPED** and NEUTRAL"), and cost counterfactuals. Across the corpus: hits in 212 sessions, 194 phases, 7 sessions hit the cap.

**Verification** (route env unset; see Deviations):
- `go test ./internal/workaround/... ./internal/ingest/... ./internal/phaserun/... ./internal/api/... -timeout 30m`: workaround ok 0.6s, ingest ok 100.6s, phaserun ok 300.8s, api ok 434.4s. Also wsingest, store, guards and cmd/swarmery ok; `go vet ./...` clean.
- `npm run build`: exit 0.
- `npm test` (as `i18n:compile && vitest run --experimental.fsModuleCache=false`): 109 files, 1158 tests passed.
- `scripts/scan-flavor.sh`: ✓ clean. `apply-counts.sh --check`, `check-coverage.sh` (111/111) and `validate-agent-refs.sh` (26, 0 problems) are clean.

**Deviations.**
1. guards.json's 17 code tokens were replaced by D23. Phase 1's own report says it could not see the plan README.
2. Interactive run-plan executors are sidechains, and ingest never stores their prose (1491 NULL `turns.text` rows in the reference session). So the hook scans text blocks of both chains plus the `SubagentHandback` report. The fixture came from the subagent JSONL, not from sqlite.
3. The unique key is (turn, word, sentence hash), not (turn, word). The latter drops the worktree hit, which is the 2nd "instead" in the same report.
4. The cap stores key-only rows instead of a separate count table, so the count stays exact and replay-safe.
5. Hyphen and apostrophe join words: `skip` does not match "skip-list".
6. Reviewer subagents are skipped. Run-plan executors map to "Phase N" by their dispatch description.
7. Extra, not in the doc: the wsingest new-link scan (run-plan sessions are linked after their tail), the link indexes, and `--plan`.
8. Five `TestStart_*` in phaserun fail in THIS environment on `origin/main` too. The daemon exports `SWARMERY_ROUTE_PHASERUN=active` into the run. With the variable unset they pass.
9. My first vitest run came before `i18n:compile`, so the shared `node_modules/.vitest-cache` holds a transform of `i18n/index.ts` with an empty catalog glob, keyed to this worktree path. Plain `npm test` here fails 15 locale tests; with the cache bypassed everything passes, and the `origin/main` worktree passes too.

**Blocked calls:** 0. **Delegation cost:** none (no subagents). **What would have made this cheaper:** a plan that knew the reference executors' prose exists only in the subagent JSONL (never in `turns.text`), and that phase 1 had shipped a non-D23 list.

**Where reality diverged.** The prior assumed `turns.text` holds the prose to scan. For the reference plan it holds none of the executor prose. Sidechain scanning, `SubagentHandback` parsing, phase attribution by dispatch label, and the link-time rescan made this an L rather than an M. The D23 list replacement, code masking and the zero-tally rule were what kept every reference phase within 3 false positives.
