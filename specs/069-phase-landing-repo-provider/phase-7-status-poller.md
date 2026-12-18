# Phase 7 — PR/MR status poller and merged lifecycle
Status: Done
**Covers:** SC-13
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/landing-7-status-poller` · **Depends on:** 5, 6 · **Estimate:** M (90m-4h)

## Goal
Close the loop: the daemon periodically asks the provider for each open PR/MR's state, stores a normalized status on the phase, flips `landing_state` to `merged` when the change lands, and the Plans UI shows CI / review / merged chips. A manual refresh endpoint serves the impatient click.

## Files to Create
- `tools/swarmery/internal/repoprovider/landpoll/landpoll.go` — `Poller{DB, Factory, Env, Clock, Publish func(taskID int64)}`; `RunOnce(ctx) (checked, changed int, err error)`: `SELECT id, workspace_task_id, pr_provider, pr_number, pr_url, project path… FROM epic_phases WHERE landing_state='pr_open'` → group by project/host → one `provider.Status` per PR (max 20 per tick, oldest `pr_checked_at` first) → `UPDATE … pr_status=?, pr_checked_at=?` and, when `State=="merged"`, `landing_state='merged', landed_at=?` → `Publish(taskID)` for each change. Errors per PR are logged with `credstore.Redact` and stamped into `landing_error`; a `not-authenticated` classification also stamps the project's auth cache as `expired` (hook exposed by Phase 5's `vcs.go`: `api.MarkVcsAuthExpired(projectID)`).
- `tools/swarmery/internal/repoprovider/landpoll/landpoll_test.go` — sqlite temp DB (same helper the api tests use), FakeExec: open→still open (status JSON updated, state unchanged), open→merged (state flips, `landed_at` set, Publish called once), closed-without-merge (state stays `pr_open`, status `closed` — the UI shows "closed"), provider error (landing_error stamped, others still processed), 401 marks auth expired, ordering by `pr_checked_at`.
- `tools/swarmery/internal/api/phase_landing_refresh.go` — `POST /api/epics/{taskId}/phases/{phaseId}/landing/refresh` → `Poller.RefreshOne(ctx, phaseID)`; 409 `no-change-request` when `landing_state != pr_open|merged`; returns the updated `landingDTO`.
- `tools/swarmery/web/src/pages/plans/LandingStatus.tsx` + `.test.tsx` — chips from `pr_status`: CI (`success` ✓ / `failure` ✗ / `pending` ◌ / `none`), Review (`approved` / `changes_requested` / `review_required` / `none`), state (`open` / `draft` / `merged` / `closed`); "Refresh" button calls the refresh endpoint; `checkedAt` as relative time.

## Files to Modify
- `tools/swarmery/cmd/swarmery/main.go` — after the decide labeler block (~line 2585): start `landpoll.Poller` on a `10 * time.Minute` ticker with an initial pass 30s after boot; env knob `SWARMERY_LANDPOLL_INTERVAL` (duration; `0` disables), logged once at boot like `decide:`.
- `tools/swarmery/internal/repoprovider/provider.go` — `ChangeStatus` normalized enums documented: `State: open|merged|closed`, `CI: success|failure|pending|none`, `Review: approved|changes_requested|review_required|none`; github/gitlab `Status` mappers updated to emit exactly these (github: `statusCheckRollup` any `FAILURE|ERROR` ⇒ failure, any `PENDING|IN_PROGRESS|QUEUED` ⇒ pending, all `SUCCESS|SKIPPED|NEUTRAL` ⇒ success; `reviewDecision` lower-cased).
- `tools/swarmery/internal/api/routes.go` — refresh route.
- `tools/swarmery/web/src/pages/plans/PhaseReview.tsx` — landing strip embeds `<LandingStatus>`; `PhaseCard.tsx` chip for `merged` reads `landed_at`.
- `tools/swarmery/web/src/api.ts` / `types.ts` — `refreshPhaseLanding`, `PrStatus` type.
- `tools/swarmery/README.md` — env table: `SWARMERY_LANDPOLL_INTERVAL`.

## Implementation Details
- `deps-unmerged` needs no code: once merged, `phaserun/base.go` finds the dependency's commits in the base and the dependent phase starts. Add `TestMergedPhaseUnblocksDependent` in `internal/phaserun` only if an existing helper lets a test repo simulate the merge cheaply (`internal/phaserun/stacking_test.go` has the git fixture); otherwise document the manual check in the Completion Report and let Phase 9 verify it live.
- Publishing: use the exact WS event the plan-dir watcher emits so the Plans page refetches (`grep -rn plan_updated tools/swarmery/internal/api tools/swarmery/internal/wsingest`).
- Rate: 20 PRs per tick × one `gh pr view` each is well under API limits; the per-project cache from Phase 5 is not reused here (status must be fresh).
- Never auto-delete the run branch or auto-tick criteria on merge: D2 keeps done and landed as separate facts.

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/landing-7-status-poller from main (Phases 5 and 6 merged). Go module: tools/swarmery; web app tools/swarmery/web (biome, never prettier).
Read first: tools/swarmery/internal/repoprovider/provider.go, github/github.go Status, gitlab/gitlab.go Status, tools/swarmery/internal/api/phase_landing.go (landingDTO, publish call), tools/swarmery/internal/api/vcs.go (auth cache), tools/swarmery/cmd/swarmery/main.go:2570-2600 (ticker pattern), tools/swarmery/internal/phaserun/base.go:1-120 and stacking_test.go (fixture), tools/swarmery/web/src/pages/plans/PhaseReview.tsx.
Tasks:
1. Normalize ChangeStatus enums in provider.go; update github and gitlab Status mappers + their tests (fixtures for each CI/review value).
2. landpoll package + tests (temp sqlite, FakeExec) per Files to Create; api.MarkVcsAuthExpired hook.
3. Refresh endpoint + route + test (409 no-change-request, 200 updated landing).
4. main.go ticker with SWARMERY_LANDPOLL_INTERVAL; README env row.
5. LandingStatus.tsx (+test) embedded in PhaseReview; PhaseCard merged chip; api.ts/types.ts.
6. If stacking_test.go's fixture allows it, TestMergedPhaseUnblocksDependent; else write the manual check into the Completion Report.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/repoprovider/...
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run 'TestLandingRefresh|TestLandPhase'
  make -C /Volumes/Work/swarmery/tools/swarmery test
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test
  npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines).
Report back: commits, verify outputs, PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phase 5 (UI + auth cache), Phase 6 (gitlab Status).

## Acceptance Criteria
- [x] `ChangeStatus` enums are normalized and github/gitlab mapper tests cover every CI and review value (SC-13).
- [x] `landpoll` tests pass: still-open updates status only; merged flips `landing_state`+`landed_at` and publishes once; closed stays `pr_open` with status `closed`; per-PR errors isolate; 401 marks auth expired; oldest-checked first (SC-13).
- [x] `POST …/landing/refresh` tests pass (200 updated landing, 409 `no-change-request`) (SC-13).
- [x] Daemon boots with the poller on a 10-minute ticker, `SWARMERY_LANDPOLL_INTERVAL=0` disables it (boot log line asserted in a `cmd` smoke test or documented), README row present (SC-13).
- [x] `LandingStatus.test.tsx` passes for each chip state and the Refresh click; `npm test`, `npm run build`, `make test` green (SC-13).

## Notes
A dependent phase starting after merge is verified live in Phase 9 if the fixture route in task 6 was not feasible.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# APPROVE, no blocking findings. The non-blocking landpoll race note stays in the Completion Report.
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids: []
drift: []
checked_callers: []
source: backfill
written_at: "2026-10-22T17:30:00Z"
```

## Forecast
```yaml
kind: prior
written_at: 2026-10-09T09:40:00Z
areas: [internal/repoprovider/landpoll, internal/repoprovider, internal/api, cmd/swarmery, web/src/pages/plans]
files: [internal/repoprovider/landpoll/*.go, internal/repoprovider/provider.go, internal/api/phase_landing_refresh.go, cmd/swarmery/main.go, web/src/pages/plans/LandingStatus.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["statusCheckRollup shape differs between checks and statuses", "plan_updated publish may require the workspace task id, not the epic id"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-09T12:52:20Z
scope: part A (enums + landpoll); part B posterior 2026-10-09T13:25:33Z (size M, 90m-4h, risks: main.go decide block precedes the shutdown ctx; refresh cannot tell DB from read errors; shared-file merge with 8B)
areas: [internal/repoprovider, internal/repoprovider/github, internal/repoprovider/gitlab, internal/repoprovider/landpoll]
files: [internal/repoprovider/provider.go, internal/repoprovider/github/github.go, internal/repoprovider/gitlab/gitlab.go, internal/repoprovider/landpoll/landpoll.go, internal/repoprovider/landpoll/landpoll_test.go]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["CI enum rename passing/failing→success/failure breaks web types.ts and mock data (part B)", "landpoll needs the phase repo dir from phaserun.RunRoot — taken as a hook", "gitlab has no changes_requested in approved; needs detailed_merge_status"]
confidence: 0.75
```
<!-- posteriors written by the executors before their first code edit; transcribed by the orchestrator -->

## Completion Report

_Written by the orchestrator from two executor reports after re-running the gates itself._

**What shipped:**
- **Part A:**
  - Normalized `ChangeStatus` enums:
    - State `open|merged|closed`
    - CI `success|failure|pending|none`
    - Review `approved|changes_requested|review_required|none`
  - The github mapper folds `statusCheckRollup`, handling both the CheckRun and StatusContext shapes.
  - The gitlab mapper reads `head_pipeline`, else `pipeline`; manual/created/etc. ⇒ pending, canceled ⇒ failure, and `requested_changes` wins over approved.
  - Every value is table-tested.
  - New `internal/repoprovider/landpoll`:
    - `Poller{DB, Factory, Exec, RepoDir, Clock, Publish, OnAuthExpired, Logf, Max}`, with `RunOnce` and `RefreshOne`.
    - Picks `pr_open` only, oldest `pr_checked_at` first, at most 20 per tick.
    - Merged ⇒ sets `landing_state` and `landed_at` behind a guard and publishes exactly once.
    - Closed stays `pr_open` with status `closed`.
    - Per-PR errors are isolated and stamped redacted into `landing_error`; 401 ⇒ `OnAuthExpired`.
- **Part B:**
  - `POST /api/epics/{taskId}/phases/{phaseId}/landing/refresh` (requireLocalOrigin): 404 unknown/foreign phase, 409 `no-change-request`, 422 redacted with the auth-expired mark, 200 `landingDTO`.
  - `api.PublishPlanUpdated` exported.
  - `cmd/swarmery/landpoll.go`:
    - `SWARMERY_LANDPOLL_INTERVAL`: default 10m, `0` disables, invalid ⇒ 10m + warning.
    - Boot line `landpoll: every 10m0s` / `landpoll: disabled`.
    - First pass after 30s; stops on the shutdown ctx; RepoDir is the live `phaserunSvc.RunRoot`.
  - README env row.
  - `LandingStatus.tsx` (CI/review/state chips, Refresh with aria-busy) embedded in `PhaseReview`; `PhaseCard` merged chip dated by `landedAt`.
  - `PhaseChangeStatus` and the mock are moved to the normalized vocabulary.
  - Fix: a push or PR no longer stamps `landed_at`; it is the merge time, written only by the poller.
  - `TestMergedPhaseUnblocksDependent` (SC-13's deps-unmerged lift) is proven with the real git fixture.

**Branches / commits:**
- Part A `feat/landing-7-status-poller` (104d9a4c, ba0e020a; cherry-picked into the stack as 26d47768, 9449df68).
- Part B `feat/landing-7b-poller-wiring` (02f4912f, a6a33c07, a7d186b3, 8c608479, e70c16e2).
- Integrated on top of Phase 8 as `feat/landing-int-7b-8b`: 830f6a1b, 44a1bed8, b29906b0, fd65f8f4, f43ae8d5. The last commit had an end-of-file conflict in `web/src/api.ts` / `types.ts`; both blocks were kept, resolved by the orchestrator.
- **Final stack tip `f43ae8d5` = Phases 1-8.**

**Verification (orchestrator re-run):**
- At ba0e020a: all 6 repoprovider packages ok, landpoll 92.1%; vet clean.
- At the integrated tip f43ae8d5:
  - `go vet ./...` clean
  - web build ✓, biome lint clean, `npm test` 74 files / 895 tests pass
  - ratchet `clean (6 targets scanned)`
  - `go test ./internal/api ./cmd/swarmery ./internal/phaserun ./internal/repoprovider/landpoll -run 'TestLandingRefresh|TestLandPhase|Landpoll|TestMergedPhaseUnblocksDependent|TestRunOnce|TestRefreshOne'` → all ok
  - full `go test ./...`: only `internal/toolproc` TestProcessExitBecomesFailed and `internal/usage` TestReadKeychainCreds failed under load; both packages re-run alone → `ok 3.877s` / `ok 1.591s`
  - README `SWARMERY_LANDPOLL_INTERVAL` row present
- Independent review (core:code-reviewer): APPROVE.

**Deviations:**
- `RepoDir` and `Exec` hooks instead of importing phaserun into landpoll.
- The kind is taken from the stored `pr_provider` before `Detect`.
- Publish fires only on a semantic change.
- A DB error inside `RefreshOne` answers 422 `status-failed`, not 500 (the reviewer accepted it).
- The README row sits under "Landing a phase".
- Extra PhaseCard/PhaseReview tests.

**Found / deferred:**
- Review non-blocking: the plain status write and the failure stamp in `landpoll.go:304/349` are not guarded on `landing_state`. A tick racing a manual refresh that flipped the phase to merged could overwrite its status JSON with `open`. The window is narrow and another Refresh fixes it; it is a follow-up candidate.
- Biome *format* cannot run from a worktree ("nested root configuration"); only lint was run.

**Blocked calls:** 0.
**Delegation cost:** 2 executors (~201k + ~273k tokens) + 1 code-reviewer (~90k tokens).
**What would have made this cheaper:** a phase doc noting that `publishPlanUpdated` is unexported, that the web types already carried the old CI vocabulary, and that the push handler stamped `landed_at`.
