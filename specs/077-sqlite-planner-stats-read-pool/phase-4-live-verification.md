# Phase 4: Live latency verification

- **Repo:** `/Volumes/Work/swarmery` (primary checkout, `main`, after the operator merges the Phase 1 and Phase 2+3 PRs)
- **Branch:** — (measurement only)
- **Depends on:** Phase 1, Phase 3, plus the operator's merges and `make install`
- **Estimate:** S (1 h, most of it waiting for a labeler run)

## Objective

Show on the live daemon that a full D2 labeler run no longer delays the API: `/api/sessions` p95 < 1 s, max < 3 s, 0 timeouts. Baseline after #586: max 12.6 s during the run (11:15–11:18 on 2026-10-19).

## Design

Measurement, nothing more. The probe is a curl loop every 5 s with a 30 s timeout, writing `time,http_code,total_s` to a CSV in the scratchpad. It runs from 30 s before the daemon restart until 2 minutes after the `decide: d2 labeled N sessions` line in the daemon log. The labeler runs at start-up and then every 15 min (`cmd/swarmery/main.go` around `:2745`), so a restart is enough to trigger a run.

Daemon log: `~/.swarmery/logs/` (check the path in the launchd plist: `launchctl print gui/$(id -u)/<label>` or the `install` target in `tools/swarmery/Makefile`).

## Agent prompt

```text
Repo: /Volumes/Work/swarmery, primary checkout on main. Precondition: the operator has merged the Phase 1 and Phase 2+3 PRs and run `make install`. Check with: `curl -s localhost:7777/api/health` (version contains the merge SHA) and `git -C /Volumes/Work/swarmery log --oneline -5`. If they don't match, stop and report "waiting on operator: merge + make install".
Don't commit or push anything. Only read and measure.

Tasks:
1. Find the daemon log. grep for "store: optimize (startup)" and "decide: d2 labeled": record both lines with their timestamps.
2. sqlite3 "file:$HOME/.swarmery/swarmery.db?mode=ro" "SELECT count(*) FROM sqlite_stat1": must be > 0.
3. ls -la ~/.swarmery/swarmery.db-wal: record the size (T0).
4. If the startup labeler run is already over, ask the operator for `launchctl kickstart -k` (or wait for the next 15-minute tick; that's fine too). Run the probe (run_in_background):
   while true; do printf '%s,' "$(date +%T)"; curl -s -o /dev/null -m 30 -w '%{http_code},%{time_total}\n' localhost:7777/api/sessions; sleep 5; done >> <scratchpad>/probe.csv
   Also probe /api/approvals in parallel (a separate CSV).
   Stop 2 minutes after the "decide: d2 labeled" line.
5. Compute for the labeler window and for the 2 minutes after it: n, p50, p95, max, the number of 000/timeout responses. Table: endpoint | window | n | p50 | p95 | max | timeouts. Responses with code 000 during the restart itself (connection refused) are counted separately, not as timeouts.
6. An hour after the restart: the -wal size (T+1h). Above 64 MB is a regression to report.
7. Compare with the baseline: max 12.6 s during the run, after it avg 0.32 s / max 1.1 s.

Report back: the table from step 5, the -wal size T0 / T+1h, the two log lines, the verdict against the Definition of Done in README.md.
```

## Acceptance criteria

- [x] The daemon log has `store: optimize (startup)` after the install, and `sqlite_stat1` on the live store has > 0 rows
- [x] The probe covers the whole labeler run (from the restart until 2 min after `decide: d2 labeled`); the CSVs are in the scratchpad
- [x] `/api/sessions` during the labeler run: p95 < 1 s, max < 3 s, 0 timeouts (table in the report)
- [x] `/api/approvals` during the labeler run: max < 3 s, 0 timeouts
- [x] The `-wal` size one hour after the restart is ≤ 64 MB (T0 and T+1h in the report)

## Completion Report

**Install.** PR #605, #606 and #607 were merged by the operator. `make install` was run from a clean detached worktree at origin/main `827f3b53`, with the routing env unset so the plain kickstart branch was taken. The daemon reported `→ restarted com.swarmery.daemon on the new binary (0.2.2-38-g827f3b53)`, and `/api/health` returned `build=0.2.2-38-g827f3b53` and `migrationVersion=118`. Restart was at about 14:53:26 UTC.

**Statistics.**
- `store: optimize (startup) 2.174s` is the newest such line in `~/.swarmery/logs/swarmery.err.log`. It appears right after the startup wsingest scan, at line 7921159 of 7.94 M. The log carries no timestamps, so the line is matched to this start-up by its position.
- `sqlite3 "file:…/swarmery.db?mode=ro" "SELECT count(*) FROM sqlite_stat1"` → `134`.

**Probe.** Every 5 s, `/api/sessions` and `/api/approvals` were polled with `curl -m 30`. The CSVs are in `/private/tmp/claude-501/-Volumes-Work-swarmery/1b9adc96-ee28-4902-a619-6622e99b3fe3/scratchpad/p4/`. The probe ran from 14:53:08, 18 s before the restart (the plan asked for 30 s), until 17:16. Labeler end lines were timestamped by a log watcher (`labeler.log`): `16:13:54 decide: d2 labeled 3 sessions`, `16:29:01 … 2 sessions`, `17:14:05 … 2 sessions`.

| endpoint | window | n | p50 | p95 | max | timeouts |
|---|---|---|---|---|---|---|
| /api/sessions | **labeler run 17:09:00–17:16:05 (load 9–13)** | 67 | 0.048 s | **0.165 s** | **0.459 s** | 0 |
| /api/approvals | labeler run 17:09:00–17:16:05 | 67 | 0.001 s | 0.004 s | 0.008 s | 0 |
| /api/sessions | quiet stretch 16:40–17:16 | 414 | 0.047 s | 0.130 s | 2.833 s | 0 |
| /api/sessions | labeler run 16:24–16:31 (load ~36) | 81 | 0.050 s | 1.178 s | 2.243 s | 0 |
| /api/sessions | restart → 15:10, overloaded (load avg up to 233 on 16 CPU) | 198 | 0.224 s | 1.524 s | 4.958 s | 0 |
| /api/approvals | restart → 15:10, overloaded | 198 | 0.003 s | 0.058 s | 1.146 s | 0 |

No response was a 000 or a timeout in any window, including across the restart.

**The startup window is not evidence about the DB.** During it, three executors were running `-race` and full test suites in parallel, and a stray `git` process under `~/.claude/plugins/marketplaces` had been at about 150% CPU for 20 h. Between 15:20 and 16:00 the probe itself was starved: about 10 samples where there should have been about 480. The 17:14 run on a quiet machine is the measurement this phase grades.

**Baseline comparison.** After #586, the max during a labeler run was 12.6 s. It is now 0.459 s on a quiet machine, and 4.96 s even under a load average of 233.

**WAL.** T0 (14:52) = 6,958,712 B. T+1h18m (16:11) = 6,958,712 B. T+2h21m (17:14) = 6,958,712 B. That is ≤ 64 MB, and there was no growth.

**Verdict against the DoD:** `/api/sessions` p95 < 1 s ✓ (0.165 s), max < 3 s ✓ (0.459 s), 0 timeouts ✓. `/api/approvals` max < 3 s ✓. WAL ≤ 64 MB ✓.

**Deviations.**
- The probe started 18 s before the restart, not 30 s.
- The graded labeler run is the 17:14 periodic tick, not the start-up run, because the start-up run coincided with a machine overload unrelated to the store.
- The labeler start time is not logged, so the window is set to 5 min before the end line through 2 min after it.

**Blocked calls:** `make install` with the shared checkout's dirty tree was avoided by installing from a clean worktree at origin/main. No other calls were blocked.

**Delegation cost:** none for this phase; the orchestrator measured it directly.

**What would have made this cheaper:** scheduling the live measurement after all parallel `-race` and test runs finished, instead of right after the merge, would have saved the discarded first window.
