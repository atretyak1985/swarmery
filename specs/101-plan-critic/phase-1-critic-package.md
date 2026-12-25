# Phase 1 — The critic: prompt, parser, store, run
Status: Pending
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

- [ ] First commit holds only test files, and `go -C tools/swarmery test ./internal/plancritic` fails on it
- [ ] `go test ./internal/plancritic -run TestPromptGolden` passes, and the golden file names the plan dir, the root, the five-point limit and the `json` block
- [ ] `go test ./internal/plancritic -run TestRunSpecReadOnly` passes: the captured spec has exactly `Read`, `Grep`, `Glob` allowed, `Bash` denied, `Resume` false, and none of a seeded wizard's question, answer and summary text in `Prompt`
- [ ] `go test ./internal/plancritic -run TestParse` passes for: five of seven points kept, a point without evidence dropped, no block, broken JSON, two blocks (last wins), an over-long Cyrillic field cut on a rune boundary
- [ ] `go test ./internal/plancritic -run TestOutcomes` passes for: done, unreadable reply (`failed` with `raw_reply` kept), timeout, non-zero exit, runner error, panic, cancel before a late reply
- [ ] `go test ./internal/plancritic -run TestStale` passes: editing, adding or deleting a plan file after the start sets `Stale`
- [ ] `go test ./internal/plancritic -run TestSecondStartRefused` passes: a start while one is running inserts no row
- [ ] `go -C tools/swarmery vet ./...` exits 0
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

## Completion Report
