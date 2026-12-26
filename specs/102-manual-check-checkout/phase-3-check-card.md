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

- [ ] First commit holds only test files, and `npm --prefix tools/swarmery/web test -- src/pages/plans/checkCommand.test.ts` fails on it
- [ ] `npm --prefix tools/swarmery/web test -- src/pages/plans/checkCommand.test.ts` passes for 4 cases: a plain command, a path with a space, a path with a quote, a command naming `repoRoot`
- [ ] `npm --prefix tools/swarmery/web test -- src/pages/plans/criteriaModel.test.ts` passes with its existing cases unchanged, plus two commands in one criterion and a command starting with `NAME=value`
- [ ] `npm --prefix tools/swarmery/web test -- src/pages/plans/CheckCheckoutCard.test.tsx` passes for the 5 states, and shows no card when no `[MANUAL]` box is open
- [ ] `npm --prefix tools/swarmery/web test -- src/pages/plans/ManualChecklist.test.tsx` passes: the copied text equals `checkCommand` of that command
- [ ] `npm --prefix tools/swarmery/web test` exits 0, the i18n tests included
- [ ] `npm --prefix tools/swarmery/web run build` and `npm --prefix tools/swarmery/web run lint` exit 0
- [ ] [LAND] phase PR merged into main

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
