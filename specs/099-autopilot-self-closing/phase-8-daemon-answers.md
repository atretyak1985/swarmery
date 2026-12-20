# Phase 8 — The daemon answers unambiguous decisions and ends a spent budget in one item
Status: Pending
**Covers:** SC-9
**Depends on decisions:** D-2
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 7 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** xhigh
**Quality:** standard — a new answering path beside the orchestrator's; the waiver refusals must hold

## In plain words

Зараз на питання фази під автопілотом може відповісти лише оркестратор плану, і лише поки він працює. Сьогодні питання з очевидною відповіддю «перезапустити перевірку» просто чекало, доки не відповів оператор. Ця фаза дає демонові самому відповідати на такі питання, якщо план на автопілоті: перезапустити перевірку «спершу тести» або повторити рев'ю. На все, що знімає перевірку чи розширює дозволи, він не відповідає ніколи. Кожна така відповідь рахується в той самий ліміт — три на фазу, — і коли ліміт вичерпано, оператор бачить одне зрозуміле питання з поясненням, а не кілька.

## Goal

A daemon answer pass closes `rerun-check` and `repeat` decisions of autopilot plans within the per-phase budget, and a spent budget is one clearly worded item (SC-9).

## Out of scope

- The daemon never answers `relaunch` (it discards commits), `accept`, `tdd-off`, `accept-as-is`, `allow-add-to-scope`, `raise-quality`, a doc-conflict, a stop's own options or `other` — those stay with the orchestrator (policy-allowed ones) or the operator.
- No change to `AutopilotMayAnswer`'s verdict table except what the docs phase rewords.
- No change to the orchestrator's answer endpoint gates.
- No UI change beyond the question text.
- No schema change, no migration.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/autoanswer.go` — `func (s *Service) AutopilotAnswerPass(now time.Time) (answered []string, err error)`, the pure `func daemonAnswerFor(v AutopilotView, d store.Decision) (option string, ok bool)`, and `func (s *Service) markBudgetSpent(d store.Decision, used int)`.
- Create `tools/swarmery/internal/phaserun/autoanswer_test.go`.
- Modify `tools/swarmery/internal/phaserun/tdd_rounds.go` (`handOverTDD`) and `tools/swarmery/internal/phaserun/review_rounds.go` (`raiseReviewDecision`) — after the decision row is written, `s.spawn(func(){ s.AutopilotAnswerPass(time.Now()) })` so an answer does not wait for a tick.
- Modify `tools/swarmery/cmd/swarmery/main.go` — call `AutopilotAnswerPass` in the sweep ticker block (~line 3393) for decisions raised while the daemon was down.

## Implementation Details

`daemonAnswerFor`: `Kind == tdd` and option `rerun-check` present and `Allowed` → `rerun-check`; `Kind == review` and option `repeat` (`ReviewOptionRepeat`) present and `Allowed` → `repeat`; else none. Always re-checked with `AutopilotMayAnswer(d, option)` — the policy stays the one judge.

`AutopilotAnswerPass`: for every undecided decision with a phase id on a non-archived plan with `plan_autopilot.enabled = 1` (no requirement that an orchestrator runs — this is the daemon's own path): `used := store.CountAutopilotAnswers(phaseID)`; `used >= AutopilotMaxAnswersPerPhase` → `markBudgetSpent` and continue; option from `daemonAnswerFor`, none → continue (left for the orchestrator or the operator); admit first, answer second, as the HTTP handler does (`internal/api/phase_decision_answer.go:290-310`): `AdmitTDDRecheck` then `AnswerTDDDecision(…, GuardAnswer{Option: "rerun-check", Note: AutopilotNotePrefix + "daemon: <why>"})`, abort on a failed answer; `AdmitRepeatReviewAbortable` then `AnswerReviewDecision`. Then `store.InsertAutopilotAnswer` and spawn the start. An admission refusal (slot held, no free pool slot) leaves the decision for the next pass. A decision answered meanwhile by the orchestrator makes the `Answer…` call fail with already-decided: abort, log at info.

`markBudgetSpent`: once per decision (idempotent — check the prefix), rewrite the decision's question to start `Autopilot spent its <n> answers on this phase — ` (a store helper `store.UpdateDecisionQuestion` if none exists) and notify; nothing else is opened. Also when `tdd_fix_round`/`review_fix_round` are parked at their bound the hand-over question already exists; do not add a second item.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) — phase 7 of this plan edits tdd_rounds.go.
Read first: CLAUDE.md, specs/099-autopilot-self-closing/README.md (AD-9, AD-10, Decisions D-2) and spec.md (SC-9), this doc.
Then read: tools/swarmery/internal/phaserun/autopilot.go (whole), internal/api/autopilot.go (answerDecisionAutopilot — the gates you mirror, minus "orchestration running"), internal/api/phase_decision_answer.go 100-330 (how TDD and review answers are admitted then recorded), internal/phaserun/tdd_rounds.go (AnswerTDDDecision 393, AdmitTDDRecheck 564, handOverTDD), internal/phaserun/review_rounds.go (raiseReviewDecision 73, AdmitRepeatReviewAbortable 177, AnswerReviewDecision 233), internal/store/autopilot.go and internal/store/decisions.go, internal/runcore/autopilot.go.
Tasks: the Files and Implementation sections. Tests first, committed alone and failing; tag tests SC-9.
Do NOT: answer relaunch, accept, tdd-off, accept-as-is, allow-add-to-scope, raise-quality, doc-conflict or stop options; raise the budget; change the orchestrator endpoint; add a migration.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/store/... ./internal/api/... ./cmd/swarmery/...
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new test file and it fails (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 7 (same file; the rerun happens before a decision exists, so this pass sees only second failures).

## Acceptance Criteria

- [ ] First commit holds only `autoanswer_test.go`, and `cd tools/swarmery && go test ./internal/phaserun -run 'TestDaemonAnswerFor|TestAutopilotAnswerPass'` fails on it
- [ ] `go test ./internal/phaserun -run TestDaemonAnswerFor` passes a table: a fixable TDD decision → `rerun-check`; a TDD `error` decision → `rerun-check`; a review decision → `repeat`; a history TDD decision (no `rerun-check` offered) → none; a guard decision, a doc-conflict and a stop → none; for every case the returned option, when any, is allowed by `AutopilotMayAnswer`
- [ ] `go test ./internal/phaserun -run TestAutopilotAnswerPass/answers` passes: an autopilot-on plan with no orchestrated run and one open fixable TDD decision ends with that decision decided `re-run the test-first check`, its doc `D-n` line containing `autopilot: daemon:`, 1 autopilot answer row, and a recheck started
- [ ] `go test ./internal/phaserun -run TestAutopilotAnswerPass/off` passes: the same with autopilot off leaves the decision undecided and records 0 answers
- [ ] `go test ./internal/phaserun -run TestAutopilotAnswerPass/budget` passes: a phase with 3 recorded autopilot answers gets no 4th; its open decision's question starts `Autopilot spent its 3 answers on this phase — ` exactly once after two passes; no other decision is opened for the phase
- [ ] `go test ./internal/phaserun -run TestAutopilotAnswerPass/race` passes: a decision decided between selection and answer is left as decided with 0 autopilot answer rows added and the admitted start aborted
- [ ] `grep -n "AutopilotAnswerPass" tools/swarmery/cmd/swarmery/main.go` shows the call in the sweep ticker block
- [ ] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/store/... ./internal/api/... ./cmd/swarmery/...` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `handOverTDD` (2 callers in `tdd_rounds.go`) and `raiseReviewDecision` (`internal/phaserun/review_rounds.go:73`, called from the review stage) gain a spawned pass; `AutopilotMayAnswer` (`internal/api/autopilot.go:249`) and `AutopilotViewOf` (`internal/api/autopilot.go:109`) gain a second caller; `store.CountAutopilotAnswers`/`InsertAutopilotAnswer` gain a second writer (sources: rg)
- A daemon answer and an orchestrator answer to the same decision: the store's answer refuses an already-decided row; the race test pins it.
- Repeated review on a branch nobody changed will fail again; the budget (3) stops the loop and the operator gets one item.

## Notes

Test globs are not in the guard: this phase creates a `_test.go` file.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-20T12:00:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/store, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/phaserun/autoanswer.go, tools/swarmery/internal/phaserun/tdd_rounds.go, tools/swarmery/internal/phaserun/review_rounds.go, tools/swarmery/internal/store/decisions.go, tools/swarmery/cmd/swarmery/main.go]
size_band: L
duration_band: 4h-1d
outcome: done
risks: ["the HTTP answer path does doc writes the service-level Answer functions may not, so the doc D-n line needs the same writer", "a spawned pass inside handOverTDD may run while the slot is still held and be refused until the next tick"]
confidence: 0.5
```

## Completion Report
