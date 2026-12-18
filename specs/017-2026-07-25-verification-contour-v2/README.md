# Verification Contour v2 — Implementation Plan

**Started:** 2026-07-25 · **Status:** archived

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship a thin, deterministic two-pipeline verification contour — post-hoc trajectory scoring of real agent runs + a pre-merge golden-eval CI gate — with first-pass success rate as the north-star metric.

**Architecture:** Two independent pipelines sharing one scoring vocabulary. Pipeline A (`internal/trajeval`) reads ingested `events` for a session, runs deterministic anti-pattern detectors + first-pass computation, persists to new `trajectory_*` tables, and surfaces via advisor R8 + Analytics + Retro. Pipeline B expands the promptfoo corpus to 6 seed agents and adds a hybrid CI gate (hard-block on deterministic asserts, soft-warn on `llm-rubric`) to the marketplace CI.

**Tech Stack:** Go (`tools/swarmery`, SQLite, `database/sql`), Bash + `jq`, promptfoo YAML, GitHub Actions.

**Spec:** `../plan/DESIGN.md` (this task dir). Origin + research in `[[verification-contour-v2]]` memory.

---

## Architecture decisions (grounded in the codebase)

| Decision | Reality in code | Consequence |
|---|---|---|
| Detectors read **events**, not turns | `events(session_id, turn_id, type, tool_name, payload)` — types `tool_call / test_run / commit / file_change / subagent_start / subagent_stop / session_end` (`0001_init.sql`) | `trajeval` scans the per-session event stream; a turn-only view lacks tool/test signals |
| Next migration is **0032** | latest is `0031_task_playbook.sql` | new file `0032_trajectory_scores.sql` |
| Trajeval batch piggybacks the daemon tick | `advisor.Run(db, time.Now())` is called at `cmd/swarmery/main.go:855` (startup + 24h ticker) and `internal/api/retro.go:1270` (manual) | add `trajeval.Compute(db, now)` immediately before those calls — **no new loop** (satisfies the spec's "not a separate daemon loop") |
| Advisor **R8** follows the R7 template | `finding{rule,targetKind,target,title,detail,evidence}` + rule slice in `advisor.Run` (`rules.go`) | R8 emits one finding per (agent, anti-pattern); notification only |
| Eval import already exists | `evals.Import(db, agentName, path) (Result, error)` → `eval_*` tables → Retro chips | Pipeline B reuses it; no new import code |
| CI gate lives in **`.github/workflows/ci.yml`** | `swarmery-ci.yml` triggers only on `tools/swarmery/**`; `ci.yml` runs on every PR and owns `plugins/**` | the promptfoo gate + `eval-gate.sh` step is added to `ci.yml`, not `swarmery-ci.yml` |
| Assert class by **type**, not a manual tag | promptfoo assertion objects carry `type` (`contains/regex/equals/llm-rubric/...`) | `eval-gate.sh` treats a failing `llm-rubric` as soft (`::warning::`, exit 0) and any other failing type as hard (exit 1) — no `metric:` convention needed (supersedes DESIGN §"scripts/eval-gate.sh") |

## Phase sequencing

| Phase | Repo / area | Depends on | Parallelizable |
|---|---|---|---|
| **P1** — `internal/trajeval` core + migration 0032 | `tools/swarmery` (Go) | — | with P3 |
| **P2** — surfacing: advisor R8 + Analytics first-pass API + Retro chips | `tools/swarmery` (Go + web) | P1 | — |
| **P3** — 6 seed promptfoo suites (`evals/agents/*.yaml`) | `evals/` (YAML) | — | with P1 |
| **P4** — `scripts/eval-gate.sh` + `ci.yml` step + results import | `scripts/`, `.github/workflows/ci.yml` | P3 | — |

**Critical path:** P1 → P2 (Go pipeline). P3 → P4 (eval pipeline) runs in parallel. Both land independently — each phase produces working, testable software on its own.

## Cross-cutting risks

- **Event-stream sparsity:** some older sessions predate skill/attribution ingest (migration 0017). Detectors must be best-effort (skip, never panic) and first-pass must fold missing signals to a defined value (treat "no re-dispatch evidence" as first-pass = true, and log nothing — mirrors `evals.go` tolerance).
- **Coverage floor:** `swarmery-ci` enforces a **70% gated Go coverage floor**. Every Go task is TDD-first so `internal/trajeval` clears the floor on its own.
- **promptfoo token cost:** the 6 seed suites run against `claude-haiku-4-5` (cheap) with a `claude-sonnet-4-6` judge only for `llm-rubric` asserts; hard asserts are deterministic and judge-free.
- **Flaky soft asserts:** `llm-rubric` is non-deterministic — that is exactly why it is soft-only in this iteration; it never blocks a PR.
- **Neutrality:** any prose added under `plugins/**` (none planned) must pass `scripts/scan-flavor.sh`. Eval suites live under `evals/`, outside the neutrality scan scope.

## Definition of Done (rolls up phase acceptance criteria)

- [ ] P1: `internal/trajeval` with `detectSearchLoop`, `detectVerifySkip`, `firstPass`, `Compute`, table-tested; migration `0032` applied; `make test` green ≥70%.
- [ ] P2: advisor **R8** emits anti-pattern findings; `/api` exposes per-agent first-pass rate; Retro shows trajectory chips.
- [ ] P3: `evals/agents/{tech-lead,verification-agent,implementation-agent,security-auditor,commit-message,guardrail-checker}.yaml` with hard + soft asserts; local `npx promptfoo eval` passes.
- [ ] P4: `scripts/eval-gate.sh` (hybrid policy) + shell test; `ci.yml` runs promptfoo → gate → import; hard fail blocks PR only on non-`llm-rubric` asserts.
- [ ] Plugin semver bumped only if `plugins/**` is touched (not expected); neutrality scan clean.

## Execution order for a driver

Dispatch **P1** and **P3** first (parallel, independent). On P1 green → **P2**. On P3 green → **P4**. Review between phases.
