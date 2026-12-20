# Phase 2 — A stopped run says why and keeps its uncommitted work
Status: Pending
**Covers:** SC-2, SC-3
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard — the teardown change sits on the path that today destroys work

## In plain words

Коли запуск фази зупиняють сигналом, демон зараз записує як помилку перші рядки стандартного виводу помилок — сьогодні це були два попередження про невстановлені плагіни, що не мали стосунку до справи. Ця фаза змушує демона писати, як запуск насправді закінчився: його зупинив сам демон, його зупинили сигналом, або він упав із власною помилкою, без цих попереджень. Друга частина важливіша: прибираючи робоче дерево після запуску, демон зараз безумовно стирає все незбережене. Тепер перед прибиранням він зберігає незбережені файли в окреме посилання git, не чіпаючи гілки, і пише, де їх шукати.

## Goal

A non-zero run end is stored with its real cause (SC-2), and a run's uncommitted work outlives its worktree in `refs/swarmery/wip/phase-<id>/<run-uuid>` (SC-3).

## Out of scope

- No change to the run branch's commits, to `worktree.Manager.Remove`, or to the landing poller.
- No UI change beyond what the stored error string already shows.
- No pruning of wip refs (Next waves).
- No change to `planrun` or `planning` (their `exited %d` lines stay).
- No schema change, no migration.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/runend.go` — `func runEndError(res <runner result type>, daemonStop string) string` (pure) and `func filterCLIWarnings(stderr string) string` (pure).
- Create `tools/swarmery/internal/phaserun/runend_test.go`.
- Create `tools/swarmery/internal/phaserun/wipref.go` — `func (s *Service) keepUncommitted(phaseID int64, repoRoot string, acq worktree.Acquired, runUUID string) (ref string, err error)`.
- Create `tools/swarmery/internal/phaserun/wipref_test.go` — real git repos in `t.TempDir()` (see `merged_checkout_test.go` for the fixture pattern).
- Modify `tools/swarmery/internal/phaserun/service.go` — the `res.ExitCode != 0` arm (~line 1707) uses `runEndError`; the teardown calls `keepUncommitted` immediately before `s.removeWorktree(info.RepoRoot, acq)` (~line 1640, and the other two `removeWorktree` calls at ~1243 and ~1320 when they tear down a run checkout that may hold work); a daemon-initiated stop records its reason (a field set by `Cancel` and by daemon shutdown) so `runEndError` can name it.

## Implementation Details

**runEndError.** Order: (1) `daemonStop != ""` → `stopped by the daemon: <daemonStop>`; (2) the runner result reports a signal, or `ExitCode >= 128` → `stopped by signal <SIGNAME> (exit <n>)` using `syscall.Signal(n-128).String()` upper-cased to the `SIG…` form; (3) else `filterCLIWarnings(res.Stderr)` tail (`runcore.Tail`, 512) and, when that is empty, `exit <n>`. `filterCLIWarnings` drops whole lines matching `^Plugin ".*" is enabled in .* but isn't installed` (and the follow-on `— run \`claude plugin install …\`` text on the same line). The log line keeps the full stderr.

Read the runner's result type first (`internal/phaserun/runner.go`, `runcore`): if it already exposes the signal (`ProcessState.Sys().(syscall.WaitStatus).Signaled()`), use it; if not, add a `Signal string` field there, populated where the exit code is read.

**Daemon stop reason.** `Service.Cancel` already cancels the context and the `context.Canceled` arm stamps `cancelled`; keep that. Add the shutdown case: when the daemon stops (the service's shutdown/Close path), mark a `shuttingDown` atomic so a run that ends during it gets `daemonStop = "daemon shutdown"`. Find the existing shutdown hook in `cmd/swarmery/main.go`; if the service has none, add `func (s *Service) BeginShutdown()` and call it there.

**keepUncommitted.** In the checkout `acq.Path`: `git status --porcelain=v1 --untracked-files=all`; split with the existing `splitStatus(status, worktree.ManagerPlacedPaths(acq.Path))` from `merged_checkout.go`; nothing tracked and no untracked → return `""`. Otherwise, with a temporary index file in `os.MkdirTemp` (env `GIT_INDEX_FILE`, so the worktree's real index is untouched): `git read-tree HEAD`, `git add -A -- . ':(exclude)<each placed path>'`, `git write-tree`, `git commit-tree <tree> -p HEAD -m "wip: phase <id> run <uuid>, uncommitted at teardown"`, `git update-ref refs/swarmery/wip/phase-<id>/<uuid> <sha>`. Use the repository's configured identity; if `commit-tree` fails for lack of one, retry once with `-c user.name=swarmery -c user.email=swarmery@localhost`. Log `phaserun: phase=%d kept %d uncommitted path(s) of run %s as %s`. A failure logs a warning and the teardown continues (never blocks the slot release). The stored run detail gets ` — uncommitted work kept as <ref>` appended.

The git calls go through `s.Git.Run` (the existing seam); if it cannot pass an env var, add a narrow `RunEnv(dir string, env []string, args ...string)` to the seam's concrete type and use it through an optional interface, the way `branchTipper` does.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, on your run branch. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, specs/099-autopilot-self-closing/README.md (the "What the code says" list, AD-2, AD-3) and spec.md (SC-2, SC-3), this doc.
Then read: tools/swarmery/internal/phaserun/service.go lines 1590-1720 (the run's end: stampRun arms, teardown, removeWorktree), 2330-2375 (removeWorktree, Cancel); internal/phaserun/merged_checkout.go (splitStatus, ManagerPlacedPaths use); internal/phaserun/runner.go and internal/runcore (the run result type: ExitCode, Stderr, TimedOut); internal/worktree/worktree.go around Remove (line ~630); cmd/swarmery/main.go (daemon shutdown path).
Tasks: the Files and Implementation sections of this doc. Tests first, committed alone and failing; tag each test with SC-2 or SC-3 in a comment.
Do NOT: change worktree.Manager.Remove, commit anything onto the run branch, touch the landing poller, or add a migration.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/worktree/... ./internal/runcore/...
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick them and do not try to perform them (no push, no PR, no merge, no production access); report done once every other criterion is ticked. When the last executable box is ticked, fill ## Completion Report (≤50 lines): what shipped, commits, verification output, deviations, Decisions not in the doc (- <what> — <file>:<line>), and the three mandatory fields **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper** — each written out even when empty, in the exact wording of core:workspace-plans resources/plan-format.md.
Cite the IDs you satisfy (D-n, SC-n) in the Completion Report; a decision you deliberately do not implement is written as `not implemented: D-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

None. Phase 3 waits for this phase (both edit `service.go`).

## Acceptance Criteria

- [ ] First commit holds only `runend_test.go` and `wipref_test.go`, and `cd tools/swarmery && go test ./internal/phaserun -run 'TestRunEndError|TestKeepUncommitted'` fails on it
- [ ] `go test ./internal/phaserun -run TestRunEndError` passes with cases: exit 143 with the two `Plugin "…" isn't installed` stderr lines → `stopped by signal SIGTERM (exit 143)`; daemon stop `daemon shutdown` → `stopped by the daemon: daemon shutdown`; exit 1 with those two warning lines plus `Error: boom` → a string containing `Error: boom` and not containing `isn't installed`; exit 2 with empty stderr → `exit 2`
- [ ] `go test ./internal/phaserun -run TestKeepUncommitted` passes: a checkout with 1 modified tracked file and 1 untracked file yields ref `refs/swarmery/wip/phase-<id>/<uuid>` whose tree holds both changes; the run branch tip and `git status --porcelain` of the checkout are byte-for-byte unchanged by the call; a clean checkout yields `""` and creates no ref; a manager-placed path is not in the ref's tree
- [ ] `go test ./internal/phaserun -run TestRunTeardownKeepsWork` passes: a run whose fake executor leaves an uncommitted edit and exits 143 ends with the wip ref present after the worktree is gone, and the stored `run_error` starts with `stopped by signal SIGTERM` and contains `refs/swarmery/wip/`
- [ ] `cd tools/swarmery && go vet ./... && go test -count=1 ./internal/phaserun/... ./internal/worktree/... ./internal/runcore/...` exit 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `runAndHandle`'s exit arms in `tools/swarmery/internal/phaserun/service.go:1693-1716` (7 `stampRun` call sites, 1 file); `removeWorktree` has 3 phaserun callers (`service.go:1243`, `service.go:1320`, `service.go:1640`) plus `reverify.go:372` (left unchanged: a re-verification checkout holds no executor work); the run result type is read by `internal/phaserun/runner.go` (sources: rg)
- A huge untracked artefact (a copied database) makes the snapshot slow and the object store large. Skip untracked files over 50 MB each and list them in the log line as not kept.
- A daemon shutdown that kills the process before the teardown runs keeps nothing; the boot-time heal path is unchanged and out of scope.

## Notes

Test globs are not in the guard: this phase creates `_test.go` files.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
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
written_at: 2026-12-20T12:00:00Z
areas: [tools/swarmery/internal/phaserun, tools/swarmery/internal/runcore, tools/swarmery/cmd/swarmery]
files: [tools/swarmery/internal/phaserun/runend.go, tools/swarmery/internal/phaserun/wipref.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/runner.go, tools/swarmery/cmd/swarmery/main.go]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the git seam may not pass GIT_INDEX_FILE without a small extension", "the runner result may not expose the signal and needs a field"]
confidence: 0.6
```

## Completion Report
