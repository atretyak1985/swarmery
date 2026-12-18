# Phase 7 — live dogfood summary (2026-12-10 UTC)

Window: 22:49:00Z → 23:00:27Z (**~11.5 min**). The operator stopped the run early ("завершуй фазу 7"), so the planned 30 min window was not reached.

## Setup

- Daemon pid 79080, `swarmery version` = `0.2.2-723-g39d9206d-dirty`; `git ls-remote origin HEAD` = `39d9206d` → match.
- Resource pool: all keys at default before the run. `POST /api/resource-pool/settings/recommended` → `sessions.max` 9 (as the doc predicted), phase profile 1 worker / 4096 MB; then `PUT sessions.max = 8`. **Left in place after the run** (stored, not default).
- Load: 1 run already in flight (proportional-quality-gates phase 9, #93092) + 7 started at 22:49Z by the operator's choice: blueprint-implementation (projectb) phases 63, 69, 71, 72, 75, 77, 79 (#93022 #93028 #93030 #93031 #93034 #93036 #93662). All 7 admitted (202); pool 8/8.

## Results

| Criterion | Measured | Verdict |
|---|---|---|
| Daemon = origin/main HEAD | 39d9206d both | pass |
| 8 runs concurrently ≥ 30 min | 8 for ~9 min (22:49–22:58), then 7 (phase 77 #93036 ended); window 11.5 min | **fail** (window cut short; one run finished early) |
| Mean load1 ≤ 1.5 × NumCPU (24) | mean 13.47, max 24.90 at 22:52:39 (one sample above 24); no admission followed it (holder set unchanged), 0 refusals | pass over the 11.5-min window |
| Zero CPU-starvation timeouts | `~/.swarmery/run/<uuid>/limit-events.jsonl` absent for all 8 sessions → 0 limit events | pass over the 11.5-min window |
| Daemon CPU ≤ 50 % of baseline (≤ ~17 % of a core) | `ps -o time` 3:06.71 @22:48:44 → 27:35.64 @23:00:27 = 1469 s CPU / 703 s = **≈ 209 % of a core**; samples 155–354 % | **fail — 6× the 34 % baseline, 12× the target** |
| Resources screenshots t=0/15/30, match API | t=0 (`phase-7-resources-t00.jpg`) and t≈11 (`phase-7-resources-t11.jpg`) only; t11 matches the 23:00:17 sample (load1 6.05, pool 7/8, mem reserved 30720 MB) | **fail** (t=15/30 missing) |

Raw samples: `phase-7-samples.tsv` (compact fields of each `/api/system/resources` response; full JSON was not exported — the route is session-fenced to the dashboard tab).

## Findings

1. **Daemon CPU regression under load.** At 8 sessions the daemon burns ~2 cores, not the ≤ 0.17 core the plan aimed for (and far above the 0.34-core baseline at lighter load). Phase 1's self-cost work does not hold under 8 concurrent sessions. Needs a profile (`/debug/pprof` or `go tool pprof` on the live daemon) under the same load — likely ingest of 8 live transcripts + the resources sampler + worktree scans.
2. **Lease queue non-empty while pool workers used = 0.** `leaseQueue` 1–4 throughout, `pool.workers.used` 0–1. Two leases with no session uuid (pid 6949/6950, 3 workers each, since 22:38Z) were held before the run started. Leases granted outside sessions may be starving the queue — worth checking against phase 4/9.
3. Free disk 12 GB (dropped 14.0 → 12.0 GB as 7 worktrees were created): the next 8-run dogfood should free disk first.
4. Load peaked 24.9 during worktree creation / first test runs (22:52), then settled to ~6–8.
