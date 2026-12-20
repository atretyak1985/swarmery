# Phase 5 — Merge-only and question cards in the same style
Status: Pending
**Covers:** SC-5
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 4 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation, pixel-level match to the mockup

## In plain words

Дві інші картки макета: «Робота готова, лишилося тільки злиття» з однією великою кнопкою і питання автопілота з короткими варіантами. Ця фаза доводить їх до того самого вигляду, що й картку рішення.

## Goal

Make the merge-only phase card and the question card match `mockup/merge.png` and `mockup/question.png`.

## Out of scope

- Approvals and the other kinds keep their cards; only their header typography follows the new eyebrow + `h1`.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/NeedsYou.tsx` (`PhaseNextStep`, `QuestionDecision`) — merge-only: blue pill «злиття» eyebrow, `h1` «Робота готова, лишилося тільки злиття», one sentence of facts («Усі N автоматичних критеріїв пройдені, рев'ю без зауважень. Гілку ще не надіслано, тому PR немає.»), one primary button «Надіслати гілку й відкрити PR», link «відкрити фазу →»; question: brand pill «питання», `h1` the question, options as the same cards as phase 4, «Відповісти» primary.
- Modify `NeedsYou.test.tsx`, locales.
- Carry-over (see Notes): the list column in `tools/swarmery/web/src/pages/NeedsYou.tsx` (and `needsYouListModel.ts` if needed). These are phase 2 Files-section items that its verify found missing.

## Implementation Details

Reuse the option card from phase 4.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-5), this doc, and specs/097-needs-you-redesign/mockup/README.md.
DESIGN SOURCE: specs/097-needs-you-redesign/mockup/ — open needs-you.html?sel=1 (file://, no network) and read mockup/merge.png and mockup/question.png. Match block order, headings, card shape, typography and colours exactly; take data from the real item. Colour map is in mockup/README.md. Before you finish, run `node tools/swarmery/web/scripts/needs-you-shots.mjs` (phase 1) and put the app screenshot next to the mockup one; list every visible difference you did not fix in the Completion Report.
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

Phase 4.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/NeedsYou.test.tsx` fails on it
- [ ] `npm test -- src/pages/NeedsYou.test.tsx` passes: the merge-only card has one primary action and the facts sentence; the question card uses the option cards
- [ ] Screenshots `needs-you-merge.png` and `needs-you-question.png` match the mockup; remaining differences listed in the Completion Report
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] Carry-over: `npm test -- src/pages/NeedsYou.test.tsx` passes cases for the list column — each blocking row has its outlined kind pill (рішення/злиття/питання/збій), the header subline reads «N блокують роботу · M можуть зачекати», the footer reads «j/k вибір · 1–3 варіант · ⏎ відповісти», and the fold rows read «Можуть зачекати · M» with «нічого не блокують» and «Закрито агентом · N» with «можна скасувати» (uk locale)
- [ ] Carry-over: the screenshots `needs-you-decision.png` and `needs-you-can-wait-open.png` match the mockup's LIST column (`mockup/decision.png`, `mockup/can-wait-open.png`); remaining differences listed in the Completion Report
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: two card components inside `NeedsYou.tsx`.

## Notes

Mockup: `mockup/needs-you.html?sel=1`.

### Carry-over from phase 2 (merged as PR #1030 with its verify failing on the list column)

Phase 2's independent verify found these Files-section items missing from the app's list column. Finish them here, against `mockup/decision.png` and `mockup/can-wait-open.png` (list column, left):

- No outlined kind pill on rows (рішення red, злиття blue, питання/дозвіл brand, збій red). Rows still show the old one-line mono sentence ("A decision waits for your answer", "Only the landing is left — push and open a PR", "Question").
- The footer still reads "j/k select · e focus action · o → open · ← list · 1–5 places · [ ] \ panels" instead of «j/k вибір · 1–3 варіант · ⏎ відповісти».
- The header subline still reads "3 blocked on you · 8 can wait · oldest first" instead of «N блокують роботу · M можуть зачекати».
- The fold rows lack the bare «Можуть зачекати · M» label with the right-aligned note «нічого не блокують», and «Закрито агентом · N» with «можна скасувати». The old long labels were kept.
- Rows keep the old layout (title truncated, project tag inline) instead of: title 13.5px medium, then the `plan › фаза N` mono ink-dim line, then the impact line (red when it stops a phase others wait on), with the selected row `bg-surface2` + 2px brand left edge.
- The merged repeats entry lacks «за 7 днів · радник помітив» and the mockup's spacing.
- The mock epics have no entry for the mockup's plan, so «блокує 3 фази» never shows on the decision row in the screenshot. Add the epic to `web/src/mock/data.ts` (phase 1's fixtures) so that the impact line renders.

Keep the keys (j/k/e/x, `?item=`, `?section=`) working: `NeedsYou.keys.test.tsx` must stay green. Every new string needs en+uk (`npm run i18n:check`).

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
