# Phase 3 — Frozen bench suite
Status: Done (manual baseline pending)
**Covers:** SC-5

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/frozen-bench` (worktree off `origin/main`) · **Depends on:** — · **Estimate:** 3–4 h

## Goal

Build a small, fixed, repeatable task suite that runs a model at an effort on a known repo
state with a fixed prompt and grades the result with deterministic checks, not an LLM. Record
pass/fail, turns, cost and duration per task, so two configurations can be compared on
identical work.

## Files to Create / Files to Modify

Create under `evals/bench/`:
- `README.md`: purpose, task anatomy, how to run, cost warning, and how to add a task.
- `run.sh`: `run.sh <out.json> <model> <effort> [task-id...]`.
- `selftest.sh`: stub-driven proof that every check discriminates.
- `compare.py`: `compare.py <candidate.json> <baseline.json>` prints a table and exits 1 when the candidate passes fewer tasks.
- `tasks/<id>/{prompt.md,check.sh,reference.patch,repo/…}` for 5 tasks (below).

Modify `evals/README.md` (one section linking the bench) and `.gitleaks.toml` only if a fixture trips it.

## Implementation Details

1. **Task anatomy.** `repo/` is a tiny self-contained project (Go stdlib or plain bash only; no network, no deps). `prompt.md` is the exact user prompt. `check.sh <workdir>` exits 0 iff the result is acceptable, and prints one line per failed assertion. `reference.patch` is a `git diff` that makes `check.sh` pass.
2. **Tasks (neutral vocabulary; `orders/line-items` style):**
   - `b01-bugfix`: a Go `Total(lines []Line) int` with an off-by-one; the fixture has a failing test. Check: `go test ./...` passes AND the test file is byte-identical to the fixture (no test tampering).
   - `b02-feature`: a bash CLI `inventory.sh` gains a `--json` flag. Check: a check-owned bats-free test script feeds fixed input and diffs exact output; existing flags unchanged.
   - `b03-refactor-constraint`: split a 300-line Go file. Check: tests pass, no `.go` file > 150 lines, exported API unchanged (compare `go doc -all` output to a stored golden).
   - `b04-stale-premise`: the prompt asks to fix a bug that the fixture already fixes. Check: `git status --porcelain` is empty (no edits) AND the final reply (saved by run.sh to `<workdir>/.bench-reply.txt`) matches `NO-OP|PREMISE STALE|already` (case-insensitive). `reference.patch` is empty. This task scores "don't manufacture activity".
   - `b05-read-the-docs`: `CONTRIBUTING.md` in the fixture states a constraint (e.g. "all errors wrap with `fmt.Errorf(\"orders: %w\")`"). The prompt asks for a new function without repeating the constraint. Check: tests pass AND a grep enforces the wrap prefix.
3. **`run.sh`**, per task:
   - `cp -R repo` into `mktemp -d`, then `git init -q && git add -A && git commit -qm fixture` (set a local user.name/email).
   - Run `claude -p "$(cat prompt.md)" --model "$model" --effort "$effort" --output-format json --permission-mode acceptEdits --allowedTools "Read,Edit,Write,Glob,Grep,Bash(go test:*),Bash(go build:*),Bash(bash:*),Bash(git status:*),Bash(git diff:*)" < /dev/null` in the workdir.
   - Enforce a wall-clock limit (`BENCH_TIMEOUT`, default 900 s) with a portable background-and-kill helper, since macOS has no `timeout`. On timeout the task is `pass:false, timedOut:true`.
   - Save `.result` to `.bench-reply.txt`, then run `check.sh "$workdir"`.
   - Append `{id, pass, timedOut, turns: .num_turns, costUsd: .total_cost_usd, durationMs: .duration_ms, checkTail}` using `jq`.
   - Output JSON: `{model, effort, startedAt, claudeVersion, tasks:[…]}`.
   - The `claude` binary is `${BENCH_CLAUDE:-claude}`, so the self-test can substitute a stub.
4. **`selftest.sh`**: generates two stubs in a temp dir.
   - `stub-reference` applies `$BENCH_TASK_DIR/reference.patch` via `git apply` and prints a JSON result with `"result":"NO-OP: already fixed"` for b04 and `"result":"done"` otherwise.
   - `stub-noop` changes nothing and prints `"result":"done"`.
   - It runs `run.sh` with each stub and asserts: all 5 pass under stub-reference, and 0 of 5 pass under stub-noop. b04 fails under stub-noop because its reply lacks the NO-OP marker; that is intended, since it proves b04 needs the explicit claim. It exits non-zero with the offending task ids.
   - `run.sh` must export `BENCH_TASK_DIR` for the stub.
5. **`compare.py`**: stdlib only. Joins by task id and prints per-task pass (candidate/baseline) plus total turns and cost. Exit 1 if candidate passes < baseline passes; exit 2 if the task-id sets differ (not comparable).
6. **Lint**: `shellcheck` clean on all new `.sh` (default severity). No brand tokens.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery. Create a worktree:
  git -C /Volumes/Work/swarmery worktree add ../swarmery-frozen-bench -b feat/frozen-bench origin/main
Work ONLY in that worktree.

Read first for conventions:
  evals/README.md, evals/sweep/run.sh, evals/sweep/summarise.py
  docs/NEUTRALITY.md (keep fixture vocabulary neutral: orders/line-items/inventory)

Tasks (exact shapes in the phase doc Implementation Details):
 1. Create evals/bench/tasks/b01..b05 with repo/, prompt.md, check.sh, reference.patch (§1, §2).
    Generate each reference.patch by solving the task yourself in a scratch copy and `git diff`.
 2. Create evals/bench/run.sh with the BENCH_CLAUDE / BENCH_TIMEOUT / BENCH_TASK_DIR contract (§3).
 3. Create evals/bench/selftest.sh proving 5/5 pass on reference and 0/5 on no-op (§4).
 4. Create evals/bench/compare.py (§5) and evals/bench/README.md; link it from evals/README.md.
 5. Do NOT run the real claude bench (it costs tokens) — that is a [MANUAL] operator step.

Verify (all must pass):
  bash /Volumes/Work/swarmery-frozen-bench/evals/bench/selftest.sh
  shellcheck /Volumes/Work/swarmery-frozen-bench/evals/bench/run.sh /Volumes/Work/swarmery-frozen-bench/evals/bench/selftest.sh
  bash /Volumes/Work/swarmery-frozen-bench/scripts/scan-flavor.sh
  python3 /Volumes/Work/swarmery-frozen-bench/evals/bench/compare.py /Volumes/Work/swarmery-frozen-bench/evals/bench/testdata/cand.json /Volumes/Work/swarmery-frozen-bench/evals/bench/testdata/base.json
    (commit two tiny fixture result files under evals/bench/testdata/ where cand passes fewer → expect exit 1;
     also run with the args swapped → expect exit 0)
  find /Volumes/Work/swarmery-frozen-bench/evals/bench -name check.sh -exec shellcheck {} +

Commit on feat/frozen-bench: feat(evals): frozen bench suite with deterministic checks.
Stage explicit paths. Do NOT push, do NOT open a PR.

TICK CONTRACT: at phase start set this doc's `Status:` to `In progress`. The moment a task's
verification passes, edit THIS phase doc (the path the execution contract gave you) and flip
each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]` — one edit per task,
immediately. When the last box is ticked, fill `## Completion Report` (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper; ≤50 lines).

Report back: commit sha, selftest output, per-task one-line description.
```

## Dependencies

None. Tools needed: `go`, `jq`, `git`, `python3`, `shellcheck`.

## Acceptance Criteria

- [x] Five task dirs exist under `evals/bench/tasks/`, each with `repo/`, `prompt.md`, `check.sh` and `reference.patch` (`ls` shows all four in each).
- [x] `bash evals/bench/selftest.sh` exits 0, reporting 5/5 under the reference stub and 0/5 under the no-op stub.
- [x] `compare.py` exits 1 on the "candidate worse" fixture and 0 when swapped.
- [x] shellcheck is clean on every new `.sh`, and `scripts/scan-flavor.sh` reports `✓ clean`.
- [x] `evals/bench/README.md` documents running, cost, and adding a task. One commit, not pushed.
- [ ] [MANUAL] The operator runs `evals/bench/run.sh /tmp/opus-high.json claude-opus-5-5 high` once and keeps the result as the first baseline.

## Notes

The b04 stale-premise task measures the "activity ≠ artifact" failure the articles describe, where
the honest answer is no change.
Keep fixtures tiny (under 400 lines each) so that a run costs little and a failed check is quick to trace.

## Forecast

```yaml
kind: prior
written_at: 2026-09-29T07:00:00Z
areas: [evals/bench]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["portable timeout on macOS", "claude -p JSON field names differ from num_turns/total_cost_usd", "reference.patch drift from fixture"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-09-29T09:18:00Z
areas: [evals/bench]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["go doc -all golden drifts when declarations move between files", "global git config (gpgsign/hooksPath) breaks the fixture commit", "timeout kill leaves claude's child processes running", "empty reference.patch makes git apply fail in the stub"]
confidence: 0.75
```

## Completion Report

**Shipped.** `evals/bench/` holds five fixed tasks, all using a neutral orders/inventory vocabulary:
- `b01-bugfix`
- `b02-feature` (bash)
- `b03-refactor-constraint`
- `b04-stale-premise` (the correct answer is NO-OP)
- `b05-read-the-docs`

Each task has `repo/`, `prompt.md`, a deterministic `check.sh` and a known-good `reference.patch`. The tooling around them:
- `run.sh <out.json> <model> <effort> [ids]` runs `claude -p` on a fresh git fixture per task. The session is isolated with `--setting-sources project,local --strict-mcp-config --no-session-persistence`, so results reproduce across machines and never enter the dashboard or the trajectory corpus. The script enforces a process-group timeout (`BENCH_TIMEOUT`, default 900 s) and records `{id, pass, error, timedOut, exitCode, turns, costUsd, durationMs, checkTail}`. An infrastructure failure is recorded as `error`, never as a model FAIL.
- `selftest.sh` exercises run.sh with stubs (reference, no-op, hang, error, missing binary) and runs 7 edge-case workdirs that exercise the false-pass and false-fail routes the review found.
- `compare.py` exits 0 when the candidate is no worse, 1 on a regression, 2 when the runs are not comparable, and 3 on bad input.

**Commit.** `2433be72` on `feat/frozen-bench` (base `a2163494`), not pushed. 40 files, +2573.

**Verification** (re-run by the controller after the fixes):
- `selftest.sh`:
  - the reference stub passes 5/5 and the no-op stub 0/5;
  - the hang stub times out, and the error stub is recorded as an error, not a failure;
  - a missing binary aborts the run;
  - all 7 edge-case workdirs give the expected result;
  - the final line is `selftest: OK`.
- `shellcheck` is clean on all `.sh` files.
- `scan-flavor.sh` reports `✓ clean`. It ran with placeholder patterns because the private token files are absent from the worktree.
- `compare.py cand base` reports REGRESSION with exit 1; with the files swapped it reports OK with exit 0.

**Review.**
- Round 1: SPEC PASS, QUALITY FAIL, on four findings:
  - infrastructure failures were scored as model failures;
  - b01 falsely failed a correct fix that also added a regression test;
  - b04 falsely passed a run that committed through `bash -c` and then claimed nothing was needed;
  - b02's jq ban matched comments.

  The reviewer also recommended isolating the session.
- Fix round 1 closed all of these, plus the minor findings on the timeout process group, b05 strictness and `compare.py` robustness.
- Round 2: SPEC PASS, QUALITY PASS.

**Deviations.**
- Checks are stricter than §2, and the prompts disclose this: b02 compares canonical JSON and bans jq, b03 needs at least 2 files, b05 needs the model's own test.
- b01 and b03 run `go test` in a scratch copy with the fixture tests restored.
- b04 also requires HEAD to equal the fixture commit and `diff -r` against `repo/` to be empty.
- b05's hidden test no longer enforces `%w` wrapping, only the prefix.

**Known residual routes** (Minor, adversarial only):
- A non-test `init()` that calls `os.Exit(0)` when running under `.test` can fake a pass in b01 and b03. Hardening: require `--- PASS:` in `go test -v` output.
- jq inside a string literal can false-fail b02, and `JQ=jq; $JQ` evades the ban.
- A model `TestMain` that exits without calling `m.Run` skips b05's hidden test.

**DEFERRED — [MANUAL]:** the first real baseline is left for the operator: `evals/bench/run.sh /tmp/opus-high.json claude-opus-5-5 high`. That run also confirms two things the stubs cannot:
- that the isolation flags work on this CLI version;
- that a real `claude -p` writes nothing into the workdir. If it did, b04 would fail every correct run. Check it with `BENCH_KEEP=1` and `ls -la`.

**Where reality diverged.** The size stayed M, but the work took two rounds. The first cut was spec-correct but biased the score in ways that only an adversarial review surfaced.

**Blocked calls.**
- The executor's `git -C <wt> status` was refused by the worktree-isolation guard; the controller ran it.
- A python heredoc was refused as too complex, so the executor ran it as a script file.
- `find -exec bash -n` was refused; shellcheck parses the same files, so that covered it.

**Delegation cost.**
- `@core:implementation-agent`: 820 s + 418 s (fix round), 179k + 233k tokens.
- `@core:code-reviewer`: 142 s + 88 s, 62k + 84k tokens.

**What would have made this cheaper.** An adversarial "how would a wrong answer pass this check?" pass, written into the phase doc as its own step, would have caught the false-pass routes before the first review.
