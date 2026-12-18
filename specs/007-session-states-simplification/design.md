# Design: session tri-state simplification (approved 2026-07-21)

## Problem

The dashboard exposes raw internals: 5 DB statuses (`active | idle | completed | waiting_approval | killed`) × 3 proc states (`running | orphaned | dead`) produce confusing combinations:

- `idle + running` renders a perpetual yellow "stale" badge — sessions whose Claude process is alive but quiet are capped at `idle` forever (`internal/ingest/status.go:96-98`) and never become "done".
- The Sessions chip shows `working · 17 h 32 min` — the duration is session age (`fmtSpan(startedAt, endedAt)`, `SessionCard.tsx:23`), not continuous work, and "working" only means "a transcript record landed < 2 min ago".
- The Overview hero counts `idle` sessions as "N agents are still working" (`Overview.tsx:45-62`), so abandoned-but-open terminals inflate the count and surface yesterday's sessions.

## Existing machinery (kept as-is, this design builds on it)

- **PID binding**: SessionStart hook posts the PID (`internal/api/prockill.go:60`, `pid_source='hook'`); a background cwd scan binds unbound sessions (`internal/procwatch/ticker.go:135`, `pid_source='scan'`).
- **Liveness ticker**: every 30 s procwatch verifies each live session's process (command contains "claude", start-time PID-reuse guard); dead process ⇒ `status='completed'` (`ticker.go:82-85`).
- **Kill**: `POST /api/sessions/{id}/kill` — SIGTERM, 5 s escalation to SIGKILL (`SWARMERY_KILL_ESCALATION`), identity re-check before each signal, eager `status='killed'` + `session_updated` push.
- **`sessions.ended_at` is "last activity"**: ingest advances it to the newest record timestamp on every batch (`internal/ingest/ingest.go:356-357`), even for live sessions. So "quiet time" is computable client-side from the existing DTO.

## Decision 1 — three derived UI states, no DB migration

DB statuses and `proc_state` stay untouched (history, analytics, ingest invariants).
One shared frontend helper `sessionState(session, nowMs)` in `web/src/lib/sessionState.ts` returns:

| State | Rule (first match wins) |
|---|---|
| `done` | `status ∈ {completed, killed}` |
| `running` | `status ∈ {active, waiting_approval}`, or quiet < 30 min |
| `stuck` | quiet ≥ 30 min AND process alive (`procState ∈ {running, orphaned}`) |
| `done` (fallback) | quiet ≥ 30 min AND process not alive (untracked sessions ahead of the server's decay tick) |

`quiet = nowMs − Date.parse(endedAt ?? startedAt)`. `STUCK_AFTER_MS = 30 * 60_000` (matches the existing idle→completed threshold).

Why frontend-derived, not a new DTO field: "stuck" is a function of the current time; a server-computed field would go stale between fetches unless we add a new WS event for the 30-min boundary. Pages already re-render on 30 s timers; a local recompute is always fresh.

Rejected alternatives:
- **DB migration to 3 statuses** — breaks history/analytics/ingest for cosmetics.
- **Backend-derived DTO field** — stale-between-fetches, needs new WS traffic.

## Decision 2 — killed sessions count as `done`, keep a red "killed" marker

No fourth state in counts, grouping, or filters — killed is `done`. Visually the chip/ring stays red and reads `killed` so an operator kill is never mistaken for a natural finish (DB status preserved).

## Decision 3 — two actions

1. **Kill** (existing, unchanged semantics): for `stuck` sessions with a PID — SIGTERM→SIGKILL escalation, `status='killed'`.
2. **Stop** (new): `POST /api/sessions/{id}/stop` for `running` sessions (and `stuck` sessions without a PID):
   - If PID is known and proc alive and the identity guard passes → SIGTERM + the same `escalateKill` goroutine.
   - Always (even with no PID / signal failure path aside) → `status='completed'`, `proc_state='dead'`, `proc_checked_at=now`, `ended_at=COALESCE(ended_at, now)`, publish `session_updated`, HTTP 202.
   - 409 only when the session is already `completed`/`killed`; 404 when the id is unknown.
   - Note `completed` is deliberately NOT terminal in ingest (unlike `killed`): if a "stopped" session produces new transcript records, it legitimately resurrects to `active`.

## UI mapping

- **SessionCard / Sessions**: chip = `working · <time since start>` (green) / `stuck · quiet <duration>` (amber) / `done` (+ `killed` marker when applicable). The `stale` ProcBadge kind is removed (superseded by `stuck`); `orphaned`/`dead` badges stay. Buttons: `running` → Stop (+ Kill secondary), `stuck` → Kill primary (Stop shown when no PID).
- **Overview hero**: "N agents are still working" counts only `running`; `stuck` gets its own sentence fragment ("M stuck") linking to Sessions. `idle` no longer counts as working.
- **Spine**: row kind derives from the same helper (`running`→green pulse, `stuck`→amber, `done`→dim, killed→red ring stays).
- **SessionDetail**: Stop button next to the existing Kill in the header.
- Pages using the helper re-derive on a 30–60 s local tick (Overview already has one) so `stuck` appears without new WS events.

## Testing

- Go: table-driven handler tests for `/stop` in `internal/api/prockill_test.go` style (with PID+alive, no PID, PID reused, already-finished → 409, unknown id → 404). CI coverage floor 70% must hold.
- Web: no test runner exists — `npm run build` (`tsc --noEmit`) plus manual browser verification of the three states and both actions.
