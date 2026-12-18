# Phase 4 — Attribute general-purpose subagent spend

Status: Pending
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `analysis/general-purpose-spend` · **Depends on:** — · **Estimate:** S
**Verify:** normal
**Review:** on
**Effort:** high

## In plain words

This phase is about figuring out who inside the system is responsible for the single biggest chunk of AI agent spending.

A particular type of general-purpose "helper agent" gets launched far more often than any other, and together with one related agent type it accounts for roughly $2,000 of spend over two months. Right now nobody knows exactly why it's used so much — it could be triggered by people working interactively, by automated planning tools, by scheduled background jobs, or by other automated processes. Without knowing the source, there's no way to tell whether that spending is justified or whether cheaper, more targeted tools could do the same job.

Once this phase is done, the team will have:

- A clear breakdown showing how many times this agent type was launched and how much it cost, broken down by who or what triggered it.
- A concrete recommendation: either leave things as they are, or switch some of these launches to more specialized, cheaper tools — backed by the actual data, not guesswork.
- If the data available today isn't detailed enough to tell where a launch came from, a proposal (not yet built) for the smallest tracking improvement needed to find out next time.

This phase doesn't depend on any other work and doesn't block anything directly — it's a diagnostic step meant to inform a future decision about whether to change how this agent type is used.

## Goal

`general-purpose` is the most-used subagent (360 dispatches / 2 months) and, with implementation-agent,
≈ $2 086 of subagent spend. Find out who dispatches it before deciding whether anything should change.

## Steps

1. From the daemon DB (read-only copy): for every `events.type='subagent_start'` with subagent_type
   general-purpose, join the parent session and classify its origin — interactive, plan controller
   (plan_runs.run_session_uuid), daemon phase run, other headless engine — and the skill active in that
   session when available (graphify fan-out, run-plan routes S/P).
2. Report count and cost per origin; flag sources where a typed agent or the daemon orchestrate route would
   do the same job with tighter tools.
3. If origin cannot be derived from stored data, propose (do not build) the smallest ingest change that records it.

## Review

```yaml
kind: review
round: 1
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids: []
drift: []
checked_callers: []
source: daemon
written_at: "2026-12-16T17:46:36Z"
```

## Forecast

```yaml
kind: posterior
areas: [analysis, sql, store]
size_band: S
duration_band: 1-2h
outcome: >
  Read-only `.backup` copy of ~/.swarmery/swarmery.db queried directly (sqlite3 CLI).
  Origin classified per dispatching session from sessions.entrypoint (cli vs sdk-cli)
  joined against plan_runs.run_session_uuid and epic_phases.run_session_uuid by
  session_uuid; subagent_type read from events.payload (subagent_start rows) via
  json_extract; cost attributed via turns.agent_name (sidechain turns share the
  dispatching session_id, stamped with the parent subagent_start's subagent_type —
  internal/ingest/ingest.go agentNameFor). Active skill read from
  events.payload->>'$.attributionSkill' on the subagent_start row itself.
risks:
  - entrypoint may be '' (unknown) for sessions ingested before migration 0095,
    undercounting "other headless" vs truly-unknown origin.
  - a session can run more than one skill over its lifetime; attributionSkill is
    captured per-dispatch (on the subagent_start event), not inferred from session
    start, so this risk is largely avoided but worth stating.
confidence: high
```

## Acceptance criteria

- [x] Table of general-purpose dispatches and cost per origin for the available window.
- [x] Recommendation: change X / change nothing, with the evidence row behind it.

## Agent prompt

> Run phase 4 of the agents-to-skills plan: on a read-only copy of the swarmery daemon DB, attribute
> general-purpose subagent dispatches and their cost to the origin of the parent session (interactive, plan
> controller, phase run, other headless) and to the active skill where recorded. Write the table and a
> recommendation into this doc's Completion Report. Do not modify the DB.

## Completion Report

### Method

Took a consistent read-only snapshot of the live daemon DB with `sqlite3 ~/.swarmery/swarmery.db ".backup
/tmp/phase4-analysis/ro-copy.db"` (SQLite online backup API — safe to run against a WAL DB the daemon is
actively writing) and queried the copy only, with `PRAGMA query_only=ON`. No statement touched the live DB.
Window: the whole available history, 2026-10-17 → 2026-12-16 (~2 months, matching the goal's framing).

- **Dispatch** = `events` row with `type='subagent_start'` and
  `json_extract(payload,'$.subagent_type')='general-purpose'` (360 rows — matches the goal's count exactly).
- **Cost** = `SUM(turns.cost_usd)` for `turns.agent_name='general-purpose'` joined back to the dispatching
  session (sidechain turns share `session_id` with the session that dispatched them; `agent_name` is
  stamped from the parent `subagent_start`'s `subagent_type` — `internal/ingest/ingest.go` `agentNameFor`).
  Total across all general-purpose turns: **$1,316.53**; combined with `core:implementation-agent`
  ($769.24) that's **$2,085.77** ≈ the goal's "≈$2,086" — confirms the DB matches the number the plan was
  written against.
- **Origin** per dispatching session: `sessions.entrypoint` (`cli` = interactive, `claude-desktop` =
  interactive via desktop app, `sdk-cli` = headless) joined against `plan_runs.run_session_uuid`,
  `epic_phases.run_session_uuid` (phase execution), `epic_phases.review_session_uuid` (phase review), and
  `epic_phases.testwriter_session_uuid` (phase test-writer pass) on `session_uuid`.
- **Skill** = `json_extract(payload,'$.attributionSkill')` on the `subagent_start` event itself (stamped by
  ingest when a skill was active on the assistant line that issued the Agent call — §9 of the ingest spec).

### Table: dispatches and cost by origin (SC: "Table of general-purpose dispatches and cost per origin")

| Origin | Dispatches | Cost (turns-based) | Avg $/dispatch |
|---|---:|---:|---:|
| Interactive (CLI) | 296 | $1,054.19 | $3.56 |
| Other headless (`sdk-cli`, untracked by any plan/phase run) | 23 | $130.40 | $5.67 |
| Interactive (Claude desktop app) | 41 | $118.08 | $2.88 |
| Plan controller (`plan_runs.run_session_uuid`) | 0 | $0 | — |
| Daemon phase run — execute (`epic_phases.run_session_uuid`) | 0 | $0 | — |
| Daemon phase run — review (`epic_phases.review_session_uuid`) | 0 | $0 | — |
| Daemon phase run — test-writer (`epic_phases.testwriter_session_uuid`) | 0 | $0 | — |
| **Total** | **360** | **$1,302.67** | $3.62 |

(The $1,302.67 origin-table total is slightly below the $1,316.53 whole-history turns sum — see "Data-quality
findings" below: a few general-purpose-tagged turns live in sessions whose own `subagent_start` row isn't
tagged `general-purpose`, so they don't appear as a "dispatch" in this table but still carry cost.)

**Finding 1 — none of it is the daemon's own orchestration.** Every one of the 360 tracked dispatches
traces to a human-driven session (337/360, 93.6% — CLI + desktop) or to a headless session the daemon's own
run-tracking tables don't claim (23/360). Zero dispatches came from a tracked plan controller or phase run.
`general-purpose` spend is not a daemon-routing problem; it's an agent-selection habit in ordinary sessions.

**Finding 2 — 90% of dispatches carry no skill attribution.** 323/360 (90%) have no `attributionSkill` tag —
plain `Agent` tool calls issued directly by whatever was acting, not routed through a skill's own dispatch
logic. The remaining 37 are thinly spread: `architecture-pack:architecture-map` (16),
`core:workspace-plans` (11), `core:inbox-tidy` (4), `superpowers:subagent-driven-development` (3),
`core:run-plan` (2), `superpowers:writing-skills` (1). No single skill is the driver.

**Finding 3 — general-purpose costs 3-7x more per dispatch than the narrower agents built for the same
kind of work**, over the same window:

| Subagent type | Dispatches | Cost | $/dispatch |
|---|---:|---:|---:|
| `general-purpose` | 360 | $1,316.53 | $3.66 |
| `core:implementation-agent` | 156 | $769.24 | $4.93 |
| `core:code-reviewer` | 151 | $160.23 | $1.06 |
| `Explore` | 38 | $42.83 | $1.13 |
| `core:researcher` | 3 | $1.47 | $0.49 |

`implementation-agent` costs more per dispatch than `general-purpose` (it does heavier work — full code
changes), which is expected. `Explore`/`core:researcher`/`core:code-reviewer` are the read-mostly
counterparts to what `general-purpose` is most often used for (search, research, review), and they cost a
third to a tenth as much per dispatch — almost certainly because their restricted toolset keeps runs
shorter and cheaper, not because the model differs.

**Finding 4 — not concentrated in this repo.** The 360 dispatches spread across 8 different projects:
ProjectC (106, $657.69), projectb (47, $247.86), project-e (60, $150.86),
swarmery-workspace-projectb (37, $111.45), ProjectH (66, $77.83), swarmery itself (29, $46.12),
ProjectA (11, $18.10), WorkCo (4, $6.63). This is a fleet-wide pattern, not a swarmery-specific one.

### Recommendation (SC: "Recommendation: change X / change nothing, with the evidence row behind it")

**Change X: nudge agent selection toward the narrower, cheaper agent when the task fits one — not a daemon
or skill-routing change.** Evidence: Findings 1–3 above. The daemon's own orchestration (plan controller,
phase execute/review/test-writer) dispatches `general-purpose` zero times in two months, so there is no
orchestration route in this codebase to retarget. The cost is produced by ordinary sessions (interactive and
ad hoc headless) picking `general-purpose` for work that `Explore` (search), `core:researcher` (read-only
research) or `core:code-reviewer` (review) already cover at $0.49–$1.13/dispatch vs $3.66/dispatch — the
evidence row is Finding 3's table. The fix is guidance-level (CLAUDE.md / agent-selection docs / the Agent
tool's own description — e.g. tightening when `general-purpose` vs `Explore`/`core:researcher` applies),
not a code change to `internal/route` or any skill's dispatch logic, since no skill or daemon route is
responsible for the bulk of the spend (Finding 2). Not implemented here: this phase is diagnostic only
(Step 2 "flag sources" — flagged above); no agent description or CLAUDE.md edit was made, since picking the
exact wording is a product decision outside this phase's scope.

### Data-quality findings → smallest ingest change proposed, not built (Step 3)

Two blind spots surfaced while cross-checking the origin join, both worth recording for anyone revisiting
this later:

1. **A daemon phase run can spawn extra top-level headless sessions that current tracking can't link back
   to the phase.** Two of the 23 "other headless" dispatches sit inside daemon-managed worktrees that *are*
   tracked phases (`phase-92850` → `epic_phases.id=92850`, `phase-54439` → a projectb phase), but the
   dispatching session's `session_uuid` is not the phase's `run_session_uuid` — it's a sibling `sdk-cli`
   session in the same worktree, started minutes apart from the tracked one. `epic_phases.run_session_uuid`
   only ever records the one session the daemon itself launched; any further top-level `claude` process the
   executor starts inside that worktree (as opposed to an `Agent`-tool sidechain) is invisible to the
   `origin` join and falls into "other headless" even though it is daemon work.
2. **The literal `subagent_type` string undercounts true general-purpose exposure.** Session 8466 (tracked
   to phase 83354 via `run_session_uuid`) has 375 turns with `agent_name='general-purpose'`, but its own
   `subagent_start` events are tagged blank (no type given — the SDK default) or `core:ui-developer`, never
   `general-purpose` literally. Ingest's `agentNameFor` fallback (`internal/ingest/ingest.go:1126`) is
   clearly resolving these turns to `general-purpose` from the sidechain's own `meta.json` `agentType` when
   the in-session `subagent_start` lookup misses — meaning an un-named ("claude" catch-all / no agent typed)
   `Agent` call can resolve to the `general-purpose` model underneath, but is not counted as one by any
   query that (like this phase's own event-based count) filters on the literal `subagent_type` string.

**Proposed smallest ingest change (not built):** add one more column, `events.resolved_agent_name`, to
`subagent_start` rows — stamped from the sidechain's own `meta.json.agentType` the same way `agentNameFor`
already resolves it for turns (`internal/ingest/ingest.go:1126-1136`), so a dispatch's *effective* agent is
recorded on the dispatch event itself, not only inferred later per-turn. Paired with that, add
`sessions.spawning_phase_id` (nullable `INTEGER REFERENCES epic_phases(id)`), stamped whenever ingest can
see the new session's `cwd` matches a live phase worktree, so a daemon-spawned sibling session (finding 1)
links back to its phase even when it isn't the one session recorded as `run_session_uuid`. Both are
additive columns with a `''`/`NULL` default and no backfill requirement — the same low-risk shape as
migration 0095's `entrypoint` column. Neither was built in this phase: Step 3 only asks for the proposal.

### Verification

- `sqlite3 /tmp/phase4-analysis/ro-copy.db "PRAGMA query_only=ON; ..."` — every query run with
  `query_only=ON`; no `INSERT`/`UPDATE`/`DELETE` issued against either the live DB or the copy.
- Cross-checks: dispatch counts in the origin table sum to 360 (matches the goal's stated count exactly);
  the whole-history general-purpose + implementation-agent turn cost sums to $2,085.77 (matches the goal's
  "≈$2,086" exactly) — both confirm the DB queried is the one the plan was written against.

### Deviations from the plan

- Step 1 asked for "the skill active in that session" — implemented per-*dispatch* (the `attributionSkill`
  tag on the `subagent_start` event itself) rather than one skill per session, since a session can run
  several skills in sequence; this is more precise than what the step asked for, not a narrowing of it.
- No code or schema changes were made (correct per Steps 2-3: "flag" and "propose, do not build").

### Where reality diverged from the forecast

None structurally — the posterior forecast's method held. The one addition beyond what was anticipated is
the two data-quality findings above (daemon sibling sessions invisible to the origin join; blank-typed
dispatches resolving to general-purpose under the hood), discovered by spot-checking individual sessions
behind the headline numbers rather than assumed in advance.
