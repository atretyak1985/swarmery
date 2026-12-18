# Phase 5 — Auto mode classifier outage signal

Status: Done
**Repo:** /Volumes/Work/swarmery · **Branch:** the run branch the daemon mints off `main` after phases 1 and 3 are merged (manual run: `feat/inbox-triage-5-auto-mode-signal`) · **Depends on:** 1, 3 · **Estimate:** 0.5–1 day
**Covers:** SC-14

## Goal

Make an outage of Claude Code's server-side auto mode classifier visible the
moment it happens: a health field, and one Inbox alert per burst. The cause is
external and is not fixed here; run behaviour does not change.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/automode/automode.go` + `automode_test.go` (counting, evaluation, ticker).
- Modify `tools/swarmery/internal/api/health.go` — `autoModeClassifier` on `healthDTO`.
- Modify `tools/swarmery/internal/api/alerts.go` (created by phase 3) — add the rule to `AlertRules`.
- Modify `tools/swarmery/cmd/swarmery/main.go` — start the ticker next to the plugin-drift ticker.
- Modify `tools/swarmery/web/src/pages/health/Health.tsx` and the health type in `web/src/api/types.ts`; the Inbox `alert` kind from phase 3 renders the new rule without an action button.
- Modify `tools/swarmery/docs/guides/` — the guide that documents `/api/health` fields.

## Implementation Details

**What was found (2026-09-30, live DB, read-only).** Sessions that "stopped
because the permission check stopped returning verdicts" hit this tool error:

> The server-side auto mode classifier gave no verdict (error), so auto mode
> cannot determine the safety of Bash. This is a transient failure of the check…

or the variant "(the response ended before its verdict arrived)". It is Claude
Code's own classifier, not `internal/approvals` or the hook shim. Two weeks of
`events`: 17 rows — 16 on 2026-09-28 across 5 sessions, 1 on 2026-09-24. After
about ten consecutive failures the turn ends by itself (session `80af0d63`,
2026-09-28T08:42Z).

**Matcher.** The rows are already ingested: `events.type='tool_call'`,
`status='error'`, the text inside `payload`. No parser change. `automode.Count`
runs one bounded query that rides `idx_events_type (type, ts)`:

```sql
SELECT count(*), count(DISTINCT session_id), max(ts)
  FROM events
 WHERE type = 'tool_call' AND ts >= ? AND status = 'error'
   AND payload LIKE '%' || ? || '%'   -- claudeprobe.AutoModeNoVerdictMarker
```

Confirm the stored `ts` format first so the lower bound compares correctly.

**Health.** `healthDTO` gains

```go
AutoModeClassifier healthAutoMode `json:"autoModeClassifier"`
// {noVerdictLastHour int, sessionsLastHour int, lastAt *string, alerting bool}
```

computed best-effort like `pluginDriftCounts` (a failed query leaves zero
values, never a 500) and cached in memory for 30 s so the sidebar's health poll
does not scan on every request.

**Alert.** A ticker (60 s, same shape as `plugindrift.Ticker`) calls
`automode.Evaluate(db, now)`:

- count in the last 10 minutes ≥ `SWARMERY_AUTOMODE_ALERT_MIN` (default 3) →
  `findings.Upsert(db, "auto-mode-classifier", "auto_mode_no_verdict", "warn", msg)`
  with a fixed-shape message: "N permission checks got no verdict in the last
  10 minutes across M sessions — Claude Code's server-side classifier is failing;
  affected sessions pause until it recovers."
- count in the last 30 minutes == 0 → `findings.Resolve`.

`Upsert` is keyed on (target, rule), so a burst is one row and one Inbox item
however many ticks see it. Add `auto_mode_no_verdict` to `AlertRules`.

**Labelling.** Rule R2 in phase 2 already gives such a session
`failure_cause=api-error`; nothing to add here.

## Copy-paste Agent Prompt

```
You are executing phase 5 of the plan "inbox-triage-fixes" in the swarmery repo
(control plane: tools/swarmery, Go + React). Phases 1 and 3 must be on your
base: `grep -rn "AutoModeNoVerdictMarker" tools/swarmery/internal/claudeprobe`
and `grep -n "AlertRules" tools/swarmery/internal/api/alerts.go` must both hit;
if either misses, stop and report a stale base.

Read first: internal/api/health.go; internal/api/alerts.go;
internal/plugindrift/ticker.go (the ticker shape to copy);
internal/findings/findings.go; cmd/swarmery/main.go where the plugin-drift
ticker starts; web/src/pages/health/Health.tsx; web/src/pages/inbox/*.

Safety: ~/.swarmery/swarmery.db is READ-ONLY.

Tasks
1. Confirm the data shape on the live DB (read-only), and note the ts format:
   sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT ts, status, substr(payload,1,200) FROM events WHERE type='tool_call' AND status='error' AND ts >= '2026-09-28' AND ts < '2026-09-29' AND payload LIKE '%auto mode classifier gave no verdict%' LIMIT 3"
2. internal/automode: Count, Evaluate, Ticker, with a clock seam.
3. Health field with the 30 s cache; ticker wiring in main.go; AlertRules entry.
4. Web: a Health page row (count last hour, sessions, last seen, an "alerting"
   state) and generic rendering of the alert in the Inbox.
5. Docs: the /api/health field in the matching guide.
6. Tests: TestCountMatchesBothVariants, TestCountIgnoresOtherErrors,
   TestCountRespectsWindow, TestEvaluateRaisesOneAlert (three ticks over one
   burst leave one unresolved finding), TestEvaluateBelowThresholdNoAlert,
   TestEvaluateResolvesAfterQuiet, TestHealthAutoModeField,
   TestHealthSurvivesQueryError.
7. Backtest: run the count for 2026-09-28 on the live DB and confirm it
   reproduces 16 events in 5 sessions; put the command and output in the report,
   together with the root-cause paragraph from this doc's "What was found".

Verify (from <root>/tools/swarmery)
  go vet ./...
  go test ./internal/automode/... ./internal/api/...
  make build
  (cd web && npm run build)
  sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT count(*), count(DISTINCT session_id) FROM events WHERE type='tool_call' AND status='error' AND ts >= '2026-09-28' AND ts < '2026-09-29' AND payload LIKE '%auto mode classifier gave no verdict%'"

TICK CONTRACT — the platform renders this doc live. At phase start flip
`Status:` to `In progress`. Before your first code edit add a `kind: posterior`
yaml block beside the prior in `## Forecast`. The moment a task's verification
passes, edit THIS phase doc by the path your execution contract gave you (never
an absolute path outside your root) and flip each criterion it satisfies
`- [ ]` → `- [x]`, one edit per task, never batched, never for an unmet
criterion. When the last box is ticked fill `## Completion Report` (≤ 50 lines):
what shipped, commits, verification output, deviations, then **Blocked calls**,
**Delegation cost**, **What would have made this cheaper** (one sentence) — each
written out even when "none".

Report back: commits, test output, the backtest numbers. Do not push, open a PR
or merge unless your run contract says so.
```

## Dependencies

Phase 1 (`AutoModeNoVerdictMarker`) and phase 3 (`GET /api/alerts`, `AlertRules`, the Inbox `alert` kind) merged into the base.

## Acceptance Criteria

- [x] **5.1** `go test ./internal/automode -run 'TestCount'` passes: both error variants match, other tool errors do not, the window bound holds.
- [x] **5.2** `go test ./internal/automode -run 'TestEvaluate'` passes: a burst over three ticks leaves exactly one unresolved `auto_mode_no_verdict` finding; below the threshold none; 30 quiet minutes resolve it.
- [x] **5.3** `go test ./internal/api -run 'TestHealthAutoModeField|TestHealthSurvivesQueryError'` passes and the field is `autoModeClassifier` with `noVerdictLastHour`, `sessionsLastHour`, `lastAt`, `alerting`.
- [x] **5.4** The backtest query in the Verify block returns `16|5` for 2026-09-28, recorded in the Completion Report with the root-cause paragraph.
- [x] **5.5** `cd web && npm run build` succeeds with the Health row and the alert rendering; `go vet ./...` and `make build` succeed; the gated coverage stays ≥ 70%.

## Notes

- The health query must stay bounded to the last hour; an unbounded `LIKE` over
  `events` (the DB is ~900 MB) took seconds in the triage session.
- Auto-resume of headless runs was considered and rejected for this plan: it is
  unproven that headless runs use auto mode at all.

## Forecast

```yaml
kind: prior
written_at: 2026-09-30T12:45:00Z
areas: [tools/swarmery/internal/automode, tools/swarmery/internal/api, tools/swarmery/cmd/swarmery, tools/swarmery/web/src/pages/health]
files: [tools/swarmery/internal/automode/automode.go, tools/swarmery/internal/api/health.go, tools/swarmery/internal/api/alerts.go, tools/swarmery/web/src/pages/health/Health.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["events.ts format may not compare lexicographically with an RFC3339 bound", "the alert threshold is tuned on one burst", "cmd/swarmery wiring is outside the coverage gate"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-09-30T14:20:00Z
areas: [tools/swarmery/internal/automode, tools/swarmery/internal/api, tools/swarmery/cmd/swarmery, tools/swarmery/web/src/pages/health, tools/swarmery/web/src/pages/inbox, tools/swarmery/web/src/api, tools/swarmery/docs/guides]
files: [tools/swarmery/internal/automode/automode.go, tools/swarmery/internal/automode/automode_test.go, tools/swarmery/internal/api/health.go, tools/swarmery/internal/api/health_automode_test.go, tools/swarmery/internal/api/handlers.go, tools/swarmery/internal/api/alerts.go, tools/swarmery/cmd/swarmery/main.go, tools/swarmery/web/src/api/types.ts, tools/swarmery/web/src/api/alerts.ts, tools/swarmery/web/src/pages/health/Health.tsx, tools/swarmery/web/src/pages/health/healthModel.ts, tools/swarmery/web/src/pages/inbox/inboxModel.ts, tools/swarmery/web/src/pages/inbox/InboxDetail.tsx, tools/swarmery/docs/guides/guide-dashboard.md]
size_band: M
duration_band: 45m-2h
outcome: done
risks: ["events.ts is stored as 24-char millisecond UTC (2026-09-28T06:38:21.896Z) — a whole-second RFC3339 bound would sort AFTER same-second rows, so the bound must be formatted with .000Z", "vitest is not installed in the lent node_modules, so the web unit tests I touch cannot be run here", "no guide documents /api/health fields; the field goes into guide-dashboard.md's Health section", "the payload LIKE also matches a failed tool call whose INPUT quotes the marker (a session investigating this very error)"]
confidence: 0.8
```

## Completion Report

**Shipped** (headless plan run, 2026-09-30; commit `e9f234b3` on `swarm/plan-566`, not pushed). 19 files: 3 created (777 lines), 16 modified (+364/−15).
- `internal/automode`: `Count` (one bounded query over ingested `tool_call` errors carrying `claudeprobe.AutoModeNoVerdictMarker`, riding `idx_events_type`), `Evaluate` (≥ `SWARMERY_AUTOMODE_ALERT_MIN`, default 3, in 10 minutes → one `auto_mode_no_verdict` warn finding on target `auto-mode-classifier`; 0 in 30 minutes → resolved) and a 60 s `Ticker` started in `cmd/swarmery/main.go` after the plugin-drift block.
- `/api/health`: `autoModeClassifier {noVerdictLastHour, sessionsLastHour, lastAt, alerting}`, best-effort (a failed read leaves zero values), cached 30 s on the `Handler`.
- `AlertRules` gains the rule; the Inbox `alert` kind renders it with no action button (same path as phase 3's breaker alert). Health page row. `docs/guides/guide-dashboard.md` documents the field and the alert.

**Root cause (from "What was found", re-confirmed read-only).** Sessions that "stopped because the permission check stopped returning verdicts" hit the tool error "The server-side auto mode classifier gave no verdict (error), so auto mode cannot determine the safety of Bash…" (or "(the response ended before its verdict arrived)"). It is Claude Code's own server-side classifier, not `internal/approvals` or the hook shim; the cause is external and is not fixed here. Run behaviour is unchanged.

**Verification** (controller, on the plan tree):
```
go test ./internal/automode -run 'TestCount|TestEvaluate'   → 6/6 PASS
go test ./internal/api -run 'TestHealthAutoModeField|TestHealthSurvivesQueryError' → PASS (+ZeroWhenQuiet, +IsCached)
go vet ./...  → clean;  copy-docs + build-go → ok;  web: tsc --noEmit + vite build → ✓
$ sqlite3 -readonly ~/.swarmery/swarmery.db "SELECT count(*), count(DISTINCT session_id) FROM events WHERE type='tool_call' AND status='error' AND ts >= '2026-09-28' AND ts < '2026-09-29' AND payload LIKE '%auto mode classifier gave no verdict%'"
16|5
```
Gated coverage 83.6% (executor, CI formula, `-skip TestHealStale`; `automode` 95.5%); re-measured on the integrated tree in phase 8. Review (@code-reviewer): SPEC PASS, QUALITY PASS, 4 MINOR.

**Deviations.** `events.ts` is stored as 24-char millisecond UTC, so the window bound is formatted `…05.000Z` (a whole-second RFC 3339 bound would drop the rows of its own second; pinned by `TestCountRespectsWindow`). `alerting` means "the finding is open" (read from `config_lint_findings`), so health and the Inbox cannot disagree. The cache adds one field in `internal/api/handlers.go`. No guide documented `/api/health` fields, so the text went into `guide-dashboard.md`.

**Found.**
- **The session the doc cites would not alert.** `80af0d63` has 3 stored refusals and only one in the ten minutes before its turn ended; at the default threshold 2026-09-28 yields exactly one alert (the 06:38 burst: 9 refusals, 2 sessions). Whether one turn-stopping refusal should alert is a product call (`SWARMERY_AUTOMODE_ALERT_MIN=1` does it).
- The matcher is `payload LIKE`, as the doc prescribes, so a failed tool call whose *input* quotes the marker would count (none in the live DB); phase 2's rule R2 matches on the result only. A follow-up could anchor on `json_extract(payload,'$.result')`.
- The alert text goes stale while a burst tails off (row left alone between the two thresholds, as designed); a failed health read is not logged; the Health page adds a second 60 s health poll.

**DEFERRED:** viewing the Health row and the Inbox alert in a browser; the five edited web test files were not run (vitest is not in the lent `node_modules`).

**Where reality diverged.** It matched the prior (M, ~25 min); the prior's first risk — `events.ts` not comparing with an RFC 3339 bound — was real and is handled.

**Blocked calls:** none (executor or controller).

**Delegation cost:** @implementation-agent 24 min 52 s (277k tokens, 173 tool calls); @code-reviewer 2 min 8 s (111k tokens). Dollar cost not reported by the platform.

**What would have made this cheaper:** Nothing, it was already minimal.
