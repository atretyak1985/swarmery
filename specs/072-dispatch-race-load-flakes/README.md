# Dispatch admission race and the remaining load-only flakes

**Started:** 2026-10-18 · **Status:** archived

## Objective

Close the follow-ups left by the archived flaky-tests plan
(`swarmery-workspace/swarmery/workspace/archive/2026/10/14/flaky-tests/`):

1. **A product bug in dispatch.** When a board run finishes, a waiting Todo task should be
   admitted straight away. Today it can wait for the next poll tick. Fix it in product code and
   prove it with deterministic tests that fail on the current code. Then remove the test-side
   workaround from PR #563.
2. **Load-only flakes outside the old plan.** These are sysscan, five web files, one shell case,
   and the `internal/api` package running past go test's 10-minute default. Each one gets a
   diagnosed root cause. A longer timeout is allowed only where timing really is the contract,
   and the phase doc must say why.
3. **A final gate.** It covers the bar the old plan waived (SC-9): `make test` passes 3× in a
   row, web passes 10/10 under load, every shell suite is green, and coverage is at least
   84.7%.

Base: `origin/main` 437ac9a1 at planning time. The primary checkout `/Volumes/Work/swarmery`
is on `main` ff76d199 and has unrelated uncommitted files (`site/favicon.svg`, `video/`).
Every executor works in its own worktree under `/Volumes/Work/swarmery-wt/` and never edits
the primary checkout.

## Root causes (from reading origin/main 437ac9a1)

| # | Item | Cause | Where |
|---|------|-------|-------|
| D1 | Dispatch: a finished run does not admit the waiting task | Two defects stack up. **(a) Poke before release:** `runPlaybook` registers `defer s.clearActive(c.ID)` at **service.go:1183**, but every exit path calls `s.Poke()` inline before it returns (**:1289, :1324, :1328, :1338, :1356**). The pass that poke starts still sees the slot held, `activeCount() >= MaxConcurrent` (:296), and it `break`s. Because of (a) alone, the task waits for the next tick **every time** a slot-limited board finishes a run, even with no concurrency. **(b) Dropped overlap:** `Schedule`'s guard `if !s.scheduling.CompareAndSwap(false, true) { return }` (**:239-241**) throws away a poke that arrives during another pass. The comment says "it will observe our writes", but a pass that has already loaded `candidates()` does not see them. | `tools/swarmery/internal/dispatch/service.go:105,213-215,238-242,1183,1289-1356` |
| D2 | `TestDisjointScopesRunConcurrentlyToLimit` workaround | PR #563 calls `s.Schedule()` inside the 30 s wait (`service_test.go:764-807`). That stands in for the poll tick and hides D1. | `tools/swarmery/internal/dispatch/service_test.go:794-806` |
| G1 | sysscan `TestRunSkipsModsPassWhileRescanRuns` | The test checks a lock-skip claim with a wall-clock budget: 3 full `Scan()+Lint()` registry passes (`sysscan.go:278-294`) within **2 s** (`mods_test.go:380`). The 2 s is chained to the 4 s `ValidateTimeout` stall bound (`:346`). Under 16+ burners, each SQLite-backed pass takes ~0.7 s or more. The budget is tight because of how the test was built, not because the product requires it. The fake validator sleeps 30 s (`modscan/testdata/fake-claude:16`). | `tools/swarmery/internal/sysscan/mods_test.go:342-393` |
| W1 | Plans.depsUnmerged / phaseDocModel / phaseRunModel / sessionScope | The first mount of `Plans.tsx` (3986 lines; the app loads it through `lazy()` at `plans/PlansPlace.tsx:31`; each test file mounts it through its own local `PlansAtRoute` helper) under load is waited for with RTL's default **1000 ms** `findBy*`. The failure was `Unable to find role="button" name "Run phase"` at about 1.2 s. The hypothesis is CPU-bound cold render plus the stubbed-fetch waterfall, not a lost state update. Phase 3 must confirm this by measuring before it raises any limit. | e.g. `web/src/pages/Plans.phaseDocModel.test.tsx:143-147`, `Plans.depsUnmerged.test.tsx:181` |
| W2 | `LanguageToggle` `expected 'en' to be 'uk'` | The test clicks, then sleeps a **fixed 50 ms** (`LanguageToggle.test.tsx:19`) before asserting. `setLocale` awaits `activate(locale)`, which loads the uk catalog (`i18n/locale.ts:31`). Under load that takes longer than 50 ms. | `web/src/components/LanguageToggle.test.tsx:14-23` |
| S1 | `accounts-preflight` (i5) `<4s` | The hook's watchdog is `sleep 3; kill -9` (`plugins/accounts-pack/hooks/preflight-account.sh:99`), so the run lasts at least 3 s by design. The test measures it with bash `$SECONDS`, which has integer resolution and changes on wall-clock second boundaries (`accounts-preflight.test.sh:184-189`). The real margin is therefore 0–1 s, and process startup under load uses it up. The contract is "the 3 s watchdog cuts a 30 s hang". | `scripts/tests/accounts-preflight.test.sh:184-189` |
| A1 | `internal/api` exceeds 10 m | The package has 189 test files and **1 `t.Parallel()`**, so everything runs serially. It takes ~4 min on a quiet machine and 779 s alone under load. Neither `make test` (`Makefile:152-154`) nor CI (`swarmery-ci.yml:75`) passes `-timeout`, so they inherit go test's 10 m default. Phase 5 decides the remedy from measured per-test durations. | `tools/swarmery/Makefile:152-154`, `.github/workflows/swarmery-ci.yml:75` |

## Architecture decisions

- **AD1 — dispatch releases the slot before the completion poke, on every exit path, in one
  place.** `runPlaybook` registers ONE deferred exit as its first statement:
  `defer s.exitRun(c.ID)`. `exitRun` calls `s.clearActive(id)` and then `s.Poke()`. The five
  inline `s.Poke()` calls on the exit paths are removed. Defers run LIFO, so `exitRun` runs
  after `returnRunOutput` (:1199), and output return keeps its current order. `Slots.Release` is
  idempotent (`runcore/slots.go:187-196`). The early-start-failure paths in `admit`
  (:834-874) already release without poking and stay unchanged.
- **AD2 — an overlapping poke sets a rerun flag instead of being dropped.** Add
  `rerun atomic.Bool` next to `scheduling` (:105). In `Schedule`, a CAS loss does
  `s.rerun.Store(true); return`. The pass that holds the guard loops: it runs `schedulePass()`
  (today's body, extracted), releases the guard, and if `s.rerun.Swap(false)` returned true it
  re-acquires the guard and runs again. Re-acquire with CAS rather than looping while still
  holding the guard. That closes the window where a poke lands between the flag check and
  `Store(false)`. AD1 and AD2 are both needed. AD1 fixes the self-held slot. AD2 fixes two runs
  finishing together, and a task inserted while a pass is running.
- **AD3 — red-first through existing seams, no sleeps.** Two new tests:
  - `TestCompletionAloneAdmitsWaitingTask`: `MaxConcurrent=1`, two tasks, real goroutines, a
    blocking stub runner, and **no** `Schedule` call after the first. On the current code it is
    deterministically red, from (a).
  - `TestOverlappingPokeIsNotDropped`: a `QuotaCheck` seam (`service.go:98`, called in
    `admit` :798) blocks pass A. A second task is inserted, then `s.Poke()` is called while A
    holds the guard, then A is released. On the current code it is deterministically red, from
    (b).

  The `s.Schedule()` in `TestDisjointScopesRunConcurrentlyToLimit`'s wait loop is removed,
  along with its comment.
- **AD4 — a timing knob only where the contract is "eventually".** sysscan: keep the
  discrimination, but scale it. `ValidateTimeout` 4 s → 25 s and the progress deadline 2 s →
  15 s. A held lock still stalls past the deadline, while a correct loop makes 3 passes well
  inside it. Red-first: a temporarily reverted `scanModsIfIdle` still fails. Web W1: only if
  phase 3's measurement shows pure render cost, set one global
  `configure({ asyncUtilTimeout: 5000 })` in `web/src/test/setup.ts` and raise
  `testTimeout` to 15000 in `vitest.config.ts`, rather than editing timeouts call by call. W2:
  replace the 50 ms sleep with `await waitFor(...)` on the locale. S1: the bound becomes
  `< 10` s, which still separates the 3 s watchdog from the 30 s hang. Prove that with a
  watchdog-disabled scratch copy of the hook.
- **AD5 — `internal/api`: an explicit `-timeout`, then fix the measured outliers.** Add
  `-timeout 30m` to `make test` and to the CI `go test` line. The 10 m default is not a
  contract, and the package passes alone at 30 m. Then use `go test -json` per-test elapsed to
  fix any test over 5 s whose time is a sleep or poll, not real work. Adding `t.Parallel()` and
  splitting the package are rejected unless the measurement shows a parallel-safe cluster
  taking more than 40% of the runtime. The package uses `t.Setenv` and swaps package vars,
  which both conflict with `t.Parallel()`.
- **AD6 — shell suites get a file-backed runner.** Add `scripts/tests/run-suites.sh`. It
  discovers `scripts/tests/*.test.sh` the way `ci.yml:50-56` does, runs each with bash, and
  prints `run-suites: N passed, M failed`. Phase 6 uses it, and CI is not changed. It is not
  named `*.test.sh`, for the same reason `under-load.sh` is not.

## Phase sequencing

| # | Phase | Doc | Depends on | Branch | Parallel group |
|---|-------|-----|------------|--------|----------------|
| 1 | Dispatch: release slot before poke + rerun flag | `phase-1-dispatch-admission-race.md` | — | `fix/dispatch-admission-race` | A |
| 2 | Go sysscan: progress-vs-stall bounds | `phase-2-sysscan-rescan-flake.md` | — | `fix/flaky-sysscan-rescan` | A |
| 3 | Web: Plans cold-mount waits + LanguageToggle | `phase-3-web-load-flakes.md` | — | `fix/flaky-web-load` | A |
| 4 | Shell: accounts-preflight i5 + suite runner | `phase-4-shell-preflight-timing.md` | — | `fix/flaky-accounts-preflight` | A |
| 5 | Go api: package timeout from measured durations | `phase-5-api-package-duration.md` | — | `fix/api-test-duration` | A |
| 6 | Final gate | `phase-6-final-gate.md` | 1, 2, 3, 4, 5 | none (runs on landed `origin/main`) | — |

Critical path: phase 1 (largest, needs `-race` loops) → phase 6. Phases 1–5 touch disjoint
files: `internal/dispatch/**` | `internal/sysscan/mods_test.go` | `web/src/**` +
`web/vitest.config.ts` | `scripts/tests/**` | `Makefile` + `swarmery-ci.yml` +
`internal/api/*_test.go`. All five branch from `origin/main` and run in parallel.

## Out of bounds

- The production 2 s git-probe timeout in `internal/claudeacct/gittracked.go` (misroute risk),
  and CodeQL.
- `plugins/swarmery-link/**`, `tools/swarmery/internal/link/**`: concurrent work.
- Never run `npx prettier` in `web/`. The formatter is biome (`npx biome format --write <file>`).

## Risks

1. **AD2's loop hides a livelock.** A pass that pokes itself, for example through an admit
   failure that calls Poke, would spin forever. Mitigation: phase 1 checks that no code path
   reachable from `schedulePass` calls `Poke`/`Schedule` synchronously (grep in the prompt),
   and the race test runs `-race -count=200`.
2. **W1 is not just render time.** If the measurement shows `Run phase` never renders in some
   runs (a lost update, a fetch that never resolves), a higher timeout would hide a real bug.
   Phase 3 stops at diagnosis in that case and reports.
3. **The load machine decides the gate.** The old gate failed because of three concurrent
   `internal/api` suites from other agents, not because of any one test. Phase 6 records the
   load average and reruns once on a quiet window before it routes any failure back.
4. **Shared checkout and daemon env.** Use `git -C <worktree>` and stage explicit paths.
   Prefix every Go run with `env -u` for each `SWARMERY_ROUTE_*` variable
   (`env | grep SWARMERY_ROUTE_`).
5. **The executor's worktree is eaten.** wtjanitor deletes stale worktrees. Commit immediately
   after each green step.

### Pre-mortem: the three likeliest ways this plan fails

1. **Phase 1 turns tests green by weakening them.** The rerun pass changes the outcome of an
   inline-spawn test, and the executor relaxes the assertion. Countermeasures: phase 1 requires
   every changed expectation to be listed with a reason, Review is `on`, and Verify is `normal`.
2. **Phase 3 hides a real web bug behind a bigger timeout.** Countermeasure: the global
   `asyncUtilTimeout` is conditional on a measured cold-mount distribution, with a hard STOP if
   any mount never completes.
3. **Phase 6 is decided by machine load again.** Countermeasures: phase 5's explicit
   `-timeout 30m`, the gate's load rule (rerun once in a quieter window above 2× ncpu), and the
   rule that phase 6 does not start until all five phases have landed.

## Definition of Done

- Every SC in `spec.md` is ticked. Phases 1–5 are merged into `main` (`[LAND]`, the
  operator's merge).
- Phase 6:
  - `make -C tools/swarmery test` exits 0 three times in a row.
  - Web `repeat-vitest: 10/10 green` under `under-load.sh`.
  - `run-suites.sh` reports 0 failed.
  - Gated coverage is at least 84.7%.
  - `plan/SUMMARY.md` is written.
