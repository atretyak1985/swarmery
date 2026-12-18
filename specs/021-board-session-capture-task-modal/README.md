# Board: session task capture + New-Task modal with agent selection

**Started:** 2026-07-27 · **Status:** archived

**Task-id (derived):** 2026-07-27-board-session-capture-task-modal
**Repo:** /Volumes/Work/swarmery (Go module + SPA under `tools/swarmery/`)
**Base branch:** `dev`

## Objective

Extend the existing Kanban Board (`tools/swarmery/web/src/pages/Board.tsx`) with two capabilities:

1. **Session task capture.** Tasks that appear inside live interactive Claude Code sessions are captured automatically and land on the Board as **suggested** cards in the **Triage** column with a "from session" badge. Capture is a combination of (a) deterministic TodoWrite extraction from transcripts, (b) a one-card-per-session fallback built from the first user prompt, and (c) an optional LLM extraction pass. Once the user accepts a captured card into **In Progress**, the daemon tracks the source session: when the source todo flips to `completed` **or** the session ends, the card auto-moves to **In Review**. Review remains fully manual — the user moves the card to **Done**, or drags it back for rework (no auto-feedback loop; moving a card to `todo` re-enters the existing dispatcher naturally).
2. **New-Task modal.** The inline `QuickEntry` input is **fully replaced** by a "+ New task" button that opens a modal with: title, description/prompt, **agent picker** (registry roster from `GET /api/agents/hub`, e.g. `@tech-lead`, `@implementation-agent`), model picker (existing `default/fable/opus/sonnet/haiku` set), priority, playbook, file scope, dependencies, and target column. The selected agent is persisted on the task (new `tasks.agent` column) and the dispatcher prefixes the headless prompt with `@<agent>: ` (the same convention Agent Hub "Run now" already uses for `?compose=`).

## Key architecture decisions (grounded in the codebase)

- **Reuse the `tasks` table** (`source='queue'`) for captured cards — no new table. Migration `0036_task_capture.sql` adds `agent`, `origin` (`manual|session|llm`), `origin_session_id`, `capture_key` (+ partial unique index for idempotent capture). Board CRUD lives in `tools/swarmery/internal/api/tasks_board.go` (`boardTaskDTO` l.157, `createBoardTask` l.280, `patchBoardTask` l.382); routes in `internal/api/routes.go` l.104–107.
- **"Suggested" = `board_column='triage'` + `origin='session'`.** No new state machine: the dispatcher only picks `board_column='todo'` (`internal/dispatch/service.go` candidate query l.284–340), so Triage cards are inert until the user acts. The badge is derived client-side from `origin`.
- **Capture hooks into the existing ingest pipeline** (`internal/ingest/ingest.go`) where transcript JSONL lines are parsed — TodoWrite `tool_use` blocks are extracted there. Dispatched-run sessions (explicit `task_sessions` link / `dispatch_session_uuid`), subagent sidechains, and System-project sessions are skipped to avoid noise and self-capture.
- **Auto In-Review transition is capture-scoped:** only cards with `origin != 'manual'` currently in `in_progress` are moved by the daemon; dispatched/manual cards keep the existing dispatcher/verify ownership untouched.
- **Agent execution contract:** dispatcher `RunSpec` (`internal/dispatch/runner.go` l.12) gains `Agent`; the runner prefixes the prompt with `@<agent>: ` — same convention as `web/src/pages/agent-hub/RunNow.tsx` compose links, so the modal's `?compose=@tech-lead:` deep-link prefills the agent picker for free.
- **Live updates ride the frozen WS contract:** every capture/move publishes `task_updated` via `publishTaskUpdated` (`tasks_board.go` l.235) → `buildWSMessage` (`internal/api/ws.go` l.131) → `applyBoardTaskMessage` (`web/src/workspace/useBoard.ts` l.76). No new message types.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Schema + API: `agent`/`origin` on tasks | `phase-1-task-agent-and-capture-schema.md` | — |
| 2 | Dispatcher agent-aware runs | `phase-2-dispatcher-agent-runs.md` | 1 |
| 3 | Ingest: TodoWrite + session-card capture | `phase-3-ingest-todo-capture.md` | 1 |
| 4 | Capture lifecycle sync (auto → In Review) | `phase-4-capture-lifecycle-sync.md` | 3 |
| 5 | New-Task modal + board badges (replaces QuickEntry) | `phase-5-new-task-modal.md` | 1 |
| 6 | (Optional) LLM task extraction per session | `phase-6-llm-task-extraction.md` | 3, 4 |

**Critical path:** 1 → 3 → 4. Phases 2 and 5 can run in parallel with 3/4 once phase 1 lands (5 only needs the API fields; 2 only needs the column). Phase 6 is optional polish and can be deferred.

## Cross-cutting risks

- **Migration numbering:** dev's highest is `0035_phase_doc_status.sql`; `0034` lives on the in-flight Interactive-Planning-v2 branch. This plan uses **`0036`** — before creating it, re-run `ls tools/swarmery/internal/store/migrations/ | tail -3` and take the next free number if something merged meanwhile.
- **Capture noise:** every interactive session emits TodoWrite churn. Mitigations are part of the design: `capture_key` idempotency, skip rules (dispatched runs, sidechains, System project), and the session-card fallback firing only at session completion when zero todos were captured.
- **Ingest hot path:** TodoWrite parsing runs per transcript line — gate on tool name before any JSON decode of inputs (phase 3 acceptance criterion).
- **Sentinel contract untouched:** the dispatcher's exit routing parses the last assistant turn (`classifyLastTurn`, `dispatch/service.go` l.806–850); the `@agent:` prompt prefix must not alter sentinel emission — phase 2 has an explicit test for exit routing with an agent-prefixed run.
- **Parallel worktree sessions:** agents executing these phases must run `git status` in their worktree before finishing (fusion retro lesson) and must not touch `epics.go` conflict zones owned by the planning-v2 branch.

## Definition of Done

- `cd tools/swarmery && make test` green; `cd tools/swarmery/web && npm run build` green (tsc + vite).
- Go coverage floor (70%, gated in `swarmery-ci.yml`) still met.
- E2E smoke on the live daemon after `make install`:
  1. "+ New task" opens the modal; a task created with agent `tech-lead` + model `opus` dispatches with prompt prefixed `@tech-lead: ` and the chosen `--model`.
  2. A live interactive session that writes a TodoWrite list produces suggested cards in Triage with the "from session" badge; no cards appear for dispatched/headless runs.
  3. Accepting a captured card into In Progress and then completing the source todo (or ending the session) auto-moves the card to In Review; a `task_updated` frame reaches the browser without refresh.
  4. Dragging an In-Review card back to In Progress / Todo works (manual rework), and QuickEntry is gone from the UI.
