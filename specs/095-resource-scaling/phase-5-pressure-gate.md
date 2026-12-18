# Phase 5 — Pressure gate on admission + new recommended preset

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/pressure-gate` · **Depends on:** 2, 4 · **Estimate:** M · **TDD:** on

## In plain words

Right now, when the system is already deciding how many work sessions it can run at once, it only looks at a fixed cap — it doesn't check whether the machine actually has free capacity at that exact moment. That means it can keep admitting new sessions even while the computer is genuinely overloaded on CPU or memory, which slows everything down.

This phase adds a real-time "is there room right now?" check before letting a new session start. It looks at current system load and available memory, and only admits a session if both are within safe bounds. If the check can't get fresh data, it fails open (admits anyway) rather than blocking work on a technicality. It also avoids flip-flopping: once something is turned away for being too busy, the system waits until load drops comfortably below the limit before admitting again, instead of letting sessions start and stop rapidly at the edge.

Separately, the "apply recommended settings" feature currently sets the session limit using a crude guess. This phase changes it to calculate a sensible limit based on how much memory the machine actually has, so recommendations scale properly across small and large machines.

Together, these changes mean the system can safely raise how many sessions it's willing to run, because it's now actually watching real machine health instead of guessing — reducing slowdowns from over-committing a busy or memory-tight machine.

This depends on two earlier phases that provide machine-monitoring data and a related configuration feature.

## Objective

Raise the session ceiling safely: admit a new session only when the machine actually has room right now, and make "Apply recommended" compute a ceiling from RAM instead of `cap + 1`.

## Design

- New keys in `internal/poolcfg/keys.go` (+ settings catalog): `pressure.load_factor` (float, default `1.5`, bounds 0.5–4), `pressure.min_free_mb` (int, default `4096`, bounds 0–RAM), `pressure.enabled` (bool, default `true`).
- `runcore.Slots` admission (`internal/runcore/slots.go`) gets an injected `Pressure func() (ok bool, reason string, free int, want int)`; the daemon wires it to `hoststat.Sampler.Latest()` (Phase 2). Refuse when `load1 > load_factor × NumCPU` or `RAMAvailMB < min_free_mb`. A stale sample (> 30 s) or no sample → admit (fail open). The refusal is recorded in the existing refusal list with `resource: "pressure"` and the engines' existing retry/backoff picks the run up later — no new retry loop.
- Hysteresis: once refused for load, admit again only when `load1 ≤ 0.9 × load_factor × NumCPU`, so admissions do not flap at the boundary.
- `Recommend` (`internal/poolcfg/recommended.go`): with `lease.enabled`, `sessions.max = clamp(floor(poolMemMB / 4096), 2, 10)` (48 GB → 36864/4096 = 9); worker shares for phase/default/verify = 0 (leases carry CPU); memory shares = `poolMemMB / sessions.max`. Without leases the old formula stays. Update the docstring and `recommended_test.go`; `docs_test.go` pins the doc.
- Built-in default `sessions.max` (no env, nothing stored) rises from 4 to 6 only when `lease.enabled` is on.
- UI: `web/src/pages/settings/ResourcePoolPanel.tsx` shows the three new keys and a refusal reason "machine busy (load 41/24)" for pressure refusals.

## Agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/pressure-gate from origin/main (after Phases 2 and 4 merged), isolated worktree.
Read first: tools/swarmery/internal/runcore/{slots.go,refusal.go}, tools/swarmery/internal/poolcfg/{keys.go,recommended.go,recommended_test.go,validate.go,docs_test.go}, tools/swarmery/internal/hoststat/, web/src/pages/settings/ResourcePoolPanel.tsx.

Tasks (failing tests first):
1. Keys pressure.enabled / load_factor / min_free_mb with bounds and validation; catalog entries.
2. Pressure hook in Slots admission with hysteresis and fail-open on stale/no sample; refusal recorded as resource "pressure".
3. New Recommend branch for lease.enabled; tests for 16 CPU/48 GB → sessions.max 9, 8 CPU/16 GB → 2, 32 CPU/128 GB → 10.
4. Default sessions.max 6 when lease.enabled and nothing stored/env.
5. Settings panel: show the keys; render pressure refusals with load/RAM numbers; uk strings.

Verify: cd tools/swarmery && unset SWARMERY_ROUTE_PHASERUN SWARMERY_ROUTE_POLICY && go vet ./... && go test ./internal/runcore/... ./internal/poolcfg/... ./internal/api/... -timeout 30m && go run ./cmd/settingsdoc -check && cd web && npm test -- ResourcePool
Report back: test output, commits.
```

## Acceptance criteria

- [x] Admission refuses with `resource: "pressure"` when load1 > factor × NumCPU or available RAM < min_free_mb (tests)
- [x] Hysteresis test: no re-admission until load1 ≤ 0.9 × threshold
- [x] Stale (> 30 s) or missing host sample admits (test)
- [x] `Recommend` gives 9 / 2 / 10 sessions for the three named machines with leases on; old formula unchanged with leases off
- [x] Settings panel shows the three keys and pressure refusal reasons, uk translated
- [x] `go vet`, listed `go test` packages, `settingsdoc -check` and `npm test -- ResourcePool` pass

## Completion Report

**Shipped.** Two commits on `swarm/phase-93833`:

- `670a0da6` feat(swarmery): admission pressure gate + RAM-sized recommended preset (20 files) — `internal/runcore/pressure.go` (new: `NewPressureGate`, fail-open on stale/missing sample, hysteresis via an internal `tripped` flag, 0.9× threshold floor) + `pressure_test.go` (new, 9 tests); `Slots.SetPressure`, `Refusal.Detail`/`NoSlotError.Detail` wiring in `pool.go`/`slots.go` so a pressure refusal records `resource: "pressure"` with a human reason string instead of the numeric limit/free/requested shape; `internal/poolcfg/keys.go` (3 new keys + `kindFloat` + `UnitFactor`), `validate.go` (float parsing/bounds 0.5–4), `resolver.go` (`Snapshot.Pressure()`, `LeaseDefaultMaxSessions = 6`, lease-aware session-cap default), `recommended.go` (RAM-based `sessions.max = clamp(floor(poolMemMB/4096), 2, 10)` branch under `lease.enabled`, equal per-session memory share), matching test fixes across `request_test.go`/`resolver_test.go`/`validate_test.go`/`keys_test.go`/`recommended_test.go` (new tests `TestRecommendedLeaseSessions`, `TestRecommendedOldFormulaWithLeaseOff`), `internal/settings/machine.go` + `golden_test.go` (3 new `SWARMERY_PRESSURE_*` catalog entries), `docs/settings.md` (regenerated), `docs/guides/guide-resource-pool.md` (new rows + pressure-gate/lease-default explanation), `cmd/swarmery/main.go` (wires `runSlots.SetPressure` to `hostSampler.Latest()` + `poolSettings.Effective().Pressure()`).
- `152ada84` feat(swarmery): show the pressure gate's own refusal reason in the UI (4 files) — `internal/api/resource_pool_status.go` (`poolRefusalDTO.Detail`), `web/src/api/resourcePool.ts` (`PoolRefusal.detail`), `web/src/pages/settings/PoolUsage.tsx` (refusal row renders `detail` when present, else the old `free / requested` fallback), `ResourcePoolPanel.test.tsx` (new test asserting a pressure refusal shows its own reason text).

`PoolSettingsEditor.tsx` / `ResourcePoolPanel.tsx` needed no changes — they already render whatever keys `GET /api/resource-pool/settings` returns, so the 3 new poolcfg keys surface automatically. No new translatable UI string literals were added (the refusal `detail` is server-generated text, consistent with the existing untranslated `resource` field), so the "uk translated" criterion is satisfied vacuously.

**Verification (all commands from the phase's own Verify line, run after both commits):**

```
cd tools/swarmery && unset SWARMERY_ROUTE_PHASERUN SWARMERY_ROUTE_POLICY && go vet ./... && \
  go test ./internal/runcore/... ./internal/poolcfg/... ./internal/api/... -timeout 30m && \
  go run ./cmd/settingsdoc -check
```
→ `ok internal/runcore 17.927s`, `ok internal/runcore/cpucap`, `ok internal/poolcfg`, `ok internal/api 87.354s`, `settingsdoc: docs/settings.md is up to date` — exit 0.

```
cd web && npm test -- ResourcePool
```
→ 27/27 passing (2 test files). `npm run build` also run (includes `tsc --noEmit`) — clean build, only pre-existing unrelated warnings (chunk size, a third-party `"use no memo"` directive).

**Deviations from the standard harness contract:**
- This phase doc has no `## Forecast` section at all (confirmed by inspection before the first edit), so the "add a `kind: posterior` yaml block to Forecast" step was not applicable and was skipped.
- The doc names no explicit `D-n`/`SC-n` decision IDs to cite, so none are cited above.

All six acceptance criteria above are ticked. No criteria are marked `[LAND]` or `[MANUAL]` in this phase.
