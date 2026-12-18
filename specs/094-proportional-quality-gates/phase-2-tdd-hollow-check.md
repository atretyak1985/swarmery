# Phase 2 — Anti-gaming `hollow` check + remedy text
Status: Done
**Covers:** SC-2, SC-3
**Repo:** `swarmery` · **Branch:** `feat/tdd-hollow` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** high

## In plain words

Перевірка «спершу тести» зараз доводить лише порядок. Агент може написати тест без жодної перевірки або тихо вимкнути тест, і вердикт усе одно буде «пройдено». Ця фаза додає дешеву перевірку історії git, яка ловить такі порожні тести, і читає лише git, нічого не запускаючи. Також кожна відмова тепер пояснює агентові, що саме виправити. Це працює лише там, де рівень якості не «вимкнено».

## Goal

Add check `hollow` to `tddcheck.Runner.Check`, running after `frozen` and before `green`. Add a `Fix` remedy string to every failing or erroring `Verdict`.

Three sub-rules, each naming file, line and pattern:
1. **no-assert** (class `history`): a test file in the red commit has added lines but none matching the suite's assert patterns.
2. **skip** (class `history` if the marker is in the red commit, `fixable` if it was added later): an added line matches a skip or focus pattern.
3. **runner-config** (class `fixable`): a file matching the suite's `configGlobs` changed after the red commit and is not in `**TDD allow:**`.

4. **count** (class `fixable`): at the head, the suites ran fewer test cases than the red commit added, or a later commit added a filter that narrows what runs (Go `-run`/`-skip` in a suite command or a `//go:build` tag on a red test file; TS `--testNamePattern`/`-t`; py `-k`/`--deselect`). The count is taken from the suite's own output when the runner prints one (`go test -v` `--- PASS`, vitest/jest summary, pytest summary); when it does not, the rule is skipped and the verdict says so. Source: Perrone's verify.sh (passed count = written count).

The check runs only when `Request.Quality` is ≥ standard. At `off` the verdict is byte-identical to today's.

Also in this phase, independent of the level: an `error` verdict reaches the operator. Today `tddFollowUp` (`phaserun/tdd_rounds.go`) returns without a decision on `error`, so the gate holds the phase with nothing in Needs you (open item from the #877 review). An `error` now opens the same TDD decision with its `Fix` text and the options `rerun-check` (re-run the check only, no new executor session) and `accept`.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/tddcheck/tddcheck.go`:
  - `CheckHollow = "hollow"`;
  - `Verdict.Fix string`, `Verdict.Line int`, `Verdict.Pattern string`;
  - `Suite.Hollow *HollowRules` (JSON `hollow`, with `assert []string`, `skip []string`, `configGlobs []string`, all regex/glob);
  - `DefaultHollow(suite Suite) HollowRules`, keyed by the extension of the suite's globs:
    - `_test.go`: assert `\bt\.(Error|Errorf|Fatal|Fatalf|Fail|FailNow)\b|\b(assert|require)\.`, skip `\bt\.Skip(f|Now)?\(`, config `go.mod`;
    - `.test.ts(x)` / `.spec.ts(x)`: assert `\bexpect\(|\bassert\b`, skip `\b(it|test|describe)\.(skip|only|todo)\b|\bx(it|describe)\(`, config `vitest.config.*`, `jest.config.*`, `package.json`;
    - `test_*.py` / `*_test.py`: assert `\bassert\b|self\.assert`, skip `@pytest\.mark\.(skip|xfail)|pytest\.skip\(|unittest\.skip`, config `pytest.ini`, `pyproject.toml`, `conftest.py`, `setup.cfg`.
- Modify `tools/swarmery/internal/tddcheck/run.go`:
  - `Request.Quality string`;
  - `hollow` step: read added lines with `git diff -U0 <red>^..<red> -- <files>` (red commit) and `git diff -U0 <red>..<head>` (later commits); a pure git read, no suite run;
  - fill `Fix` for every `Fail`/`Errored`. Example for red: "the new tests already pass at the first commit — make them assert the behaviour the phase adds, so they fail before the code exists".
- Modify `tools/swarmery/internal/phaserun/tdd.go` and `tdd_rounds.go`: pass the phase's `quality_level` into `Request.Quality`; put `Fix` into the fix-round note (`testFirstNote` / round prompt) and into the stamped detail the API returns (`tdd_detail` or equivalent JSON).
- Modify `overlays/_schema/project.schema.json` and `plugins/core/requirements.json`: add the `hollow` sub-object to the suite item.
- Modify `tools/swarmery/internal/phaserun/tdd_rounds.go` `tddFollowUp`: `VerdictError` ⇒ `handOverTDD` with the `rerun-check` option; wire `rerun-check` in the decision answer path (find it with `grep -rn TDDAnswerAccept internal/`).
- Create `tools/swarmery/internal/tddcheck/hollow_test.go`.

## Implementation Details

- A file whose added lines contain no test function at all (Go: `func Test`; TS: `it(`/`test(`; py: `def test_`) is skipped by no-assert. It is a helper file.
- Patterns are compiled once per suite. An invalid user regex → `Errored` with a Fix that names the bad pattern.
- **Extends:** none.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery). Isolated worktree, run branch.
Read first: tools/swarmery/internal/tddcheck/{tddcheck.go,run.go,harden_test.go,run_test.go};
tools/swarmery/internal/phaserun/{tdd.go,tdd_rounds.go,prompt.go}; internal/quality/level.go (phase 1).
Tasks:
1. TDD: first commit ONLY internal/tddcheck/hollow_test.go — fixture repos (follow run_test.go's temp-repo helpers) for:
   red commit with a Go test that has no assertion ⇒ fail hollow/history; t.Skip added in red ⇒ fail hollow/history;
   it.skip added after red ⇒ fail hollow/fixable; go.mod changed after red ⇒ fail hollow/fixable; same with go.mod in
   TDD allow ⇒ pass; red adds 3 Go tests and head runs 2 ⇒ fail hollow/fixable (count); `-run` added to a suite command
   after red ⇒ fail hollow/fixable; Quality "off" ⇒ verdict identical to today's (no hollow); every Fail/Errored has
   non-empty Fix. Plus a phaserun test: an `error` verdict opens a TDD decision carrying the Fix and `rerun-check`. Commit.
2. Implement per Goal/Files; then thread Quality + Fix through phaserun (tdd.go, tdd_rounds.go) and the API detail.
3. Schema + requirements.json `hollow` sub-object (keep in sync).
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/tddcheck/... -count=1
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... -count=1 -timeout 30m
  bash /Volumes/Work/swarmery/scripts/check-plugin-requirements.sh
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes;
[LAND] is not yours; fill ## Completion Report incl. Blocked calls, Delegation cost, What would have made this cheaper.
Report back: commits, test tails, deviations.
```

## Dependencies

Phase 1 (`quality_level` stamp, `internal/quality`).

## Acceptance Criteria

- [x] `go test ./internal/tddcheck/... -count=1` passes with the eight hollow cases from the prompt (incl. the two `count` cases)
- [x] a phaserun test shows an `error` TDD verdict opens a decision with the verdict's `Fix` and a `rerun-check` option, and `rerun-check` re-runs only the check
- [x] `go test ./internal/quality/ -run TestNoChange -count=1` passes with phase 1's goldens untouched
- [x] at Quality `off` the existing tddcheck tests pass unchanged (no test file outside `hollow_test.go` edited to accommodate the change)
- [x] every `Fail(...)`/`Errored(...)` site in `run.go` sets a non-empty `Fix`, proven by a test that walks the failure fixtures and asserts `v.Fix != ""`
- [x] the fix-round prompt for a `fixable` TDD failure contains the verdict's `Fix` text (test in `internal/phaserun`)
- [x] `bash scripts/check-plugin-requirements.sh` exits 0
- [x] [LAND] phase PR merged into main

## Out of scope

- No change to the four existing checks' logic (`tests-only`, `red`, `frozen`, `green`), only their `Fix` text.
- No mutation testing and no duplicate-test detection (later wave).
- No new suite runs: `hollow` is a git read plus the output of runs `red`/`green` already make.

## Risks

- Blast radius: `tddcheck.Check` callers: `phaserun/tdd.go`, `phaserun/tdd_rounds.go`; the `Verdict` struct is read in `internal/api` (sources: rg)
- A regex false positive blocks a phase. Mitigation: per-suite override plus `**TDD allow:**`, and the message names pattern and line.

## Notes

The runner-config rule judges commits after the red commit only. Config changed inside the red commit counts as part of writing the tests.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Review

```yaml
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: tools/swarmery/internal/tddcheck/hollow.go
    line: 72
    criterion: go test ./internal/tddcheck/... -count=1 passes with the eight hollow cases from the prompt (incl. the two count cases)
    test_caught: false
    evidence: testFunc `^func Test\w*\(` matches `func TestMain(m *testing.M)`; hollowHistory then fails no-assert (class history) on a main_test.go with no assertion, and writtenTests counts TestMain as a written test, which -v never reports as PASS
    note: first commit adds main_test.go with TestMain plus app_test.go with an assertion; hollowCheck at standard returns fail hollow/history and should pass. testFunc cannot be overridden and TDD allow does not help
resolves: []
ids:
  - id: tddcheck.CheckHollow
    evidence: tools/swarmery/internal/tddcheck/tddcheck.go:109
  - id: phaserun.TDDOptionRerun
    evidence: tools/swarmery/internal/phaserun/tdd_rounds.go:57
  - id: Runner.Runs fresh per check
    evidence: tools/swarmery/internal/phaserun/tdd.go:108 NewTDDRunner
drift: []
checked_callers:
  - tools/swarmery/internal/phaserun/tdd.go:132
  - tools/swarmery/internal/phaserun/tdd.go:142
  - tools/swarmery/internal/phaserun/tdd_rounds.go:198
  - tools/swarmery/internal/phaserun/tdd_rounds.go:274
  - tools/swarmery/internal/api/phase_decision_answer.go:221
  - tools/swarmery/internal/api/phase_reverify.go:136
source: daemon
written_at: "2026-12-09T19:44:09Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-09T14:00:00Z
areas: [internal/tddcheck, internal/phaserun]
files: [tools/swarmery/internal/tddcheck/run.go, tools/swarmery/internal/tddcheck/tddcheck.go, tools/swarmery/internal/phaserun/tdd_rounds.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["regex false positives", "Verdict struct consumers"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-12-09T19:20:00Z
areas: [internal/tddcheck, internal/phaserun, internal/api, overlays/_schema, plugins/core]
files: [tools/swarmery/internal/tddcheck/hollow.go, tools/swarmery/internal/tddcheck/run.go, tools/swarmery/internal/tddcheck/tddcheck.go, tools/swarmery/internal/tddcheck/hollow_test.go, tools/swarmery/internal/phaserun/tdd.go, tools/swarmery/internal/phaserun/tdd_rounds.go, tools/swarmery/internal/phaserun/tdd_hollow_test.go, tools/swarmery/internal/api/phase_decision_answer.go, tools/swarmery/internal/api/needs_you_decisions.go, overlays/_schema/project.schema.json, plugins/core/requirements.json]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["count rule needs green output, so it runs after green rather than before it", "rerun-check needs a slot-holding admission path like repeat-review", "the worktree was based before phase 1 merged — fast-forwarded to origin/main 7dbaffdd first (L-93)"]
confidence: 0.6
```

## Operator feedback (2026-12-09 22:12)

> Integration only — no new feature work. Your local branch swarm/phase-92787 holds the round-1 fix (519218a0 tests, 60534a26 fix for R1-1: TestMain matched by testFunc in tools/swarmery/internal/tddcheck/hollow.go:72). The remote origin/swarm/phase-92787 (PR #887) gained two commits made outside this run: 0f30edee27 `chore(site): regenerate published counts (133 Go packages)` and d9a5be176f `Merge remote-tracking branch 'origin/main' into HEAD`. The daemon's push was rejected non-fast-forward. Task: `git fetch origin swarm/phase-92787` and MERGE it into your branch (no rebase, no force), keeping both sides; resolve any conflict in favour of keeping your R1-1 fix and the remote's regenerated counts. Then run `cd tools/swarmery && go test ./internal/tddcheck/... -count=1` and `gofmt -l ./internal/tddcheck` (must print nothing) and commit the merge. Known, NOT yours to fix: on current main, `internal/phaserun` TestCopyBackAtStandardRestoresARewordedCriterion and TestCopyBackAtOffReturnsTheLentCopyUntouched fail (phase 3's red tests, owned by phase 11) — do not touch them. Leave the [LAND] criterion unticked.

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Decisions

- **D-10** (stop: out-of-scope) — green fails at ca2165c2 only on TestCopyBackAtStandardRestoresARewordedCriterion and TestCopyBackAtOffReturnsTheLentCopyUntouched (criteria_freeze_test.go:78/87), which fail identically on untouched origin/main 31a4d0d3 (go test ./internal/phaserun/ -run TestCopyBack -count=1); making them pass means implementing phase 11's copy-back criteria freeze here, which the operator forbade. → wait-for-phase-11

## Completion Report

**Outcome:** done — every non-[LAND] criterion ticked. Covers SC-2 (the hollow check) and SC-3 (a Fix on every failure, and an `error` verdict reaching the operator).

### What shipped

- **`hollow` check** (`tools/swarmery/internal/tddcheck/hollow.go`, new; wired in `run.go`). It runs only when `Request.Quality` is standard or strict (`QualityRunsHollow`, via `internal/quality`). It runs in two parts:
  - **git half**, between `frozen` and `green`: `git show -U0 <red>` and `git diff -U0 <red> <head>`. Pure git reads, parsed by a count-driven `-U0` parser.
    - no-assert (history): the file adds a test function but no assert-pattern line. Helper files with no test function are skipped.
    - skip in red (history) / skip later (fixable).
    - runner-config (fixable): a file matching `configGlobs` changed after red and is not released by `**TDD allow:**`.
    - filter (fixable): a `-run`/`-skip`, `-t`/`--testNamePattern` or `-k`/`--deselect` added to a `"command"`/`"setup"` line of a `project.json`, or a `//go:build` line added to a red test file.
  - **count half**, after `green`: the number of test functions the red commit wrote is compared with `PassedCount` of the tip run's **full** output. That count is read before the 4 KB tail cap and stored on `SuiteRun.Passed/Counted`. It understands Go `-v` top-level `--- PASS:` lines, the vitest/jest `Tests … N passed` summary and the pytest `N passed` line. When a runner prints no count, the rule is skipped and the passing verdict's `Reason` says so.
  - Every finding names `Files[0]`, `Line` and `Pattern`. `Reason` is prefixed `hollow/<rule>:`.
- **Types** (`tddcheck.go`): `CheckHollow`, `Verdict.Fix/Line/Pattern`, `Verdict.WithFix`, `Suite.Hollow *HollowRules` (JSON `hollow`: `assert`, `skip`, `configGlobs`), and `DefaultHollow(suite)` keyed by glob extension (Go / TS(+JS) / Python, union for mixed suites). An override replaces defaults field by field. An invalid regex gives `Errored` with a Fix that names the pattern.
- **Fix on every Fail/Errored site** in `run.go`, plus the phaserun "no git boundary" error in `tdd.go`. The red Fix uses the doc's example wording.
- **phaserun:**
  - `tddStage` → `tddCheck` (factored out) passes the stamped `epic_phases.quality_level` as `Request.Quality` (`qualityLevelOf`).
  - `tddDetailDTO` gains `fix`/`line`/`pattern` (omitempty, so a pass's detail is byte-identical). `stampedTDD` reads them back.
  - `TDDFixNote` adds `Where:` and `What to do: <Fix>`. `tddQuestion` carries the Fix.
  - `tddFollowUp` now hands an `error` to `handOverTDD`, which never starts a fix round. That opens a decision with `TDDErrorOptions = [rerun-check, accept]`. `tddGuard` records `verdict` and `fix`.
  - `AnswerTDDDecision` accepts only options the decision itself offers (rerun-check → `re-run the test-first check`).
  - New `AdmitTDDRecheck` (slot + branch claim via `admitOnRunBranchAbortable`) re-runs only the check and its follow-up. No executor session.
- **API:**
  - `answerTDDDecision` admits rerun-check before recording the answer: a refusal leaves the decision open, and a 503 is returned without a runner. It then runs the check with `go start()`.
  - The card label is "Re-run the check" (`needs_you_decisions.go`).
- **Schema:** the `hollow` sub-object is in `overlays/_schema/project.schema.json` and `plugins/core/requirements.json`, kept in sync. Core is bumped 3.41.0 → 3.42.0 (plugin.json + marketplace metadata), as the repo convention requires.

### Commits (branch `swarm/phase-92787`, on top of origin/main `7dbaffdd`)

- `68964bfe` test(swarmery): pin the hollow test-first check, Fix remedies and the rerun-check decision — **tests only** (`internal/tddcheck/hollow_test.go`, `internal/phaserun/tdd_hollow_test.go`). At this commit they fail: build error `unknown field Quality in struct literal of type Request`.
- `353e0896` feat(swarmery): hollow test-first check, Fix remedies and rerun-check for an error verdict
- `1af73cba` feat(core): declare the tdd suite's hollow override in the schema and requirements (core 3.42.0)

### Verification

- `go test ./internal/tddcheck/... -count=1` → `ok … internal/tddcheck 29.244s`. Covered by tests: the 8 prompt cases (no-assert, red-skip, later it.skip, go.mod, go.mod in allow, count 3 vs 2, `-run` added to a suite command, off ≡ unset), plus a build-tag case, the count-skipped case, `PassedCount` parsers, `DefaultHollow`, the override read, invalid regex, and the `TestEveryFailureCarriesAFix` walk (14 failure scenarios + the hollow git-read errors).
- `go test ./internal/phaserun/... -count=1 -timeout 30m` (with `SWARMERY_ROUTE_*` unset) → `ok … internal/phaserun 214.353s`.
- `go test ./internal/quality/ -run TestNoChange -count=1` → `ok`. `git diff 7dbaffdd -- tools/swarmery/internal/quality/` is empty, so the goldens are untouched.
- `bash scripts/check-plugin-requirements.sh` → `✓ plugin requirements in sync (5 checked)`, exit 0.
- `go vet ./...` is clean. `go test ./internal/pluginreq/ ./internal/onboard/` → ok.
- API/gate suites, `go test ./internal/api/ ./internal/phasegate/ ./internal/phasestate/ ./internal/quality/... -count=1 -timeout 30m` (`SWARMERY_ROUTE_*` unset) → `ok internal/api 699.341s`, `ok internal/phasegate 1.201s`, `ok internal/phasestate 7.063s`, `ok internal/quality 1.799s`.

### Deviations

- **The worktree base was stale.** It sat at `cdcf978f`, without phase 1. I fast-forwarded it to origin/main `7dbaffdd` (`git merge --ff-only`, no rewrite) before the first commit (L-93).
- **One existing phaserun test was changed.** `TestTDDFollowUpIgnoresVerdictsItCannotActOn` (`tdd_rounds_test.go`) pinned the old "an error asks nothing" behaviour, which this phase reverses on purpose. It now asserts that an error starts no fix round but opens one rerun-check/accept decision. No tddcheck test file outside `hollow_test.go` was edited. `hollow_errors_test.go` is an added file (hollow git-read errors, parser edge case).
- **Count runs after green, not before.** It needs green's output and the doc forbids new suite runs. The git half sits between frozen and green, as the doc asks.
- **No `git diff <red>^..<red>`.** The red patch is read with `git show -U0 <red>`, which is the same patch but also works when red is a root commit.
- **Extra fields.** `HollowRules` carries unexported, non-configurable `testFunc`/`cmdFilter`/`fileFilter` patterns per language. Only `assert`/`skip`/`configGlobs` are in the schema, as specified. TS defaults also cover `.js/.jsx/.mts/.cts/.mjs/.cjs` test globs.
- **Added API code.** An API test (`internal/api/tdd_rerun_test.go`) and the rerun-check wiring in `internal/api` were needed for the doc's "wire rerun-check in the decision answer path".

### Deferrals / Found

- `phasegate.tddUnmet`'s open-decision message still lists "relaunch … accept … or turn the check off", even for an error decision. phasegate is outside this phase's file list, and its text is part of the no-change golden, so it is left as is. A follow-up could branch that message on `TDDVerdict == error`.
- The web UI does not render `tddDetail.fix/line/pattern` yet. The API carries them in the raw `tddDetail` JSON.
- `gofmt -l` flags `internal/planning/revise_prompt_test.go` and `internal/repoprovider/push_test.go`. Both predate this phase and are untouched by it; this is likely the local Go-toolchain gofmt mismatch.

### Blocked calls

- The phase-guard hook refused Bash commands that only *read* `.swarmery/plan/…`. I read the doc with Read instead. Nothing else was blocked.

### Delegation cost

None. No subagents were used; all work was done inline.

### What would have made this cheaper

- A worktree cut from current origin/main: phase 1 had merged an hour before the run.
- A note in the doc that the existing `TestTDDFollowUpIgnoresVerdictsItCannotActOn` pins the behaviour this phase reverses, plus a `**TDD allow:**`-style row for pre-existing tests that are meant to change.

### Where reality diverged

The forecast held (M, done). The extra surface was `internal/api` (the rerun-check answer path and its label) and the core semver bump that a `plugins/core` change requires. Neither was in the prior's `areas`.

### Review round 1 fix (R1-1)

- **Finding:** the Go test-function pattern `^func Test\w*\(` matched `func TestMain(m *testing.M)`. A `main_test.go` with only TestMain then failed no-assert (history), and TestMain inflated the count rule's written total. `go test -v` never reports TestMain as a PASS.
- **Fix:** the pattern is now `^func Test(?:[^\p{Ll}\W]\w*)?\(\s*(?:\w+\s+)?\*testing\.T\s*\)`. It matches only what `go test` runs as a test: `TestXxx(*testing.T)`, where Xxx does not start with a lower-case letter. So `TestMain(*testing.M)`, `Testhelper(...)`, a `TestHelper(x int)` helper and `Benchmark…` no longer count. Both no-assert and `writtenTests` read this one pattern, so they agree.
- **Commits:**
  - `519218a0` test(swarmery): TestMain is not a written test for the hollow check (review R1-1). Tests only, in the new file `internal/tddcheck/hollow_testmain_test.go`. At this commit both tests failed: no-assert fired on `main_test.go:8`, and the pattern matched TestMain, Testhelper and TestHelper(x int).
  - `60534a26` fix(swarmery): count only TestXxx(*testing.T) as a written Go test in the hollow check (review R1-1).
- **Re-verified** (all ticked criteria still hold, none unticked):
  - `go test ./internal/tddcheck/... -count=1` → `ok … 16.803s`.
  - `go test ./internal/phaserun/... -count=1 -timeout 30m` (`SWARMERY_ROUTE_*` unset) → `ok … 191.619s`.
  - `go test ./internal/quality/ -run TestNoChange -count=1` → `ok`.
  - `bash scripts/check-plugin-requirements.sh` → `✓ plugin requirements in sync (5 checked)`.
  - `go vet ./internal/tddcheck/` is clean, and `gofmt -l internal/tddcheck/` is empty.
- No existing test file was edited.

### Integration with origin/swarm/phase-92787 (operator feedback 2026-12-09 22:12)

- **What was done:** `git fetch origin swarm/phase-92787` and then `git merge --no-ff FETCH_HEAD`. No rebase and no force. The merge commit is `ca2165c2`. It brings in the remote's `0f30edee` (regenerated site counts, 133 Go packages) and `d9a5be17` (origin/main merged: #883 settings registry, #885 criteria freeze at copy-back).
- **Conflicts:** none. The `ort` strategy merged 21 files cleanly. The R1-1 fix (`hollow.go`, `hollow_testmain_test.go`) and the remote's regenerated `site/index.html` / `site/uk/index.html` are both kept as they were.
- **Re-verified at `ca2165c2`.** Every ticked criterion still holds, so none were unticked:
  - `go test ./internal/tddcheck/... -count=1` → `ok … internal/tddcheck 12.598s`.
  - `gofmt -l ./internal/tddcheck` → empty.
  - `go vet ./internal/tddcheck/ ./internal/phaserun/ ./internal/api/ ./internal/quality/...` → clean.
  - `go test ./internal/quality/ -run TestNoChange -count=1` → `ok`.
  - `go test ./internal/phaserun/ -run 'TDD|Tdd|Hollow|Rerun|TestFirst' -count=1` (`SWARMERY_ROUTE_*` unset) → `ok … 3.564s`.
  - `bash scripts/check-plugin-requirements.sh` → `✓ plugin requirements in sync (5 checked)`.
- **Not run:** the full `./internal/phaserun/...` suite after the merge. Per the operator, `TestCopyBackAtStandardRestoresARewordedCriterion` and `TestCopyBackAtOffReturnsTheLentCopyUntouched` fail on current main. They are phase 3's red tests, owned by phase 11, and are not touched here.

### TDD `green` check, fix round 1 (2026-12-09): blocked, not a regression from this phase

- **What the daemon reported:** the `green` check failed in suite `go` at `ca2165c2`. `internal/phaserun` FAIL.
- **What fails:** I ran the full `go test ./internal/phaserun/ -count=1 -timeout 30m` at the tip (`SWARMERY_ROUTE_*` unset). Exactly two tests fail, and no others:
  - `TestCopyBackAtStandardRestoresARewordedCriterion` (`criteria_freeze_test.go:78`)
  - `TestCopyBackAtOffReturnsTheLentCopyUntouched` (`criteria_freeze_test.go:87`)
  These are the two tests the operator named as phase 3's red tests, owned by phase 11. Every hollow, TDD and rerun-check test passes.
- **Reproduced on the untouched start point.** I extracted origin/main `31a4d0d3` (#885) with `git archive` into a scratch dir and ran `go test ./internal/phaserun/ -run TestCopyBack -count=1` there. Both tests fail the same way. origin/main has no commits that HEAD lacks.
- **Why I stopped:** `green` can only pass at this tip once those two tests pass. That means implementing phase 11's copy-back criteria freeze in this branch, which the operator explicitly told me not to do. No commit was made in this round.
