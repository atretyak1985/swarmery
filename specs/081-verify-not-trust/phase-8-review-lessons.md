# Phase 8 — Lesson candidates from repeated findings
Status: Done
**Covers:** SC-9
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-8-review-lessons` · **Depends on:** 7, 18 · **Estimate:** M (1 day)
**Verify:** normal
**Review:** on

## Goal

A finding type that repeats becomes a lesson candidate, never a rule (D3, D38). A daemon tick groups `review_findings` by `(type, area)` — area from the finding files via `surprise.AreaOverlap` — and, when a group spans ≥ 2 phases (any plans), creates ONE `surprise_lessons` row with `source='review'`, `evidence_json` of the finding ids, `area_globs` from the files, and a guidance sentence drafted by the existing cheap-model lessons generator. Accept (existing `lessons/review.go`) is the only path to `active`; Reject mutes the group for 30 days; later matches extend `evidence_json`. Active lessons are injected into the executor prompt (existing) and, new, into `reviewPrompt()` as «check first». Phase 18's skill audit has run first so the candidate flow can point at an existing skill to extend before anyone proposes a new agent.

## Files to Create

- `tools/swarmery/internal/lessons/fromreview.go`, `fromreview_test.go` — `GroupFindings(db) []Group{Type, Area, FindingIDs, PhaseIDs}`; `ProposeFromReview(ctx, group)` → candidate row; mute table check.
- `tools/swarmery/internal/store/migrations/NNNN_lessons_from_review.sql` — `ALTER TABLE surprise_lessons ADD COLUMN source TEXT NOT NULL DEFAULT 'surprise'` (CHECK in ('surprise','review')); `lesson_mutes(type, area, muted_until)`; index on `review_findings(type)`.
- `tools/swarmery/testdata/fixtures/lessons/review-groups.sql` — seed of review_findings reproducing the reference plan's repeats (plan-conformance in phases 3 and 4; contract in 1 and 6).

## Files to Modify

- `tools/swarmery/internal/lessons/generate.go` — accept a `review` input shape (findings + files) alongside the surprise shape; evidence ids must be `finding:<id>` present in the input (existing fabrication check).
- `tools/swarmery/internal/lessons/review.go` — Reject on a `source='review'` candidate writes `lesson_mutes`; Accept unchanged.
- `tools/swarmery/internal/lessons/inject.go` — `ForReviewer(phase)` selects active lessons whose area overlaps the run's forecast areas/files and returns a «Check first» list; `internal/phaserun/review.go` inserts it after the workaround hits.
- `tools/swarmery/internal/phaserun/service.go` (or the tick that already scores surprise) — call `GroupFindings` + `ProposeFromReview` after every review record write (best-effort, logged, never blocking).
- `tools/swarmery/web/src/pages/Lessons.tsx` — source badge «review» and the evidence list linking to findings.
- `tools/swarmery/internal/api/agent_hub.go` — lessons API includes `source`.

## Implementation Details

- Area for a finding = `surprise.AreaOf(file)` (segment-prefix); two findings are in one group when `AreaOverlap` holds and `type` equals.
- One candidate per group: look up an existing `surprise_lessons` row with `source='review'` and the same `(type, area)` in status candidate/active → append evidence instead of inserting.
- Mute check before proposing; mutes expire by time.
- The guidance sentence comes from the cheap-model generator with the group's findings as input; if generation fails, the candidate is still inserted with guidance `(draft pending)` so the operator sees the repeat.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-8-review-lessons from main (phases 7 and 18 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/lessons/{generate.go,review.go,inject.go,activeguard_test.go}; tools/swarmery/internal/surprise (AreaOverlap/AreaOf); tools/swarmery/internal/store/migrations/0084_lessons_from_surprise.sql and 0085_lesson_uses.sql; tools/swarmery/internal/phaserun/review.go (where phase 5 inserted the "Look first" list); tools/swarmery/web/src/pages/Lessons.tsx.

Tasks:
1. Migration NNNN_lessons_from_review.sql (source column + CHECK, lesson_mutes, index).
2. lessons/fromreview.go: GroupFindings (type + AreaOverlap, ≥2 distinct phase_ids), ProposeFromReview (one candidate per group; append evidence when a candidate/active row exists; honour lesson_mutes); tests on the seed fixture: the reference plan yields ≥1 candidate; a second run yields 0 new rows; a muted group yields none.
3. generate.go: review input shape; evidence ids `finding:<id>`; fabrication check covers them (test with an invented id → rejected).
4. review.go: Reject of a review-sourced candidate writes lesson_mutes(type, area, now+30d); activeguard_test must still prove Accept is the only path to active.
5. inject.go: ForReviewer(phaseID) → "Check first" list of active lessons overlapping the phase's forecast areas; phaserun/review.go inserts it after the workaround hits; golden test.
6. Wire ProposeFromReview after recordReview (best-effort, logged).
7. Web Lessons page: source badge + evidence links; API exposes source; vitest.

Verify:
- cd tools/swarmery && go test ./internal/lessons/... ./internal/phaserun/... ./internal/api/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits, test output, and the candidate(s) the seed produced (type, area, evidence ids). End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 7 (findings data), phase 18 (skill audit before rules are proposed, D11).

## Acceptance Criteria

- [x] migration applies; `surprise_lessons.source` CHECK and `lesson_mutes` exist
- [x] `GroupFindings` on the seed yields the reference plan's repeated groups; `ProposeFromReview` creates exactly one candidate per group and none on a second run (tests)
- [x] fabrication check rejects a candidate citing a finding id not in its input (test)
- [x] Reject mutes `(type, area)` for 30 days; Accept remains the only path to `active` (`activeguard_test` green)
- [x] `ForReviewer` returns overlapping active lessons; `reviewPrompt()` shows «Check first» after the workaround hits (golden test)
- [x] Lessons page shows source «review» with evidence links; `npm test` + `npm run build` green
- [x] against a copy of the live DB after phase 7's backfill, the tick produces ≥ 1 candidate with `source='review'` (paste it into the Completion Report)
- [x] [LAND] PR for feat/vnt-8-review-lessons merged into main

## Notes

- No rule is ever applied without Accept (D3); the plugin's `code-reviewer.md` is not edited by this flow.
- `lesson_uses` / `lesson_effectiveness` keep counting review-sourced lessons like any other.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/internal/phaserun, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/lessons/fromreview.go, tools/swarmery/internal/lessons/inject.go, tools/swarmery/internal/phaserun/review.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["AreaOverlap groups unrelated files under a short prefix", "cheap-model generator offline in tests"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T22:20:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/internal/surprise, tools/swarmery/internal/phaserun, tools/swarmery/internal/store/migrations, tools/swarmery/cmd/swarmery, tools/swarmery/web/src/pages, tools/swarmery/web/src/api, tools/swarmery/web/src/locales, tools/swarmery/testdata/fixtures/lessons]
files: [tools/swarmery/internal/lessons/fromreview.go, tools/swarmery/internal/lessons/fromreview_test.go, tools/swarmery/internal/lessons/prompt.go, tools/swarmery/internal/lessons/generate.go, tools/swarmery/internal/lessons/review.go, tools/swarmery/internal/lessons/inject.go, tools/swarmery/internal/surprise/areas.go, tools/swarmery/internal/store/migrations/0128_lessons_from_review.sql, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/web/src/pages/Lessons.tsx, tools/swarmery/web/src/api/lessons.ts, tools/swarmery/testdata/fixtures/lessons/review-groups.sql]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["the doc's reference repeats (plan-conformance 3+4, contract 1+6) do not match the backfilled findings — the seed follows the backfill", "AreaOverlap chains a module-root file (tools/swarmery/README.md) into every group beneath it — needs a depth bound", "review_findings rows land on the next wsingest scan, not at recordReview — the hook alone sees the previous round", "the live DB is still below 0123 and the backfill branch is unmerged — the live-DB check needs a migrated copy plus a projection of the backfill docs", "new web strings need en + uk catalog entries (lingui) or the locale tests fail", "phaserun/api suites run long under load"]
confidence: 0.6
```

## Completion Report

**Shipped.** A finding type that repeats in one area across ≥ 2 phases becomes ONE `source='review'` lesson candidate (never a rule — Accept stays the only path to `active`). Migration `0128_lessons_from_review.sql` (`surprise_lessons.source` CHECK surprise|review, `review_type`/`review_area` group identity, `lesson_mutes`, `idx_review_findings_type`). `lessons/fromreview.go`: `GroupFindings` (type + `surprise.AreaOf`, areas ≤ 1 level apart by `AreaOverlap`'s rule, anchored), `ReviewProposer.ProposeFromReview` (insert / extend evidence / muted / merged-forward), `Tick`, coalesced `Kick`. `generate.go`: `DraftReview` — the review input shape (`finding:<id>` markers) under the existing validator; a failed or declined draft still inserts the candidate as `(draft pending)` (never injected), and a later extension redrafts. `Dismiss` of a review candidate writes a 30-day mute in the same tx. `ForReviewer` → «Check first» list after the workaround hits in `reviewPrompt()`. Daemon: `phaserunSvc.CheckFirst`, `ReviewRecorded → Kick` (2 min, after the next wsingest scan), hourly tick. Web: «review» badge + `finding:<id>` links to the phase's Review tab; `source`/`findings` on the lessons API; en + uk.

**Commits** (branch `swarm/phase-42803`, fast-forwarded to origin/main `4642b37d` first): `2953fd3d` migration · `9839ca75` surprise.AreaOf/AreaApart · `32366d53` fromreview + seed + Dismiss mute + finding links · `914bfc67` ForReviewer / reviewPrompt / wiring · `9188ed14` web · `2ba7303d` draft prompt fix.

**Live-DB check** (sqlite3 `.backup` of `~/.swarmery/swarmery.db` → store.Open migrated 119→128; the 9 backfilled docs from workspace commit `3ca1db40` projected with wsingest's own `applyReviewBlocks` → 22 findings; then `ReviewProposer.Tick` with the production runner): `tick: {Groups:4 Inserted:4 Extended:0 Muted:0 Drafted:2}`; a second tick `{Groups:4 Inserted:0 …}`, no model call.
- L-77 candidate · correctness @ `tools/swarmery/internal/api` · evidence `finding:8, 9, 10` (phases 3, 4) · "When touching tools/swarmery/internal/api/phase_landing.go, check that vcs.provider resolution, base-fallback push refusal, and pr_open/merged state restoration are all exercised by multi-repo and return-with-feedback test paths, not just the single-repo happy path."
- L-78 candidate · correctness @ `tools/swarmery/internal/repoprovider` · `finding:1, 3, 5, 21` (phases 1, 2, 6) · "When touching tools/swarmery/internal/repoprovider, check that any new file write preserves restrictive permissions (like credstore.go's dir check and ask.go's settings.local.json mode) and that redaction/classification in errors.go runs before truncation, not after."
- L-79 candidate · correctness @ `tools/swarmery/internal/wsingest` · `finding:7, 15` (phases 3, 4) · `(draft pending)` — the model found no shared thread.
- L-80 candidate · quality @ `tools/swarmery/internal/api` · `finding:18, 22` (phases 5, 6) · `(draft pending)` this run; it drafted on 2 of 3 scratch runs.

**Verification** (final tree `2ba7303d`). `go vet ./...` clean · `go test ./internal/lessons/... ./internal/phaserun/... ./internal/api/... ./internal/store/... ./internal/surprise/... ./cmd/swarmery/... -timeout 30m` → all ok (lessons 9s, phaserun 86s, api 203s, store 22s, surprise 3s, cmd/swarmery 12s) · `npm run build` ✓ · `npm test` → 120 files / 1200 tests passed · biome clean on touched files · gofmt clean · `activeguard_test` green.

**Where reality diverged.** (1) The worktree was cut from `7059bd57`, before phases 7/9/13/15. I fast-forwarded it to origin/main. Phase 18 is still unmerged (`origin/swarm/phase-42813`), but no task here needs its code. (2) The doc's reference repeats ("plan-conformance in 3 and 4; contract in 1 and 6") are not in the backfill. The seed follows the real backfill: correctness repeats in repoprovider (phases 1, 2, 6), api (3, 4) and wsingest (3, 4), plus quality in api (5, 6). (3) `surprise.AreaOf` did not exist, so I added it. Plain `AreaOverlap` would merge `tools/swarmery/README.md` with `internal/api/phaserun.go` into one contract group, so grouping is bounded to areas at most one level apart. (4) "Reject" is `lessons.Dismiss`. The agent_hub DTO serves `retro_lessons`, so `source` went onto `lessons.Lesson` (`api/lessons.go`) instead, and `agent_hub.go` is untouched. (5) `review_findings` rows land on the next wsingest scan, not at `recordReview`. A delayed, coalesced Kick plus an hourly tick replaces "call after recordReview". (6) The schema adds `review_type`/`review_area` and `lesson_mutes.muted_at`/`lesson_id`. An expired mute lifts only for a finding newer than the dismissal. (7) `ForReviewer` writes nothing to `lesson_uses` (its CHECK is phaserun|planrun). Its scope is the prior plus posterior forecasts. (8) On the live copy the first draft prompt returned 0 lessons for all 4 groups. It now asks for a shared thread and states the title and guidance limits. (9) Size came out L, not M.

**Deferrals.** The live daemon (migration 119) and the unmerged workspace branch `chore/vnt-7-backfill-landing-reviews` mean the operator's dashboard shows no review candidates until both land. The plan review stage (`plan_review.go`) writes no `kind: review` block, so plan-round findings never reach `review_findings`.

**Blocked calls:** none. **Delegation cost:** none (no subagents). **What would have made this cheaper:** a worktree cut from current main; checking the doc's reference repeats against the backfill; a line in the doc saying `review_findings` rows come from the wsingest scan.
