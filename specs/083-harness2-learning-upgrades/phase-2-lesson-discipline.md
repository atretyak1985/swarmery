# Phase 2 — Lesson discipline: one lesson, confidence, NO_ENTRY
Status: Done
**Covers:** SC-4
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/h2-2-lesson-discipline` · **Depends on:** — · **Estimate:** S–M (≤1 day)
**Verify:** normal
**Review:** on
**Effort:** medium

## Goal

Harness² lets its reflector write at most one durable lesson, makes it state its confidence and why, and treats "nothing transferable here" as a valid answer. Swarmery's generators return 0–2 lessons with no confidence, so the review queue shows strong and weak candidates at the same weight. Apply D6.

## Files to Create

- `tools/swarmery/internal/store/migrations/0133_lesson_confidence.sql` (or next free) — `surprise_lessons.confidence TEXT NOT NULL DEFAULT 'medium'`, `confidence_reason TEXT NOT NULL DEFAULT ''`; existing rows keep `medium`. Where the generator already logs a run (the lesson generation log/run record), add `no_entry_reason` there; if no such record exists, store it on the source phase run's existing log line and say so in the report.
- golden prompt fixtures for both generation prompts under `tools/swarmery/internal/lessons/testdata/`.

## Files to Modify

- `tools/swarmery/internal/lessons/prompt.go` — both prompts (surprise-born and review-born): "Return 0 or 1 lessons"; add `"confidence": "high"|"medium"|"low"` and `"confidence_reason"`; a lesson resting on a single run, or on a run where several things changed at once, is at most `low`; with no concrete, reusable contrast return `{"lessons":[], "no_entry_reason":"…"}`. Attribution comment for wording adapted from Harness².
- `tools/swarmery/internal/lessons/validate.go` — reject a lesson without a valid confidence; reject an empty array without `no_entry_reason`; if a model still returns two lessons keep the first and log the second's title.
- `tools/swarmery/internal/lessons/generate.go`, `review.go` — persist the new fields; Accept on a `low` lesson requires an explicit confirm flag from the API (the UI's second click).
- `tools/swarmery/internal/lessons/inject.go` — `Rank`: at equal score, high > medium > low before recency.
- web review queue — confidence badge; for `low`, Accept opens a confirm step; uk+en.

## Implementation Details

- Do not change area-glob rules ("never `*`"), evidence-id validation or what gets injected.
- Accept stays the only path to `active`; `activeguard_test.go` must still pass.
- Keep the review-born prompt's "return exactly the area_globs listed" rule.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/h2-2-lesson-discipline from main. Go module tools/swarmery; web in tools/swarmery/web.

Read first: CLAUDE.md; tools/swarmery/internal/lessons/{prompt.go,generate.go,validate.go,review.go,inject.go,fromreview.go} and tests; tools/swarmery/internal/store/migrations/{0084,0129}*.sql; the review queue page under tools/swarmery/web/src/pages (Lessons.tsx). Plan README D6 is the contract.

Tasks:
1. Migration (next free number): confidence + confidence_reason on surprise_lessons; no_entry_reason where the generator records a run.
2. prompt.go: both prompts return ≤1 lesson with confidence + confidence_reason, or [] with no_entry_reason; golden prompt tests.
3. validate.go: missing confidence rejected; [] + reason accepted; [] without reason rejected; two lessons truncated to one with a log line (tests).
4. review.go + API: Accept of a low lesson needs an explicit confirm flag (test); inject.go Rank tie-break by confidence (test).
5. Web: badge + confirm step for low; uk+en; vitest.

Verify:
- cd tools/swarmery && go test ./internal/lessons/... ./internal/api/... -timeout 30m
- cd tools/swarmery && make test
- cd tools/swarmery/web && npm run build && npm test

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

None. Shares `inject.go` with phase 1; rebase on whichever lands first.

## Acceptance Criteria

- [x] Migration applied; existing rows default to `medium`
- [x] Both prompts return ≤1 lesson with `confidence` + `confidence_reason`, or `[]` + `no_entry_reason`; golden prompt tests
- [x] Validation tests cover: missing confidence, empty with reason, empty without reason, two lessons truncated
- [x] `no_entry_reason` stored and visible where generation runs are shown
- [x] Accept of a `low` lesson needs the confirm flag (API test) and a second click (vitest); badge shown for every confidence
- [x] `Rank` breaks equal-score ties by confidence before recency (test)
- [x] `make test`, `npm test`, `npm run build` green; `activeguard_test.go` passes
- [x] [LAND] PR for feat/h2-2-lesson-discipline merged into main

## Notes

- Phase 7 compares the accept rate before and after this phase; record the merge date in the Completion Report.

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: ErrNeedsConfirm
    evidence: tools/swarmery/internal/lessons/review.go:37
  - id: confidenceRank
    evidence: tools/swarmery/internal/lessons/validate.go:47
  - id: nullStr
    evidence: tools/swarmery/internal/lessons/review.go:160
  - id: lesson_generations.no_entry_reason
    evidence: tools/swarmery/internal/store/migrations/0133_lesson_confidence.sql:28
drift: []
checked_callers:
  - tools/swarmery/internal/api/lessons.go:142
  - tools/swarmery/internal/api/triage_accept.go:237
  - tools/swarmery/internal/api/triage_accept.go:290
  - tools/swarmery/internal/lessons/fromreview.go:400
  - tools/swarmery/internal/lessons/generate.go:220
  - tools/swarmery/internal/lessons/generate.go:237
source: daemon
written_at: "2026-11-02T20:37:27Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: ErrNeedsConfirm
    evidence: tools/swarmery/internal/lessons/review.go:37
  - id: transition
    evidence: tools/swarmery/internal/lessons/review.go:419
  - id: decodeLessonBody
    evidence: tools/swarmery/internal/api/lessons.go:109
  - id: lesson_generations.no_entry_reason
    evidence: tools/swarmery/internal/store/migrations/0134_lesson_confidence.sql:28
  - id: lesson_generations columns NOT NULL
    evidence: tools/swarmery/internal/store/migrations/0084_lessons_from_surprise.sql:84
drift: []
checked_callers:
  - tools/swarmery/internal/api/lessons.go:142
  - tools/swarmery/internal/api/triage_accept.go:237
  - tools/swarmery/internal/lessons/generate.go:200
  - tools/swarmery/internal/lessons/fromreview.go:400
source: daemon
written_at: "2026-11-02T22:03:53Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-23T15:00:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/internal/store/migrations, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/lessons/prompt.go, tools/swarmery/internal/lessons/validate.go, tools/swarmery/internal/lessons/review.go, tools/swarmery/web/src/pages/Lessons.tsx]
size_band: S
duration_band: 30m-90m
outcome: done
risks: ["there is no generation-run record to hold no_entry_reason", "golden prompt tests already pin the old wording in several places"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-11-02T19:20:00Z
areas: [tools/swarmery/internal/lessons, tools/swarmery/internal/store/migrations, tools/swarmery/internal/api, tools/swarmery/web/src/pages, tools/swarmery/web/src/api, tools/swarmery/web/src/locales]
files: [tools/swarmery/internal/store/migrations/0133_lesson_confidence.sql, tools/swarmery/internal/lessons/prompt.go, tools/swarmery/internal/lessons/validate.go, tools/swarmery/internal/lessons/generate.go, tools/swarmery/internal/lessons/fromreview.go, tools/swarmery/internal/lessons/review.go, tools/swarmery/internal/lessons/inject.go, tools/swarmery/internal/api/lessons.go, tools/swarmery/internal/api/triage_accept.go, tools/swarmery/web/src/pages/Lessons.tsx, tools/swarmery/web/src/api/lessons.ts]
size_band: M
duration_band: 90m-3h
outcome: done
risks: ["the earlier run's work is not in this worktree (clean main) — everything restarts from zero", "lesson_generations is shown nowhere — no_entry_reason needs a read endpoint + a small UI list to be visible", "review-born path has no run record — its no_entry_reason goes on the candidate's cause text and the tick log line", "ParseOutput signature change breaks lessons/fromreview test fixtures", "lingui catalogs must be re-extracted for en+uk"]
confidence: 0.65
```

## Decisions

- **D-1** (stop) — The run touched protected paths: (the guard refused 1 attempt; see guard.log). Allow (add to scope) or reject? → allow (add to scope)
- **D-5** (stop) — The run touched protected paths: (the guard refused 2 attempts; see guard.log). Allow (add to scope) or reject? → allow (add to scope)

## Completion Report

**Rebase run (2026-11-03).** This worktree again started at main `32c339d4` without the work. The three commits below were on `origin/swarm/phase-45263` and were fast-forwarded in. Then, per L-78, I rebased them onto origin/main `84237ea7`, which had merged phase 1 (#704). Phase 1 took migration number 0133 (`0133_lesson_effect_verdict.sql`), so this phase's migration is now **`0134_lesson_confidence.sql`**, tested by `migrate_0134_test.go`; main's `migrate_0133_test.go` is kept. Both sides added entries to the `insights-system.po` conflicts (en+uk), and both sets were kept. `inject.go`/`Rank` merged without conflict. New commits: `9a016e2a` (migration), `5b40d55c` (Go), `7444f1fb` (web). The hashes in the list below are the pre-rebase ones. Re-verified after the rebase: `go vet ./...` OK; `go test` on all 123 non-api packages ok; `go test -timeout 30m ./internal/api` ok (416s), both with the routing env unset; `npm run build` ✓; vitest 163 files / 1767 tests passed; `i18n:check` 0 missing. The `fix/pr705-conflicts` branch (same 3 old commits, no fix yet) is superseded by this rebase.

**Shipped** (branch `swarm/phase-45263`, 3 commits, originally on 32c339d4, now rebased onto 84237ea7) — SC-4, D6, D-1:
- `9e1e496a` migration `0133_lesson_confidence.sql`: `surprise_lessons.confidence` (high|medium|low, CHECK, default `medium` — every existing row reads `medium`), `confidence_reason`, `lesson_generations.no_entry_reason`; `migrate_0133_test.go`.
- `aa4e37f5` Go: `MaxLessons = 1`. Both prompts (`prompt.go`) say "Return 0 or 1 lessons" and share `confidenceRules`: confidence plus confidence_reason, "a lesson resting on a single run, or on a run where several things changed at once, is at most low", and `{"lessons":[],"no_entry_reason":"…"}` (attribution comment: Harness² D6). The review prompt keeps "return exactly the area_globs listed". Golden fixtures are in `internal/lessons/testdata/{surprise,review}_prompt.golden` (`-update` flag). `ParseOutput` now returns `Parsed{Lessons, NoEntryReason, Dropped}`. It rejects `[]` without a reason and keeps the first of N lessons, logging and naming the rest. Each dropped lesson is a `Rejection` ("dropped: …") in `rejected_json`. `ValidateCandidate` rejects a missing or invalid confidence and an empty confidence_reason. Confidence is persisted on both paths (generate.go persist, fromreview.go insert/extend). `no_entry_reason` is stored on the `lesson_generations` row. `Accept(db, id, confirmLow, now)`: the `low` guard sits inside the UPDATE, and refusals return `ErrNeedsConfirm` (wraps `ErrState`, so 409). `POST /api/lessons/{id}/accept {"confirm":true}`. `Rank` breaks equal-score ties by confidence, then recency. New `GET /api/lessons/generations` (`lessons.ListGenerations`).
- `ac1defab` web: `ConfidenceBadge` on every card (reason shown as tooltip). `useAccept` + `LowConfidenceConfirm`: on a `low` lesson the first Accept opens a confirm step, and "accept anyway" sends `confirm: true`. This applies on both the card and `LessonDetail`. `GenerationLog` ("Runs that produced no lesson") shows `no_entry_reason`, rejections or failures. Intro text updated. uk+en catalogs complete (`i18n:check` 0 missing).

**Verification**
- `go test ./internal/lessons/` ok; `go test ./internal/api -run 'Lesson|Triage'` ok; `go test ./internal/store -run TestMigrate013` ok. `activeguard_test.go` passes (it is part of the lessons package).
- New tests: TestParseOutputSchema (empty+reason, empty without reason, blank reason), TestParseOutputTruncatesToOneLesson, TestGenerateKeepsTheFirstOfTwoLessons, TestGenerateStoresTheNoEntryReason, TestGeneratePersistsConfidence, ValidateCandidate no/bad confidence and no reason, Accept low confirm (lessons + `TestAcceptOfALowLessonNeedsTheConfirmFlag` API), `TestLessonGenerationsEndpoint`, `TestRankBreaksEqualScoreTiesByConfidence`, Surprise/Review prompt golden tests.
- `npm run build` ✓ built; `npm test` 162 files / 1759 tests passed. A first full run had 3 load-flaky files (NeedsYou, Plans.affordances, Plans.deepLink). They passed alone, and the re-run was fully green. vitest `Lessons.test.tsx` 6/6: badge for high/medium/low, second click for low, one click for high, no_entry_reason shown.
- `make test` equivalent: `go vet ./...` OK, and all 124 packages `ok`, run in chunks. A single `make test` was SIGTERMed from outside twice (exit 2 / `Terminated: 15`, the tool's time limit, no failing package). Under load, `TestListApprovals` timed out once and passed alone. `TestPhaseRun_OptionalBody_StartsRunAsBefore` fails only when it inherits this headless run's `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` (routing picks haiku). Unset, `go test -count=1 ./internal/api` is ok (288s), and `phaserun`/`planrun` are ok.

**Where reality diverged:** the earlier run's work (including its migration, whose box was pre-ticked) was not in this worktree, which was a clean main. Everything was redone from zero; the migration box was re-earned by `migrate_0133_test.go`. `lesson_generations` was shown nowhere, so "visible" needed a new endpoint and UI list, as the posterior predicted. The review-born path has no run record, so its no_entry_reason goes on the candidate's cause text ("found no thread they share (…)") and on the tick log line.

**Decisions / deviations**
- Triage `lesson/accept` (`triage_accept.go`) passes `confirmLow=false`. A one-click triage accept of a `low` lesson now gets a 409: the confirm discipline is not bypassed through the inbox.
- `confidence_reason` is required, not optional ("states its confidence and why").
- D-1 (allow protected paths): only the lent phase doc under `.swarmery/plan/` was edited.

**Deferred / Found**
- The Inbox's lesson accept (`InboxDetail.tsx` → `acceptLesson(id)`) has no confirm step. A `low` lesson there surfaces the daemon's 409 error. Follow-up: route it to the Lessons page or add the same confirm.
- By the prompt's own rule, almost every surprise-born lesson rests on a single run, so most will be `low` and need the second click. That is D6 as written; phase 7's accept-rate comparison should expect it.
- `internal/api/phaserun_model_test.go` clears `SWARMERY_PHASERUN_MODEL` but not the routing env. Any daemon-dispatched run fails it. Follow-up: `t.Setenv` both routing knobs to "".
- Merge date for phase 7: not merged yet ([LAND] is the operator's).

**Blocked calls:** two phase-guard refusals of Bash on `.swarmery/plan/`; I switched to Read/Edit. A Python report insert matched the "## Completion Report" text inside the agent prompt and cut off the sections after it. I restored them by hand from the lent original, with this run's ticks and posterior. **Delegation cost:** none (no subagents). **What would have made this cheaper:** carrying the earlier run's commits into the worktree, or unticking its box when the work was lost.
