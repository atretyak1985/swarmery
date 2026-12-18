# Phase 2 — Verifier і reviewer без доступу до API демона
Status: Done
**Covers:** SC-3, SC-5, SC-6
**Verify:** normal
**Review:** on

Repo: `/Volumes/Work/swarmery` (module `tools/swarmery`) · Branch: `feat/phaserun-followups-2` (від `main`) · Depends on: — · Estimate: 90m-4h

## Goal

Verifier і reviewer, які працюють із `bypassPermissions`, не можуть звертатися до HTTP API демона: їхній `--disallowedTools` містить патерни для `curl`/`wget`/`http` на адресу `127.0.0.1:<port>` і `localhost:<port>`, а промпт прямо забороняє це. Порт береться з конфігурації демона.

## Files to Create / Files to Modify

- `internal/verify/runner.go`: `func DaemonDenyPatterns(port int) []string`; `ToolDenyArgs` лишається, а спавн verifier (`internal/verify/service.go`) і reviewer (`internal/phaserun/review.go`) додають ці патерни до `extra`. Підтвердити синтаксис патернів `Bash(curl:*127.0.0.1:7777*)` за документацією Claude Code (`--disallowedTools`, permission rule syntax) і зафіксувати джерело в коментарі.
- Промпти verifier/reviewer: одне речення «не звертайся до API демона на :<port>».
- `internal/verify/runner_test.go`: тест пінить argv з портом 7777 і 8080; `service_test.go`/`review_test.go`: спавн містить патерни.

## Implementation Details

1. Порт: `verify.Config` отримує `DaemonPort int` (типово 7777), заповнюється з того самого джерела, що `SWARMERY_PORT` у `cmd/swarmery/main.go`.
2. Патерни для обох хостів і трьох клієнтів; `nc`/`telnet` не додавати (поза обсягом).
3. Жодних змін у мережевих налаштуваннях ОС.

## Copy-paste Agent Prompt

```
Repo /Volumes/Work/swarmery, module tools/swarmery. Create branch feat/phaserun-followups-2 from origin/main (git fetch first). Read first: internal/verify/runner.go (permEnv, readOnlyTools, ToolDenyArgs, ClaudeRunner), internal/verify/service.go (where runs are spawned), internal/phaserun/review.go (reviewer spawn, ExtraArgs), cmd/swarmery/main.go (how SWARMERY_PORT reaches the services), the Claude Code docs on --disallowedTools / permission rule patterns (WebFetch https://docs.claude.com/en/docs/claude-code/settings or the CLI's --help). Then this phase doc's Implementation Details.
Tasks: (1) DaemonDenyPatterns(port) + Config.DaemonPort; (2) apply in verifier and reviewer spawns; (3) prompt sentence; (4) tests pinning argv; (5) go test ./internal/verify ./internal/phaserun, make test.
Verify (file-backed, from tools/swarmery): go test ./internal/... -count=1 (the packages you touched, then all); make test; bash /Volumes/Work/swarmery/scripts/scan-flavor.sh.
TICK CONTRACT: the platform renders this doc's status and checkboxes live. At phase start flip Status: to In progress. The moment a task's verification passes, edit THIS phase doc at the path the execution contract gave you and flip every Acceptance Criteria checkbox that task satisfies, immediately, never batched. Before your first edit add a kind: posterior forecast block under ## Forecast. When the LAST checkbox is ticked fill ## Completion Report (what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper; ≤50 lines).
Report back: files touched, test names, verification output.
```

## Dependencies

None.

## Acceptance Criteria

- [x] `go test ./internal/verify/ -run 'ToolDeny|DaemonDeny' -count=1` зелений і пінить `--disallowedTools` з патернами для 127.0.0.1 і localhost на порт із конфігурації (SC-3).
- [x] `go test ./internal/phaserun/ -run Review -count=1` зелений: reviewer-спавн містить ті самі патерни (SC-3).
- [x] `make test` зелений (SC-5).

## Notes

- Executor ticks only the lent copy of this doc inside its root; the controller carries the ticks over.

## Forecast

```yaml
kind: prior
written_at: 2026-10-10T09:30:00Z
areas: ["internal/verify", "internal/phaserun"]
files: ["internal/verify/runner.go", "internal/verify/service.go", "internal/phaserun/review.go", "internal/verify/runner_test.go"]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["disallowedTools pattern syntax for Bash argument globs differs from the assumption", "reviewer and verifier build their argv in different places"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-10T13:58:00Z
areas: ["internal/verify", "internal/phaserun", "cmd/swarmery"]
files: ["internal/verify/runner.go", "internal/verify/config.go", "internal/verify/prompt.go", "internal/verify/service.go", "internal/phaserun/review.go", "internal/phaserun/plan_review.go", "internal/phaserun/service.go", "cmd/swarmery/main.go", "internal/verify/runner_test.go", "internal/verify/prompt_test.go", "internal/verify/service_test.go", "internal/phaserun/review_test.go", "internal/phaserun/plan_review_test.go"]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["the plan's assumed pattern Bash(curl:*127.0.0.1:7777*) is wrong — the docs say :* is recognised only at the END of a rule, mid-pattern the colon is literal; the space form Bash(curl *127.0.0.1:7777*) is used instead", "a third spawn site exists — plan_review.go (plan branch review) shares reviewDeniedTools and must get the same patterns", "two existing tests pin the reviewer's exact deny list and must move with it", "BuildPrompt's public signature must stay; the port needs a variant"]
confidence: 0.8
```

## Completion Report

**Shipped.** Verifier, phase reviewer and plan branch reviewer spawns now deny `curl`/`wget`/`http` to the daemon's own API on `127.0.0.1:<port>` and `localhost:<port>`, and each prompt carries one sentence forbidding any client from calling it. The port comes from the real `serve --port` (default `SWARMERY_PORT`, else 7777).
- `internal/verify/runner.go`: `DaemonDenyPatterns(port)` → `Bash(<client> *<host>:<port>*)` × 6; the comment cites code.claude.com/docs/en/permissions (wildcards, compound commands, rule limits) and /permission-modes ("deny rules block in every mode, including bypassPermissions"). `ToolDenyArgs` is unchanged.
- `internal/verify/config.go`: `Config.DaemonPort` + `DefaultDaemonPort = 7777` (ConfigFromEnv default; `NewService` normalises 0).
- `internal/verify/prompt.go`: `DaemonAPINotice(port)`, a rule line in the template; `BuildPrompt` keeps its signature (default port), and `BuildPromptForPort` is the service's call.
- `internal/verify/service.go`: `RunSpec.DisallowedTools = DaemonDenyPatterns(Cfg.DaemonPort)`; the verdict-retry resume copies the spec, so it inherits the patterns.
- `internal/phaserun/{service,review,plan_review}.go`: `Service.DaemonPort`, `reviewDenials()` = Bash + patterns, `reviewerPreamble(port)` shared by both reviewer prompts.
- `cmd/swarmery/main.go`: `verifierCfg.DaemonPort = *port`; `phaserunSvc.DaemonPort = verifierCfg.DaemonPort`.

**Commits:** `1d01f082` feat(swarmery): deny the verifier curl/wget/http to the daemon's own API · `e81cc22e` feat(swarmery): deny phase and plan reviewers the daemon's own API (13 files, +298/−22).

**Tests:** `TestDaemonDenyPatterns` (7777, 8080, 0→default), `TestToolDenyArgsDaemonDeny` (full flag for verifier:7777 and reviewer:8080), `TestClaudeRunnerDaemonDenyIsOneArgvElement` (real spawn: the list arrives as ONE argv element despite spaces), `TestVerifyDaemonDeny_FromConfig` (port 8080 from Config on the run + verdict resume; prompt names it), `TestBuildPrompt_DaemonAPIRule`; updated `TestReviewSpawnArgsDenyEditToolsAndBash` (real spawn, port 8080), `TestReviewFailStartsExactlyOneFixRerun`, `TestPlanReviewFiresOnceWhenTheLastPhaseCompletes`.

**Verification (from tools/swarmery):**
- `go test ./internal/verify/ -run 'ToolDeny|DaemonDeny' -count=1` → ok (5 tests PASS); full `./internal/verify` → ok.
- `go test ./internal/phaserun/ -run Review -count=1` → ok.
- `make test`, first run → exit 2: 9 failures in api, dispatch, phaserun, runcore and toolproc, none caused by this diff. 6 model/effort tests (phaserun `TestStart_*Model*`/`*Effort`, api `TestPhaseRun_OptionalBody_StartsRunAsBefore`) fail because this executor inherits the daemon's `SWARMERY_ROUTE_PHASERUN=active` + `SWARMERY_ROUTE_POLICY`; with those unset they pass. `runcore TestStart_KillsDescendantTree`, `toolproc TestProcessExitBecomesFailed` and `dispatch TestRunPlaybook_ResolvesTheProjectsAccountAndEstate` pass when rerun alone (load-flaky). `go list -test -deps` confirms dispatch/runcore/toolproc do not import verify, phaserun or cmd/swarmery.
- `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY make test` → **exit 0, 106/106 packages ok**.
- `bash scripts/scan-flavor.sh` → `✓ clean`. `go vet` clean (part of make test).

**Deviations.** (1) The plan's pattern `Bash(curl:*127.0.0.1:7777*)` is wrong: the docs say `:*` is only recognised at the END of a rule, and mid-rule the colon is literal, so that pattern matches nothing. I used `Bash(curl *127.0.0.1:7777*)`. (2) A third spawn site, `plan_review.go` (plan branch review), shares `reviewDeniedTools`, so it got the same patterns and prompt sentence. (3) Branch: committed on the worktree's `swarm/phase-36857` per the execution contract, not on a new `feat/phaserun-followups-2`.

**Where reality diverged.** The prior's top risk materialised: the pattern syntax differed from the assumption. Size and duration stayed in band. There were three spawn sites, not two, and `make test` needed env triage that the forecast did not see.

**Blocked calls:** none. **Delegation cost:** none (no subagents). **What would have made this cheaper:** a phase runner that does not leak the daemon's `SWARMERY_ROUTE_*` env into executors, or tests that clear routing knobs (they already clear the permission knobs); this cost one full extra `make test` run (~9 min).

**Found (not fixed, out of scope).** Bash rules don't match `/usr/bin/curl`, `sh -c '…'`, HTTPie's `http :7777` shorthand, `[::1]`/`0.0.0.0`, or python/node clients; the prompt sentence is the only guard there. With Bash already denied whole, the reviewer patterns are defence in depth. `gofmt -l` flags three untouched files: `internal/phaserun/{doc_model,effort,service}_test.go`.
