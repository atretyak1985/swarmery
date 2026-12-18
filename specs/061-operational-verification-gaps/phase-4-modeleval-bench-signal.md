# Phase 4 — modeleval consumes the bench
Status: Done
**Covers:** SC-6

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/frozen-bench` (continue in the phase-3 worktree) · **Depends on:** 3 · **Estimate:** 1–2 h

## Goal

Make the frozen bench the primary signal of the model/effort upgrade gate. `swarmery modeleval`
reads a candidate and a baseline bench result and decides pass/fail from identical work. The
live-trajectory comparison remains a regression backstop and stops being a blocker when it
is merely inconclusive.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/modeleval/bench.go` and `bench_test.go`.
- Modify `tools/swarmery/internal/modeleval/modeleval.go`: add a `Combine` step. Do not change `Evaluate`'s existing semantics.
- Modify `tools/swarmery/cmd/swarmery/main.go` `cmdModelEval` (line ~573): the new flags and the combined output.
- Create `tools/swarmery/internal/modeleval/testdata/bench-{cand-worse,cand-equal,cand-better,mismatch}.json`.
- Modify `evals/bench/README.md`: a "Feeding the upgrade gate" section.

## Implementation Details

1. **`bench.go`**:
   ```go
   type BenchTask struct { ID string `json:"id"`; Pass, TimedOut bool; Turns int; CostUSD float64 `json:"costUsd"`; DurationMs int64 `json:"durationMs"` }
   type BenchRun  struct { Model, Effort, StartedAt, ClaudeVersion string; Tasks []BenchTask }
   func LoadBench(path string) (BenchRun, error)
   type BenchVerdict struct { Verdict string; CandPass, BasePass, N int; CandCost, BaseCost float64; CandTurns, BaseTurns int; Detail string }
   func CompareBench(cand, base BenchRun) BenchVerdict
   ```
   The JSON field names must match exactly what `evals/bench/run.sh` (phase 3) writes. Read one of its testdata files and do not re-derive them.
   `CompareBench` rules:
   - Task-id sets differ, or either side is empty: `inconclusive` with `"not comparable: task sets differ"`.
   - `CandPass < BasePass`: `fail`.
   - Otherwise `pass`.
   - `Detail` always carries `"bench <cand>/<n> vs <base>/<n>, turns <ct> vs <bt>, cost $<cc> vs $<bc>"`.
   - Cost and turns are reported, never gated. That is deliberate: the operator judges spend.
2. **`Combine(traj Result, bench *BenchVerdict) Result`** in `modeleval.go`, with verdict constants reused from the file:
   - `bench == nil`: returns `traj` unchanged (back-compat).
   - `bench.Verdict == fail`, or `traj.Verdict == fail`: `fail`.
   - `bench.Verdict == pass` and traj is `pass` or `inconclusive`: `pass`.
   - `bench.Verdict == inconclusive`: `traj.Verdict`.
   - `Detail = traj.Detail + "; " + bench.Detail`.
   `Persist` is unchanged, since the combined verdict and detail flow through the existing columns. No migration.
3. **CLI**: `--bench-candidate <path>` and `--bench-baseline <path>`. Both or neither; exactly one is a usage error. Load both, `CompareBench`, `Combine`, `Persist`. JSON output adds a `"bench"` object; text output adds a `bench:` line. The exit-code contract is unchanged (non-zero only on `fail`).
4. **Tests** (`bench_test.go`): a table over the four testdata files for `CompareBench`, and a table for `Combine` covering all 3×3 traj/bench combinations plus the nil case. Add a CLI test only if `cmd/swarmery` already has a modeleval CLI test pattern (grep `cmdModelEval` in `*_test.go`); otherwise the unit tables suffice.

## Copy-paste Agent Prompt

```
Repo: continue in the phase-3 worktree /Volumes/Work/swarmery-frozen-bench on branch feat/frozen-bench
(phase 3 must be committed there first; verify with: git -C /Volumes/Work/swarmery-frozen-bench log --oneline -1).

Read first for conventions:
  tools/swarmery/internal/modeleval/modeleval.go (whole file: verdict constants, Result, Evaluate, Persist)
  tools/swarmery/internal/modeleval/modeleval_test.go
  tools/swarmery/cmd/swarmery/main.go — cmdModelEval (~line 573)
  evals/bench/run.sh and evals/bench/testdata/*.json (the result JSON shape you must parse)

Tasks (exact shapes in the phase doc Implementation Details):
 1. Create internal/modeleval/bench.go: BenchRun/BenchTask/LoadBench/CompareBench (§1).
 2. Add Combine to modeleval.go (§2); Evaluate/Persist semantics unchanged.
 3. Add --bench-candidate/--bench-baseline to cmdModelEval (§3).
 4. Tests + testdata (§4).
 5. Document "Feeding the upgrade gate" in evals/bench/README.md.

Verify (all must pass):
  go -C /Volumes/Work/swarmery-frozen-bench/tools/swarmery vet ./...
  go -C /Volumes/Work/swarmery-frozen-bench/tools/swarmery test ./internal/modeleval/ ./cmd/swarmery/ -count=1
  go -C /Volumes/Work/swarmery-frozen-bench/tools/swarmery build ./...

Commit on feat/frozen-bench: feat(swarmery): modeleval takes the frozen bench as its primary signal.
Stage explicit paths. Do NOT push, do NOT open a PR.

TICK CONTRACT: at phase start set this doc's `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc (the path the execution contract gave you) and flip
each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]` — one edit per task,
immediately. When the last box is ticked, fill `## Completion Report` (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper; ≤50 lines).

Report back: commit sha, the Combine truth table as implemented, test output tail.
```

## Dependencies

Phase 3: the bench result JSON shape and `evals/bench/testdata/`.

## Acceptance Criteria

- [x] `go -C …/tools/swarmery test ./internal/modeleval/ -run Bench -count=1` passes over all four testdata cases (worse→fail, equal→pass, better→pass, mismatch→inconclusive).
- [x] `go -C …/tools/swarmery test ./internal/modeleval/ -run Combine -count=1` passes all 10 cases (3×3 plus nil).
- [x] `swarmery modeleval --model X --bench-candidate a.json` (baseline missing) exits with a usage error, as a test or a manual run shows.
- [x] The existing modeleval tests pass unchanged, and `go vet ./...` is clean.
- [x] The README section exists, and one commit on `feat/frozen-bench` is not pushed.

## Notes

The trajectory judge stays `claude-sonnet-5` (`internal/trajjudge/trajjudge.go:227`), a model different from the default fleet model, so the backstop still does not grade its own family's work.

## Forecast

```yaml
kind: prior
written_at: 2026-09-29T07:00:00Z
areas: [tools/swarmery/internal/modeleval, tools/swarmery/cmd/swarmery, evals/bench]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["verdict constants named differently than assumed", "JSON field casing drift from run.sh"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-09-29T09:00:00Z
areas: [tools/swarmery/internal/modeleval, tools/swarmery/cmd/swarmery, evals/bench]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["modeleval.go has no verdict constants (string literals)", "turns/costUsd/durationMs/exitCode are nullable — pointer fields", "no cmdModelEval test pattern — AC3 by manual binary run", "git blocked by isolation guard"]
confidence: 0.85
```

## Completion Report

**Shipped.** `swarmery modeleval --bench-candidate <f> --bench-baseline <f>` (both or neither) makes the frozen bench the primary gate signal.

`internal/modeleval/bench.go` adds:
- `LoadBench`, which parses the exact `run.sh` result shape;
- `CompareBench`, which mirrors `compare.py`. Error tasks, duplicate ids, differing id sets or an empty side give inconclusive. A candidate passing fewer tasks gives fail; otherwise pass. Error tasks never count as passes.
- `ValidateBenchPair`. The candidate file's model must equal `--model` after `modelid.Base` normalisation, and a pair with the same model and the same effort is refused.

`Combine` decides the final verdict:
- bench fail, or trajectory fail → fail;
- bench pass with trajectory pass or inconclusive → pass;
- bench inconclusive → the trajectory verdict;
- no bench → the trajectory result, unchanged.

`FailReason` names the signal that regressed. `Persist` is unchanged and there is no migration.

**Commit.** `b4e52379` on `feat/frozen-bench`, on top of phase 3's `2433be72`. Not pushed. 11 files, +1030/−8.

**Verification** (re-run by the controller):
- `go test ./internal/modeleval/ ./cmd/swarmery/` → ok/ok. The package has 20 tests: 8 new and 12 existing, unchanged.
- `TestCompareBench` passes 5/5: worse → fail, equal → pass, better → pass, mismatch → inconclusive, error → inconclusive.
- `TestCombine` passes 10/10, `TestValidateBenchPair` 8/8, and `TestFailReason` passes.
- `go vet ./...` produced no output.
- AC3, run by hand: `modeleval --model X --bench-candidate cand.json` → `Error: --bench-candidate and --bench-baseline go together; usage: …`, exit 1, and no DB file was created.

**Review.** SPEC PASS, QUALITY PASS, with no findings. It ran after one pre-review fix round, triggered by the executor's own Found list:
- the bench model must match `--model`;
- the fail message names the failing signal;
- no ".;" in the joined detail.

**Deviations.**
- There are 5 bench testdata cases, not the 4 the doc asked for: an error case was added.
- The verdict constants were added in `bench.go`, because `Evaluate` uses string literals with the same values.
- Nullable numbers are pointer fields.
- `ValidateBenchPair` and `FailReason` go beyond the doc.

**Deferred / found.**
- A bench pass with 0 judged trajectories stores the score as 0.00. The gate reads only the verdict, and `trajectories: 0` is shown next to the score, so the reviewer judged it not worth fixing now.
- A usage error exits 1, the same as a fail, because of the existing `log.Fatalf` path.
- `plugins/core/hooks/pre-model-switch.sh:150` builds its own "failed the golden set" text from the DB. It is unaffected.

**Where reality diverged.** As forecast (S, 30-90m). The executor's posterior `written_at` (09:00Z) predates its dispatch time, so treat that forecast as post hoc.

**Blocked calls.**
- The executor's `git -C <wt> status` was refused by the isolation guard.
- A python3 heredoc was refused as too complex, so the fixtures were written with Write.

**Delegation cost.**
- `@core:implementation-agent`: 318 s + 446 s (pre-review fix round), 123k + 138k tokens.
- `@core:code-reviewer`: 60 s, 60k tokens.

**What would have made this cheaper.** Had the phase doc said that the bench file's model must match `--model`, the extra fix round would not have been needed.
