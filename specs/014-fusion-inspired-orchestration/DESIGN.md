# Fusion-Inspired Orchestration — Design Synthesis

**Task-id:** `2026-07-24-fusion-inspired-orchestration`
**Sources:** three analysis rounds on 2026-07-24 — (1) Fusion README + docs (github.com/Runfusion/Fusion), (2) full source exploration of the local clone at `/Volumes/Work/Fusion` (engine, agent runtime, dashboard, missions/routines), (3) 18 UI screenshots (onboarding wizard, project-scoped sidebar, board, task detail, Planning Mode, Workflows graph, Memory, Insights, launch TUI console).

## 1. Strategic verdict

**Fusion is orchestration-first; swarmery is observation-first.** Fusion drives agents itself (task → PROMPT.md contract → executor in a git worktree → review → squash-merge), all from a kanban board. Our daemon sees everything (transcripts, cost, call trees, retro, approvals) but the user still launches work by hand in a terminal.

**Our structural advantage to preserve:** Fusion wrote its own execution engine (own executor sessions, own tools, own permission engine — 12k+ commits, a large share of which are fixes to that engine's edge cases). We ride on real Claude Code: subscription auth, plugins, skills, the whole core pack work for free. Therefore: **adapt Fusion's ideas to the model "Go daemon dispatches real headless Claude Code sessions"** — never rebuild the engine.

**Validation from Fusion's own source:** none of its subsystems actually require persistent agent processes. Heartbeat is a stateless pass (read inbox → classify → one action → exit); identity/memory/mailbox are just durable stores loaded at run start. Our ephemeral model (routines + headless sessions) delivers the same value without durable-agent zoo, org charts, or mailboxes.

## 2. What we adopt (three waves)

### Wave 1 — close the intent→execution loop
1. **Task board + dispatcher.** Promote the read-only `tasks` table into an active dispatch queue: `POST /api/tasks`, kanban columns Triage→Todo→In Progress→In Review→Done→Archived, a daemon dispatcher that takes the top Todo task, creates a worktree `swarm/{task-id}`, and spawns `claude -p` in it. Task↔session linkage becomes explicit (we generate the session UUID). Our workspace step-docs already ARE Fusion's PROMPT.md contract (scope, steps, acceptance criteria, guardrails) — better ones, in fact.
2. **Reusable worktree package** generalizing `internal/improve/apply.go`, with Fusion's hard-won invariants baked in (see §4).
3. **Project-first IA.** Screenshot insight: everything revolves around a selected project — pick a project, the whole sidebar rescopes. Add `/p/{slug}/…` workspace mode over existing pages + a persistent status bar (`Waiting n · Running n · Blocked n`). Keep the global fleet level (our strength; Fusion's weakness).
4. **Real session chat + steering** on top of the existing resume-message endpoint + tail ingest (streaming already works; needs chat UI + optimistic sends).

### Wave 2 — automatic quality + schedule + DX
5. **Auto-verification.** After a linked session ends, a bounded non-mutating headless verification run grades acceptance criteria. Verdicts: PASS / FAIL / **INCONCLUSIVE** (first-class, distinct from FAIL — spawns no fix task). Retry budget (3) inherited by fix tasks from the root. Tree-hash cache skips re-verification of unchanged trees. Stale-run reaper.
6. **Routines** — cron/webhook-triggered steps (`command | ai-prompt | create-task`), catch-up policy, run history. Immediate uses: nightly advisor re-run, weekly security-audit/deps-check, architecture-map staleness refresh.
7. **Planning Mode page** — "idea → structured task": textarea → headless planner session; its AskUserQuestion prompts already flow through our approvals channel (PR #30 mechanism); plan lands in workspace; activation creates board tasks.
8. **Console/DX** — `swarmery status` + `swarmery console` (bubbletea TUI attaching to the daemon: system panel, live WS event feed, approvals y/n from terminal, dispatcher pause hotkey), structured daemon logs with subsystem tags + startup-phase timings, `/api/logs` ring buffer.

### Wave 3 — scale, policy, full-dashboard parity
9. **Epic rollups** — plan in workspace = epic; phases = groups; "activate phase" creates Todo tasks from step-docs; progress from acceptance checkboxes. (Deliberately NOT Fusion's 5-level Mission→Milestone→Slice→Feature→Task — our workspace plans already carry the hierarchy.)
10. **Dependency graph** — `dependencies` on tasks (gate: resolved only when dep is done/archived) + graph view.
11. **Permission presets** — category layer (`git_write`, `file_write_delete`, `command_execution`, `network_api`, `task_mutation`) + presets `unrestricted / approval-required / locked-down` over the existing low-level `approval_rules`; approval cards showing full context (command, args, cwd) inline.
12. **Memory tab + per-project insights** in the project workspace.
13. **Playbooks (selectable workflows)** — user-requested upgrade from follow-up: markdown-defined execution recipes (quick-fix / standard / review-heavy / plan-first), selectable per task on the board, multi-stage dispatch in one worktree, per-playbook verify strictness; built-ins read-only + duplicate-to-project (Fusion's own model and our graduation rule). Visual AUTHORING stays a follow-up; visualization ships now.
14. **Analytics uplift** — Command-Center audit adoptions (see §7): autonomy ratio, SDLC funnel, productivity (LOC/languages/duration percentiles/hours-saved-estimate), cost-per-task, cache-hit, playbook rollup + the **Usage popover** (subscription windows with pace; OAuth spike with honest telemetry-estimate fallback).
15. **Embedded terminal** — user-requested upgrade from follow-up: bottom dock in the workspace + per-task worktree terminal (xterm.js + PTY-WS, strict cwd allow-list).
16. **Themes** — mode (light/dark/system) + 6 curated palettes on Tailwind tokens (NOT their 70).
17. **Agent Hub** — Fusion's Agents split-pane adapted: roster + per-agent profile with tabs Overview/Runs/Tasks/Activity/Insights/Definition, aggregating what already exists across System (definition/versions), Retro (scorecards/lessons/proposals), Analytics (cost) and Sessions (runs). Mail/Employees/Soul/Memory tabs deliberately skipped (durable-agent artifacts, §3); "Run now" = QuickEntry prefilled `@<agent>:`.
18. **System Hub** — the hub pattern extended to the whole catalog, grouped by ROLE: Agents (who works) · Toolkit = Skills/Commands/Templates (invocable capabilities, one section) · Hooks (runtime wiring + lint) · Insights-as-inbox with count badge (advisor + drift + lint merged, actionable lifecycle). Project mode shows the EFFECTIVE view (enabled packs + project overrides with resolution badges). Definition editing stays on the existing versioned write surface; only new write = template copy-to-project.

## 3. What we deliberately do NOT take
- **Own executor engine / model-lane plumbing** — Claude Code does this (agent frontmatter, editable in our System editor). Per-task model override = just `--model` on spawn.
- **Durable agents with heartbeats, mailbox, org chart, "440+ agents in 16 companies"** — office simulation; 80% of heartbeat value = a routine on a schedule.
- **Multi-node mesh + PostgreSQL** — local SQLite daemon is our simplicity; revisit only with a real second node.
- **Free-form graph workflow EDITOR** — the runtime for arbitrary node graphs is a huge maintenance surface. We take selectable playbooks + read-only stage visualization + prompt editing via duplication (Wave 3 #13); drag-graph authoring only if playbooks prove insufficient.
- **70 themes** — we ship 6 curated palettes on semantic tokens (Wave 3 #16); every shipped palette must look intentional everywhere.

## 7. Command Center audit (2026-07-24, per-tab verdicts)

Full tab-by-tab exploration of `packages/dashboard/app/components/command-center/`. Verdicts vs our existing Analytics (cost/tokens timeseries, project breakdown, agent×project matrix, tool/skill/duration/error stats):

| Fusion tab | Essence | Verdict |
|---|---|---|
| Overview | Stat cards (tokens/cost, autonomy, runs, tasks done, models, signals) + live strip + SDLC funnel + top-8 model charts | **ADOPT** (cards+funnel → Phase 14) |
| Tokens | Model breakdown, in/out/cached, granularity hour/day/week, cost table | HAVE (add cache-hit card) |
| Tools | Autonomy ratio = toolCalls/interventions; category share | **ADOPT** (ratio+interventions → Phase 14) |
| Activity | Sessions/messages/agents trends + stickiness DAU/MAU + run outcomes | partial HAVE; stickiness SKIP (single user) |
| Productivity | Commits, PRs, LOC (`additions+deletions`), hours saved = LOC/15, duration avg/p50/p90, language mix | **ADOPT** (→ Phase 14; our `file_changes` already holds the data) |
| Review artifacts | Cross-task deliverables gallery | SKIP |
| Team | Per-agent rollups + org chart + heartbeat controls | HAVE (matrix covers it) |
| Workflows | Per-workflow tokens/cost/tasks | **ADOPT** as per-playbook rollup (→ Phase 14, after 13) |
| Ecosystem | Active models, plugin activations, task-share per model | partial (task-share per model — cheap card, Phase 14 optional) |
| GitHub / GitLab | Issues filed/fixed by the system, net, per-repo | follow-up (needs issue tracking we don't do yet) |
| Signals | Incidents, MTTR, by source/severity | follow-up (with signals/connectors) |
| System | CPU/mem/heap gauges + runaway-process killer | HAVE (health) ; killer idea noted for console |
| System controls / Plugins / Nodes | Ops controls, plugin manager, mesh nodes | SKIP (we have our own plugin toggles; no mesh) |
| Reliability | SLO/uptime/error budgets | SKIP for a local daemon |
| Mission Control | Live funnel + in-flight runs, 5s push+poll | HAVE via board + status bar |

Formulas adopted verbatim: autonomy `toolCalls/interventions`; hours-saved `LOC/15` (always labeled estimate); percentiles nearest-rank; completion rate `done/entered`; cache-hit `cached/(in+out+cached)`; cost-per-task `cost/tasksDone`. Poll discipline copied: 15s only-while-tab-open, background revalidation without loading flash.

## 4. Crown jewels — contracts to port near-verbatim

### 4.1 Executor discipline (Fusion `packages/engine/src/executor.ts:1337-1574`)
Inject into every dispatched task prompt:
- **Zero-commit honest exits (sentinels):** `PREMISE STALE: <reason>` (work already on HEAD), `NO-OP:`, `DUPLICATE: <task-id>`, `REDUNDANT: <reason>`.
- **Blocked exit:** finish with outcome `blocked` + `blockedBy` list — never skip-to-fake-done.
- **Anti-laundering gate (their FN-8141):** daemon refuses task completion when steps were bulk-skipped without review verdicts. Enforced daemon-side, not just prompt-side.

### 4.2 Adversarial merge reviewer (Fusion `merger-ai-prompts.ts:273-318`)
Read-only judge, four axes: completeness / no collateral / conflict soundness / honest commit message. **Bias to reject when uncertain.** Verdict line `REVIEW_VERDICT: approve|reject`; fail-safe: missing/garbled verdict → reject (blocking). Parser lesson (FN-8004): walk backward from the end; collect reasons on BOTH sides of the verdict line; track markdown fences so diff blocks don't shadow conclusions.

### 4.3 Clean-room AI merge (Fusion `merger-ai-prompts.ts:161-271`)
Squash-merge in a detached checkout; resolve conflicts in favor of the task branch's intent; fix only NEW failures the merge introduced; exactly one commit; commit trailer `Fusion-Task-Id:` → ours: **`Swarm-Task-Id: <task-id>`** — deterministic task↔commit attribution replacing cwd/time heuristics, and the basis of foreign-commit (contamination) detection.

### 4.4 Scheduler mechanics (Fusion `scheduler.ts`)
- **File-scope overlap gate:** tasks with overlapping declared file scope never run concurrently (`pathsOverlap` on candidate vs active leases). Without it, parallel worktrees guarantee merge hell. Our step-docs already declare file scope — parse and enforce.
- **Three limits:** maxConcurrent sessions (default 2), maxWorktrees (4), one shared semaphore across all AI lanes; semaphore leak recovery when sessions are killed.
- **Event-driven fast path + poll fallback:** task create/unpause/completion triggers immediate `schedule()`; polling (15s) is only insurance. Lesson FN-3895: unblocking dependents on dependency completion must be an EVENT, not a sweep.
- **Two pause flags** (`paused` system, `user_paused` manual) — either parks the task.

### 4.5 Worktree invariants (Fusion `worktree-acquisition.ts`)
- Pin fresh worktrees to an explicit startPoint — NEVER ambient root-checkout HEAD (their FNXC:WorktreeIsolation).
- "Never return repo root as a worktree" is a **runtime invariant**, not a prompt instruction.
- Clean stale `index.lock` + orphaned `.git/worktrees` registrations early in acquisition; transient `git worktree list` failures → retry, don't destroy.
- **Fork point:** "files changed" diffs fork-point→tip, measured against the LOCAL integration branch first (it can be ahead of origin).

### 4.6 Verification (Fusion `merger.ts`, `mission-verification`)
- `INCONCLUSIVE` verdict (verification could not run/conclude) routes to needs-attention, spawns no fix task.
- Fix tasks consume the ROOT task's retry budget (default 3); exhaustion → blocked; dedup fixes by run id.
- Tree-hash cache: `git rev-parse HEAD^{tree}` + command → skip identical re-runs.
- Verification semaphore (default 1) so parallel tasks don't stack compiles.
- Stale-run reaper (theirs: 6h; ours: 2h for headless runs).

### 4.7 Dashboard patterns (Fusion `packages/dashboard`)
- Approval card with full gated-action context (tool, command, args, cwd) inline.
- Optimistic steering comments (future timestamp, reconcile on fetch).
- Quick-entry input directly in the intake column (no modal).
- Cost badge per task card (we already have richer telemetry).
- Liveness: heartbeat timeout + keepalive probe on the realtime channel (our WS can die silently too).

### 4.8 Launch console (screenshot: Fusion TUI v0.73)
Startup narration with per-phase timings; System block (version/engine/URL/token); tagged log ring (444/1000) with wrap/filter keys; hotkeys that ACT (pause engine, kill runaway processes); settings snapshot on screen. Our form: attach-client TUI (daemon stays under launchd), not a foreground process.

## 5. Fusion reference map (for implementers)

| Mechanism | Fusion reference (local clone) |
|---|---|
| Scheduler, overlap gate, semaphores | `/Volumes/Work/Fusion/packages/engine/src/scheduler.ts` |
| Executor prompt contract, sentinels | `/Volumes/Work/Fusion/packages/engine/src/executor.ts` (1337–1574) |
| Step runner, baseline/RETHINK | `/Volumes/Work/Fusion/packages/engine/src/step-runner.ts` |
| Worktree acquisition/invariants | `/Volumes/Work/Fusion/packages/engine/src/worktree-acquisition.ts`, `worktree-pool.ts`, `branch-conflicts.ts` |
| Merge prompts + verdict parsing | `/Volumes/Work/Fusion/packages/engine/src/merger-ai-prompts.ts` (43–318) |
| Merge flow, verification cache, fix agent | `/Volumes/Work/Fusion/packages/engine/src/merger.ts`, `auto-merge-finalization.ts` |
| Routines schema + scheduler | `/Volumes/Work/Fusion/packages/core/src/routine.ts`, `/Volumes/Work/Fusion/packages/engine/src/routine-scheduler.ts` |
| Missions/validation contracts | `/Volumes/Work/Fusion/packages/core/src/mission-types.ts`, `mission-store.ts`; `docs/missions.md` |
| Permission categories/presets | `/Volumes/Work/Fusion/packages/core/src/agent-permission-policy.ts`, `/Volumes/Work/Fusion/packages/engine/src/agent-action-gate.ts` |
| SSE bus / realtime liveness | `/Volumes/Work/Fusion/packages/dashboard/app/sse-bus.ts` |
| Kanban/task detail UI | `/Volumes/Work/Fusion/packages/dashboard/app/components/{Board,Column,TaskCard,TaskDetailModal,TaskChatTab,TaskReviewTab}.tsx` |
| Signals/connectors (follow-up) | `/Volumes/Work/Fusion/docs/signals-connectors.md` |
| Domain glossary (excellent) | `/Volumes/Work/Fusion/CONCEPTS.md` |

## 5a. Workspace → platform (decision, 2026-07-24)

User intent: stop interacting with `/Volumes/Work/swarmery-workspace` by hand. Decision: **files stay the storage medium; the platform becomes the only interface** — NOT a DB-only migration. Rationale: every core-pack agent reads/writes plans as markdown via normal Claude Code tools (a DB-only store would require custom API tooling in every session); the workspace git repo gives free versioning/portability; Fusion itself keeps PROMPT.md contracts as files with the DB as index. Implementation across the program: create = Planning Mode (Phase 8); read/track/activate = Plans/Epics with rollups (Phase 10); **edit = plan-doc editor + UI checkbox toggles in Phase 10** (versioned-backup PUT, same idiom as Memory); execution tracking = board/dispatcher/verify (Phases 1/3/6); retro artifacts already ingested (wsingest). End state: the folder is invisible infrastructure (optionally relocatable under `~/.swarmery/workspace` later — pure config, `AGENT_WORKSPACE_ROOT` already parameterizes it). The CLAUDE.md §11 hard rule (plans live in the workspace, never in code repos) stays intact — the platform writes to the same place the rule mandates.

## 6. Follow-ups (explicitly out of program scope)
- Visual playbook AUTHORING (drag-graph editor) — selection/visualization/duplication ship in Phase 13.
- Tech-lead 9-phase DAG rendered in System ("Playbooks of the core pack" read-only view).
- Onboarding wizard UI over the existing onboard API.
- Signals/connectors (Sentry/Datadog/PagerDuty webhooks → incidents → triage tasks) + the Signals analytics tab.
- GitHub filed/fixed analytics (needs issue-tracking integration first).
- Playbook filter in the board header.
- Auto-merge of green tasks (needs auto-verification confidence first); AI-undo revert flow.
- Duplicate guards on task creation (needed once routines create tasks automatically).
- Terminal detach/reattach (v1 PTYs die with the tab).
- Runaway-process auto-killer with memory threshold (Fusion's vitest killer, generalized) in `swarmery console`.
