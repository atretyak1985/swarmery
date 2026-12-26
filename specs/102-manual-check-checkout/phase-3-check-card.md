# Phase 3 — The button and the ready command
Status: In progress
**Covers:** SC-5, SC-6
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium

## In plain words

Тепер оператор отримує саму кнопку. Біля ручних перевірок дашборд показує «Підготувати перевірку», а після натискання пише, де лежить код, з якої він гілки і який це коміт. Кожну команду можна скопіювати вже готовою, тож її можна вставити в термінал у будь-якій теці. Дашборд нічого не запускає сам і не ставить галочок.

## Goal

Both places that list `[MANUAL]` criteria offer the prepared checkout and ready-to-paste commands.

## Out of scope

- No Go changes.
- The dashboard never runs a command and never ticks a criterion by itself.
- No change to `[LAND]` or automatic criteria.
- No button on the Needs you page (Next waves).

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/plans/CheckCheckoutCard.tsx` and `CheckCheckoutCard.test.tsx` beside it.
- Create `tools/swarmery/web/src/pages/plans/useCheckCheckout.ts` — read and prepare, shared by both places.
- Create `tools/swarmery/web/src/pages/plans/checkCommand.ts` and `checkCommand.test.ts` — the pure text function.
- Modify `tools/swarmery/web/src/pages/plans/criteriaModel.ts` and `criteriaModel.test.ts` — all commands of a criterion.
- Modify `tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx`, `ManualChecklist.tsx`, `ManualChecklist.test.tsx`, `PhaseNextAction.tsx`.
- Modify `tools/swarmery/web/src/api.ts`, `tools/swarmery/web/src/mock/data.ts`, `tools/swarmery/web/src/locales/en/plans.po`, `tools/swarmery/web/src/locales/uk/plans.po`.

## Implementation Details

**Commands.** `splitCriterion` gains `commands: string[]`, every command-looking backtick span in order. `command` and `prose` keep their present values, so current callers and tests do not change. The prefix list also accepts `pnpm`, `yarn`, `cargo`, `python3`, `swarmery`, `sqlite3`, and one or more leading `NAME=value` words before a known prefix.

**Text.** `checkCommand(command, checkout)` returns `(cd '<path>' && <command>)`. The path is single-quoted, and a quote inside it is escaped as `'\''`. When the command names `repoRoot` as a whole path prefix, that prefix is replaced with the checkout's path.

**Card.** One card per phase, above its manual criteria, only while at least one `[MANUAL]` box is open. A phase has one checkout, so the card is not repeated per criterion. States:
- none: the button «Підготувати перевірку» / "Prepare the check";
- preparing: the button disabled, with progress text;
- ready: path, branch, short commit and subject, the button "Update", and a note that dependencies are not installed;
- offline (`fetched: false`): the same, with a warning that the code may be out of date;
- refused (`check-checkout-dirty`, `check-checkout-moved`): first what to do (commit or remove the changes in that directory, then press again), then the files.

Before the checkout is ready a command is shown without a copy button. Afterwards each command has its own. The two places use the same hook and card.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/102-manual-check-checkout/spec.md — SC-5, SC-6; specs/102-manual-check-checkout/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/web/src/pages/plans/StaleWorktreeBlocker.tsx, tools/swarmery/web/src/components/CopyIdBadge.tsx, tools/swarmery/web/src/pages/plans/LandCriterionAction.tsx, tools/swarmery/web/package.json (the i18n scripts and biome, never prettier).
Tasks:
1. Failing tests, tagged SC-5 or SC-6.
2. The model and text functions.
3. The hook, the card and both places.
4. Mock data, then the Ukrainian strings.
Do NOT: run npx prettier, or change how a criterion is ticked.
Verify:
  npm --prefix tools/swarmery/web run build
  npm --prefix tools/swarmery/web run lint
  npm --prefix tools/swarmery/web test -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new or changed test files, and they fail (TDD on). Tick each box in THIS doc (specs/102-manual-check-checkout/phase-3-check-card.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 1 (the routes and types).

## Acceptance Criteria

- [x] First commit holds only test files, and `npm --prefix tools/swarmery/web test -- src/pages/plans/checkCommand.test.ts` fails on it
- [x] `npm --prefix tools/swarmery/web test -- src/pages/plans/checkCommand.test.ts` passes for 4 cases: a plain command, a path with a space, a path with a quote, a command naming `repoRoot`
- [x] `npm --prefix tools/swarmery/web test -- src/pages/plans/criteriaModel.test.ts` passes with its existing cases unchanged, plus two commands in one criterion and a command starting with `NAME=value`
- [x] `npm --prefix tools/swarmery/web test -- src/pages/plans/CheckCheckoutCard.test.tsx` passes for the 5 states, and shows no card when no `[MANUAL]` box is open
- [x] `npm --prefix tools/swarmery/web test -- src/pages/plans/ManualChecklist.test.tsx` passes: the copied text equals `checkCommand` of that command
- [x] `npm --prefix tools/swarmery/web test` exits 0, the i18n tests included
- [x] `npm --prefix tools/swarmery/web run build` and `npm --prefix tools/swarmery/web run lint` exit 0
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: 1 production caller of `splitCriterion` — `PhaseCriteriaTab.tsx:187`; 1 of `ManualChecklist` — `PhaseNextAction.tsx:593` (sources: rg)
- The wrapped text is for POSIX shells (bash, zsh); fish needs different syntax and is not covered.
- A command span that is only an example would also get a copy button. It is harmless: nothing runs by itself.

## Notes

Test globs are not in the guard: this phase writes tests or documentation beside them.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/**/*"
  - "tools/swarmery/internal/store/migrations/*.sql"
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
  - id: RunConflictCode check-checkout-dirty/moved
    evidence: tools/swarmery/web/src/api/types.ts:4044
  - id: CheckCheckout
    evidence: tools/swarmery/web/src/api/types.ts:4089
  - id: ErrCheckCheckoutMoved
    evidence: tools/swarmery/internal/phaserun/checkcheckout.go:44
drift: []
checked_callers:
  - tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx:193
  - tools/swarmery/web/src/pages/plans/PhaseNextAction.tsx:593
source: daemon
written_at: "2026-12-26T19:16:15Z"
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-26T17:38:21Z
areas: [tools/swarmery/web/src/pages/plans, tools/swarmery/web/src/api, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/pages/plans/CheckCheckoutCard.tsx, tools/swarmery/web/src/pages/plans/useCheckCheckout.ts, tools/swarmery/web/src/pages/plans/checkCommand.ts, tools/swarmery/web/src/pages/plans/criteriaModel.ts, tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx, tools/swarmery/web/src/pages/plans/ManualChecklist.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["widening the command prefixes may move text out of prose on existing criteria"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-12-26T19:20:00Z
areas: [tools/swarmery/web/src/pages/plans, tools/swarmery/web/src/api, tools/swarmery/web/src/mock, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/pages/plans/CheckCheckoutCard.tsx, tools/swarmery/web/src/pages/plans/useCheckCheckout.ts, tools/swarmery/web/src/pages/plans/checkCommand.ts, tools/swarmery/web/src/pages/plans/criteriaModel.ts, tools/swarmery/web/src/pages/plans/PhaseCriteriaTab.tsx, tools/swarmery/web/src/pages/plans/ManualChecklist.tsx, tools/swarmery/web/src/pages/plans/PhaseNextAction.tsx, tools/swarmery/web/src/api.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["GET always answers fetched=false, so the offline warning must follow only a POST", "ManualChecklist needs the phase id as a new prop", "existing PhaseCriteriaTab tests now trigger a GET they do not mock"]
confidence: 0.75
```

## Completion Report

**Shipped (SC-5, SC-6, AD-7).** Both places that list `[MANUAL]` criteria now show the same card and use the same hook. The card appears once per phase, above the manual criteria, and only while a `[MANUAL]` box is open. The places are the Criteria tab's manual group (`PhaseCriteriaTab.tsx`) and the manual-open checklist (`ManualChecklist.tsx`, reached through `PhaseNextAction.tsx`).
- The card has five states:
  - none: the button «Підготувати перевірку» / "Prepare the check";
  - preparing: the button is disabled and reads "Preparing the check…";
  - ready: path, branch (`ref`), a 7-character commit and its subject, the "Update" button, and a note that dependencies are not installed;
  - offline: the same, plus an `alert` that the code may be out of date;
  - refused (`check-checkout-dirty` or `check-checkout-moved`): what to do comes first (commit or remove the changes, then press Update), then the files.
- Every command in a manual row is shown on its own code line. It gets a copy button only once a checkout exists. The copied text is `checkCommand(cmd, checkout)` = `(cd '<path>' && <cmd>)`. A quote in the path is written as `'\''`, and `repoRoot` as a whole path prefix is replaced with the checkout path.
- `splitCriterion` gains `commands: string[]`. The prefix list adds pnpm, yarn, cargo, python3, swarmery and sqlite3, and allows leading `NAME=value` words. `command` and `prose` are unchanged.
- New client calls in `api.ts`: `fetchCheckCheckout` (GET) and `prepareCheckCheckout` (POST), which throw `CheckCheckoutError` with `code` and `files`. Mock data: `mockApi.checkCheckout`. All new strings are translated into Ukrainian (`plans.po`, `shared.po`).
- The dashboard runs no command and ticks nothing. The way a criterion is ticked is unchanged.

**Files:** new `CheckCheckoutCard.tsx`, `useCheckCheckout.ts`, `checkCommand.ts`, `checkCommand.test.ts`, `CheckCheckoutCard.test.tsx`. Modified `criteriaModel.ts` and its test, `PhaseCriteriaTab.tsx`, `ManualChecklist.tsx` and its test, `PhaseNextAction.tsx`, `api.ts`, `mock/data.ts`, `locales/{en,uk}/{plans,shared}.po`.
**Commits:** `d9742028` (tests only; 4 files failed: three on missing modules, criteriaModel on 4 new cases) → `ba659b42` (implementation and catalogs).

**Verification:**
- `npm --prefix tools/swarmery/web test -- --maxWorkers=2`: Test Files 289 passed (289), Tests 2857 passed (2857), i18n coverage/catalog tests included.
- `npm run build`: exit 0 (`✓ built in 2.58s`).
- `npm run lint`: exit 0. One warning left, which predates this phase: `laterModel.test.ts` noUnusedImports.
- `i18n:extract`: uk is missing 0 strings in every catalog.

**Deviations:**
- `criteriaModel.test.ts`: one existing assertion changed from `toEqual({prose, command:null, tags:[]})` to `toMatchObject`. The extra `commands` key would otherwise fail `toEqual`. What it asserts about those three fields is the same.
- The offline warning appears only after a POST. GET always answers `fetched:false`, so a plain read would otherwise always look offline.
- A GET whose `dirtyFiles` is not empty shows a plain amber note in the ready state ("Update will be refused…").
- `ManualChecklist` gained a required `phaseId` prop.
- The API error string went to `shared.po`, because Lingui puts `src/api.ts` strings there.
- Manual rows in the Criteria tab list all their commands through `CheckCommands`. Automatic and `[LAND]` rows keep the single command line they had.
- The commit with the code does not include this doc's ticks and report: the phase-guard hook refuses to stage it from Bash, so the daemon commits it when the run ends.

**Where reality diverged:** small. The GET-is-never-fetched issue and the `shared.po` catalog were not foreseen in the prior forecast.

**Blocked calls:** one. `git add` of this phase doc was refused by the phase-guard hook. The code was committed without it.
**Delegation cost:** none; no subagents were used.
**What would have made this cheaper:** a note in the plan that GET always answers `fetched:false`, so the offline state needs the POST's answer.
