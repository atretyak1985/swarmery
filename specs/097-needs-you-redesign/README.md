# «Потребує вас» redesign: blocking first, a decision card that leads with the question
**Started:** 2026-12-19 · **Status:** active

## In plain words

Сторінка «Потребує вас» показує все, що чекає на вас, але читати її важко: довгий плаский список, де сотні повторюваних помилок стоять нарівні з рішенням, яке зупинило фазу, а картка рішення починається з довгого англійського тексту агента. Після цього плану зверху списку буде тільки те, що блокує роботу, і на кожній картці видно, що саме вона блокує. Решта згорнута, а однакові помилки зведені в один рядок. Картка рішення почнеться з короткого питання українською, покаже докази, смугу етапів фази і що розблокує відповідь, а варіанти матимуть наслідок і позначку «рекомендовано». Макет лежить у плані (`mockup/`), і кожна фаза кладе свій скріншот поруч зі скріншотом макета.

## Objective

Rebuild `tools/swarmery/web/src/pages/NeedsYou.tsx` (list and phase/merge/question cards) to match the approved mockup in `specs/097-needs-you-redesign/mockup/` (claude.ai artifact "Макет сторінки фази", artboard «Потребує вас (новий)»), with the daemon supplying the short headline, evidence and recommendation the card needs.

## Architecture decisions

- **D-1 — The mockup is in the repo and is the spec for the look.** `mockup/needs-you.html` (clickable, state from the URL) and five PNGs; each phase compares its screenshot (`tools/swarmery/web/scripts/needs-you-shots.mjs`, mock mode) with the mockup's.
- **D-2 — Headline, evidence and recommendation come from the daemon, by rule.** `internal/phasestate` adds `headline`, `evidence[]` and option `recommended` (phase 3), templates per decision code over facts it already has; no model call, no schema change.
- **D-3 — Impact is computed on the client.** «блокує N фази» and «розблокує фазу N → …» come from the epic DTO's `dependsOn` (`needsYouListModel.ts`), no new endpoint.
- **D-4 — Snooze is per browser.** «відкласти на 1 год» hides an item in localStorage for an hour, the same mechanism as the reply Dismiss; nothing changes on the daemon.
- **D-5 — The pipeline is reused.** The decision card renders `pages/plans/PhasePipeline.tsx` (plan 001) for the item's phase.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Mockup in the repo and comparable mock items | `phase-1-mockup-harness.md` | — |
| 2 | The list: blocking first, the rest folded, repeats merged | `phase-2-grouped-list.md` | 1 |
| 3 | Phase decisions carry a short headline, evidence and a recommended option | `phase-3-decision-facts.md` | 1 |
| 4 | The decision card: headline, evidence, pipeline, options with consequences | `phase-4-decision-card.md` | 2, 3 |
| 5 | Merge-only and question cards in the same style | `phase-5-merge-and-question.md` | 4 |
| 6 | Design gate: side-by-side with the mockup | `phase-6-design-gate.md` | 5 |

Critical path: 1 → 3 → 4 → 5 → 6. Phases 2 and 3 run in parallel after 1.

## Risks

- `NeedsYou.tsx` is 1600 lines: phase 2 moves the list into `NeedsYouList.tsx` and phase 4 the phase card into `NeedsYouPhaseDecision.tsx`, each in its own commit, to keep diffs reviewable.
- Keys (j/k/e/x, `?item=`, `?section=`) and old Inbox URLs must keep working: covered by the existing `NeedsYou.keys.test.tsx` and a URL case in phase 2.
- `DecisionCard.tsx` is shared with approvals: phase 4 snapshots its other callers before changing it.
- i18n: every new string needs a `uk` translation or `src/i18n/literals.test.ts` fails.

## Definition of Done

- All six phases done; `cd tools/swarmery && make build && make test` and `cd tools/swarmery/web && npm test` green.
- `mockup/compare/` holds a side-by-side image for each of the five mockup states with no unexplained difference.
- [MANUAL] the operator opens «Потребує вас» with real items and confirms it matches the mockup.

## Constitution check

- C-1 Vendor neutrality — дотримано: only `tools/swarmery/**` and `specs/` change, outside `plugins/**`.
- C-2 Graduation rule — дотримано: no plugin components added or moved.
- C-3 Template resolution — дотримано: no templates involved.
- C-4 Plugin semver — дотримано: no plugin changes, so no bump.
- C-5 Operator gates — дотримано: each phase lands through a PR the operator merges.
- C-6 Plans in specs/ — дотримано: this plan lives in `specs/097-needs-you-redesign/`.

## Artifacts

- `spec.md` — SC-1…SC-6.
- `mockup/` — the approved mockup, exported (D-1).
