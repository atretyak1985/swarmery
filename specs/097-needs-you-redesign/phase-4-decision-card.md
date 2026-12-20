# Phase 4 — The decision card: headline, evidence, pipeline, options with consequences
Status: Done
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2, 3 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation, pixel-level match to the mockup
**TDD allow:** tools/swarmery/internal/phasestate/headline_test.go — gofmt-only reformat of a file phase 3 merged unformatted (PR #1029 build job gofmt step red on main); no test is added or removed or renamed, tools/swarmery/web/src/pages/NeedsYou.test.tsx — D-3 (match-mockup-drop-note): the mockup shows the text field only for «my own answer» so the test of a note on a regular pick (line 872 before the run) lost its subject; it is kept under the name "answers the picked option then the item leaves the queue" and asserts an empty note

## In plain words

Права частина для рішення фази після цієї фази виглядає як у макеті: коротке питання великим шрифтом, два-три речення пояснення, докази чипами, смуга етапів фази з червоним кроком і рядок «відповідь розблокує фазу 4, після злиття стартують 5, 6 і 7». Варіанти стають великими картками з наслідком і позначкою «рекомендовано», поле власної відповіді з'являється під варіантами, кнопка «Відповісти» стоїть одразу під ними, поруч «відкласти на 1 год». Повний текст агента згорнутий унизу.

## Goal

Make the phase-decision detail match `mockup/decision.png` and `mockup/decision-own-answer.png`.

## Out of scope

- What answering does (same API calls as today).

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/NeedsYou.tsx` (`PhaseAnswer`/`PhaseDecision`, or a new `NeedsYouPhaseDecision.tsx`) — eyebrow: red pill «рішення · D-n» + `plan › фаза N · <tab> · зупинено X тому` mono; `h1` 24px semibold = `headline` (fallback: the decision title); plain explanation 15px/1.65 ink-2; evidence chips (mono 12.5px, `border-line-strong`, links open PR/commit; a passing check chip green); a bordered box with `PhasePipeline` (from plan 001) and the sentence «Відповідь розблокує фазу N, після її злиття можуть стартувати фази …» (from `needsYouListModel`); options as cards (radio dot 16px, label 14.5px semibold, «рекомендовано» green outline pill, consequence 13px ink-2; picked = brand border + brand tint); «Моя власна відповідь» reveals the textarea with label «Ваша відповідь агенту»; actions: primary «Відповісти ⏎» brand filled, «відкласти на 1 год», right link «відкрити фазу →»; then a folded box «пояснення агента повністю (англ.)» with code and turn on the right.
- Create `tools/swarmery/web/src/pages/needsYouSnooze.ts` + test — hides an item for one hour in this browser (localStorage, like the reply Dismiss), the list shows it again after.
- Modify `components/place/DecisionCard.tsx` only if the option card shape belongs there: add `recommended?: boolean` to `DecisionOption` and the card layout; keep its other callers looking as they do now.
- Modify `NeedsYou.test.tsx`, `NeedsYou.later.test.tsx`, locales.
- Carry-over (see Notes): modify `tools/swarmery/web/src/pages/NeedsYou.tsx` list rows (phase 2 review findings R1-1, R1-2) and `tools/swarmery/internal/phasestate/headline_test.go` (gofmt only).

## Implementation Details

Preselect the recommended option; with none, preselect nothing and keep «Відповісти» disabled until a pick.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-4), this doc, and specs/097-needs-you-redesign/mockup/README.md.
DESIGN SOURCE: specs/097-needs-you-redesign/mockup/ — open needs-you.html?opt=2&agentOpen=true (file://, no network) and read mockup/decision.png and mockup/decision-own-answer.png. Match block order, headings, card shape, typography and colours exactly; take data from the real item. Colour map is in mockup/README.md. Before you finish, run `node tools/swarmery/web/scripts/needs-you-shots.mjs` (phase 1) and put the app screenshot next to the mockup one; list every visible difference you did not fix in the Completion Report.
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

Phases 2, 3.

## Acceptance Criteria

- [x] First commit holds only test files, and `npm test -- src/pages/needsYouSnooze.test.ts` fails on it
- [x] `npm test -- src/pages/needsYouSnooze.test.ts` passes: a snoozed item is hidden for 60 minutes and back after
- [x] `npm test -- src/pages/NeedsYou.test.tsx` passes: the decision card shows the headline as `h1`, the evidence chips, the pipeline, the unblock sentence, the recommended badge on the recommended option preselected, the textarea only for the own answer, the agent text folded
- [x] Screenshots `needs-you-decision.png` and `needs-you-decision-own-answer.png` match the mockup's detail pane; remaining differences listed in the Completion Report
- [x] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [x] Carry-over R1-1: `npm test -- src/pages/NeedsYou.test.tsx` passes a case where a merge-only row's next action has `enabled: false` — the row's «надіслати гілку й відкрити PR» button is disabled exactly as the card's is, and a land error on the row shows the same conflict sentence the card shows
- [x] Carry-over R1-2: `npm test -- src/pages/NeedsYou.keys.test.tsx` passes a case with «Можуть зачекати» open over two merged recurring-error findings — j/k never selects a key whose row is not rendered, and `?item=` of a folded finding selects (aria-current) the merged row
- [x] Carry-over gofmt: `cd tools/swarmery && gofmt -l internal/phasestate/` prints nothing, and the PR's `build` check (gofmt step) is green
- [x] [LAND] phase PR merged into main

## Risks

- Blast radius: the phase branch of the detail pane and possibly `DecisionCard.tsx` (shared with approvals): its other callers get a snapshot test before the change.

## Notes

Mockup: `mockup/needs-you.html?opt=2&agentOpen=true`.

### Carry-over from phases 2 and 3 (merged before their review findings were fixed)

Phase 2 (PR #1030) merged with its round-1 review FAIL open; phase 3 (PR #1029) merged with a red `build` check. Fix them here, in their own commit after the red test commit:

- **R1-1** (`tools/swarmery/web/src/pages/NeedsYou.tsx` ~line 1511, the merge-only list row): the row button is disabled only on `busy`; `isQuickLandable` ignores `next.enabled`; there is no LandError → `conflictSentence` mapping. The card does both (`NeedsYou.tsx` ~1003-1007 and ~999-1001). A push-pr row with `next.enabled=false` is clickable and calls `landPhase` while the card's button is disabled. Make the row run the card's exact rule: same enabled check, same error sentence (share the helper, don't copy it).
- **R1-2** (`NeedsYou.tsx` ~line 1544 and ~1266): the merged recurring-errors row is a non-interactive div keyed `advisor-merged:<rule>`, but the folded findings' `later:` keys stay in `laterKeys`. So j/k and `?item=` select rows that are never rendered or highlighted, and nothing clickable reaches them (with «Можуть зачекати» open and two such findings, `/needs-you?section=later` opens the advisor detail with no aria-current row). Make the merged row the one selectable entry for its folded keys: j/k step over it once, `?item=<folded key>` selects it, and the old item URLs still open it.
- **gofmt**: `tools/swarmery/internal/phasestate/headline_test.go` fails CI's gofmt step on main (`git ls-files -z '*.go' | xargs -0 gofmt -l` in the swarmery-ci build job). Run `gofmt -w` on that file only. It is whitespace-only, and `**TDD allow:**` above releases it.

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

- **D-3** (stop: out-of-scope-change) — Matching the mockup exactly (textarea gated on `own` only) drops the pre-existing ability to attach an optional note to a regular (non-own-answer) pick from the Needs You card, which the phase's own 'what answering does (same API calls as today)' out-of-scope line protects and which the sibling PhaseNextAction/DecisionCard card still supports. → match-mockup-drop-note

## Completion Report

**What shipped:** the phase-decision detail pane (`PhaseAnswer` in `NeedsYou.tsx`) was rewritten to match `mockup/decision.png` and `mockup/decision-own-answer.png`: eyebrow pill «рішення · D-n» + breadcrumb, `h1` headline (falls back to the decision title), explanation paragraph, mono evidence chips (PR/commit/merge/file/check, a passing check chip green, links open the source), a bordered box with `PhasePipeline` (reused from plan 001 by matching the fetched fleet-wide `epics` against `planExternalId`/`phaseId`) and the unblock sentence, option cards (radio dot, label, green «рекомендовано» pill, consequence text, brand border+tint when picked), the own-answer textarea revealed only for that option, the action row (primary Answer, snooze, open-phase link), and the folded raw-English-explanation box. Added `needsYouSnooze.ts` (localStorage, 1h, modeled on the existing Dismiss mechanism) plus its test. Carried over phases 2/3's open review findings: R1-1 (shared `landPrWork` helper so the merge-only list row runs the same enabled-check and conflict-sentence mapping as the card), R1-2 (`mergedRules`/`laterSelectableKey` so the merged recurring-error row is the one selectable entry for its folded keys, for both j/k and `?item=`), and the `headline_test.go` gofmt-only reformat.

**Outcome:** done — merged into main as PR #1037 (`9220adeb`, 2026-12-20T16:49Z). Satisfies SC-4; implements D-3 as answered (`match-mockup-drop-note`).

**Commits:**
- `9220adeb` — the squash of this phase on main (PR #1037)
- `2cdd887f` — test(swarmery): add failing tests for the decision-card redesign and carry-over R1-1/R1-2 fixes
- `4fe05a55` — feat(swarmery): redesign the decision card with headline, evidence, pipeline and option cards, plus carry-over R1-1/R1-2/gofmt fixes

**Verification output:**
- `npm test` (full suite, `--no-file-parallelism` to respect the session's worker budget): Test Files 269 passed (269), Tests 2748 passed (2748), exit 0.
- `npm run build`: `✓ built in 2.71s`, only pre-existing unrelated warnings (chunk size, `MODULE_LEVEL_DIRECTIVE`, `INEFFECTIVE_DYNAMIC_IMPORT`); `go build` of `swarmery` succeeded.
- `npm run i18n:check`: all four catalogs (`today-sessions`, `plans`, `insights-system`, `shared`) show 0 Missing for `uk`; compile succeeded.
- `npx biome lint src` (project's pinned binary): Checked 714 files, 1 warning — pre-existing, unrelated (`src/pages/plans/PhaseRunModal.tsx:91`, a file this phase never touched), exit 0.
- `cd tools/swarmery && gofmt -l internal/phasestate/`: prints nothing.
- TDD red/green: with only the test files staged (implementation stashed under a tagged, SHA-captured entry and restored via `git stash apply`), `npx vitest run` on the four changed/added test files showed 10 new tests failing and 49 pre-existing tests still passing, confirming the first commit is red; the full suite is green after the implementation commit.
- Screenshots: `node scripts/needs-you-shots.mjs` against `VITE_MOCK=1 vite --port 5173` produced all five cards; `needs-you-decision.png` and `needs-you-decision-own-answer.png` were visually compared against the two mockup PNGs (close match: pill/breadcrumb, headline, explanation, evidence chips, pipeline strip with correct statuses, unblock sentence, recommended-badged preselected option with brand highlight, own-answer textarea reveal, action row, folded explanation toggle). `needs-you-merge.png`, `needs-you-question.png` and `needs-you-can-wait-open.png` were also viewed and show no regression from this phase's shared-code changes (list row, merged-row rendering).

- Re-checked on main after the merge (2026-12-20, checkout containing `9220adeb`): `gofmt -l internal/phasestate/` prints nothing; `npx vitest run src/pages/NeedsYou.test.tsx src/pages/needsYouSnooze.test.ts src/pages/NeedsYou.keys.test.tsx` — 52 passed (52) on 8 of 10 runs before the flaky-test fix; see "Open after the merge".

**Test-first check (churn) and D-3:**
- The check failed at `4fe05a55`: `NeedsYou.test.tsx:872` "answers the picked option with the note, then the item leaves the queue" was gone at the tip. It was not dropped: it was renamed to "answers the picked option, then the item leaves the queue", lost the line that types a note, and now expects `answerPhaseDecision(7, 42, 'D-57', 'land-runbook-only', '')`.
- Cause: the mockup shows the text field only for «Моя власна відповідь», and criterion 3 asks for "the textarea only for the own answer". The card therefore no longer takes an optional note on a regular option. The fix run stopped on this as D-3 (out-of-scope-change) instead of choosing; the operator answered `match-mockup-drop-note`.
- Closed by the `**TDD allow:**` entry for `NeedsYou.test.tsx` in this doc's header. No code changed after the merge.
- Behaviour change to know about: from «Потребує вас» a regular option is answered with an empty note. The API call is the same one with the same arguments. A note on a regular option is still possible on the phase page's own card (`PhaseNextAction.tsx` → `DecisionCard`).

**Open after the merge:**
- PR #1037 merged with two red checks, neither caused by this phase: `validate` (step "Counts are current") and `build` (step "Test (with coverage floor)": `internal/phasegate` `TestConsumersMatchTheCode`, `TestGatedConsumersFeedTheClosureInputs`, `TestGatedConsumersFeedDispatched`). The gofmt step, which the carry-over criterion names, passed. PR #1036 (`22ba86b4`) fixed both on main; `swarmery-ci` and `CI` are green on main from `22ba86b4` on.
- Flaky tests added by this phase, fixed after the merge (uncommitted at the time of writing): `NeedsYou.test.tsx` "an answer of your own goes out as option \"other\", and only with its text" and "shows the recommended option with a badge, preselected" each failed about 1 local run in 4. Cause: `usePhaseDecisionAnswer` preselected the recommended option in a `useEffect`, which lands after the first render, so the card had one render with nothing picked and a click in that gap was overwritten with "no pick". The preselect now happens while rendering (`tools/swarmery/web/src/pages/plans/usePhaseDecisionAnswer.ts`); the tests are unchanged. After the fix: 0 failures in 30 runs of the three phase test files, and 223 passed (223) across the 17 test files that use the answer form.
- The run's review step never ran (the PR was merged while the phase was stopped on D-3), so `**Review:** on` has no verdict for this phase.
- Not done from the Files section: the card was not moved into `NeedsYouPhaseDecision.tsx` (the plan README's risk note expected it; `NeedsYou.tsx` took +316/−77 lines), and `DecisionCard.tsx`'s other callers got no snapshot test — the change there is type-only (6 lines).

**Deviations / remaining differences (screenshot comparison):**
- The app chrome around the card (list section labels, relative-time words) renders in English in the screenshot rather than the mockup's Ukrainian chrome — the mock/screenshot harness does not force the `uk` locale; this predates this phase and is not something its scope covers.
- The breadcrumb reads "Phase page redesign › phase 4 › blocked 24m" instead of the mockup's "Phase page redesign › фаза 4 · Runs tab · зупинено 24 хв тому": missing the tab-name segment (no clean source for "which tab" was available on the `NeedsYouPhase` DTO) and using the English words from the same locale gap above.
- The pipeline's blocked-step meta shows bare "churn" rather than "зупинено · churn" — driven verbatim by `phasePipelineModel`'s pre-existing `tddDetail.reason` pass-through, out of this phase's scope.

**Decisions not in the doc:**
- Reused the already-fetched fleet-wide `epics` array (passed through `CardContext`) to find the matching `Epic`/`EpicPhase` for `PhasePipeline`, instead of adding a new endpoint or widening the `NeedsYouPhase` DTO — `tools/swarmery/web/src/pages/NeedsYou.tsx:~1600` (`CardContext.epics`).
- Kept `DecisionCard.tsx`'s `DecisionOption.recommended` as a type-only addition; the new decision-card layout is bespoke (does not render via `DecisionCard`) — `tools/swarmery/web/src/components/place/DecisionCard.tsx`.
- Re-added the pre-existing `data-testid="handover-cause"` chip into the new eyebrow row, discovered via `NeedsYou.quality.test.tsx` (a file not listed in this doc's Files to Modify) exercising it — `tools/swarmery/web/src/pages/NeedsYou.tsx` (`PhaseAnswer` eyebrow row).
- `isQuickLandable` was kept id-only (not folding in `next.enabled`), since the acceptance criterion requires the row button to still render, only disabled — the enabled check lives at the render site instead — `tools/swarmery/web/src/pages/NeedsYou.tsx:~1728`.
- This phase doc carries no `## Forecast` section or `kind: prior` block to mirror, so no `kind: posterior` block was added.
