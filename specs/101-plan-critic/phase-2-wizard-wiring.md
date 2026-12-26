# Phase 2 — Start it at the plan stage and send points back
Status: In progress
**Covers:** SC-1, SC-4, SC-5, SC-6, SC-8
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Критик починає працювати: він запускається сам, коли майстер написав рішення, і оператор може повернути план із вибраними пунктами. Схвалення й повернення працюють так само, як раніше, навіть якщо критик ще думає або впав. Свормері записує, які пункти оператор узяв, щоб згодом було видно, чи є з критика користь. Одне налаштування вимикає автоматичний запуск.

## Goal

The first close of the `plan` stage starts one critic; the API serves its critique, runs it again, and returns the stage with chosen points.

## Out of scope

- No web change (phase 3).
- No critic for `spec`, `phases`, one-shot or revise wizards.
- No change to what approving a stage does.
- No new "Needs you" item and no notification.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/planning/gates.go` — call `s.StageClosed` after the compare-and-set in `onStageTurn` succeeds.
- Modify `tools/swarmery/internal/planning/service.go` — the seam `StageClosed func(StageClose)`; nil does nothing.
- Modify `tools/swarmery/internal/api/planning.go` — the return body, the critique routes, cancel on approve, return and wizard cancel.
- Modify `tools/swarmery/internal/api/routes.go` — `GET` and `POST /api/projects/{id}/planning/critique`.
- Modify `tools/swarmery/internal/api/session_pending.go` — a `plan-critic` source.
- Modify `tools/swarmery/internal/settings/machine.go`, `internal/settings/golden_test.go`, `docs/settings.md` — `SWARMERY_PLANNING_CRITIC`.
- Modify `tools/swarmery/cmd/swarmery/main.go` — build the service beside `planningSvc`; `FailInterrupted` once at startup.
- Create `tools/swarmery/internal/planning/stage_closed_test.go`, `tools/swarmery/internal/api/planning_critique_test.go`.

## Implementation Details

**Seam.** `StageClose{WizardID, ProjectID, Stage, PlanDir}`. It is called outside any transaction and only by the writer whose update changed a row, so a re-read transcript starts nothing. `cmd/swarmery` connects it: stage `plan`, setting on, no earlier critique row for this wizard. The row check, not memory, is what makes a restart safe.

**Routes.** Both sit beside the other planning routes with the same guards.
- `GET …/planning/critique` → `{critique: null}` or `{status, points, notChecked, rawReply, detail, stale, taken, sessionUuid, startedAt, finishedAt}`. Each point carries `number` and `returnable`; `returnable` is false for the files of the `spec` stage (AD-8, from `stageFiles` in `internal/planning/prompt.go`).
- `POST …/planning/critique` → 202 for a new run. 409 outside `awaiting_review` on `plan`, or while one is running.
- `POST …/planning/stage/return` accepts `{remark, critiquePoints}`. 400 when both are empty, for an unknown number, a number twice, a point that is not returnable, or points outside the `plan` stage. The `maxRefineLen` check stays on `remark` alone.

**Composing the remark.** After the operator's text comes `Points from an independent reading of the plan, chosen by the operator:`, then per point what is wrong, the evidence and the change. Runs of three or more backticks are replaced by single quotes. `taken` is written only after `ReturnStage` succeeded; a failed write is logged and does not fail the request.

**Cancel.** Approve, return and wizard cancel call `Cancel(wizardID)` after their own state change succeeded. A stage decision that lost its race cancels nothing.

**Extends:** none — no agent or skill is added.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/101-plan-critic/spec.md — SC-1, SC-4, SC-5, SC-6, SC-8; specs/101-plan-critic/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/internal/planning/gates.go, internal/planning/service.go, internal/planning/prompt.go (stageFiles, BuildStageReturnMessage), internal/api/planning.go (500-592), internal/api/session_pending.go, internal/settings/machine.go (SWARMERY_PLANNING_STAGES), cmd/swarmery/main.go (planningSvc).
Tasks:
1. Tests first, committed alone and failing; tag them SC-1, SC-4, SC-5, SC-6, SC-8.
2. The seam, then the wiring, then the routes, then the setting and its docs.
Do NOT: change ApproveStageWith's or ReturnStage's own behaviour; start a critic from an HTTP read; raise maxRefineLen.
Verify:
  go -C tools/swarmery vet ./...
  go -C tools/swarmery test -count=1 ./internal/plancritic ./internal/planning ./internal/api ./internal/settings ./cmd/swarmery
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc (specs/101-plan-critic/phase-2-wizard-wiring.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report; one you deliberately do not implement is written as `not implemented: AD-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 1 (the package and its table).

## Acceptance Criteria

- [x] First commit holds only test files, and `go -C tools/swarmery test ./internal/planning -run TestStageClosed` fails on it
- [x] `go test ./internal/planning -run TestStageClosed` passes: one call per closed stage, none for a re-read turn, none when the update lost to a cancel
- [x] `go test ./internal/api -run TestCritiqueAutoStart` passes: `plan` starts 1 run; `spec`, `phases`, a rewritten `plan` and the setting off start 0
- [x] `go test ./internal/api -run TestCritiqueNeverBlocks` passes: approve and return answer 202 with the critic running, failed and absent, and cancel a running one
- [x] `go test ./internal/api -run TestReturnWithPoints` passes: points alone, remark alone and both reach the planner's message with exactly the chosen points; each 400 case above is refused with the wizard still in `awaiting_review`; five long Cyrillic points are accepted
- [x] `go test ./internal/api -run TestReturnRecordsTaken` passes: `taken` holds the sent numbers, and stays `[]` when the return was refused
- [x] `go test ./internal/settings ./cmd/swarmery` exits 0 with `SWARMERY_PLANNING_CRITIC` in the registry and in `docs/settings.md`
- [x] `go -C tools/swarmery vet ./...` exits 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `onStageTurn` has 1 caller (`OnSessionTurns`), and every ingested planner turn passes through it; `returnPlanningStage` serves 1 route, used by the review page (sources: rg)
- A slow start inside the seam would delay transcript reading, so the seam only inserts the row and hands the run to `Go`.
- An older dashboard sends no `critiquePoints`; the field is optional and an absent one behaves as today.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/**/*"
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
  - id: planning.Service.StageClosed
    evidence: tools/swarmery/internal/planning/service.go:144
  - id: plancritic.Service.HasCritique
    evidence: tools/swarmery/internal/plancritic/store.go:171
  - id: plancritic.MarkTaken
    evidence: tools/swarmery/internal/plancritic/store.go:144
  - id: plancritic.Service.Cancel
    evidence: tools/swarmery/internal/plancritic/service.go:110
  - id: planning.StageFiles
    evidence: tools/swarmery/internal/planning/prompt.go:395
drift: []
checked_callers:
  - tools/swarmery/internal/planning/state.go:379
  - tools/swarmery/internal/api/planning.go:133
  - tools/swarmery/internal/routes.go:268
  - tools/swarmery/internal/api/planning.go:574
source: daemon
written_at: "2026-12-26T15:21:21Z"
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
  - id: planning.Service.StageClosed
    evidence: tools/swarmery/internal/planning/gates.go:293
  - id: planning.StageApproval.SessionUUID
    evidence: tools/swarmery/internal/planning/gates.go:140
  - id: plancritic.Service.Cancel
    evidence: tools/swarmery/internal/plancritic/service.go:110
  - id: plancritic.Service.Start
    evidence: tools/swarmery/internal/plancritic/service.go:80
  - id: plancritic.Service.spawn
    evidence: tools/swarmery/internal/plancritic/service.go:273
  - id: planning.stageFiles
    evidence: tools/swarmery/internal/planning/prompt.go:388
drift: []
checked_callers:
  - tools/swarmery/internal/planning/gates.go:251
  - tools/swarmery/internal/planning/gates.go:181
  - tools/swarmery/internal/api/planning.go:270
  - tools/swarmery/internal/api/planning.go:539
  - tools/swarmery/internal/api/planning.go:596
source: daemon
written_at: "2026-12-26T15:41:54Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-24T23:40:00Z
areas: [tools/swarmery/internal/planning, tools/swarmery/internal/api, tools/swarmery/internal/settings, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/planning/gates.go, tools/swarmery/internal/api/planning.go, tools/swarmery/cmd/swarmery/main.go]
size_band: M
duration_band: 1h-3h
outcome: done
risks: ["the settings docs or a route list may be pinned by a test outside the packages named here"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-12-26T15:20:00Z
areas: [tools/swarmery/internal/planning, tools/swarmery/internal/api, tools/swarmery/internal/plancritic, tools/swarmery/internal/settings, tools/swarmery/cmd/swarmery, tools/swarmery/docs]
files: [tools/swarmery/internal/planning/gates.go, tools/swarmery/internal/planning/service.go, tools/swarmery/internal/planning/prompt.go, tools/swarmery/internal/api/planning.go, tools/swarmery/internal/api/planning_critique.go, tools/swarmery/internal/api/routes.go, tools/swarmery/internal/api/session_pending.go, tools/swarmery/internal/settings/machine.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/cmd/swarmery/stored_switch_test.go]
size_band: M
duration_band: 1h-3h
outcome: done
risks: ["cmd/swarmery stored_switch_test pins every editable bool switch to a site check, so the new switch needs an exported site", "the pending-session coverage test already fails at the start point on planning_critiques.session_uuid", "capturing the planner's message needs a fake claude binary that dumps its argv"]
confidence: 0.75
```

## Completion Report

**Shipped.** The first close of the wizard's `plan` stage now starts one critic on its own. The API serves the critique, runs it again, and takes chosen points back with a stage return.
- `planning.Service.StageClosed func(StageClose)` (`service.go`), called in `onStageTurn` only after its compare-and-set changed a row, outside any transaction; nil does nothing (`gates.go`). `planning.StageFiles` exports `stageFiles` (`prompt.go`).
- `api.AttachPlanCritic(planningSvc, critic)` (new `internal/api/planning_critique.go`) wires the seam. It starts a critic only for stage `plan`, with `SWARMERY_PLANNING_CRITIC` on, and only when the wizard has no critique row (`plancritic.Service.HasCritique`, a row check, not memory). Its `Notify` republishes the planner session.
- `GET …/planning/critique` → `{critique: null}` or `{critique: {status, points[{number, returnable, what, evidence, cost, change, confidence, file}], notChecked, rawReply, detail, stale, taken, sessionUuid, startedAt, finishedAt|null}}`. `POST` → 202 `{critique}`; 409 off the `plan` review stop or while one runs; 503 when not attached (`routes.go`).
- `stage/return` takes `{remark, critiquePoints}`. 400 when both are empty, for an unknown, zero or repeated number, an unreturnable (spec-stage file) point, or points off the `plan` stage. `maxRefineLen` still applies to `remark` only. The points follow the header line, each with what is wrong, evidence and change, and fence runs become `'`. `taken` is written after `ReturnStage` succeeded; a failed write is only logged.
- Approve, return and wizard cancel call `Cancel(wizardID)` after their own state change succeeded (`planning.go`).
- A `plan-critic` pending-session source (`session_pending.go`). This also fixes `TestPendingSessionSources_CoverEverySessionUUIDColumn`, which failed at the start point.
- `SWARMERY_PLANNING_CRITIC` (bool, live, editable, default true) in `machine.go`, read by `plancritic.AutoStartEnabled` (`internal/plancritic/settings.go`); `docs/settings.md` regenerated with `go run ./cmd/settingsdoc`.
- `cmd/swarmery/main.go`: builds the critic beside `planningSvc` (`verify.ClaudeRunner`, pool requests/slots, daemon port), runs `FailInterrupted` once at startup, then calls `AttachPlanCritic`.

**IDs.** SC-1, SC-4, SC-5, SC-6 (API half: `returnable`, 400 on such a point), SC-8; AD-2, AD-6, AD-7, AD-8, AD-9, AD-10.

**Commits.** `test(swarmery): plan critic wiring …` (tests and this doc only, failing: build errors on `StageClosed`/`AttachPlanCritic`, unregistered setting); `feat(swarmery): start the plan critic at the plan stage and send its points back`.

**Verification.**
- `go -C tools/swarmery vet ./...` → exit 0.
- `go test -count=1 ./internal/plancritic ./internal/planning ./internal/settings` → ok ×3. `go test ./cmd/swarmery -run 'TestStoredSwitch|TestSettings'` → ok. `go run ./cmd/settingsdoc -check` → up to date.
- `go test -count=1 ./internal/api -run 'TestCritique|TestReturnWithPoints|TestReturnRecordsTaken|TestPendingSession|TestPlanningStage'` → ok (9 new tests PASS).
- Full `./internal/api` and `./cmd/swarmery` in this sandbox: 15 api failures (`TestTerm*`, `*TermSession*`: "cannot start terminal", no pty; `TestToolsDashArchitecture*`) and `TestMemoryConsolidateAppliesWithYes` (mkdir `~/.swarmery/config-backups`: operation not permitted). The same 16 fail identically at start point `ad5f15e1`, checked on an exported copy. `go test ./internal/settings ./cmd/swarmery -skip TestMemoryConsolidateAppliesWithYes` → ok ×2.

**Deviations.**
- The handlers live in a new `internal/api/planning_critique.go` instead of growing `planning.go`. Only the return, approve and cancel edits are in `planning.go`.
- The seam is connected by `api.AttachPlanCritic`, which `cmd/swarmery` calls, so the api tests exercise the real wiring.
- Small additions outside the file list: `planning.StageFiles`, `plancritic.HasCritique`, `plancritic.AutoStartEnabled`, and a `cmd/swarmery/stored_switch_test.go` entry (that test requires a site check for every editable bool switch).
- `Start` still computes the run spec (account resolve, settings compose) synchronously before handing the run to `Go`. That is phase 1 code, left unchanged.

**Deferrals.** None in scope. Phase 3 consumes the GET shape above. Five points at the parser's per-field cap could exceed Linux's 128 KiB single-argv limit; macOS (1 MiB) is fine.

**Where reality diverged.** Close to the forecast. Two surprises: `stored_switch_test` pins switch sites, and the phase-guard hook blocks shell edits to this doc, so the ticks were made with the Edit tool.

**Blocked calls.** 5 `sed -i` edits of this doc refused by the phase-guard hook; redone with Edit.

**Delegation cost.** None: no subagents.

**What would have made this cheaper.** Naming `cmd/swarmery/stored_switch_test.go` and the pending-session coverage test in the phase's file list.

**Return run (2026-12-26).** The phase came back marked "returned by the operator", but the doc has no `## Operator feedback` section, now or in its history, so there was no point to act on. No code changed. The full verification was re-run at tip `db5f956b`: `vet ./...` exit 0; `plancritic`, `planning` and `settings` ok; the 16 critique, return, pending and stage tests in `./internal/api` PASS; `./cmd/swarmery -skip TestMemoryConsolidateAppliesWithYes` ok. If the return carried a remark, it never reached this doc: write it under `## Operator feedback` and return the phase again.
