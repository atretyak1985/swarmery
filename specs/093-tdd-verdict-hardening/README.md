# TDD verdict hardening (on top of PR #877)

**Started:** 2026-12-08 · **Status:** active

## In plain words

This plan fixes a bug in an automated check that's supposed to enforce "test-first" discipline on code changes in a daemon system. The check is new, and as built, it sometimes wrongly flags correct work as failing — not because the code is actually broken, but because of unrelated setup problems (like tests running without their dependencies installed, or the checking process accidentally inheriting environment settings that interfere with the tests). When that happens, the system wastes two automated attempts trying to "fix" something that was never actually broken.

Once this work is done, the check will only run the specific tests relevant to the change being reviewed (instead of the whole test suite), will correctly distinguish "the test genuinely failed" from "the test couldn't even start running," will let suites do a setup step (like installing dependencies) before testing, and will always reflect the latest run rather than a stale result from before. Projects that don't opt into this check are unaffected.

The work is organized as a single phase, since the changes are tightly coupled pieces of the same check mechanism rather than independent efforts.

Open risks noted: scoping tests at a broader (whole-module) level means an unrelated pre-existing failing test in the same area could still incorrectly block things; the setup step adds real time cost to each check (roughly a minute, done twice); and the configuration format for defining these checks is being extended (though in a way meant to stay backward-compatible).

## Objective

PR #877 (branch `swarm/phase-41853`) adds a deterministic test-first check for daemon phase runs
(`tools/swarmery/internal/tddcheck`, `internal/phaserun/tdd.go`, `tdd_rounds.go`) and turns it on for
this repository (`.claude/project.json` → `tdd.suites`). As shipped, a correct phase in this repo is
held by the check for reasons that have nothing to do with the phase, and then spends two automatic
executor sessions trying to "fix" it. This plan makes the verdict mean what it says, without changing
anything for a project that declares no `tdd.suites`.

## Key decisions (grounded in the PR's code)

- **D-1 Targeted suite commands.** `tdd.suites[].command` gains two argv placeholders, `{files}` and
  `{dirs}`: the red commit's test files of that suite (relative to the suite's `cwd`) and their
  directories as `./dir`. A suite then runs the tests the phase wrote, not the whole repository
  (`tddcheck/run.go` `runSuites`). Files missing at a checkout are dropped from the expansion.
- **D-2 A suite that did not run is not evidence.** Exit 126/127 (the shell's "cannot execute / not
  found" — exactly what `npm test` gives with no `node_modules`) and a command that could not start
  answer `error/blocked`, at red and at green. A timeout at red is `error` too; a timeout at green stays
  `fixable` (existing contract, `TestExecCommandTimeoutSaysSo`). `ExecCommand` reports a start failure
  as 127.
- **D-3 Optional `setup` per suite.** Argv run in the checkout before the command (e.g. `npm ci`).
  Non-zero → `error/blocked` naming the setup, never a red pass.
- **D-4 Suite environment.** The daemon's own `SWARMERY_*` variables are dropped before a suite runs
  (the live plist sets `SWARMERY_ROUTE_PHASERUN` / `SWARMERY_ROUTE_POLICY`, which fail
  `internal/api`'s `TestPhaseRun_OptionalBody_*`), then the `tdd` grant's budget is applied with
  `runcore.GrantEnv` — so `profile.tdd.workers` finally reaches the suite (`GOFLAGS -p`, CPU cap). Before
  this the grant was bookkeeping only (`trackTDD` → `TrackUnpooled`) and the suite ran with the daemon's
  env and full parallelism.
- **D-5 Stale verdict.** `StartWith` clears `tdd_verdict/tdd_detail/tdd_head` for every run except a
  TDD fix round (which must keep the verdict it is fixing), so a verdict always describes the latest run.
- **D-6 Dogfood config.** This repo's suites become `go test -count=1 {dirs}` (cwd `tools/swarmery`)
  and `npm test -- {files}` with `setup: npm ci …` (cwd `tools/swarmery/web`). Schema and
  `plugins/core/requirements.json` gain `setup` and document the placeholders; `core` 3.39.0 → 3.40.0.

Out of scope (recorded, not done): the daemon-wide single TDD gate (`tdd.go` `tddGate`) still serializes
checks and holds the phase slot while it waits; with targeted commands a check is seconds-to-minutes,
so this is a follow-up, not a blocker.

## Phases

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Harden the TDD verdict | `phase-1-harden-tdd-verdict.md` | PR #877 head `3f191167` |

Critical path: phase 1.

## Risks

- `{dirs}` scopes Go to whole touched packages: a pre-existing failing test in the same package still
  blocks green. Mitigated by D-4 (the known env-driven failures disappear); a per-test `-run` filter is
  a follow-up.
- `setup: npm ci` costs ~1 min per checkout (two per check).
- Changes `tdd.suites` schema (additive only, `additionalProperties: false` kept).

## Definition of Done

- All phase-1 criteria ticked; `make test` + web `npm test` green; marketplace gates green.
- Branch `feat/tdd-verdict-hardening` committed locally; push / PR is the operator's call.
