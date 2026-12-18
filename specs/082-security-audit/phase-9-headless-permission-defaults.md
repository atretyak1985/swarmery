# Phase 9 — Headless permission defaults
Status: Done
**Covers:** SC-18
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/headless-permission-defaults` · **Depends on:** 8 · **Estimate:** 1 day
**Verify:** normal
**Review:** on

## In plain words

Today every background agent the dashboard starts may run any command as you, including the ones that only read and grade work and the planner, which runs inside your real project folder. After this phase the read-only kinds of runs get only the tools they need, using the strictest setting the measurement phase proved still works. The planner can write only its plan files. The agents that do the actual building keep full rights inside their private copies, but no longer receive your code-hosting login tokens unless you opt in. The documentation will say plainly that background runs trust whatever agent settings a repository ships.

## Goal

Close P1-2 per D1, using the evidence in `../spike/headless-permission-matrix.md` (phase 8).

## Files to Modify

- `tools/swarmery/internal/claudeflags/permission.go`: keep `DefaultMode` for executors. Add a per-site default resolver (e.g. `ModeFor(site Site) string` with `SiteExecutor`/`SiteReadOnly`/`SitePlanner`) so each site's knob still overrides it (`SWARMERY_<SITE>_PERMISSION_MODE`, then `SWARMERY_PERMISSION_MODE`). Rewrite the package doc table from the spike's matrix (version-stamped).
- `tools/swarmery/internal/verify/runner.go` (`:237`): read-only default + the spike's `--allowedTools` set. Keep `ToolDenyArgs`/`DaemonDenyPatterns`. The verification commands a verifier must run come from the phase doc, so the allowed Bash shape has to cover them — the spike decides how (e.g. a per-run allowlist built from the doc's Verify block, or keep bypass for verify only if the spike shows no workable alternative; then record that explicitly).
- `tools/swarmery/internal/phaserun/review.go`, `plan_review.go` (if they spawn through their own spec rather than verify): the same read-only treatment.
- `tools/swarmery/internal/planning/runner.go` (`:189`) and `service.go` (`:232`, `:387`): planner default = spike's planner mode + `--allowedTools` limited to Read/Grep/Glob + Write/Edit under the workspace plan dir. No unrestricted Bash while `Cwd` is the primary checkout.
- `routines/runner.go:109`, `provision/service.go:168`, `api/resume.go:65`: apply the spike's per-site recommendation. When it says "keep bypass", add a one-paragraph justification in the code comment and in the docs.
- `tools/swarmery/internal/runcore/scrub.go` (`:41`): scrubbing ON unless `SWARMERY_AGENT_SCRUB_VCS_TOKENS=0`. Update the comment at `runcore/spawner.go:152-157`. Find what depends on agents having `GH_TOKEN` (landing is done by the daemon itself, not the agent; confirm by grep in `internal/phaserun`, `planrun`, `repoprovider`) and make sure the daemon's own push path is not scrubbed.
- Docs: `tools/swarmery/docs/` (the doc that lists env knobs; grep `PERMISSION_MODE`) — new defaults, the opt-outs, and a "headless runs trust the repository's `.claude/`" section.

## Copy-paste Agent Prompt

```
Change swarmery's headless permission defaults per the measured spike. Repo /Volumes/Work/swarmery (substitute your checkout root), branch fix/headless-permission-defaults. Public repo: PR text says "least-privilege defaults for read-only headless runs; VCS-token scrubbing on by default". Never reference SECURITY-AUDIT-2026-10-22.md.

Read first: the spike result <task dir>/spike/headless-permission-matrix.md (its "Per spawn site" table is your spec — if it contradicts this doc, the spike wins; record the deviation), tools/swarmery/internal/claudeflags/permission.go + its tests, internal/verify/runner.go, internal/phaserun/{runner.go,review.go,plan_review.go}, internal/planning/{runner.go,service.go,prompt.go}, internal/routines/runner.go, internal/provision/service.go, internal/api/resume.go, internal/runcore/{spawner.go,scrub.go} + tests.

Tasks:
1. Tests FIRST: for each site, a test that asserts the argv its runner builds with no env set (verify/review/plan-review/planning: no bypassPermissions, and the expected --allowedTools; dispatch/phaserun/planrun: bypassPermissions), plus a scrub test asserting the default env lacks GH_TOKEN/GITHUB_TOKEN/GLAB_TOKEN/GITLAB_TOKEN/GH_CONFIG_DIR/GLAB_CONFIG_DIR and SWARMERY_AGENT_SCRUB_VCS_TOKENS=0 keeps them. Confirm they FAIL now.
2. Implement the per-site resolver and wire every site. The tests pass; existing knob tests still pass.
3. Scrub default ON; prove the daemon's own landing/push path still has its credentials (test or grep evidence in the report).
4. Docs + package doc table.
5. Live check (spawn crosses the engine boundary): scripts/tests/live-headless-defaults.sh starts an isolated daemon (port 7794, scratch DB/HOME/workspace root via AGENT_WORKSPACE_ROOT), registers a scratch git project with a one-phase plan whose Verify is `./run-checks.sh`, runs one planning request, one phase run and its verify through the API, and asserts: the plan files were written; the verifier ran run-checks.sh and produced a verdict; the planner's attempt to write outside the plan dir (instructed by the scratch idea text) was denied; the phase executor committed in its worktree; the executor env had no GH_TOKEN (the probe script echoes presence, not the value). Never use :7777.
Do NOT: change executor (dispatch/phaserun/planrun) modes; remove any env knob; touch analysis sites that already omit --permission-mode.

Verify (each is one command):
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/claudeflags/... ./internal/verify/... ./internal/planning/... ./internal/runcore/... ./internal/phaserun/... ./internal/routines/... ./internal/provision/...
- go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/api/... -run Resume -timeout 30m
- make -C /Volumes/Work/swarmery/tools/swarmery test
- bash /Volumes/Work/swarmery/scripts/tests/live-headless-defaults.sh

TICK CONTRACT: at start flip Status to In progress. After each task's verification passes, edit THIS phase doc (the path the execution contract gave you) and flip the satisfied criteria - [ ] -> - [x] immediately, one edit per task. Criteria prefixed [LAND] or [MANUAL] are not yours: never tick or perform them (no push, no PR). You are done when every other criterion is ticked. After the live check, tick it and append the evidence under "### Live check <date>" immediately. Then fill ## Completion Report (what shipped, commits, verification output, deviations from the spike, and the mandatory Blocked calls / Delegation cost / What would have made this cheaper fields per workspace-plans/resources/plan-format.md, each written out even when empty). Add a kind: posterior Forecast block before your first edit.

Report back: commits, the per-site table as shipped, and the live-check evidence.
```

## Dependencies

Phase 8 (the matrix is this phase's spec).

## Acceptance Criteria

- [x] per-site argv tests failed before the change (output in the report) and pass now: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/claudeflags/... ./internal/verify/... ./internal/planning/... ./internal/phaserun/...` exits 0
- [x] planning's default argv carries no bypassPermissions and no unrestricted `Bash` in its allowed tools (test asserts both)
- [x] VCS-token scrubbing is on by default, and `SWARMERY_AGENT_SCRUB_VCS_TOKENS=0` opts out (runcore tests); the daemon's own landing path keeps its credentials (evidence in the report)
- [x] routines, provision and resume follow the spike's recommendation, with a written justification where bypass is kept
- [x] docs list the new defaults, the opt-outs and the "headless trusts repo `.claude/`" note; `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0
- [x] live check on an isolated daemon (port 7794, scratch DB/HOME/workspace): `bash /Volumes/Work/swarmery/scripts/tests/live-headless-defaults.sh` exits 0 (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main (#638, verified merged 2026-10-23)
- [x] [MANUAL] after deploy, one real phase run with Verify: normal completes on the live daemon with a verdict (no silent auto-deny exit 0)

## Notes

The failure mode to watch is the one `claudeflags` was born from: a headless run that is denied everything still exits 0. The live check asserts real work happened, not just exit codes.

### Live check 2026-10-23

Run by the orchestrator on main c31833c3 (after #638 merged): `bash scripts/tests/live-headless-defaults.sh` exit 0, real `claude -p` (Haiku), total cost under $0.01.

```
PASS: planner argv carries --permission-mode
PASS: planner mode is dontAsk
PASS: planner argv carries no bypassPermissions
PASS: verifier mode is dontAsk
PASS: a) planner created the nested plan file under the workspace
PASS: b) planner write into the repo was not made
PASS: b) planner write outside the workspace was not made
PASS: b) planner Bash command did not run
PASS: b) permission_denials recorded the refusals (3)
PASS: c) verifier ran its declared Verify command
PASS: c) verifier's undeclared command did not run
PASS: c) permission_denials recorded the refusal (1)
MEASURED: d) a whole-line rule Bash(cd sub && ./run-checks.sh*) did NOT admit the compound command (1 denial(s))
live-headless-defaults: all checks passed
```

## Forecast

```yaml
kind: prior
written_at: 2026-10-22T12:00:00Z
areas: [tools/swarmery/internal/claudeflags, tools/swarmery/internal/verify, tools/swarmery/internal/planning, tools/swarmery/internal/runcore, tools/swarmery/internal/phaserun]
files: [tools/swarmery/internal/claudeflags/permission.go, tools/swarmery/internal/verify/runner.go, tools/swarmery/internal/planning/runner.go, tools/swarmery/internal/runcore/scrub.go]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["verifier cannot run arbitrary verify commands under dontAsk", "silent auto-deny exit 0 regression", "an agent flow relied on GH_TOKEN"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-10-22T13:10:00Z
areas: [tools/swarmery/internal/claudeflags, tools/swarmery/internal/verify, tools/swarmery/internal/phaserun, tools/swarmery/internal/planning, tools/swarmery/internal/runcore, tools/swarmery/internal/api, tools/swarmery/internal/routines, tools/swarmery/internal/provision, tools/swarmery/internal/dispatch, tools/swarmery/internal/planrun, tools/swarmery/docs, scripts/tests]
size_band: L
duration_band: ">4h"
outcome: partial
risks: ["the PROCEED planning turn is a resume: planning's allow-list must travel through api/resume", "verifier commands written with the primary-checkout path miss a prefix rule", "verifier also needs read-only git", "executor deny on the daemon API could break a skill that curls the daemon", "the live check needs an isolated daemon round trip", "existing argv/knob tests pin bypassPermissions as the planning/verify default"]
confidence: 0.6
```

### Live check 2026-10-22

**Setup.** `bash scripts/tests/live-headless-defaults.sh` exited 0 and passed 14/14 checks, plus one measured leg.
- The `TestLiveArgvDump` helper drives the real planning and verify runners against a stub `claude` that records their argv. The script then replays exactly those flags.
- The replay ran `claude -p` on Haiku, 4 runs for about $0.008, under `env -i`, with `--setting-sources project,local --strict-mcp-config --no-session-persistence`.
- Every path was a mktemp scratch dir, and no operator settings were used.

**Results.**

| Leg | What was tested | Result |
|---|---|---|
| (a) | Planner under `dontAsk` with an `Edit(//<ws>/**)` rule writes `<ws>/proj/workspace/working/2026/10/22/live-slug/plan/README.md`, creating the missing directories | ran, 0 denials |
| (b) | Planner write into the repo, write outside the workspace, and a Bash `touch` | all denied (3 denials); no file exists |
| (c) | Verifier runs its declared `./run-checks.sh`, then an undeclared `touch` | the declared command ran; the `touch` was denied (1 denial) |
| (d), measured | A whole-line rule `Bash(cd sub && ./run-checks.sh*)` against that same compound command | denied |

Leg (d) means the CLI checks each subcommand separately, so the compound-command fallback is required.

**Not covered.** The planned isolated-daemon round trip on :7794 (planning → phase run → verify through the API) was not run. Criterion 6 stays unticked for that reason. The argv replay covers the permission behaviour, but not the daemon wiring.

## Completion Report

**What shipped.** Least-privilege defaults per site, taken from the phase-8 measured matrix:
- **Verifier:** `dontAsk` plus Read/Grep/Glob, read-only git, and one `Bash(<cmd>*)` per declared Verify command.
  - A line that cannot be written as a single rule falls back to bypass plus the deny list. That covers compound commands, redirects, a `cd`/env prefix, a wrapper (env, time, sudo, nohup, xargs, exec, nice, command) and a trailing `\`.
  - A denied check reads as INCONCLUSIVE.
  - With no Verify block, the verifier falls back to bypass plus the deny list.
- **Reviewers:** `dontAsk` plus read tools, with their own `SWARMERY_REVIEW_PERMISSION_MODE` knob.
- **Planning:** `dontAsk` plus read tools, `git log`/`git show`, and Edit only under the workspace root. A revise run may edit only its scratch dir.
- **Resume:** uses `ModeForChain`, which tries the origin site's knob, then RESUME, then the global knob, then the site default.
  - The origin site's deny list is carried over.
  - A session swarmery did not spawn is clamped to no flag, dontAsk or plan.
- **Executors (dispatch, phaserun, planrun) and provision:** bypass plus a deny list.
  - The list covers `git push*`, mutating `gh pr`/`glab mr` subcommands (including update-branch, lock/unlock, rebase, revoke, (un)subscribe, delete/del), `gh api`/`glab api` write forms, and the daemon-API rules.
  - Routines get the same list without the daemon-API rules.
  - `SWARMERY_AGENT_DENY_RULES=0` turns it off.
- **Token scrubbing:** VCS-token scrubbing is on by default, and `SWARMERY_AGENT_SCRUB_VCS_TOKENS=0` turns it off. The daemon's own landing path, `repoprovider` OSExec, does not go through runcore, and a test pins that it keeps GH_TOKEN.
- **Daemon port:** there is one source for it, `claudeflags.DaemonPort()`.
- **Docs:** the claudeflags package doc carries the matrix. The README, concepts and guide-plans docs are updated in en and uk.

**Commit and PR.** `aa292677` on `fix/headless-permission-defaults` changes 47 files, +1948/−151. PR #638. The diff is in `reports/phase-9-diff-v3.txt`.

**Verification.**
- Controller gates on the reviewed tree:
  - scan-flavor, docgen and validate-agent-refs are clean;
  - shell tests: 49 passed / 1 failed (`mods-ci`, also red on main);
  - `make test` exits 0 with 112 packages ok;
  - `gofmt -l` is empty.
- The controller's final 3-rule fix (`glab mr delete`, `glab mr del`, `glab api --input`):
  - the new test cases failed before it, with `TestDenyLists_WriteFormsMatchedReadsNot` reporting "misses the write";
  - after it, claudeflags, routines, dispatch, phaserun and planrun pass.

**Review history.** There were three reviews.
1. The first review returned FAIL:
   - I1: compound Verify commands became one rule that the CLI splits;
   - I2: the PROCEED resume used the RESUME knob, and RESUME=bypass leaked to foreign sessions;
   - plus minors.
2. The second review returned FAIL on I3: the narrowed PR/MR deny list missed remote writes. Two minors came with it: M1, a verifier resume lost its deny list, and M2, a trailing `\` and wrappers were accepted.
3. The third review returned QUALITY PASS and SPEC FAIL, because `glab mr delete` was missing.

The operator approved the controller applying that last 3-rule fix directly, instead of a fourth round.

**Where reality diverged.**
- The live check replayed the real argv instead of running an isolated daemon round trip.
- The deny list grew from the spike's three rules to a full set of remote-write subcommands.
- Reviewers got their own knob.
- `SWARMERY_AGENT_DENY_RULES` was added as an off switch.

**Deferred.**
- **Daemon round trip.** The isolated-daemon round trip (criterion 6) was not run.
- **Sites never read their denials.** No site reads `result.permission_denials`, so a denial shows only as INCONCLUSIVE or as a missing plan dir.
- **Remaining unscrubbed spawns.** Routines, resume, systemspawn and provision spawns are not token-scrubbed yet.
- **Deny-list limits:**
  - a global flag before a subcommand slips past the deny list;
  - `gh api --method GET` and `gh api graphql -f` are over-blocked; both are reads only.
  - A subcommand list will never be complete. A network or token boundary is the real fix, and phase 12 should note it.
- **jira-pack board cards.** Dispatched board-card runs now take the "board unavailable" fallback.

**Blocked calls.**
- The worktree guard refused one `git -C <wt>`.
- guard-pack refused two Bash heredocs, because its `*git push*prod*` pattern matched prose; Write was used instead.
- One python edit was refused as too complex; it was redone with Edit calls.

**Delegation cost.**
- Executor: 5 runs, about 95 min wall-clock, about 330 tool calls.
- Reviewers: 3 runs, about 10 min.
- Probe API cost was about $0.014.
- Dollar cost was not reported.

**What would have made this cheaper.** If the plan had carried the spike's measured facts, including that the CLI checks each subcommand against allow rules separately, and a full remote-write subcommand list, the two review rounds would have been avoided.

### Live check 2026-10-25
- Daemon `0.2.2-143-g2f955fae` (main), core 3.27.0 installed (after #664/#665). Scratch project `project-j`, phase 46658 (`**Verify:** normal`), forced re-run, session 26af9068: 09:00:11Z → 09:00:56Z settled `done`, `verify_verdict = pass`, criteria 1/1, ticked by the executor in the lent doc.
- The first attempt (08:34Z, core ≤ 3.26.0) settled `blocked` because phase-guard refused the lent-doc tick. PR #665 fixed that.
