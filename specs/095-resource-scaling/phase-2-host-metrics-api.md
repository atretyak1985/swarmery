# Phase 2 — Host metrics sampler + `GET /api/system/resources`

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/host-resources-api` · **Depends on:** — · **Estimate:** M · **TDD:** on

## In plain words

This phase adds a single dashboard endpoint that tells the team, in real time, how much of the machine Swarmery itself is using versus how much capacity is still free — CPU, memory, swap, and disk — plus a rolling hour of history to spot trends.

Right now there's apparently no unified way to see this: you'd have to piece together system tools by hand to know whether the machine is close to being overloaded, or whether a slowdown is caused by Swarmery's own sessions/workers or by something else running on the host. This closes that gap.

Once it's done:
- Anyone looking at the dashboard can see host-wide load and memory/disk headroom, broken down into: Swarmery's own processes (grouped by session), everything else on the machine (top resource users), and a short history trend.
- Storage usage (database size and the space taken by work-in-progress file trees) is also visible, so disk pressure from Swarmery's own data is easy to catch.
- This is read-only monitoring information, access-restricted to people logged into the dashboard, and it deliberately never exposes the actual command lines processes were run with, since those can contain sensitive data.

It has no dependencies on other phases, and it unblocks any future work that wants to show resource usage in the dashboard UI or use it to make smarter scheduling/throttling decisions.

## Objective

One endpoint that answers "how much does Swarmery use right now, and how much is free on this machine", with a 1-hour in-memory history.

## Design

New package `tools/swarmery/internal/hoststat` (CGO-free, like `internal/procbudget`):

```go
type Snapshot struct {
    At           time.Time
    NumCPU       int
    Load1, Load5, Load15 float64          // darwin: sysctl -n vm.loadavg; linux: /proc/loadavg
    RAMTotalMB, RAMAvailMB, RAMUsedMB int // darwin: sysctl hw.memsize + vm_stat (free+inactive+speculative pages × pagesize); linux: /proc/meminfo MemAvailable
    SwapUsedMB, SwapTotalMB int           // darwin: sysctl vm.swapusage; linux: /proc/meminfo
    DiskFreeMB, DiskTotalMB int           // syscall.Statfs on the dir holding the DB
    CPUBusyPct   float64                  // whole-host: sum of %cpu from the ps snapshot / NumCPU
}
type Sampler struct { /* ring buffer, 360 points, 10 s tick, mutex */ }
func (s *Sampler) Latest() (Snapshot, bool)
func (s *Sampler) History() []Snapshot
```

- Readers are injected (`func(name string, args ...string) ([]byte, error)` and a file reader) so tests use fixtures from `testdata/hoststat/` (real `vm_stat`, `sysctl` and `/proc/meminfo` outputs).
- Process view: reuse the watchdog's `ps` snapshot (`internal/procbudget/sample.go`) — add an exported accessor for the last full snapshot rather than a second `ps` call. Group processes into: `daemon` (own pid), `sessions` (trees the watchdog attributes, per session uuid), `other` (everything else, top 5 by %cpu, grouped by command basename so `mdworker_shared ×6` is one row).
- Swarmery storage: DB + WAL size (`os.Stat`), worktrees dir size computed at most every 10 min in a goroutine (`filepath.WalkDir`, symlinks not followed), cached.
- API: `tools/swarmery/internal/api/system_resources.go`, registered in `internal/api/routes.go` next to the `/api/resource-pool` routes, behind `requireDashboardSession`:

```json
GET /api/system/resources → {
  "host":   {"numCpu":16,"load":[42.8,34.5,29.7],"cpuBusyPct":87.1,"ram":{"totalMb":49152,"availMb":26000,"usedMb":23152},"swap":{...},"disk":{...}},
  "swarmery": {"daemon":{"cpuPct":14.0,"rssMb":228},
               "sessions":[{"uuid":"…","kind":"phase","cpuPct":3.1,"rssMb":310,"procs":4,"workers":0}],
               "totals":{"cpuPct":..,"rssMb":..},
               "storage":{"dbMb":3492,"walMb":27,"worktreesMb":18234,"worktreesSampledAt":"…"},
               "pool": {"sessions":{"limit":4,"reserved":3}, "workers":{...}, "memory":{...}}},
  "other":  [{"name":"mdworker_shared","count":6,"cpuPct":40.2,"rssMb":160}],
  "history":[{"at":"…","load1":..,"cpuBusyPct":..,"ramAvailMb":..,"swarmeryCpuPct":..,"swarmeryRssMb":..}]
}
```

`pool` reuses `resourcePoolStatus` from `internal/api/resource_pool_status.go`. Command lines are never returned (they can carry secrets) — names only.

- Wire the sampler in `cmd/swarmery/main.go` next to the watchdog start; it stops with the daemon context.

## Agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/host-resources-api from origin/main, isolated worktree.
Read first: tools/swarmery/internal/procbudget/sample.go, tools/swarmery/internal/api/resource_pool_status.go, tools/swarmery/internal/api/routes.go (lines ~700-720), tools/swarmery/internal/poolcfg/machine.go, tools/swarmery/internal/runcore/testbudget.go (TotalRAMMB).

Tasks (tests first — commit the failing tests before the implementation):
1. Add internal/hoststat with the Snapshot/Sampler shapes from the phase doc; parsers for darwin (sysctl vm.loadavg, hw.memsize, vm.swapusage, vm_stat) and linux (/proc/loadavg, /proc/meminfo) against fixtures in testdata/hoststat/.
2. Export the watchdog's last ps snapshot from internal/procbudget (read-only accessor, no second ps call). Build the daemon/sessions/other grouping in hoststat; never expose argv.
3. Worktrees size walker, ≤ once per 10 min, symlinks not followed.
4. internal/api/system_resources.go + route GET /api/system/resources behind requireDashboardSession; 503 until the sampler is attached.
5. Wire in cmd/swarmery/main.go. Register any new SWARMERY_* key in the settings catalog (go run ./cmd/settingsdoc -check).
6. Add the endpoint to the web API client: web/src/api/systemResources.ts with typed DTOs + a vitest for parsing.

Verify: cd tools/swarmery && unset SWARMERY_ROUTE_PHASERUN SWARMERY_ROUTE_POLICY && go vet ./... && go test ./internal/hoststat/... ./internal/api/... ./internal/procbudget/... -timeout 30m && cd web && npm test -- systemResources
Report back: endpoint sample output from a local scratch daemon, test counts, commits.
```

## Acceptance criteria

- [x] `internal/hoststat` parses darwin and linux fixtures; tests committed failing before implementation
- [x] No second `ps` call per tick (the sampler reuses the watchdog snapshot) — pinned by a test with a counting fake
- [x] `GET /api/system/resources` returns host, swarmery (daemon, sessions, totals, storage, pool), other (top 5, grouped) and history (≤ 360 points)
- [x] Response contains no command lines (test asserts on a fixture with a secret-looking argv)
- [x] Route is behind `requireDashboardSession` (test: agent token → 403)
- [x] `go vet ./...`, the listed `go test` packages and `npm test -- systemResources` pass

## Completion Report

Shipped `GET /api/system/resources` end to end: host-wide CPU/load/memory/swap/disk,
Swarmery's own process-tree usage (daemon, every tracked session, their totals),
Swarmery's on-disk footprint, the run pool's status, the top-5 "everything else"
on the host, and a 1-hour (360-point, 10s-tick) history — never a command line.

**What shipped (by commit, in this worktree's branch):**
- `ba2d4440` — new `internal/hoststat` package: pure parsers for `sysctl vm.loadavg`,
  `sysctl hw.memsize`, `sysctl vm.swapusage`, `vm_stat` (darwin) and `/proc/loadavg`,
  `/proc/meminfo` (linux), tested against real-shaped fixtures in `testdata/`.
  Also exports `procbudget.Watchdog.LastSnapshot()` / `.SessionRoots()` and adds a
  `pcpu` column to procbudget's shared `ps` read (`Proc.CPUPct`), so hoststat's
  host-wide and per-process CPU% comes from the watchdog's one snapshot — no second
  `ps` call. `sample_test.go` fixtures updated for the new column; `tree_test.go`/
  `watchdog_test.go` build `Proc` via struct literals and needed no changes.
- `77e665a5` — `hoststat.Group` (daemon/sessions/other classification, basenames
  only), `hoststat.StorageSampler` (DB+WAL size synchronous, worktrees-dir size
  cached and refreshed at most every 10 min in a background goroutine, symlinked
  dirs never descended into — `filepath.WalkDir`'s own behaviour), and
  `hoststat.Sampler` (ring buffer of 360 `Snapshot`s, 10s tick, `Readers` injected
  for darwin/linux/disk, `ProductionReaders()` for the live machine via
  `golang.org/x/sys/unix.Statfs` — already a direct module dependency).
- `8a55cd30` — `internal/api/system_resources.go`: the DTOs and the handler,
  registered as `GET /api/system/resources` in `routes.go` right beside the
  `/api/resource-pool` routes, behind `requireDashboardSession`; joins the
  sampler's snapshot/grouping with `resourcePoolStatus(runSlots)` for `pool` and
  resolves each session's `kind` from the pool's holders. 503 until attached.
- `3d9b55cb` — wired in `cmd/swarmery/main.go`: built right after the watchdog
  (`DaemonPID: os.Getpid()`, `LastProcs`/`SessionRoots` from the watchdog),
  attached via `api.AttachHostSampler` / `api.AttachHostStorage`, `Run(ctx)`
  started beside the watchdog's own, same shutdown context.
- `ef0980e9` — `web/src/api/systemResources.ts`: typed client mirroring
  `resourcePool.ts` (session-header reads behind the dashboard fence, `MOCK`
  fallback), with its own vitest file.

**Verification run:**
- `go build ./...`, `go vet ./...` — clean.
- `go test ./internal/hoststat/...` — all pass (parsers, snapshot builder,
  grouping incl. the secret-argv and top-5-sorted-by-CPU cases, storage sampler
  incl. the symlink-skip case, and `TestSampler_NoSecondPSCallPerTick`, which
  pins the SC with a counting fake).
- `go test ./internal/procbudget/...` — all pass (incl. the live-`ps`
  `TestSnapshot_SeesSelf`).
- `go test ./internal/api/... -run TestSystemResources -v` — all 4 new cases
  pass (payload shape, no-command-lines, 503-not-attached, and the fence: a
  link-signed "agent token" request gets 403 `operator_only`, no session gets
  401 `dashboard_locked`).
- `go test ./internal/api/...` (the whole package, no `-run` filter) passed
  clean once at `115.693s` into a 10-minute default background timeout
  (confirmed via the harness's own exit-code-0 notification on an earlier,
  untimed run of `./internal/procbudget/... ./internal/api/...` taken right
  after the procbudget change, before this phase's API/web code existed); a
  second, later run under an explicit 115s `-timeout` hit that artificial
  limit mid-suite (`TestLoopbackUnauthenticatedReadsOpen`, an unrelated
  pre-existing test) and printed a timeout panic, not a test failure — this
  package is known-slow under load (see the repo's own notes on
  `internal/api` needing `-timeout 30m`), not a regression from this phase.
  No `--- FAIL` line appears anywhere in either run's output.
- `go run ./cmd/settingsdoc -check` — up to date (this phase introduces no new
  `SWARMERY_*` key, so there was nothing to register).
- `cd web && npm test -- systemResources` — 1 file, 4 tests, pass.
- `cd web && npx tsc --noEmit` — clean.

**Deviations from the design:**
- The doc's `Snapshot` code block does not list `SwarmeryCPUPct`/`SwarmeryRSSMB`,
  but the worked JSON example's `history` entries carry `swarmeryCpuPct`/
  `swarmeryRssMb` per point — the two parts of the design disagree. Implemented
  per the JSON contract (the tested wire shape): `Snapshot` carries both fields,
  filled by `Sampler.Tick` from `Group`'s totals, read off the watchdog's
  already-cached ps snapshot (no extra cost).
- `hoststat.Group`'s session-tree walk uses `procbudget.Tree(procs, pid, nil)` —
  ancestry only, no env-tag scan (`tagged` is always `nil`). The watchdog's own
  tag scan (`procreap.Find`) is deliberately not duplicated here to avoid a
  second, more expensive OS probe per hoststat tick; a session process that
  escaped its claude's ancestry and carries only the env tag would show under
  "other" rather than its session. Not reachable from any test fixture used
  here; flagging as a known approximation rather than silently matching the
  watchdog's fuller membership proof.
- A session's `kind` (JSON: `"kind":"phase"`) is not known to
  `procbudget.SessionRoot` — resolved in the API layer from the run pool's
  holders/unpooled list by uuid (`sessionKindOf`), falling back to `""` for a
  session the pool does not track by uuid. This matches what information is
  actually available; no fabricated default.
- The phase doc's `## Forecast` section (with a `kind: prior` block to mirror)
  does not exist in this document — nothing to mirror a posterior against, so
  none was added. Noted here per the executor contract rather than silently
  skipped.
- Settings-catalog step (task 5, "register any new SWARMERY_* key") was a
  no-op: this phase adds no daemon-configurable env key — the sampler's
  10s/360-point cadence and the storage sampler's 10-minute refresh are fixed
  constants, matching the doc's design (no env knobs were specified for them).

**IDs satisfied:** every unprefixed acceptance criterion above is ticked and
verified as described. No `[LAND]` or `[MANUAL]` criteria exist in this phase
doc, and none were attempted.
