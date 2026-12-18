# Phase 3 — Landing schema, vcs config, phase review + land API
Status: Done
**Covers:** SC-5, SC-6, SC-7, SC-8, SC-10, SC-15
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/landing-3-phase-landing-api` · **Depends on:** 1 · **Estimate:** L (90m-4h)

## Goal
Give a plan phase a persisted landing lifecycle and the two backend endpoints the Review screen needs: `GET …/review` (commits, diff, verdict, landing, terms) and `POST …/land` (push / push+PR with Draft). Base-branch protection and the fork-workflow refusal live here. `phasegate` is untouched.

## Files to Create
- `tools/swarmery/internal/store/migrations/0103_phase_landing.sql` — `ALTER TABLE epic_phases ADD COLUMN landing_state TEXT NOT NULL DEFAULT 'none'; … pr_url TEXT; pr_provider TEXT; pr_number INTEGER; pr_status TEXT; pr_checked_at TEXT; landed_at TEXT; landing_error TEXT;` header comment: "Daemon-owned, like run_branch (0043): the doc authors nothing here; wsingest's upsert must never list these columns."
- `tools/swarmery/internal/store/migrate_0103_test.go` — applies migrations, inserts a phase, sets `landing_state='pr_open', pr_url='…'`, re-runs the exact upsert statement from `wsingest/epics.go` (import the SQL via the existing scan helper or copy the statement into a shared const `wsingest.PhaseUpsertSQL`) and asserts both values survive (SC-8).
- `tools/swarmery/internal/api/phase_landing.go` — `phaseReviewDTO{Base, Branch, Commits, Files, Patch, PatchTruncated, VerifyVerdict, VerifyDetail, Landing landingDTO, Terms repoprovider.Terms}`; `landingDTO{State, PrURL, PrNumber, PrProvider, PrStatus json.RawMessage, LandedAt, Error}`; handlers `getPhaseReview`, `landPhase`; helper `loadLandingTarget(w, taskId, phaseId) (landingTarget, bool)` reading `epic_phases` + `workspace_tasks` (plan title, project path via the same join `runPhase` uses) + `RunRoot` (`phaserun.Service.RunRoot`) so multi-repo plans push in the right repo.
- `tools/swarmery/internal/api/phase_landing_body.go` — `phasePRTitle(planTitle string, seq int, name string) string` = `"<plan title>: Phase <seq> — <name>"`; `phasePRBody(doc string, taskID, phaseID int64, planRel string) string` pure: `## Goal` section verbatim, `## Completion Report` section or `_Completion report not written yet._`, `### How to verify` = every `- [x]` acceptance line, trailer `Swarm-Phase: <taskID>/<phaseID>` + `Plan: <planRel>`; reuse `wsingest.parseCompletionReport` (export as `ParseCompletionReport`) and add `wsingest.Section(doc, heading string) string`.
- `tools/swarmery/internal/api/phase_landing_test.go` — golden test for title/body from `testdata/phase-landing/phase-doc.md` → `phase-doc.pr.md`; handler tests with `repoprovider.FakeExec` for: review 200, review 404, review 409 `no-run-branch`, land push 200 (`landing_state=pushed`), land pr 200 + draft flag (`pr_open`, `pr_url`, `pr_number`), land while `run_state='running'` 409 `phase-running`, no remote 422, not authenticated 422 `code:"not-authenticated"`, no push access 422, diverged 422 `code:"remote-diverged"` with `git fetch origin && git rebase origin/swarm/phase-<id>` in `hint` and no second push attempt, base branch 409 `push-to-base-refused`, `allowPushToBase` local override ⇒ 200, `forkRemote` set ⇒ 409 `fork-workflow-unsupported`.
- `tools/swarmery/internal/phasegate/pin_test.go` — compile-time pin: `var _ = phasegate.Input{CriteriaDone: 0, CriteriaTotal: 0, VerifyMode: "", Verdict: "", CompletionReport: "", …}` listing the CURRENT fields positionally via a struct literal with all keys, so an added field fails the build in review (SC-8).

## Files to Modify
- `overlays/_schema/project.schema.json` + `overlays/example/project.json` — `vcs` block (`provider` enum `auto|github|gitlab`, `baseBranch`, `forkRemote`, `allowPushToBase` boolean, `additionalProperties:false`, description that `allowPushToBase` is normally set in `.claude/settings.local.json` → `swarmery.vcs`).
- `tools/swarmery/internal/api/routes.go` — after line 413: `GET /api/epics/{taskId}/phases/{phaseId}/review`, `POST …/land` (requireLocalOrigin).
- `tools/swarmery/internal/api/runconflict.go` — `codePushToBaseRefused = "push-to-base-refused"`, `codeForkUnsupported = "fork-workflow-unsupported"`, `codeNotAuthenticated = "not-authenticated"`, `codeRemoteDiverged = "remote-diverged"`, `codeNoPushAccess = "no-push-access"`.
- `tools/swarmery/internal/api/epics.go` — `epicPhaseDTO` gains `Landing landingDTO \`json:"landing"\``; the phase query selects the new columns.
- `tools/swarmery/internal/wsingest/epics.go` — extract the upsert SQL into exported const `PhaseUpsertSQL` (no behavioural change) so the store test can reuse it.
- `tools/swarmery/web/src/api/types.ts` — `EpicPhase.landing: PhaseLanding` mirror (types only; UI is Phase 5).

## Implementation Details
- `getPhaseReview` reuses the diff logic of `GET /api/board/tasks/{id}/diff` (`tasks_diff.go`): factor `collectBranchDiff(repoDir, base, branch) (taskDiffDTO, error)` out of the board handler and call it from both. Base = `run_start_point` when set, else the repo's checked-out branch (`gitstat`).
- `landPhase` order: parse body → `loadLandingTarget` → refuse `run_state='running'` (409 `phase-running`) → refuse no `run_branch` (409 `no-run-branch`) → `LoadConfig` → fork refusal → `Detect` → base-branch refusal (`branch == cfg.BaseBranch || branch == originHead`) → `Push` → on `action=="pr"` `OpenChangeRequest{Head: branch, Base: baseBranch, Title, Body, Draft}` → persist → `publishPlanUpdated(taskId)` (use the same publish the plan-dir watcher triggers; grep `plan_updated` in `internal/api`).
- `landing_state` transitions here: `none|ready|returned → pushed` after push; `pushed → pr_open` after PR. `ready` is derived at read time (`landing_state='none' AND run_state='done'`) — do NOT write it; the DTO exposes `state:"ready"` in that case.
- Every `detail` passes `credstore.Redact`. On `ErrNotAuthenticated` also stamp `landing_error` so the project banner (Phase 5) can show `auth.status=expired`.
- GitLab detections answer 422 `gitlab not supported yet` (pinned test) until Phase 6.

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/landing-3-phase-landing-api from main (Phase 1 merged). Go module: tools/swarmery.
Read first: tools/swarmery/internal/repoprovider/*.go and credstore/, tools/swarmery/internal/api/tasks_diff.go (diff collection), tools/swarmery/internal/api/tasks_review.go (422 shape, writeUnprocessable), tools/swarmery/internal/api/phaserun.go:100-260 (runPhase lookups, 409 writers), tools/swarmery/internal/api/epics.go:50-140 (epicPhaseDTO + query), tools/swarmery/internal/wsingest/epics.go:1040-1110 (upsert) and :100-130 (parseCompletionReport), tools/swarmery/internal/store/migrations/0043_phase_run_branch.sql, tools/swarmery/internal/store/migrate_0043_test.go or nearest migrate_00NN_test.go, tools/swarmery/internal/phasegate/phasegate.go, overlays/_schema/project.schema.json (jira block as the pattern).
Tasks:
1. Migration 0103 + migrate_0103_test.go proving landing columns survive the wsingest upsert (export PhaseUpsertSQL from wsingest).
2. vcs block in project.schema.json + overlays/example/project.json; `node -e` is NOT allowed in Verify — validate with the repo's JSON check: `python3 -m json.tool` on both files.
3. phase_landing_body.go (title + body, pure) with golden testdata; export wsingest.ParseCompletionReport and add wsingest.Section.
4. phase_landing.go handlers getPhaseReview / landPhase per Implementation Details, factoring collectBranchDiff out of tasks_diff.go; new codes in runconflict.go; routes; epicPhaseDTO.landing; types.ts mirror.
5. phasegate/pin_test.go compile-time pin.
6. Handler tests with repoprovider.FakeExec covering every case listed in Files to Create.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/store/ -run 'Test.*0103'
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run 'TestPhaseReview|TestLandPhase|TestPhasePR'
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/phasegate/ ./internal/wsingest/
  python3 -m json.tool /Volumes/Work/swarmery/overlays/_schema/project.schema.json
  python3 -m json.tool /Volumes/Work/swarmery/overlays/example/project.json
  make -C /Volumes/Work/swarmery/tools/swarmery test
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines).
Report back: commits, the six verify outputs, PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phase 1.

## Acceptance Criteria
- [x] Migration 0103 applies on a fresh and an existing DB and `Test…0103` proves `landing_state`/`pr_url` survive `PhaseUpsertSQL` (SC-8).
- [x] `project.schema.json` and `overlays/example/project.json` carry the `vcs` block and pass `python3 -m json.tool` (SC-10).
- [x] Golden test passes for `phasePRTitle`/`phasePRBody` (Goal, Completion Report or placeholder, ticked criteria as "How to verify", `Swarm-Phase:` trailer) (SC-7).
- [x] `GET …/review` tests: 200 with commits/files/patch/verdict/landing/terms, 404 unknown phase, 409 `no-run-branch` (SC-5).
- [x] `POST …/land` tests: push ⇒ `pushed`; pr(+draft) ⇒ `pr_open` with `pr_url`/`pr_number`; 409 `phase-running`; 422 for no remote, `not-authenticated`, `no-push-access`, binary missing — each with a manual-command `hint` and redacted `detail` (SC-6).
- [x] 422 `remote-diverged` carries the fetch+rebase hint and the fake records exactly one push attempt and no `--force` (SC-15).
- [x] 409 `push-to-base-refused` when branch equals base; `swarmery.vcs.allowPushToBase=true` in settings.local.json lifts it; `forkRemote` set ⇒ 409 `fork-workflow-unsupported` (SC-10).
- [x] `phasegate/pin_test.go` compiles against the unchanged `Input`/`Result`, and `make test` is green (SC-8).

## Notes
`ready` is derived, never stored — a re-scan that flips `run_state` must not need a landing write.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# The Completion Report records no second review round.
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: "tools/swarmery/internal/wsingest/epics.go"
    criterion: "SC-8"
    test_caught: false
    evidence: "330791c4 (PR #512); TestApplyEpicsCarriesLandingAcrossRename"
    note: "D2: carryAcrossRenames dropped the eight 0103 landing columns, so a renamed pr_open phase read as ready again."
  - id: R1-2
    type: correctness
    file: "tools/swarmery/internal/api/phase_landing.go"
    criterion: "SC-2"
    test_caught: false
    evidence: "35142284 (PR #512); TestLandPhaseMultiRepoUsesProjectVcsConfig"
    note: "D5: a multi-repo plan phase read repoprovider.Config from the sub-repo's .claude/, ignoring the project's vcs.provider."
  - id: R1-3
    type: correctness
    file: "tools/swarmery/internal/api/phase_landing.go"
    criterion: "SC-10"
    test_caught: false
    evidence: "c4d0a608 (PR #512); TestLandPhasePushToCheckedOutBranchRefusedOnStartPointFallback"
    note: "Listed among the review fixes: on the start-point base fallback the push-to-base refusal could never fire."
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
areas: [internal/api, internal/store, internal/wsingest, internal/phasegate, overlays]
files: [internal/api/phase_landing*.go, internal/api/epics.go, internal/api/routes.go, internal/api/runconflict.go, internal/store/migrations/0103_phase_landing.sql, internal/wsingest/epics.go, overlays/_schema/project.schema.json, web/src/api/types.ts]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["collectBranchDiff extraction touches the board diff endpoint — run its tests too", "origin/HEAD may be unset in test repos; base falls back to checked-out branch"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-09T13:15:00Z
scope: part A (tasks 1, 2, 3, 5)
areas: [internal/store, internal/wsingest, internal/api, internal/phasegate, overlays]
files: [internal/store/migrations/0103_phase_landing.sql, internal/store/migrate_0103_test.go, internal/wsingest/epics.go, internal/wsingest/section.go, internal/api/phase_landing_body.go, internal/api/testdata/phase-landing/*, internal/phasegate/pin_test.go, overlays/_schema/project.schema.json, overlays/example/project.json]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["store test cannot import wsingest in-package (import cycle): needs package store_test", "doc's phasegate field names are a guess (Verdict vs VerifyVerdict)", "keyed literal alone does not catch an ADDED field", "make test load-flaky timing tests"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-09T11:17:21Z
scope: part B (tasks 4, 6)
areas: [internal/api, web/src/api]
files: [internal/api/phase_landing.go, internal/api/phase_landing_test.go, internal/api/tasks_diff.go, internal/api/epics.go, internal/api/routes.go, internal/api/runconflict.go, web/src/api/types.ts, web/src/mock/data.ts]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["base-branch git reads need a seam the board's landProvider factory does not expose — a second exec var", "RunRoot needs phaserunSvc, which tests leave nil — fall back to a DB-only Service", "epic_phases.name is the doc H1 so phasePRTitle duplicates 'Phase N —'", "run_start_point is a SHA and cannot be a PR --base", "make test load flakes (toolproc/usage)"]
confidence: 0.7
```
<!-- both posteriors were written by their executors before their first code edit; transcribed by the orchestrator -->

## Completion Report

_Written by the orchestrator from three executor reports after re-running the gates itself. The L phase was split into part A, part B and a review-fix round._

**What shipped:**
- **Part A:**
  - Migration `0103_phase_landing.sql`: 8 daemon-owned landing columns.
  - `wsingest.PhaseUpsertSQL` extracted with no behaviour change. `migrate_0103_test.go` (package `store_test`, to avoid an import cycle) proves `landing_state`/`pr_url` survive the upsert on fresh and existing DBs.
  - `vcs` block in `overlays/_schema/project.schema.json` and `overlays/example/project.json`.
  - Pure `phasePRTitle`/`phasePRBody` with a golden test.
  - `wsingest.Section`, `wsingest.TickedCheckboxes`, and the exported `ParseCompletionReport`.
  - `phasegate/pin_test.go`: keyed literals plus an identical-struct conversion. A mutation probe showed an added field fails to compile.
- **Part B:**
  - `internal/api/phase_landing.go`: `GET /api/epics/{taskId}/phases/{phaseId}/review` and `POST …/land` (`requireLocalOrigin`; actions push|pr).
  - `collectBranchDiff` factored out of the board diff handler.
  - `landingDTO` on `epicPhaseDTO`, with `ready` derived at read time.
  - 422 bodies are `{error, code, hint, detail}` with detail redacted.
  - New 409 codes `push-to-base-refused` and `fork-workflow-unsupported`; nine 422 codes in `runconflict.go`.
  - `publishPlanUpdated` fires after every write.
  - `web/src/api/types.ts` adds `PhaseLanding`, `PhaseReview`, `ProviderTerms` and `PhaseChangeStatus`; mock field added.
- **Review fixes:**
  - The landing columns are carried across phase-doc renames in `wsingest.carryAcrossRenames`; `carriesState` counts landing.
  - The provider factory takes the PROJECT's `repoprovider.Config` (multi-repo plans no longer read the run repo's `.claude/`).
  - Push onto the checked-out branch is refused on the start-point base fallback.

**Branches / commits:**
- Part A on `feat/landing-3-phase-landing-api` (c617d707, 96dc01c3, 0259f1a7, f214ff8f).
- Cherry-picked onto Phase 2's tip as `feat/landing-int-2-3a` (03b9d037, b3dbb9dc, 362d551e, 18f1950b).
- Part B `feat/landing-3b-phase-landing-api` (c9c30b1e, 765fade7, 4283a242).
- Fixes `feat/landing-3c-review-fixes` (330791c4, 35142284, c4d0a608).
- **Phase 3 tip = `c4d0a608`, which contains Phases 1+2+3.**

**Verification (orchestrator re-run):**
- At `f214ff8f`: `Test*0103` 2/2, `TestPhasePR*` 4/4 PASS; both overlay JSON files parse; `scan-flavor.sh` → `✓ clean`.
- At `4283a242`:
  - `npm ci` + `npm run build` → `✓ built`
  - `npm test` → `799 passed (799)`
  - `go vet ./...` clean
  - targeted api tests ok
  - executor reported api coverage 81.1%
- At `c4d0a608`:
  - `go test ./internal/wsingest ./internal/api -run '…' -v` → 2 carry tests, 21 TestLandPhase/PhaseReview tests and 16 board TestLand* tests all PASS
  - `go vet ./...` clean
  - full `go test ./...`: only `internal/toolproc` (TestProcessExitBecomesFailed, TestLogTailCap) failed; re-run alone → `ok 3.757s` (known load flake, untouched package)
- Independent review: round 1 REQUEST_CHANGES (D2 rename carry; D5 multi-repo config). Both fixed with tests; the D5 fix was mutation-checked by the executor.

**Deviations:**
- The real phasegate fields are `VerifyVerdict`, `LegacyDone`, `Ran`, `ClosureRequired` (the doc guessed `Verdict`).
- Extra export `wsingest.TickedCheckboxes`; golden flag `-update-phase-pr`.
- `phaseDisplayName` strips the doc H1's own "Phase N — " so titles don't double it.
- Second test seam `landExec` for local git reads.
- Review terms come from `Detect` with a nil prober (no network on GET).
- A SHA base omits `--base`.
- Extra 422 codes: `provider-unknown`, `gitlab-unsupported`, `push-failed`, `change-request-failed`.
- The provider factory signature is now `landProvider(ctx, repoDir, cfg)`.

**Found / deferred:**
- `ParseCompletionReport` is regex-based, not fence-aware (kept so the PR body agrees with the dashboard).
- A second `land action=pr` on a `pr_open` phase answers 422 `change-request-failed` ("already exists"); there is no idempotent short-circuit.
- D5 lets a committed `project.json` set `allowPushToBase`; SC-10's wording names only `settings.local.json`. Left per the locked D5 merge rule; flagged for the operator.

**Blocked calls:** 3. The worktree-isolation guard refused a heredoc/python edit containing "git" once in each dispatch; all were redone with Edit.
**Delegation cost:** 3 executors (~153k + ~264k + ~151k tokens) + 1 code-reviewer (~98k tokens).
**What would have made this cheaper:** a phase doc stating that `epic_phases.name` is the doc H1, that `run_start_point` is a SHA, that renames go through `carryAcrossRenames`, and the multi-repo config source. Each of these cost a discovery or a review round.
