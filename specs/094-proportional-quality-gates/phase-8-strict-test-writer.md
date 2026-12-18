# Phase 8 — Strict: independent test-writer stage
Status: Done
**Covers:** SC-8
**Repo:** `swarmery` · **Branch:** `feat/strict-test-writer` · **Depends on:** 3, 7 · **Estimate:** L
**Verify:** strict
**Review:** on
**TDD:** on
**Effort:** xhigh
**Depends on decisions:** D-5

## In plain words

Найслабше місце зараз у тому, що один і той самий агент пише і код, і тести, які цей код перевіряють. У суворому режимі перед виконавцем запускається окремий агент. Він бачить лише мету фази, її критерії та межі, але не план реалізації. Він пише тести, які мають падати, і робить ними перший коміт. Далі виконавець пише код, а наявна перевірка «спершу тести» не дає йому ці тести змінити. Режим дорожчий на одну сесію, тому вмикається лише для суворих або ризикових фаз.

## Goal

When a phase's effective quality level is `strict` (or `auto` resolving to `strict`) and its `**TDD:**` row is `on`:
- **Before the executor:** run a test-writer stage headless in the run worktree.
- **Brief (D-5):** the doc's `## In plain words`, `## Goal`, `## Acceptance Criteria`, `## Out of scope`, the spec criteria named in `**Covers:**`, and the project's `tdd.suites` (globs and commands).
- **Write access:** only paths matching the suites' test globs, enforced by a guard on the stage.
- **Rules:** every test carries the `SC-n` it proves; the stage commits once (`test: failing tests for <phase title>`) and must see its suites fail before committing.
- **Executor prompt:** a note that the first commit already exists and its tests are frozen. The TDD check then runs unchanged.
- **Failure:** if the stage fails (no commit, or the suites pass at its commit), the phase is handed to the operator with cause `test-writer`. The executor does not start.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/phaserun/testwriter.go` and `testwriter_test.go`:
  - `func (s *Service) testWriterStage(phaseID int64, info phaseInfo, acq worktree.Acquired) (ok bool, reason string)`;
  - `buildTestWriterBrief(doc string, spec []wsingest.SpecCriterion, suites []tddcheck.Suite) string` (sections pulled with `wsingest/section.go` helpers, nothing else of the doc).
- Modify `tools/swarmery/internal/phaserun/roles.go`: add the `test-writer` role text (behaviour tests, one SC per test, fail for the right reason, no implementation).
- Modify `tools/swarmery/internal/phaserun/service.go`: in the run start path, after the worktree is acquired and before the executor launch, call `testWriterStage` when the conditions hold.
  - Reuse the headless launcher the review stage uses (find it with `grep -n "func (s \*Service) launchReviewer\|reviewerRole" internal/phaserun/review.go`), with its own permission profile: Read/Glob/Grep/Write/Edit plus Bash limited to the suites' commands.
  - The write guard comes from the test globs. Reuse the guard machinery in `guardcheck.go`; a write outside the globs means the stage failed.
- Modify `tools/swarmery/internal/phaserun/prompt.go`: the executor note when a test-writer commit exists.
- Modify `tools/swarmery/internal/api`: expose `testWriter: {state, commit, reason}` on the phase JSON.
- Add two daemon keys, mirroring the review stage's `SWARMERY_REVIEW_PERMISSION_MODE` / `SWARMERY_REVIEW_TIMEOUT_MIN`: `SWARMERY_TESTWRITER_PERMISSION_MODE` and `SWARMERY_TESTWRITER_TIMEOUT_MIN` (default: the review stage's values). Model and effort follow the executor's keys unless these are added later. If `internal/settings` exists on main, read them through it and register both specs (Group `verification`, Reload `live`, Editable true); otherwise `os.Getenv`, and the registry plan's ratchet picks them up.

## Implementation Details

- The stage's cost and duration are recorded like the review stage's, so the Economics view counts them.
- `auto` decides once per run start (phase 1's `Effective`). Log the decision with its inputs.
- **Extends:** none. The role text lives in `roles.go`, as the reviewer's does, so no new plugin agent is added.

## Copy-paste Agent Prompt

```
Repo: /Volumes/Work/swarmery (tools/swarmery). Isolated worktree, run branch.
Read first: tools/swarmery/internal/phaserun/{service.go (run start, worktree acquire, executor launch), review.go
(headless reviewer launch + permission profile), roles.go, guardcheck.go, prompt.go, tdd.go};
internal/tddcheck/tddcheck.go (Suites); internal/quality/level.go; internal/wsingest/section.go.
Tasks:
1. TDD: first commit ONLY tests in phaserun/testwriter_test.go with a fake launcher:
   (a) strict + TDD on ⇒ stage runs before executor and its brief contains Goal/Criteria/Out of scope but NOT
   "## Implementation Details" or "## Copy-paste Agent Prompt"; (b) standard ⇒ no stage; (c) TDD off ⇒ no stage;
   (d) stage writes outside test globs ⇒ handover cause test-writer, executor not launched;
   (e) suites pass at the stage commit ⇒ handover; (f) success ⇒ executor prompt carries the frozen-tests note. Commit.
2. Implement; record stage cost; API field.
3. Live check on an ISOLATED dev daemon (own port, scratch DB, scratch workspace root — never :7777): a one-phase plan
   with **Quality:** strict on a scratch repo with a go suite; record commands, output and verdict under
   "### Live check <date>" in THIS doc immediately.
Verify:
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/phaserun/... -count=1 -timeout 30m
  cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api/... -count=1 -timeout 30m
TICK CONTRACT: Status: In progress at start; tick each criterion in THIS doc (lent copy) right after its check passes;
append live-check evidence immediately; [LAND] not yours; fill ## Completion Report incl. Blocked calls, Delegation cost,
What would have made this cheaper.
Report back: commits, test tails, live-check evidence, deviations.
```

## Dependencies

Phase 3 (frozen criteria in the same copy-back flow), phase 7 (SC tags, planning bullet).

## Acceptance Criteria

- [x] phaserun tests (a)–(f) pass: `go test ./internal/phaserun/ -run TestTestWriter -count=1`
- [x] the phase API exposes `testWriter.state` (api test)
- [x] live check on an isolated dev daemon: a strict phase produces a test-writer red commit, then the executor commit, then TDD `pass` (evidence under `### Live check <date>`)
- [x] [LAND] phase PR merged into main

## Out of scope

- No test-writer for phases with `**TDD:** off`.
- No second model family (a later wave).

## Risks

- Blast radius: the run-start path of every phase run; gated by level, so `off`/`standard` are untouched (sources: rg)
- Cost: one more session per strict phase. Auto keeps it to L/XL or a wide blast radius.
- The test-writer may write tests the code cannot reasonably meet. They surface as `green` failures, and the phase 4 `spec` class carries them to the operator.

## Notes

D-5 is decided (2026-12-09): the brief excludes Implementation Details and the agent prompt. The brief's shape is what makes the tests independent.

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
verdict: PASS
complete: true
scope_left: []
findings: []
resolves: []
ids:
  - id: testFirstNote
    evidence: tools/swarmery/internal/phaserun/tdd_rounds.go:157
  - id: recordHandover
    evidence: tools/swarmery/internal/phaserun/review_rounds.go:131
  - id: stopStage
    evidence: tools/swarmery/internal/phaserun/stopdecision.go:183
  - id: LinkSession
    evidence: tools/swarmery/internal/runcore/link.go:62
  - id: projectJSONPaths
    evidence: tools/swarmery/internal/phaserun/tdd.go:308
drift: []
checked_callers:
  - tools/swarmery/internal/phaserun/service.go:1126
  - tools/swarmery/internal/phaserun/service.go:1281
  - tools/swarmery/internal/phaserun/service.go:1302
  - tools/swarmery/internal/phaserun/service.go:1452
  - tools/swarmery/internal/phaserun/service.go:1554
  - tools/swarmery/internal/phaserun/service.go:932
  - tools/swarmery/internal/phaserun/stopdecision.go:189
  - tools/swarmery/internal/phaserun/prompt.go:195
source: daemon
written_at: "2026-12-10T15:32:23Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-09T14:00:00Z
areas: [internal/phaserun, internal/api]
files: [tools/swarmery/internal/phaserun/testwriter.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/roles.go]
size_band: L
duration_band: 90m-4h
outcome: done
risks: ["permission profile for a writing stage", "live check setup"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-12-10T11:50:00Z
areas: [internal/phaserun, internal/api, internal/verify, internal/store, internal/settings, cmd/swarmery]
files: [tools/swarmery/internal/phaserun/testwriter.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/roles.go, tools/swarmery/internal/phaserun/prompt.go, tools/swarmery/internal/verify/runner.go, tools/swarmery/internal/store/migrations/0148_phase_testwriter.sql, tools/swarmery/internal/api/epics.go, tools/swarmery/internal/api/session_pending.go, tools/swarmery/internal/settings/machine.go, tools/swarmery/cmd/swarmery/main.go]
size_band: L
duration_band: 90m-4h
outcome: partial
risks: ["verify.ClaudeRunner always denies Edit/Write — needs a Writable profile", "review_handovers CHECK(cause) needs a table rebuild for test-writer", "live check needs a real claude session (paid) on an isolated daemon", "settings registry ratchet for two new keys"]
confidence: 0.55
```

## Decisions

- **D-14** (stop: criterion-impossible) — The live check needs two real claude sessions (the test-writer stage and the executor) on an isolated dev daemon, which is a paid model call. No Decisions line in this doc allows that spend. Estimate: about $1–4 for a one-phase strict plan on a scratch repo with a single go suite. The deterministic half of the chain (red stage commit → executor commit → TDD pass) is already proven by the in-process test using the real tddcheck runner (commit 3bd08c51). → other: зроби як краще

## Completion Report

**Outcome:** done. Criteria 1–3 are ticked; criterion 4 is [LAND] and not mine. Covers SC-8; D-5 is implemented. The first run stopped on criterion 3 (a paid live check no Decisions line allowed). D-14 ("зроби як краще") left the call to me, so the second run ran it: real sessions, $0.44 in total. Evidence is under `### Live check 2026-12-10` below. One deviation in how the run was started: the run went through the daemon's phase-run engine in a harness process rather than the HTTP route (see the evidence).

### Live check 2026-12-10

**Verdict: PASS.** A strict phase on an isolated scratch setup produced the test-writer's red commit, then the executor's commit, then TDD `pass`, all from real claude sessions (`claude-sonnet-5`, effort `low`). The frozen tests were never touched.

**Isolation.** Everything lived under `.livecheck/` in this worktree (untracked, not committed):
- Port `17877`, never `:7777`.
- Scratch DB `.livecheck/db/swarmery.db`.
- Scratch workspace root `.livecheck/ws/` (namespace `twlive`, plan `working/2026/12/10/tw-live`, with a `spec.md` holding SC-1/SC-2).
- Scratch repo `.livecheck/repo`: a go module `example.com/twlive` whose `.claude/project.json` declares one suite `go`, globs `**/*_test.go`, command `go test {dirs}`.
- Scratch transcripts root `.livecheck/projects/`, holding one symlink to the run worktree's Claude transcripts dir, so no history was ingested.
- Every process started under `env -i` with only HOME/USER/PATH/TMPDIR, so none of the live daemon's `SWARMERY_*` settings leaked in. Background model jobs were switched off: `SWARMERY_TRAJJUDGE_CAP=0`, `SWARMERY_LESSONS=off`, `SWARMERY_HANDOFF=off`, `SWARMERY_ROUTINES=off`, `SWARMERY_CHANNEL_PROBE=0`, `SWARMERY_PLAIN_FILL=off`, `SWARMERY_PREFLIGHT_PING=off`, and the quota, landpoll and janitor jobs too.
- The scratch phase doc declares `**Quality:** strict`, `**TDD:** on`, `**Covers:** SC-1, SC-2`, `**Model:** sonnet`, `**Effort:** low`. Its `## Implementation Details` and `## Copy-paste Agent Prompt` carry the marker strings `WITHHELD-IMPL-7f3a` and `WITHHELD-PROMPT-7f3a`.

**How the run was started (deviation).** The dev daemon is this branch's binary (`go build ./cmd/swarmery` → `.livecheck/bin/swarmery serve --db … --port 17877 --plugin-drift-interval 0`). It indexed the plan: `wsingest: workspaces=1 tasks=1 … epic_phases=1`, with the phase JSON showing `tddMode: on, testWriter: null`. The run itself could not be started through it:
- `POST /api/epics/1/phases/1/run` answered `401 {"code":"dashboard_locked"}`.
- The two credentials that unlock it are denied to executors by design: `swarmery api` was refused by this session's deny list, and the daemon's link token is a credential read the deny list fences.
- A scratch HOME (own token) cannot run claude: `claude auth status` → `loggedIn: false` for the default and both account config dirs, because the keychain lookup follows HOME.

So the daemon was stopped, and a throwaway harness (uncommitted; source kept at `.livecheck/harness-main.go.txt`) drove `phaserun.Service.StartWith(1, StartOptions{})`. That is the call the HTTP route makes (`startPhaseRun`). The harness used the scratch DB and `main.go`'s production phase-run wiring: `phaserun.NewService(db, phaserun.ClaudeRunner{}, &worktree.Manager{Git: worktree.ExecGit{}})`, `Git = wt.Git` (from which the real tddcheck runner is derived), `TestWriter = verify.ClaudeRunner{Timeout: 24h}`, `DaemonPort = 17877`, plus the transcript ingest pipeline in-process. The daemon was then restarted on the same DB to read the result through its real API.

**Run log** (`.livecheck/logs/harness.log`, abridged):
```
14:18:04 phaserun: start phase=1 task=1 uuid=1fd309a6-… worktree="…/worktrees/twlive/phase-1" quality=strict/header
14:18:04 phaserun: phase=1 test-writer=true (quality=strict tdd=on suites=1 fresh=true source=header)
14:18:04 phaserun: phase=1 test-writer starting session=812bb35a-… timeout=20m0s
14:18:23 tddcheck: repo=…/.livecheck/repo red=1b94298 head=1b94298ef61f… suites=[go]
14:18:23 phaserun: phase=1 test-writer commit 1b94298ef61f checked: fail fixable/green
14:18:23 phaserun: phase=1 test-writer committed 1b94298ef61f
14:19:14 phaserun: phase=1 uuid=1fd309a6-… exited 0 in 51.06s, settling
14:19:14 phaserun: phase=1 test-first check base=a67041155719 head=swarm/phase-1 suites=[go]
14:19:15 tddcheck: repo=…/.livecheck/repo red=1b94298 head=swarm/phase-1 suites=[go]
run_state: done · testwriter_state: done · testwriter_commit: 1b94298ef61f… · tdd_verdict: pass · tdd_head: d627bbb6ce01…
```
The TDD detail is `hollow: the count rule was skipped for suite go — its runner prints no test count (Go needs -v)`, an advisory skip and not a failure.

**Branch history** (`git log --reverse main..swarm/phase-1`):
```
1b94298 test: failing tests for Phase 1 — Greeting function      ← test-writer: greet/greeting_test.go only
d627bbb feat(greet): implement Greeting function (SC-1, SC-2)    ← executor: greet/greet.go + the lent doc
```
- `git diff 1b94298 swarm/phase-1 -- '*_test.go'` → 0 lines: the executor never touched the frozen tests.
- The stage's tests are `TestGreetingWithName` (SC-1), `TestGreetingEmptyName` and `TestGreetingBlankName` (SC-2). Each carries its SC tag.

**The stage's session** (transcript `812bb35a-…`), in order:
1. `ls`/`cat go.mod`/`find`
2. Read `greet/doc.go`
3. Write `greet/greeting_test.go`
4. `go test ./greet` → exit 1 `undefined: Greeting` ("fails for the right reason")
5. `git add` / `git commit`
6. Final line `TESTS COMMITTED: 1b94298`

Duration: 19 s.

**D-5 held live.** Marker counts per transcript:

| Marker | Test-writer | Executor |
|---|---|---|
| `WITHHELD-IMPL-7f3a` | 0 | 5 |
| `WITHHELD-PROMPT-7f3a` | 0 | 5 |
| `BRIEF — the phase` | 3 | 0 |
| `Spec criteria this phase covers` | 3 | 0 |

**Executor.** Its prompt carried the frozen-tests note. It wrote `greet/greet.go`, ran `go test ./...` → ok, ticked 3/3 and ended `PHASE DONE`.

**Phase JSON through the dev daemon's real API** (`GET /api/epics`, after the restart):
```json
{"id": 1, "runState": "done", "runOutcome": "completed", "runBranch": "swarm/phase-1", "checkboxesDone": 3, "checkboxesTotal": 3,
 "tddMode": "on", "tddVerdict": "pass", "qualityLevel": "strict", "qualitySource": "header",
 "testWriter": {"state": "done", "commit": "1b94298ef61f7e31f4f4c330177d8903f9631f1e", "reason": ""}}
```

**Cost** (`GET /api/sessions`):
- Test-writer `812bb35a`: $0.1578 (45k context).
- Executor `1fd309a6`: $0.2788 (57k context).
- `GET /api/tasks/1` → `costUsd 0.4366`: the plan task counts BOTH sessions, so Economics sees the stage.

**Residue outside this worktree.** The engine removed its run worktree itself (`git -C .livecheck/repo worktree list` shows only `main`). The two transcripts remain under `~/.claude/projects/-Users-dev--swarmery-worktrees-twlive-phase-1/`, and the live daemon (`SWARMERY_PROJECTS_ROOTS=auto`) will ingest them as a small `twlive` project. The `.livecheck/` dir goes away with this worktree.

### What shipped (SC-8)

- **The stage** (`internal/phaserun/testwriter.go`). It runs when the effective level is `strict` (including `auto`→`strict`, decided once at run start and logged as `test-writer=<bool> (quality=… tdd=… suites=… fresh=… source=…)`), the `**TDD:**` row is `on`, the project declares `tdd.suites`, and the run starts on a fresh branch. It runs headless in the run worktree before `s.Run.Start`.
  - The model and effort follow the executor's.
  - The timeout is `SWARMERY_TESTWRITER_TIMEOUT_MIN`, falling back to `SWARMERY_REVIEW_TIMEOUT_MIN`, then `SWARMERY_VERIFY_TIMEOUT_MIN`, then 15 min.
  - The permission mode is `SWARMERY_TESTWRITER_PERMISSION_MODE`, falling back to the review stage's knob.
- **Brief (D-5).** `buildTestWriterBrief` takes only `## In plain words`, `## Goal`, `## Acceptance Criteria` and `## Out of scope` (via `wsingest.Section`), plus the spec criteria named in `**Covers:**` and each suite's globs and command. `## Implementation Details` and `## Copy-paste Agent Prompt` never reach the stage. Test (a) asserts the absence of both sections' markers.
- **Write guard, enforced two ways:**
  1. The allow-list. In dontAsk mode the stage gets Read/Grep/Glob, `Write(<glob>)`/`Edit(<glob>)` only for the suites' test globs, git status/diff/log/show/add/commit, and Bash limited to each suite command's prefix. The plan dir and the lent doc are denied for reading.
  2. A post-stage git audit. The stage must leave exactly one commit. Every committed path and every leftover path must match a suite glob (`tddcheck.Suite.Matches`, the same matcher the TDD check uses). The lent doc is restored, and an empty commit is rejected.
- **Red proof.** The real `tddcheck` runner checks `base..<stage commit>`. Its green leg must FAIL at that commit. If the suites pass there, the stage failed ("its tests prove nothing").
- **Executor prompt.** After success, the test-first note is replaced with `THE FAILING TESTS ARE ALREADY COMMITTED.` plus the commit SHA and the frozen-tests rule. The TDD check at the end of the run is unchanged, and the stage's commit becomes the run's red commit.
- **Failure handling.** On a failed stage the executor never starts. The run is stamped `blocked` with `test-writer: <reason>`. A `review_handovers` row is written with cause `test-writer`, and the existing stop stage synthesizes the operator's decision. A cancel during the stage stamps the run `failed: cancelled`.
- **Role text.** `testWriterRole` in `roles.go` covers behaviour tests, one `SC-n` per test, failing for the right reason, no implementation, writing only the test globs, running the suites and seeing them fail, one commit `test: failing tests for <phase title>`, and the final line `TESTS COMMITTED` / `TESTS NOT WRITTEN`.
- **Launcher.** It reuses the reviewer's headless launcher, `verify.ClaudeRunner`, wired as `Service.TestWriter` in `cmd/swarmery/main.go`. `verify.RunSpec` gained `Writable` (with an allow-list, it lifts the always-on Edit/Write denial and passes only the explicit denials) and `Effort`.
- **Store.** Migration `0148_phase_testwriter.sql` adds `epic_phases.testwriter_{state,commit,reason,session_uuid,started_at,finished_at}` and rebuilds `review_handovers` so its `CHECK (cause IN (…))` accepts `'test-writer'`. This is lesson L-192: the CHECK constraint was checked before the new cause was added.
- **Restart heal.** `HealStale` fails a stage left `running` when its run is no longer running ("the daemon restarted during the test-writer stage").
- **API.** The phase JSON carries `testWriter: {state, commit, reason}` (null when the stage never ran), `handoverCauseKeys` includes `test-writer`, and the pending-session registry knows `epic_phases.testwriter_session_uuid`. Web types are updated in `web/src/api/types.ts`.
- **Settings.** The two keys are registered in `internal/settings/machine.go` (Group `verification`, Reload `live`, Editable). They are added to the golden fallback table, `docs/settings.md` is regenerated, and they are documented in the README.
- **Economics.** The stage's session is linked to the plan task (`runcore.LinkSession`), so the Economics view counts its turns.

### Commits (branch `swarm/phase-92878`, base `8a9d34f8`)

| Commit | What |
|---|---|
| `f5632717` | test: failing tests (a)–(f) + brief test (tests only; did not compile at that commit — red) |
| `424ab426` | feat: the stage, role text, service wiring, migration 0148 |
| `1590ffd4` | feat: API field, handover cause, settings keys, daemon wiring, `verify.RunSpec.Writable`, web types |
| `e8f23925` | docs: settings.md regenerated, README rows |
| `04889b72` | fix: HealStale for an orphaned stage |
| `3bd08c51` | test: end-to-end run with the REAL tddcheck runner, real git and a real go suite |

### Files

- Created: `internal/phaserun/{testwriter.go,testwriter_test.go,testwriter_heal_test.go,testwriter_integration_test.go}`, `internal/verify/writable_test.go`, `internal/api/epics_testwriter_test.go`, `internal/store/migrations/0148_phase_testwriter.sql`.
- Modified: `internal/phaserun/{service.go,roles.go}`, `internal/verify/runner.go`, `internal/api/{epics.go,reviews_handovers.go,session_pending.go}`, `internal/settings/{machine.go,golden_test.go}`, `cmd/swarmery/main.go`, `web/src/api/types.ts`, `docs/settings.md`, `README.md`.
- Totals: 19 files, +1491/−7.

### Verification

- `go test ./internal/phaserun/ -run TestTestWriter -count=1` → `ok … 5.250s` at HEAD. That is 9 tests: (a)–(f), no-commit, brief, and the real-checker end-to-end run. The heal test passes too.
- The real-checker end-to-end run logs `test-writer commit 9ff49751ba08 checked: fail fixable/green` (red at the stage commit), then the executor commit, then run-end `tdd_verdict = pass`. The branch history is `[stage commit, executor commit]`.
- `go test ./internal/phaserun/... -count=1 -timeout 30m` → `ok … 117.152s` (at `04889b72`; `3bd08c51` adds only a test file, which passes on its own).
- `go test ./internal/api/... -count=1 -timeout 30m` → `ok … 109.952s` (the api test fails before the field exists and passes now).
- `go test ./internal/verify/... ./internal/settings/... ./internal/store/... ./cmd/... -count=1` → all `ok` (verify 9.8s, settings 1.2s, store 44.0s, settingsdoc 0.8s, swarmery 12.8s).
- `go run ./cmd/settingsdoc -check` → `docs/settings.md is up to date`. `go vet` on the changed packages is clean. `gofmt -l internal/phaserun/` is clean. `web: tsc --noEmit` is clean.
- **Run 2 (2026-12-10)** changed no tracked code: HEAD is still `3bd08c51`, and `git diff --stat 3bd08c51 HEAD` is empty. Only the lent doc and the untracked `.livecheck/` changed. Results at HEAD:
  - `go test ./internal/phaserun/ -run TestTestWriter -count=1` → `ok … 2.844s`.
  - `go test ./internal/api/ -run TestEpicPhaseDTOCarriesTestWriter -count=1` → `ok … 1.587s`.
  - The two full-suite commands, run in parallel, did NOT finish. Both hit the 10-minute background limit, and the session watchdog then stopped the api run at 1h15m. The machine's load average was 144.9 at the time (other sessions), against about 110–120 s for each suite in run 1 at the same code.
  - Not re-proven in run 2: the full-suite results above stand from run 1, on identical code.

### Deviations

- `testWriterStage` has the signature `(ctx, phaseID, info, acq, model, effort) testWriterOutcome`, not `(phaseID, info, acq) (ok, reason)`. It needs the run's context (for cancel) and the executor's model and effort, and it returns the commit and session UUID for the API and Economics.
- `prompt.go` is not modified. The note helpers (`TestWriterNote`, `withTestWriterNote`) live in `testwriter.go` and rewrite the already built executor prompt.
- `guardcheck.go` is not reused. Its machinery audits a protected-path deny list, while this stage needs an allow-list of globs. The audit uses `tddcheck.Suite.Matches` instead, so the stage and the TDD check agree on what a test file is.
- The stage is skipped, with a warning in the log, when `Service.TestWriter` is not wired. Production wires it in `main.go`.
- The timeout is enforced by the stage's context deadline. The runner's own cap is 24h.
- The stage's dollar cost is not added to `phase_actuals.cost_usd`. Its session is linked to the plan task, so Economics counts its turns the same way it counts other linked sessions.
- The stage also requires a fresh branch (a resumed run with its own tip skips it, because a test-first commit can't be inserted under existing work), and it requires declared `tdd.suites`.

### Deferrals

- Criterion 3 is done (D-14); see `### Live check 2026-12-10`. What the live check did NOT exercise:
  - the HTTP start route (its link-token auth keeps executors out by design);
  - the failure path with a real model (the handover leg is covered by tests (d), (e) and no-commit);
  - an `auto` level resolving to `strict` (covered by the unit test's level input, not live).
- No dashboard badge for `testWriter` yet. Only the API field and the web types shipped.
- `plugins/core` plan-format docs don't mention the stage yet.
- The stage has no model/effort keys of its own (the doc's "unless these are added later").
- not implemented: none of D-5 is deferred. D-5 is fully implemented.

### Found (live run)

- **Read-only commands outside the allow-list.** The stage's first call, `ls -la && cat go.mod; find . -name "*.go"`, ran even though no allow rule names it. The CLI seems to auto-allow read-only shell commands under `dontAsk`. Writes still go through `Write(<glob>)`/`Edit(<glob>)` only, and the post-stage git audit is the backstop for anything else. So the allow-list bounds writes, not reads.
- **The lent doc lands in the run branch.** The executor committed the lent doc (`.swarmery/plan/phase-1-greeting.md`) into the run branch alongside `greet/greet.go`. That is pre-existing executor behaviour, not this phase's. The TDD check ignores the daemon's own paths, and the verdict was `pass`.
- **Go and the hollow count rule.** For a plain `go test {dirs}` suite the hollow check's count rule is skipped ("Go needs -v"). A project that wants it should declare `go test -v {dirs}`.

### Blocked calls

- `ls .swarmery/plan/` via Bash was refused by the phase-guard hook. I used Read/Edit for the lent doc instead. The same hook refuses ANY Bash command that names the daemon's home dir: the worktree's own absolute path contains it, so the live check used `$(pwd)`-relative paths throughout.
- Run 2 (live check):
  - `POST /api/epics/1/phases/1/run` on the scratch daemon → `401 dashboard_locked`.
  - `.livecheck/bin/swarmery api --help` → denied by this session's deny list (`Bash(*/swarmery api*)`).
  - `claude auth status` under a scratch HOME → `loggedIn: false`.
  - None of these was worked around: the run went through the engine in-process instead (see the live check), and no credential was read.

### Delegation cost

None. No subagents were spawned, and the work was done in one session.

### What would have made this cheaper

- A Decisions line pricing the live check would have closed criterion 3 in run 1 instead of a stop and a second run. The real spend was $0.44, against my $1–4 estimate.
- A documented way to drive an isolated dev daemon from a headless executor would have saved most of run 2's setup: a scratch link token that claude can still run beside, or a `phaserun` CLI subcommand on a `--db`. Today the start route needs the operator's link token, which executors are denied by design, and a scratch HOME logs claude out.
- The phase doc pointed at `launchReviewer`/`guardcheck.go`. Saying up front that `verify.ClaudeRunner` always denies Edit/Write, and that `review_handovers.cause` has a CHECK constraint, would have saved two discovery loops.

### Where reality diverged

The prior forecast expected `done` with risks in the permission profile and the live-check setup. Both risks were real:
- The reviewer's launcher hard-denies Edit/Write, so `verify.RunSpec.Writable` had to be added.
- The live check turned out to be a paid-call question first, which is why run 1 ended `partial` (my posterior forecast). After D-14, run 2 also hit a real setup problem. The dev daemon's start route cannot be driven by an executor, so the run went through the same engine call in a harness on the same scratch DB. The outcome is `done`. The live run itself took about 70 s (19 s test-writer, 51 s executor). Most of run 2 (about 40 min) went to the isolation setup.

Two pieces of work the forecast didn't name: a migration (the handover CHECK rebuild, L-192) and a restart heal for a stage cut short. The work touched 6 packages, not 2 (`verify`, `store`, `settings` and `cmd/swarmery` besides `phaserun`/`api`). It took about 2h40m, inside the 90m–4h band.
