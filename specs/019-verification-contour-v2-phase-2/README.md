# Verification Contour v2 — Phase 2 (LLM-judge) Implementation Plan

**Started:** 2026-07-25 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add an advisory LLM-judge that post-hoc scores real agent trajectories on a 4-dimension rubric (headless `claude -p`), stores the scores, and surfaces them in Retro — never gating a merge.

**Architecture:** New Go package `internal/trajjudge` mirrors the headless-claude `Runner` pattern from `internal/improve`. On the daemon tick, after `trajeval.Compute`, it selects candidate sessions (deterministic-layer-flagged + a bounded random sample), summarizes each trajectory from `events`/`turns`, asks `claude -p` for a strict-JSON rubric verdict, and persists to a new `trajectory_judgments` table surfaced by the API + Retro.

**Tech Stack:** Go (`tools/swarmery`, SQLite, `database/sql`, `os/exec`), React (Retro page), GitHub Actions (existing CI).

**Spec:** `./DESIGN.md`. Origin: `[[verification-contour-v2]]` memory (this is the deferred phase-2 of the merged MVP).

---

## Architecture decisions (grounded in the codebase)

| Decision | Reality in code | Consequence |
|---|---|---|
| Reuse the headless-claude pattern | `internal/improve/runner.go` — `Runner` interface `Run(ctx, prompt) (string, error)` + `ClaudeRunner` shelling `claude -p --output-format text`, PATH lookup, `context` timeout | `trajjudge` defines its own tiny `Runner` interface (same signature) + a `ClaudeRunner` that adds `--model <id>` for judge-model pinning; tests use a mock |
| Detectors/scores already exist | `trajectory_scores` / `trajectory_findings` (migration `0032`, deterministic axis) | judge reads findings to pick flagged candidates; writes a **separate** `trajectory_judgments` table (subjective axis), never mutating `0032` tables |
| Next migration is `0033` | latest is `0032_trajectory_scores.sql` | new file `0033_trajectory_judgments.sql` |
| Agent grain is normalized lowercase | `trajeval.normAgent` lowercased storage; API/Retro key on it | `trajjudge` stores `agent` via the same fold so Retro joins line up |
| Judge runs on the daemon tick | `trajeval.Compute(db, now)` is called at `cmd/swarmery/main.go` (the `runAdvisor` closure, startup + 24h) and `internal/api/retro.go` (`retroAdvise`, async goroutine) | `trajjudge.Score(db, runner, now, capN)` is called right after each `trajeval.Compute` — no new loop |
| Config via `SWARMERY_*` env | `main.go` reads `os.Getenv("SWARMERY_*")` for flag defaults | `SWARMERY_TRAJJUDGE_CAP` (default 10) + `SWARMERY_TRAJJUDGE_MODEL` (default `sonnet`) |
| Advisory-only | — | NO code path gives a judgment gate/block power; it feeds Retro + API only |

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | `internal/trajjudge` core + migration 0033 | `phase-1-trajjudge-core.md` | — |
| 2 | Surfacing: daemon/retro hooks + config + API + Retro web | `phase-2-surfacing.md` | Phase 1 |

**Critical path:** Phase 1 → Phase 2 (strictly sequential; Phase 2 wires and displays what Phase 1 computes). Each phase produces working, testable software on its own (Phase 1 is unit-testable end-to-end via a mock Runner without any UI).

## Cross-cutting risks

- **Token cost:** every judged candidate is a real `claude -p` call. Mitigated by the hard per-tick `capN` (default 10) and by judging each session once (idempotent on `UNIQUE(session_id, agent, model)`).
- **`claude` binary absent** (CI, headless boxes): `Score` must be a quiet no-op (one log line), never an error — mirror how `improve` tolerates a missing binary. The daemon and deterministic layer work without the judge.
- **Non-deterministic model output:** `parseJudgment` must be strict-but-tolerant — reject malformed/partial verdicts (skip the candidate) rather than persist garbage.
- **Coverage floor:** `swarmery-ci` enforces 70% gated Go coverage; every Go task is TDD-first so `internal/trajjudge` clears it alone.
- **Neutrality:** no `plugins/**` files are touched → no plugin semver bump; `internal/trajjudge` is control-plane code, outside the neutrality scan.

## Definition of Done (rolls up phase acceptance criteria)

- [x] Phase 1: `internal/trajjudge` (`trajjudge.go` + `prompt.go`) with `Runner`, `Score`, `summarizeTrajectory`, `buildRubricPrompt`, `parseJudgment`, candidate selection, persist; migration `0033` + smoke test; `make test` green ≥70%.
- [x] Phase 2: daemon + retro hooks call `Score` (bounded `capN`), best-effort; `SWARMERY_TRAJJUDGE_CAP` / `_MODEL` config; `GET /api/analytics/trajectory-judgments`; Retro judgment panel/chip.
- [x] Advisory-only: no judgment can block a merge (verified by absence, not assertion).
- [x] Neutrality scan clean; no `plugins/**` touched.

## Execution order for a driver

Dispatch Phase 1; on green → Phase 2. Two-stage review (spec then quality) after each phase, as in the MVP.
