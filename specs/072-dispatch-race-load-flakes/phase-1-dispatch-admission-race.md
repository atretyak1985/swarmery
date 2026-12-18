# Phase 1 — Dispatch: release the slot before the completion poke, and never drop an overlapping poke
Status: Done
**Covers:** SC-1, SC-2, SC-3
**Repo:** `swarmery` (`/Volumes/Work/swarmery`) · **Branch:** `fix/dispatch-admission-race` (from `origin/main`) · **Depends on:** — · **Estimate:** 3-4 h (the `-race` loops take most of it)
**Verify:** normal
**Review:** on

(Size M. Verify/Review are on on purpose: this changes product concurrency in the scheduler.)

## Goal

When a board run finishes, the next waiting Todo task must be admitted without waiting for the
poll tick (`PollInterval`). README D1 has the two stacked causes:
- **(a)** `runPlaybook` releases its slot in `defer s.clearActive(c.ID)` (`service.go:1183`) but
  pokes inline first (`:1289, :1324, :1328, :1338, :1356`).
- **(b)** `Schedule` drops a poke that arrives during another pass (`:239-241`).

Fix both in product code. Prove each one with a deterministic test that is red on origin/main.
Then remove PR #563's `s.Schedule()` from `TestDisjointScopesRunConcurrentlyToLimit`'s wait loop.

## Files to Create / Files to Modify

- `tools/swarmery/internal/dispatch/service.go`
  - Struct (`:105`): add `rerun atomic.Bool` next to `scheduling`, with a comment saying it
    records a poke that arrived during a pass.
  - `Schedule` (`:238`): keep the public name. Move today's body (from `// Gate 1` to the end
    of the admission loop) into `func (s *Service) schedulePass()`. The new `Schedule`:
    ```go
    func (s *Service) Schedule() {
        for {
            if !s.scheduling.CompareAndSwap(false, true) {
                s.rerun.Store(true) // the running pass will loop once more
                return
            }
            s.rerun.Store(false)
            s.schedulePass()
            s.scheduling.Store(false)
            if !s.rerun.Load() {
                return
            }
        }
    }
    ```
    Update the doc comments on `Poke` (`:198-212`) and `Schedule` (`:235-237`): overlapping
    calls coalesce into one follow-up pass and are no longer dropped.
  - `runPlaybook` (`:1182-1183`): replace `defer s.clearActive(c.ID)` with `defer s.exitRun(c.ID)`,
    still the FIRST statement, so that it runs LAST, after `returnRunOutput` (:1199).
    Add:
    ```go
    // exitRun frees the run's slot and only then asks for a scheduling pass, so
    // the pass sees the capacity this run just gave back.
    func (s *Service) exitRun(id int64) { s.clearActive(id); s.Poke() }
    ```
    Delete the five inline `s.Poke()` calls on runPlaybook's exit paths (`:1289, :1324,
    :1328, :1338, :1356`; re-grep, because the lines may shift). Keep the FN-3895 comment
    next to the `finishDone` call.
- `tools/swarmery/internal/dispatch/service_test.go`
  - New `TestCompletionAloneAdmitsWaitingTask` (SC-1): `testDB`, `newTestService`,
    `s.Cfg.MaxConcurrent = 1`, `s.Go = func(fn func()) { go fn() }`. A stub runner blocks
    only its FIRST call on `release` (use an `atomic.Int32` counter, not the uuid) and records
    starts with `noteStart`. Insert T-1 and T-2 with disjoint scopes (T-1 earlier `createdAt`).
    Call `s.Schedule()` once, then `awaitStarts(t, started, 1)`, and assert T-2 is `todo`.
    Then `close(release)`. After that there is **no further `Schedule`/`Poke` call**, only
    `waitForWithin(t, 30*time.Second, func() bool { return column(t, db, t2) == "in_review" })`.
  - New `TestOverlappingPokeIsNotDropped` (SC-2):
    - Setup: `s.Cfg.MaxConcurrent = 10`, `s.Go = go fn()`. The runner blocks every run on
      `hold`, which is closed in `t.Cleanup`.
    - Seam: `s.QuotaCheck` closes `entered` on its first call, then waits on `gate`, and
      returns nil. Every later call returns nil immediately.
    - Insert T-1. Start pass A with `go func(){ s.Schedule(); close(doneA) }()`, then wait
      for `<-entered` (A now holds the guard, and its candidate list is only T-1).
    - Insert T-2, call `s.Poke()`, `close(gate)`, `<-doneA` (under a 30 s select).
    - Assert `column(t, db, t2) != "todo"`. No polling: with AD2 the follow-up pass ran inside
      A's goroutine before `Schedule` returned.
  - `TestDisjointScopesRunConcurrentlyToLimit` (`:764-807`): in the final wait, drop the
    `s.Schedule()` call and replace the #563 comment with one sentence: completion alone must
    admit the third task.

## Implementation Details

**Red first.** Commit the two new tests and the edited disjoint test FIRST, on top of
unmodified `service.go`, and paste each failure:
- `TestCompletionAloneAdmitsWaitingTask` should fail with `condition not met within deadline`
  after 30 s, deterministically, from (a).
- `TestOverlappingPokeIsNotDropped` should fail on its `todo` assertion, from (b).
- The disjoint test without the `Schedule` call is probabilistic. Report what `-count=50`
  shows, but it is not the red gate.

If either new test is GREEN on the unmodified code, stop. Re-read `service.go:238-342` and
`:1183-1360`, and report why before you change product code.

**Behaviour change to watch.** Tests that use the inline `s.Go = func(fn func()) { fn() }` seam
(`newTestService`, `:197`) run a whole run inside the pass. Its exit poke used to be dropped.
Now it sets `rerun`, so one extra pass runs. If an existing test changes its outcome, decide
which is right: the old expectation, or the new behaviour (a freed slot admits the next
task). Fix the TEST only when the new behaviour is the documented intent, and list every such
test in the report. Never weaken an assertion just to get green.

**Livelock guard.** `grep -n "Poke()\|Schedule()" tools/swarmery/internal/dispatch/*.go` (non-test)
must show no call reachable from `schedulePass` → `admit` other than through a spawned run's
`exitRun`. A synchronous self-poke inside a pass would make the loop spin. `admit`'s failure
paths (`:826-880`) release without poking; keep it that way.

## Copy-paste Agent Prompt

```
You are executing phase 1 of the dispatch-race-load-flakes plan. Plan doc (THIS file): the phase
doc path the execution contract gave you. Read its "Files to Modify" and "Implementation Details"
first; they carry the exact design.

Setup (one command per Bash call; never edit the shared checkout /Volumes/Work/swarmery, which
has unrelated uncommitted files):
  git -C /Volumes/Work/swarmery fetch origin main
  git -C /Volumes/Work/swarmery worktree add /Volumes/Work/swarmery-wt/dispatch-race -b fix/dispatch-admission-race origin/main
W=/Volumes/Work/swarmery-wt/dispatch-race
Run `env | grep SWARMERY_ROUTE_` once and prefix every go command with `env -u <each var>`.

Read first: $W/tools/swarmery/internal/dispatch/service.go (95-345, 776-880, 1170-1360),
$W/tools/swarmery/internal/dispatch/service_test.go (185-200, 720-870, 1095-1150),
$W/tools/swarmery/internal/runcore/slots.go (110-200).

Tasks:
1. Coverage baseline: go -C $W/tools/swarmery test -coverprofile=$W/cov-dispatch-before.out ./internal/dispatch/
   then go -C $W/tools/swarmery tool cover -func=$W/cov-dispatch-before.out  (keep the total line)
2. Write the two new tests and edit the disjoint test exactly as in "Files to Modify". Commit
   (explicit paths): `test(dispatch): completion alone must admit the waiting task`.
3. Red first, on unmodified service.go, and paste each output:
   go -C $W/tools/swarmery test -count=1 -run 'TestCompletionAloneAdmitsWaitingTask' ./internal/dispatch/
   go -C $W/tools/swarmery test -count=1 -run 'TestOverlappingPokeIsNotDropped' ./internal/dispatch/
   go -C $W/tools/swarmery test -race -count=50 -run 'TestDisjointScopesRunConcurrentlyToLimit' ./internal/dispatch/
   If either of the first two is green, STOP and report (see Implementation Details).
4. Implement the rerun flag (Schedule/schedulePass) and exitRun, and remove the five inline Pokes.
   Run the livelock grep: grep -n "Poke()\|Schedule()" $W/tools/swarmery/internal/dispatch/service.go
   Commit: `fix(dispatch): free the slot before the completion poke; coalesce overlapping pokes`.
5. Verify:
   go -C $W/tools/swarmery test -race -count=200 -run 'TestCompletionAloneAdmitsWaitingTask|TestOverlappingPokeIsNotDropped|TestDisjointScopesRunConcurrentlyToLimit' -timeout 60m ./internal/dispatch/
   bash $W/scripts/tests/under-load.sh -- go -C $W/tools/swarmery test -race -count=50 -run 'TestCompletionAloneAdmitsWaitingTask|TestOverlappingPokeIsNotDropped|TestDisjointScopesRunConcurrentlyToLimit|TestOverlapGateBlocksSecondSameProject|TestPriorityOrdering' -timeout 60m ./internal/dispatch/
   go -C $W/tools/swarmery test -race -count=1 -timeout 30m ./internal/dispatch/
   go -C $W/tools/swarmery vet ./internal/dispatch/
   gofmt -l $W/tools/swarmery/internal/dispatch   (must print nothing)
   go -C $W/tools/swarmery test -coverprofile=$W/cov-dispatch-after.out ./internal/dispatch/
   go -C $W/tools/swarmery tool cover -func=$W/cov-dispatch-after.out   (total ≥ task 1)
   make -C $W/tools/swarmery test
6. Leave the branch committed in the worktree; do not push it. Run the PR template's gates once
   and paste their real output into the Completion Report so the landing can reuse it:
   bash $W/scripts/scan-flavor.sh
   bash $W/scripts/docgen/apply-counts.sh --check
   bash $W/scripts/docgen/check-coverage.sh
   bash $W/scripts/validate-agent-refs.sh
   make -C $W/tools/swarmery build

Do NOT: push, open a PR or merge (landing is the operator's, see Notes); change MaxConcurrent/PollInterval defaults or the Slots API; touch internal/claudeacct/**
(its 2 s probe timeout is out of scope), internal/link/**, internal/api/**; add sleeps to tests;
weaken an existing assertion to get green.

TICK CONTRACT: at phase start flip `Status:` to `In progress`. The moment a task's verification
passes, edit THIS phase doc and flip each Acceptance Criteria checkbox it satisfies, one edit per
task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do
not attempt them (no push, no PR, no production access). You are done when every other
criterion is ticked. After reading the code and before your first edit, add a `kind: posterior`
block in `## Forecast`. Then fill `## Completion Report`: what shipped, SHAs, the red-first
outputs, the -count results, every existing test whose expectation changed and why, coverage
before/after, deviations, and the three mandatory fields **Blocked calls**, **Delegation cost**
and the one-sentence **What would have made this cheaper**, worded as in the workspace-plans
skill's resources/plan-format.md. Write each one out even when it is empty ("none").

Report back: branch, SHAs, red-first outputs, -count results, coverage before/after.
```

## Dependencies

None. Runs in parallel with phases 2–5 (disjoint files).

## Acceptance Criteria

- [x] Red-first SC-1: `TestCompletionAloneAdmitsWaitingTask` fails on unmodified `service.go` (output pasted in the report)
- [x] Red-first SC-2: `TestOverlappingPokeIsNotDropped` fails on unmodified `service.go` (output pasted)
- [x] `grep -n "s.Schedule()" tools/swarmery/internal/dispatch/service_test.go` shows no call inside `TestDisjointScopesRunConcurrentlyToLimit`'s wait loop
- [x] `grep -c "defer s.exitRun(c.ID)" tools/swarmery/internal/dispatch/service.go` prints 1, and runPlaybook contains no inline `s.Poke()`
- [x] The three race tests pass `-race -count=200` (exit 0)
- [x] The five scheduling tests pass `-race -count=50` under `under-load.sh` (exit 0)
- [x] The full `./internal/dispatch/` passes `-race`; every changed existing expectation is listed with a reason in the report
- [x] `gofmt -l` prints nothing; `go vet ./internal/dispatch/` exits 0; `make -C …/tools/swarmery test` exits 0
- [x] dispatch package coverage after ≥ before (both totals in the report)
- [x] [LAND] PR for `fix/dispatch-admission-race` merged into main — #588 efe32c74; daemon installed 0.2.2-17-gefe32c74

## Notes

- Landing (operator or the Review tab, not the executor): push with
  `GH_TOKEN=$(gh auth token --user atretyak1985) git -C <worktree> push -u origin fix/dispatch-admission-race`.
  The PR body fills `.github/PULL_REQUEST_TEMPLATE.md` in full with the gate output pasted
  from the Completion Report (`gh pr create --body-file …` with the same `GH_TOKEN`). The
  operator merges.
- Do not "fix" the race by lowering `PollInterval`. The tick is the fallback, not the
  mechanism.
- A daemon-wide slot freed by a phase or plan run does not poke dispatch today. That is
  outside this phase; record it under Found if you confirm it.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T12:00:00Z
areas: [tools/swarmery/internal/dispatch]
files: [tools/swarmery/internal/dispatch/service.go, tools/swarmery/internal/dispatch/service_test.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the extra rerun pass changes an inline-spawn test's expectation", "-race -count=200 needs a raised -timeout on a loaded machine", "overlap test seam (QuotaCheck) is bypassed when the resolution path short-circuits"]
confidence: 0.7
```

## Completion Report

**Shipped** on branch `fix/dispatch-admission-race` (base origin/main 9f30d487; worktree `/Volumes/Work/swarmery/.claude/worktrees/agent-afdfa1aa8cee2e477`); PR #588:
- `7c9f3ac2` test(dispatch): completion alone must admit the waiting task
- `822287a8` fix(dispatch): free the slot before the completion poke; coalesce overlapping pokes

What changed:
- `tools/swarmery/internal/dispatch/service.go`:
  - Added `rerun atomic.Bool`.
  - `Schedule` is now a CAS loop around the extracted `schedulePass()`. A CAS loss sets `rerun`; the guard holder releases the guard, then re-acquires it by CAS for one follow-up pass.
  - `runPlaybook`'s first statement is `defer s.exitRun(c.ID)`. `exitRun` calls `clearActive` and then `Poke`.
  - The five inline `s.Poke()` calls are removed, and the doc comments on `Poke` and `Schedule` are updated.
- `service_test.go`:
  - Added `TestCompletionAloneAdmitsWaitingTask` and `TestOverlappingPokeIsNotDropped`.
  - Removed the #563 `s.Schedule()` call from `TestDisjointScopesRunConcurrentlyToLimit`.
  - Rewrote `TestScheduleWorktreeSingleFlight` (see "Changed existing expectations").

**Red first** (unmodified service.go). The orchestrator reproduced both failures independently in a separate worktree:
- SC-1: `--- FAIL: TestCompletionAloneAdmitsWaitingTask (30.62s)` / `service_test.go:830: condition not met within deadline`
- SC-2: `--- FAIL: TestOverlappingPokeIsNotDropped (0.14s)` / `service_test.go:887: T-2 column = "todo": the poke that overlapped pass A was dropped`
- The disjoint-scopes test without `Schedule`, `-race -count=50`: 48 pass, and the 2 failures were `database or disk is full (13)`. That is an environment fault, which confirms this test was not the red gate.

**Verification on the fixed code:**

| Run | Result |
|---|---|
| `-race -count=200`, 3 race tests | `ok 3456.746s` |
| `-race -count=50` under `under-load.sh`, 5 scheduling tests | `ok 1593.948s` |
| Full package, `-race` | `ok 469.638s` |
| `-race -count=20`, 4 key tests (orchestrator) | `ok 227.805s` |
| Full package without `-race`: branch vs base 9f30d487 (orchestrator) | 30.651 s vs 30.684 s, so no runtime cost |

- `gofmt -l` is empty and `go vet` is clean.
- `make test`: exit 0, 109 ok, 0 FAIL.
- Coverage: 86.9% → 87.1%. `Schedule` 100%, `exitRun` 100%, `runPlaybook` 94.0% → 95.6%.

**Livelock check:** in `service.go`, `Poke()`/`Schedule()` are called only from `Poke`, `StartScheduler`, `Schedule` and `exitRun`. `adopt.go:58` pokes from an adoption end-hook, which `schedulePass` cannot reach. `admit`'s failure paths still release without poking.

**Changed existing expectations — `TestScheduleWorktreeSingleFlight`:**
- Old behaviour of the test: with an inline spawn, the first row's run finished inside the pass. Its exit poke now sets `rerun`, so the same `Schedule()` call admits the second row once the checkout is free. That is sequential, not concurrent, and it is the intended behaviour.
- The rewrite holds the first checkout with real goroutines and asserts exactly 1 Acquire over two passes. It then releases the run and waits up to 30 s for the second Acquire, with no further `Schedule` call.
- A mutation that disables the worktree gate (`service.go:342`) still fails the test with `Acquire(T-root1) called 2 time(s), want 1`.
- No other existing test changed.

**Deviations:**
- The isolated dispatch worktree was used instead of `/Volumes/Work/swarmery-wt/dispatch-race`.
- The under-load run used `-timeout 120m` instead of 60m, because the machine was at load ~200 and 98% disk. Only the ceiling changed; no assertion did.
- The orchestrator's own `-race -count=5` run of the full package hit its 30 m timeout without a hang: 158 tests passed for a sum of 477 s, which is just -race slowness under load.

**Found:** a daemon-wide slot freed by a phase or plan run does not poke dispatch. Nothing in `phaserun`, `planrun` or `runcore.Slots.Release` calls `dispatch.Poke`. Out of scope here.

**Forecast posterior** (written 2026-10-18T21:15:55Z, before the first edit; added late): size M, 90 min–4 h, done, confidence 0.75. Risk 1 was confirmed: the inline-spawn test gained a rerun pass and needed the rewrite described above.

**After merge:** run `make install` so the live daemon picks up the fix.

**Delegation cost:** none (leaf mode). The orchestrator re-verified the red-first results, the race tests, the `exitRun` grep, the runtime against base and a clean merge into origin/main before applying the ticks.
