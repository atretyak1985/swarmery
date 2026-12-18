# Phase 4 — Run-truth: a real run that hits "not logged in" demotes the account

**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`)
**Branch:** `feat/account-run-truth`
**Depends on:** Phase 1 (verdict store + `claudeprobe` classification)
**Covers:** SC-8
**Estimate:** 0.5–1 day
**Parallelisable with:** Phases 2 and 3

---

## Objective

Stop a stored `ready` verdict from going quietly stale. Dispatched and verification runs
already start `claude` under the account's config dir, so a run that dies demanding a login
is a free authoritative probe — classify it and write the same verdict, so the operator's
banner (Phase 5) rises the moment the account actually stops working.

This is the D5 cadence decision: **events plus run-truth, no background prober.**

> **Assumption flag.** D5 was not answered by the operator; this plan proceeds under
> "events + run-truth" (see `spec.md`). If the operator prefers a TTL-based background
> refresher instead, this phase is the one to re-scope — nothing else depends on it.

## Design

### 1. Where the runs already are

- `internal/dispatch/runner.go:166-171` — `cmd.Env = append(os.Environ(), claudeacct.EnvForAccount(spec.Account)...)`
- `internal/verify/runner.go:105-110` — the same shape, same comment about not using
  `EnvFor(cmd.Dir)`

Both already carry the account key on their spec, which is what the verdict table is keyed
by. Neither currently interprets a failure beyond pass/fail.

### 2. Classification, shared with the probe

Do **not** write a second matcher. Export the classifier from `internal/claudeprobe` so one
definition of "this output means: not logged in" serves both callers:

```go
// tools/swarmery/internal/claudeprobe/classify.go

// ClassifyExit maps a finished `claude` invocation to a Status. It is the SAME
// rule the probe applies to its own child process, exported so real dispatch and
// verification runs can be read as probes rather than duplicating the matcher —
// two copies of this rule are how the daemon starts disagreeing with itself about
// whether an account works.
//
// output is the run's combined tail; it is matched, never stored and never
// echoed into a Reason.
func ClassifyExit(exitCode int, output string) Result
```

Refactor Phase 1's `Probe` to call it, so the table test written there covers both paths.

### 3. Reporting from the runners

Keep the packages decoupled — dispatch and verify must not import the store for this. Add a
narrow optional callback on each runner's config, in the style the packages already use for
their other seams:

```go
// AccountVerdict, when set, is called after a run finishes with the account the
// run used and how its exit reads as a readiness verdict. Optional: a nil hook
// leaves run behaviour byte-identical to before this existed.
AccountVerdict func(account string, r claudeprobe.Result)
```

Wire it in `cmd/swarmery` where the services are constructed, to a small adapter that
writes the verdict with `source='run'`.

Write rules — this is where correctness lives:

- Only write on a **negative** verdict (`no-login`). A successful run is weak evidence of
  readiness for the *whole* account (it may have used a cached session), and overwriting a
  `probe`-sourced verdict with a `run`-sourced one adds noise without adding truth.
  Exception: a run that succeeds while the stored verdict is `no-login` **does** clear it to
  `ready` with `source='run'` — that is the self-healing case (the operator logged in
  outside the dashboard) and it is strictly better than leaving a false alarm on screen.
- Never write `unknown` from a run. An ordinary task failure is not evidence about the
  account, and mapping it to `unknown` would erase a good verdict.
- Debounce: at most one verdict write per account per minute from the run path, so a burst
  of failing dispatches does not hammer the store.
- Never log the run's output through this path; only the account key and the status.

### 4. Tests

- `internal/claudeprobe/classify_test.go` — the shared table (moved/extended from Phase 1),
  including the recorded no-login line, exit 1 with unrelated output, exit 0, and empty
  output.
- `internal/dispatch/runner_test.go` (or the account-specific file) — a fake `claude` that
  exits with the no-login shape invokes the hook with `no-login` and the right account key;
  an ordinary failure invokes it with a status the store adapter ignores; a nil hook changes
  nothing about the run.
- `internal/verify/runner_test.go` — the same two cases.
- Adapter test (wherever the adapter lands, likely `cmd/swarmery` or a small
  `internal/api`/service helper — put it where it can be tested without `cmd/swarmery`,
  since that package is excluded from the coverage gate): only negative verdicts and the
  no-login→ready recovery are written; `unknown` is dropped; the debounce holds.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery   Branch: create feat/account-run-truth from the Phase 1
branch (feat/account-runnable-probe) or from main once Phase 1 is merged.
Module: tools/swarmery. Do NOT touch plugins/**.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/12/account-connect-one-click/plan/spec.md (SC-8)
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/12/account-connect-one-click/plan/phase-1-probe-and-verdict.md (the probe + verdict store you build on)
- tools/swarmery/internal/dispatch/runner.go:150-180 and internal/dispatch/runner_account_test.go
- tools/swarmery/internal/verify/runner.go:95-120 and internal/verify/runner_account_test.go
- tools/swarmery/internal/claudeprobe/ (Phase 1's package)

Tasks:
1. Extract the exit classification from internal/claudeprobe into an exported
   ClassifyExit(exitCode int, output string) Result and refactor Probe to use it, so one
   rule serves both the probe and real runs.
2. Add an optional AccountVerdict hook to the dispatch and verify runner configs, called
   after a run finishes with (account, ClassifyExit(...)). A nil hook must leave run
   behaviour byte-identical — assert that in a test.
3. Wire the hook in cmd/swarmery to an adapter that persists verdicts with source='run',
   honouring the write rules in "Design ▸ 3": write only 'no-login'; a successful run
   clears a stored 'no-login' to 'ready'; never write 'unknown'; debounce to at most one
   write per account per minute; never log run output. Put the adapter somewhere testable
   (cmd/swarmery is excluded from the coverage gate).
4. Tests as listed in "Design ▸ 4", using the existing fakeClaudeRunner pattern. No test
   may invoke the real `claude`.

Verification (paste output in your report):
  cd tools/swarmery && make test
  cd tools/swarmery && go test ./internal/claudeprobe/... ./internal/dispatch/... ./internal/verify/... -count=1

Report back: the classifier table, the write rules you implemented, and the verification
output.
```

## Acceptance criteria

- [x] `claudeprobe.ClassifyExit` is the single classification rule, used by both `Probe` and
      the runners; no second matcher exists in the repo.
- [x] A dispatched run whose `claude` exits demanding a login writes a `no-login` verdict for
      that run's account with `source='run'`, with no extra `claude` invocation **(SC-8)**.
- [x] A verification run does the same.
- [x] A successful run clears a stored `no-login` verdict to `ready`; an ordinary task
      failure writes nothing; `unknown` is never written from the run path.
- [x] At most one run-sourced verdict write per account per minute.
- [x] A nil `AccountVerdict` hook leaves run behaviour byte-identical — asserted by a test.
- [x] No run output is logged or stored through this path.
- [x] `make test` passes; the coverage floor is not lowered.

## Completion Report

**Status: DONE** — all acceptance criteria ticked. Executed 2026-08-12 in worktree
branch `swarm/phase-7430`, commit `1d3b219` (`feat(swarmery): ✨ run-truth — a run
dying for login demotes its account`).

### Branch note (deviation from the header, not from the design)

The doc names the branch `feat/account-run-truth`; the orchestrated worktree runs on
`swarm/phase-7430`, so the work landed there. Phase 1 was complete on sibling branch
`swarm/phase-7427` (commit `9d6c130`, exactly `main` + 1), so `swarm/phase-7430` was
fast-forwarded onto `9d6c130` first — the phase's "branch from the Phase 1 branch"
premise holds; whoever merges should land 7427 (or this branch, which contains it)
once.

### What shipped

1. **One classifier** — `internal/claudeprobe/classify.go`: `ClassifyExit(exitCode int,
   output string) Result`, exit-status first (0 → ready unconditionally), then the two
   recorded no-login markers (`"loggedIn": false`, `Not logged in`), else unknown.
   `Probe` now routes both its clean-exit and `ExitError` paths through it; the old
   in-`Probe` marker loop is gone and a repo grep confirms no second matcher exists
   (only doc comments mention the phrases).
2. **Runner hooks** — `dispatch.ClaudeRunner` and `verify.ClaudeRunner` each gained an
   optional `AccountVerdict func(account string, r claudeprobe.Result)` field, called
   after a run finishes with `(spec.Account, ClassifyExit(exit, combined tail))`.
   Timeouts and failed starts are not exits and report nothing. Dispatch deliberately
   discards stdout, but the CLI's no-login line prints on stdout
   (docs/claude-cli-credential-behaviour.md §1) — so with a hook set, dispatch keeps a
   bounded 4 KiB `tailBuffer` of stdout for the matcher only; it never lands on the
   `Run`, in a log, or in the store. Verify classifies the stdout it already captures
   plus the stderr tail. A nil hook leaves both runners byte-identical (dispatch's
   stdout stays discarded).
3. **Store adapter** — new `internal/runtruth` package (outside the coverage-gate
   exclusions, per the doc): `Recorder.Record` persists with `source='run'` under the
   write rules exactly as specified — `no-login` writes; `ready` writes ONLY as
   recovery over a stored `no-login` (self-healing, clears the false alarm);
   `unknown` is always dropped; at most one write per account per minute (injected
   clock, covers the recovery path too); `""` account normalises to the registry's
   `default` key; only account key + status ever appear in its warning logs.
4. **Wiring** — `cmd/swarmery/main.go` builds one `runtruth.NewRecorder(db)` and hands
   `runTruth.Record` to both `dispatch.ClaudeRunner` and `verify.ClaudeRunner` at the
   composition root.

### Files / commits

- `1d3b219` on `swarm/phase-7430` (10 files, +624/−23):
  `internal/claudeprobe/{classify.go,classify_test.go,probe.go}`,
  `internal/dispatch/{runner.go,runner_account_test.go}`,
  `internal/verify/{runner.go,runner_account_test.go}`,
  `internal/runtruth/{runtruth.go,runtruth_test.go}`, `cmd/swarmery/main.go`.
- Depends on `9d6c130` (Phase 1, fast-forwarded in).

### Verification output

```
$ cd tools/swarmery && make test
make exit: 0        # 62 packages ok, no FAIL

$ go test ./internal/claudeprobe/... ./internal/dispatch/... ./internal/verify/... ./internal/runtruth/... -count=1
ok  …/internal/claudeprobe   7.220s
ok  …/internal/dispatch     11.957s
ok  …/internal/verify        8.485s
ok  …/internal/runtruth      1.738s

# CI's exact gate, run locally:
$ go test -coverprofile=coverage.out ./... && grep -vE '/(cmd/swarmery|web|internal/docsfs)/' …
total: (statements) 81.2%      # floor 70.0% — unchanged, comfortably above
```

New tests: the shared classifier table (9 cases incl. the recorded plain-run line,
exit-status-outranks-marker, exit 1 unrelated/empty); per-runner fake-claude tests for
no-login → hook, ordinary failure → unknown, clean exit → ready, and nil-hook Run
equality; adapter tests for every write rule incl. the debounce and default-key
normalisation. No test invokes the real `claude` (PATH-shim fakes throughout).

### Deviations / notes

- Branch name as above; no push/PR/merge per the execution contract.
- One full-suite run flaked in `internal/toolproc` (3 s parse deadlines under
  parallel-suite CPU load) — pre-existing, untouched by this phase; it passes in
  isolation and in the clean `make test` run recorded above.
- `internal/verify/runner.go` shows in `gofmt -l` due to pre-existing struct-comment
  alignment (present at base too); left as-is to keep the diff minimal — CI runs
  vet/test/build only.
- Nothing deferred; Phase 5's banner can read the `source='run'` verdicts as planned.
