# Phase 4 — Quality gate: whole suites, guide, a real plan
Status: In progress
**Covers:** SC-1, SC-2, SC-3, SC-4, SC-5, SC-6, SC-7, SC-8
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 3 · **Estimate:** S
**Verify:** normal
**Review:** off
**TDD:** off — documentation and whole-suite checks, no behaviour changes
**Effort:** medium

## In plain words

Остання фаза перевіряє все разом і описує критика в посібнику двома мовами. Потім оператор пише один справжній план і дивиться, чи критика доречна, бо тести цього не покажуть. Також фаза дає команду, яка рахує, скільки пунктів оператор узяв. За цим числом після десяти планів вирішуємо, чи критик лишається.

## Goal

The whole suites pass, the guide describes the critic, and the operator has seen it on one real plan.

## Out of scope

- No new behaviour: a defect found here is fixed in the smallest way or reported.
- No change to the prompt because of one real run.

## Files to Create / Files to Modify

- Modify `tools/swarmery/docs/guides/guide-plans.md`, `tools/swarmery/docs/guides/uk/guide-plans.md` — the stop after `plan`, the setting, the routes table.
- Create `tools/swarmery/internal/plancritic/prompt_eval_test.go` behind the `prompteval` build tag.
- Create `specs/101-plan-critic/SUMMARY.md`.

## Implementation Details

**Guide.** Say what the critic reads, that it misses things and blocks nothing, what a point about `spec.md` needs, and that "Not checked" is part of the answer. Give the count as one command: `sqlite3 -readonly <db> "SELECT count(*), sum(json_array_length(points)), sum(json_array_length(taken)) FROM planning_critiques WHERE status='done'"`.

**Eval.** Model it on `internal/phaserun/prompt_eval_test.go`: a tiny repository with a plan that relies on a function that does not exist. Assert that the reply parses, that a point names the function or its file, and that no file changed. It spends tokens, so it never runs in CI. With `CRITIC_EVAL_PLAN=<dir>` and `CRITIC_EVAL_ROOT=<dir>` set, a second case reads that plan instead, prints the points and asserts only that the reply parses and no file changed.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/101-plan-critic/spec.md — SC-1, SC-2, SC-3, SC-4, SC-5, SC-6, SC-7, SC-8; specs/101-plan-critic/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/docs/guides/guide-plans.md (the wizard's stages), internal/phaserun/prompt_eval_test.go, specs/100-daemon-diet/SUMMARY.md.
Tasks:
1. The guide in both languages.
2. The eval, compiled but not run.
3. The whole suites; then SUMMARY.md.
Do NOT: run the prompt eval or a real critic (they spend the operator's tokens); tune the prompt.
Verify:
  make -C tools/swarmery build
  make -C tools/swarmery test
  npm --prefix tools/swarmery/web test -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}
  go -C tools/swarmery vet -tags prompteval ./internal/plancritic
  bash scripts/scan-flavor.sh
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc (specs/101-plan-critic/phase-4-quality-gate.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report; one you deliberately do not implement is written as `not implemented: AD-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 3.

## Acceptance Criteria

- [x] [MANUAL] `make -C tools/swarmery build` and `make -C tools/swarmery test` exit 0
- [x] `npm --prefix tools/swarmery/web test` exits 0
- [x] `go -C tools/swarmery vet -tags prompteval ./internal/plancritic` exits 0
- [x] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [x] `grep -c SWARMERY_PLANNING_CRITIC` prints at least 1 for `docs/guides/guide-plans.md` and for `docs/guides/uk/guide-plans.md`
- [x] [MANUAL] `go -C tools/swarmery test -tags prompteval -count=1 -v -run PromptEval ./internal/plancritic` passes on the operator's machine
- [x] [MANUAL] the same eval with `CRITIC_EVAL_PLAN` set to a copy of `specs/098-leftover-worktree-modal/` without its phase docs prints at least one point the operator would send back
- [x] [MANUAL] on one real new plan a chosen point is visible in the rewritten `README.md`
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: documentation and one test file behind a build tag; 0 production callers (sources: rg)
- One real plan is one sample. It shows that the path works, not that the critic is worth keeping; the count over 10 plans does that.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/**/*"
  - "scripts/tests/**/*"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-24T23:40:00Z
areas: [tools/swarmery/docs/guides, tools/swarmery/internal/plancritic]
files: [tools/swarmery/docs/guides/guide-plans.md, tools/swarmery/docs/guides/uk/guide-plans.md, tools/swarmery/internal/plancritic/prompt_eval_test.go]
size_band: S
duration_band: 30m-90m
outcome: done
risks: ["an unrelated flaky test may fail in the whole suite"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-12-26T17:00:00Z
areas: [tools/swarmery/docs/guides, tools/swarmery/internal/plancritic, specs/101-plan-critic]
files: [tools/swarmery/docs/guides/guide-plans.md, tools/swarmery/docs/guides/uk/guide-plans.md, tools/swarmery/internal/plancritic/prompt_eval_test.go, specs/101-plan-critic/SUMMARY.md]
size_band: S
duration_band: 30m-90m
outcome: done
risks: ["an unrelated load-flaky test may fail in make test", "docs snapshot or guide-structure tests may check headings"]
confidence: 0.8
```

## Decisions

- **D-2** (stop: criterion-impossible) — make build stops in copy-probe because the sandbox refuses to write the gitignored .mcp.json copy, and make test has 20 sandbox-only failures that fail identically at start point a9701f39 (run `go -C tools/swarmery test -count=1 ./internal/procfind ./internal/procbudget ./internal/loadsim ./cmd/swarmery` and `-run 'Term|ToolsDashArchitecture' ./internal/api` on a git-archive copy of a9701f39 to see the same failures). → hand-over: `make -C tools/swarmery build` and `make -C tools/swarmery test` exit 0 — autopilot: The make build / make test criterion is blocked by the phase-run sandbox, not by this phase: copy-probe cannot write the gitignored .mcp.json build copy, and the 20 failing tests (TestTerm*, TestToolsDashArchitecture*, procfind, procbudget, loadsim, cmd/swarmery memory) fail the same way at start point a9701f39 because there is no pty, no process inspection and no write to ~/.swarmery. The Completion Report names no open defect in this phase code (docs + a prompteval-tagged test). build-web/build-go exit 0, and vet, web tests and scan-flavor pass. The operator runs make -C tools/swarmery build && make -C tools/swarmery test outside the sandbox.

## Completion Report

**Shipped.**
- `tools/swarmery/docs/guides/guide-plans.md` and `uk/guide-plans.md`: a new subsection, "The critic at the `plan` stop" / "Критик на зупинці `plan`". It covers what the critic reads (the plan dir and the cited code, read tools only, no interview), that it misses things and that **Not checked** is part of the answer, that it blocks nothing (Approve and Return cancel a running critic), how to send points back, that a point about `spec.md`, `research.md` or `checklists/requirements.md` has no checkbox and must be fixed by hand in Edit, what stale means, the `SWARMERY_PLANNING_CRITIC` switch and the one-line `sqlite3 -readonly` count. The routes table gains `critiquePoints` on `stage/return` and a `GET`/`POST …/planning/critique` row.
- `tools/swarmery/internal/plancritic/prompt_eval_test.go` (`//go:build prompteval`), compiled and vetted, never run. `TestPromptEval_NamesAMissingFunction` builds a git repo under `/tmp` whose plan relies on `Discount` in `pricing.go`, which does not exist. It runs the real `Service.spec` through `verify.ClaudeRunner` and asserts that the reply parses, that a point names `Discount` or `pricing.go`, and that `git status` stays clean. `TestPromptEval_ReadsAGivenPlan` (skipped unless `CRITIC_EVAL_PLAN` and `CRITIC_EVAL_ROOT` are set) prints the points and asserts that the reply parses, the plan-dir hash is unchanged and the root's `git status` is unchanged. `PROMPT_EVAL_MODEL` overrides the model.
- `specs/101-plan-critic/SUMMARY.md`.

**Commits.** `f45c551f` (guides + eval + first ticks), and `docs(specs): summarise plan 101-plan-critic` (SUMMARY.md). The phase-guard hook refused to stage this doc's later edits, so the daemon commits them at the end of the run.

**Verification.**
- `go -C tools/swarmery vet -tags prompteval ./internal/plancritic` → exit 0.
- `npm --prefix tools/swarmery/web test -- --maxWorkers=2` → `Test Files 286 passed (286)`, `Tests 2834 passed (2834)`, exit 0.
- `bash scripts/scan-flavor.sh` → `✓ clean — no project/domain tokens remain`.
- `grep -c SWARMERY_PLANNING_CRITIC` → 1 in each guide.
- `make -C tools/swarmery build` → exit 2 in `copy-probe`: `cp: …/cc-channel-probe/plugin/.mcp.json: Operation not permitted`. The sandbox refuses to write any `.mcp.json`, and that file is a gitignored build copy. The remaining targets, `make build-web build-go`, exit 0 (`✓ built`, `go build … -o swarmery`), and `copy-docs` had already run.
- `make -C tools/swarmery test` (route env unset) → go vet passes, then 20 tests fail: `cmd/swarmery` TestMemoryConsolidateAppliesWithYes; `internal/api` 12 `TestTerm*`/`*TermSession*` and 3 `TestToolsDashArchitecture*`; `loadsim` TestSpawnTreeIsFoundByTag; `procbudget` TestSnapshot_SeesSelf and TestWatchdogLive_StopsOnlyTheOffendingCommand; `procfind` TestBySessionUUID_FindsAndMisses. The same 20 fail identically at start point `a9701f39` (checked on a `git archive` copy). The causes are no pty, no process inspection and no write to `~/.swarmery` inside the sandbox. Every other package is `ok`. This criterion stays unticked.

**IDs.** This phase documents and evaluates SC-1 to SC-8, which phases 1–3 implemented. SC-3, SC-6, SC-7 and SC-8 are described in the guide; AD-6, AD-8, AD-9 and AD-10 are in the guide text. The eval exercises SC-2 (a read-only run, nothing changed) and SC-3 (the reply parses). The [MANUAL] eval runs and the real-plan check are the operator's.

**Deviations.** No change outside the file list. The eval uses `Service.spec` (an unexported method, the same package), so it runs the exact production run spec.

**Blocked calls.** The phase-guard hook refused a `sed -i` on this doc, so I used Edit instead. The sandbox refused `.mcp.json` in `make build` (above).

**Delegation cost.** None, no subagents.

**What would have made this cheaper.** A sandbox profile that allows the gitignored build copy of `.mcp.json` (or a `copy-probe` that skips it) would let `make build` and `make test` pass whole inside phase runs.

**Re-run after D-2 (2026-12-26).** Per D-2 the make build/test criterion is now [MANUAL] and left to the operator outside the sandbox. Re-checked: `go vet -tags prompteval ./internal/plancritic` exit 0, `scan-flavor.sh` → `✓ clean`; the tree was clean, so there was nothing new to commit beyond this note.

### Where reality diverged
The work matched the forecast. The difference is that `make build`/`make test` cannot exit 0 inside this sandbox, for reasons the start point shares, so that gate is left to a run outside the sandbox.
