# Phase 15 — Copy-back merges instead of overwriting edits made during the run
Status: Done
**Covers:** SC-15
**Repo:** `swarmery` · **Branch:** `feat/copyback-merge-guard` · **Depends on:** 3, 11 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** high

## In plain words

Виконавець працює з копією документа фази у своєму worktree, а наприкінці демон копіює її назад поверх документа у workspace. Якщо за цей час хтось змінив документ у workspace (оператор вручну, або сам демон: відповідь на рішення дописує рядок D-n, поки виконавець ще працює в продовженні), копіювання назад тихо затирає ці зміни. Це та сама проблема «переписаної історії»: рішення, прийняте під час прогону, зникає з документа. Ця фаза робить копіювання назад злиттям по секціях. Що змінив тільки виконавець, береться від виконавця. Що змінили тільки у workspace, лишається. Галочки критеріїв беруться від виконавця, формулювання від workspace. Якщо обидві сторони змінили одну секцію по-різному, демон нічого не пише і питає оператора.

## Goal

1. **Base tracking.** For each run the daemon keeps `base`: the exact bytes of the workspace doc as last lent or last written by the copy-back. Every successful copy-back advances `base` to what it wrote (continuations compare against the previous return, not the original lend).
2. **Three-way, section-level merge** at every copy-back, when `base` is known and the workspace doc ≠ `base`:
   - split the three texts (base, workspace, returned) into the header block (before the first `## `) and `## ` sections, keyed by heading;
   - a section changed on one side only ⇒ take that side; unchanged on both ⇒ keep; changed identically ⇒ keep;
   - `## Acceptance Criteria`: merge per criterion label — labels and order from the workspace, tick state from the returned copy for labels present on both; a criterion only in the workspace stays as written there; a criterion only in the returned copy is dropped and recorded (frozen criteria already forbid executor-added labels at ≥ standard);
   - header block: line-wise; the `Status:` line comes from the returned copy, every other header line from the side that changed it;
   - both sides changed the same non-criteria section differently ⇒ **conflict**.
3. **Conflict ⇒ no write + operator decision.** The workspace doc is left as is; the returned text is saved under `<db dir>/returns/phase-<id>-<run>.md`; a phase decision `doc-conflict` opens in Needs you naming the conflicting sections, with options `take-run` (write the returned text over the workspace), `keep-workspace` (discard the returned text; ticks from the returned copy are applied only where labels match), each recorded with who answered.
4. **No change when nothing moved.** When the workspace doc equals `base`, or `base` is unknown (adopt path, `adopt.go`), the copy-back is byte-for-byte today's (`ReturnPlanDocWith` unchanged path). The frozen-criteria `Transform` still runs first on the returned text.
5. Merge outcomes (`clean`, `merged`, `conflict`) are recorded on the run and logged with the section names.

## Out of scope

- No merge for planrun (`internal/planrun`) lent docs.
- No character-level merge inside a section; section granularity only.
- No change to revision apply (it already refuses a running phase) or to `RelendDocs`.
- No UI beyond the decision card, which renders options generically from the API.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/wsingest/docmerge.go` and `docmerge_test.go`: `MergeReturned(base, workspace, returned string) (out string, res MergeResult)` with `MergeResult{Outcome, Conflicts []string, Dropped []string}`.
- Modify `tools/swarmery/internal/worktree/plandoc.go`: `ReturnOpts.Base string` and `ReturnOpts.Merge func(base, workspace, returned string) (string, bool)`; when `Base != ""` and the workspace ≠ `Base`, call `Merge`; `false` ⇒ return `ErrDocConflict` without writing. Keep every existing rule (symlink, size cap, empty copy, untouched doc).
- Modify `tools/swarmery/internal/phaserun/service.go` `returnDocNow` (≈ line 1368, under `lockDoc`): pass `Base` from the run's tracked base (seeded from `info.LentDoc`), advance it after a write, on `ErrDocConflict` save the returned text and open the decision.
- Modify `tools/swarmery/internal/phaserun/decisions.go` (or a new `doc_conflict.go`): the `doc-conflict` decision and its two answers, both under `lockDoc`.
- Modify `tools/swarmery/internal/api` decision answer route (`grep -rn "phase_decision_answer" internal/api/routes.go`): accept the two answers.
- Modify `plugins/core/skills/workspace-plans/resources/plan-format.md`: one paragraph on what happens to workspace edits made during a run.

## Implementation Details

- `info.LentDoc` (set at `service.go` ≈ line 1272) is the initial base. Keep the advancing base on the run's in-memory state next to `docReturned`; it does not need to survive a restart (the adopt path has no base and keeps today's behaviour; say so in a comment).
- The merge runs AFTER the freeze `Transform` and BEFORE the equality check, so a frozen label restore and a workspace label revision meet in the criteria rule (workspace wins, which matches README "Frozen-criteria restore vs legitimate edits").
- Section split: a line matching `^## ` starts a section; `### ` and fenced blocks stay inside their section (do not split on a `## ` inside a ``` fence).
- Daemon writers (`rewriteDoc` in `handover.go`, `review_rounds.go`, `stopdecision.go`, `guard_decision.go`, `tdd_rounds.go`) need no change: they write the workspace doc, so the merge sees their lines as workspace-side edits and keeps them.
- **Extends:** worktree copy-back: one optional merge hook; wsingest: one merge function; phaserun: one decision kind.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery + plugins/core). Isolated worktree, run branch.
Read first: the plan README (AD-5, AD-15) and phases 3 and 11 Completion Reports;
tools/swarmery/internal/worktree/plandoc.go (ReturnPlanDocWith, ReturnOpts);
tools/swarmery/internal/phaserun/{service.go returnDocNow + LentDoc, criteria_freeze.go, doclock.go, decisions.go, handover.go,
executor_inflight_test.go, plandoc_return_order_test.go}.
Tasks:
1. TDD: first commit ONLY tests:
   - wsingest docmerge_test.go: workspace unchanged ⇒ returned verbatim; workspace added a D-n line in ## Decisions while the
     executor ticked criteria ⇒ both kept; operator reworded a criterion while the executor ticked it ⇒ workspace label, executor tick;
     operator added a criterion ⇒ kept unticked; both edited ## Goal differently ⇒ conflict naming "Goal"; a "## " inside a
     code fence does not split; Status line comes from returned.
   - worktree: ReturnOpts.Base set + workspace ≠ Base + Merge false ⇒ ErrDocConflict and the workspace file unchanged;
     Base empty ⇒ today's behaviour (existing tests stay green).
   - phaserun: a decision answer written via rewriteDoc during a continuation survives the next copy-back;
     a conflict opens a doc-conflict decision and writes nothing; take-run and keep-workspace answers do what Goal 3 says;
     the base advances after each copy-back (two continuations, no false conflict).
   Commit.
2. Implement in the order: docmerge.go, ReturnOpts hook, returnDocNow wiring, decision, API answers.
3. plan-format.md paragraph.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/wsingest/... ./internal/worktree/... ./internal/quality/... -count=1
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m
  (unset SWARMERY_ROUTE_PHASERUN SWARMERY_ROUTE_POLICY before internal/api tests)
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes;
[LAND] not yours; fill ## Completion Report incl. Decisions not in the doc, Blocked calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phases 3 and 11 (the freeze `Transform` in the copy-back, both Done). Do not run alongside phase 8 (edits `phaserun/service.go`) or phase 14 (edits the relaunch path under the same lock); rebase onto whichever lands first.

## Acceptance Criteria

- [x] `go test ./internal/wsingest/ -run TestMergeReturned -count=1` passes with the seven merge cases from the prompt
- [x] `go test ./internal/worktree/... -count=1` passes, including the `ErrDocConflict`-writes-nothing case and every pre-existing copy-back test unchanged
- [x] a phaserun test shows a decision answer's D-n line written during a continuation survives the next copy-back, and two continuations raise no conflict (`go test ./internal/phaserun/... -count=1 -timeout 30m`)
- [x] a phaserun test shows a same-section conflict opens a `doc-conflict` decision, leaves the workspace doc byte-identical, and both answers behave as in Goal 3
- [x] `go test ./internal/quality/... -count=1` passes: the phase 1 no-change goldens are unchanged
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: every phase run's copy-back (`returnDocNow`), so every phase's ticks and Completion Report; the decision answer route.
- A merge bug drops executor ticks and a done phase reads as `noop`. Mitigation: the no-change path is byte-identical when the workspace equals base; the merge tests include ticks on every case; the run records the merge outcome for diagnosis.
- Section-keyed merge misreads duplicate headings. Mitigation: key by heading text plus occurrence index.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-10T00:00:00Z
areas: [internal/wsingest, internal/worktree, internal/phaserun, internal/api, plugins/core]
files: [tools/swarmery/internal/wsingest/docmerge.go, tools/swarmery/internal/worktree/plandoc.go, tools/swarmery/internal/phaserun/service.go]
size_band: M
duration_band: 120-240m
outcome: done
risks: ["tick loss in merge", "continuation base tracking", "fenced ## lines"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-12-10T11:05:00Z
areas: [internal/wsingest, internal/worktree, internal/phaserun, internal/store, internal/api, plugins/core]
files: [tools/swarmery/internal/wsingest/docmerge.go, tools/swarmery/internal/worktree/plandoc.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/doc_conflict.go, tools/swarmery/internal/store/decisions.go, tools/swarmery/internal/api/phase_decision_answer.go, tools/swarmery/internal/api/needs_you_decisions.go, plugins/core/skills/workspace-plans/resources/plan-format.md]
size_band: M
duration_band: 120-240m
outcome: done
risks: ["doc-conflict row refreshed by UpsertStopDecision (needs its own marker half in store)", "continuation loop keeps resuming while the conflict hides the ticks", "tick loss in merge", "fenced ## lines"]
confidence: 0.6
```

## Decisions

- **D-13** (stop: protected-path) — The first-commit test tools/swarmery/internal/store/decisions_docconflict_test.go:50 assigns 3 return values to 2 variables, so the store test package does not compile at the tip, and the TDD contract forbids editing first-commit tests without a **TDD allow:** row. → allow-add-to-scope

## Completion Report

**Status:** implementation done and verified. One blocker: a compile error in one first-commit test file that the TDD contract does not let me fix (see "Blocked").

**What shipped (SC-15, Goals 1–5):**
- `wsingest.MergeReturned(base, workspace, returned) (string, MergeResult{Outcome, Conflicts, Dropped})` does the three-way merge by section. The header is merged line by line, with `Status:` taken from the returned copy when it changed. A `## ` section changed on one side takes that side. `## Acceptance Criteria` is merged per criterion: labels, order and prose come from the workspace. A tick comes from the returned copy when the run changed it, so an operator's tick the run never touched survives. A workspace rewording is matched by position. A criterion only the run added is dropped and recorded. A same-section clash is a conflict. Sections are keyed by heading text plus occurrence index, and a `## ` line inside a fence does not split. `ApplyReturnedTicks` serves keep-workspace.
- `worktree.ReturnOpts{Base, Merge}` and `ErrDocConflict`. Merge runs after `Transform` and before the untouched-doc check. With `Base == ""` or workspace == Base, the copy-back works exactly as before. `ReturnPlanDocLoggedWith` now returns `(bool, error)`.
- phaserun `doc_conflict.go`: `copyBack` (called by `returnDocNow` under `lockDoc`) seeds the base from `info.LentDoc`. It advances the base after each successful copy-back and records a `doc_merge` run event (merged or conflict) plus a log line naming the sections. On `ErrDocConflict` it saves the returned text to `<db dir>/returns/phase-<id>-<uuid>.md` and opens a `doc-conflict` decision with `take-run` and `keep-workspace`. `AnswerDocConflictDecision` (under `answerMu` + `lockDoc`) does what Goal 3 says. It appends a `(stop: doc-conflict)` D-n line, and the stored answer says `answered by the operator`.
- On a conflict, settle stops the run as `partial`: no continuation and no auto-[LAND] pass. The workspace doc does not show the run's ticks, so a continuation would only redo finished work.
- store: `DecisionDocConflictMarker`, `IsDocConflictDecision`, `UpsertDocConflictDecision`. The guard/stop upsert now leaves doc-conflict rows alone, and the reverse holds too. `stopAnsweredSinceBlock` ignores a doc-conflict answer.
- api: the decision answer route sends doc-conflict decisions to `AnswerDocConflictDecision`. The card shows labelled options and no allow-paths.
- `plan-format.md`: added a paragraph on what happens to workspace edits made during a run. core bumped to 3.42.2 (plugin.json + marketplace.json).

**Commits:** `55202099` test (red, tests only) · `bffe3dee` docmerge · `40d06d47` ReturnOpts hook · `e76839c7` phaserun wiring + store + decision · `560a5ef6` api answers · `382662ed` plan-format + core 3.42.2.

**Verification:**
- Red commit: all four new test files failed to compile at `55202099` (undefined `MergeReturned`, `ReturnOpts.Base`, `UpsertDocConflictDecision`, `AnswerDocConflictDecision`).
- `go test ./internal/wsingest/... ./internal/worktree/... ./internal/quality/... -count=1` → `ok wsingest 20.1s`, `ok worktree 22.2s`, `ok quality 2.5s`. `TestMergeReturned` has 10 subtests: the 7 from the prompt plus dropped-criterion, operator-tick-kept and executor-added-section.
- `go test ./internal/phaserun/... ./internal/api/... -count=1 -timeout 30m` (route env unset) → `ok phaserun 314.9s`, `ok api 593.7s`, exit 0.
- New tests: `TestCopyBack_DecisionLineWrittenDuringContinuationSurvives` (a D-1 line written via rewriteDoc during continuation 1 survives, then continuation 2 merges again with no false conflict; 3 spawns, run `done`), `TestCopyBack_ConflictTakeRun`, `TestCopyBack_ConflictKeepWorkspace`, `TestAnswerDocConflictDecision_RejectsAnUnknownOption`, `TestDocConflictDecisionCardAndAnswer` (api), `TestApplyReturnedTicks`.
- `scripts/scan-flavor.sh` → ✓ clean.

**Deviations / decisions not in the doc:**
- *Base = the last returned text, not the written text.* Goal 1 says "advance base to what it wrote". After a merged write, though, the workspace holds edits the lent copy never saw. Measured against that text, the next copy-back would read them as the executor deleting them, and the run's unchanged section would overwrite them. So the base is the post-freeze text the copy-back took from the lent copy. In a clean copy-back that is exactly what it wrote. The continuation test proves this case.
- Header conflict name is `header`. A header both sides changed on different line counts (Status aside) is a conflict.
- keep-workspace sets ticks only (never unticks) where class + label match.
- New store marker half (`"docConflict":true`), on the TDD-marker precedent (no migration). Without it, `UpsertStopDecision` would have refreshed, and so overwritten, the doc-conflict row.

**Blocked:** `tools/swarmery/internal/store/decisions_docconflict_test.go:50` in the red commit uses `if _, err := store.UpsertDocConflictDecision(...)`. The function returns three values, so the `store_test` package does not compile at the tip. The fix is one token: `_, _, err :=`. The contract forbids editing first-commit tests without a `**TDD allow:**` row, so I left it untouched. With the fix applied locally and not committed, both `TestDocConflictDecisionIsSeparateFromTheOtherStopDecisions` and `TestTDDDecisionIsSeparateFromTheStopDecision` pass, and the file was restored. The next run needs the operator's allow.

**Deferrals:** no live daemon dogfood (a real mid-run edit plus a decision answer) — [MANUAL]-type check, not in this phase's criteria.

**Blocked calls:** Bash commands that name `.swarmery/plan` are refused by phase-guard. I edited the doc with Edit only.
**Delegation cost:** none (no subagents).
**What would have made this cheaper:** compiling the red commit's tests against a stub signature before committing would have caught the 2-vs-3 return mismatch while it was still editable.

**Where reality diverged:** the forecast M/120-240m held. Not foreseen: the store marker half, the settle conflict stop, and the base-is-returned-text correction.

### Closed 2026-12-10 — blocker resolved, TDD set to `off` after landing, by the operator's decision
- **The blocker above is resolved.** `19d05c0d` ("take all three returns of UpsertDocConflictDecision in the marker check") fixed the one-token compile error in `store/decisions_docconflict_test.go`. PR #911 merged into `main` (`935d5f9a`) at 12:04:29Z with CI `success`.
- **TDD is `off` because the verdict is missing, not failed.** The run ended `partial` on a `protected-path` block, and the test-first check runs only on a `done` run. Nothing re-runs it once the phase has landed. Had it run, the red-commit edit in `19d05c0d` (no `**TDD allow:**` row) would have failed it for a reason the operator had already accepted. Red at `55202099` is recorded above, and the verifier returned `pass`. The daemon defect is fixed globally in phase 16.
