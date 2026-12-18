# Design — Auto-provision on plugin enable

**Task-id:** `2026-07-24-auto-provision-on-toggle`
**Status:** design approved 2026-07-24; awaiting implementation plan.

## Problem

Enabling a pack in the dashboard toggles card only merges `enabledPlugins` into the project's `.claude/settings.json`. To actually *use* the pack the user must still run `/plugin install <pack>@swarmery` in a terminal, and for `architecture-pack` also run `/architecture-map` to produce the artifact the Architecture page serves. The user wants the toggle to make the pack "ready to use" with zero manual steps.

## Goal

On a successful plugin **enable** in the dashboard, the daemon:
1. Installs the pack into the Claude Code plugin cache (generic — for every pack; kills the manual `/plugin install` step universally).
2. For packs that declare a **provision action** (initially only `architecture-pack` → `/architecture-map`), runs it in the background, **idempotently** (skips when the artifact is already fresh).
3. Surfaces install/generate progress and errors on the Architecture page.

Decided trigger model (user choice): **auto on enable, idempotent** — first enable generates (expensive), re-enables are a free no-op via the freshness gate.

## Reused infrastructure (verified 2026-07-24)

| Capability | Source | Reuse |
|---|---|---|
| Headless `claude -p` spawn, binary resolution, session auth (no API key) | `internal/improve/runner.go` (`ClaudeRunner`), `claudeBin()` in `api/session_message.go` | REUSE |
| Async fire-and-forget + DB-row status pattern | `api/improve.go` `spawnImprove(fn)` + `agent_change_proposals` table | REUSE (pattern) |
| Toggle write path / hook point | `api/project_plugins.go` `putProjectPlugin` → `onboard.TogglePlugin` | hook after success |
| Freshness check (HEAD vs map) | `internal/githead.Resolve` + `analyzedAtCommit` parse (from PR #93 `tools_dash.go`) | REUSE |
| Live progress to SPA | WS bus (`ingest/bus.go`, `api/ws.go`) + settle-polling (`web/pages/Serena.tsx`) | REUSE |
| Marketplace catalog read | `internal/marketplace.Read` | REUSE (validation) |

toolproc.Manager is **not** reused — it models interactive start/stop processes; provisioning is fire-once, so the `spawnImprove` goroutine + durable DB row fits better (survives daemon restart as a detectable in-flight/failed row).

## Architecture

### 1. Trigger & orchestration (generic)

In `putProjectPlugin`, after `onboard.TogglePlugin` returns `res.Changed == true && req.Enabled == true`:
- Insert a `provision_jobs` row (`status='pending'`) and `spawnProvision(fn)` (goroutine; test seam mirrors `improveGo`).
- Single-flight per `(project_id, pack)`: if an active job exists, no-op.
- Global concurrency cap (default 2) so toggling several projects doesn't spawn many heavy `claude` runs at once; excess jobs wait.
- Gates: same `onboardCfg.Roots` fence as the toggle itself; plus env kill-switch `SWARMERY_AUTOPROVISION` (default enabled; `0`/`false` disables the whole behavior — toggle then reverts to settings-only).
- Toggle-**off** does nothing extra (artifact and cache left intact; YAGNI — no `claude plugin uninstall`).

### 2. Runner (install → freshness-skip → generate)

The job goroutine runs sequentially, updating the row's `status`/`last_line`/`error` and publishing a WS notification on each transition:

1. **`installing`** — `claude plugin marketplace update swarmery` (the CLI index is stale: it doesn't list `architecture-pack` and reports `core 1.2.0`), then `claude plugin install <pack>@swarmery` (idempotent; seeds the cache). Non-zero exit → `failed` with stderr tail.
2. **provision action lookup** — a small map `pack → action`; only `architecture-pack` present initially. Packs without an action finish at `installed` (terminal-success for the generic path).
3. **freshness gate (daemon-side, no claude spawn)** — for `architecture-pack`: read `<dir>/architecture-out/architecture-map.json`, compare its `analyzedAtCommit` to `githead.Resolve(dir)`. Equal → `skipped` (free). Missing/stale/unreadable-git → proceed.
4. **`generating`** — `claude -p` headless in the project dir with an explicit prompt (`Use the architecture-map skill to generate/refresh this repo's architecture map. Do not ask for confirmation.`), `--output-format text`, timeout **40 min**, binary via `claudeBin()`, session auth inherited. Exit 0 and artifact present → `done`; else `failed` with stderr/last-line.

Status enum: `pending → installing → (installed | generating) → (done | skipped | failed)`.

### 3. Data model

New migration `00NN_provision_jobs.sql`:
```sql
CREATE TABLE provision_jobs (
  id          INTEGER PRIMARY KEY,
  project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  pack        TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'pending'
              CHECK (status IN ('pending','installing','generating','installed','done','skipped','failed')),
  last_line   TEXT,
  error       TEXT,
  started_at  TEXT NOT NULL,
  finished_at TEXT
);
CREATE INDEX idx_provision_jobs_project ON provision_jobs(project_id);
```
On daemon startup, any row left in a non-terminal state (`pending`/`installing`/`generating`) from a previous process is marked `failed` ("interrupted by daemon restart") — the same self-heal a durable row buys us.

### 4. API & UI

- Extend the architecture section DTO in `/api/tools` with `provision: { state, lastLine, error } | null` (latest job for that project+architecture-pack).
- `web/pages/Architecture.tsx`: when `provision.state` is active (`installing`/`generating`) show a progress pill + `lastLine` (Serena idiom) instead of the "no map yet" empty state; on `failed` show the error with a retry affordance (re-toggle or a small "retry" button hitting a `POST …/provision` endpoint — retry endpoint is optional, see plan); on `done` the existing `hasMap` iframe renders.
- Progress delivery: WS notification type `provision_updated` + the existing `/api/tools` settle-poll fallback.

## Risks → first plan task is a feasibility spike

1. **Headless hang**: `claude plugin marketplace update` / `install` / `claude -p` must run under launchd (no TTY) without blocking on a confirmation prompt. Spike validates each; if a prompt appears, find the non-interactive flag (`--yes`/env) or fail fast with a clear message.
2. **Skill invocation**: headless `claude -p` must actually trigger the `architecture-map` skill. Spike runs the real prompt on a small repo and confirms `architecture-out/` is produced.
3. **Not-logged-in**: headless run fails cleanly → `failed` with a message telling the user to `claude login`.

If the spike shows headless generation is unreliable, fall back to the approved **auto-install-only + explicit Generate button** shape (design section 2 of the brainstorm) without re-planning the install half.

## Out of scope (YAGNI)

- Auto-refresh on staleness (R7-driven regeneration) — deferred.
- `claude plugin uninstall` on toggle-off.
- Provision actions for non-architecture packs (generic install applies to all; only architecture generates).

## Definition of Done

- Enabling `architecture-pack` for a project in the dashboard, with no terminal steps, results in the pack installed and `architecture-out/architecture-map.{json,html}` generated, visible on the Architecture page; progress and any failure are shown honestly.
- Re-enabling when the map is fresh is a free `skipped` (no `claude` spawn).
- Enabling any other pack installs it (no more manual `/plugin install`).
- `SWARMERY_AUTOPROVISION=0` fully disables the behavior; interrupted jobs self-heal to `failed`; `make test` + coverage floor green.

## Spike results (2026-07-24)

Cheap checks — all GREEN, headless, `< /dev/null` (no TTY), macOS shell (strictly easier than launchd):
- `claude plugin marketplace update swarmery` → exit 0, non-interactive. (`claude plugin list` still doesn't show architecture-pack — that view lists installed-by-reference plugins; not a blocker, install works regardless.)
- `claude plugin install architecture-pack@swarmery` → exit 0, seeds `~/.claude/plugins/cache/swarmery/architecture-pack/1.0.0`; second run → "already installed", exit 0 (idempotent, no prompt). Confirmed command forms for the pipeline.
- Tiny-repo headless probe: `claude -p` with the pack enabled listed `architecture-pack:architecture-map` → the skill IS loaded/visible headless. Strong de-risk of the generate step.

Note: the install step doubled as deploy — architecture-pack is now in the cache, so `/architecture-map` runs in project sessions (incl. ProjectA).

Pending: the expensive real-generate probe (Task 2 Step 2) — awaiting explicit go (cost gate).

### Real-generate probe (2026-07-24) — GO

Headless `claude -p` with the exact pipeline prompt, run on the swarmery repo:
- exit 0; `architecture-out/architecture-map.json` rewritten (47KB→59KB); `analyzedAtCommit` stamped to the HEAD at run start (c5fe059); validator: `✓ valid — 33 modules, 6 layers, 11 flows`.
- Proves headless `-p` end-to-end **invokes** the architecture-map skill (not just sees it) and produces a valid artifact.

**Verdict: GO** — all three risks cleared. Build phases proceed with the confirmed command forms. (Bonus: swarmery's stale map is refreshed — deploy-checklist item 5 done.)
