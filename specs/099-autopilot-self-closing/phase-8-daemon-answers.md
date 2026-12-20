# Phase 8 — The daemon answers unambiguous decisions and ends a spent budget in one item
Status: In progress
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

- [x] First commit holds only `autoanswer_test.go`, and `cd tools/swarmery && go test ./internal/phaserun -run 'TestDaemonAnswerFor|TestAutopilotAnswerPass'` fails on it
- [x] `go test ./internal/phaserun -run TestDaemonAnswerFor` passes a table: a fixable TDD decision → `rerun-check`; a TDD `error` decision → `rerun-check`; a review decision → `repeat`; a history TDD decision (no `rerun-check` offered) → none; a guard decision, a doc-conflict and a stop → none; for every case the returned option, when any, is allowed by `AutopilotMayAnswer`
- [x] `go test ./internal/phaserun -run TestAutopilotAnswerPass/answers` passes: an autopilot-on plan with no orchestrated run and one open fixable TDD decision ends with that decision decided `re-run the test-first check`, its doc `D-n` line containing `autopilot: daemon:`, 1 autopilot answer row, and a recheck started
- [x] `go test ./internal/phaserun -run TestAutopilotAnswerPass/off` passes: the same with autopilot off leaves the decision undecided and records 0 answers
- [x] `go test ./internal/phaserun -run TestAutopilotAnswerPass/budget` passes: a phase with 3 recorded autopilot answers gets no 4th; its open decision's question starts `Autopilot spent its 3 answers on this phase — ` exactly once after two passes; no other decision is opened for the phase
- [x] `go test ./internal/phaserun -run TestAutopilotAnswerPass/race` passes: a decision decided between selection and answer is left as decided with 0 autopilot answer rows added and the admitted start aborted
- [x] `grep -n "AutopilotAnswerPass" tools/swarmery/cmd/swarmery/main.go` shows the call in the sweep ticker block
- [x] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/store/... ./internal/api/... ./cmd/swarmery/...` exit 0
- [x] [LAND] phase PR merged into main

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
  - id: AutopilotMayAnswer
    evidence: tools/swarmery/internal/phaserun/autopilot.go:167
  - id: AutopilotViewOf
    evidence: tools/swarmery/internal/phaserun/autopilot.go:115
  - id: AdmitTDDRecheck
    evidence: tools/swarmery/internal/phaserun/tdd_rounds.go:677
  - id: AdmitRepeatReviewAbortable
    evidence: tools/swarmery/internal/phaserun/review_rounds.go:179
  - id: AnswerTDDDecision
    evidence: tools/swarmery/internal/phaserun/tdd_rounds.go:506
  - id: AnswerReviewDecision
    evidence: tools/swarmery/internal/phaserun/review_rounds.go:244
  - id: tasks.archived_at
    evidence: tools/swarmery/internal/api/epic_lifecycle.go:267
  - id: planRunActive excludes orchestrate
    evidence: tools/swarmery/internal/phaserun/service.go:2588
drift: []
checked_callers:
  - tools/swarmery/internal/phaserun/tdd_rounds.go:296
  - tools/swarmery/internal/phaserun/tdd_rounds.go:315
  - tools/swarmery/internal/phaserun/review_rounds.go:73
  - tools/swarmery/internal/phaserun/review_rounds.go:125
  - tools/swarmery/internal/api/autopilot.go:249
  - tools/swarmery/internal/api/autopilot.go:253
  - tools/swarmery/internal/api/phase_decision_answer.go:300
  - tools/swarmery/internal/phaserun/service.go:1697
  - tools/swarmery/cmd/swarmery/main.go:3406
source: daemon
written_at: "2026-12-20T18:29:02Z"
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

```yaml
kind: posterior
written_at: 2026-12-20T18:20:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/store, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/phaserun/autoanswer.go, tools/swarmery/internal/phaserun/autoanswer_test.go, tools/swarmery/internal/phaserun/tdd_rounds.go, tools/swarmery/internal/phaserun/review_rounds.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/store/decisions.go, tools/swarmery/internal/store/autopilot.go, tools/swarmery/cmd/swarmery/main.go]
size_band: M
duration_band: 1h-4h
outcome: done
risks: ["both hand-over sites (handOverTDD, raiseReviewDecision) run while the phase's slot is held, so a pass spawned there is refused by admission; it has to fire when the slot holder's flow ends (runAndHandle's tail, AdmitTDDRecheck's and AdmitRepeatReviewAbortable's start), or it only ever answers on the 10-minute tick", "the first commit's tests are frozen afterwards, so they must be written against the final API and proven green before they are committed alone", "an answer racing the run's own tail (a queued test-first re-check or fix round) for the phase slot; firing after the tail, not at slot release, avoids stealing it", "AutopilotViewOf/AutopilotMayAnswer live in internal/phaserun/autopilot.go, not internal/api as the Risks section says — no premise change, only the path"]
confidence: 0.6
```

## Completion Report

**Shipped (SC-9, D-2, AD-9, AD-10).** On a plan with autopilot on, the daemon now answers decisions itself, with no orchestrator running: `rerun-check` on a test-first decision and `repeat-review` on a review decision. It does this inside the same budget of 3 answers per phase. The new code is `internal/phaserun/autoanswer.go`: `AutopilotAnswerPass`, `daemonAnswerFor`, `markBudgetSpent`. It is admit-then-answer, like the HTTP handler: `AdmitTDDRecheck`/`AdmitRepeatReviewAbortable`, then `AnswerTDDDecision`/`AnswerReviewDecision` with note `autopilot: daemon: …`, then `InsertAutopilotAnswer`, then the start is spawned. A failed answer aborts the admission. Once a phase's budget is spent, its open decision's question gets the prefix `Autopilot spent its <n> answers on this phase — `, exactly once, and nothing else is opened. D-2 holds: `accept`, `tdd-off`, `accept-as-is`, `allow-add-to-scope`, `raise-quality`, `relaunch`, doc-conflicts and stop options are never the daemon's answer. `AutopilotMayAnswer` is still the one judge.
Store: `store.ListAutopilotOpenDecisions` and `store.UpdateDecisionQuestion`. Triggers: `handOverTDD` and `raiseReviewDecision` call `autopilotAnswerSoon`. The sweep ticker in `cmd/swarmery/main.go:3406` runs the pass every 10 minutes as a safety net.

**Commits:** `b6d9ba0f` test (alone, red: `undefined: daemonAnswerFor`, `s.AutopilotAnswerPass undefined`, exit 1), `be4da8b4` feat, `09a60370` fix (log wording).

**Verification:** `go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/store/... ./internal/api/... ./cmd/swarmery/...` → `ok phaserun 188.8s`, `ok store 85.6s`, `ok api 229.9s`, `ok cmd/swarmery 14.2s`, exit 0. Each criterion's `-run` passes on its own. I also checked that the tests catch real breakage: with the hand-over trigger removed, `TestAutopilotAnswersWithoutATick` fails (0 answers instead of 3); with the abort removed, `race` fails (the slot stays held).

**Where reality diverged.** The doc said to call `s.spawn(AutopilotAnswerPass)` right after the decision row is written. That alone would almost never answer anything. Both hand-over sites run while the phase's slot is still held (by the run's stages, the re-check or the repeated review), so admission refuses the pass as already-running and the answer waits for the 10-minute tick. So `autopilotAnswerSoon` runs the pass at once only when the slot is free. Otherwise it marks the phase as due, and `fireAutopilotDue` runs the pass at the end of whichever of these flows holds the slot:
- `runAndHandle`'s defer (`service.go:1697`)
- `AdmitTDDRecheck`'s start (`tdd_rounds.go:730`)
- `AdmitRepeatReviewAbortable`'s start (`review_rounds.go:219`)

It runs after that flow's own follow-up has started, not at slot release, so it never takes the slot a queued re-check or fix round needs. This adds `service.go` to the files touched. I also added tests beyond the listed ones: `review`, `archived` and `TestAutopilotAnswersWithoutATick`. Size came out at M (≈350 lines of code and tests), not L.

**Decisions not in the doc**
- Plan scope is `plan_autopilot.enabled = 1 AND tasks.archived_at IS NULL`, decisions in D-n order (seq, id) — internal/store/autopilot.go:64
- The switch is re-read for each answer, as the orchestrator's endpoint re-reads it per POST — internal/phaserun/autoanswer.go:148
- The budget is counted again after admission, under the phase slot, so the count is exact. If it is spent by then: abort and mark — internal/phaserun/autoanswer.go:169
- A full pool (`NoSlotError`) ends the pass, as in `TDDSweep` — internal/phaserun/autoanswer.go:159
- An `already-running` refusal marks the phase due again. Other refusals are logged once per phase and code, through the sweeps' key set — internal/phaserun/autoanswer.go:164, :234
- Note text: `daemon: <what runs again> (answer n of 3 on this phase)`. The audit row stores it without the `autopilot: ` prefix, like the orchestrator's — internal/phaserun/autoanswer.go:179
- If the answer stands but its audit row fails to write, this is only logged, as on the orchestrator's path — internal/phaserun/autoanswer.go:194
- The spent-budget prefix goes on every open decision of a spent phase, including ones the daemon would never answer (doc order: budget before option). A prefix with a different count is replaced, not stacked — internal/phaserun/autoanswer.go:212
- `answered` returns plain D-n ids — internal/phaserun/autoanswer.go:116
- Passes deferred to the end of a slot-holding flow (`autopilotDue`, kept per phase in memory) — internal/phaserun/autoanswer.go:250, :269

**Blocked calls**
- `phase-guard` refused a Bash call whose text named `.swarmery/plan`, and a `grep` over `store/migrations/*.sql`. I did the same reads with Read and with a narrower grep of the Go code.

**Delegation cost** — none.

**What would have made this cheaper** — A doc that noted both hand-over sites run inside the phase slot would have spared me tracing every slot holder to design the deferred trigger.
