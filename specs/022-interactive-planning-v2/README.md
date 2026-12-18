# Interactive Planning v2 + Plans↔Board separation — Implementation Plan

**Started:** 2026-07-27 · **Status:** archived

Task-id: 2026-07-27-interactive-planning-v2
Spec: `../spec.md` (approved 2026-07-27)
Repo: `/Volumes/Work/swarmery` — all changes under `tools/swarmery/` (Go daemon + React SPA)
Branch: `feat/interactive-planning-v2` off `dev`

## Objective

1. Turn the Planning page into a Fusion-style interactive wizard: the planner agent
   researches the repo, asks a series of structured questions (options with
   descriptions/pros/cons + "Other"), rebuilds a running plan after every answer,
   exposes per-turn AI reasoning, keeps a Q&A history, supports refinement
   instructions, and on "proceed" writes the full plan to the private workspace
   (existing `PLAN SAVED:` contract → Plans page).
2. Decouple Plans from Board: plan phases never become board tasks. Phases get a
   direct "Run phase" execution path (dispatch-style worktree run without a board
   row) with progress on the Plans page. Board remains exclusively for tasks created
   on the board.

## Key architecture decisions (grounded)

- **Process model unchanged.** One-shot `claude -p --session-id <uuid>` spawn
  (`internal/planning/runner.go`) + per-answer resume `claude -r <uuid> -p <text>`
  (pattern of `internal/api/session_message.go:227-245`). No bidirectional pipes.
- **Agent contract = JSON block in reply text.** New prompt in
  `internal/planning/prompt.go` requires every interview turn to end with one fenced
  JSON block `{type:"question", data:{…, runningPlan}}`. Text before the block +
  transcript thinking = visible reasoning.
- **Daemon parses, frontend renders.** JSON extraction/repair lives in Go
  (`internal/planning/protocol.go`), triggered from the ingest bus (new-turn
  notifications), persisted in new tables `planning_sessions` / `planning_turns`
  (migration `0034_planning_wizard.sql`). The wizard UI only consumes structured
  DTOs from `GET /api/projects/{id}/planning` and refetches on the frozen
  `session_updated` WS frame — no new WS types.
- **Answer channel = existing resume spawn, factored.** The `claude -r` spawn in
  `internal/api/session_message.go` is factored into a reusable helper so
  `/planning/answer|refine|proceed` share single-flight, timeout, and
  session_updated edges with the session composer.
- **Phase run reuses dispatch worktree mechanics.** `internal/dispatch` already owns
  worktree acquire/remove (`WorktreeManager`, `service.go:29-31,742-781`) and the
  headless runner. Phase runs go through a small `internal/phaserun` service that
  uses `worktree.Manager` + the dispatch-style runner directly from the phase doc —
  no `tasks` row, state in `epic_phases` columns.
- **Legacy stays readable.** `epic_phases.activated_board_task_id` and existing
  activated chips keep rendering; the write path (`activateEpicPhase`,
  `internal/api/epics.go:274`) is removed.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Protocol, prompt & migration | `phase-1-protocol-and-prompt.md` | — |
| 2 | Planning state machine & API | `phase-2-planning-state-api.md` | 1 |
| 3 | Wizard UI | `phase-3-wizard-ui.md` | 2 |
| 4 | Decouple Plans↔Board | `phase-4-decouple-plans-board.md` | — |
| 5 | Phase-run backend | `phase-5-phase-run-backend.md` | 1, 4 |
| 6 | Phase-run UI | `phase-6-phase-run-ui.md` | 5 |

Critical path: 1 → 2 → 3. Track 4 → 5 → 6 is parallelizable with 2–3 (disjoint
files except `web/src/pages/Plans.tsx` shared by 4 and 6 — sequential within the
track anyway). Single branch, execute in order 1, 2, 4, 3, 5, 6 unless run in
separate worktrees.

## Cross-cutting risks

- **Model breaks the JSON contract.** Mitigated per turn: repair (unclosed
  braces/brackets, trailing commas) + raw-text fallback in the UI (today's
  behavior). Protocol parser is unit-tested against damaged samples.
- **Daemon restart mid-interview.** `planning_sessions`/`planning_turns` are
  durable; a `generating` row older than the resume timeout reconciles back to
  `awaiting_answer` on snapshot read.
- **PlanningMode.tsx churn.** Phase 3 rewrites the page; nothing else touches it.
  Phase 4 does NOT touch PlanningMode (the "Activate plan" button dies in phase 3's
  rewrite).
- **make install kills in-flight provision/dispatch jobs** (known from memory) —
  deploy between runs, not during.

## Definition of Done

- Wizard e2e on a real project: idea → structured Q&A (≥2 turns) with options,
  pros/cons, Other → running plan rebuilds per answer → refine steers the next
  question → proceed → `PLAN SAVED:` → plan on Plans page. History drawer shows all
  turns with expandable reasoning. Forced non-JSON reply degrades to raw-text mode.
- No path from Planning or Plans creates a board task; legacy activated chips still
  render; Board unchanged otherwise.
- Phase run: Run button → headless run in a worktree → state chip running→done,
  checkboxes tick live via wsingest, Cancel works, dependency gate blocks early
  runs.
- `cd tools/swarmery && make test` green (incl. new protocol/API/phaserun tests);
  coverage floor ≥70% holds; `cd web && npm run build` clean; migration 0034
  applies on a copy of the live DB.
