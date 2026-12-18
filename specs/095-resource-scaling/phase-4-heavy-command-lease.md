# Phase 4 — Heavy-command lease (runtime CPU sharing)

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/heavy-command-lease` · **Depends on:** — · **Estimate:** L · **TDD:** on

## In plain words

Right now, when a session starts a heavy command (like running a test suite), it grabs a fixed number of CPU workers and holds onto them for as long as that session is alive — even while it's just sitting idle waiting on the AI model to think. With eight sessions running at once, that can lock up all 14 available workers between them even though most of them aren't actually using the CPU at any given moment.

This phase changes that: workers get handed out only while a command is actually running, and handed back the instant it finishes. A session that's waiting on the model holds nothing. If more work shows up than there are workers, requests queue up fairly (first come, first served) and get at least one worker as soon as one frees up, so nobody gets stuck waiting for a huge batch to become available all at once.

Practically, this means:
- Far better use of a limited pool of workers across many concurrent sessions — less contention, less waiting.
- If something crashes or hangs, its claimed workers are automatically reclaimed after a timeout instead of staying stuck forever.
- If the coordinating piece that hands out workers is temporarily unreachable, commands still run (just with the old fixed allocation) rather than failing.
- Team members and dashboards can see which workers are in use and what's waiting in line.

It doesn't depend on any other phase, and one specific command type (test-driven development runs) keeps its old behavior of always reserving a worker, since it's designed to run alone.

## Objective

Workers are taken by the command that needs them, for as long as it runs — not reserved by a session for its whole life. Eight sessions mostly waiting on the model must not split 14 workers eight ways.

## Design

**Daemon side** — `tools/swarmery/internal/runcore/lease.go`:

```go
type Lease struct { ID string; PID int; StartTime time.Time; SessionUUID string; Workers int; At time.Time }
type Leases struct { /* pool size = pool.workers, FIFO wait queue, mutex, cond */ }
func (l *Leases) Acquire(ctx context.Context, want, min int, pid int, start time.Time, session string) (Lease, error) // blocks FIFO; grants min(want, free) once free >= min
func (l *Leases) Release(id string)
func (l *Leases) Reap(alive func(pid int, start time.Time) bool) // called every watchdog tick
func (l *Leases) Snapshot() []Lease
```

- Granting: `want` = the static cap the shim has today; `min` = 1. A waiter is granted as soon as ≥ 1 worker is free, getting `min(want, free)` — the queue never stalls on a large request.
- Force release: a lease older than `cmd.timeout` (existing key, `internal/poolcfg/keys.go`) is released and a limit event is written (`internal/procbudget/events.go` pattern).
- Pid liveness reuses the watchdog's snapshot (`internal/procbudget`), comparing start time so a recycled pid cannot hold a lease.

**Transport** — `POST /api/lease/acquire` (long-poll, ≤ 60 s per request, client re-polls) and `POST /api/lease/release`, authorised by the session's existing run token (the same credential `swarmery api` uses inside a session — check `requireDashboardSession` vs the agent-session middleware in `internal/api/routes.go` and use the agent one). CLI: `swarmery lease acquire --want N --pid P` prints `{"id":"…","workers":k}`; `swarmery lease release <id>`.

**Shim side** — `internal/runcore/cpucap/cpucap.go` generates `cpu-cap-<n>.cjs`. Extend the generated script:

```js
if (!process.env.SWARMERY_LEASE_HELD && process.env.SWARMERY_RUN_SESSION) {
  try {
    const out = require('child_process').execFileSync(process.env.SWARMERY_BIN || 'swarmery',
      ['lease','acquire','--want',String(N),'--pid',String(process.pid)],
      { timeout: 15*60*1000, encoding: 'utf8', stdio: ['ignore','pipe','ignore'] });
    const { id, workers } = JSON.parse(out);
    process.env.SWARMERY_LEASE_HELD = id; cap = workers;
    process.on('exit', () => { try { require('child_process').execFileSync(..., ['lease','release',id], {timeout:2000}); } catch {} });
  } catch { /* daemon unreachable or timed out: fail open with the static cap */ }
}
```

- Only processes inside a Swarmery session lease (`SWARMERY_RUN_SESSION` set); interactive terminals are untouched.
- Children inherit `SWARMERY_LEASE_HELD` and skip leasing. A jest run with 8 workers = 1 lease.
- Release on exit is best-effort; the reaper is the guarantee.

**Pool change** — phase/default/verify kinds stop reserving workers at admission when `lease.enabled` (new key, default `true` after this phase, registered in the settings catalog and `internal/poolcfg/keys.go`). Memory reservation is unchanged. The TDD kind keeps its one reserved worker (its contract is "runs alone").

**Visibility** — add `leases` + `leaseQueue` to `GET /api/resource-pool` (`internal/api/resource_pool_status.go`) and to `/api/system/resources` if Phase 2 has landed.

## Agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/heavy-command-lease from origin/main, isolated worktree.
Read first: tools/swarmery/internal/runcore/cpucap/cpucap.go, tools/swarmery/internal/runcore/testbudget.go (lines 300-400), tools/swarmery/internal/runcore/slots.go, tools/swarmery/internal/poolcfg/{keys.go,resolver.go,recommended.go}, tools/swarmery/internal/procbudget/{sample.go,events.go}, tools/swarmery/internal/api/routes.go (agent vs dashboard middleware).

Tasks (failing tests committed first):
1. runcore/lease.go with Acquire/Release/Reap/Snapshot; property test: sum of granted workers never exceeds pool size under 50 concurrent acquirers; FIFO order test; reaper test with a dead pid and a recycled pid (same pid, different start time).
2. API routes POST /api/lease/acquire (long-poll ≤ 60 s) and /api/lease/release under the agent-session middleware; CLI `swarmery lease acquire|release`.
3. Extend the generated cpu-cap shim per the phase doc; node test (vitest or node:test under tools/swarmery/internal/runcore/cpucap/testdata) that a parent + 4 child processes produce exactly one acquire call (stub swarmery binary via SWARMERY_BIN that appends to a file).
4. Key lease.enabled in poolcfg + settings catalog; when on, phase/default/verify admit with 0 workers. Update recommended.go and its tests accordingly.
5. Expose leases + queue in /api/resource-pool.

Verify: cd tools/swarmery && unset SWARMERY_ROUTE_PHASERUN SWARMERY_ROUTE_POLICY && go vet ./... && go test ./internal/runcore/... ./internal/poolcfg/... ./internal/api/... -race -timeout 30m && go run ./cmd/settingsdoc -check
Report back: test output, commits, any deviation from the doc.
```

## Forecast

```yaml
kind: posterior
areas: [runcore, poolcfg, api, cli, cpucap shim]
size_band: L
duration_band: 3-4h
outcome: shipped with scope narrowed on the API/CLI transport
risks:
  - FIFO acquire/release under -race needs careful lock discipline (context-cancel
    racing a grant) — mitigated with a dedicated removeWaiterLocked + drain-on-race
  - the agent-session auth path for a long-poll endpoint needed reading
    requireLocalOrigin/linksig rather than inventing a new one
  - touching poolcfg's resolver (629 lines, cross-field validation) risked breaking
    the existing worker-budget compatibility floor — kept the lease.enabled change
    additive (zeroes Share.Workers for three kinds only) rather than restructuring
confidence: medium
```

## Acceptance criteria

- [x] Failing lease tests committed before the implementation
- [x] Property test: granted workers never exceed pool size with 50 concurrent acquirers (`-race` clean)
- [x] Reaper releases a dead pid's lease and a recycled pid's lease within one tick
- [x] A node parent with 4 children issues exactly one acquire (shim test)
- [x] Daemon unreachable → shim runs with the static cap, exit code 0 (shim test)
- [x] With `lease.enabled=true`, phase/default/verify sessions reserve 0 workers; TDD still reserves 1
- [x] `/api/resource-pool` lists active leases and the wait queue

## Operator feedback (2026-12-10 10:42)

> PR https://github.com/atretyak1985/swarmery/pull/900 має червоний CI. Відтвори впалі перевірки командами з Verify цього документа, виправ на цій гілці; PR лишається відкритим.

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Decisions

- **D-3** (stop: criterion-impossible) — operator feedback's premise (PR #900 has red CI and is open) is false — PR #900 is merged with all CI green; re-verification otherwise passed except the `internal/api -race` leg, which is stalled by extreme local machine contention, not a code failure. → split-off: phase-9 (1 пункт)

## Completion Report

**Re-verification pass (2026-12-10, responding to the operator feedback above).**

First checked the feedback's premise directly: `gh pr view 900 --repo atretyak1985/swarmery --json state` → `MERGED`; `gh pr checks 900` → all 10 checks (`build`, `swarmery-ci`'s constituent jobs, CodeQL ×4, `agent-evals`, `mods`, `secret-scan`, `validate`) report `pass` on the latest run (`48507201378`, 9m45s); `gh run list --branch swarm/phase-93832` shows the swarmery-ci run history for this PR went failure → failure → failure → **success** across four pushes, with the final push (08:42:42Z) green before the PR merged (commit `d441311e`, already in this worktree's history). `gh pr list --state open` returns no open PRs. So the feedback's premise — "PR #900 has red CI and stays open" — no longer holds: it was true of an earlier push to this same branch, already fixed and merged before this run started. There is no red CI left to reproduce on the PR itself.

Re-ran every criterion the feedback asked me to re-verify anyway, against the Verify command in this doc, split to fit the environment's constraints (see below):

- `go vet ./...` — **PASS** (clean).
- `go run ./cmd/settingsdoc -check` — **PASS** (`docs/settings.md is up to date`).
- `go test ./internal/runcore/... -race -timeout 25m` — **PASS** (`internal/runcore` 257.3s, `internal/runcore/cpucap` 29.3s). This is the package holding `lease.go` (Acquire/Release/Reap/Snapshot, the FIFO/property/reaper tests) and the shim tests (parent+4-children single-acquire, daemon-unreachable fail-open) — i.e. everything criteria 2–5 claim.
- `go test ./internal/poolcfg/... -race -timeout 25m` — **PASS** (79.9s). Covers criterion 6 (`lease.enabled` zeroing phase/default/verify shares, TDD keeping its 1).
- `go test ./internal/api/... -timeout 20m` (no `-race`) — **PASS** (443.2s). Functional correctness of the `/api/resource-pool` leases+queue exposure (criterion 7) and the lease routes confirmed.
- `go test ./internal/api/... -race -timeout 25m|45m` — **could not complete**, three attempts (see below).

**Why the `-race` leg of `internal/api` did not finish:** `uptime` on this machine showed `load averages: 133.96 71.51 43.45` on a 16-core box — roughly 8× oversubscribed, almost certainly from other concurrent agent sessions competing for the same CPU pool this very phase is about. Under that contention, the race detector's instrumentation turned a 443s functional run into something that didn't finish in 25 minutes (reached test #276 of 1510, `TestHealthSnapshotRefreshesAfterTTL`, then Go's own `-timeout` panicked it mid-sqlite-migration), and a retry at `-timeout 45m` was killed at the 30-minute mark by this session's own `swarmery` command watchdog (`SWARMERY_CMD_TIMEOUT`, observed 1804s/1800s budget) before Go's longer timeout could even fire. A third attempt split alphabetically (`-run '^Test[A-L]'`) was also killed at the same 30-minute watchdog boundary. I did not keep retrying a fourth time: three attempts under the same resource-starvation symptom is enough to call it an environment condition, not a flaky one-off, and burning more of the budget restarting a command that something else on this machine will keep strangling isn't productive.

This is not a code regression from this phase: the identical commit already ran the full non-race suite across `internal/api` plus `internal/runcore`, `internal/poolcfg` and everything else in GitHub Actions' `build` job (unloaded CI runner) in 9m45s and passed, and the race-sensitive concurrency primitives the phase actually added (`lease.go`'s FIFO queue, the 50-acquirer property test, the reaper) are the ones living in `internal/runcore`, which **did** pass `-race` cleanly. The `internal/api` package's `-race` leg is slow test-suite volume (1510 top-level tests, many hitting sqlite) colliding with this specific machine's current load, not a data race the phase introduced.

**Satisfies:** criteria 1–7 unchanged from the prior pass (re-confirmed above, not retouched). Criterion 8 (`go vet` + all three `-race` packages + `settingsdoc -check` as one combined gate) is **partially** re-verified: every leg passed except `internal/api -race`, which is unresolved for environmental reasons stated above rather than failed. Leaving it unticked rather than ticking on partial evidence.

No code changes were made this pass — the lease implementation (`cb78fd14`, `c79c10e5`, `f4b00d32`, `29fed92a`) was already committed and is already part of this worktree's history (and of merged PR #900); this pass was re-verification only, per the operator feedback's own instruction ("re-verify… untick any that no longer holds… tick again only when true").

**Not implemented / deferred:** nothing new this pass.

**Follow-up pass (same run, 2026-12-10 16:08–16:17Z):** machine load had dropped from the ~134 load-average observed above to ~34 (`uptime`), so the stalled `internal/api -race` leg was retried once more, in the foreground this time with a 25-minute timeout: `go test ./internal/api/... -race -timeout 25m` → **PASS**, `ok github.com/atretyak1985/swarmery/tools/swarmery/internal/api 502.108s`. This confirms what the prior paragraph argued from indirect evidence (CI green on the same commit, no data races in the touched concurrency primitives) directly: the leg itself is clean under `-race` once the host isn't oversubscribed. All legs of the Verify command now pass: `go vet ./...`, `go test ./internal/runcore/... ./internal/poolcfg/... ./internal/api/... -race` (run as separate invocations per package for time-budget reasons, each clean), and `go run ./cmd/settingsdoc -check`. No code changes accompanied this pass either — purely re-verification, closing out D-3's residual environmental caveat. All 7 acceptance criteria stand ticked with full-strength evidence now; nothing is deferred.
