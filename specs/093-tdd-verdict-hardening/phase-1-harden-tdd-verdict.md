# Phase 1 — Harden the TDD verdict

**Repo:** swarmery · **Branch:** `feat/tdd-verdict-hardening` (from PR #877 head `3f191167`)
**Depends on:** PR #877 · **Estimate:** M
**Verify:** off · **Review:** off

## In plain words

This phase closes a trust gap in how the system decides whether a piece of work actually followed "write the test first, then make it pass." Right now that decision can be fooled or confused in several ways: a test suite that silently didn't run at all can be mistaken for a passing one, a crashed or mis-set-up test run can be wrongly read as a real failure, stray environment settings can leak into test runs and skew results, and an old pass/fail verdict can stick around even after the code has changed again.

Once this phase is done, the "did this work genuinely follow test-first practice" check becomes trustworthy: it runs only the tests relevant to the specific piece of work, clearly tells apart "tests didn't run" from "tests failed," runs in a clean, controlled environment each time, and always reflects the latest round of work rather than a leftover result from before. That means the team can rely on this verdict as a real signal of quality instead of something that can give a false green light or false alarm.

This phase depends on an already-submitted piece of work (the pull request that first introduced this verdict check) and builds directly on top of it, tightening it up before it's trusted more broadly. It doesn't unblock any separate downstream feature on its own — it's a reliability fix for an existing safeguard.

## Objective

Make the test-first verdict of PR #877 depend on the phase's own tests and on nothing else: targeted
suite commands, "did not run" ≠ red, optional setup, a clean budgeted env, no stale verdicts, and this
repository's own suites configured accordingly. See `README.md` D-1…D-6.

## Design

- `tools/swarmery/internal/tddcheck/tddcheck.go`: `Suite.Setup`; `ExpandCommand(cmd, cwd string, files []string) string`
  expanding argv elements `{files}` / `{dirs}` (quoted with `"` when they contain whitespace);
  `SuiteEnv(base []string) []string` dropping `SWARMERY_*` and adding `CI=1`.
- `tools/swarmery/internal/tddcheck/run.go`: `Request.Env`; `Runner.Exec` default = `ExecCommandEnv(req env)`;
  `runSuites` runs `Setup` then the expanded command per suite; exit 126/127 → `Errored`; red 124 → `Errored`.
  `ExecCommand` start failure → exit 127.
- `tools/swarmery/internal/phaserun/tdd.go`: `trackTDD` also returns the derived grant; the request env is
  `runcore.GrantEnv(tddcheck.SuiteEnv(os.Environ()), grant)`.
- `tools/swarmery/internal/phaserun/service.go` `StartWith`: clear the verdict trio unless `TDDFix`.
- `.claude/project.json`, `overlays/_schema/project.schema.json`, `plugins/core/requirements.json`,
  `tddcheck/dogfood_test.go`, `plugins/core/.claude-plugin/plugin.json` + marketplace version.

## Agent prompt

Work in `/Volumes/Work/swarmery/.claude/worktrees/tdd-hardening` on `feat/tdd-verdict-hardening`. Read
`tools/swarmery/internal/tddcheck/{tddcheck.go,run.go,run_test.go}`, `internal/phaserun/{tdd.go,tdd_test.go}`,
`internal/runcore/testbudget.go` (`GrantEnv`). Commit failing tests first (tests only), then the
implementation. Verify with `cd tools/swarmery && go vet ./... && go test ./internal/tddcheck/... ./internal/phaserun/...`
(unset `SWARMERY_ROUTE_PHASERUN SWARMERY_ROUTE_POLICY`), `make test`, `scripts/check-plugin-requirements.sh`,
`scripts/scan-flavor.sh`. Report: commits, gate output, deviations.

## Acceptance criteria

- [x] A test-only commit with failing tests for D-1…D-5 lands first.
- [x] `{files}` / `{dirs}` expand relative to the suite cwd, drop files missing at the checkout (unit test).
- [x] Exit 127 at red, and at green, gives `error/blocked`, not a red pass / fixable (runner test).
- [x] A failing `setup` gives `error/blocked` naming the setup (runner test).
- [x] `SuiteEnv` drops `SWARMERY_*`, keeps the rest, sets `CI=1`; the phase stage passes a budgeted env (test).
- [x] A plain re-run clears a stamped verdict; a TDD fix round keeps it (test).
- [x] This repo's suites use `{dirs}` / `{files}` + web `setup`; schema and requirements in sync; core 3.40.0.
- [x] `make test`, web `npm test`, `check-plugin-requirements.sh`, `scan-flavor.sh` green.

## Completion Report

**What shipped** (branch `feat/tdd-verdict-hardening`, on PR #877 head `3f191167`, not pushed):

| sha | what |
|---|---|
| `d44f5c27` | tests only, red: `tddcheck/harden_test.go`, `phaserun/tdd_env_test.go`, `tddcheck/dogfood_test.go` expectations |
| `46f297c3` | implementation: `{files}`/`{dirs}`, `setup`, did-not-run → error, `SuiteEnv` + `GrantEnv`, verdict reset, schema/requirements, docs, core 3.40.0 |
| `1d8c8e79` | go suite `timeoutSeconds` 1800 after the live check |

**Verification**
- `go test ./internal/tddcheck/ ./internal/phaserun/` ok; tddcheck coverage 87.4% → 93.3%.
- `make test`: 127 packages ok; `cmd/swarmery` `TestPinSessionNode_LogLine` failed once under parallel load (`node --version: signal: killed`), passes alone and as a whole package.
- `check-plugin-requirements.sh` ✓ (5), `scan-flavor.sh` ✓ clean, `apply-counts.sh --check` exit 0, `check-coverage.sh` 112/112, `validate-agent-refs.sh` 26/0, `scripts/tests/*.test.sh` 56/56 (one failed in a run concurrent with `make test`, green on rerun).
- Live check (throwaway probe, real `Runner` + this repo's `project.json`, parent env carrying `SWARMERY_ROUTE_*`): `3f191167..feat/tdd-verdict-hardening` → red `d44f5c27` go exit 1, tip exit 0 → `pass`; temp worktrees removed.

**Deviations**
- `profile.tdd.workers` is a per-session budget, not a concurrency count; fixed by applying the grant's env rather than resizing `tddGate`.
- go suite bound raised to 1800s: the green `./internal/phaserun` run took ~20 min wall in the live check (135s in a plain run; cause not isolated).

**Deferred**
- `tddGate` still serializes checks daemon-wide and the phase slot is held while waiting.
- Per-test `-run` filtering inside a touched Go package.

**2026-12-08/09 follow-up run — last criterion closed**

This phase's implementation (`d44f5c27`, `46f297c3`, `1d8c8e79`) was already merged to `main`
via PR #878 (part of the #877 merge commit `65cddd4a`) by the time this run started; `swarm/phase-91367`
sits on top of that merge, so acceptance criteria 1–7 were already satisfied and this run's job was
the final gate pass.

Running the Go suite and the web suite in the *same* session at once trips this project's
`swarmery watchdog` worker budget (`SWARMERY_TEST_WORKERS=3`): `go test -p 3 ./...` together with
`npm test -- --maxWorkers=3` totals 6 concurrent workers against a budget of 3, and the watchdog kills
the command (exit 144) with empty output — this is an operator-side session guard, not a test failure.
Running them sequentially stayed inside budget and both went green with no retries:

- `cd tools/swarmery/web && npm test -- --maxWorkers=3`: 202/202 files, 2252/2252 tests, exit 0 — clean,
  no repeat of the earlier `NeedsYou` / `PhaseDetailPanel.answer` order-dependent flake.
- `cd tools/swarmery && go test -timeout 30m -p 3 ./...`: all packages `ok`, exit 0 — clean, no repeat
  of the earlier one-off `TestPinSessionNode_LogLine` kill-under-load.
- `scripts/check-plugin-requirements.sh`: ✓ (5 checked).
- `scripts/scan-flavor.sh`: ✓ clean.

Last acceptance criterion ticked. Satisfies D-1…D-6 (README.md, not present in this worktree) as
already covered by the prior commits; this run adds no new commits (verification-only).

Not re-run this pass: `apply-counts.sh --check`, `check-coverage.sh`, `validate-agent-refs.sh`,
`scripts/tests/*.test.sh` — already green in the prior session's report and out of scope for the
one remaining criterion (`make test` / web `npm test` / `check-plugin-requirements.sh` / `scan-flavor.sh`).
