# Phase 3 — The critique on the review page
Status: In progress
**Covers:** SC-3, SC-4, SC-5, SC-6, SC-7
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium

## In plain words

Оператор бачить критику там, де й вирішує: на сторінці перевірки плану, між файлами і полем для зауваження. Кожен пункт можна розгорнути, відкрити файл, про який він каже, і позначити для повернення. Якщо критик ще працює, упав або прочитав старішу версію плану, про це каже один рядок, а кнопки схвалення й повернення доступні завжди.

## Goal

The `plan` stop shows the critique, and chosen points go back with "Return with remark".

## Out of scope

- No Go change; a missing field is a bug to report, not to work around here.
- No critique on other stages or on the Plans page.
- No change to the remark box, quoting or the file view.

## Files to Create / Files to Modify

- Create `tools/swarmery/web/src/pages/planning/StageCritique.tsx`, `StageCritique.test.tsx`.
- Modify `tools/swarmery/web/src/pages/planning/StageReview.tsx`, `StageReview.test.tsx` — show it on stage `plan`; the return button and its body.
- Modify `tools/swarmery/web/src/api.ts`, `tools/swarmery/web/src/api/types.ts` — two calls, `PlanCritique`, the return body.
- Modify `tools/swarmery/web/src/mock/data.ts` — a critique at the mock wizard's `plan` stop.
- Modify `tools/swarmery/web/src/locales/en/plans.po`, `tools/swarmery/web/src/locales/uk/plans.po`.

## Implementation Details

**Placement.** Between `PlanFilesView` and the remark card, titled "What is weakest" / "Що тут найслабше".

**States.** Running: one line with a link to the session. Done: the points, then "Not checked". Failed: the reason in one line, "Run again", and the raw reply folded when there is one. Cancelled or none: one line and "Run the critic". Stale: a line above the points, "The plan changed after this was written", with "Run again"; the points stay selectable.

**A point.** A checkbox, what is wrong, the confidence as a word. Evidence, cost and change are one click away; the first point starts open. An evidence entry naming a file of the plan opens it in the file view; one naming code is plain monospace text. A point with `returnable: false` has no checkbox and reads "Fix this in spec.md by hand", with the file as a link.

**Return.** Enabled by a non-blank remark or a chosen point. The label counts: "Return with 2 points". The empty hint changes to "returning needs a remark or a point".

**Refresh.** Reload on the project events the wizard page already listens to; while a critic runs, also every 10 seconds. A failed load shows one muted line and never replaces the page.

**Design.** Existing tokens and components only; checkboxes have labels, the group is a `fieldset` with a `legend`, a state change is announced through `aria-live="polite"`.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/101-plan-critic/spec.md — SC-3, SC-4, SC-5, SC-6, SC-7; specs/101-plan-critic/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/web/src/pages/planning/StageReview.tsx, StageRemark.tsx, StageReview.test.tsx, web/src/api.ts (planning calls), web/src/mock/data.ts (planning), web/src/pages/PlanningMode.tsx (around StageReview).
Tasks:
1. Tests first, committed alone and failing; tag them SC-3 to SC-7.
2. Types and calls, the component, the page, the mock, both languages.
Do NOT: touch Go; paste points into the remark box; hide or disable Approve because of the critic.
Verify:
  npm --prefix tools/swarmery/web run build
  npm --prefix tools/swarmery/web test -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}
TICK CONTRACT: at start flip Status to In progress. Tick each box in THIS doc (specs/101-plan-critic/phase-3-review-card.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report; one you deliberately do not implement is written as `not implemented: AD-n — <why>`.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 2 (the routes).

## Acceptance Criteria

- [x] First commit holds only test files, and `npm test -- StageCritique` in `tools/swarmery/web` fails on it
- [ ] `npm test -- StageCritique` passes for the 6 states: running, done, failed, cancelled, none, stale
- [ ] `npm test -- StageCritique` passes: a point with `returnable: false` renders no checkbox and names its file
- [ ] `npm test -- StageReview` passes: points alone enable the return, the request body holds the chosen numbers, and Approve is enabled in all 6 states
- [ ] `npm test -- StageReview` passes: stages `spec` and `phases` make 0 critique requests, and a 404 from an older daemon shows no card
- [ ] `npm --prefix tools/swarmery/web run build` exits 0 and `npm test -- literals` passes with both languages filled
- [ ] Screenshots of the mock page at 1440 and 390 px in both languages are committed under `specs/101-plan-critic/shots/`, with no horizontal scroll at 390 px
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: `StageReview` has 1 caller (`web/src/pages/PlanningMode.tsx:1080`) and 2 test files (sources: rg)
- The page already asks for a careful read; five open points would push the remark box out of view, so only the first is open.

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
areas: [tools/swarmery/web/src/pages/planning, tools/swarmery/web/src/mock, tools/swarmery/web/src/locales]
files: [tools/swarmery/web/src/pages/planning/StageCritique.tsx, tools/swarmery/web/src/pages/planning/StageReview.tsx, tools/swarmery/web/src/api.ts]
size_band: M
duration_band: 1h-3h
outcome: done
risks: ["request-count assertions in the existing StageReview tests may need the new call mocked"]
confidence: 0.75
```

```yaml
kind: posterior
written_at: 2026-12-26T16:20:00Z
areas: [tools/swarmery/web/src/pages/planning, tools/swarmery/web/src/mock, tools/swarmery/web/src/locales, tools/swarmery/web/src/api.ts]
files: [tools/swarmery/web/src/pages/planning/StageCritique.tsx, tools/swarmery/web/src/pages/planning/StageReview.tsx, tools/swarmery/web/src/api.ts, tools/swarmery/web/src/api/types.ts, tools/swarmery/web/src/mock/data.ts]
size_band: M
duration_band: 1h-3h
outcome: done
risks: ["the mock has no staged review stop today: a seeded plan-stage wizard plus mock files/doc/critique calls are needed for the screenshots", "screenshots need a browser in the sandbox (playwright via scripts/screenshot.mjs) — may be unavailable"]
confidence: 0.7
```

## Completion Report
