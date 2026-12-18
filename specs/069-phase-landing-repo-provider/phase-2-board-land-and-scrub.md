# Phase 2 — Board land on RepoProvider + agent env scrub flag
Status: Done
**Covers:** SC-1, SC-4
**Repo:** `/Volumes/Work/swarmery` (module `tools/swarmery`) · **Branch:** `feat/landing-2-board-land-scrub` · **Depends on:** 1 · **Estimate:** S-M (30-90m)

## Goal
Make the existing board-card land path the first consumer of `internal/repoprovider` without changing its HTTP contract, and add the opt-in `SWARMERY_AGENT_SCRUB_VCS_TOKENS` flag that removes VCS tokens from agent spawn environments.

## Files to Modify
- `tools/swarmery/internal/api/tasks_review.go` — `landBoardTask` (lines ~260-380): replace the inline `remote get-url` / `push` / `gh pr create` sequence with `repoprovider.Detect` + `provider.Push` + `provider.OpenChangeRequest`; map sentinels to the SAME 422 messages/hints as today (`no origin remote`, `push failed`, `gh not found`, `gh pr create failed`, `gh pr create returned no URL`); delete local `firstURL` in favour of `repoprovider.FirstURL`; `landPRBody` unchanged.
- `tools/swarmery/internal/api/tasks_diff.go` — keep `reviewExec`/`gitReview` for the DIFF endpoint (it reads local git); add `var landProvider = func(ctx, repoDir string) (repoprovider.Provider, repoprovider.Detection, error)` package var defaulting to the real factory so tests can swap it.
- `tools/swarmery/internal/api/tasks_review_test.go` — `TestLand*` keep their names and assertions; `useFakeReview` for land cases is replaced by `useFakeLand(t, *repoprovider.FakeExec)`; add `TestLandRedactsTokenInDetail` (fake push stderr contains `ghp_` + 30 chars → 422 `detail` contains `***`, not the token).
- `tools/swarmery/internal/runcore/spawner.go` — after `cmd.Env = claudeacct.SpawnEnvResolved(...)` (line 152) add `cmd.Env = scrubVCSTokens(cmd.Env)`; new `scrub.go`: reads `SWARMERY_AGENT_SCRUB_VCS_TOKENS`; when `"1"`, drops keys `GH_TOKEN`, `GITHUB_TOKEN`, `GLAB_TOKEN`, `GITLAB_TOKEN`, `GH_CONFIG_DIR`, `GLAB_CONFIG_DIR`; otherwise returns the slice unchanged (same backing array, no copy).
- `tools/swarmery/internal/runcore/scrub_test.go` — flag off ⇒ `reflect.DeepEqual(in, out)`; flag on ⇒ none of the keys present, every other key preserved in order.
- `tools/swarmery/README.md` — "Environment knobs" table: add `SWARMERY_AGENT_SCRUB_VCS_TOKENS` with the one-line warning that skills calling `gh`/`glab` themselves (commit-push-pr, jira-delivery) lose API access under it; SSH push is unaffected.

## Implementation Details
- The 422 bodies are a contract the web `TaskActions.tsx` renders (`hint` pasted to the operator). Keep exact `error` strings; only the `detail` text now passes through `credstore.Redact`.
- `landBoardTask` must still refuse before any network call when the card is running / has no branch / project has no path — those checks stay above the provider call.
- Provider resolution for a card: `repoprovider.LoadConfig(tgt.ProjectPath)` → `Detect(ctx, tgt.ProjectPath, cfg, prober)`; when `Detection.Kind == unknown`, answer 422 `error:"repository provider unknown"` with hint to set `vcs.provider` (Phase 5/6 add the UI ask).
- For `kind == gitlab` this phase returns 422 `error:"gitlab not supported yet"` — Phase 6 replaces that branch; a test pins it so Phase 6 has a red test to flip.

## Copy-paste Agent Prompt
```
Repo: /Volumes/Work/swarmery — isolated worktree, branch feat/landing-2-board-land-scrub from main (Phase 1 merged). Go module: tools/swarmery.
Read first: tools/swarmery/internal/repoprovider/{provider.go,exec.go,errors.go,detect.go}, tools/swarmery/internal/repoprovider/credstore/credstore.go, tools/swarmery/internal/api/tasks_review.go (whole file), tools/swarmery/internal/api/tasks_review_test.go (whole file), tools/swarmery/internal/api/tasks_diff.go:40-100, tools/swarmery/internal/runcore/spawner.go:120-160, tools/swarmery/internal/claudeacct/spawnenv.go:120-150.
Tasks:
1. Refactor landBoardTask to Detect + Push + OpenChangeRequest via repoprovider; keep every existing `error`/`hint` string; pass `detail` through credstore.Redact; delete api.firstURL and use repoprovider.FirstURL. Add the swappable `landProvider` factory var in tasks_diff.go.
2. Port TestLand* to FakeExec via useFakeLand; add TestLandRedactsTokenInDetail and TestLandGitLabNotSupportedYet (pins the temporary 422).
3. Add runcore/scrub.go + scrub_test.go and call scrubVCSTokens in spawner.go right after SpawnEnvResolved.
4. Document the flag in tools/swarmery/README.md env table.
5. gofmt, go vet, full package tests.
Verify:
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ -run 'TestLand|TestRerun|TestDiscard'
  go test -C /Volumes/Work/swarmery/tools/swarmery ./internal/runcore/...
  go vet -C /Volumes/Work/swarmery/tools/swarmery ./internal/api/ ./internal/runcore/
  make -C /Volumes/Work/swarmery/tools/swarmery test
TICK CONTRACT: the platform renders this doc live. Flip `Status:` to In progress at start. After each task's verification passes, edit THIS phase doc (lent copy inside your worktree) and flip the matching Acceptance Criteria box immediately, one edit per task. Add a `kind: posterior` Forecast block before your first code edit. When the last box is ticked, fill ## Completion Report (what shipped, commits, verification output, deviations, **Blocked calls**, **Delegation cost**, **What would have made this cheaper**; ≤50 lines).
Report back: commits, test output for the three commands, PHASE DONE / PHASE BLOCKED: <reason>.
```

## Dependencies
Phase 1 (`internal/repoprovider`, `credstore`, `github`).

## Acceptance Criteria
- [x] `go test ./internal/api/ -run 'TestLand'` passes with every pre-existing `TestLand*` name present and `landBoardTask` containing no direct `"gh"`/`"push"` exec call (`grep -n 'reviewGhBinary\|"pr", "create"' tasks_review.go` returns nothing) (SC-1).
- [x] `TestLandRedactsTokenInDetail` passes: a fake `ghp_` token in push stderr never reaches the 422 body (SC-1, SC-3 regression guard).
- [x] `TestLandGitLabNotSupportedYet` pins the temporary 422 for `gitlab.com` origins (handed to Phase 6).
- [x] `runcore` scrub tests pass: flag unset ⇒ env identical; `SWARMERY_AGENT_SCRUB_VCS_TOKENS=1` ⇒ no `GH_TOKEN`/`GITHUB_TOKEN`/`GLAB_TOKEN`/`GITLAB_TOKEN`/`GH_CONFIG_DIR`/`GLAB_CONFIG_DIR` (SC-4).
- [x] `make test` green in `tools/swarmery`; README env table documents the flag and its skill impact (SC-4).

## Notes
Do not touch `TaskActions.tsx`: the 422 contract is unchanged, so the UI needs no edit.

## Review

```yaml
# Backfilled from the Completion Report and PR #512 (D37); no finding is model-generated.
# The fixes were re-verified by targeted tests and a README read; there was no second review round.
kind: review
round: 1
verdict: FAIL
complete: true
scope_left: []
findings:
  - id: R1-1
    type: correctness
    file: "tools/swarmery/internal/repoprovider/detect.go"
    criterion: "SC-1"
    test_caught: false
    evidence: "758ff0ca (PR #512); TestLandThroughSSHAliasResolvesHost, TestLandThroughGitHubSSH443, TestDetectResolvesSSHHost"
    note: "Blocker: board land for ssh_config Host aliases and ssh.github.com:443 origins went from 200 to 422."
  - id: R1-2
    type: contract
    file: "tools/swarmery/README.md"
    criterion: "SC-4"
    test_caught: false
    evidence: "2fc5148c + 18114bb5 (PR #512)"
    note: "Blocker: the README overstated SWARMERY_AGENT_SCRUB_VCS_TOKENS both ways; it does not remove the operator's default gh login (~/.config/gh, keyring)."
resolves: []
ids: []
drift: []
checked_callers: []
source: backfill
written_at: "2026-10-22T17:30:00Z"
```

## Forecast
```yaml
kind: prior
written_at: 2026-10-09T09:40:00Z
areas: [internal/api, internal/runcore]
files: [internal/api/tasks_review.go, internal/api/tasks_review_test.go, internal/api/tasks_diff.go, internal/runcore/scrub.go, internal/runcore/spawner.go, README.md]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["fakeReview keyed by binary+firstArg — FakeExec must match the same keys or every TestLand needs rewriting"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-10-09T10:38:06Z
areas: [internal/api, internal/runcore, README]
files: [internal/api/tasks_review.go, internal/api/tasks_diff.go, internal/api/tasks_review_test.go, internal/runcore/scrub.go, internal/runcore/scrub_test.go, internal/runcore/spawner.go, README.md]
size_band: M
duration_band: 30-90m
outcome: done
risks: ["Detect treats bare 'origin' as no remote — TestLandWhenGhFailsIs422 fixture must change", "README has no 'Environment knobs' table — a new env table is needed", "request-ctx cancellation could kill gh pr create mid-flight — must stay detached like today's context.Background", "make test load-flaky packages (usage/toolproc/claudeprobe)"]
confidence: 0.8
```
<!-- posterior written by the executor before its first code edit; transcribed by the orchestrator -->

## Completion Report

_Written by the orchestrator from the executor's report after re-running the gates itself._

**What shipped:**
- `landBoardTask` now runs `repoprovider.Detect` → `Push` → `OpenChangeRequest` through a swappable `landProvider` factory in `tasks_diff.go` (`newLandProvider(OSExec{}, HTTPProber{}, credstore.Env)`).
  - Every pre-existing `error`/`hint` string, status code and success body is unchanged, and the refusals (no branch / no project path / running) still come before any provider call.
  - `detail` passes `credstore.Redact`.
  - New pre-push refusals: 422 `gitlab not supported yet` (temporary, Phase 6 removes it) and 422 `repository provider unknown`.
- `api.firstURL`, `reviewGhBinary` and `reviewNetTimeout` are deleted.
- `runcore/scrub.go` (`SWARMERY_AGENT_SCRUB_VCS_TOKENS=1`) is called right after `SpawnEnvResolved`.
- README "Agent spawn environment" section.
- Review fix: `repoprovider.Detect` resolves ssh hosts — `ssh.github.com` / `altssh.gitlab.com` are canonicalised, and ssh_config aliases are resolved with `ssh -G` (3s, through Exec) — so aliased and port-443 GitHub origins land as they did before this phase.

**Branch / commits:** `feat/landing-2-board-land-scrub` (base `fcfd8793`, Phase 1 tip): 314c2a5a refactor · 3d219a95 scrub flag · b008abdb README · review fixes 758ff0ca (ssh alias / 443 resolution) · 2fc5148c + 18114bb5 (README + doc comment state the flag's real scope). Tip `18114bb5`.

**Verification (orchestrator re-run at 18114bb5):**
- `go vet ./...` clean; gofmt clean on every touched file. The executor saw `internal/api/handlers.go` flagged by gofmt, but it was already unformatted at the base.
- `go test ./internal/api/ -run 'TestLand|TestRerun|TestDiscard|TestFirstURL' -v` → all PASS: the 7 original TestLand* plus RedactsTokenInDetail, GitLabNotSupportedYet, UnknownProviderIs422, ThroughSSHAliasResolvesHost, ThroughGitHubSSH443, SSHAliasUnresolvedIsUnknown.
- `grep -n 'reviewGhBinary\|"pr", "create"' tasks_review.go` → empty.
- Full `go test ./...`: every package ok except `internal/toolproc` (TestProcessExitBecomesFailed, TestLogTailCap timed out at 3s under load). That package is untouched, and a re-run alone gave `ok 1.790s`, so it is the known load flake.
- `make test` green in the executor's third run.
- Independent review (core:code-reviewer): round 1 REQUEST_CHANGES with two blockers. (1) SSH host alias / `ssh.github.com:443` origins went from 200 to 422. (2) The README overstated the flag both ways: it does not remove the operator's default `gh` login in `~/.config/gh` or the keyring. Both were fixed and re-verified (targeted tests plus my reading of the README text); there was no second review round.

**Deviations:**
- Tasks 1 and 2 share one commit (the old fake no longer compiles after the refactor).
- The scrub list adds `GH_ENTERPRISE_TOKEN`.
- New README subsection (the doc's "Environment knobs" table did not exist).
- Land tool calls use `context.WithoutCancel(r.Context())` (keeps today's detached behaviour).
- Extra test `TestLandUnknownProviderIs422`; `TestFirstURL` now tests `repoprovider.FirstURL`.
- `TestLandWhenGhFailsIs422` fixture uses a real origin URL (assertions unchanged).
- Phase 1's `Detect` gained ssh host resolution, so `Detection.Remote.Host` can differ from the host in `Remote.URL`.

**Deferred / found:**
- The scrub covers runcore spawns only. `internal/routines/runner.go`, `internal/api/resume.go`, `internal/systemspawn/systemspawn.go` and `internal/provision/runner.go` compose their own env and are not scrubbed (documented in the README). Covering them is a candidate follow-up phase.
- With the flag on, a `GH_TOKEN` deliberately put in an estate secret store (e.g. for an MCP server) is removed too.

**Blocked calls:** 1. The worktree-isolation guard refused a python heredoc fixture rewrite; the executor redid it with Edit.
**Delegation cost:** 1 executor (~174k tokens + one resumed fix round) + 1 code-reviewer (~107k tokens).
**What would have made this cheaper:** the phase doc citing the real Phase 1 signatures and the README's actual structure, and naming ssh_config aliases as an existing land path that must keep working.
