# Needs-you queue + production-deploy approval class

**Started:** 2026-10-06 · **Status:** active

**Task-id:** `2026-10-06-needs-you-queue` · **Repo:** `/Volumes/Work/swarmery` (`tools/swarmery`, `tools/notch`) · **Spec:** [spec.md](spec.md)

## Objective

(A) Detect sessions that ended their turn and are waiting for a plain-text reply (`awaiting_reply`), optionally summarise the question with Haiku, and show everything blocked on the operator in one "Needs you" queue (API, web, notch). (B) Add a `prod-deploy` approval class: a remote yes can let a session build, never ship.

## Prior work reconciled

- **Session tri-state plan** (`swarmery-workspace/swarmery/workspace/archive/2026/07/21/session-states-simplification/plan/README.md`) is **shipped and archived**: `web/src/lib/sessionState.ts` collapses statuses into `running | stuck | done`. This plan does not reopen it. `awaiting_reply` maps to `running` in `sessionState()` (the process is alive) and is shown as a distinct chip tone, the same way `waiting_approval` already is (`web/src/components/SessionCard.tsx:150-152`).
- `POST /api/sessions/{id}/message` (`internal/api/session_message.go`) is the existing **resume-based** delivery. This plan deliberately does not use it for `awaiting_reply` (deferred by the operator): a live TUI plus a `claude -r` writer would race on one JSONL.

## Architecture decisions (verified in code)

1. **`awaiting_reply` is a `sessions.status` value.** No CHECK constraint exists (`internal/store/migrations/0001_init.sql:24`). It is **entered only by the status ticker** (`ingest.RecomputeStatuses`, `internal/ingest/status.go:79`, run every `--status-tick` from `internal/ingest/pipeline.go:342`), and **cleared for free** by the ingest upsert, which rewrites status from the time heuristic on every batch except `waiting_approval`/`killed` (`internal/ingest/ingest.go:451`). Status IN-lists that must learn the new value: `status.go:81`, `internal/procwatch/ticker.go:39` and `:138`.
2. **Finished vs waiting = transcript `entrypoint`.** `sdk-cli` (headless `-p`/SDK, including every daemon spawn via `internal/systemspawn`) never awaits a reply. Stored in a new `sessions.entrypoint` column (migration), parsed in `internal/ingest/record.go`, first-non-empty wins. Pre-migration rows have `''` = unknown → treated as interactive only if procwatch says alive.
3. **Liveness rule.** proc alive (`running|orphaned`) → stays `awaiting_reply` until reply or exit. proc unknown/NULL → allowed, but the existing idle→completed window (`--idle-window`, 30m) still closes it. proc `dead` → never.
4. **No `?` gate.** Measured: 90% of answered `end_turn`s carry no `?` (spec.md "Evidence"). `?` in the last paragraph only sets a display flag `asksQuestion`.
5. **Extractor** follows `internal/decide/claude.go` (`claudebin.Resolve` + `systemspawn.Attach` + `systemspawn.Run`, `--setting-sources project,local`) with model `route.ModelHaiku` (`internal/route/policy.go:253`, `claude-haiku-4-5-20251001`). Off by default (`--reply-extract`), cached per (session, turn id) in a new table, daily cap `--reply-extract-daily-cap` (default 40).
6. **Prod-deploy enforcement lives in `approvals.Service.Open`** (`internal/approvals/approvals.go:274`), **before** `matchRuleLocked` (`:349`): the row is inserted with `risk_class='prod-deploy'` and immediately resolved `resolved_elsewhere` via `local-only`; the long-poll handler already maps that to 204 (`internal/api/approvals.go:163-170`) and the shim fails open to the native dialog (`internal/hookshim/shim.go:172`). Defense in depth: `resolveLocked` refuses `approved` on such rows; `resolveApproval` (`internal/api/approvals.go:187`) returns 403 `prod_deploy_local_only` before calling the service.
7. **Pattern config**: neutral defaults in Go (`internal/approvals/prodguard.go`), plus daemon flag `--prod-deploy-patterns` (env `SWARMERY_PROD_DEPLOY_PATTERNS`), plus per-project `.claude/project.json` key `approvals.prodDeployPatterns` read by the daemon at match time (cached by mtime). Patterns reuse the existing rule glob (`approvals.ParseRulePattern`, `rules.go:43`). Nothing under `plugins/**` changes.
8. **Needs-you queue** is one read endpoint `GET /api/needs-you` in a new `internal/api/needs_you.go`; the web view refetches on existing WS frames (`session_updated`, `permission_requested`, `permission_resolved`). No new WS event type.
9. **Notch** keeps reading `GET /api/sessions` + `/api/approvals` + `/api/ws`; `AttentionModel.swift` learns `awaiting_reply`. `Package.swift` dependencies stay `[]`.

## Phase sequencing

| # | Phase | Doc | Depends on | Parallel |
|---|-------|-----|------------|----------|
| 1 | Entrypoint capture + awaiting_reply detector | `phase-1-awaiting-reply-detector.md` | — | with 2 |
| 2 | Production-deploy approval class | `phase-2-prod-deploy-class.md` | — | with 1 |
| 3 | Needs-you API endpoint | `phase-3-needs-you-api.md` | 1, 2 | — |
| 4 | Flag-gated Haiku reply extractor | `phase-4-reply-extractor.md` | 3 | with 5, 6 |
| 5 | Web Needs-you view + confirm-locally UI | `phase-5-web-needs-you.md` | 3 | with 4, 6 |
| 6 | Notch expands on awaiting_reply | `phase-6-notch-awaiting.md` | 1 | with 3, 4, 5 |
| 7 | Quality gate | `phase-7-quality-gate.md` | 4, 5, 6 | — |

**Critical path:** 1 → 3 → 5 → 7 (2 runs beside 1; 4 and 6 run beside 5).

**Branches:** one branch per phase off `main` (`feat/needs-you-p<N>-<slug>`), each a separate PR; later phases rebase on merged predecessors.

**Migration numbers:** latest on `main` is `0093`; unmerged `origin/perf/overview-series` already holds `0094_events_status_ts.sql`. Reserved here: phase 1 → `0095`, phase 2 → `0096`, phase 4 → `0097`. Every executor re-checks `ls tools/swarmery/internal/store/migrations` on `main` **and** `git ls-tree origin/<each open branch>` before committing and takes the next free number if taken (`internal/store/migrate_collision_test.go` fails on duplicates).

## Cross-cutting risks

- **Allowlisted / bypass-mode deploys never reach the guard.** The swarmery hook is a `PermissionRequest` hook; a command allowed by `settings.json` or run in bypass/auto mode never prompts, so the prod-deploy class cannot see it. Closing that needs a `PreToolUse` hook returning `permissionDecision: "ask"` — a change to hook installation (`internal/hookcfg`) and to operators' settings. Deferred to the separate plan `../../prod-deploy-pretooluse-ask/plan/` (operator decision 2026-10-06).
- **Background-task false positives.** A session that ends its turn while a `run_in_background` job runs looks like `awaiting_reply` until the `promptSource=system` notification arrives. Accepted for v1; the web view offers a per-viewer dismiss.
- **Status consumers.** New status value must not break `web/src/lib/sessionsView.ts` exhaustive maps (`:21`, `:29`, `:94`), `web/src/pages/Sessions.tsx:312`, `SessionDetail.tsx:71`, `Plans.tsx:1866` — phase 1 adds the type, phase 5 the UI; phase 1 must keep `npm run build` green by adding map entries.
- **Coverage floor 70%** — each Go phase ships its tests in the same commit.
- **Formatter is biome** — never `npx prettier` in `web/` (breaks the glossary drift test).
- **Shared checkout** — other agents commit in this repo; every phase works in its own worktree and stages explicit paths.

## Pre-mortem (three likeliest failures → where the plan answers them)

1. **False "awaiting" on headless or finished sessions** → phase 1 gates on `entrypoint != 'sdk-cli'` + liveness, with tests (b), (g), (i).
2. **Prod-deploy guard bypassed by an auto-approve rule or a later code path** → phase 2 places the branch before `matchRuleLocked` AND guards `resolveLocked`; test (b) uses a catch-all `Bash(*)` rule.
3. **Migration number collision with parallel branches** → numbers reserved per phase (0095/0096/0097), re-checked against open branches, `migrate_collision_test.go` in every Go phase's verify.

## Open questions for the operator

- ~~**Allowlisted / bypass-mode deploys**~~ — **decided 2026-10-06:** a separate plan, `../../prod-deploy-pretooluse-ask/plan/` (core plugin `PreToolUse` hook returning `ask`). Out of this plan.

## Definition of Done

- [ ] All SC-1…SC-10 in spec.md ticked by their covering phases.
- [ ] Seven phase PRs merged to `main`, each green on `swarmery-ci` / `notch-ci`.
- [ ] Phase 7 Completion Report pastes `make test`, `npm run build`, `npm test`, `swift test`, `scripts/scan-flavor.sh` output.
- [ ] `plan/SUMMARY.md` written by the phase 7 executor.
