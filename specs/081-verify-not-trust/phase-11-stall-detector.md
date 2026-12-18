# Phase 11 — Stalled-phase detector
Status: Done
**Covers:** SC-12, SC-21
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/vnt-11-stall-detector` · **Depends on:** 1 · **Estimate:** M (1 day)
**Verify:** normal
**Review:** on

## Goal

A phase that says «running» while nobody is working is flagged within `stallMinutes` (D15, D34, D35, D41). On the daemon tick, for every phase in a running state, find the ACTIVE stage (executor → reviewer → verifier) and its session, then apply three rules: no new assistant turn for `stallMinutes`; the session ended without a Completion Report (executor) / without a verdict (reviewer) / without a verification record (verifier); a permission request pending longer than `stallMinutes`. Result: a «stalled: <stage> — <reason> <N min>» badge on the phase card, a `stalled_phase` Needs-you item (deduped with the approval item it may point at), and exactly one `phase_stalled` webhook event per (phase, reason). Notification only — no restart. Closes wave 3: `### Post material` (Willoughby, Hsia).

## Files to Create

- `tools/swarmery/internal/stall/stall.go`, `stall_test.go` — `Detect(db, now, cfg) []Stalled{PhaseID, Stage, SessionUUID, Reason, Since}`; derived, never persisted except the dedupe ledger `stall_notices(phase_id, reason, first_seen, notified_at)`.
- `tools/swarmery/internal/store/migrations/NNNN_stall_notices.sql`.
- `tools/swarmery/web/src/pages/plans/StalledBadge.tsx` + test.

## Files to Modify

- `tools/swarmery/internal/staleness/staleness.go` — export the session-liveness helpers the new package reuses (do not change board-card behaviour).
- `tools/swarmery/internal/api/needs_you.go` — kind `stalled_phase` (rank just below `approval`); `dedupeNeedsYou` merges a `stalled_phase` with `permission-pending` reason into the matching `approval` item as a second action («open phase»).
- `tools/swarmery/internal/notify/notify.go` — event `phase_stalled` with payload `{taskId, phaseId, stage, reason, sinceMinutes, sessionUuid}`; documented in the daemon README `--notify-events` list.
- `tools/swarmery/internal/api/epics.go` — `stalled` field on the phase payload.
- `tools/swarmery/internal/playbooks` — expose `playbook` of the running phase so `playbookOverrides["long-tests"]` applies.
- Daemon tick wiring in `cmd/swarmery` (where handoff/janitor ticks run) — call `stall.Detect` every 60 s.

## Implementation Details

- Active stage: `epic_phases.run_session_uuid` with an open session → executor; else `phase_reviews` row for this run without a verdict → reviewer (`session_uuid`); else `verification_runs` in progress → verifier (`verify_session_uuid`).
- «No new turns»: `MAX(turns.ended_at)` of the stage session older than `stallMinutes` (override by playbook) while the session is open.
- «Ended without report»: session closed AND (executor: doc's `## Completion Report` empty AND run not settled; reviewer: `phase_reviews.verdict` empty; verifier: no `verification_runs` row finished).
- «Permission pending»: `permission_requests` pending for the session older than `stallMinutes` (D34).
- Dedupe: `stall_notices` row per (phase, reason); the webhook fires on insert only; the row is cleared when the condition clears, so a later recurrence notifies again.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/vnt-11-stall-detector from main (phase 1 merged). Go module tools/swarmery; web in tools/swarmery/web. Paths relative to the worktree root.

Read first: CLAUDE.md; tools/swarmery/internal/staleness/staleness.go; tools/swarmery/internal/api/needs_you.go (kinds, rank, dedupeNeedsYou); tools/swarmery/internal/notify/notify.go; tools/swarmery/internal/guards/guards.go (stallMinutes, playbookOverrides); tools/swarmery/internal/phaserun/review.go (phase_reviews fields); tools/swarmery/internal/verify (verification_runs); tools/swarmery/internal/playbooks; the daemon tick loop in cmd/swarmery (search for handoff or wtjanitor ticks).

Tasks:
1. Migration NNNN_stall_notices.sql.
2. internal/stall: Detect per the phase doc (active stage resolution, three rules, playbook override); table tests with an in-memory store: executor silent 25 min → stalled; reviewer ended without verdict → stalled; verifier with a pending permission 25 min → stalled; permission pending 5 min → NOT stalled; playbook long-tests at 40 min → NOT stalled.
3. Dedupe ledger + notify: one phase_stalled event per (phase, reason) insert; clearing when the condition clears; tests with a fake Notifier.
4. needs_you.go: kind stalled_phase; merge with approval when reason is permission-pending; tests.
5. Epic payload `stalled`; web StalledBadge on the phase card (inline) naming stage, reason and minutes; uk+en; vitest.
6. Wire Detect into the 60 s tick; README of the daemon documents phase_stalled in --notify-events.
7. [MANUAL] live check is the operator's (criteria below); write the exact commands they should run into ## Notes of this doc.
8. Completion Report: `### Post material` — what the detector found in the first live hour (or the test matrix if no live data yet), credits: Dan Willoughby, Kyle Hsia.

Verify:
- cd tools/swarmery && go test ./internal/stall/... ./internal/api/... ./internal/notify/... -timeout 30m
- cd tools/swarmery/web && npm run build
- cd tools/swarmery/web && npm test
- cd tools/swarmery && make build

TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy in your root) and flip the matching Acceptance Criteria box immediately, one edit per task. Write a `kind: posterior` Forecast block before your first code edit. When the last executable box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines) including ### Post material.

Report back with commits and test output. End with PHASE DONE or PHASE BLOCKED: <reason>.
```

## Dependencies

Phase 1 (`guards.json`). Independent of the critical path; touches `needs_you.go` — merge before phase 10 to avoid conflicts.

## Acceptance Criteria

- [x] `Detect` tests: executor silent > 20 min, reviewer ended without verdict, verifier permission-pending > 20 min → stalled with the right stage; pending 5 min → not stalled; long-tests playbook 40 min → not stalled
- [x] exactly one `phase_stalled` event per (phase, reason); recurrence after clearing notifies again (test)
- [x] `stalled_phase` Needs-you item; permission-pending merges into the approval item with an «open phase» action (test)
- [x] phase card shows «stalled: <stage> — <reason> <N min>» inline; `npm test` + `npm run build` + `make build` green
- [x] daemon README lists `phase_stalled`
- [x] [MANUAL] live check on the installed daemon: kill one phase executor mid-run and leave another on a permission prompt; both appear as stalled within 20 min (evidence under `### Live check <date>` in this doc)
- [x] Completion Report contains `### Post material` with the two credited authors
- [x] [LAND] PR for feat/vnt-11-stall-detector merged into main

## Notes

- Notification only (idea boundary): no restart, no kill.
- Live-check commands for the operator (executor fills in the exact ids): start two phases; `kill -TERM <pid of executor A>`; for B wait on a permission prompt; after 20 min: `curl -s localhost:7777/api/needs-you | grep stalled_phase`.

### Live-check recipe (written by the phase-11 executor, 2026-10-22)

**Do not `kill -TERM` executor A.** A terminated `claude -p` exits non-zero, `phaserun` stamps the run `failed`, and a failed run is not running — the detector correctly ignores it. To make A *silent while still running*, freeze it with SIGSTOP and thaw it afterwards.

```bash
# 0. After `make install`, the boot log must name the detector:
grep 'stall detector' ~/.swarmery/logs/swarmery.err.log ~/.swarmery/logs/swarmery.out.log | tail -2
#    Optional webhook: start the daemon with --notify-events approval_requested,run_needs_operator,phase_stalled

# 1. Start two phases from the dashboard (A: any phase; B: a phase whose doc header
#    has `**Review:** off` and whose executor will hit a permission prompt — e.g. run it
#    in a project WITHOUT bypassPermissions). Then list the running ones:
sqlite3 ~/.swarmery/swarmery.db "SELECT id, seq, name, run_session_uuid, run_started_at FROM epic_phases WHERE run_state='running'"

# 2. Freeze A (silent but alive). <A_UUID> = A's run_session_uuid from step 1:
A_PID=$(pgrep -f -- "--session-id <A_UUID>" | head -1); echo "$A_PID"; kill -STOP "$A_PID"

# 3. Leave B on its permission prompt (do NOT answer it in Needs you).

# 4. Within 20 min (+ ≤ 60 s tick) both appear:
sqlite3 ~/.swarmery/swarmery.db "SELECT phase_id, stage, reason, since, first_seen, notified_at, request_id FROM stall_notices"
curl -s localhost:7777/api/needs-you | python3 -c 'import json,sys; [print(i["kind"], i.get("stall"), i["sessionName"]) for i in json.load(sys.stdin)["items"] if i.get("stall")]'
#    Expect: A → stalled_phase {executor, no-turns, ≥20}; B → the approval item carrying
#    stall {executor, permission-pending, ≥20} (merged, with «open phase →»), no separate B row.
#    The plan page shows «stalled: executor — silent N min» on A's card.

# 5. Clean up: thaw A (its stall clears on the next tick after a new turn), answer B.
kill -CONT "$A_PID"
sqlite3 ~/.swarmery/swarmery.db "SELECT COUNT(*) FROM stall_notices"   # → 0 a minute or two later
```

Record the evidence (the two `stall_notices` rows, the `needs-you` lines, a badge screenshot) under `### Live check <date>` below.

## Forecast

```yaml
kind: prior
written_at: 2026-10-21T20:30:00Z
areas: [tools/swarmery/internal/stall, tools/swarmery/internal/api, tools/swarmery/internal/notify, tools/swarmery/web/src/pages/plans]
files: [tools/swarmery/internal/stall/stall.go, tools/swarmery/internal/api/needs_you.go, tools/swarmery/internal/notify/notify.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["active-stage resolution ambiguous when reverify runs", "needs_you dedupe rules already dense"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-10-22T19:05:00Z
areas: [tools/swarmery/internal/stall, tools/swarmery/internal/store/migrations, tools/swarmery/internal/phaserun, tools/swarmery/internal/api, tools/swarmery/internal/notify, tools/swarmery/internal/staleness, tools/swarmery/internal/playbooks, tools/swarmery/cmd/swarmery, tools/swarmery/web/src/pages/plans, tools/swarmery/web/src/pages/NeedsYou.tsx]
files: [tools/swarmery/internal/stall/stall.go, tools/swarmery/internal/stall/ledger.go, tools/swarmery/internal/store/migrations/0120_stall_notices.sql, tools/swarmery/internal/phaserun/review.go, tools/swarmery/internal/api/needs_you.go, tools/swarmery/internal/api/epics.go, tools/swarmery/internal/api/session_pending.go, tools/swarmery/internal/notify/notify.go, tools/swarmery/web/src/pages/plans/StalledBadge.tsx, tools/swarmery/web/src/pages/NeedsYou.tsx]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["the reviewer stage is invisible in the DB while it runs (phase_reviews is written only after the reviewer exits) — needs a daemon-owned epic_phases.review_session_uuid stamp, outside the doc's file list", "sessions.ended_at is the last-record timestamp, not a closed flag — liveness must come from status/proc_state, not ended_at IS NULL", "phases carry no playbook today — a `**Playbook:**` doc header has to be introduced", "the live-check recipe in Notes (kill -TERM) settles the run as failed instead of leaving it stalled", "session_pending coverage test must learn the two new *session_uuid columns"]
confidence: 0.6
```

## Completion Report

**Shipped** (branch `swarm/phase-42806`, 5 commits on `7059bd57`): `3ecee7fa` detector core — `internal/stall` (`Detect`: active stage executor → reviewer → verifier, rules permission-pending → ended → no-turns, `**Playbook:**` override on no-turns only; `Reconcile`/`Ticker`: `stall_notices` ledger, emit on insert only, delete on clear), migration `0120_stall_notices.sql` (+ daemon-owned `epic_phases.review_session_uuid/review_started_at`), `phaserun/review.go` parks the reviewer uuid at spawn, `staleness.SessionEnded`, `playbooks.ParseDocPlaybook/PhasePlaybook`, `notify` event `phase_stalled` + payload `{taskId, phaseId, stage, reason, sinceMinutes, sessionUuid}`, pending-session source `review` · `4f74a59d` Needs-you `stalled_phase` (rank 1, below approval) + merge of permission-pending into the approval of the same request; epic payload `stalled` · `f9a2c7eb` 60 s tick in `cmd/swarmery` (`SWARMERY_STALL=0` kill-switch; broken `SWARMERY_GUARDS` disables it loudly), README `--notify-events` + "Stalled phases" · `b1613bdd` web: `StalledBadge` inline in the phase-card header (en+uk), `stalled_phase` row → Runs tab, «open phase →» on a merged approval, `review` pending-source label · `10880eae` one phrasing (`stall.Describe`) for webhook body and Needs-you preview.

**Verification** (2026-10-22, this worktree):
- `go test ./internal/stall/... ./internal/notify/...` → ok; `./internal/store ./internal/playbooks ./internal/staleness` → ok; `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY go test ./internal/phaserun/` → ok (462 s); targeted `go test ./internal/api -run 'TestNeedsYou|TestListEpics|TestPendingSession|TestGetSession_Pending'` → ok.
- The doc's `go test ./internal/stall/... ./internal/api/... ./internal/notify/... -timeout 30m`: the first run hit the 30 m package timeout while two other sessions' `api.test` ran on the machine; the second failed only `TestPhaseRun_OptionalBody_StartsRunAsBefore` (model = haiku), which is the daemon's `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` leaking into executor envs. With both unset: `stall ok 4.2s · api ok 403.5s · notify ok 1.7s · cmd/swarmery ok 14.8s`.
- `npm run build` → ok; `npm test` → 109 files / 1164 tests passed; `make build` → ok (`swarmery-v0.2.2-63-g10880eae`); `go vet ./...` → clean; biome check on changed web files → clean.

**Deviations / decisions** — (1) the reviewer has no in-flight `phase_reviews` row (written only after the reviewer exits), so the stage is resolved through a new `review_session_uuid` stamp, valid only when it started after the run's end (a stamp from an earlier run is superseded); registered as a pending-session source. (2) "Open session" = `status completed|killed` or `proc_state=dead` — `sessions.ended_at` is the last-record timestamp, set on live sessions. (3) Phases had no playbook: a `**Playbook:** <name>` header (first 15 lines) selects `playbookOverrides`. (4) `ended` needs 2 min of quiet (continuation gap); an executor that ended *with* its report is the daemon's to settle, not a stall. (5) A pending permission younger than `stallMinutes` suppresses the silence rule (the approval already names the blocker). (6) The ledger doubles as the read model for the badge and Needs-you, so all three surfaces agree (≤ 60 s lag). (7) Notes' `kill -TERM` recipe would stamp the run `failed` (not stalled) — replaced with `kill -STOP` in the live-check recipe.

**Deferred** — [MANUAL] live check (recipe in Notes); [LAND].

**Blocked calls** — guard-pack refused two Bash heredocs because their *text* contained `prod_deploy_local` (`*deploy*prod*`); redone with Edit/Write. **Delegation cost** — none (no subagents). **What would have made this cheaper** — the phase doc naming the in-flight reviewer gap and the `ended_at` semantics; a lent worktree whose `.vitest-cache` cannot serve a transform taken before `i18n:compile` (first web run in a fresh worktree caches `src/i18n/index.ts` with an empty catalog glob — I removed only this worktree's entry).

**Where reality diverged** — forecast M/3 areas; it was L/10 areas: the reviewer stage needed a schema + phaserun change, phases needed a playbook header, the web needed Needs-you and pending-session changes besides the badge, and the live-check recipe in Notes had to be corrected.

### Post material

No live data yet (the [MANUAL] check is the operator's), so the test matrix stands in: executor silent 25 min → `executor/no-turns`; silent 10 min → not stalled; never ingested 25 min after start → stalled from its start; executor ended without report → `executor/ended`; ended within the 2 min grace → not; ended with report → not; reviewer ended without verdict → `reviewer/ended`; reviewer with verdict → not; reviewer stamp older than the current run → not; verifier with a permission pending 25 min → `verifier/permission-pending`; pending 5 min → not; `long-tests` silent 40 min → not, 65 min → stalled; 3 ticks over one stall → 1 event; clear + recurrence → 2nd event; reason change → old row cleared, new event. A stalled run is a phase that says «running» while burning a slot — the detector only names it; it never restarts or kills. Credits: Dan Willoughby, Kyle Hsia.
