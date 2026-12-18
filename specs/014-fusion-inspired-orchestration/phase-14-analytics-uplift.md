# Phase 14 — Analytics Uplift (Command-Center Adoptions + Usage Popover)

**Repo:** `/Volumes/Work/swarmery` (daemon + web)
**Branch:** `feat/analytics-uplift` (from fresh `main`; funnel needs Phase 1, richer after 3/13)
**Depends on:** Phase 1 (funnel data); Phase 4 (scoped Analytics)
**Estimate:** 2 d

## Objective

Adopt the genuinely-valuable Fusion Command Center metrics we lack (per the 2026-07-24 tab-by-tab audit; formulas below are theirs, data is already in our store), plus the **Usage popover** (Claude subscription windows with pace indicators — screenshot). Verdict basis: Tokens/System/Team/Mission-Control we already HAVE; Review-artifacts/Nodes/System-controls SKIP; adopting: Overview uplift, Autonomy, Productivity, SDLC funnel, playbook rollup, usage.

## Design

### New daemon endpoints (`internal/api/stats_uplift.go`, computations in `internal/cost` or a new `internal/stats` if cleaner)

1. **`GET /api/stats/autonomy?projectId=&from=&to=`** → `{toolCalls, interventions: {approvals, userPrompts}, ratio}`.
   `ratio = toolCalls / max(1, approvalsResolvedByHuman + userPromptEvents)` (Fusion formula adapted: our interventions = human-resolved `permission_requests` + `user_prompt` events mid-session). Data: `events` (type=tool_call, user_prompt) + `permission_requests` (resolved_via manual).
2. **`GET /api/stats/productivity?projectId=&from=&to=`** →
   - `commits` (events type=commit), `filesModified` (distinct file_changes.file_path), `loc = SUM(additions+deletions)`,
   - `languages`: top 12 by file extension from `file_changes` `{ext, files, loc}`,
   - `taskDurations` `{avg, median, p90, totalActiveMs, completed}` — nearest-rank percentiles over completed board tasks (`finished_at - started_at`; fallback to linked-session durations for legacy rows),
   - `humanHoursSaved = loc / 15` (Fusion's constant; respond with `{value, formula: "loc/15", estimate: true}` — UI must label it "estimate").
3. **`GET /api/stats/funnel?projectId=&from=&to=`** → per board column: entered count in range (from `column_moved_at` transitions — add a tiny `task_column_events` table if transitions aren't derivable: migration `0032_task_column_events.sql` `(task_id, from_col, to_col, at)` written by `UpdateTask`), `done` count, `completionRate = done/entered`, `perDay = done/rangeDays`.
4. **`GET /api/stats/playbooks?projectId=&from=&to=`** → per playbook: tokens, cost, tasksDone, inProgress (join tasks→task_sessions→turns rollups). (Fusion's Workflows tab.)
5. **`GET /api/usage`** → Usage popover data. **Spike first (30 min):** find how Claude Code itself fetches subscription windows (inspect `claude` binary traffic/creds — OAuth token in `~/.claude/.credentials.json` or Keychain; probe the usage endpoint it calls). If reachable → proxy `{windows: [{name, usedPct, resetsAt}]}` with 60s cache. **Fallback (implement regardless, used when OAuth probe fails):** self-estimate from our telemetry — configured window quotas in daemon config (`SWARMERY_USAGE_LIMITS` JSON, e.g. `{"session5h": tokens, "weekly": tokens, "weeklyModel": {"fable": tokens}}`), used = indexed output+input tokens in the rolling window across ALL projects, pace = `usedPct / elapsedWindowPct - 1` (positive = over pace, Fusion's "17% over pace"). Response marks `source: oauth|estimate`.

### Web

| Surface | Content |
|---|---|
| **Usage popover** (`web/src/components/UsagePopover.tsx`, pulse icon in the global header AND workspace header — Fusion position) | Per window: progress bar, `X% used / remaining` toggle, `resets in …` countdown, pace line (`N% under/over pace`, red when over), `source: estimate` caveat badge when fallback; Refresh button; 60s auto-refresh while open. |
| **Analytics page tabs** (extend `web/src/pages/Analytics.tsx`; works scoped via Phase 4) | Existing content becomes tabs `Overview / Tokens / Tools / Productivity / Durations / Errors`. **Overview** adds stat cards: Autonomy ratio, Tasks done (range), Cost per task (`totalCost/tasksDone`), Cache-hit ratio (`cache_read/(in+out+cache_read)` — columns exist on turns) + the SDLC funnel bar (entered→done per column, completion % gauge). **Tools** adds Autonomy + Interventions cards above the existing tool stats. **Productivity** (new tab): commits/files/LOC cards, `Human-hours saved (estimate)` card with tooltip showing the formula, languages bar+pie (top 12), duration avg/median/p90 cards + trend line. |
| **Board header** | Tiny funnel chip (`{inProgress} → {inReview} → {doneToday}`) linking to Analytics Overview. |

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/analytics-uplift off fresh main (Phases 1+4 merged; 13 optional — playbook endpoint returns empty without it). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-14-analytics-uplift.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (formulas are normative — implement them exactly, label estimates as estimates).
- tools/swarmery/internal/cost/ + existing /api/stats/* handlers (aggregation idioms, range parsing), web/src/pages/Analytics.tsx (charts stack), the events/file_changes/permission_requests schemas in internal/store/migrations/.

Tasks:
1. Endpoints 1–4 with store queries; migration 0032 only if column transitions aren't derivable (document the decision). Unit tests per formula: autonomy with zero interventions (ratio = toolCalls, flagged fullyAutonomous), percentile nearest-rank on known sets, funnel completion rate, language extension mapping (".test.ts" → ts, no-ext → other).
2. /api/usage: run the OAuth spike, implement proxy if confirmed + the telemetry fallback always (rolling-window query + pace formula tested against fixed clock fixtures). 60s cache either way.
3. UI per the surface table; tab refactor of Analytics must not regress existing charts (visual smoke in demo mode); UsagePopover in both headers with countdown + pace colors; mocks for all new endpoints incl. an over-pace window.
4. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean.

Report back: usage spike outcome (oauth reachable or not + endpoint details), migration decision, formula test list, deviations.
```

## Acceptance criteria

- [ ] Autonomy, cost-per-task, cache-hit, funnel cards render with live data globally AND scoped to a project; funnel numbers reconcile with the board (spot-check).
- [ ] Productivity tab: LOC/languages/durations from real `file_changes`/tasks; hours-saved labeled "estimate" with formula tooltip.
- [ ] Usage popover shows windows with used %, reset countdown and pace; fallback mode clearly badged `estimate`; OAuth mode documented if achieved.
- [ ] Playbook rollup endpoint returns per-playbook tokens/cost/tasks (empty list gracefully pre-Phase-13).
- [ ] `make test` + `npm run build` green; scan-flavor ✓ clean.
