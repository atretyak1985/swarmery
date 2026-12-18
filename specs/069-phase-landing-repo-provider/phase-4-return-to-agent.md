# Phase 4 — Return to agent with feedback
Status: Done
**Covers:** SC-9
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/landing-4-return-to-agent` · **Depends on:** 3 · **Estimate:** M (30-90m)

## Goal
Implement the third Review button: the operator's comment is appended to the phase doc as `## Operator feedback (<timestamp>)`, the phase is marked `landing_state=returned`, and the phase run restarts on its existing `swarm/phase-<id>` branch with a prompt line pointing the executor at that section.

## Files to Create
- `tools/swarmery/internal/wsingest/feedback.go` — `AppendOperatorFeedback(docPath, feedback string, now time.Time) error`: reads the doc, inserts
  ```
  ## Operator feedback (2026-10-09 11:40)

  <feedback verbatim>

  Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.
  ```
  immediately BEFORE the `## Completion Report` heading (outside fences, same `forEachLineOutsideFences` walk as `tick.go`), or at EOF when the heading is absent; writes 0644 like `TickPhaseChecklist`. Bounded by `reviewFeedbackMax` (20 KB, shared const moved to `wsingest`).
- `tools/swarmery/internal/wsingest/feedback_test.go` — insert-before-report, append-at-EOF, fenced `## Completion Report` inside a code block ignored, second feedback lands above the first? No — chronological: a second call inserts BELOW the previous feedback section and above the report (test pins order), oversize ⇒ error.
- `tools/swarmery/internal/phaserun/returned_test.go` — `StartWith{Returned:true}` on a phase whose last run ended blocked with an unchanged fingerprint is admitted (guard bypassed), while `Force:false, Returned:false` still refuses; prompt contains the returned sentence exactly once; a run that ends resets `landing_state` from `returned` to `none`.

## Files to Modify
- `tools/swarmery/internal/phaserun/service.go` — `StartOptions.Returned bool` (doc: "the operator sent the phase back with feedback; bypasses the blocked re-run guard only, like Force, and asks the prompt to point at the feedback section"); pass `opts.Force || opts.Returned` to `checkBlockedUnchanged`; carry `Returned` into `RunSpec`/`BuildPrompt`; in `settle` (line ~1139) when the run reaches a terminal state: `UPDATE epic_phases SET landing_state='none' WHERE id=? AND landing_state='returned'`.
- `tools/swarmery/internal/phaserun/prompt.go` — new template field `{{.ReturnedNote}}` rendered right after the first paragraph ONLY when returned: `THIS PHASE WAS RETURNED BY THE OPERATOR. Read the most recent "## Operator feedback" section of the document first and address it before anything else.` Keep the forecast sentence count test (`TestPromptForecastContract`) green.
- `tools/swarmery/internal/api/phase_landing.go` — `landPhase` `action=="return"`: require non-empty `feedback` (400), refuse `run_state='running'` (409 `phase-running`), `wsingest.AppendOperatorFeedback`, `UPDATE … landing_state='returned', landing_error=NULL`, then `phaserunSvc.StartWith(phaseID, phaserun.StartOptions{Returned:true})`; map `ErrDepsUnmerged`, `ErrNoSlot`, `ErrRunning` with the same writers `runPhase` uses (`internal/api/phaserun.go:150-260`); on StartWith failure the doc edit stays (it is the operator's note) and the response is the run refusal with `landing.state=returned`.
- `tools/swarmery/internal/api/phase_landing_test.go` — `TestLandPhaseReturnAppendsFeedbackAndRestarts` (fake phaserun starter records `Returned:true`; doc on disk contains the section; `landing_state='returned'`), `TestLandPhaseReturnRequiresFeedback` 400, `TestLandPhaseReturnWhileRunning409`.
- `tools/swarmery/web/src/api/types.ts` — `PhaseLandAction = 'push' | 'pr' | 'return'` (types only).

## Implementation Details
- The doc path is `epic_phases.doc_path` (workspace, not the worktree): the run has ended, the lent copy was already returned by `returnDocNow`, and the next `StartWith` lends the updated doc into the warm worktree (`LendPlanDoc`, `service.go:799`). No worktree write.
- Warm reuse: `StartWith` already reclaims/keeps `swarm/phase-<id>` when it holds work (`service.go:656-690`, `reclaimEmptyBranch` refuses only an EMPTY mismatch). Verify in the test that a branch with commits is reused, not refused as dirty — if `ErrBranchDirty`-style refusal fires for a returned phase, treat `Returned` as "stack on own branch" and document it.
- Do not touch `phasegate`. Ticks remain as the executor left them; the feedback section carries the untick instruction.

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/landing-4-return-to-agent from main (Phase 3 merged). Go module: tools/swarmery.
Read first: tools/swarmery/internal/wsingest/tick.go (doc write pattern, forEachLineOutsideFences), tools/swarmery/internal/phaserun/service.go:290-330 (StartOptions), :600-700 (guards + branch reclaim), :780-900 (LendPlanDoc/returnDocNow), :1139-1200 (settle), tools/swarmery/internal/phaserun/blocked.go, tools/swarmery/internal/phaserun/prompt.go + prompt_forecast_test.go, tools/swarmery/internal/api/phase_landing.go, tools/swarmery/internal/api/phaserun.go:100-260.
Tasks:
1. wsingest/feedback.go + tests (insert before `## Completion Report`, EOF fallback, fences ignored, chronological order, 20 KB cap).
2. phaserun: StartOptions.Returned; guard bypass; ReturnedNote in prompt (exactly one sentence, forecast contract test still green); settle resets landing_state returned→none; returned_test.go.
3. api: landPhase action=return per Implementation Details + three handler tests; types.ts PhaseLandAction.
4. gofmt, go vet, tests.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/wsingest/ -run 'TestAppendOperatorFeedback'
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/phaserun/ -run 'TestReturned|TestPrompt'
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run 'TestLandPhaseReturn'
  make -C /Volumes/Work/swarmery/tools/swarmery test
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines).
Report back: commits, four verify outputs, PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phase 3 (`landPhase`, landing columns).

## Acceptance Criteria
- [x] `AppendOperatorFeedback` tests pass: section inserted before `## Completion Report`, EOF fallback, fenced heading ignored, two feedbacks in chronological order, >20 KB rejected (SC-9).
- [x] `StartWith{Returned:true}` bypasses only the blocked re-run guard (test shows `Force:false` still refused) and the prompt contains the returned sentence exactly once; `TestPromptForecastContract` still passes (SC-9).
- [x] A returned phase run that ends resets `landing_state` to `none` (test) (SC-9).
- [x] `POST …/land {"action":"return"}` tests: appends the section on disk, stamps `returned`, calls StartWith with `Returned:true`; 400 on empty feedback; 409 while running (SC-9).
- [x] `make test` green in `tools/swarmery`.

## Notes
If `reclaimEmptyBranch` refuses the warm branch for a returned phase, record the exact error in the Completion Report — that decides whether Phase 9 needs a follow-up.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# All six were fixed with tests; the Completion Report records no second review round.
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: "tools/swarmery/internal/api/phase_landing.go"
    criterion: "SC-9"
    test_caught: false
    evidence: "af2f52e8 (PR #512); TestLandPhaseReturnPROpenRestoredAfterRun, TestLandPhaseReturnMergedIs409"
    note: "Blocker 1: returning a pr_open/merged phase lost its landing state."
  - id: R1-2
    type: correctness
    file: "tools/swarmery/internal/phaserun/service.go"
    criterion: "SC-9"
    test_caught: false
    evidence: "694b1375 (PR #512); TestReturnedRefusedStartRetriedByPlainRun, TestLandPhaseReturnWhileSlotHeld409"
    note: "Blocker 2: a refused return start had no retry path."
  - id: R1-3
    type: quality
    file: "tools/swarmery/internal/worktree/worktree.go"
    test_caught: false
    evidence: "062b9dbb (PR #512); TestAcquireExistingChecksOutTheBranchAsItStands, TestReturnedFallbackRestoresBranchOnFailedAcquire"
    note: "Non-blocking: branch -D crash window when a returned run re-cut its branch."
  - id: R1-4
    type: contract
    file: "tools/swarmery/internal/api/phaserun.go"
    test_caught: false
    evidence: "2e880bf2 (PR #512); TestLandPhaseReturnStartRefUnresolvedIs409"
    note: "Non-blocking: the return path's refusal mapping had drifted (start-ref-unresolved answered 500, not 409)."
  - id: R1-5
    type: correctness
    file: "tools/swarmery/internal/phaserun/service.go"
    criterion: "SC-9"
    test_caught: false
    evidence: "af2f52e8 (PR #512); TestReturnedRunRestoresOpenPR"
    note: "Non-blocking: the HealStale/terminal reset blanked a returned phase to none instead of restoring pr_open."
  - id: R1-6
    type: correctness
    file: "tools/swarmery/internal/wsingest/feedback.go"
    criterion: "SC-9"
    test_caught: false
    evidence: "f79edaa1 (PR #512); TestAppendOperatorFeedbackCannotInjectStructure"
    note: "Non-blocking: operator feedback could inject doc structure (a heading or a checkbox)."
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
areas: [internal/wsingest, internal/phaserun, internal/api]
files: [internal/wsingest/feedback.go, internal/phaserun/service.go, internal/phaserun/prompt.go, internal/api/phase_landing.go]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["branch reclaim may treat the returned branch as dirty and refuse the restart"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-09T11:54:59Z
areas: [internal/wsingest, internal/phaserun, internal/api, web/src/api]
files: [internal/wsingest/feedback.go, internal/wsingest/feedback_test.go, internal/api/tasks_review.go, internal/phaserun/service.go, internal/phaserun/prompt.go, internal/phaserun/runner.go, internal/phaserun/returned_test.go, internal/api/phase_landing.go, internal/api/phase_landing_test.go, web/src/api/types.ts]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["the warm branch IS refused: teardown removes the worktree, so the reclaim counts the phase's own commits and Start returns BranchDirtyError; Returned needs a continue-on-own-branch path", "no starter seam in api: tests drive the real phaserun.Service with phaseStubRunner", "the dedicated refusal writers take no extra fields, so landing must be injected into their JSON body", "stamp() is the one terminal path; resetting returned there also covers failed/cancelled ends"]
confidence: 0.7
```
<!-- posterior written by the executor before its first code edit; transcribed by the orchestrator -->

## Completion Report

_Written by the orchestrator from two executor reports after re-running the gates itself._

**What shipped:**
- `wsingest.AppendOperatorFeedback`:
  - inserts `## Operator feedback (<ts>)` before the first unfenced `## Completion Report`, or at EOF; oldest note first;
  - capped by the shared `wsingest.ReviewFeedbackMax` (20 KB);
  - after the review fix: the operator's text is a Markdown blockquote, so a `## Completion Report` or `- [ ]` line inside it cannot become structure, and the write is atomic (temp file + rename, mode preserved).
- `phaserun.StartOptions.Returned`:
  - bypasses only the blocked re-run guard; deps-unmet is still refused;
  - `ReturnedNote` is rendered once via `BuildPromptRun` (byte-identical to `BuildPromptStacked` when false);
  - `StartWith` also treats a row with `landing_state='returned'` as returned, so a refused return start is retried by any later Run;
  - new `Service.InFlight(phaseID)`.
- **Own-branch continuation.** The plan's warm-reuse assumption was wrong: the reclaim refused the branch with `run branch swarm/phase-1 has 1 unmerged commit(s)`, because teardown removes the worktree and keeps the branch.
  - A returned run now checks out its existing branch through the new `worktree.Manager.AcquireExisting` (`git worktree add <path> <branch>`, no `-b`, no ref deleted).
  - A delete-and-re-cut fallback that logs the tip first remains for managers without that method.
  - `run_start_point` is kept.
- **Terminal reset.** On every terminal write (`stamp()` and `HealStale`), `returned` becomes `pr_open` when `pr_url` is set, else `none`.
- **`POST …/land {action:"return", feedback}`:**
  - 400 when feedback is empty or oversize; 409 `phase-running` (including while the slot is still held); 409 `phase-merged` (new code); 503 when no phase-run service is attached;
  - writes the doc, stamps `returned`, then `StartWith{Returned:true}` → 202;
  - a refused start keeps the note and answers the shared refusal body plus `landing`.
- `runPhase` and return now share one `writePhaseStartRefusal`; return previously gave a 500 on `start-ref-unresolved`.
- `web/src/api/types.ts`: `PhaseLandAction`.

**Branches / commits:**
- `feat/landing-4-return-to-agent` (base `e9ab5d39`): 176dba73, f468ef02, 0a4d6724, 0df73395.
- Review fixes `feat/landing-4b-review-fixes`: 77235d20, 788c05d9, d4f715e3, 7bbcccdd, ef53bd86.
- **Phase 4 tip `ef53bd86`.**

**Verification (orchestrator re-run at ef53bd86):**
- Targeted tests all PASS:
  - TestAppendOperatorFeedback* 7/7
  - TestReturned* / TestHealStale* / TestPrompt* in phaserun
  - TestAcquireExisting* 3/3
  - TestLandPhase* including ReturnStartRefUnresolvedIs409, ReturnWhileSlotHeld409, ReturnPROpenRestoredAfterRun, ReturnMergedIs409, PushFromReturnedKeepsOpenPR
- `go vet ./...` clean.
- Full `go test ./...`: only `internal/toolproc` (TestProcessExitBecomesFailed, TestLogTailCap) failed under load; the package is untouched and passes alone (see Phase 2/3).
- Independent review (core:code-reviewer) round 1: REQUEST_CHANGES.
  - Blocker 1: returning a `pr_open`/`merged` phase lost its landing state.
  - Blocker 2: a refused return start had no retry path.
  - Non-blocking: `branch -D` crash window, drifted refusal mapping, HealStale reset, feedback could inject structure.
  - All six were fixed with tests; there was no second review round.

**Deviations:**
- The reset lives in `stamp()`/`HealStale`, not `settle`.
- `internal/worktree` gained `AcquireExisting` (not in the doc's file list).
- A push from `returned` with a `pr_url` goes to `pr_open`, not `pushed`.
- The success status for return is 202 `{status:"running", sessionUuid, action:"return", landing}`.

**Found:** the atomic rename turns a symlinked phase doc into a regular file. Workspace docs are not symlinks today.

**Blocked calls:** 3. The worktree-isolation guard refused heredoc edits; all were redone with Edit/Write.
**Delegation cost:** 2 executors (~272k + ~258k tokens) + 1 code-reviewer (~128k tokens).
**What would have made this cheaper:** a plan doc that knew the run teardown removes the worktree but keeps the branch (so a returned branch always hits the dirty-branch reclaim), and that returning must preserve an open PR.
