# Session tri-state simplification — Implementation Plan

**Started:** 2026-07-21 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Task-id:** `2026-07-21-session-states-simplification`
**Goal:** Collapse the dashboard's 5 statuses × 3 proc-states into three visible states — **running / stuck / done** — backed by the existing procwatch liveness machinery, plus a new graceful **Stop** action (`completed`, not `killed`) alongside the existing Kill.

**Architecture:** No DB migration. A single frontend helper `sessionState(session, nowMs)` derives the tri-state from existing DTO fields (`status`, `procState`, `endedAt` — which ingest already advances to "last activity" on every batch). Backend gains one endpoint: `POST /api/sessions/{id}/stop` (SIGTERM + existing escalation, row recorded as `completed`; works with no PID). Approved spec: [design.md](design.md).

**Tech stack:** Go 1.x (`net/http`, sqlite), React 19 + TS strict + Tailwind 4 (no web test runner — `tsc --noEmit` gates).

**Repo / branch:** `/Volumes/Work/swarmery` → branch `feat/swarmery-session-tri-state` off `main`.
⚠️ The working tree currently has uncommitted edits to `tools/swarmery/web/src/pages/Overview.tsx` and `web/package-lock.json` from another workstream — do NOT touch them: work in a fresh worktree (`git worktree add ../swarmery-tri-state main`) or ensure they are stashed/committed first.

## Phase sequencing

| Step | Doc | Repo area | Depends on | Parallelizable |
|---|---|---|---|---|
| 01 | [step-01-stop-endpoint.md](step-01-stop-endpoint.md) | `tools/swarmery/internal/api` | — | yes (backend only) |
| 02 | [step-02-tri-state-frontend.md](step-02-tri-state-frontend.md) | `tools/swarmery/web` | 01 (api client hits /stop) | after 01 |
| 03 | [step-03-overview-hero-spine.md](step-03-overview-hero-spine.md) | `tools/swarmery/web` | 02 (uses `sessionState`) | after 02 |

Critical path: 01 → 02 → 03 (03 touches `Overview.tsx` — the file with foreign uncommitted edits; resolve that before starting 03).

## Cross-cutting risks

- **`Overview.tsx` conflict** — foreign uncommitted local edits (33 insertions). Mitigation: fresh worktree from `main`; rebase cost is small.
- **Coverage floor** — `swarmery-ci.yml` gates Go coverage ≥ 70% (excl. `cmd/swarmery`, `web`, `internal/docsfs`). Step 01 ships handler tests in the same commit.
- **Stop vs ingest resurrection** — `completed` is deliberately non-terminal in ingest: a "stopped" session that keeps writing transcript records resurrects to `active`. This is by design (documented in the endpoint comment); the 5 s SIGTERM→SIGKILL escalation bounds it.
- **`endedAt` semantics** — the whole tri-state leans on `sessions.ended_at` = last-activity (`internal/ingest/ingest.go:356-357`). If that invariant ever changes, `stuck` detection breaks; the helper's doc comment pins it.

## Definition of Done

- [ ] `POST /api/sessions/{id}/stop` live: 202 + row `completed` (with-PID and no-PID paths), 409 on already-finished, 404 on unknown id; covered by Go tests; `make test` green; coverage ≥ 70%.
- [ ] Sessions page shows exactly three chip families: `working · <age>` (green), `stuck · quiet <duration>` (amber), `done` (dim, with `killed` marker where applicable); the `stale` ProcBadge kind is gone.
- [ ] Stop button on running sessions (and stuck sessions without PID); Kill remains on stuck-with-PID; both confirmed working against the live daemon on :7777.
- [ ] Overview hero counts only `running` as "still working"; stuck sessions surfaced separately; idle/zombie sessions no longer inflate the count; spine rows use the same tri-state.
- [ ] `cd tools/swarmery && make test` and `cd web && npm run build` both green; conventional commits; PR to `main`.
