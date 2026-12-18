# Phase 14 — Lessons from surprise

**Covers:** SC-25

## Context

This is where "models don't learn after training" is addressed at system level: an understood surprise is turned into knowledge that future runs receive. Existing store: retro lessons with cross-task identity (`norm_title`, migration 0070) and R11 "lesson re-learned" (`internal/advisor/rules_lesson.go`); lifecycle proposed → accepted → adopted → verified (`internal/advisor/advisor.go`).

A lesson is small on purpose:
- `guidance` — one sentence, imperative, specific ("In internal/ingest, cache usage fields live under usage.cache_creation; the flat total is legacy.")
- `area` — glob(s) where it applies
- `evidence` — phase ids, file:line, commit shas
- `source` — surprise run id + divergence paragraph
- `status` — candidate → active → retired

## Steps

- [x] **14.1** Extend the lessons store with `area_globs`, `guidance`, `evidence_json`, `source_phase_run`, `status`, `activated_at`, `retired_at`, `retire_reason` (migration; existing lessons get `area = *`, status active).
- [x] **14.2** Candidate generation for runs above the surprise threshold that have a divergence paragraph: a headless run at low effort (Opus 5.5 or sonnet, env-configurable) reads forecast, actuals, divergence paragraph and the diff stat, and returns 0–2 lessons in a strict JSON schema, each citing evidence present in its input (validated like retroanalysis citations). No lesson without a cited cause.
- [x] **14.3** Optional: classify the divergence cause {spec wrong, code differs from assumption, scope grew, tooling/env, model fallback, other} via phase 9 `internal/decide` (shadow first); store on the surprise row for analytics.
- [x] **14.4** Dashboard review queue: accept (→ active), edit, merge with an existing lesson (norm_title match suggested), dismiss.
- [x] **14.5** R11 already flags a lesson learned twice; make it link the new candidate to the existing lesson instead of creating a duplicate.
- [x] **14.6** Tests: schema validation, citation validation, dedup path.

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, turn understood surprises into
> reviewable, area-scoped lesson candidates as specified in steps 14.1–14.6,
> building on the existing retro lessons store and advisor lifecycle. Every
> lesson must cite evidence present in its input; candidates never become
> active without operator action. Done means: migration + tests pass, review
> queue works on fixtures, R11 links duplicates, `make test` and
> `npm run build` green.

## Acceptance criteria

- [x] Candidate generation rejects any lesson whose evidence ids are not in its input.
- [x] No code path sets `status = active` except the operator action.

## Forecast

```yaml
kind: posterior
written_at: 2026-09-23T14:30:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/internal/store, tools/swarmery/internal/api, tools/swarmery/internal/advisor, tools/swarmery/internal/claudeflags, tools/swarmery/cmd/swarmery, tools/swarmery/web/src]
files: [tools/swarmery/internal/store/migrations/0084_lessons_from_surprise.sql, tools/swarmery/internal/lessons/*.go, tools/swarmery/internal/api/lessons.go, tools/swarmery/internal/api/routes.go, tools/swarmery/internal/advisor/rules_lesson.go, tools/swarmery/web/src/api/lessons.ts, tools/swarmery/web/src/pages/Lessons.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["retro_lessons.retro_id is NOT NULL + rows are delete/reinserted on rescan, so surprise candidates need a sibling table", "divergence extractor exists only client-side (Plans.tsx) and must be ported to Go", "new spawn site must be registered in claudeflags spawn-site/default tests", "14.3 optional decide question skipped for budget"]
confidence: 0.65
```

## Completion Report

**Status:** all six steps shipped, and both acceptance criteria are met. Steps 14.1, 14.2 and 14.4–14.6 are commit `b65e227` on `swarm/plan-546`. The optional step 14.3 was skipped in the first run and shipped in a follow-up run on 2026-09-24 (`d2a2cde` + `b51f30f`, see the section below).

**What shipped**
- **14.1 — migration `0084`.** It adds `area_globs`, `guidance`, `evidence_json`, `source_phase_run`, `status`, `activated_at`, `retired_at` and `retire_reason` to `retro_lessons`; existing rows get `*` and `active`. It also creates two tables:
  - `surprise_lessons`: indexed on status, norm_title and phase, no FKs.
  - `lesson_generations`: one row per run, which makes generation idempotent.
- **14.2 — `internal/lessons` (new).** The surprise scorer's new `Scored` hook starts generation in the background. It runs only when the surprise index is ≥ `SWARMERY_SURPRISE_NOTIFY` and the Completion Report has a "Where reality diverged" paragraph.
  - The model sees the forecast, actuals, that paragraph and the diff stat, each tagged `[E:kind:id]`. It must return strict JSON with 0–2 lessons.
  - A lesson is dropped if it has no cause, no evidence, or cites an id it wasn't given.
  - Model and effort are set by `SWARMERY_LESSON_MODEL` (default `claude-sonnet-5`) and `SWARMERY_LESSON_EFFORT` (default `low`).
  - `SWARMERY_LESSONS` is on by default, because no model call can happen without a surprise and a divergence paragraph.
  - The spawn site is registered in the claudeflags tests.
- **14.4 — review API and Lessons page.** `GET /api/lessons`, plus PATCH and accept/merge/dismiss/retire, all behind `requireLocalOrigin`. Merge suggestions come from `norm_title` and word overlap. There is a new Lessons page under Insights, with mock data.
- **14.5 — duplicates.** A match with an existing candidate or active lesson adds a recurrence instead of a new row. A match with a retro lesson is recorded as `linked_norm_title`. R11 findings list the matching `surprise_lessons` ids.
- **14.6 — tests.** They cover the schema, citations (both uncited and invented ids), idempotency, dedup, the review lifecycle, a 403 on a foreign Origin, the R11 link and the Scored hook. `activeguard_test.go` statically scans every non-test Go file. Only `review.go:Accept` may write `'active'`. No status may be set from a parameter, and every insert must use `'candidate'`.

**Verification (controller re-ran on the reconciled tree)**
- `go build` and `go vet` are clean, and `go test ./...` is all ok.
- Gated coverage is **82.7%**.
- `npm run build` ✓ and `npm run lint` (217 files) are clean.
- AC1: `TestValidateCandidateCitations` and `TestGenerateInsertsOnlyCitedCandidates` pass.
- AC2: `TestOnlyTheOperatorActionSetsActive` passes.

**Deviations**
- **Surprise lessons live in a separate `surprise_lessons` table.** `retro_lessons` rows are deleted and re-inserted on every retro rescan, so an operator decision stored there would be lost. The two tables are linked by `norm_title`.
- **The divergence-paragraph extractor now has two copies.** It is ported from `web/src/pages/Plans.tsx` to Go (`lessons.ExtractDivergence`), and the two must stay in step.
- **14.3 was skipped at first** because of the turn budget. It shipped later, in the follow-up below.

**Where reality diverged:** the retro_lessons rescan made the planned "extend the existing store" design unsafe for operator decisions. That forced the separate table.

**[LOW-CONFIDENCE]**
- This assumes the Completion Report is ingested into `epic_phases.completion_report` before the settled scoring pass (2 min after the run ends). If it arrives later, that run never gets lessons. One live surprising run would confirm the ordering.
- The Lessons page has not been viewed in a browser (headless run).

**Found:** a failed generation is not retried. That is deliberate, so tokens aren't spent twice.

**Blocked calls:** the worktree guard refused 4 executor calls (`git -C`, a `sed -i` chain, a heredoc chained with `go test`, and a `cd`-prefixed `git diff`). Each was redone as a separate call or with Read/Edit.

**Delegation cost:** 1 implementer, 230k tokens, 115 tool calls, about 15 min. 1 reviewer; see the ledger.

**What would have made this cheaper:** the plan checking that `retro_lessons` is rescan-owned before asking to extend it in place.

**Review:** SHIP=YES, with 2 P2s, both fixed by the controller in `9c9d23d`.
1. A lesson the operator dismissed or merged came back as a fresh candidate the next time a run learned it. Dedup now remembers the review, and a merged lesson forwards the recurrence to its merge target.
2. Merging dropped the runs a candidate had already absorbed. Merge now carries all of them.

New tests: `TestGenerateRemembersADismissal`, `TestGenerateFollowsAMerge` and `TestMergeCarriesEveryRecurrence`.

Still open: if the daemon shuts down mid-generation, the `lesson_generations` row stays `running`, and that run silently never gets lessons. It is harmless for spend.

**Whole-branch review follow-up (`04f3b88`):** candidate generation now reads the "Where reality diverged" paragraph from the phase doc, not from the `completion_report` column. The debounced scan had not refreshed that column by the end-of-run pass. So a retried phase got the previous run's paragraph and was then locked out of its own. Covered by `TestLoadInputReadsTheDocNotTheStaleColumn`.

**Step 14.3 follow-up (2026-09-24, headless run, `d2a2cde` + `b51f30f`)**
- **What shipped:** a new local-classifier question, `d3.divergence_cause`, in `internal/decide/d3.go`.
  - It labels a surprising run's divergence as one of: spec-wrong, code-differs, scope-grew, tooling-env, model-fallback or other.
  - Its only input is the run's own "Where reality diverged" paragraph, the surprise summary and the top component. No transcript is read.
  - `internal/lessons/cause.go` (`CauseClassifier`) is chained onto the scorer's `Scored` hook beside lesson generation.
  - It runs in the background, only for runs at the lesson attention threshold, and never on backfill.
  - A run is asked at most once. A failing run is asked at most 3 times, and a run whose call is still in flight is skipped.
- **Shadow first:** by default the answer is recorded only in `decisions`. In active mode it is written to the new `phase_surprise.divergence_cause` columns (migration `0087`); a below-threshold answer is stored as `unknown`. NULL means the run was never classified.
  - A rescore of the run keeps the label, and a test covers that.
  - Nothing reads the label to make a decision. It is for analytics only.
- **Model fallback:** a fallback in the actuals is stored as the rules' view (`rule_value`). It is never forced as the answer, because a fallback does not by itself explain a divergence.
- **Settings:** `SWARMERY_DECIDE_D3` and `SWARMERY_DECIDE_D3_THRESHOLD` (default: shadow, 0.6). The question also appears on the Decisions page, with a label and mock data.
- **Wiring change:** the decide engine is now built before the scorer hook in `cmd/swarmery/main.go`, so `scorer.Scored` is assigned exactly once.
- **Verification:**
  - `go vet` is clean.
  - `go test ./...` passes, except for the known `systemspawn` flake `TestRunReportsATimeoutAsSuch`. It fails under full-suite load and passes on `-count=3` alone; its package was last changed in #351.
  - Gated coverage is **82.8%**.
  - `decide`, `lessons` and `surprise` pass under `-race`.
  - `npm run build` passes (tsc + vite), and biome is clean on the touched files.
  - Two changes were each shown to make a test fail: dropping the shadow gate, and dropping the in-flight claim.
- **Review:** `@code-reviewer` returned SHIP=YES with no P1/P2. Its one non-blocking note (a slow run-end call and the settled pass could both ask) was fixed in `b51f30f`.
- **Where reality diverged:** no new posterior was written. This doc already carries the first run's posterior, and a second block of the same kind would be dropped by ingest. The follow-up matched the size of that posterior's "14.3 skipped" risk, about S.
- **DEFERRED:** shadow agreement for D3 needs live traffic, the same as 9.6.
- **Blocked calls:** none refused. `timeout` is not installed on macOS, so `go test -timeout` was used. `node_modules` was not lent into this worktree, so it was symlinked from the main checkout for the build and removed afterwards (no install was run).
- **Delegation cost:** 1 `@code-reviewer` dispatch, 81k tokens, 26 tool calls, about 1.8 min. The implementation was done inline by the controller.
- **What would have made this cheaper:** writing 14.3 in the first run, when `internal/decide` and the scorer hook were already loaded in context.
