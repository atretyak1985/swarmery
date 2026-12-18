# Fusion-Inspired Orchestration — Implementation Plan

**Started:** 2026-07-24 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Task-id:** `2026-07-24-fusion-inspired-orchestration`
**Goal:** Turn swarmery from "watch what's being built" into "drive what's being built": an active task board whose dispatcher runs real headless Claude Code sessions in isolated git worktrees, with automatic verification, scheduled routines, a project-first dashboard IA, a Planning Mode, and a terminal console — adapting Fusion's proven mechanics (see `DESIGN.md`) without rebuilding an execution engine.

**Architecture:** All new control lives in the Go daemon (`tools/swarmery`) as focused packages mirroring existing idioms (`internal/improve` Runner-interface + async-seam pattern; `internal/provision` job rows; settle-poll UI idiom). Execution is always a real `claude` CLI process — headless `-p` with a daemon-generated `--session-id` — so every run lands in the existing ingest/telemetry pipeline unchanged. The React SPA gains a project-workspace routing layer over existing pages. The WS bus keeps its frozen message set except one addition (`task_updated`).

**Tech Stack:** Go 1.2x (`net/http`, `database/sql`+SQLite, `robfig/cron/v3`, `charmbracelet/bubbletea`, `creack/pty`), React 19 + Tailwind 4 SPA (`@xyflow/react`, `@xterm/xterm`), headless `claude` CLI, git worktrees.

**Design doc:** `DESIGN.md` (same dir) — strategic rationale, crown-jewel contracts, Fusion reference map. Implementers of phases 2, 3, 6 MUST read its §4 first.

## Two modes (product frame)

The dashboard has two first-class modes, matching how the user actually works:

- **Fleet mode (global, session-centric)** — today's strength, kept and uplifted: cross-project Overview/command deck, Sessions, Approvals, Analytics, Retro, System, Cmd+K. "What is happening across everything I run."
- **Project mode (workspace, build-centric)** — the Fusion adoption: pick a project → sidebar rescopes (`/p/{slug}/…`): Overview, Board, Plans, Planning, Sessions, Routines, Playbooks, Memory, tools (Serena/Graphify/Architecture), Retro, Analytics, Settings — plus the bottom terminal dock and status bar. "What is being built here and how."

Phase 4 builds the frame; later phases hang their surfaces into it. Nothing moves out of fleet mode — project mode wraps the same APIs scoped.

---

## Reference reading (before touching code)

- `tools/swarmery/internal/improve/runner.go` + `internal/api/improve.go` — Runner interface, `spawn*`/`*Go` async seam, 202 pattern. Every new headless-claude caller mirrors this.
- `tools/swarmery/internal/improve/apply.go` — existing worktree usage to be generalized in Phase 2.
- `tools/swarmery/internal/provision/service.go` — durable job rows, single-flight, startup heal, kill-switch env var. Dispatcher/verify/routines reuse these idioms.
- `tools/swarmery/internal/api/routes.go` — route table + `requireLocalOrigin` on all writes.
- `tools/swarmery/internal/api/ws.go` — WS message envelope; where `task_updated` is added.
- `tools/swarmery/internal/store/migrations/` — latest is `0023_provision_jobs.sql`; numbering continues from `0024`.
- `tools/swarmery/web/src/main.tsx` + `web/src/pages/Serena.tsx` — routing; settle-poll idiom.
- `/Volumes/Work/Fusion/…` — per-mechanism references listed in `DESIGN.md` §5.

## Phase sequencing

| # | Phase | Doc | Repo area | Depends on | Parallel? | Est. |
|---|---|---|---|---|---|---|
| 1 | Task queue: schema + write API | `phase-1-task-queue.md` | daemon | — | with 2 | 1 d |
| 2 | `internal/worktree` package | `phase-2-worktree-pkg.md` | daemon | — | with 1 | 1 d |
| 3 | Dispatcher (headless spawn, gates, sentinels) | `phase-3-dispatcher.md` | daemon | 1, 2 | — | 2 d |
| 4 | Project-workspace IA + Board UI + status bar | `phase-4-board-ui.md` | web | 1 (API), 3 (live states) | UI shell can start after 1 | 2 d |
| 5 | Session chat + steering UI | `phase-5-session-chat.md` | web | — (uses existing API) | with 3/4 | 1 d |
| 6 | Auto-verification | `phase-6-auto-verification.md` | daemon | 1, 3 | with 7 | 1.5 d |
| 7 | Routines (cron/webhook) | `phase-7-routines.md` | daemon+web | — (uses improve idioms) | with 6 | 1.5 d |
| 8 | Planning Mode | `phase-8-planning-mode.md` | daemon+web | 1 (task creation), 4 (IA slot) | with 9 | 1 d |
| 9 | Console/DX (`status`, `console`, log ring) | `phase-9-console.md` | daemon | 3 (pause hotkey target) | with 8 | 1.5 d |
| 10 | Epics rollup + dependency graph | `phase-10-epics-graph.md` | daemon+web | 1, 4 | with 11/12 | 1.5 d |
| 11 | Permission presets + approval cards | `phase-11-permission-presets.md` | daemon+web | — (extends approvals) | with 10/12 | 1 d |
| 12 | Memory tab + per-project insights | `phase-12-memory-insights.md` | daemon+web | 4 (IA slot) | with 10/11 | 1 d |
| 13 | Playbooks (selectable workflows) | `phase-13-playbooks.md` | daemon+web | 1, 3, 6 (verify knob) | with 14 | 1.5 d |
| 14 | Analytics uplift + Usage popover | `phase-14-analytics-uplift.md` | daemon+web | 1 (funnel), 4 (scoped) | with 13 | 2 d |
| 15 | Embedded terminal (dock + worktree) | `phase-15-embedded-terminal.md` | daemon+web | 4 (layout), 3 (worktrees) | with 13/14 | 1.5 d |
| 16 | Themes (mode + curated palettes) | `phase-16-themes.md` | web | rebase after 4/14 | last UI phase | 0.5 d |
| 17 | Agent Hub (agent-centric profile) | `phase-17-agent-hub.md` | daemon+web | 4; richer after 1/3/13 | with 10–15 | 1.5 d |
| 18 | System Hub (skills/hooks/commands/templates/insights) | `phase-18-system-hub.md` | daemon+web | 17 (hub shell) | after 17 | 1.5 d |

**Waves:** W1 = 1–5 (the loop closes: board → dispatch → watch → steer). W2 = 6–9 (honest verdicts, schedule, planning, console). W3 = 10–18 (scale, policy, playbooks, full-dashboard parity: analytics, terminal, themes, agent+system hubs).

**Critical path:** 1 → 3 → 4 (board usable) → 6 (verdicts honest) → 13 (playbooks ride on dispatch+verify). Phases 2/5 are off-path starters; 7/8/9 parallel after W1; 10/11/12 and 13/14/15 are two parallel W3 groups; 16 lands last to avoid style-conflict churn.

**Branching:** one branch + PR per phase (`feat/task-queue`, `feat/worktree-pkg`, `feat/dispatcher`, `feat/project-workspace-ia`, `feat/session-chat-ui`, `feat/auto-verify`, `feat/routines`, `feat/planning-mode`, `feat/swarmery-console`, `feat/epics-graph`, `feat/permission-presets`, `feat/memory-insights`, `feat/playbooks`, `feat/analytics-uplift`, `feat/embedded-terminal`, `feat/themes`, `feat/agent-hub`), each from fresh `main`. All work is inside `tools/swarmery/` — no `plugins/**` changes, so the neutrality scan is untouched (run `bash scripts/scan-flavor.sh` anyway per phase).

**Migration ledger (single source of truth for numbering):** 0024 task_board (P1) · 0025 dispatch_state (P3) · 0026 verification (P6) · 0027 routines (P7) · 0028 epic_phases (P10) · 0029 permission_presets (P11) · 0030 recommendations_project (P12, conditional) · 0031 task_playbook (P13) · 0032 task_column_events (P14, conditional). Phases merging out of order MUST renumber to the next free slot and note it in the PR.

## Cross-cutting risks

- **`claude -p --session-id` support** — the dispatcher's task↔session link assumes a daemon-generated UUID can be passed to headless runs. Phase 3 opens with a 30-minute spike gating this; fallback (cwd-match binding, already used by attach heuristics) is specified in the phase doc. Do not build the link on the primary path until the spike confirms it.
- **Runaway spend** — dispatcher defaults are conservative: `maxConcurrent=2`, global `SWARMERY_DISPATCH=0` kill-switch, per-project pause, and dispatch only ever triggered by explicit user action (task moved to Todo) in this program — no auto-claim.
- **Parallel-worktree merge conflicts** — mitigated by the file-scope overlap gate (Phase 3) and single integration branch merges being manual in this program (auto-merge is a follow-up).
- **Zombie headless runs** — every spawned run gets a hard timeout + the Phase 6 reaper; interrupted job rows self-heal to `failed` on daemon startup (provision idiom).
- **WS bus creep** — exactly one new message type (`task_updated`); board otherwise reuses `session_*` events + settle-polling. Do not add per-column messages.
- **Coverage floor 70%** — every package that spawns processes hides them behind a mocked interface (`worktree.Git`, `dispatch.Runner`, `verify.Runner`, `routines.Runner`); unit tests run against stubs. UI phases don't lower the Go floor.
- **SQLite write contention** — dispatcher/verify/routines all write from goroutines; reuse the store's existing single-writer discipline (all writes through `internal/store` helpers; no ad-hoc `db.Exec` in new packages).

## Definition of Done (program)

- From the dashboard only (no terminal): create a task on a project board → move to Todo → dispatcher runs it in a `swarm/<task-id>` worktree as a real Claude Code session → live progress on the card → session ends → auto-verification stamps PASS/FAIL/INCONCLUSIVE → task lands In Review with verdict + diff + cost visible.
- Two Todo tasks with overlapping file scope never run concurrently; two with disjoint scope do (bounded by `maxConcurrent`).
- Commits created by dispatched sessions carry the `Swarm-Task-Id:` trailer; the task detail shows its commits via trailer match.
- A routine scheduled "nightly advisor re-run" fires on cron, appears in run history, and its `ai-prompt` step lands as a normal indexed session.
- Planning Mode: idea text → planner session asks clarifying questions through the approvals rail → plan file appears in the workspace → "activate" creates linked board tasks.
- Project switcher rescopes the sidebar to `/p/{slug}/…`; the status bar shows live waiting/running/blocked for the current project.
- `swarmery status` prints the system snapshot; `swarmery console` shows live events and can approve/deny a pending permission request and pause the dispatcher.
- Presets: switching a project to `approval-required` makes the next dispatched session's tool calls queue as permission requests; `locked-down` blocks dispatch entirely.
- A `review-heavy` playbook task runs its two stages sequentially in one worktree with both sessions linked; playbook verify knob honored end-to-end.
- Analytics shows autonomy ratio, SDLC funnel, productivity (LOC/languages/duration p50-p90, hours-saved labeled estimate), cost-per-task, cache-hit — globally and per project; the Usage popover shows subscription windows with pace (OAuth or clearly-badged estimate).
- The bottom terminal dock opens a real shell in the project (and a task's worktree from the drawer) with no orphan processes after close.
- Six curated palettes × light/dark/system render coherently on all main surfaces; choice persists.
- All phase PRs: `cd tools/swarmery && make test` green (race-clean), coverage ≥ 70% floor, `cd web && npm run build` green, `bash scripts/scan-flavor.sh` ✓ clean.

## Follow-ups (tracked, out of scope)

See `DESIGN.md` §6: visual playbook AUTHORING (drag-graph editor — selection/visualization ships in Phase 13), onboarding wizard UI, signals/connectors (Sentry/Datadog/PagerDuty → incidents → triage tasks), GitHub filed/fixed analytics, auto-merge + AI-undo revert, duplicate guards, board workflow filter, terminal detach/reattach.
