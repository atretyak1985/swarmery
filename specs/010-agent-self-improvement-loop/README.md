# Agent Self-Improvement Loop — Implementation Plan

**Started:** 2026-07-23 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Close the last mile of the retro loop — the control plane generates evidence-backed diffs for `plugins/core/agents/*.md` via headless claude, human approves in the dashboard, daemon opens a PR, existing adoption/verify lifecycle measures the result.

**Architecture:** Two prerequisite fixes (error classification to de-noise the R2 metric; a 7-cell assessment ledger so tech-lead records first-person subagent evaluations) feed a new daemon package `internal/improve` that assembles an evidence bundle, spawns `claude -p`, stores diff proposals (migration 0021), and applies approved diffs behind hard guardrails (`scan-flavor.sh`, frontmatter, size cap) as a branch + PR via `gh`. Never auto-merge.

**Tech Stack:** Go 1.x (daemon, SQLite migrations), React 19 + TS (dashboard), markdown agent prompts (plugins/core), promptfoo (evals), `claude` CLI + `gh` CLI as external binaries.

**Spec:** `./design.md` (approved 2026-07-23). Task-id: `2026-07-23-agent-self-improvement-loop`.

## Key architecture decisions (grounded)

- **R2 counts the wrong thing.** `internal/advisor/rules.go:433` (`r2AgentErrorRate` + `agentErrorWindow` at `rules.go:380`) marks a run "failed" on ANY error event. Live data: implementation-agent 91.7% share with `success_rate 1.0`. Fix: classify normalized error-group keys (`normalizeErrKey`, `rules.go:104`, twin in `internal/api/errors.go:57`) into 4 classes; R2 counts only `behavior_fixable`. Metric renamed in the baseline snapshot (`advisor.go:98` `baseline.Metric`) so old baselines auto-rebaseline instead of comparing apples to oranges.
- **The ledger is the evidence source.** `plugins/core/agents/tech-lead.md:219` currently mandates 4 cells; `internal/wsingest/artifacts.go:386` (`parseLedger`) parses exactly 4. Both grow to 7 (`agent | phase | verdict | loops | quality | mistakes | artifact`), back-compatible. `retrospective-agent.md` gains a mandatory read of these rows. DB: migration `0020` widens `task_delegations` (schema born in `0018_retro.sql:56`).
- **Rewriter lives in the daemon**, not in tech-lead and not in a slash command (approved during brainstorming). New package `internal/improve` follows the `internal/toolproc` exec pattern (`toolproc.go:149`) for spawning `claude -p`. Proposals in new table `agent_change_proposals` (migration `0021`).
- **Apply is gated and idempotent.** Approve in dashboard → daemon re-checks `base_sha256` → `git apply` on branch `agent-improve/<agent>-<yyyymmdd>` → guardrails (`scripts/scan-flavor.sh`, frontmatter within first 15 lines, ≤120 changed lines) → commit + push + `gh pr create`. Merge is human. Post-merge adoption/verify is the EXISTING machinery (`internal/advisor/advisor.go:316` `detectAdoption`; verify at `advisor.go:532`).

## Phase sequencing

| Phase | Doc | Repo area | Depends on | Parallelizable | Estimate |
|---|---|---|---|---|---|
| 1. Error classification | `phase-1-error-classification.md` | `tools/swarmery` (advisor, api, web) | — | ∥ with 2 | 0.5–1 d |
| 2. Assessment ledger | `phase-2-assessment-ledger.md` | `plugins/core`, `evals`, `tools/swarmery` (wsingest, store) | — | ∥ with 1 | 0.5–1 d |
| 3. Rewriter backend | `phase-3-rewriter-backend.md` | `tools/swarmery` (improve, store, api) | 1, 2 | no | 1–1.5 d |
| 4. Gate UI + apply/PR | `phase-4-gate-ui-apply.md` | `tools/swarmery` (improve, api, web) | 3 | no | 1 d |

**Critical path:** 1 → 3 → 4 (phase 2 rides in parallel with 1 and merges before 3 starts).

**Branching:** the main checkout sits on `feat/architecture-map-dashboard` and may carry uncommitted web changes (`web/src/api/types.ts` + `web/src/mock/data.ts`; the architecture-map PRs #88/#89 themselves are already merged). Every phase MUST run in an isolated git worktree branched from fresh `main` (superpowers:using-git-worktrees), one branch per phase: `feat/retro-error-classes`, `feat/assessment-ledger`, `feat/agent-improve-backend`, `feat/agent-improve-gate`. Phases 1+2 open separate PRs; 3 branches from main after 1+2 merge; 4 branches from 3's branch (or main after 3 merges).

## Cross-cutting risks

- **web/src/api/types.ts merge conflicts** with in-flight #88/#89 — phases 1 and 4 both touch it. Mitigation: worktrees + rebase before PR; keep type additions append-only.
- **`normalizeErrKey` twins** (`advisor/rules.go:104` vs `api/errors.go:57`) must stay in lockstep — classification consumes the *normalized* key; put `classify.go` in `internal/advisor` and have the API import it rather than duplicating the table.
- **Ledger back-compat**: historical tasks re-scan on every ingest pass (content-hash gated). The 7-cell parser must not change parsing of existing 4-cell docs — pinned by fixture tests before touching the parser.
- **`claude -p` availability in launchd context**: PATH in the launchd plist was already extended for toolproc (2026-07-22); the improve runner must resolve the binary via the same lookup and fail into proposal `status=failed` with captured stderr, never crash the daemon.
- **Go coverage floor 70%** (`swarmery-ci.yml`, excludes `cmd/swarmery`, `web`, `internal/docsfs`): `internal/improve` ships with table tests from day one; the exec boundary is interface-mocked.

## Definition of Done (mirrors design.md)

1. `/api/retro/agents` returns `errors_by_class`; scorecards render the split; R2 fires on `behavior_failed_run_share` only.
2. A task run with new tech-lead yields 7-cell rows ingested into `task_delegations.loops/quality/mistakes`; retro artifact cites them; promptfoo contract case green.
3. Accepted R2/R4 card → "Generate improvement" → diff proposal with rationale visible in dashboard.
4. Approve → guardrail-green PR exists on GitHub; merge flips the linked recommendation to `adopted` with zero manual steps.
5. `make test` green, coverage floor holds, `npm run build` (tsc) green, `bash scripts/scan-flavor.sh` ✓ clean, core plugin semver bumped (2.1.0 → 2.2.0 in phase 2).
