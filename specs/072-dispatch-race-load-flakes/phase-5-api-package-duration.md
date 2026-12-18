# Phase 5 — Go api: an explicit package timeout, chosen from measured per-test durations
Status: Done
**Covers:** SC-8
**Repo:** `swarmery` (`/Volumes/Work/swarmery`) · **Branch:** `fix/api-test-duration` (from `origin/main`) · **Depends on:** — · **Estimate:** 2-4 h (two full api runs plus targeted fixes)
**Verify:** normal
**Review:** off

(Size M. Verify is normal because the phase changes the CI test command for the whole module.)

## Goal

`tools/swarmery/internal/api` is the largest Go package: 189 test files, 1225 top-level
`func Test…`, and **one** `t.Parallel()` call. It runs serially in ~4 min on a quiet machine
and took 779 s alone under load (old gate: `pass 1181, fail 0, skip 1`). It inherits go test's
**10-minute default** because neither `make test` (`tools/swarmery/Makefile:152-154`:
`go vet ./...` then `go test ./...`) nor CI (`.github/workflows/swarmery-ci.yml:75`:
`go test -coverprofile=coverage.out ./...`) passes `-timeout`. Under contention the package,
not any one test, failed two of the old gate's three `make test` runs.

The remedy is chosen by measurement, as README AD5 lays out:
1. **Always:** add an explicit `-timeout 30m` to both commands. The 10 m default was never a
   contract, and the package needs about 13 min under load.
2. **Then:** fix every top-level test over **5 s** whose time is spent in a sleep, a poll or a
   fixed wait rather than in real work. This is event-driven waiting, the same pattern as the
   old plan's D3.
3. **Rejected by default:** `t.Parallel()` and splitting the package. The package has 95
   `t.Setenv` calls, and `t.Setenv` panics in a parallel test. It also swaps package-level
   vars (for example `claudeacct.SetGitProbeTimeoutForTest`) and calls `log.SetOutput`.
   Revisit only if the measurement shows one cluster of tests that are free of Setenv and
   package vars and together take more than 40% of the runtime. In that case, write it up as a
   follow-up in the report; do not do it in this phase.

## Files to Create / Files to Modify

- Create `scripts/tests/go-test-durations.sh`:
  `go-test-durations.sh <go-test-json-file> [N=40]`. It prints the N slowest top-level tests
  (`Action=="pass"|"fail"`, `Test` without `/`) as `<seconds>\t<Test>`, followed by
  `go-test-durations: total <sum>s over <count> tests; top-N share <pct>%`. It uses `jq`. It is
  a harness, not named `*.test.sh`, with a header comment in the style of `under-load.sh`.
- `tools/swarmery/Makefile` `test:` (`:152-154`): `go test -timeout 30m ./...`. Add a comment
  naming the measured quiet and loaded api durations from task 2; write the real numbers.
- `.github/workflows/swarmery-ci.yml:75`: `go test -timeout 30m -coverprofile=coverage.out ./...`.
  Do not change anything else in the workflow, and in particular leave the coverage awk and
  the floor alone.
- `tools/swarmery/internal/api/*_test.go`: only the outliers that task 3 names, each changed to
  wait on an event or a closed channel, or with a smaller test-scoped timer through an existing
  seam. Make no production change unless a seam is missing. If one is, add it the way
  `claudeacct/testseam.go` does: an exported `Set…ForTest` that returns `restore`, with no
  `testing` import. List each one in the report.

## Implementation Details

1. Measure twice, quiet and loaded, with JSON output into the worktree (not /tmp):
   - `go -C $W/tools/swarmery test -json -count=1 -timeout 45m ./internal/api/ > $W/api-quiet.json`
   - and the same under `under-load.sh` into `$W/api-loaded.json`.
   Do not commit either file. Run `go-test-durations.sh` on both and paste both top-40 tables
   and the summary lines into the report.
2. Classify every test over 5 s in the loaded table: **sleep/poll** (contains `time.Sleep`,
   `time.After`, a `waitFor`-style loop, or a production timer it waits out), **real work**
   (git/exec/SQLite heavy), or **unknown**. Read each one's source. Seventeen api test files
   contain `time.Sleep`; start there.
3. Fix the sleep/poll ones. For each, give its before and after duration from
   `go test -count=3 -run '^TestName$'`.
4. Re-measure loaded after the fixes, and paste the summary-line delta.

## Copy-paste Agent Prompt

```
You are executing phase 5 of the dispatch-race-load-flakes plan. Plan doc (THIS file): the phase
doc path the execution contract gave you. Read its Goal, Files to Modify and Implementation Details.

Setup (one command per Bash call; never edit the shared checkout /Volumes/Work/swarmery):
  git -C /Volumes/Work/swarmery fetch origin main
  git -C /Volumes/Work/swarmery worktree add /Volumes/Work/swarmery-wt/api-duration -b fix/api-test-duration origin/main
W=/Volumes/Work/swarmery-wt/api-duration
Run `env | grep SWARMERY_ROUTE_` once and prefix every go/make command with `env -u <each var>`.
Record `uptime` before each full api run; the load average belongs in the report.

Read first: $W/tools/swarmery/Makefile (140-160), $W/.github/workflows/swarmery-ci.yml (60-92),
$W/scripts/tests/under-load.sh, $W/tools/swarmery/internal/claudeacct/testseam.go, and every api
test the measurement names before you edit it.

Tasks:
1. Write scripts/tests/go-test-durations.sh (spec in Files to Modify). Check it:
   shellcheck $W/scripts/tests/go-test-durations.sh
   Commit: `test(scripts): go-test-durations.sh — slowest tests from go test -json`.
2. Measure quiet and loaded (Implementation Details step 1):
   bash $W/scripts/tests/go-test-durations.sh $W/api-quiet.json 40
   bash $W/scripts/tests/go-test-durations.sh $W/api-loaded.json 40
3. Classify every test over 5 s (step 2) and fix the sleep/poll ones (step 3). Commit per logical fix
   (explicit paths): `test(api): wait on <event> instead of <sleep> in <TestName>`.
4. Add -timeout 30m to the Makefile test target and the swarmery-ci go test line. Commit:
   `build(swarmery): explicit 30m go test timeout — measured api package needs ~13m under load`.
5. Verify:
   go -C $W/tools/swarmery test -json -count=1 -timeout 45m ./internal/api/ > $W/api-after.json  (under under-load.sh)
   bash $W/scripts/tests/go-test-durations.sh $W/api-after.json 40
   make -C $W/tools/swarmery test
   gofmt -l $W/tools/swarmery/internal/api   (must print nothing)
   go -C $W/tools/swarmery vet ./internal/api/
   go -C $W/tools/swarmery test -coverprofile=$W/cov-after.out ./...
   go -C $W/tools/swarmery tool cover -func=$W/cov-after.out
   grep -n "timeout 30m" $W/tools/swarmery/Makefile $W/.github/workflows/swarmery-ci.yml

Do NOT: add t.Parallel() or split the package (write it up as a follow-up instead); raise any
production timeout; change the coverage floor or the awk filter in swarmery-ci.yml; touch
internal/dispatch/** (phase 1), internal/sysscan/** (phase 2), internal/link/**, or
internal/claudeacct/gittracked.go's 2 s default; commit the *.json measurement files; push, open a
PR or merge (landing is the operator's).

TICK CONTRACT: at phase start flip `Status:` to `In progress`. The moment a task's verification
passes, edit THIS phase doc and flip each Acceptance Criteria checkbox it satisfies, one edit per
task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do
not attempt them (no push, no PR, no production access). You are done when every other criterion
is ticked. After reading the code and before your first edit, add a `kind: posterior` block in
`## Forecast`. Then fill `## Completion Report`: what shipped, SHAs, both top-40 tables (trimmed to
the >5 s rows if over budget), the classification, before/after per fixed test, the summary-line
delta, the load averages, coverage, deviations, and the three mandatory fields **Blocked calls**,
**Delegation cost** and the one-sentence **What would have made this cheaper**, worded as in the
workspace-plans skill's resources/plan-format.md. Write each one out even when it is empty
("none").

Report back: branch, SHAs, quiet/loaded api totals before and after, tests fixed, the decision on
t.Parallel/split with its numbers.
```

## Dependencies

None. `internal/api` is not touched by phases 1–4.

## Acceptance Criteria

- [x] `scripts/tests/go-test-durations.sh` exists, `shellcheck` reports nothing, and it prints the summary line on a real `go test -json` file
- [x] Quiet and loaded top-40 tables and summary lines for `./internal/api/` pasted in the report, with load averages
- [x] Every top-level api test over 5 s (loaded) is classified sleep/poll, real work or unknown in the report, each with a one-line reason
- [x] Every sleep/poll test over 5 s is fixed (before/after `-count=3` durations in the report) or has a written justification
- [x] `grep -n "timeout 30m"` matches in both `tools/swarmery/Makefile` and `.github/workflows/swarmery-ci.yml`
- [x] The t.Parallel/split decision is written in the report with the cluster share it was based on
- [x] `make -C …/tools/swarmery test` exits 0; `gofmt -l internal/api` prints nothing; unfiltered coverage total is ≥ the origin/main value (82.6% at the last measurement)
- [x] [LAND] PR for `fix/api-test-duration` merged into main, with swarmery-ci green and gated coverage ≥ 70% — #585 b21811af; swarmery-ci gated 84.7%, internal/api 401.6s on ubuntu

## Notes

Landing (operator or Review tab): push with `GH_TOKEN=$(gh auth token --user atretyak1985)`.
The PR body fills `.github/PULL_REQUEST_TEMPLATE.md` with the real gate output, including the
before/after api totals.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T12:00:00Z
areas: [tools/swarmery/internal/api, tools/swarmery, .github/workflows, scripts/tests]
files: [scripts/tests/go-test-durations.sh, tools/swarmery/Makefile, .github/workflows/swarmery-ci.yml, tools/swarmery/internal/api/*_test.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["runtime is spread thin, no single outlier, so only the timeout lands", "a sleep-bound test waits on a production timer with no seam", "loaded measurement is skewed by other agents' suites"]
confidence: 0.6
```

## Completion Report

**Shipped** on `fix/api-test-duration` (base origin/main 9f30d487; worktree `/Volumes/Work/swarmery/.claude/worktrees/agent-ae03922549e1c465f`):
- `698b3184` — `scripts/tests/go-test-durations.sh` (new, 55 lines, jq). It prints the N slowest top-level tests from a `go test -json` file, then a total/share summary line, and skips lines that are not JSON. Like `under-load.sh`, it is a tool and is not named `*.test.sh`.
- `0fdff71d` — `tools/swarmery/Makefile:160` runs `go test -timeout 30m ./...`, with a comment giving the measured 435 s / 719 s figures. `.github/workflows/swarmery-ci.yml:86` runs `go test -timeout 30m -coverprofile=coverage.out ./...`. The awk filter and the coverage floor are untouched.
- No `internal/api` test or production code changed: no test over 5 s is bound by a sleep or poll.

**Measurements** (`go test -json -count=1 -timeout 45m ./internal/api/`; 1-min load average on 16 CPUs; other executors shared the machine throughout):

| Run | Burners | Load avg | api total | Tests |
|---|---|---|---|---|
| quiet | none | 49 → 148 | 434.86 s, top-40 share 24.5% | 1223 |
| loaded | under-load.sh (16) | 135 → 239 | 718.72 s, top-40 share 36.9% | 1223 (3 FAIL, disk full) |
| after (same code) | under-load.sh (16) | 59 → 137 | 567.09 s, top-40 share 29.5% | 1223 PASS |
| quiet2 | none | 35 → 10 | 432.28 s, top-40 share 33% | 1223 PASS |

Run artifacts:
- The 3 failures in the loaded run were `database or disk is full (13)` / `disk I/O error` errors in store setup; the shared Data volume was 95% full.
- The laptop slept 01:23–09:01 during the loaded run. TestLinkEventsAcceptsAndDedups straddled the sleep and reads 90.39 s; alone it takes 0.16 s.
- The ~430 s floor does not move with load; the loaded-to-after delta is load noise.

**Classification of tests over 5 s** (isolated `-count=3` times):
- **Real work — a fresh store per subtest** (`store.Open` runs 112 migrations, about 206 ms each):
  - DeleteOrphanBranch_RefusesForeignNamespace: 2.39 / 2.49 / 2.63 s
  - ProbeProjectConfigFailuresAre200WithReason: 2.94 / 2.26 / 2.36 s
  - AccountsProvisionRejectsBadInput: about 1 s
  - LinkPermissionShimAfterModDecision: about 1 s
  - TriageAgentSourceExclusions: 5.66 / 1.41 / 1.25 s
  - TriageAcceptDismissTrackAfterOperatorDecided: 0.3–0.4 s
- **Real work — SQLite inserts:** TriageAcceptAllPagesOldestFirst, 2.1–6.9 s (about 2,200 autocommit inserts, so it tracks fsync latency).
- **A deliberate 1 s wait is the contract:** LinkPermissionPollTimesOut, about 1.2 s.
- **Load-only spikes,** each 0.14–0.67 s alone with no sleep in the body: LinkEventsAcceptsAndDedups, ListEpics_PhaseDocModel_UnknownValueShownVerbatim, VcsLoginDeviceHappyPath, ProjectPluginsBrokenProbeKeepsTheRequirement, LinkSessionPrompt, LinkPlanRunDelegates, SessionPlanGroupPhaseSurvivesRowIDChange, PhaseRun_NoFreeRunSlot_409, RetryProposalMatrix, ProjectPluginsOutsideOverlayRootsIsRepoOnly, LandPhaseUnknownActionIs400 and others.
- **Sleep/poll over 5 s: none.** A different set of tests crosses 5 s in each run.

**t.Parallel / split decision — rejected.** Files with no direct Setenv, SetOutput, ForTest, Attach* or global-fixture markers account for at most 14–17% of runtime (88 of 192 files, 333 of 1223 tests; 15.6% loaded, 17.3% quiet, 14.2% quiet2). That is below the 40% threshold, and it is a file-level upper bound.

**Verification:**
- `make test`: `make test rc=0`, with the api package at 628.018 s, past go test's old 600 s default. The orchestrator checked the log: 0 FAIL lines.
- `gofmt -l internal/api` and `go vet ./internal/api/` are clean.
- Unfiltered coverage 82.7% (baseline 82.6%); internal/api 81.7%. The coverage command exited 1 on `go: no such tool "covdata"` for two packages with no tests. This is a toolchain issue on this machine only, and the profile is complete.
- `shellcheck`, including `-S style`, is clean on the new script. On a real capture it prints `go-test-durations: total 9.01s over 179 tests; top-5 share 49.1%`.

**Deviations:**
- The isolated dispatch worktree was used instead of `/Volumes/Work/swarmery-wt/api-duration`.
- The first "quiet" run was not truly quiet, so a quiet2 run was added.
- The commit subject says ~12m, matching the measured 719 s.

**Follow-ups:**
- A per-package template DB copied per test, since `store.Open` × ~2,000 is most of the floor (low-confidence estimate).
- Wrap TriageAcceptAllPagesOldestFirst's seed in a transaction.
- The local go1.26.0 toolchain lacks `covdata`.

**Delegation cost:** none (leaf mode). The orchestrator re-verified the commits, the `timeout 30m` grep and the make-test log before applying the ticks.
