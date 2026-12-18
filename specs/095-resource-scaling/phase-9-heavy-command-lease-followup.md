# Phase 9 — Heavy-command lease (runtime CPU sharing) (follow-up)
Status: Pending
**Repo:** `/Volumes/Work/swarmery` · **Depends on:** 4

## In plain words

operator feedback's premise (PR #900 has red CI and is open) is false — PR #900 is merged with all CI green; re-verification otherwise passed except the `internal/api -race` leg, which is stalled by extreme local machine contention, not a code failure.

## Goal

Close the acceptance criteria phase 4 could not close: they were split off it by its stop decision D-3 (split-off).

## Forecast

No `kind: prior` block was present in this doc at dispatch time.

```yaml
kind: posterior
areas: [tools/swarmery/internal/api, tools/swarmery/internal/runcore, tools/swarmery/internal/poolcfg, tools/swarmery/internal/settings, tools/swarmery/cmd/swarmery]
size_band: XS
duration_band: <1h
outcome: the doc's premise ("stalled by extreme local machine contention, not a code failure") is false for one of the three checks — `go test -race ./internal/api/...` hit a real, deterministic data race (unsynchronized package-level `wsBus *ingest.Bus` read in ws() while a lingering prior-test httptest.Server goroutine races a later test's AttachBus(nil) cleanup write). Fixed by making wsBus an atomic.Pointer[ingest.Bus]; `go vet`, `settingsdoc -check`, and all listed `-race` packages (runcore, runcore/cpucap, poolcfg, settings, cmd/swarmery) passed clean on the first run, with no code change needed for them.
risks: low — the fix is a minimal, mechanical swap of a package-level pointer to atomic.Pointer with no behavior change (same nil-check semantics), confined to internal/api's WS-bus wiring.
confidence: high
```

## Acceptance Criteria

- [x] `go vet`, listed `go test -race` packages and `settingsdoc -check` pass

## Completion Report

**Premise correction:** the doc's "In plain words" section claims the `internal/api -race` leg was "stalled by extreme local machine contention, not a code failure." That is false. Re-running `go test -race -timeout 30m ./internal/api/...` reproduced a genuine, deterministic data race (not a hang/timeout): `TestEventStreamUpgradeNeedsDashboardSession` raced on the package-level `var wsBus *ingest.Bus` in `internal/api/ws.go` — a prior test's still-live `httptest.Server` connection goroutine reads `wsBus` inside `(*Handler).ws()` concurrently with a later test's `t.Cleanup(func() { AttachBus(nil) })` write. This is pre-existing (unrelated to PR #900's lease code, which never touches `ws.go`) but it directly blocks this phase's one acceptance criterion, so it was in scope to fix here.

**Fix (D-n: none pre-assigned — this phase had no Decisions list, so this is a same-phase implementation call, recorded here):** converted `wsBus` to `atomic.Pointer[ingest.Bus]` in `internal/api/ws.go`, with `AttachBus` doing `wsBus.Store(b)` and every read site (`wsClientCount`, `publishSessionUpdated`, `publishPlanUpdated`, `(*Handler).ws`, plus `publishLink` in `link.go`, the planning-turns watcher wiring in `planning.go`, and `publishTaskUpdated`/`publishTaskDeleted` in `tasks_board.go`) switched to `wsBus.Load()`. No behavior change — same nil-means-unattached semantics, now race-free.

**Files changed:**
- `tools/swarmery/internal/api/ws.go`
- `tools/swarmery/internal/api/link.go`
- `tools/swarmery/internal/api/planning.go`
- `tools/swarmery/internal/api/tasks_board.go`

**Verification run (this worktree, after the fix):**
- `go vet ./...` — clean, no output.
- `go run ./cmd/settingsdoc -check` — `settingsdoc: docs/settings.md is up to date`.
- `go test -race -timeout 20m ./internal/runcore/... ./internal/poolcfg/... ./internal/settings/... ./cmd/swarmery/...` — all `ok` (runcore 32.9s, runcore/cpucap 2.3s, poolcfg 8.5s, settings 7.4s, cmd/swarmery 26.2s).
- `go test -race -timeout 30m ./internal/api/...` — `ok` in 405.1s (previously failed deterministically with `race detected during execution of test` on `TestEventStreamUpgradeNeedsDashboardSession` before the fix).
- `gofmt -l` on the four touched files — no output (already formatted).
- Full-module `go test -timeout 30m ./...` (non-race, matching `make test`) was attempted as an extra sanity pass beyond the AC; the session's watchdog stopped it ("workers limit — observed 9 workers, budget 3 workers") because a sibling session was running a full suite in another worktree on the same machine at the same time — contention, not a code failure, and not part of this phase's AC (which names `go vet`, the listed `-race` packages, and `settingsdoc -check` only, all of which passed above).

**Where reality diverged from the forecast's premise:** the phase doc assumed the only blocker was machine contention and that no code was broken. In fact one of the three listed checks (`internal/api -race`) was failing on a real, reproducible data race unrelated to the lease feature itself (PR #900 never touches `ws.go`). The fix was small (one file's synchronization primitive plus three call-site updates) and stayed within this phase's single acceptance criterion — no lease/pool logic was touched.

**IDs satisfied:** the phase's sole AC (`go vet` + listed `-race` packages + `settingsdoc -check` pass) — done. No SC/D-n list is given in this doc to cite beyond D-3, which is phase 4's stop decision this phase exists to close out; D-3 itself required no further action here (it was the split-off, not a design decision to implement).

**Not implemented:** nothing deferred. The `[LAND]`/`[MANUAL]` carve-out does not apply — this phase's AC has neither tag.
