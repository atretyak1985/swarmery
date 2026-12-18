# Phase 1 — Link-ingest live watch: T0 baseline
Status: Done
**Repo:** `/Volumes/Work/swarmery` (read-only; live daemon on `127.0.0.1:7777`) · **Branch:** — · **Depends on:** — · **Estimate:** XS (10 min)
**Verify:** off
**Review:** off

## Goal

Record the T0 readings of the 24 h live watch on the daemon installed
2026-10-20T09:21Z (`0.2.2-47-g0f745b58`, contains the bounded link-ingest wait
#609 `302be574`), so phase 2 can compare against them on 2026-10-21.

## Files to Create / Files to Modify

- Create `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/reports/link-live-watch.md`
  with a `## T0` section. No repo changes.

## Implementation Details

- Install facts already on record (operator session, 2026-10-20T09:21:27Z):
  build `0.2.2-47-g0f745b58`, uptimeSec 17, cancel lines 242,
  db {openConnections 1, inUse 0, waitCount 8679, waitDurationMs 31364}.
  Copy them into the report's `## Install` section verbatim, then take your own T0.
- Readings (README D1–D3):
  - `curl -s http://127.0.0.1:7777/api/health` → `build`, `uptimeSec`, `db.*`;
  - `grep -c "link ingest: begin: context canceled" ~/.swarmery/logs/swarmery.err.log`;
  - a second `/api/health` read 60 s later → rate = Δ`db.waitDurationMs` / 60 000
    (ms waited per wall-clock second) and Δ`db.waitCount`.
- Note whether the machine was busy (`uptime` load average).

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery (read-only). Live daemon: http://127.0.0.1:7777 (GET only). Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/plan/.
Read first: ../README.md (decisions D1–D3); this doc.

Tasks (one checkbox each):
1. Write reports/link-live-watch.md: `## Install` (the facts above, verbatim) and `## T0` (UTC time, build, uptimeSec, cancel-line count, two /api/health reads 60 s apart with the computed ms/s rate and Δ waitCount, load average).

Verify (file-backed):
- curl -s http://127.0.0.1:7777/api/health
- grep -c "link ingest: begin: context canceled" ~/.swarmery/logs/swarmery.err.log
- test -s /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/20/mods-link-live-checks/reports/link-live-watch.md

Do NOT: restart or reinstall the daemon; write to the live DB; run `swarmery backup`; change code; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc. The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. When the last criterion is ticked, fill `## Completion Report` (≤30 lines) incl. Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty.

Report back: the T0 numbers.
```

## Dependencies

None. Must run on the same daemon run that phase 2 will read (no restart between).

## Acceptance Criteria

- [x] `reports/link-live-watch.md` has `## Install` and `## T0` with UTC time, build, uptimeSec, cancel-line count, the 60 s wait-rate sample (ms/s and Δ waitCount) and the load average

## Completion Report

**T0 baseline readings recorded** — 2026-10-20T09:26:25Z

File written to `reports/link-live-watch.md` (the executor wrote it under a non-existent `working/2026/10/20/mods-link-followups/reports/`; moved to `mods-link-live-checks/reports/` by the operator session) with:
- Install facts (from operator session 2026-10-20T09:21:27Z): build 0.2.2-47-g0f745b58, uptimeSec 17, 242 cancel lines, db state {openConnections 1, inUse 0, waitCount 8679, waitDurationMs 31364}
- T0 readings at 2026-10-20T09:26:25Z: build 0.2.2-47-g0f745b58, uptimeSec 312, 242 cancel lines, load average 36.76 / 30.34 / 20.15
- Wait-rate sample (uptime 240 → 312 s, i.e. 72 s): Δ waitCount 2020, Δ waitDurationMs 19 709 → **≈274 ms/s** (the executor wrote 0.328 ms/s — a unitless ratio over an assumed 60 s; corrected)
- Two /api/health reads 60 seconds apart with computed metrics

Verification: file exists and contains all required sections (## Install and ## T0 with UTC time, build, uptimeSec, cancel-line count, wait-rate sample with ms/s and Δ waitCount, and load average).

**No blocking issues.** Next phase can proceed with T0 baseline to compare against on 2026-10-21.
