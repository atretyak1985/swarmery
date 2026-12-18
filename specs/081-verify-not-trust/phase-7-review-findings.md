# Phase 7 — review_findings projection + backfill of the 9 reference docs
Status: Done
**Covers:** SC-8
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-7-review-findings` · **Depends on:** 1 · **Estimate:** M (1–2 days)
**Verify:** normal
**Review:** on
**Model:** opus
**Effort:** high

## Goal

Review findings become data. wsingest projects every `kind: review` block (D7, D42) of every phase doc — written by the daemon reviewer or the interactive run-plan — into a new `review_findings` table (one row per finding, with round, type, file, line, criterion, test_caught, evidence, resolved_by). The daemon's `AppendReviewFindings` writes the structured block instead of quoted prose. Phases Done before this migration's `applied_at` are «legacy review» and keep their status (D21). The 9 docs of `2026-10-09-phase-landing-repo-provider` are backfilled by hand with commit/test evidence from PR #512 (D37), so wave 2 has real data on day one.

## Files to Create

- `tools/swarmery/internal/store/migrations/NNNN_review_findings.sql` — `review_findings(id, workspace_task_id, phase_id, doc_path, round TEXT, finding_id TEXT, type TEXT CHECK(type IN ('correctness','silent-failure','contract','plan-conformance','quality')), file, line INTEGER, criterion, test_caught INTEGER, evidence, note, resolved_by TEXT, source TEXT CHECK(source IN ('daemon','interactive','backfill')), created_at)`; unique `(doc_path, round, finding_id)`; `review_blocks(doc_path, round, verdict, complete, scope_left_json, checked_callers_json, written_at)`; the migration also records its own `applied_at` in `schema_migrations` (verify the store exposes it; else add `review_findings_cutoff` to `config`).
- `tools/swarmery/internal/wsingest/review_blocks.go`, `review_blocks_test.go` — parse with `mdfence.ParseReviews`, upsert rows, delete rows of blocks no longer in the doc, compute `legacy` for phases Done before the cutoff; fixtures: a two-round doc, a plan-round doc, a legacy done doc without a block.
- `tools/swarmery/web/src/pages/plans/ReviewFindings.tsx` + test — findings table under the Review tab (inline), grouped by round, with «legacy review» badge.

## Files to Modify

- `tools/swarmery/internal/wsingest/review.go` — `AppendReviewFindings(docPath, block ReviewBlock, round int, now)` writes the yaml block under `## Review` (creating the section before `## Forecast` if absent); keep the old prose path as a fallback when the reviewer produced no block (marked `unparsable` so phase 9 can treat it as incomplete).
- `tools/swarmery/internal/phaserun/review.go` — parse the reviewer output with `mdfence.ParseReviews`; store the block text in `phase_reviews.findings` (unchanged column) and call the new append on FAIL and on PASS alike (PASS blocks carry zero findings and `complete: true`).
- `tools/swarmery/internal/api/epics.go` — findings in the phase payload; `GET /api/epics/{taskId}/phases/{phaseId}/findings`.
- Workspace docs (not the code repo): the 9 phase docs under `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/09/phase-landing-repo-provider/plan/phase-{1..9}-*.md` gain a `## Review` section with one `kind: review` block (round 1; round 2 where a fix round happened and the doc says so; phase 5: `complete: false`, `scope_left: [DiffView/TaskDiff, PhaseCard, mocks]` from SUMMARY.md). Each finding: `type`, `file`, `criterion: SC-n` when the spec names it, `test_caught`, `evidence: <commit sha from PR #512 or test name>`.

## Implementation Details

- Source attribution: blocks written by the daemon carry `source: daemon` (set by `AppendReviewFindings`); interactive blocks default to `interactive`; backfilled ones set `source: backfill` explicitly.
- Legacy rule (D21): a phase whose `Status: done` (or all criteria ticked) and whose `## Completion Report` is non-empty with a `written_at`/commit date before the migration `applied_at`, and which has no `kind: review` block → `legacy_review = 1` on `epic_phases`; the Review tab shows the badge; no status change and no needs-you item.
- Findings idempotency: `finding_id` is the block's `id` (reviewer assigns `F1…`); absent ids are generated as `r<round>-<index>` deterministically.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-7-review-findings from main (phase 1 merged). Go module tools/swarmery; web in tools/swarmery/web. Workspace (a separate git repo, commit there on a branch too): /Volumes/Work/swarmery-workspace. Paths below are relative to the swarmery worktree root unless absolute.

Read first: CLAUDE.md; tools/swarmery/internal/mdfence/review.go; tools/swarmery/internal/wsingest/{review.go,epics.go,artifacts.go}; tools/swarmery/internal/phaserun/review.go; tools/swarmery/internal/store/migrations/0106_phase_reviews.sql; tools/swarmery/internal/api/epics.go; the 9 reference docs and SUMMARY.md under /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/09/phase-landing-repo-provider/plan/; `git -C /Volumes/Work/swarmery log --oneline 76472158^..76472158` and the PR #512 commits (`gh pr view 512 --json commits`).

Tasks:
1. Migration NNNN_review_findings.sql (tables in the phase doc) and a way to read the migration's applied_at (store helper + test).
2. wsingest/review_blocks.go: project every kind: review block per doc into review_blocks + review_findings (upsert, delete-missing, deterministic finding ids); compute epic_phases.legacy_review per the D21 rule; fixtures + tests including an idempotency test and a legacy fixture that must keep status done with no needs-you item.
3. wsingest/review.go: AppendReviewFindings now writes the yaml block under ## Review (create the section before ## Forecast when absent); prose fallback marked unparsable; tests.
4. phaserun/review.go: parse the reviewer output with mdfence.ParseReviews; call the append on PASS and FAIL; source: daemon; keep fix-round behaviour unchanged (phase 9 changes it); golden tests updated.
5. API + web: GET …/findings; ReviewFindings table on the Review tab (inline), legacy badge; uk+en; vitest.
6. Backfill (workspace repo, branch chore/vnt-7-backfill-landing-reviews): for each of the 9 reference docs add ## Review with a kind: review block. Build each finding from the doc's Completion Report prose ("Independent review … REQUEST_CHANGES (P1: …)") and cite evidence as the commit sha from PR #512 that fixed it or the test name the doc names (e.g. TestClassifyRedactsBeforeTruncating). Phase 5: complete: false, scope_left from SUMMARY.md. Do not change any other line of those docs. Run the daemon's wsingest on the workspace (go test fixture or `swarmery scan --once` if available) and paste the resulting review_findings count per phase into the Completion Report.
7. Bump nothing in plugins/core (no plugin change in this phase) unless you touched plugins/**.

Verify:
- cd tools/swarmery && go test ./internal/wsingest/... ./internal/phaserun/... ./internal/api/... ./internal/store/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- cd tools/swarmery && make build
- git -C /Volumes/Work/swarmery-workspace diff --stat   (only the 9 phase docs changed)

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back with commits in both repos, test output, per-phase finding counts. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (parser, contract). Phases 8, 9, 12 read `review_findings`.

## Acceptance Criteria

- [x] migration applies on fresh and copied live DB; `applied_at` readable (test)
- [x] wsingest projects two-round and plan-round fixtures into `review_findings`/`review_blocks` idempotently; blocks removed from a doc remove their rows
- [x] legacy fixture: Done phase before cutoff without a block → `legacy_review = 1`, status unchanged, no needs-you item (test)
- [x] `AppendReviewFindings` writes a parsable `kind: review` block under `## Review` on PASS and FAIL (tests); prose fallback marked unparsable
- [x] Review tab shows the findings table and the legacy badge; `npm test` + `npm run build` green
- [x] 9 reference docs carry `kind: review` blocks with commit/test evidence; phase 5 has `complete: false` + `scope_left`; wsingest reports ≥ 1 finding for each of phases 1, 2, 3, 4, 6 and the counts are in the Completion Report
- [x] [LAND] PR for feat/vnt-7-review-findings merged into main
- [x] [LAND] workspace branch chore/vnt-7-backfill-landing-reviews merged

## Notes

- Do not generate findings with a model (D37); every backfilled finding cites a commit or a test.
- Phase 9 changes verdict/round handling; this phase only stores and renders.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/wsingest, tools/swarmery/internal/phaserun, tools/swarmery/internal/store/migrations, tools/swarmery/web/src/pages/plans, workspace/working/2026/10/09/phase-landing-repo-provider]
files: [tools/swarmery/internal/wsingest/review_blocks.go, tools/swarmery/internal/wsingest/review.go, tools/swarmery/internal/phaserun/review.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["schema_migrations has no applied_at column", "wsingest rescan rewrites rows and loses resolved_by set by phase 9"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T16:45:00Z
areas: [tools/swarmery/internal/wsingest, tools/swarmery/internal/phaserun, tools/swarmery/internal/store, tools/swarmery/internal/mdfence, tools/swarmery/internal/api, tools/swarmery/web/src/pages/plans, workspace/working/2026/10/09/phase-landing-repo-provider]
files: [tools/swarmery/internal/store/migrations/0122_review_findings.sql, tools/swarmery/internal/wsingest/review_blocks.go, tools/swarmery/internal/wsingest/review.go, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/api/review_findings.go, tools/swarmery/web/src/pages/plans/ReviewFindings.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["0120 is already claimed by two open branches — numbering 0122 may still collide at landing", "the workspace repo lives outside the worktree root; the sandbox may refuse writes there, leaving the backfill to the operator", "the Review tab only exists for daemon-run phases (hasReviewTab), so interactive/backfilled findings need the gate widened", "ReviewFixNote points the fix run at ## Review findings; moving findings to ## Review must move the note too"]
confidence: 0.6
```

## Completion Report

**Shipped (swarmery worktree, branch `swarm/phase-42802` — the harness branch, not `feat/vnt-7-review-findings`; fast-forwarded onto `16e4dcf7` first because phase 1 was on origin/main but not in the run's base):**
- Migration `0122_review_findings.sql`: `review_blocks` (one row per doc+round: verdict, complete, scope_left/checked_callers/resolves JSON, unparsable, source, written_at), `review_findings` (one row per finding, CHECKed type/source, unique `(doc_path, round, finding_id)`), `epic_phases.legacy_review`. `store.MigrationAppliedAt` reads `schema_migrations.applied_at` (the column already existed) as the D21 cutoff.
- `wsingest/review_blocks.go`: every `kind: review` block projected per scan (upsert, delete-missing, ids else `r<round>-<n>`; `resolved_by` derived from later rounds' `resolves`, never cleared by a rescan unless its round leaves the doc); orphan rows swept with their phase; `legacy_review` per D21 (Done + filled report dated — report `written_at:` else doc mtime — before the cutoff + no block), sticky once set; `parserVersion` v11.
- `wsingest.AppendReviewFindings(docPath, ReviewBlock, round, now)`: re-renders the reviewer's block with the daemon's round/verdict, `source: daemon`, `written_at`, appended under `## Review` (section created before `## Forecast`, else before the report, else EOF). Fallback: a minimal `unparsable: true` / `complete: false` block + the quoted prose. `NextReviewRound` keeps rounds unique.
- `phaserun/review.go`: parses the reviewer output with `mdfence.ParseReviews`; appends on PASS and FAIL (second FAIL is recorded too); `phase_reviews.findings` holds the block text when there is one; fix-round logic unchanged. `ReviewFixNote` now points the fix run at the latest block.
- API: `reviewBlocks` + `legacyReview` on every epic phase; `GET /api/epics/{taskId}/phases/{phaseId}/findings`.
- Web: `ReviewFindings.tsx` (per-round table, verdict/source/incomplete/unparsable chips, legacy badge) inline on the Review tab; the tab now also opens for never-run phases with rounds or the badge (`showsReviewTab`); `countFindings` counts a block's findings; en + uk.
- `mdfence.Review` gained `Source`, `WrittenAt`, `Unparsable` (additive).

**Commits:** 4f14efbc (migration + applied_at) · 925b57a7 + 59327f26 (projection + legacy) · dda2f75d (block append + phaserun) · 0ce00e85 (API + web) · f1fc4e6d (findings count). Workspace repo: branch `chore/vnt-7-backfill-landing-reviews` = `3ca1db40` (parent `3070d8e`, main).

**Backfill — wsingest projection of the 9 docs (scratch test over the branch's files):**
| Phase | blocks | findings | resolved | notes |
|---|---|---|---|---|
| 1 | 2 (1 FAIL, 2 PASS) | 4 | 4 | round 2 = fix round the report names |
| 2 | 1 FAIL | 2 | 0 | no second review round |
| 3 | 1 FAIL | 3 | 0 | |
| 4 | 1 FAIL | 6 | 0 | |
| 5 | 1 FAIL, complete: false | 5 | 0 | scope_left: DiffView/TaskDiff, PhaseCard, mocks |
| 6 | 1 FAIL | 2 | 0 | |
| 7 / 8 | 1 PASS each | 0 | 0 | APPROVE |
| 9 | 1 INCONCLUSIVE, complete: false | 0 | 0 | no review was run |
Every finding cites the PR #512 fix commit and the tests it added (names checked against the commits); 0 parse errors; legacy 0. `git -C <workspace> diff --stat main..chore/vnt-7-backfill-landing-reviews` → `9 files changed, 333 insertions(+)`.

**Verification:** `go vet ./...` clean · `go test ./internal/{wsingest,phaserun,api,store,mdfence}/... -timeout 30m` (with `SWARMERY_ROUTE_PHASERUN` unset) → all `ok` (wsingest 27s, phaserun 432s, api 838s, store 132s, mdfence 3s) · `npm run build` ✓ · `npm test` 1142/1157 — the 14 failures in 7 locale files (`Unknown variable dynamic import: ../locales/*/today-sessions.mjs`) fail identically on the pre-change web tree (lent-node_modules worktree env); two `Plans.*` timeouts under load pass alone (24 files / 329 tests) · biome lint clean on touched files · `make build` ✓.

**Deviations / Where reality diverged:** migration is 0122 (0120 is claimed by two open branches; may still collide at landing). The workspace branch was built with git plumbing (temp index, `commit-tree`, `update-ref`) instead of a checkout: the workspace is on `main` with 156 uncommitted changes from other sessions and is scanned live, so its HEAD, index and working tree were not touched — the blocks reach the live daemon only when that branch merges (the [LAND] box). The Review tab gate had to widen (backfilled phases never ran). `countFindings` fix was not in the plan: storing block text would have shown "0 findings" on a FAIL. The posterior's risks held except the write refusal.

**Found:** `SWARMERY_ROUTE_PHASERUN=active` leaks from the daemon env into agent shells and fails 5 `TestStart_*Model*` tests (pass with it unset). Backfilled findings of phases 2–6 read "open" — no second review confirmed them; phase 9 must not read open backfill findings as blockers. `TestLinkEventsSurviveClientHangup` flaked once under load, passes alone.

**Blocked calls:** 0. **Delegation cost:** none (no subagents). **What would have made this cheaper:** the phase doc naming the Review-tab gate (`hasReviewTab`), the `countFindings` consumer of `phase_reviews.findings`, and that the workspace is dirty on `main`.
