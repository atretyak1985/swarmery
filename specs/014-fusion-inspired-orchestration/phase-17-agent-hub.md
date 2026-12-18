# Phase 17 — Agent Hub (Agent-Centric Profile)

**Repo:** `/Volumes/Work/swarmery` (daemon aggregation endpoint + web)
**Branch:** `feat/agent-hub` (from fresh `main`)
**Depends on:** Phase 4 (workspace IA); richer with 1/3 (Tasks tab) and 13 (playbook usage); degrades gracefully without them
**Estimate:** 1.5 d

## Objective

Fusion's Agents page adapted (screenshot: split-pane roster → detail with tabs Dashboard/Logs/Mail/Runs/Tasks/Employees/Soul/Instructions/Memory/Reflections/Config + Run Now/Pause/Stop actions). Our agents are ephemeral markdown-defined subagents — no heartbeat/mailbox/hierarchy — but ALL the profile data already exists scattered across System, Retro, Analytics and Sessions. This phase aggregates it into one **Agent Hub**: roster + per-agent tabbed profile.

Tab mapping (their → ours; honest skips):

| Fusion tab | Ours | Source |
|---|---|---|
| Dashboard | **Overview** — health scorecard, runs/success, cost, last active | retro scorecards + rollups |
| Logs | **Activity** — recent events by this agent | `events.agent_id` |
| Runs | **Runs** — sessions/subagent runs | `turns.agent_name`, `task_delegations` |
| Tasks | **Tasks** — board tasks + delegations it executed | `tasks`, `task_delegations` |
| Instructions / Config | **Definition** — markdown editor + frontmatter + versions/diff/rollback | existing System write surface (reuse!) |
| Reflections | **Insights** — lessons, recommendations, change proposals | existing retro/improve tables |
| Mail / Employees / Soul / Memory | skipped — durable-agent artifacts we deliberately don't have (DESIGN §3) | — |
| Run Now | **Run now** → QuickEntry prefilled `@<agent>: ` (creates a board task) | Phase 1/4 |

## Design

### Daemon (`internal/api/agent_hub.go` — aggregation only, no new tables)

- `GET /api/agents/hub?projectId=` → roster: existing `agents` registry rows (global + project scope) joined with rollups per agent: `{runs30d, successRate, cost30d, lastActiveAt, failedShare}` (reuse the retro scorecard queries — refactor them into a shared store helper rather than duplicating SQL).
- `GET /api/agents/{id}/hub` → profile bundle: overview rollups; recent activity (last 50 events by `agent_id`); runs (last 20 sessions where the agent appears in `turns.agent_name` or `task_delegations`, with per-run cost/duration/outcome); tasks (board tasks whose sessions involved the agent + delegation ledger rows); insights (lessons + recommendations + proposals filtered by agent — existing queries, existing status chips).
- Definition/version endpoints already exist (`/api/system/agents/{id}` + versions/diff/rollback) — the Hub UI calls them as-is. No write-path duplication.

### Web (`web/src/pages/AgentHub.tsx` + subcomponents under `web/src/pages/agent-hub/`)

- Route: `/agents` (global, replaces the agents section entry in System nav with a link) and `/p/:slug/agents` (scoped). Split-pane (Fusion layout): left roster — cards with name, scope badge, model chip, health dot (failedShare thresholds: <30% green / <60% amber / else red), runs30d, cost30d; search + scope filter. Right: profile with tabs **Overview / Runs / Tasks / Activity / Insights / Definition**.
- Overview: stat cards (runs 30d, success rate, cost 30d, last active) + sparkline of runs/day (reuse chart components) + top-3 open insights inline.
- Definition tab embeds the existing System editor component (edit, versions list, diff, rollback) — one component, two mounts; deleting/creating agents stays on System.
- Run now button: navigates to the project board with QuickEntry prefilled `@<name>: ` (global route asks to pick a project first via ProjectSwitcher dropdown).
- Mocks for demo mode (3 agents, one unhealthy).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/agent-hub off fresh main (Phase 4 merged). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-17-agent-hub.md in …/2026/07/24/fusion-inspired-orchestration/plan/ (tab mapping is normative — do NOT invent mailbox/soul analogs).
- tools/swarmery/internal/api/ retro handlers (scorecard SQL to extract into a shared helper), system agents handlers (definition/version endpoints to reuse), the store schemas for events/turns/task_delegations.
- web/src/pages/System* (editor component to embed), Retro page (insight cards to reuse), an existing split-pane layout if present (SessionDetail rail).

Tasks:
1. Extract the retro scorecard rollup SQL into a store helper; agent_hub.go with the two endpoints per spec (aggregation only — assert in review that no new write paths were added). Unit tests: roster rollups on fixture data, profile bundle shape, unknown agent 404, projectId scoping.
2. AgentHub page + roster + six tabs per spec; embed the System editor in Definition (no forked copy); Run-now prefill flow; mocks.
3. Wire routes (global + workspace sidebar entry "Agents"); System page keeps ownership of create/delete and links to the Hub.
4. cd tools/swarmery && make test race-clean; cd web && npm run build; bash scripts/scan-flavor.sh ✓ clean. Manual: open the Hub for implementation-agent — scorecard numbers must match the Retro page for the same agent/range.

Report back: helper extraction diff, endpoint shapes, parity check vs Retro numbers, deviations.
```

## Acceptance criteria

- [ ] Roster shows every registered agent (global + project) with health dot, runs30d, cost30d; numbers match Retro/Analytics for the same window (spot-check documented in PR).
- [ ] Profile tabs: Runs lists real sessions with cost/duration; Tasks shows board tasks + delegations; Activity shows recent events; Insights shows the same lessons/recommendations/proposals as Retro filtered to the agent; Definition edits through the existing versioned write surface (rollback works from the Hub).
- [ ] Run now lands on the board with QuickEntry prefilled `@<agent>: `.
- [ ] No new tables, no duplicated write paths (review-verified); `make test` + `npm run build` green; scan-flavor ✓ clean.
