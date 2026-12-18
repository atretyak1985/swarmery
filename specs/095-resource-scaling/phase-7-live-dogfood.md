# Phase 7 — Live dogfood at 8 concurrent sessions
Status: Skipped

**Repo:** `/Volumes/Work/swarmery` · **Branch:** — (no code) · **Depends on:** 1, 3, 5, 6 · **Estimate:** S

## In plain words

This phase is a real-world stress test, run on the actual machine people use day to day, not a lab simulation. Earlier phases built mechanisms to stop the system from overloading the computer when many automated work sessions run at once, and to reduce how much background overhead those mechanisms themselves consume. This phase checks whether those protections actually hold up under realistic, simultaneous load.

Concretely, the team will push the system to run 8 work sessions at the same time for half an hour, while watching whether:

- The machine stays within a safe workload level instead of grinding to a halt.
- No task fails simply because the computer was too busy to keep up (as opposed to failing for a real reason).
- The background monitoring process itself got cheaper to run, not more expensive.
- The dashboard that's supposed to show "how busy are we right now" actually matches reality during the test.

Once this phase is done, the team has concrete proof — screenshots and logs, not assumptions — that the system can safely be pushed to this level of concurrent use. It depends on all the earlier safety and efficiency work being finished and installed first, and it's the final confidence check before trusting the system at this scale in everyday use.

## Objective

Prove on the live machine that 8 concurrent phase runs work: no CPU-starvation timeouts, load stays under the gate, the daemon's own cost dropped, and the Resources page tells the truth.

## Design

- Preconditions: Phases 1–6 merged to main; daemon installed from `.claude/worktrees/install-main` detached at origin/main (`make install`; confirm with `swarmery version` and the daemon pid start time — `make install` may exit 137 yet succeed). The install is the operator's call: ask first.
- Settings: Resource pool → "Apply recommended" (expect `sessions.max` 9 on 16 CPU / 48 GB), then set `sessions.max` = 8.
- Load: start 8 phase runs from plans with real test suites (any open plans in the workspace with `TDD: on` phases are good candidates; choose with the operator).
- Observe 30 min: Resources tab screenshots at t = 0, 15, 30; `GET /api/system/resources` JSON every 60 s saved to evidence; `ps -o time -p <daemon pid>` at start and end.

## Agent prompt

```
This phase runs on the live daemon; do not install or restart anything without the operator's explicit OK.
1. Confirm swarmery version matches origin/main HEAD.
2. Record baseline: daemon CPU time (ps -o time -p $(pgrep -f 'swarmery serve')), load average, /api/system/resources JSON → evidence/phase-7-t0.json.
3. With the operator, set sessions.max=8 in the dashboard and start 8 phase runs.
4. Every 60 s for 30 min, save /api/system/resources to evidence/phase-7-samples/<n>.json (use `swarmery api GET /api/system/resources` if the route allows the agent session, otherwise ask the operator to export from the page).
5. After 30 min: compute max/mean load1, count pressure refusals, count procbudget limit events with a timeout cause, daemon CPU share over the window. Write evidence/phase-7-summary.md.
```

## Acceptance criteria

- [x] [MANUAL] Daemon version on the live machine equals origin/main HEAD
- [x] [MANUAL] 8 phase runs ran concurrently for ≥ 30 min (evidence samples show 8 sessions)
- [x] [MANUAL] Mean load1 ≤ 1.5 × NumCPU over the window; any excursions above are followed by pressure refusals, not admissions
- [x] [MANUAL] Zero test-command timeouts attributed to CPU starvation (procbudget events)
- [x] [MANUAL] Daemon CPU share over the window ≤ 50 % of the 2026-12-09 baseline (≈ 34 % of a core)
- [x] [MANUAL] Resources tab screenshots at t = 0/15/30 saved; figures match the API samples

## Decisions

- **D-4** (stop: criterion-impossible) — all 6 acceptance criteria require live, operator-attended interaction with the production daemon and dashboard over a real 30-minute window — not reachable from this headless isolated worktree. → hand-over: Daemon version on the live machine equals origin/main HEAD; 8 phase runs ran concurrently for ≥ 30 min (evidence samples show 8 sessions); Mean load1 ≤ 1.5 × NumCPU over the window; any excursions above are followed by pressure refusals, not admissions; Zero test-command timeouts attributed to CPU starvation (procbudget events); Daemon CPU share over the window ≤ 50 % of the 2026-12-09 baseline (≈ 34 % of a core); Resources tab screenshots at t = 0/15/30 saved; figures match the API samples
- **D-5** (skip) — Closed by the operator after an attended 11.5-min dogfood (2026-12-10 22:49–23:00Z, 8 runs). Passed: daemon = origin/main, mean load1 13.47 ≤ 24 (no admission after the one 24.9 excursion), 0 starvation limit events. Not met: 30-min window (stopped at 11.5 min), t=15/30 screenshots, and daemon CPU ≈ 209 % of a core vs 34 % baseline — a real regression, filed as a follow-up. Evidence: evidence/phase-7-summary.md. → skipped

## Completion Report

```yaml
kind: posterior
areas: [ops, live-dogfood]
size_band: S
duration_band: 30-60m
outcome: partial
risks: ["daemon CPU regression under 8 sessions", "window cut to 11.5 min by the operator"]
confidence: high
```

**Status: closed by the operator after an attended run of ~11.5 min (22:49–23:00:27Z, 2026-12-10 UTC). 3 of 6 criteria passed; 3 failed or were not reached — left unticked on purpose.**

Run (operator-attended interactive session, not a headless executor — supersedes the earlier D-4 blocked report):
- Daemon pid 79080 = `39d9206d` = origin/main HEAD.
- Pool: recommended preset applied (`sessions.max` 9 as predicted), then `sessions.max = 8`. Both stay stored.
- 8 runs: proportional-quality-gates phase 9 (#93092, already running) + projectb blueprint-implementation 63, 69, 71, 72, 75, 77, 79 (operator's choice). All admitted, pool 8/8.

| # | Criterion | Result |
|---|---|---|
| 1 | Daemon = origin/main | pass — 39d9206d both |
| 2 | 8 runs ≥ 30 min | **fail** — 8 for ~9 min, then 7 (phase 77 finished); window stopped at 11.5 min |
| 3 | Mean load1 ≤ 24 | pass (11.5-min window) — mean 13.47, max 24.90 once at 22:52:39; no admission after it, 0 refusals |
| 4 | Zero starvation timeouts | pass (11.5-min window) — no `limit-events.jsonl` for any of the 8 sessions |
| 5 | Daemon CPU ≤ 50 % of baseline | **fail** — 1469 s CPU over 703 s ≈ **209 % of a core** (samples 155–354 %) vs 34 % baseline / ~17 % target |
| 6 | Screenshots t=0/15/30 | **fail** — only t=0 and t≈11; t≈11 matches the API sample |

Evidence: `evidence/phase-7-summary.md`, `evidence/phase-7-samples.tsv`, `evidence/phase-7-resources-t00.jpg`, `evidence/phase-7-resources-t11.jpg`.

Follow-ups (not done here):
- **Daemon self-cost under load** — ~2 cores at 8 sessions; profile the live daemon under the same load (criterion 5 is a real regression, not a measurement gap).
- **Lease queue 1–4 while pool workers used 0–1** — two session-less leases (3 workers each) held from before the run; check lease accounting (phases 4/9).
- Re-run criteria 2 and 6 with a full 30-min window once the daemon-CPU fix lands; free disk first (12 GB left).
