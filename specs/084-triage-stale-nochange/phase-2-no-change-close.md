# Phase 2 — Evidence-backed no-change card close (Go)

**Repo:** /Volumes/Work/swarmery (subtree `tools/swarmery`)
**Branch:** executor worktree branch, cherry-picked onto `feat/triage-stale-nochange-close`
**Depends on:** —
**Estimate:** M

## Objective

A board card whose premise turns out to be already fixed, not a defect, or a duplicate must be able to close as Done without a commit, backed by written evidence, and its card micro-plan must read Done (all boxes ticked, Completion Report filled) instead of staying stuck on "committed on swarm/T-…".

## Design

1. **Criterion wording** — `tools/swarmery/internal/taskdir/taskdir.go` `phaseDoc`: criterion 1 becomes

   `- [ ] Either the task described above is implemented and committed on \`swarm/<ID>\` with the \`Swarm-Task-Id: <ID>\` trailer, or the card is closed as no change needed (already fixed, not a defect, or a duplicate) with the evidence written in the Completion Report below.`

   Criterion 2 unchanged. Update the doc comment and `taskdir_test.go` expectations.

2. **Micro-plan ticking** — `tools/swarmery/internal/wsingest/tick.go`: add

   ```go
   // TickCardMicroPlan ticks a board card's own micro-plan (tasks.workspace_dir/plan/phase-1-task.md)
   // — but only when its "## Completion Report" section has non-blank content (evidence first).
   // Returns (ticked, error); a card with no workspace_dir, a missing doc, or an empty report is (0, nil).
   func TickCardMicroPlan(db *sql.DB, boardTaskID int64) (int, error)
   ```

   Use a helper `completionReportBody(text string) string` that returns the text after the LAST line equal to `## Completion Report` up to the next `## ` heading (last, because a doc may quote the heading earlier inside a fenced prompt — skip fenced lines the same way `forEachLineOutsideFences` does). Do not hard-code `phase-1-task.md`: import nothing from `taskdir` if it creates a cycle — check; if `taskdir` imports `wsingest` or vice versa, duplicate the constant with a comment pointing at `taskdir.PhaseDocName`.

   Call sites: `dispatch.finishDone` (`internal/dispatch/service.go`) and `api.applyTerminalColumnEffects` (`internal/api/tasks_board.go`) call `TickCardMicroPlan` right after `TickPhaseChecklist` on the done transition (log like the existing call).

3. **Sentinel evidence** — in `dispatch.finishDone`, before ticking: if the card has a micro-plan doc and its Completion Report is blank, append

   ```
   **Outcome: closed without a commit** — the executor ended with `<sentinel line>`.
   ```

   under the heading. Add `wsingest.AppendCompletionReport(docPath, body string) error` (writes only when the section is blank; idempotent) and a resolver `CardMicroPlanDoc(db, boardTaskID) (string, error)`.

4. **Operator endpoint** — `POST /api/board/tasks/{id}/close-no-change` registered in `internal/api/routes.go` next to `land`/`discard`, wrapped in `requireLocalOrigin`. Handler in `internal/api/tasks_review.go`:
   - body `{"reason": "already_fixed"|"not_a_defect"|"duplicate", "evidence": string}`; unknown reason → 400; `strings.TrimSpace(evidence)==""` → 400 `{"error":"evidence is required"}`; evidence capped at 8000 bytes (`cutUTF8`).
   - card must be `source='queue'` (404 otherwise) and not running (`status='running'` → 409, same wording style as `deleteBoardTask`).
   - writes the micro-plan Completion Report (`AppendCompletionReport`; if the report already has content, append a `### Closed without a commit` subsection rather than skipping), sets `board_column='done', status='done', result_note='NO CHANGE (<reason>): <first line of evidence>', finished_at, column_moved_at`, then `publishTaskUpdated(id)`, `h.applyTerminalColumnEffects(id, "done")`, `pokeDispatch()`; returns the board task JSON (`h.boardTaskByID`).
   - A card with no micro-plan (micro-plans disabled) still closes; `result_note` carries the evidence.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, Go module tools/swarmery. You run in an isolated git worktree; work only there. Commit immediately after each logical step (the worktree janitor deletes uncommitted worktrees), conventional commit messages, e.g. "feat(swarmery): board cards close as no-change with evidence".

Read first:
- tools/swarmery/internal/taskdir/taskdir.go (phaseDoc, PhaseDocName) + taskdir_test.go
- tools/swarmery/internal/wsingest/tick.go + tick_test.go (TickPhaseChecklist, forEachLineOutsideFences, checkboxRe)
- tools/swarmery/internal/dispatch/service.go finishDone (~line 1495) and linkMicroPlanSession (~line 955; shows how a card resolves its micro-plan via tasks.workspace_dir)
- tools/swarmery/internal/api/tasks_board.go applyTerminalColumnEffects (~line 1005), deleteBoardTask
- tools/swarmery/internal/api/tasks_review.go (land/discard handlers and their tests for style)
- tools/swarmery/internal/api/routes.go (lines ~256-259)

Tasks: implement Design items 1-4 of /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/25/triage-stale-nochange/plan/phase-2-no-change-close.md exactly. Summary: (1) reword phaseDoc criterion 1 into the "committed … or closed as no change needed with evidence in the Completion Report" disjunction; (2) wsingest.TickCardMicroPlan ticking a card's micro-plan only when its Completion Report has content, called from dispatch.finishDone and api.applyTerminalColumnEffects on done; (3) finishDone writes the sentinel line into a blank micro-plan Completion Report before ticking (wsingest.AppendCompletionReport + CardMicroPlanDoc); (4) POST /api/board/tasks/{id}/close-no-change {reason, evidence} — evidence required, 400/404/409 as specified, writes the report, done + result_note, shared terminal effects.

Tests (regression for the "card cannot close without a commit" gap):
- taskdir: the minted doc contains the new criterion wording.
- wsingest: TickCardMicroPlan ticks both boxes when the report has content; ticks nothing when the report is blank; a doc that quotes "## Completion Report" inside a fenced block earlier is judged by the real (last, unfenced) section; AppendCompletionReport is idempotent and never overwrites existing content.
- dispatch: a PREMISE STALE sentinel exit on a card with a micro-plan leaves the doc with the sentinel line in its Completion Report and both boxes ticked (extend the existing finishDone / sentinel tests).
- api: close-no-change with evidence → 200, card done, result_note starts "NO CHANGE (already_fixed)", micro-plan doc fully ticked with the evidence in the report, NO commit/branch created; blank evidence → 400 and the card unchanged; bad reason → 400; running card → 409; non-queue task → 404. Also: dragging a card with a blank report to done (PATCH board_column=done) does NOT tick its micro-plan.

Verify (from tools/swarmery): go build ./... ; go vet ./... ; go test ./internal/taskdir ./internal/wsingest ./internal/dispatch -count=1 ; go test ./internal/api -count=1 -timeout 30m. Re-run any failure alone before calling it a regression.

Do not push, do not open a PR, do not run make install, do not touch web/.
Report back: commits (sha + subject), files changed, the exact test output lines, deviations. List anything you could not confirm under Unverified:.
```

## Acceptance criteria

- [x] `taskdir.phaseDoc` criterion 1 carries the commit-or-evidenced-no-change disjunction; `go test ./internal/taskdir` ok.
- [x] `wsingest.TickCardMicroPlan` ticks a card micro-plan only when its Completion Report has content; called on both done paths.
- [x] A sentinel done exit writes the sentinel line into a blank micro-plan Completion Report and ticks it (dispatch test).
- [x] `POST /api/board/tasks/{id}/close-no-change` closes a card to done without a commit when evidence is present and refuses blank evidence (400), bad reason (400), running (409), non-queue (404); api tests ok.
- [x] `go build ./... && go vet ./...` clean in `tools/swarmery`.

## Completion Report

**Shipped.** A board card can close as Done without a commit when written evidence backs it.
- Branch `feat/triage-stale-nochange-close`, PR https://github.com/atretyak1985/swarmery/pull/667 (not merged).
- `taskdir.phaseDoc` criterion 1 now reads: committed with the trailer, or closed as no change needed with the evidence in the Completion Report.
- `wsingest/cardplan.go` adds `CardMicroPlanDoc`, `CompletionReportBlank`, `AppendCompletionReport` and `TickCardMicroPlan`.
  - It ticks only when the report has content, read from the last unfenced heading.
  - It is called on both done paths: `dispatch.finishDone` and `api.applyTerminalColumnEffects`.
- `finishDone` writes the sentinel line into a blank report.
- New `POST /api/board/tasks/{id}/close-no-change`, implemented in `internal/api/tasks_review.go` and registered in `routes.go`.

**Commits**
- `64463980` criterion wording
- `38c1fff2` micro-plan ticking
- `34561f10` sentinel evidence
- `e6985a3f` endpoint
- Review-fix loop 1: `16bde0f3` runs the guarded UPDATE first and writes the evidence after, restoring the row if the write fails (R1-4, test seam `Handler.closeNoChangeHook`)
- Gate fix: `00452b99` site REST-route count 274 → 275

**Verification**
- taskdir, wsingest and dispatch tests: ok. api: ok (213.680s in `make test`).
- `TestCloseNoChange_*`: closes and ticks; running → 409; race-to-running leaves the report blank; a report write failure restores the card.
- `TestSentinelDone_KeepsTheExecutorsOwnReport`
- `make build` and `make test`: exit 0.

**Deviations**
- `finishDone` copies the lent doc back before writing the evidence and re-lends it afterwards. Before this, an executor's own report was already being lost on every sentinel exit. A mutation check showed the test catches its removal.
- New helper `CompletionReportBlank`.
- The restore step also puts back `dispatch_error`.

**Deferred**
- Any non-blank report counts as evidence, so a BLOCKED run's "why I stopped" report followed by a manual drag to done ticks both boxes. Review flagged this as non-blocking.
- `wsingest.ParseCompletionReport` (the dashboard summary) still reads the FIRST heading and ignores fences.
