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

- [ ] `make -C tools/swarmery build` and `make -C tools/swarmery test` exit 0
- [ ] `npm --prefix tools/swarmery/web test` exits 0
- [x] `go -C tools/swarmery vet -tags prompteval ./internal/plancritic` exits 0
- [ ] `bash scripts/scan-flavor.sh` prints `✓ clean`
- [x] `grep -c SWARMERY_PLANNING_CRITIC` prints at least 1 for `docs/guides/guide-plans.md` and for `docs/guides/uk/guide-plans.md`
- [ ] [MANUAL] `go -C tools/swarmery test -tags prompteval -count=1 -v -run PromptEval ./internal/plancritic` passes on the operator's machine
- [ ] [MANUAL] the same eval with `CRITIC_EVAL_PLAN` set to a copy of `specs/098-leftover-worktree-modal/` without its phase docs prints at least one point the operator would send back
- [ ] [MANUAL] on one real new plan a chosen point is visible in the rewritten `README.md`
- [ ] [LAND] phase PR merged into main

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

## Completion Report
