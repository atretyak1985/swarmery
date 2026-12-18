# Phase 3 — Інсталятор: kickstart після невдалого bootstrap
Status: Done
**Covers:** SC-4, SC-5, SC-6
**Verify:** normal
**Review:** off

Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Branch: `feat/phaserun-followups-3` (від `main`) · Depends on: — · Estimate: 30-90m

## Goal

`swarmery install` більше не лишає демон вимкненим мовчки: коли `launchctl bootstrap` не вдається після всіх спроб, інсталятор підіймає вже зареєстровану службу через `launchctl kickstart -k`, а якщо служби немає — друкує точну команду ручного відновлення.

## Files to Create / Files to Modify

- `internal/installer/installer.go` `bootstrapWithRetry`: після вичерпання спроб — `if s.registered() { kickstart -k; if registered after → success with a note }`; інакше повертати помилку з рядком `launchctl bootstrap <domain> <plist>`.
- `internal/installer/installer_test.go`: дві справи з фейковим `Runner` (bootstrap завжди падає: зареєстрована служба → kickstart викликано і успіх; не зареєстрована → помилка містить команду).

## Implementation Details

1. Не змінювати кількість спроб і backoff.
2. Linux (`systemd`) гілка не змінюється.

## Copy-paste Agent Prompt

```
Repo /Volumes/Work/swarmery, module tools/swarmery. Create branch feat/phaserun-followups-3 from origin/main (git fetch first). Read first: internal/installer/installer.go (Install, bootstrapWithRetry, registered, waitUnregistered), internal/installer/installer_test.go (fake Runner pattern), internal/installer/cmd.go. Then this phase doc.
Tasks: (1) the kickstart fallback and the recovery hint; (2) two table cases in installer_test.go; (3) go test ./internal/installer, make test.
Verify (file-backed, from tools/swarmery): go test ./internal/... -count=1 (the packages you touched, then all); make test; bash /Volumes/Work/swarmery/scripts/scan-flavor.sh.
TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip Status: to In progress. The moment a task's verification passes, edit THIS phase doc at the path the execution contract gave you and flip every Acceptance Criteria checkbox that task satisfies, immediately, never batched. Before your first edit add a kind: posterior forecast block under ## Forecast. When the LAST checkbox is ticked fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).
Report back: files touched, test names, verification output.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `go test ./internal/installer/ -count=1` зелений з двома новими справами (kickstart після невдалого bootstrap; підказка, коли служби немає) (SC-4).
- [x] `make test` зелений (SC-5).

## Notes

- Executor ticks only the lent copy of this doc inside its root; the controller carries the ticks over.

## Forecast

```yaml
kind: prior
written_at: 2026-10-10T09:30:00Z
areas: ["internal/installer"]
files: ["internal/installer/installer.go", "internal/installer/installer_test.go"]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["registered() after bootstrap failure may lag \u2014 poll like waitUnregistered"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-10T13:50:00Z
areas: ["internal/installer"]
files: ["internal/installer/installer.go", "internal/installer/installer_test.go"]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["kickstart -k restarts the still-registered OLD job definition, so plist env changes from this install do not apply until the next successful bootstrap \u2014 must be said in the note", "fake launchd needs a 'stuck' knob (bootout succeeds but the service stays registered) to reach the kickstart branch through Install"]
confidence: 0.85
```

## Completion Report

**Shipped.** `swarmery install` no longer leaves the daemon down without saying so. When every bootstrap attempt fails (5 attempts with 500 ms backoff, unchanged), `bootstrapWithRetry` first checks `registered()`. If the service is still in the domain, it runs `launchctl kickstart -k gui/<uid>/com.swarmery.daemon`, checks `registered()` again and returns success with a note that plist changes apply on the next successful install. If nothing is registered, or the kickstart fails, the error now ends with "the daemon is NOT running; recover manually with:" followed by the exact `launchctl bootstrap gui/<uid> <plist>` command. The Linux/systemd backend is untouched.

**Files / commits** (branch `swarm/phase-36858`, not pushed):
- `e442928b` fix(swarmery): install kickstarts a still-registered service when bootstrap keeps failing
  - `tools/swarmery/internal/installer/installer.go`: `bootstrapWithRetry` gains the kickstart fallback and the recovery hint.
  - `tools/swarmery/internal/installer/installer_test.go`: fake launchd gains a `stuck` knob (bootout reports ok but the job stays registered) and a `kickstart` subcommand. New table test `TestInstallBootstrapExhaustedFallback` has two cases: `registered service is kickstarted` and `no service prints recovery command`.

**Verification** (from `tools/swarmery`):
- `go test ./internal/installer/ -count=1` → `ok ... internal/installer 0.371s`. Both new subtests PASS, and so do all existing installer tests (incl. `TestInstallBootstrapGivesUpAfterMaxAttempts`).
- `make test`, plain: FAIL in `internal/phaserun` (5 model/effort tests) and `internal/toolproc` (`TestProcessExitBecomesFailed`).
  - toolproc passes when re-run alone (load flake).
  - The phaserun failures come from `SWARMERY_ROUTE_PHASERUN=active` and `SWARMERY_ROUTE_POLICY`, which this run inherited from the launching daemon. With them set, complexity routing picks haiku.
- `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY make test` → exit 0, no FAIL lines.
- `bash scripts/scan-flavor.sh` → ✓ clean. `gofmt -l` / `go vet ./internal/installer/` → clean.

**Deviations:** none in scope. The doc said "two cases"; I wrote them as one table test with two subtests, as the prompt asked.

**Where reality diverged:** the code matched the forecast. The only surprise was `make test` failing for an environmental reason: the daemon's routing env leaks into headless phase runs.

**Found (not fixed, out of scope):** the phaserun model/effort tests read `SWARMERY_ROUTE_PHASERUN` from the ambient env without `t.Setenv` isolation. Any `make test` run inside a daemon-launched phase run therefore fails them. Fix: `t.Setenv("SWARMERY_ROUTE_PHASERUN", "")` in those tests, or strip the routing env from executor children.

**Blocked calls:** none. **Delegation cost:** none (no subagents).

**What would have made this cheaper:** the copy-paste prompt could note that `make test` inside a phase run needs the `SWARMERY_ROUTE_*` env cleared. That would have saved one diagnosis round (~4 min of test reruns).
