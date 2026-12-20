# Phase 5 — Autopilot merges a phase whose gates are all green
Status: In progress
**Covers:** SC-6
**Depends on decisions:** D-1
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1, 3, 4 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** xhigh
**Quality:** strict — an unattended merge to the default branch; every refusal path needs a test

## In plain words

Це головна частина плану: демон сам зливає запит на злиття фази, коли план іде на автопілоті. Під час кожного опитування стану запитів він дивиться на кожну фазу з відкритим запитом і зливає лише тоді, коли перевірка, рев'ю і перевірка «спершу тести» пройдені або вимкнені, CI зелений або його немає, запит не чернетка, запуск фази зараз не йде і жодне питання не чекає відповіді. Якщо хоч щось червоне або ще в процесі — він нічого не робить і чекає. Кожне злиття записується рядком у документі фази, щоб оператор бачив, хто і що злив. Оркестратор плану більше не каже «людина зливає» і сам не зливає.

## Goal

The landing poller merges green autopilot phases (SC-6), recorded as an `(auto: merge)` decision, and the orchestrator prompt matches.

## Out of scope

- No merge on a plan whose autopilot switch is off; the manual Merge button stays a link to the host.
- No push or PR opening change: the orchestrator keeps doing that through `POST …/land {action:"pr"}`.
- No waiting for or retrying a failing CI (CI failure keeps today's `return-ci` path).
- No follow-up creation (phase 6), no decision answering (phase 8).
- No docs or plugin skill change (phase 9).
- No schema change, no migration.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/repoprovider/landpoll/automerge.go` — `func (p *Poller) autoMergePass(ctx context.Context) (merged int, err error)` and the pure `func mergeReady(g MergeGate) (ok bool, why string)`.
- Create `tools/swarmery/internal/repoprovider/landpoll/automerge_test.go`.
- Modify `tools/swarmery/internal/repoprovider/landpoll/landpoll.go` — `RunOnce` calls `autoMergePass` after the status reads (so it judges this tick's `ChangeStatus`); a new optional seam `AutoMerge AutoMergeHooks` on `Poller` (nil = pass off) carrying: `AutopilotOn(taskID) bool`, `PhaseGreen(phaseID) (bool, string)`, `RunLive(phaseID) bool`, `RecordMerge(phaseID, taskID int64, sha, prURL string) error`.
- Modify `tools/swarmery/cmd/swarmery/landpoll.go` and `tools/swarmery/internal/api/phase_landing_refresh.go` (`newLandPoller`) — wire `AutoMerge` from the live `*phaserun.Service`.
- Create `tools/swarmery/internal/phaserun/automerge.go` — the `phaserun` side of the hooks: `PhaseGreen` (verify, review and test-first each pass or off — read through `phasegate`, no second rule), `RunLive` (`s.Slots.IsActive(s.slotKey(id))`), `RecordMerge` (`store.InsertAutoDecision` + `wsingest.AppendPhaseDecision` with source `auto: merge`, the same mint-then-write-then-roll-back shape as `autoLand` in `autoland.go`).
- Create `tools/swarmery/internal/phaserun/automerge_test.go`.
- Modify `tools/swarmery/internal/planrun/prompt.go` — `AutopilotNote`: replace "you still never edit code, never merge" with: you never edit code and never merge; on this plan the daemon merges a phase's change request itself once its verify, review, test-first and CI are green — after opening the PR, do not wait for a human: treat the phase as landing and move on; a phase whose PR stays open is waiting on a red or pending gate, not on the operator.
- Modify `tools/swarmery/internal/planrun/prompt_test.go` (or the golden it uses) for the new wording.

## Implementation Details

`MergeGate` (pure input): `AutopilotOn`, `LandingState` (`pr_open`), `PRState`, `Draft`, `CI`, `HeadSHA` (from the PR status, or the run branch tip pushed — whichever the poller already stores; if neither is stored, read `git rev-parse origin/<branch>` through the poller's `Exec` and pass it), `Green`/`GreenWhy` (from `PhaseGreen`), `RunLive`, `OpenDecisions int`. `mergeReady` returns false with a reason for: autopilot off; not `pr_open`; state not `open`; draft; CI `failure` or `pending` (CI `none` and `success` pass); not green; run live; open decision; empty head SHA. Only all-true merges.

`autoMergePass`: select `pr_open` phases of non-archived plans with `plan_autopilot.enabled = 1` (join; read `internal/store/autopilot.go`), at most `DefaultCleanupMax` per tick; build the gate; on ready call `provider.Merge(ctx, t, ref, MergeRequest{HeadSHA, Method: squash})`; on success call `RecordMerge` and log `landpoll: phase %d (task %d) auto-merged %s at %s`, then let the next status read flip it to `merged` as today (do not write `landing_state` here — one writer). On a typed merge error: log once per phase+error (like `logSweepRefusal`), store nothing, try again next tick; `ErrMergeConflict` and `ErrMergeBlocked` also stamp `landing_error` the way a failed status read does, so the phase page shows it.

Read-before-merge race: `RunLive` and the open-decision count are read immediately before the `Merge` call, not at selection time.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase) — phases 1, 3 and 4 of this plan must be in (Provider.Merge, ErrPhaseMerged, the C-5 amendment).
Read first: CLAUDE.md, specs/constitution.md C-5 (the autopilot landing exception), specs/099-autopilot-self-closing/README.md (AD-5, AD-7) and spec.md (SC-6), this doc.
Then read: tools/swarmery/internal/repoprovider/landpoll/landpoll.go (Poller fields 120-180, RunOnce 229, resolve 535, store 577, tickLand 626), landpoll/settle.go (cleanupMerged, the seam pattern), cmd/swarmery/landpoll.go, internal/api/phase_landing_refresh.go newLandPoller, internal/phaserun/autoland.go (the auto decision pattern), internal/phasegate/phasegate.go (Check and its verdict inputs), internal/phasestate/phasestate.go prOpen (~495, how CI none/success already enable the Merge action), internal/store/autopilot.go, internal/planrun/prompt.go AutopilotNote and its tests.
Tasks: the Files and Implementation sections. Tests first, committed alone and failing; tag tests SC-6.
Do NOT: merge when autopilot is off; write landing_state in the merge pass; add any --admin/force flag; let the orchestrator merge; touch plugins/** or docs (phase 9); add a migration.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test -count=1 ./internal/repoprovider/... ./internal/phaserun/... ./internal/planrun/... ./internal/api/... ./cmd/swarmery/...
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 1 (the rule), phase 3 (a merged phase starts no fix run), phase 4 (`Provider.Merge`).

## Acceptance Criteria

- [x] First commit holds only test files, and `cd tools/swarmery && go test ./internal/repoprovider/landpoll -run 'TestMergeReady|TestAutoMergePass'` fails on it
- [x] `go test ./internal/repoprovider/landpoll -run TestMergeReady` passes a table of ≥ 10 cases: the all-green case returns true; each of autopilot off, draft, PR closed, CI failure, CI pending, not green, run live, 1 open decision, empty head SHA returns false with a non-empty reason; CI `none` with everything else green returns true
- [x] `go test ./internal/repoprovider/landpoll -run TestAutoMergePass` passes: with a FakeExec host, one green autopilot phase gets exactly 1 `pr merge` call carrying `--match-head-commit <sha>` and `RecordMerge` is called once; a phase of a plan with autopilot off gets 0 merge calls; a green phase whose `RunLive` turns true between selection and merge gets 0 merge calls; an `ErrMergeConflict` answer stamps `landing_error` and records no decision
- [x] `go test ./internal/phaserun -run TestRecordAutoMerge` passes: the phase doc gains one `## Decisions` line containing `(auto: merge)` and the head SHA, and a failed doc write deletes the minted decision row
- [x] `go test ./internal/phaserun -run TestPhaseGreen` passes: verify pass + review off + TDD pass → green; verify `fail`, verify empty with verify mode on, review FAIL, TDD fail and TDD empty with TDD on → each not green with a reason
- [x] `go test ./internal/planrun -run AutopilotNote` passes and `grep -c "A human merges" tools/swarmery/internal/planrun/prompt.go` prints 0 while `grep -c "the daemon merges" tools/swarmery/internal/planrun/prompt.go` prints ≥ 1
- [ ] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/repoprovider/... ./internal/phaserun/... ./internal/planrun/... ./internal/api/... ./cmd/swarmery/...` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `landpoll.Poller` is built in `cmd/swarmery/landpoll.go:76` and `internal/api/phase_landing_refresh.go:62`; `RunOnce` is called by the daemon ticker and `RefreshOne` by the refresh endpoint; `AutopilotNote` has 1 caller (`internal/planrun/service.go:602`); `phaserun` gains one new exported method set used only by the hooks (sources: rg)
- The refresh endpoint shares the poller: an operator's "refresh" click can trigger a merge on an autopilot plan. Acceptable (the same gates hold) — documented in phase 9.
- The PR head SHA may not be stored today; the executor reads it from `gh pr view --json headRefOid` inside `Status` if needed — that is a provider change, which this phase may make (add `HeadSHA` to `ChangeStatus`), noted in the report.

## Notes

Test globs are not in the guard: this phase creates and edits `_test.go` files (`automerge_test.go`, planrun prompt tests).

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
areas: [tools/swarmery/internal/repoprovider/landpoll, tools/swarmery/internal/phaserun, tools/swarmery/internal/planrun, tools/swarmery/cmd/swarmery, tools/swarmery/internal/api]
files: [tools/swarmery/internal/repoprovider/landpoll/automerge.go, tools/swarmery/internal/repoprovider/landpoll/landpoll.go, tools/swarmery/internal/phaserun/automerge.go, tools/swarmery/internal/planrun/prompt.go, tools/swarmery/cmd/swarmery/landpoll.go, tools/swarmery/internal/api/phase_landing_refresh.go, tools/swarmery/internal/repoprovider/provider.go]
size_band: L
duration_band: 4h-1d
outcome: done
risks: ["the PR head SHA is not stored and Status must learn it", "phasegate's inputs may need a loader usable outside its current callers"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-12-20T20:40:00Z
areas: [tools/swarmery/internal/repoprovider/landpoll, tools/swarmery/internal/phaserun, tools/swarmery/internal/planrun, tools/swarmery/cmd/swarmery, tools/swarmery/internal/api]
files: [tools/swarmery/internal/repoprovider/landpoll/automerge.go, tools/swarmery/internal/repoprovider/landpoll/landpoll.go, tools/swarmery/internal/phaserun/automerge.go, tools/swarmery/internal/planrun/prompt.go, tools/swarmery/cmd/swarmery/landpoll.go, tools/swarmery/internal/api/phase_landing_refresh.go]
size_band: M
duration_band: 1h-4h
outcome: done
risks: ["the frozen tests fix a different seam than the doc (MergeInput/MergeReady exported, a six-method hook with HeadSHA and OpenDecisions, RecordMerge(phaseID, head)) — the code follows the tests", "phasegate.Check deliberately passes a verify FAIL (D5) and ignores the review verdict, so green needs those two on top of Check's holds", "the head the gates judged is the local run-branch tip (no provider change needed); a moved remote head makes the host refuse the pinned merge"]
confidence: 0.7
```

## Completion Report
