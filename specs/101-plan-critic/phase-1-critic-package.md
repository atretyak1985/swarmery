# Phase 1 — The critic: prompt, parser, store, run
Status: In progress
**Covers:** SC-2, SC-3, SC-7
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium

## In plain words

Ця фаза створює самого критика: що його питають, як читають його відповідь, де її зберігають і як запускають сесію, що вміє лише читати. Поки що його ніхто не викликає, тому для оператора нічого не змінюється. Окремо перевіряємо, що критик не отримує нічого з розмови, з якої виріс план. Без цього його погляд не був би свіжим.

## Goal

`internal/plancritic` can criticise a plan dir on request and store the outcome, with every path tested through a stub runner.

## Out of scope

- No call from the wizard, no HTTP route, no setting (phase 2).
- No web change.
- No change to `internal/verify` or to the phase reviewer.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/plancritic/prompt.go` — `BuildPrompt(root, planDir string, daemonPort int) string`.
- Create `tools/swarmery/internal/plancritic/parse.go` — `type Point`, `type Critique`, `Parse(reply string) (Critique, error)`.
- Create `tools/swarmery/internal/plancritic/store.go` — insert, finish, newest per wizard, mark taken, fail the interrupted.
- Create `tools/swarmery/internal/plancritic/service.go` — `Service{DB, Run verify.Runner, UUID, Go, Now, Notify, Requests, Slots, DaemonPort, Timeout}`, `Start`, `Cancel`, `Latest`, `FailInterrupted`.
- Create `tools/swarmery/internal/store/migrations/NNNN_planning_critiques.sql` — the number is allocated at landing.
- Create `tools/swarmery/internal/plancritic/prompt_test.go`, `parse_test.go`, `service_test.go` and `testdata/prompt.golden`.

## Implementation Details

**Table** `planning_critiques`: `id`, `wizard_id` (references `planning_sessions(id)`), `session_uuid`, `status` (`running`, `done`, `failed`, `cancelled`), `points` (JSON), `not_checked`, `raw_reply`, `detail`, `plan_hash`, `taken` (JSON array of 1-based numbers, default `[]`), `created_at`, `finished_at`. Unique partial index on `wizard_id` where `status='running'`: one critic at a time is the database's rule, not a mutex's.

**Prompt.** Start from "The brief that was used" in `research.md`. It says: another session wrote this plan and it is about to be approved; find what is weakest; you did not write it and owe it no defence. It names the plan dir and the root, asks for the weakest point always and up to four more only if worth changing the plan for, asks for text in the language of the README's `## In plain words`, and asks for the `json` block of AD-5 last. `file` is the plan file the change belongs to. It adds `verify.DaemonAPINotice` like the reviewers' prompts. `BuildPrompt` takes no wizard row, so interview text has no way in.

**Parse.** Read the last fenced `json` block. Trim, cap each field at 1,200 characters on a rune boundary, keep the first five valid points. Zero valid points is an error, because the brief always asks for one.

**Run.** Spec as in `internal/phaserun/plan_review.go` around line 496: `Cwd` is the project path, `Model: verify.DefaultModel`, `AllowedTools: verify.ReadOnlyTools()`, `PermissionEnv: verify.ReviewPermEnv`, `DisallowedTools: append([]string{"Bash"}, verify.DaemonDenyPatterns(port)...)`, `Timeout` 10 minutes. The unpooled grant copies `runGrant` in `internal/planning/service.go`, key `plan-critic:<wizard id>`.

**Hash.** sha256 over the sorted relative paths and contents of the regular files under the plan dir, taken at start and stored. `Latest` compares it with the files now and returns `Stale`. A dir that cannot be read is stale, not an error.

**Finish** is a compare-and-set on `status='running'`, so a late reply never overwrites `cancelled`.

**Extends:** none — no agent or skill is added; the prompt lives in Go beside the other daemon prompts.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/101-plan-critic/spec.md — SC-2, SC-3, SC-7; specs/101-plan-critic/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/internal/phaserun/plan_review.go (440-540), internal/phaserun/review.go (review), internal/verify/runner.go, internal/planning/service.go (runGrant), internal/store/migrations/0153_plan_autopilot.sql.
Tasks:
1. Tests first, committed alone and failing; tag them SC-2, SC-3, SC-7.
2. Migration, store, parser, prompt, service as in Implementation Details.
Do NOT: call the package from anywhere outside its tests; edit internal/verify; add a second model call to repair a reply.
Verify:
  go -C tools/swarmery vet ./...
  go -C tools/swarmery test -count=1 ./internal/plancritic ./internal/store
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc (specs/101-plan-critic/phase-1-critic-package.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report; one you deliberately do not implement is written as `not implemented: AD-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [x] First commit holds only test files, and `go -C tools/swarmery test ./internal/plancritic` fails on it
- [x] `go test ./internal/plancritic -run TestPromptGolden` passes, and the golden file names the plan dir, the root, the five-point limit and the `json` block
- [x] `go test ./internal/plancritic -run TestRunSpecReadOnly` passes: the captured spec has exactly `Read`, `Grep`, `Glob` allowed, `Bash` denied, `Resume` false, and none of a seeded wizard's question, answer and summary text in `Prompt`
- [x] `go test ./internal/plancritic -run TestParse` passes for: five of seven points kept, a point without evidence dropped, no block, broken JSON, two blocks (last wins), an over-long Cyrillic field cut on a rune boundary
- [x] `go test ./internal/plancritic -run TestOutcomes` passes for: done, unreadable reply (`failed` with `raw_reply` kept), timeout, non-zero exit, runner error, panic, cancel before a late reply
- [x] `go test ./internal/plancritic -run TestStale` passes: editing, adding or deleting a plan file after the start sets `Stale`
- [x] `go test ./internal/plancritic -run TestSecondStartRefused` passes: a start while one is running inserts no row
- [x] `go -C tools/swarmery vet ./...` exits 0
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: a new package with 0 callers and one new table; `verify.RunSpec` is used, not changed (sources: rg)
- The migration number can collide with a branch that lands first; it is renumbered when the branch is rebased.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/**/*"
  - "scripts/tests/**/*"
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
    file: tools/swarmery/internal/plancritic/service.go
    line: 196
    criterion: cancel before a late reply
    test_caught: false
    evidence: run()'s defer does delete(s.active, wizardID) unconditionally; after Cancel frees the unique index, a new Start stores its cancel under the same key and the old run's defer removes it
    note: 'Start (gated) → Cancel → Start (gated) → release first gate → Cancel: second run''s ctx.Err() stays nil though Cancel returns true'
resolves: []
ids:
  - id: verify.ReadOnlyTools
    evidence: tools/swarmery/internal/verify/verifycmds.go:170
  - id: verify.DaemonDenyPatterns
    evidence: tools/swarmery/internal/verify/runner.go:218
  - id: verify.DaemonAPINotice
    evidence: tools/swarmery/internal/verify/prompt.go:62
  - id: poolcfg.KindPlanning
    evidence: tools/swarmery/internal/poolcfg/keys.go:49
  - id: runcore.UnpooledGrant
    evidence: tools/swarmery/internal/runcore/pool.go:247
  - id: runsettings.Compose
    evidence: tools/swarmery/internal/runsettings/runsettings.go:81
drift: []
checked_callers:
  - tools/swarmery/internal/phaserun/plan_review.go:496
  - tools/swarmery/internal/planning/service.go:750
source: daemon
written_at: "2026-12-26T13:20:46Z"
```

```yaml
kind: review
round: 2
verdict: PASS
complete: true
scope_left: []
findings: []
resolves:
  - R1-1
ids:
  - id: activeRun
    evidence: tools/swarmery/internal/plancritic/service.go:73
  - id: newFixture
    evidence: tools/swarmery/internal/plancritic/service_test.go:78
  - id: goodReply
    evidence: tools/swarmery/internal/plancritic/service_test.go:27
drift: []
checked_callers:
  - tools/swarmery/internal/plancritic/service.go:97
  - tools/swarmery/internal/plancritic/service.go:116
  - tools/swarmery/internal/plancritic/service.go:203
source: daemon
written_at: "2026-12-26T13:24:46Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-24T23:40:00Z
areas: [tools/swarmery/internal/plancritic, tools/swarmery/internal/store/migrations]
files: [tools/swarmery/internal/plancritic/service.go, tools/swarmery/internal/plancritic/parse.go, tools/swarmery/internal/plancritic/prompt.go]
size_band: M
duration_band: 30m-2h
outcome: done
risks: ["a store test that counts tables or migrations may need the new table"]
confidence: 0.8
```

```yaml
kind: posterior
written_at: 2026-12-26T13:25:00Z
areas: [tools/swarmery/internal/plancritic, tools/swarmery/internal/store/migrations]
files: [tools/swarmery/internal/plancritic/service.go, tools/swarmery/internal/plancritic/store.go, tools/swarmery/internal/plancritic/parse.go, tools/swarmery/internal/plancritic/prompt.go, tools/swarmery/internal/store/migrations/0159_planning_critiques.sql]
size_band: M
duration_band: 30m-2h
outcome: done
risks: ["the table needs the plan dir to re-hash in Latest; adding a plan_dir column is a small deviation from the listed columns", "no store test counts tables, so the migration needs no other test edit"]
confidence: 0.85
```

## Completion Report

**Shipped.** `internal/plancritic` can now criticise a plan dir on request and store the outcome. Nothing outside its tests calls it yet; phase 2 wires it in.
- `prompt.go`: `BuildPrompt(root, planDir, port)`, built from the probe's brief. It names the plan dir and the root, asks for the weakest point plus up to four more (at most five), the "not checked" part, at most 500 words in the language of `## In plain words`, and the AD-5 `json` block last. It also carries `verify.DaemonAPINotice`. It takes no wizard row (AD-3).
- `parse.go`: `Point`, `Critique`, `Parse`. It reads the last fenced `json` block, trims each field and caps it at 1,200 runes on a rune boundary. It drops a point with no `what` or no evidence, keeps the first five valid points, and treats zero valid points as an error. A numeric `confidence` is accepted as text (AD-5).
- `store.go`: insert running (a unique-index refusal becomes `ErrRunning`), `finish` as a compare-and-set on `running`, cancel, fail the interrupted, read the newest row, and `MarkTaken` (sorted, deduplicated, AD-9 storage).
- `service.go`: `Service{DB, Run, UUID, Go, Now, Notify, Requests, Slots, DaemonPort, Timeout}` with `Start`, `Cancel`, `Latest` (with `Stale`) and `FailInterrupted`. The run spec matches the plan review's (AD-1, AD-4): Cwd is the project path, the model is `verify.DefaultModel`, only `ReadOnlyTools` are allowed, `ReviewPermEnv` applies, `Bash` and the daemon deny patterns are denied, and the timeout is 10 minutes. The unpooled grant is keyed `plan-critic:<id>`. The hash is sha256 over the sorted relative paths and contents of the plan dir's files; a dir that cannot be read counts as stale (SC-7). A panic in the run is recovered and recorded as `failed`.
- `migrations/0159_planning_critiques.sql`: the table, plus a unique partial index on `wizard_id WHERE status='running'`, with rollback notes.

**Commits.** `42cbf1c1` contains the tests only (it failed to build: `undefined: Parse`, `maxFieldRunes`, …). `b7c0bcac` contains the implementation and the golden file.

**Review round 1 (R1-1) fixed.** A cancelled run that settled after a new `Start` used to delete the new run's cancel from `active`, so the next `Cancel` stamped the row but left the new process running. Each entry in `active` now carries its critique id, and a run's cleanup deletes the entry only if it is still its own. `fdf9df86` adds the regression test `TestCancelAfterRestartStopsTheNewRun` in a new file, `service_cancel_test.go`. It failed at that commit ("the second run's context was not cancelled"). `8f37e288` holds the fix in `service.go`. The first commit's tests are unchanged. TestOutcomes "cancel before a late reply" still passes, so its box stays ticked.

**Verification.**
- `go -C tools/swarmery vet ./...` passes (re-run after the R1-1 fix).
- `go -C tools/swarmery test -count=1 ./internal/plancritic ./internal/store` passes for both packages (store: 19.2s).
- `-race` on plancritic passes; coverage is 85.3%.
- Each named `-run` (TestPromptGolden, TestRunSpecReadOnly, TestParse, TestOutcomes, TestStale, TestSecondStartRefused) passes alone.

**IDs covered:** SC-2 (TestRunSpecReadOnly: a new uuid, `Resume` false, Read/Grep/Glob only, Bash denied, no seeded idea/question/answer/summary in the prompt), SC-3 (parser and outcomes), SC-7 (TestStale: edit/add/delete/dir gone). AD-1, AD-3, AD-4 and AD-5 are implemented. not implemented: AD-2, AD-6, AD-7, AD-8, AD-10 — they are phase 2/3 (wiring, route, setting, card).

**Deviations.**
- The table has an extra `plan_dir` column (the absolute dir that was read). `Latest` re-hashes from it, so staleness never depends on re-resolving the wizard row.
- The grant uses `poolcfg.KindPlanning`, copying `runGrant` as the doc says (the plan review uses `KindVerify`).
- Migration number: 0159 (next free on this base). Renumber it if another branch lands 0159 first.
- The extra tests TestStartRefusesWithoutPlan and TestMarkTaken were in the first commit too.
- The phase-guard hook refused `git add` on this doc. The doc edits (Status, posterior forecast, ticks, this report) are left uncommitted for the daemon to commit, as the run contract allows. In the review-fix run, staging the doc worked and it was committed.
- L-93 was not applied: there is no network to github.com, so the worktree could not be fast-forwarded. The base is `703c58b6`, the plan's own commit.

**Where reality diverged.** It did not diverge: size M, done in under an hour.

**Blocked calls:** `git add specs/101-plan-critic/phase-1-critic-package.md` (phase-guard hook) and `git fetch` (sandbox: github.com not allowed).
**Delegation cost:** none, no subagents.
**What would have made this cheaper:** a note in the run prompt that the phase-guard hook refuses staging the phase doc by name, so the doc is left for the daemon.
