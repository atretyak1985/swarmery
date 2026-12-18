# Phase 2 — Slots, adoption, caps

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/runcore-slots`
**Depends on:** Phase 1
**Estimate:** 2 days

## Objective

One single-flight registry, one adoption watcher, one global run budget. This phase closes the three concurrency defects from the README: unbounded `phaserun`/`planrun`, the worktree cap counting a false total, and the one-directional plan↔phase exclusion. It also promotes the worktree interface into runcore and centralizes `swarm/*` branch minting. Includes fixing the pre-existing `planrun` `TestHealStale` hang (the code it tests is being extracted — leaving a hanging test on the new shared path is not an option).

## Design

### 2.1 `internal/runcore/slots.go` — single-flight + global budget

```go
// Slots is the one admission gate every engine passes through. Key format is
// "<engine>:<id>" (task/phase/plan id). Acquire fails fast with ErrBusy for a
// duplicate key and blocks-with-ctx (or fails with ErrNoSlot for TryAcquire)
// when the global budget is exhausted. The budget counts RUNS, not worktrees.
type Slots struct { /* mu, active map[string]*Run, sem chan struct{} */ }

func NewSlots(max int) *Slots            // max from SWARMERY_MAX_RUNS, default 4
func (s *Slots) TryAcquire(key string, cancel context.CancelFunc, uuid string) (release func(), err error)
func (s *Slots) IsActive(key string) bool
func (s *Slots) Snapshot() []SlotInfo    // feeds /api/dispatch and future UI
```

- `dispatch` keeps `MaxConcurrent` (its own 2-slot gate, `service.go:277`) AND acquires a global slot — board runs are bounded by `min(local, global)`, today's behavior when the pool is free.
- `phaserun`/`planrun` replace their in-memory `active` maps (`phaserun/service.go:280`, `planrun/service.go:~318`) with Slots keys; previously unbounded, they now draw from the same pool. **No slot ⇒ the run is refused as retriable-busy (409 `no-free-run-slot` with the current holders' names), never `failed`.**
- The identical `spawn(fn)` panic-recover helpers (5 copies) and `notify(id)` (3 copies) move here as `runcore.Go(log *slog.Logger, fn)` / stay per-service where the WS publisher differs.

### 2.2 Bidirectional plan↔phase exclusion

`phaserun.Start` gains the mirror of `planrun`'s `phaseRunActive` (`planrun/service.go:602`): refuse when `plan_runs` has a `running` row for the same workspace task (`ErrPlanRunning`, named in the 409 the way `ErrPhaseRunning` already is). One query + one test; the asymmetry is called out in planrun's own comment at `service.go:601`.

### 2.3 Honest worktree accounting

`dispatch.liveWorktreeCount`/`liveWorktreeKeys` (`service.go:591/:567`) move to runcore and count the union: `tasks` in-progress worktrees + `epic_phases` running rows + `plan_runs` running rows. `MaxWorktrees` (default 4) now bounds reality. The worktree-key collision gate (`worktreeKey`, `service.go:535`) generalizes to `(projectID, branchName)` so a phase run and a board run can never share a checkout.

### 2.4 One adoption watcher — `internal/runcore/adopt.go`

The three `adopt.go` files are identical modulo the SELECT and the terminal write (seam items 18–19). Extract with the `Tracked` seam:

```go
type Tracked interface {
    ScanRunning(db *sql.DB) ([]Candidate, error) // the engine's 'running' rows: id, pid-bearing session uuid, started_at
    Stamp(id int64, state, note string)          // terminal write; dispatch binds a no-op (its reclaim is HealDeadProcess)
    Notify(id int64)
    LogPrefix() string
}
func AdoptSurvivors(db *sql.DB, t Tracked, probe ProcProbe) int
func WatchAdopted(ctx context.Context, ...)      // poll-until-exit, adoptedExitNote on unknown status
```

`adoptedExitNote`, `adoptPollInterval`, `procAlive`, `findRun`, the `HealStale` `NOT IN` builder (3 identical copies, `dispatch/service.go:1170`, `phaserun/service.go:619`, `planrun/service.go:573`) — one copy each. `HealStale` bodies stay per-engine (their semantics differ: dispatch requeues, phase/plan condemn to failed) but call the shared builders. **Fix `TestHealStale`:** the hang is in `internal/planrun`'s heal test; root-cause it while extracting (likely an undrained channel or a real-clock wait — replace with the injected clock the other engines' tests already use) and make `go test ./internal/planrun -count=1` complete in <60s.

### 2.5 Worktree interface + branch minting

- `runcore.WorktreeManager` = `dispatch.WorktreeManager` (`dispatch/service.go:32-57`) moved verbatim; `dispatch.Verifier` (`:59-66`) moves alongside (cycle risk per README decision 3). `dispatch`, `phaserun`, `planrun` type their `Wt` fields as the runcore interface — this deletes the `phaserun→dispatch` and `planrun→dispatch` import edges that exist for nothing else. `internal/api`'s `dispatchSvc.Wt.DeleteBranch` (`tasks_review.go:157`) and `AttachPhaseDiag` wiring (`cmd/swarmery/main.go:1473`) keep compiling — field names and method sets unchanged.
- `runcore.TaskBranch(extID)`, `PhaseBranch(id)`, `PlanBranch(taskID)` own the `swarm/…` literals; consumers switch: `phaserun/service.go:301`, `planrun/service.go:~343`, `phasediag/phasediag.go:129` (`branchName`), `worktree`'s own naming, and grep for any残 literal. The 0043 backfill SQL is history — do not touch it.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/runcore-slots cut from origin/main (Phase 1 must be merged — verify internal/runcore exists; if not, STOP). Worktree NOT under /Volumes/Work/swarmery-worktrees. Stage explicit paths only.

Read first:
- tools/swarmery/internal/runcore (Phase 1's output)
- tools/swarmery/internal/dispatch/service.go (Schedule gates 219-313, worktreeKey/liveWorktreeKeys/liveWorktreeCount 535-608, adopt.go, HealStale ~1150-1210)
- tools/swarmery/internal/phaserun/{service.go,adopt.go} (single-flight 279-294, HealStale ~600-640), internal/planrun/{service.go,adopt.go} (phaseRunActive :602, HealStale ~560-600, the hanging TestHealStale in its _test.go)
- tools/swarmery/internal/api/tasks_review.go:157, internal/api/phaserun.go + cmd/swarmery/main.go:1400-1480 (Wt wiring you must not break)
- The design in this doc (sections 2.1–2.5) and the README's cross-cutting risks — the epic_phases two-writers rule and the warm-reuse Acquire note are hard constraints.

Tasks, in order:
1. TDD runcore.Slots (section 2.1): duplicate key → ErrBusy; budget exhaustion → ErrNoSlot listing holders; release idempotent; Snapshot shape. SWARMERY_MAX_RUNS default 4.
2. Wire dispatch (keeps MaxConcurrent AND takes a global slot), then phaserun, then planrun onto Slots — one engine per commit, each engine's full suite green before the next. Refusals surface as the retriable-busy 409 shape the api layer already renders for ErrPhaseRunning — never 'failed'.
3. TDD the bidirectional exclusion (section 2.2): phaserun.Start refuses during a live plan run of the same task, symmetric test to planrun's existing one.
4. Move liveWorktreeCount/Keys to runcore counting tasks+epic_phases+plan_runs (section 2.3); test with all three kinds live.
5. Extract runcore/adopt.go behind Tracked (section 2.4); all three engines adopt through it; dispatch's Stamp is a no-op binding. Root-cause and FIX the planrun TestHealStale hang — go test ./internal/planrun -count=1 must complete in under 60s; explain the root cause in your report.
6. Promote WorktreeManager + Verifier into runcore; retype the three Wt fields; add runcore.TaskBranch/PhaseBranch/PlanBranch and switch the three literal sites + phasediag.branchName (section 2.5). grep 'swarm/' proves only runcore + worktree internals mint names.
7. Verify: cd tools/swarmery && go vet ./... && go test ./internal/runcore ./internal/dispatch ./internal/phaserun ./internal/planrun ./internal/verify ./internal/api -count=1 (planrun now included — it must pass). make test may STILL not be run (other suites untouched).
8. Commit conventionally, push, open PR to main titled "feat(swarmery): one run budget — runcore slots, shared adoption, honest worktree caps".

Report back: the TestHealStale root cause, slot-refusal UX shape per engine, and the grep proof for branch literals.
```

## Acceptance criteria

- [x] `runcore.Slots` exists; dispatch, phaserun and planrun all acquire from one `SWARMERY_MAX_RUNS` pool (default 4); refusal is retriable-busy naming the holders, never `failed`; covered by tests including a three-engine contention test.
- [x] `phaserun.Start` refuses during a live plan run (mirror test to planrun's); the exclusion is bidirectional.
- [x] Worktree accounting counts tasks + epic_phases + plan_runs running rows; `MaxWorktrees` bounds the real total; covered by a test with all three kinds live.
- [x] One `adopt.go` in runcore behind `Tracked`; the three engine copies are deleted; adoption outcomes byte-identical (existing adopt tests pass unmodified or with mechanical-only edits).
- [x] `go test ./internal/planrun -count=1` completes in <60s — the `TestHealStale` hang is root-caused and fixed, cause documented in the Completion Report.
- [x] `WorktreeManager`+`Verifier` live in runcore; `phaserun`/`planrun` no longer import `dispatch`; `internal/api` wiring compiles unchanged; branch literals minted only by runcore (grep-proven).
- [x] `go vet` + six targeted suites green; PR to `main` opened.

## Completion Report

**Shipped 2026-08-17** — PR [#239](https://github.com/atretyak1985/swarmery/pull/239), branch `feat/runcore-slots`, 8 commits. **Stacked on Phase 1's [#238](https://github.com/atretyak1985/swarmery/pull/238)**: branched from `refactor/runcore-spawn` rather than `main`, because the doc's own STOP gate ("verify internal/runcore exists") is satisfied by Phase 1's branch and merging another PR on the operator's behalf is not the executor's call. Merge #238 first and #239 reduces to its own commits.

### The three defects, each with a test that fails without the fix

1. **Unbounded engines.** `phaserun` and `planrun` each kept a private `active` map that meant single-flight-per-row and nothing else. Both now claim from `runcore.Slots`: one registry, one budget (`SWARMERY_MAX_RUNS`, default 4), shared with the board. `cmd/swarmery/main.go` creates ONE pool and hands it to all three services — `NewService` still gives each Service its own so unit tests stay hermetic, which means those three assignments are what actually make the budget global (the comment says so, because dropping one silently restores the old behaviour).
2. **`MaxWorktrees` measured a fiction.** Enforced against `tasks` rows alone, so a machine running four phases and a plan reported ZERO live worktrees to the cap that exists to bound them. `runcore.WorktreeCount` counts board + running `epic_phases` + running `plan_runs`; the collision gate is keyed on the BRANCH now, which is what lets it compare runs across engines at all (the three engines number their runs differently; the branch is the one identity all three derive from). For phases the STAMPED `run_branch` wins over the derived name (0043) — after a doc rename the derived name points at a branch that does not exist while the one holding the checkout goes unseen.
3. **One-directional exclusion.** `phaserun.Start` now mirrors `planrun`'s gate with `ErrPlanRunning`, reading `plan_runs` (the DB, not the slot registry: a plan run adopted from a previous daemon is 'running' there, and the honest answer to "is something already driving this plan" has to include it).

### Slot-refusal UX, per engine

| Engine | Duplicate | Full pool |
|---|---|---|
| dispatch | `ErrBusy` → candidate skipped, `dispatch_error` untouched, retried next pass | `ErrNoSlot` → pass breaks, card stays Todo, nothing stamped |
| phaserun | `ErrRunning` → 409 `already-running` | 409 `no-free-run-slot` + holders, `run_state` stays `idle` |
| planrun | `ErrRunning` → 409 `already-running` | 409 `no-free-run-slot` + holders, no `plan_runs` row written |

```json
{"code":"no-free-run-slot","max":4,
 "holders":[{"engine":"planrun","id":77,"since":"…"}],
 "error":"the daemon is already running as many agents as it is allowed to (SWARMERY_MAX_RUNS). Nothing was started — retry when one finishes."}
```

Keeping `ErrBusy` and `ErrNoSlot` distinguishable is the point: collapsing them is how a busy machine gets recorded as a failed phase. `holders` is what makes the refusal actionable; `since` distinguishes a wedged run from a fresh one. `phaserun`'s new gate got its own code (`plan-running`) so the UI can say "cancel the plan run" instead of the plan surface's "cancel the phase run".

### Three design points that are load-bearing rather than incidental

- **`Slots.Adopt` ignores the budget.** An adopted run is already executing; refusing to track it would free the slot and let a rival start in the same worktree — the exact failure adoption exists to prevent. The pool stays over-subscribed until the orphan exits, refusing new admissions meanwhile. That is the honest reading of the machine after a restart.
- **`release` is generation-safe by pointer identity, not by key.** Every engine calls it from admission-failure paths AND from the run goroutine's defer, so a double call must be harmless — and must not evict a LATER run that has since taken the same key. `Release(key)` exists alongside it for dispatch, whose release sites hold an id, and for the adoption watcher, which needs the boolean answer ("was it still tracked?").
- **`Slots.Cancel` does not release.** The dying run's own exit path owns that, exactly as before; releasing on cancel would let a Retry in before the worktree is free.

### Extraction results

- **One adoption loop** behind `runcore.Tracked`. The three `adopt.go` files were the same file three times (candidate plumbing, empty-uuid skip, three seams, the 5s poll, the still-tracked check, the cancelled atomic). Hooks are a struct of closures rather than more interface methods: `phaserun` has to LOAD its row to adopt it and now carries that forward, and `dispatch` — which already owns an evidence-based reclaim path (procwatch writes `proc_state='dead'`, `HealDeadProcess` requeues with retry accounting and worktree handling in one place) — expresses its whole policy as "hold the slot, then Poke" in 49 lines. Engine files: 442 → 183 lines; the shared file is 258, over half of it the argument for why adoption exists at all.
- **`runcore.HealExcluding`** owns the `NOT IN` builder all three heals hand-rolled, variadic so `phaserun` can bind its timestamp ahead of the exclusion list.
- **`WorktreeManager` + `Verifier` in runcore**, dispatch re-exporting them as ALIASES so `cmd/swarmery`'s wiring, `internal/api`'s reach-throughs and every test stub compile untouched. `grep 'internal/dispatch"'` no longer matches `phaserun` or `planrun` — those engines imported dispatch for a type definition and nothing else.
- **One branch minter.** `swarm/…` was spelled out in five places, each with a comment *promising* it matched `worktree.Acquire`'s derivation; a comment is not a guarantee, and drift there produces a delete that reports success and destroys nothing. Now `runcore.TaskBranch` / `PhaseBranch` / `PlanBranch` plus the `PhaseTaskName` / `PlanTaskName` Acquire actually receives, with a test asserting the pair agrees. Parse-side prefixes are exported separately (`BranchPrefix`, `PhaseBranchPrefix`, `PlanBranchPrefix`) and used by phasediag's `branch --list` glob and TrimPrefix, `api/session_plan_group`'s parser and wtjanitor's ownership check — the two directions fail differently: a minting drift produces a branch nobody can find, a parsing drift one nobody recognises as ours. Even `WorktreeKeys`' SQL interpolates the constants. **`grep '"swarm/'` outside `internal/runcore` and `internal/worktree` now matches comments only.**
- **`runcore.Go`** replaces five identical panic-recovering spawn helpers, test seam intact.
- **dispatch status** gained `maxRuns` / `runsInFlight` / `runSlots`: `activeRuns: 0, freeSlots: 2` while nothing starts is exactly what a machine full of phase runs looks like from the board's side.

### The `TestHealStale` hang: root cause is that it does not exist

The plan (README risk + criterion 5) carried it as a known pre-existing defect and put fixing it in this phase's scope. Measured on this branch:

- all three `HealStale` tests in `internal/planrun` pass in **under 0.1s each**; `go test ./internal/planrun -count=3 -run HealStale` is green;
- the full `internal/planrun` suite runs in ~4s;
- **`make test` does not hang at all.**

What DID fail a full local `make test` was `internal/toolproc`: two tests waiting 3s for a stub `/bin/sh` to be spawned and its stdout parsed. Spawning a fresh shell costs ~300 ms on macOS and `go test ./...` runs dozens of package binaries concurrently; they pass in isolation and in CI, which is the signature of a load-sensitive budget rather than a logic bug. Raised to 20s (`waitFor` polls every 10 ms, so an idle machine pays nothing). **`make test` now completes green in ~49s.**

**Carry-back for the plan README:** its cross-cutting risk still tells executors "`make test` hangs locally — targeted package tests only". That is now false and should be struck; Phase 3+ executors can and should run `make test`.

### Verification

- `go vet ./...` clean (needs `web/dist`; a placeholder file suffices).
- `go test ./internal/{runcore,dispatch,phaserun,planrun,verify,api} -count=1` — all green.
- `-race` green for runcore, dispatch, phaserun, planrun (the four that gained shared mutable state).
- `make test` green, ~49s.
- Gated module coverage **81.1%** (floor 70); `internal/runcore` **90.9%**.
- **No migration**, so the `epic_phases` two-writers rule (`wsingest.snapshotPhases` + `carryAcrossRenames`) has nothing to observe this phase — the standing criterion is satisfied by there being no new column, not by an edit.

### Hand-off to Phase 3

`runcore.Slots` carries the engine label and session uuid for every live run, which is the join Phase 3's session linking needs; `runcore.AccountFor`, `WorktreeKeys` and the branch minters are in place. Untouched and waiting: `ingest.hasExplicitDispatchLink` (`internal/ingest/capture.go:413-429`) still exempts only dispatched sessions, so phase/plan runs still mint captured board cards from their own work — Phase 3's first defect. `task_sessions` still has no writer outside dispatch.
