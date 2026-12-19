# Phase 4 — The decision card: headline, evidence, pipeline, options with consequences
Status: Pending
**Covers:** SC-4
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2, 3 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation, pixel-level match to the mockup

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

- [ ] First commit holds only test files, and `npm test -- src/pages/needsYouSnooze.test.ts` fails on it
- [ ] `npm test -- src/pages/needsYouSnooze.test.ts` passes: a snoozed item is hidden for 60 minutes and back after
- [ ] `npm test -- src/pages/NeedsYou.test.tsx` passes: the decision card shows the headline as `h1`, the evidence chips, the pipeline, the unblock sentence, the recommended badge on the recommended option preselected, the textarea only for the own answer, the agent text folded
- [ ] Screenshots `needs-you-decision.png` and `needs-you-decision-own-answer.png` match the mockup's detail pane; remaining differences listed in the Completion Report
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: the phase branch of the detail pane and possibly `DecisionCard.tsx` (shared with approvals): its other callers get a snapshot test before the change.

## Notes

Mockup: `mockup/needs-you.html?opt=2&agentOpen=true`.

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

## Completion Report
