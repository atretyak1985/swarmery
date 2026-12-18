# Phase 4 — Active mode on both surfaces
Status: Done

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/complexity-routing` · **Depends on:** Phase 2 · **Estimate:** 2–3 h

## Goal

With `SWARMERY_ROUTE_DISPATCH=active` / `SWARMERY_ROUTE_PHASERUN=active`, the
route pick takes its rung in each ladder and reaches the spawn — never above an
explicit choice. The shipped default stays `shadow`; flipping is the operator's
call after reading phase 3's report.

## Files to Create / Files to Modify

Modify:
- `tools/swarmery/internal/dispatch/runner.go` — add `Effort string` to `RunSpec` (`runner.go:14`); argv uses `spec.Effort` when set, else today's `claudeflags.Effort(effortEnv, DefaultEffort)` (`runner.go:200`)
- `tools/swarmery/internal/dispatch/service.go` — model precedence (`service.go:1117-1128`) becomes card → playbook `model:` → **route** → `DefaultModel`; effort: **route** → env → default; `resolvePlaybook` (`service.go:945`) uses `Decision.Playbook` instead of `autoProfile` when active; every stage and every resume/continuation carries the same model+effort
- `tools/swarmery/internal/phaserun/service.go` — `resolveModel` (`:359`) and `resolveEffort` (`:423`) gain a route rung between doc and env
- `tools/swarmery/internal/route/store.go` — record `applied=1` and `won_rung='route'` when the route rung won
- Tests beside each

Create:
- `tools/swarmery/internal/dispatch/route_active_test.go`
- `tools/swarmery/internal/phaserun/route_active_test.go`

## Implementation Details

Ladders after this phase (bold = new rung, only live in `active`):

| Surface | Knob | Ladder, first non-empty wins |
|---|---|---|
| dispatch | model | card `model` → playbook `model:` → **route** → `DefaultModel` |
| dispatch | effort | **route** → `SWARMERY_DISPATCH_EFFORT` → `DefaultEffort` |
| dispatch | playbook | card `playbook` → **route** (else `autoProfile`) |
| phaserun | model | request → doc `**Model:**` → **route** → env → `planning.DefaultModel` |
| phaserun | effort | request → doc `**Effort:**` → **route** → env → `DefaultEffort` |

- **`haiku` is not in `planning.Models`** (`internal/planning/runner.go:93`:
  only opus/sonnet/fable), found in phase 1. So the route rung must NOT go
  through `planning.ResolveModel`: `internal/route` owns an alias → full-ID map
  (`haiku` → `claude-haiku-4-5-20251001`, `sonnet`/`opus` → the same IDs as
  `planning.Models`) and the route rung hands the spawn a full ID. Do not add
  `haiku` to `planning.Models` — that would expose it in the planner's model
  picker. Test: an S-tier pick in phaserun active mode spawns with the full
  haiku ID and no `ErrUnknownModel`. Efforts go through
  `claudeflags.NormalizeEffort`; invalid policy values were already rejected at
  policy load (phase 1).
- The auto-picked playbook is still stamped onto the card (`stampPlaybook`,
  `service.go:1002`) so the board shows what ran.
- `off` must be byte-for-byte today's behaviour: the route rung is skipped and
  `autoProfile` runs. Pin with a test comparing argv under `off` to a golden.
- Resume/continuation: dispatch must persist the effort it spawned with so a
  resumed run does not fall back to the env knob (phaserun already inherits the
  whole spec, `service.go:1081`). If dispatch has no resume path that rebuilds
  `RunSpec`, say so in the Completion Report instead of inventing one.

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery  Branch: feat/complexity-routing (phase 2 in it)
Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/09/27/complexity-routing/plan/

Read first:
- this phase doc (the ladder table is the spec)
- tools/swarmery/internal/dispatch/runner.go 1-210
- tools/swarmery/internal/dispatch/service.go 925-1010 and 1100-1140
- tools/swarmery/internal/phaserun/service.go 355-445, Start ~451-680, continuation ~1075-1095
- tools/swarmery/internal/phaserun/effort_test.go (ladder test idiom to mirror)

Tasks:
1. dispatch RunSpec.Effort + argv; test that a set Effort reaches --effort and an empty one keeps today's knob.
2. dispatch ladders per the table; tests: card model beats route; playbook model beats route; route beats default;
   route effort beats env; card playbook beats route; route never yields review-heavy.
3. phaserun route rung in resolveModel/resolveEffort; tests: request > doc > route > env > default for both.
4. applied/won_rung recorded correctly in active; shadow unchanged (phase 2 tests still green).
5. Golden test: mode=off argv identical to pre-change for a fixed candidate and a fixed phase.

Verify (paste output):
- go -C /Volumes/Work/swarmery/tools/swarmery vet ./internal/dispatch/ ./internal/phaserun/ ./internal/route/
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/ ./internal/route/
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/phaserun/ -run 'Route|Effort|Model|Start|Continu'
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/claudeflags/
(Do NOT run make test: planrun TestHealStale hangs locally, pre-existing.)

TICK CONTRACT: at start flip `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc and flip each Acceptance Criteria box it
satisfies `- [ ]` → `- [x]`, one edit per task, never batched. When the last box is
ticked fill `## Completion Report` (what shipped, commits, verification output,
deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).

Report back: ladder tests list, golden-test result, commit sha. Do not push. Do NOT change the default mode.
```

## Dependencies

Phase 2. Independent of phase 3.

## Acceptance Criteria

- [x] `dispatch.RunSpec` has `Effort` and it reaches `--effort` — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/ -run TestRunSpecEffort` exits 0
- [x] Dispatch ladders match the table in active mode — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/ -run TestRouteActive` exits 0
- [x] Phaserun ladders match the table in active mode — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/phaserun/ -run TestRouteActive` exits 0
- [x] An S-tier `haiku` pick reaches the spawn as the full haiku ID on both surfaces — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/ ./internal/phaserun/ -run TestRouteHaiku` exits 0
- [x] `off` argv is identical to the pre-change golden on both surfaces — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/dispatch/ ./internal/phaserun/ -run TestRouteOffGolden` exits 0
- [x] claudeflags spawn-site tests still pass (argv shape unchanged) — `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/claudeflags/` exits 0
- [x] Default mode is still `shadow` — `grep -n 'ModeShadow' /Volumes/Work/swarmery/tools/swarmery/internal/route/policy.go` shows it as the default return of `ModeFromEnv`

## Notes

`internal/claudeflags/spawnsites_argv_test.go` pins argv per spawn site; if it
needs an update for the new Effort field, update it deliberately and say why.

## Forecast

```yaml
kind: prior
written_at: 2026-09-27T21:00:00Z
areas: [internal/dispatch, internal/phaserun, internal/route, internal/claudeflags]
files: [tools/swarmery/internal/dispatch/runner.go, tools/swarmery/internal/dispatch/service.go, tools/swarmery/internal/phaserun/service.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["spawnsites argv golden needs regenerating", "dispatch resume path rebuilds RunSpec without effort"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-09-27T21:11:10Z
areas: [internal/dispatch, internal/phaserun, internal/route]
files: [tools/swarmery/internal/dispatch/runner.go, tools/swarmery/internal/dispatch/service.go, tools/swarmery/internal/dispatch/route_signals.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/route_signals.go, tools/swarmery/internal/route/policy.go, tools/swarmery/internal/dispatch/route_active_test.go, tools/swarmery/internal/phaserun/route_active_test.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["phase-2 'active records as shadow' tests must be rewritten, not deleted", "applied semantics: dispatch route effort is the top rung so active dispatch rows are always applied=1", "dispatch has no RunSpec-rebuilding resume path; api resume uses its own effort knob (internal/api is phase 3's, untouchable)", "spawnsites argv golden unaffected — dispatch.Start has no -p literal"]
confidence: 0.7
```

## Completion Report

**Shipped** (commit `44f2738d` on worktree branch `worktree-agent-a506fc283cb9500ac`, on top of `eec509c0`): `active` now puts the router's pick on the spawn on both surfaces, per the ladder table. Default mode stays `shadow`.
- `route/policy.go`: `ModelID` + `ModelHaiku` (`haiku` → `claude-haiku-4-5-20251001`, other aliases through `planning.ResolveModel`); `Pick.normalize` validates through the same map, so a policy that loads can run on every tier. `planning.Models` is unchanged.
- `route/store.go`: `Record` refuses rows where `applied`/`won_rung` contradict the mode (a shadow row that is applied or names `route`; `won_rung=route` without applied).
- `dispatch`: `RunSpec.Effort` + `runEffort` (normalised; empty or unusable falls back to `SWARMERY_DISPATCH_EFFORT` → `DefaultEffort`). `routeCard` runs before `resolvePlaybook(c, routePlaybook)`, and the route playbook is still stamped. `stageModel` has a route rung; `stageEffort` is the top rung. Every stage carries the same model and effort.
- `phaserun`: `resolveModel`/`resolveEffort` take a `routed` argument between doc and env; `routePhase` runs after the running/plan-running gates; `modelRung`/`effortRung` mirror the ladders.
- Tests: `dispatch/route_active_test.go`, `phaserun/route_active_test.go`, plus `route` tests for `ModelID` and the consistency guard. The phase-2 test that asserted "active records as shadow" is now `TestRouteRecording_BadPolicySkips` (an unreadable policy writes no row and leaves the spawn at off's values in shadow and active).

**Verification** (worktree path substituted for `/Volumes/Work/swarmery`):
- `go vet ./internal/dispatch/ ./internal/phaserun/ ./internal/route/` → no output (exit 0)
- `go test ./internal/dispatch/ ./internal/route/` → `ok dispatch 26.577s` / `ok route 0.858s`
- `go test ./internal/phaserun/ -run 'Route|Effort|Model|Start|Continu'` → `ok phaserun 25.115s`
- `go test ./internal/claudeflags/` → `ok claudeflags 6.446s`
- `-run TestRunSpecEffort`, `-run TestRouteActive` (both packages), `-run TestRouteHaiku`, `-run TestRouteOffGolden` → all ok
- `grep -n ModeShadow route/policy.go` → lines 43 and 51 are `ModeFromEnv`'s default and invalid-value returns
- `go build ./internal/...` → exit 0. `make test` not run (planrun TestHealStale hangs locally).

**Golden:** the pre-change argv was captured from `eec509c0` before any code edit, using the same fixtures. Dispatch covers a short card (standard, 1 stage) and a long card (plan-first, 2 stages); phaserun covers `startOnce`'s phase. Each check hashes the full argv with SHA-256, prompt included, and also spells out the flag tail. All matched after the change.

**Decisions and deviations:**
- `applied` = ANY route rung won (model, effort or playbook). `won_rung` stays one token and holds the model rung only; the effort rung is not recorded (use `used_effort` vs `pick_effort`). Consequence: dispatch's route effort is the top rung, so **every active dispatch row is applied=1**. On phaserun, applied=0 happens only when the request/doc own both model and effort.
- An unusable model, effort or playbook pick drops only its own rung, with a logged warning. `review-heavy` is refused both in `route.Decide` and in dispatch `activeRungs`.
- `spawnsites_argv_test.go` needed no change: `dispatch.ClaudeRunner.Start` has no `-p` literal, so it is not a scanned site, and the argv shape is unchanged.
- **Resume:** dispatch has no resume path that rebuilds `RunSpec`, so nothing was invented. The operator's composer resume (`internal/api/resume_origin.go`) takes the model from `sessions.model`, which follows the route pick. Its effort comes from `SWARMERY_RESUME_EFFORT` (default high) for every engine, phaserun included; it does not fall back to the dispatch knob. The dispatched effort is persisted in `route_decisions.used_effort`. Phaserun continuations copy the whole spec, pinned by `TestRouteActive_ContinuationKeepsRoutePicks`.

**Where reality diverged:** the forecast held on size and duration. One addition: the `route/store.go` consistency guard, which is cheaper than trusting every caller to keep `applied` honest.

**For phase 5:** check that phase 3's report/settle reads `applied` as "any rung", not "model rung". The README runbook should say that active dispatch rows are always applied=1.

**Blocked calls:** one — a heredoc append to `route/policy_test.go` was refused by the worktree guard ("too complex to verify"); redone with Edit.
**Delegation cost:** none — leaf executor, no subagents.
**What would have made this cheaper:** the phase doc naming the phase-2 tests that assert "active behaves as shadow", so their rewrite was planned instead of discovered.
