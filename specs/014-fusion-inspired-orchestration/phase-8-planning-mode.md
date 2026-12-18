# Phase 8 — Planning Mode

**Repo:** `/Volumes/Work/swarmery` (daemon + web)
**Branch:** `feat/planning-mode` (from fresh `main`)
**Depends on:** Phase 1 (task creation), Phase 4 (workspace IA slot)
**Estimate:** 1 d

## Objective

Fusion's most compelling page adapted: `/p/{slug}/planning` — "describe what you want to build"; a headless planner session asks clarifying questions **through the existing approvals rail** (AskUserQuestion → permission_requests, the PR #30 mechanism), writes a plan into the workspace (picked up by `wsingest`), and the user activates it into board tasks.

## Design

### Daemon

| File | Responsibility |
|---|---|
| `internal/api/planning.go` | `POST /api/projects/{id}/planning` body `{idea string}` → 202 `{sessionUuid}`. Spawns (improve Runner idiom, new `internal/planning/runner.go` or reuse a shared headless runner if one was extracted) `claude -p <planner prompt> --session-id <uuid>` with cwd = project path. Single-flight per project. `GET /api/projects/{id}/planning` → `{active bool, sessionUuid, startedAt}`. |
| `internal/planning/prompt.go` | Planner prompt: instructs the run to use the project's planning agent (`@task-planner` for <1 week scope, `@implementation-planner` otherwise — let the session decide), ask the user clarifying questions via AskUserQuestion BEFORE writing, and save the plan to the workspace per the workspace convention (the agents already know this from CLAUDE.md §11 / core pack instructions). Template ends with: "The user's idea: {idea}". |

No new tables: the run is a session (ingested normally); questions appear in `permission_requests` (existing hook path — the session runs with hooks active since it's a normal `claude` process in the project dir); the resulting plan dir appears via `wsingest` rescan (60s) as a workspace task row.

**Spike step (30 min, first):** confirm AskUserQuestion from a `claude -p` headless run does fire the permission-request hook and blocks until resolved via `POST /api/approvals/{id}`. If headless runs suppress AskUserQuestion, fallback: planner prompt says "ask clarifying questions as your FIRST reply text and stop"; the page then shows the reply and lets the user answer via the Phase 5 session-chat composer (resume). Record the outcome in the PR.

### Web (`web/src/pages/PlanningMode.tsx`, route `/p/:slug/planning`, sidebar entry "Planning")

1. **Idle state**: headline "Transform your idea into a plan", textarea, 3 example chips (fill the textarea), Start button → POST.
2. **Active state**: progress panel — linked session card (live, links to `/sessions/{uuid}`), inline pending-questions list (filter existing approvals feed by `session_id`, render the existing AskUserQuestion answer UI inline — reuse the Approvals card component), stream of the planner's latest turn text.
3. **Done state**: when a new workspace task row for this project appears (poll `GET /api/tasks?projectId=&source=workspace` newest, settle-poll idiom) → "Plan ready: {title}" + link to the plan dir + **Activate** button → navigates to the Plans page (Phase 10) which owns task creation from plan docs. Until Phase 10 lands: Activate creates one board task per plan phase doc title with `prompt` = doc content (inline in this phase, moved to Plans later — implement it here in a shared helper `web/src/api/activatePlan.ts` calling `POST /api/tasks` per doc; doc list comes from the workspace task row's artifact paths already exposed by the tasks API).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/planning-mode off fresh main (Phases 1,4,5 merged). Daemon in tools/swarmery/, UI in tools/swarmery/web/.

Read first:
- Phase doc phase-8-planning-mode.md in …/2026/07/24/fusion-inspired-orchestration/plan/.
- tools/swarmery/internal/improve/runner.go + internal/api/improve.go (headless spawn + 202 idiom); internal/api/approvals handlers + the Approvals page component (card to reuse); internal/wsingest/ (how workspace tasks appear); web/src/pages/Serena.tsx (settle-poll).

Tasks:
0. Run the AskUserQuestion-under-headless spike from the doc; implement the confirmed path, document the outcome.
1. internal/planning (prompt.go + thin service with single-flight) + internal/api/planning.go endpoints (requireLocalOrigin, 409 when already active).
2. PlanningMode.tsx per the three states; reuse the existing approvals card for inline questions; settle-poll for the resulting workspace task; Activate helper creating tasks per phase doc.
3. Mocks for demo mode (active state with two pending questions).
4. Tests: service single-flight + prompt rendering (Go); npm run build green; manual e2e vs live daemon on a scratch project: idea → question appears in Planning page AND /approvals → answer → plan file lands → Activate creates tasks.

Report back: spike outcome, files, e2e transcript summary, deviations.
```

## Acceptance criteria

- [ ] Idea → running planner session visible on the page and in Sessions; clarifying question shows inline within 5s of the hook firing and is answerable there (and from /approvals interchangeably).
- [ ] Plan directory created by the session is detected (≤90s) and surfaced with "Plan ready" + link.
- [ ] Activate creates one Triage/Todo task per phase doc with correct prompts; tasks visible on the Board.
- [ ] Second Start while active → 409 surfaced as a friendly "planning already running" state.
- [ ] `make test` + `npm run build` green; scan-flavor ✓ clean.
