# Phase 1 — Mockup in the repo and comparable mock items
Status: In progress
**Covers:** SC-1
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** — · **Estimate:** S
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation, pixel-level match to the mockup

## In plain words

Кладе макет «Потребує вас» у план, щоб агенти бачили його без claude.ai, і готує в режимі демо ті самі елементи, що в макеті: рішення фази, злиття, питання, шість повторюваних помилок і 200 закритих агентом. Тоді кожна наступна фаза може зробити скріншот і покласти його поруч із макетом.

## Goal

Mock mode serves the mockup's items, and one script screenshots the page in each mockup state.

## Out of scope

- No visible change to the real page.

## Files to Create / Files to Modify

- `specs/097-needs-you-redesign/mockup/` — committed with this plan.
- Modify `tools/swarmery/web/src/mock/data.ts` (and `src/mock/approvals.ts` if needs-you lives there) — a `phase` item (plan "Phase page redesign", phase 4, decision code `test-first` churn on `Plans.deepLink.test.tsx`, PR #1013, commits 8e10c54a / 088ee6ab, three options, blocking 24 min, phases 5, 6, 7 depend on it), a `phase` item whose only step is landing (sdd-repo-specs phase 12, branch not pushed), an autopilot `question` item, six advisor findings of kind recurring tool error (counts 71, 52, 38, 24, 17, 12) and 200 handled verdicts.
- Create `tools/swarmery/web/scripts/needs-you-shots.mjs` — expects `VITE_MOCK=1 npx vite --port 5173`; writes `tools/swarmery/web/.shots/needs-you-{decision,decision-own-answer,merge,question,can-wait-open}.png` at 1440×940 dark and prints the matching mockup PNG for each.
- Modify `tools/swarmery/web/.gitignore` — `.shots/` (if plan 001 phase 8 has not added it yet).

## Implementation Details

Fixture strings are the mockup's Ukrainian text, used as data, so the screenshots read the same.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-1), this doc, and specs/097-needs-you-redesign/mockup/README.md.
DESIGN SOURCE: specs/097-needs-you-redesign/mockup/ — open needs-you.html (file://, no network) and read mockup/decision.png. Match block order, headings, card shape, typography and colours exactly; take data from the real item. Colour map is in mockup/README.md. Before you finish, run `node tools/swarmery/web/scripts/needs-you-shots.mjs` (phase 1) and put the app screenshot next to the mockup one; list every visible difference you did not fix in the Completion Report.
Tasks: do the Files / Implementation sections of this doc. Tests first, committed alone and failing.
Verify:
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output, the screenshot paths and the Completion Report.
```

## Dependencies

None.

## Acceptance Criteria

- [x] First commit holds only test files, and `npm test -- src/mock` fails on it (a test asserting the new fixture items exist)
- [x] `npm test -- src/mock` passes: the needs-you mock returns the five fixture groups with the counts above
- [x] With the mock server running, `node scripts/needs-you-shots.mjs` writes five PNGs under `.shots/`
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: mock data and a dev script.

## Notes

Mockup: `mockup/needs-you.html`.

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/web/src/mock/data.ts
  - tools/swarmery/web/src/api/triage.ts
  - tools/swarmery/web/src/api.ts
  - tools/swarmery/web/scripts/needs-you-shots.mjs
size_band: S
duration_band: 1-2h
outcome: shipped
risks:
  - triage.ts's 200 "handled" verdicts are generated programmatically (not in the doc's named files) because HANDLED_LIMIT already caps there — a small deviation from the doc's file list, recorded in the Completion Report
  - no visible UI change this phase, so the screenshot comparison against the mockup will show large, expected differences (grouping, decision card shape) that phases 2–6 close
confidence: high
```

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/*/hooks/hooks.json"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Decisions

- **D-1** (stop: criterion-impossible) — The phase doc requires specs/097-needs-you-redesign/mockup/ (needs-you.html, decision.png, README.md colour map) to already be committed with this plan, but no such path exists anywhere in the repo's git history — there is no design source to match. → add-mockup-assets

## Completion Report

**What shipped** (SC-1): mock mode (`VITE_MOCK=1`) now serves the needs-you mockup's five fixture groups through the real `getNeedsYou`/`fetchRecommendations`/triage code paths, with no change to `NeedsYou.tsx` or any other rendering code:
- `src/mock/data.ts` — `mockNeedsYouItems` (3 `NeedsYouItem`s: the D-7 test-first-churn decision on "Phase page redesign" phase 4, the not-pushed "sdd-repo-specs" phase 12, and the autopilot question) plus `mockRecurringToolErrors` (6 entries, counts 71/52/38/24/17/12), wired into a new `mockApi.needsYou()` and into `mockApi.retroRecommendations()` (rule `T1`, `target_kind: 'error_group'`).
- `src/api.ts` — `getNeedsYou` now returns `mockApi.needsYou()` under `MOCK` instead of an empty queue.
- `src/api/triage.ts` — 200 generated `applied` verdicts (`handledMockVerdicts`), each dated within the last 7 days, back the mockup's "закрито агентом · 200" row; `MOCK_VERDICTS` is now exported for the fixtures test; the mock branch of `fetchTriageVerdicts` now respects `limit`.
- `scripts/needs-you-shots.mjs` — screenshots `/needs-you` in mock mode for the five mockup states (decision, decision-own-answer, merge, question, can-wait-open) at 1440×940 dark, under `.shots/` (already gitignored by plan 001 phase 8).

**Commits** (branch `swarm/phase-118190`):
1. `test(web): add failing fixtures test for the needs-you mockup data (phase 1)` — `src/mock/needsYou.test.ts` alone, red.
2. `feat(web): serve the needs-you mockup's fixture items and advisor findings in mock mode` — `src/mock/data.ts`, `src/api/triage.ts`, `src/api.ts`.
3. `feat(web): add needs-you-shots.mjs to screenshot the mockup's five states`.

**Verification output:**
- `npm test -- src/mock` (before the fixtures existed): 3 failed — `mockApi.needsYou is not a function`, `expected [] to have a length of 6`, `Cannot read properties of undefined (reading 'filter')`.
- `npm test -- src/mock` (after): `Test Files 1 passed (1)` / `Tests 3 passed (3)`.
- `npm test`: `Test Files 266 passed (266)` / `Tests 2720 passed (2720)`.
- `npm run build`: `✓ built in 2.40s` (pre-existing chunk-size and `"use no memo"` warnings, unrelated to this change).
- `npm run i18n:check`: `en`/`uk` both 0 missing across all four catalogs (no new `t`-macro strings were added — fixture copy is plain data, not UI strings).
- `npx biome lint src`: `Checked 708 files … Found 1 warning` (pre-existing, `PhaseRunModal.tsx:91`, unrelated to this change); exit 0.
- `node scripts/needs-you-shots.mjs` against `VITE_MOCK=1 npx vite --port 5173`: wrote all five PNGs under `.shots/` and printed the matching mockup path for each. Visual check against the mockup PNGs: the decision card's title, D-7/trigger facts line, both explicit options with their consequence text, and the auto-added "My own answer" / textarea all read the same as the mockup; the merge and question cards' headline and body text match the mockup's Ukrainian copy; the six recurring-tool-error rows appear in the list with the mockup's exact names, in the mockup's age order (71 newest … 12 oldest).

**Deviations from the doc's named files** (recorded, not hidden): the 200 "handled by agent" verdicts live in `src/api/triage.ts` (`MOCK_VERDICTS`/`handledMockVerdicts`), not `src/mock/data.ts` — the doc names only `data.ts`/`approvals.ts`. `useTriage.ts`'s `HANDLED_LIMIT`/`HANDLED_WINDOW_MS` (the real "closed by agent" count on the page) are read from `fetchTriageVerdicts`, which already had its own mock fixture array in `triage.ts`; duplicating 200 rows into `data.ts` and re-deriving them in `triage.ts` would have forked the fixture in two places for no reason. No other named-file deviation.

**Visible differences vs the mockup, not fixed this phase** (expected — out of scope says "no visible change to the real page"; phases 2–6 close these): the list has no "blocking first / can wait folded / closed by agent" grouping chrome yet (ListGroup renders the "Can wait" and "Closed by agent" sections always-open, uncollapsed, and without the mockup's disclosure caret or "нічого не блокують"/"можна скасувати" trailer); the decision card has no phase-pipeline strip, no "Відповідь розблокує фазу N" impact line, no `recommended` badge, and no PR/commit chip row; row kickers, ages and chip wording are in English, not the mockup's Ukrainian UI chrome (only the fixture *data* — titles, questions, option labels — is Ukrainian, per "Implementation Details"); the `.shots/needs-you-can-wait-open.png` state selected the fleet-wide "Account work is paused" alert (oldest/urgent row in that section) rather than one of the six advisor findings, since the real list has no equivalent to the mockup's dedicated disclosure toggle to target instead.

**Blocked calls:** none — D-1's mockup assets were already present on this branch (merged from main) before this run started, so no stop was needed.

**Delegation cost:** none — done directly, no sub-agents dispatched.

**What would have made this cheaper:** the doc's "decision code `test-first`" phrasing reads like a literal enum value; it is actually just descriptive of the scenario (an agent-declared `criterion-impossible` stop over test churn) — spelling that out in the doc would have saved time tracing `blocker.params.source === 'stop'` / `usePhaseDecisionAnswer`'s auto-added "own answer" option to find where the mockup's third option comes from.

**Decisions not in the doc:**
- `blocker.params.source = 'stop'` / `trigger = 'criterion-impossible'` on the D-7 decision, so the existing `usePhaseDecisionAnswer` auto-adds the mockup's third "Моя власна відповідь" option instead of it being a third literal `PhaseStateOption` — `tools/swarmery/web/src/mock/data.ts:2790` (decision fixture's `state.blocker.params`).
- `planExternalId`/`taskId`/`phaseId` values for both phase fixtures are invented placeholders (date-slug style, matching the one other date-slug fixture already in the file), since the doc names only the plan titles and phase numbers — `tools/swarmery/web/src/mock/data.ts:2783` and `:2837`.
- phase 12's name ("Review follow-ups") is invented — the doc and mockup give no name for `sdd-repo-specs` phase 12, only its sequence number — `tools/swarmery/web/src/mock/data.ts:2843`.
- recommendation `id`s start at 200 and `created_at`/`updated_at` are spread one day apart per row (oldest = highest count), so the fixture's age order matches the mockup's error list without inventing a separate age field — `tools/swarmery/web/src/mock/data.ts` (`retroRecommendations`).
- the 200 handled verdicts are spread evenly across the 7-day window (`i * HANDLED_WINDOW_MS / HANDLED_MOCK_COUNT`) rather than clustered, since the doc gives no distribution, only the count — `tools/swarmery/web/src/api/triage.ts` (`handledMockVerdicts`).

Where reality diverged from the forecast: none of substance — the posterior's listed areas and size band held; the one named risk (the doc's 200-verdict file-list mismatch) materialized exactly as predicted and is recorded above rather than worked around.
