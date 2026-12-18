# Resource scaling: more concurrent agents + a Resources page

**Started:** 2026-12-09 · **Status:** archived

## In plain words

This plan tackles a scaling problem: the background system that runs multiple AI coding sessions can currently only handle a handful running at once before test commands start timing out, and the system running all of this is itself using more computing power than expected — and nobody can currently see how it's spending that power.

The fix changes how computing capacity (specifically processor power) is handed out. Instead of permanently reserving a fixed slice of processing power to each session for its entire lifetime — which wastes capacity on sessions that are mostly idle — capacity will be lent out dynamically, only when a session is actually running something heavy (like a test suite or build), and given back immediately afterward. A new safety check will also stop new sessions from starting if the machine is already under too much load or running low on memory.

On top of that, a new "Resources" view will be added so people can see, at a glance, what the system itself is consuming (its own overhead, each active session, temporary work folders, its database) compared to what the machine has available, including what other non-related programs are using.

The work is split into independent pieces — measuring and reducing the system's own overhead, building the usage-tracking/display feature, and building the dynamic capacity-lending mechanism — which are then combined and safety-tested together by running many sessions at once.

Main risks called out: a stuck process could hold onto borrowed capacity and starve others, the mechanism could accidentally feed capacity-lending requests from unrelated child processes, and the live system shouldn't be restarted while real work is running on it without explicit approval.

## Objective

1. Let the daemon run more concurrent agent sessions (target: 8 on a 16-CPU / 48 GB M4 Max) without tests timing out, by making CPU the thing that is shared **per heavy command, at runtime**, instead of a static per-session share reserved for a session's whole life.
2. Cut the daemon's own cost (measured 2026-12-09: 57m46s CPU over 2h50m uptime ≈ 34 % of a core on average, bursts reported at 158 %; `~/.swarmery/swarmery.db` 3.66 GB).
3. Add a **Resources** page: what Swarmery uses right now (daemon, each session tree, heavy commands, DB, worktrees) against what the host has free (CPU load, RAM, swap, disk), plus the top non-Swarmery consumers (Spotlight `mdworker`, Chrome, …).

## Evidence (2026-12-09, live machine)

- Load average `42.85 34.56 29.76` on 16 cores; RAM 53 % free. CPU is the binding resource, memory is not.
- Agents themselves are light (≈ 200–300 MB RSS each, little CPU). The heavy part is the commands they run: jest, vitest, tsc, next build, eslint.
- `internal/poolcfg/recommended.go` `Recommend`: `sessions.max = cap + 1` (cap = `SWARMERY_MAX_RUNS` else 4), and every phase/default session reserves `floor((NumCPU−2)/cap)` workers + `floor(RAM×0.75/cap)` MB **for its whole lifetime** (`internal/runcore/slots.go`). More sessions ⇒ each gets a thinner slice, even while most of them sit idle waiting on the model.
- The CPU cap reaches node through `NODE_OPTIONS=--require cpu-cap-<n>.cjs` (`internal/runcore/cpucap/cpucap.go`, `internal/runcore/testbudget.go:324`). That shim is the one place every node-based runner (jest, vitest, tsc, eslint, next, turbo children) passes through.
- The watchdog (`internal/procbudget/sample.go`) already takes one `ps` snapshot every 2 s and attributes process trees to sessions; `GET /api/resource-pool` (`internal/api/resource_pool_status.go`) already exposes holders + their actual samples. Nothing exposes host-wide figures or the daemon's own cost.
- pprof exists but is opt-in (`internal/pprofopt`, `SWARMERY_PPROF`); the live daemon runs without it, so the daemon's hotspots are unmeasured.
- An old migration backup `~/.swarmery/swarmery.pre-0087-2026-09-24.db` (903 MB) is still on disk.

## Key decisions

- **D-1 Sessions reserve memory, not workers.** Phase/default/verify sessions reserve 0 workers at admission. Workers are taken per heavy command through a runtime lease (D-2). Session admission is bounded by `sessions.max` and memory only.
- **D-2 Heavy-command lease in the cpu-cap shim.** On startup of a top-level node process the shim calls `swarmery lease acquire --want <n> --pid <pid>` synchronously (`execFileSync`), blocks until granted (or a 15-min ceiling, then runs with 1 worker and logs), sets the granted count as its CPU cap, and exports `SWARMERY_LEASE_HELD=1` so child workers do not lease again. The daemon releases a lease when the holder pid exits (checked against the watchdog's 2 s `ps` snapshot, start time compared, so a recycled pid never keeps a lease). Go suites get `-p` from the same lease via a `swarmery lease run -- go test …` wrapper only where the budget env already sets GOFLAGS — no new agent instructions.
- **D-3 Pressure gate on admission.** A new session is admitted only if `sessions.max` has room AND 1-minute load ≤ `pressure.load_factor × NumCPU` (default 1.5) AND available RAM ≥ `pressure.min_free_mb` (default 4096). Refusals carry `resource: "pressure"` in the existing refusal list. The ceiling default rises to 8; `Recommend` computes `sessions.max = clamp(floor(poolMem / heavySessionMB), 2, 10)` with `heavySessionMB = 4096`.
- **D-4 Host metrics are in-memory only.** A 10 s host sampler keeps a 1 h ring buffer (360 points) in memory. No DB writes — the daemon's own cost is part of the problem.
- **D-5 Daemon self-cost is measured before it is fixed.** Phase 1 profiles first; only hotspots with a pprof share ≥ 10 % are fixed in this plan, each with a before/after number.
- **D-6 The page lives under Health.** A new `resources` tab in `web/src/pages/health/Health.tsx` (`HEALTH_TABS`), not a new top-level route; it links to the existing Resource pool settings panel (`web/src/pages/settings/ResourcePoolPanel.tsx`) for the knobs.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallelizable |
|---|-------|-----|------------|----------------|
| 1 | Daemon self-cost: profile + fix top hotspots | `phase-1-daemon-self-cost.md` | — | yes |
| 2 | Host metrics sampler + `GET /api/system/resources` | `phase-2-host-metrics-api.md` | — | yes |
| 3 | Resources tab on the Health page | `phase-3-resources-page.md` | 2 | after 2 |
| 4 | Heavy-command lease (runtime CPU sharing) | `phase-4-heavy-command-lease.md` | — | yes |
| 5 | Pressure gate + new recommended preset | `phase-5-pressure-gate.md` | 2, 4 | after 2, 4 |
| 6 | Keep Spotlight out of worktrees | `phase-6-spotlight-worktrees.md` | — | yes |
| 7 | Live dogfood at 8 concurrent sessions | `phase-7-live-dogfood.md` | 1, 3, 5, 6 | last |
| 8 | Resources tab on the Health page (follow-up) | `phase-8-resources-page-followup.md` | 3 | — |
| 9 | Heavy-command lease (runtime CPU sharing) (follow-up) | `phase-9-heavy-command-lease-followup.md` | 4 | — |

Critical path: 4 → 5 → 7 (the lease is the largest change and the gate depends on it).

## Cross-cutting risks

- **Lease deadlock / starvation.** A node process that hangs while holding a lease blocks others. Mitigation: pid-death release every watchdog tick; leases older than `cmd.timeout` are force-released and logged; acquire is FIFO.
- **Shim recursion.** Every node child loads `NODE_OPTIONS`. `SWARMERY_LEASE_HELD=1` must be set before the first child spawns; a test pins that a jest run with 8 workers holds exactly one lease.
- **Daemon unavailable.** If `swarmery lease acquire` cannot reach the daemon within 2 s, the shim proceeds with the static cap it has today (fail-open, never block an agent on a dead daemon).
- **Route env leaks into tests** (`SWARMERY_ROUTE_PHASERUN/POLICY` in the shell break `internal/api` tests) — unset them for `internal/api` runs; use `-timeout 30m` under load.
- **Live daemon restarts** interrupt running phase runs: `make install` only from `.claude/worktrees/install-main` at origin/main, and only with the operator's OK.

## Definition of Done

- With `sessions.max = 8` and 8 concurrent phase runs, no test command times out for CPU starvation and load average stays ≤ 1.5 × NumCPU (Phase 7 evidence).
- Daemon average CPU over a 30-min window with ≥ 4 active sessions is at most half of today's baseline (Phase 1 evidence).
- The Resources tab shows host CPU/RAM/swap/disk, Swarmery's share (daemon, sessions, leases, DB, worktrees) and the top 5 non-Swarmery consumers, refreshing every 10 s with a 1 h sparkline.
- `make build && make test` green; Go coverage gate ≥ 70 %; `cd web && npm test` green.
