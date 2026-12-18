# Auto-provision on Plugin Enable — Implementation Plan

**Started:** 2026-07-24 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax.

**Task-id:** `2026-07-24-auto-provision-on-toggle`
**Goal:** Enabling a pack in the dashboard auto-installs it into the Claude Code plugin cache and, for `architecture-pack`, auto-generates the architecture map in the background (idempotent via a freshness gate), with progress/errors shown on the Architecture page.

**Architecture:** A new `internal/provision` package owns the pipeline (`claude plugin marketplace update` → `claude plugin install` → freshness-skip → headless `claude -p` generate), mirroring `internal/improve` (a `Runner` interface mocked in every test, a `Service` with a `spawnProvision`/`provisionGo` async seam, durable `provision_jobs` rows). `putProjectPlugin` enqueues a job after a successful enable. The Architecture DTO in `/api/tools` gains a `provision` field; the page settle-polls while a job is active (Serena idiom) — no changes to the frozen WS bus.

**Tech Stack:** Go 1.2x (`net/http`, `database/sql`+SQLite), React 19 SPA, headless `claude` CLI.

**Design doc:** `../DESIGN.md` (same task dir).

---

## Reference reading (implementers must read before touching code)

- `internal/improve/runner.go` — the `Runner` interface + `ClaudeRunner` (`claude -p` via PATH, timeout, stderr tail). Mirror it.
- `internal/api/improve.go` — `spawnImprove`/`improveGo` async seam, `h.Improve` service on Handler, 202 pattern, `agent_change_proposals` status handling. Mirror it.
- `internal/githead/githead.go` + `internal/githead/githead_test.go` — `Resolve(dir) (string, bool)` and its temp-`.git` test helpers (reused for freshness + tests).
- `internal/api/tools_dash.go` — `architectureDTO` (post-#93, with `analyzedAtCommit`/`headCommit`); the `provision` field slots onto the architecture DTO.
- `internal/api/project_plugins.go` — `putProjectPlugin`; the enqueue hook goes after `onboard.TogglePlugin` success.
- `internal/store/migrations/0021_agent_proposals.sql` + the store migration test/loader — pattern for `0022_provision_jobs.sql`.
- `web/src/pages/Serena.tsx` — settle-poll idiom (`SETTLE_POLL_MS`, `pollUntilSettled`); `web/src/pages/Architecture.tsx` — the page to extend.

## File structure

| File | Responsibility |
|---|---|
| `internal/provision/runner.go` (new) | `Runner` interface + `ClaudeRunner` (runs the `claude` binary: subcommands and `-p`). |
| `internal/provision/service.go` (new) | `Service`: enqueue (single-flight + concurrency cap), the install→freshness→generate pipeline, status transitions, startup heal. |
| `internal/provision/actions.go` (new) | `ProvisionAction` map (`pack → generate spec`); MVP one entry (`architecture-pack`). Keeps the pack→action policy in one small place. |
| `internal/provision/*_test.go` (new) | Table tests with a stub `Runner` + temp `.git`/map fixtures. |
| `internal/store/migrations/0022_provision_jobs.sql` (new) | `provision_jobs` table. |
| `internal/api/provision.go` (new) | `spawnProvision`/`provisionGo` seam; enqueue helper called from the toggle handler; (optional) `POST /api/projects/{id}/provision/retry`. |
| `internal/api/project_plugins.go` (modify) | Enqueue after successful enable. |
| `internal/api/tools_dash.go` (modify) | `provision` field on the architecture DTO. |
| `internal/api/handlers.go` / wiring (modify) | Attach `h.Provision`; call `HealStale()` at startup; wire `provisionGo` seam nil in prod. |
| `web/src/api/types.ts` (modify) | `ProvisionState` + `provision` on `ArchitectureProject`. |
| `web/src/pages/Architecture.tsx` (modify) | Progress pill + settle-poll while active + failed state. |
| `web/src/mock/data.ts` (modify) | Mock the new field. |

## Phase sequencing

| Phase | Doc | Depends on | Est. |
|---|---|---|---|
| 0. Feasibility spike (headless commands) | `phase-0-spike.md` | — | 0.25 d |
| 1. provision package (runner + service + pipeline) | `phase-1-provision-package.md` | 0 (uses the command forms it confirms) | 1 d |
| 2. migration + store + startup heal | `phase-2-migration-store.md` | 1 (Service API) | 0.25 d |
| 3. API: enqueue hook + DTO field | `phase-3-api-wiring.md` | 1, 2 | 0.5 d |
| 4. UI: progress + settle-poll | `phase-4-ui.md` | 3 (DTO shape) | 0.5 d |

**Critical path:** 0 → 1 → 2 → 3 → 4 (mostly sequential; the DTO shape in 3 gates the UI in 4).

**Branch:** single branch `feat/auto-provision-on-toggle` (one PR); each phase is a commit group. `tools/swarmery` only — no `plugins/**` changes, so `scan-flavor` is untouched (verify anyway).

## Cross-cutting risks

- **Headless hang / prompt** — Phase 0 gates this. If `claude plugin install` or `claude -p` blocks on a prompt under launchd, the plan pivots to the fallback (auto-install-only + explicit Generate button) — the install half is unchanged; only Phase 1's generate step and Phase 4's trigger differ. Do NOT proceed past Phase 0 until the three commands are confirmed non-interactive.
- **Skill invocation reliability** — Phase 0 confirms the real prompt produces `architecture-out/`. If flaky, the generate step retries once, then fails cleanly.
- **Cost surprise** — mitigated by the daemon-side freshness gate (no `claude` spawn when `HEAD == analyzedAtCommit`) and `SWARMERY_AUTOPROVISION=0` kill-switch.
- **Concurrency** — global cap (2) so bulk toggles don't spawn many heavy runs; single-flight per (project, pack).
- **Not-logged-in** — headless run fails → `failed` row with a "run `claude login`" message; surfaced in the card.
- **Coverage floor (70%)** — the `Runner` is an interface mocked in every test; the pipeline, enqueue, single-flight, freshness-skip, and heal are all unit-tested against the stub. Keep `provision` package well above the floor.

## Definition of Done

- Enabling `architecture-pack` for a project via the dashboard (no terminal) → pack installed + `architecture-out/architecture-map.{json,html}` generated + visible on the Architecture page; progress and failures shown honestly.
- Re-enabling when `HEAD == analyzedAtCommit` → `skipped`, zero `claude` spawn (assert in a test via the stub Runner recording zero generate calls).
- Enabling any other pack → installed (generic; no generate).
- `SWARMERY_AUTOPROVISION=0` disables the whole behavior (toggle reverts to settings-only).
- Interrupted (`pending`/`installing`/`generating`) rows self-heal to `failed` on startup.
- `cd tools/swarmery && make test` green (race-clean), coverage floor holds; `web npm run build` green; `bash scripts/scan-flavor.sh` ✓ clean.

## Follow-ups (out of scope)

- Auto-refresh on R7 staleness.
- `claude plugin uninstall` on toggle-off.
- Generate actions for non-architecture packs.
