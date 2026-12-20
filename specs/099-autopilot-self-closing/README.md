# Autopilot closes a phase itself: it merges green work, keeps fixing red work, and never waives
**Started:** 2026-12-20 · **Status:** active

## In plain words

Коли план іде в режимі автопілота, оператор очікує, що свормері доведе кожну фазу до кінця сам, а до людини дійде лише те, що справді вичерпало всі спроби. Сьогодні одна фаза плану 097 зупинялася чотири рази: її злиття довелося робити руками, після злиття демон запустив зайве виправлення і зрештою викинув його незбережену роботу, помилка показала сторонні попередження замість справжньої причини, а нестабільний тест відкрив питання, на яке ніхто, крім оператора, так і не відповів. Після цього плану автопілот сам зливає запит на злиття фази, але лише коли перевірка, рев'ю, перевірка «спершу тести» і CI зелені. Коли перевірка червона, він перезапускає її один раз, сам відповідає на однозначні питання, сам відкриває фазу-продовження для злитої фази і ніколи не знімає перевірку. Зупинений запуск чесно каже, що його зупинили, і його незбережена робота лишається в окремому посиланні. Конституція проєкту змінюється вузько: злиття фази під автопілотом перестає бути воротами оператора, а все інше лишається як було.

## Objective

A plan run on autopilot carries each phase from its run to its merge without the operator, and the operator sees exactly one clear item per phase only when an automatic loop has spent its bound.

Observed on plan 097 phase 2 (phase id 118191, task 1376) on 2026-12-20: PR #1030 was merged by hand at 07:36Z while review R1 was FAIL; at 07:41Z the daemon still started a review-fix run on the merged phase; at 07:45:32Z that run died with exit 143 and its 22 uncommitted edits were gone; the stored run error was two `Plugin "…" is enabled in project settings but isn't installed` warnings; the phase then sat in `merged-before-verdict` with nothing that could act on it under autopilot; a test-first sweep failed on one flaky test and opened D-2 "after 0 automatic fix round(s)", which only the operator answered (`rerun-check`, which then passed).

### What the code says about that evidence (read 2026-12-20)

- **The landing poller did not kill the run.** `landpoll.cleanupMerged` (`internal/repoprovider/landpoll/settle.go:167`) calls `phaserun.ReleaseMergedCheckout` and `phaserun.DeleteRunBranch`, and both refuse with `ErrRunning` while the phase's slot is held (`internal/phaserun/merged_checkout.go:72`, `internal/phaserun/service.go:2396`). The slot is released only at the end of the run's teardown, so the log order is: the run died → its teardown ran → the slot was released → the poller's next tick deleted the branch.
- **The 22 edits were lost in the run's own teardown.** `runAndHandle` ends with `s.removeWorktree(info.RepoRoot, acq)` (`internal/phaserun/service.go:1640`), which calls `worktree.Manager.Remove` → `git worktree remove --force` (`internal/worktree/worktree.go:631`) whatever the checkout holds. Uncommitted work of a run that ended `failed` is discarded every time, not only after a merge.
- **The SIGTERM did not come from the daemon's cancel.** A cancel through `Service.Cancel` cancels the run's context and is stamped `cancelled` (`service.go:1693`); exit 143 with a live context falls to `case res.ExitCode != 0`, which stores `res.Stderr`. The sender is not identifiable from the code alone (candidates: a daemon restart's process-group teardown, `procreap`, an external `kill`); phase 2 records who stopped the run when it is the daemon and says "stopped by a signal" otherwise.
- **The review-fix run on a merged phase is unguarded.** `startReviewFix` → `StartWith(phaseID, StartOptions{Returned: true, ReviewFix: true})` (`internal/phaserun/review.go:988`) never reads `landing_state`; only the test-first path checks `landingMerged` (`internal/phaserun/tdd_rounds.go:233`).
- **The autopilot could not have answered D-2.** `answerDecisionAutopilot` (`internal/api/autopilot.go:227`) refuses unless an orchestrated plan run is running at that moment, and the daemon has no answering path of its own; `rerun-check` is already allowed by policy (`internal/phaserun/autopilot.go:97`).
- **Nobody merges today.** `repoprovider.Provider` (`internal/repoprovider/provider.go:213`) has `Push`, `OpenChangeRequest`, `Status`, `FindChangeRequest` — no merge. The orchestrator is told "never merge" in `internal/planrun/prompt.go:308` and `plugins/core/skills/run-plan/resources/daemon-orchestration.md:82`.
- **The verifier's verdict is free text.** `verify.ParseVerdict` (`internal/verify/verdict.go`) stores reasons as `verify_detail`; there is no per-criterion field, so a follow-up's criteria are read from that text (AD-6).

## Architecture decisions

- **AD-1 — The amendment comes first and is narrow.** `specs/constitution.md` C-5 and `CLAUDE.md` "Working rhythm" gain one exception: on a plan whose autopilot switch is on, the daemon pushes, opens and merges the change request of a phase's run branch `swarm/phase-<id>` once verify, review, test-first and CI are green. Every other gate in C-5 stands; force-push, history rewrites and deletions stay the operator's.
- **AD-2 — A stopped run says so.** `internal/phaserun/service.go` (the `res.ExitCode != 0` arm, ~line 1707) classifies a run end: daemon-initiated stop (context cancel, daemon shutdown — tracked by the service) → `stopped by the daemon: <why>`; exit by signal (exit ≥128, or the runner's signal field) → `stopped by signal SIGTERM (exit 143)`; otherwise the last stderr lines with known Claude CLI warnings (`Plugin "…" is enabled … isn't installed`) filtered out. The warnings stay in the log.
- **AD-3 — Uncommitted work survives teardown in a kept ref, not on the branch.** Before `removeWorktree` in the run teardown, a checkout with tracked edits or untracked files (minus `worktree.ManagerPlacedPaths`) is snapshotted with a temporary index (`GIT_INDEX_FILE`, `add -A`, `write-tree`, `commit-tree -p HEAD`) and kept as `refs/swarmery/wip/phase-<id>/<run-uuid>`. The run branch and the worktree's own index are untouched, so the test-first history and the PR are unchanged. Chosen over "let the run finish": a killed process cannot finish, and a teardown that waits would hold the slot forever. The run's stored detail names the ref.
- **AD-4 — A merged phase gets no fix run.** `StartWith` refuses a `ReviewFix` or `TDDFix` start on a phase whose `landing_state` is `merged` (new `ErrPhaseMerged`); the review stage then records its verdict and does not start a fix. A run already live when the merge flips is left to finish (its work is kept by AD-3).
- **AD-5 — The daemon merges; the orchestrator does not.** `repoprovider.Provider` gains `Merge(ctx, t, ref, MergeRequest{HeadSHA, Method})` — GitHub `gh pr merge <n> --squash --match-head-commit <sha>`, GitLab `glab mr merge <n> --squash --sha <sha> --yes`; never forced, never `--admin`. A new autopilot merge pass in `internal/repoprovider/landpoll` runs on each tick for `pr_open` phases of autopilot-on plans and merges only when every gate holds (AD-7). The merge is recorded as an auto decision (`(auto: merge)`, like `autoland.go`'s `(auto: land)`) in the phase doc's `## Decisions`.
- **AD-6 — Follow-up criteria come from the verdict text, with a safe fallback.** Under autopilot a `merged-before-verdict` phase with verdict `fail` gets `phaserun.CreateFollowUp` called by a daemon sweep (beside `TDDSweep`/`VerifySweep` in `cmd/swarmery/main.go:3393`). The criteria are the numbers the verdict text names as not met (`Criterion 5: not met`, `criterion 5 … not met`, `SC-n` mapped through the doc); when nothing parses, every executable criterion of the doc. Reason starts `autopilot: `.
- **AD-7 — One gate decides "green".** The merge pass and the follow-up sweep read the phase's gate through `phasegate` (the same verdict set the dependency gate uses: verify pass or off, review pass or off, test-first pass or off) plus the PR's `ChangeStatus` (`State == open`, `!Draft`, `CI` success or none), no held slot, no open decision. Pending is never green.
- **AD-8 — One automatic rerun before a test-first decision.** `tddFollowUp` (`internal/phaserun/tdd_rounds.go:204`), before `handOverTDD` for a `fail` or `error` verdict that comes from running a suite, re-runs the check once through `AdmitTDDRecheck` when it has not already rerun at this branch tip (kept in memory per phase+tip; a daemon restart allows at most one extra rerun). Only a second failure at the same tip opens the decision.
- **AD-9 — The daemon answers what is unambiguous, inside the same budget.** A daemon pass answers an open decision of an autopilot-on plan without an orchestrator when the policy marks exactly one daemon-preferred option allowed: `rerun-check` (test-first, once per tip) and `repeat` (review). It composes the existing service pieces (`AdmitTDDRecheck` + `AnswerTDDDecision`, `AdmitRepeatReviewAbortable` + `AnswerReviewDecision`), records `store.InsertAutopilotAnswer`, and counts against `runcore.AutopilotMaxAnswersPerPhase` (3). `accept`, `tdd-off`, `accept-as-is`, `allow-add-to-scope`, `raise-quality`, doc-conflict, access-error and protected-path stay refused.
- **AD-10 — Spent budgets end in one item.** When a phase has used its answers, or its fix rounds are parked at their bound, the open decision's question is prefixed once with `Autopilot spent its <n> answers on this phase — ` and nothing else is opened for that phase; the merge pass and the follow-up sweep skip a phase with an open decision.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | The constitution lets autopilot land a green phase | `phase-1-constitution-amendment.md` | — |
| 2 | A stopped run says why and keeps its uncommitted work | `phase-2-stopped-run-honest.md` | — |
| 3 | No fix run on a phase that is already merged | `phase-3-no-fix-after-merge.md` | 2 |
| 4 | The daemon can merge a change request through the code host | `phase-4-provider-merge.md` | — |
| 5 | Autopilot merges a phase whose gates are all green | `phase-5-autopilot-merge.md` | 1, 3, 4 |
| 6 | Autopilot opens the follow-up for a phase merged with a failing verdict | `phase-6-auto-follow-up.md` | 3 |
| 7 | A failed test-first check is rerun once before anyone is asked | `phase-7-tdd-rerun-once.md` | — |
| 8 | The daemon answers unambiguous decisions and ends a spent budget in one item | `phase-8-daemon-answers.md` | 7 |
| 9 | Docs, the orchestrator skill and the autopilot policy text | `phase-9-docs-and-skill.md` | 5, 6, 8 |

Critical path: 4 → 5 → 9 (with 1 and 3 feeding 5). Phases 1, 2, 4 and 7 can run in parallel; 3 waits for 2 because both edit `internal/phaserun/service.go`; 8 waits for 7 because both edit `internal/phaserun/tdd_rounds.go`.

## Decisions

- **D-1** (expensive, decided) — Should autopilot merge a phase's PR itself? → Yes, after verify, review, test-first and CI are green (reason: it amends constitution article C-5, a project-wide contract every agent reads, and reverting it later means re-amending and re-teaching the orchestrator skill)
- **D-2** (cheap, decided) — What does autopilot do when a quality gate still fails after the automatic fix rounds? → Keeps fixing, never waives: reruns, fix runs and follow-up phases; `accept`, `tdd-off` and `accept-as-is` stay refused (reason: it is policy code in one file, `internal/phaserun/autopilot.go`, changeable without data or contract migration)

## Risks

- **An unattended merge of wrong work.** Mitigated by AD-7 (all four gates, pending is never green), `--match-head-commit`/`--sha` (the head the gates judged is the head that merges), a held slot or open decision blocking the merge, and the `(auto: merge)` audit line. The operator's autopilot switch still turns it off at the next tick.
- **Plan 001 (phases 9–15) and plan 097 are editing the dashboard; plan 098 edits `internal/phaserun/service.go` and `internal/api/runconflict.go`.** Phases 2 and 3 touch `service.go` around run end and `StartWith`; they merge `origin/main` first and keep their diff to those functions.
- **Parsing the verifier's free text (AD-6) can pick the wrong criteria.** The fallback is every executable criterion, which over-asks rather than under-asks; the follow-up's own verify run judges again.
- **The kept `wip` refs accumulate.** They are cheap refs under `refs/swarmery/wip/`; phase 2 lists them in the log and the run detail. Pruning is in Next waves.
- **A daemon-side answer and an orchestrator answer race on one decision.** Both go through `store` answer functions that refuse an already-decided decision; phase 8 tests the race.
- **Plugin change.** Phase 9 edits `plugins/core/skills/run-plan/resources/daemon-orchestration.md`; it bumps `plugins/core/.claude-plugin/plugin.json` and the marketplace `metadata.version` (C-4).

## Definition of Done

- All nine phases done; `cd tools/swarmery && make build && make test` and `cd tools/swarmery/web && npm test -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}` green; `bash scripts/scan-flavor.sh` clean.
- On an autopilot plan, a phase whose verify, review, test-first and CI are green is merged by the daemon and its doc shows the `(auto: merge)` line; a phase with any of them failing or pending is not merged.
- A run killed by a signal shows "stopped by signal …" and its uncommitted files are in a `refs/swarmery/wip/…` ref.
- The plan-end drift review: the orchestrator hands the reviewer the decisions-and-criteria table (D-1, D-2, SC-1…SC-10) and records its `round: plan` block (see `run-plan`).
- [MANUAL] the operator runs one small plan on autopilot end to end and confirms the daemon merged each phase and asked nothing that was not budget-spent.

## Next waves

- Pruning of `refs/swarmery/wip/*` older than N days, and a dashboard list of kept WIP refs per phase.
- A merged phase whose review is FAIL (verify passed) also gets an automatic follow-up carrying the open review findings.
- The follow-up created by an OnlyPhase autopilot run is started by the same run (today the run ends after its one phase).
- A structured per-criterion verdict from the verifier, replacing AD-6's text parse.

## Constitution check

- C-1 Vendor neutrality — complies: only `tools/swarmery/**`, `specs/`, `CLAUDE.md` and one neutral skill resource under `plugins/core` change; phase 9 runs `scripts/scan-flavor.sh`.
- C-2 Graduation rule — complies: no component added or moved.
- C-3 Template resolution — complies: no templates involved.
- C-4 Plugin semver — complies: phase 9 bumps `plugins/core/.claude-plugin/plugin.json` and the marketplace `metadata.version` with its skill change.
- C-5 Operator gates — deviation, amended by phase 1 (D-1): under autopilot the daemon pushes, opens and merges a phase run branch's change request once all four gates are green. Everything else in C-5 stands, and this plan's own phases land through PRs the operator merges (the amendment applies to the daemon at run time, not to the executors of this plan).
- C-6 Plans in specs/ — complies: this plan lives in `specs/099-autopilot-self-closing/`.

## Artifacts

- `spec.md` — SC-1…SC-10.
- `manifest.json` — the phase DAG.
