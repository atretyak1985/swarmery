# Phase 2 — The list: blocking first, the rest folded, repeats merged
Status: Pending
**Covers:** SC-2
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 1 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** medium
**Quality:** standard — presentation, pixel-level match to the mockup

## In plain words

Список ліворуч зараз довгий і плаский: усе однаковими рядками, а 214 повторюваних помилок займають місце нарівні з тим, що справді зупинило роботу. Після цієї фази зверху буде «Блокують роботу · N» з картками, де видно тип, вік, план і фазу та що саме це блокує («фазу зупинено · блокує 3 фази»). «Можуть зачекати» згорнуті, а однакові помилки зведені в один рядок з лічильниками. «Закрито агентом» теж згорнуто. Для злиття кнопка «надіслати гілку й відкрити PR» стоїть просто в списку.

## Goal

Make the list column match the mockup.

## Out of scope

- The detail pane (phases 3–4).
- Keys j/k/e/x keep working over the new order.

## Files to Create / Files to Modify

- Modify `tools/swarmery/web/src/pages/NeedsYou.tsx` — header «Потребує вас» + mono subline «N блокують роботу · M можуть зачекати» + filter field; one section «БЛОКУЮТЬ РОБОТУ · N» (brand mono label) replacing «Decide here» / «Open & tick by hand» as separate headings; each row = kind pill outlined in its colour (рішення red, злиття blue, питання/дозвіл brand, збій red), age right, title 13.5px medium, `plan › фаза N` mono ink-dim, impact line (red when it stops a phase other phases wait on, else ink-dim), selected row `bg-surface2` + 2px brand left edge; a merge-only phase row carries the button «надіслати гілку й відкрити PR» (runs the same action as the card).
- «Можуть зачекати · M» — a toggle row (▸/▾, right note «нічого не блокують»), closed by default; inside, advisor findings of the same kind and rule merge into one entry («Повторювані помилки інструментів · 6 типів · 214 разів за 7 днів») with one line per error and its count; other later items as rows.
- «Закрито агентом · N» — a toggle row with right note «можна скасувати», closed by default; inside, the existing handled rows.
- Footer keys «j/k вибір · 1–3 варіант · ⏎ відповісти».
- Create `tools/swarmery/web/src/pages/needsYouListModel.ts` + test — `impactLine(item, epics)` (counts phases that transitively depend on the item's phase), `mergeRepeats(laterItems)`.
- Modify `NeedsYou.test.tsx`, `NeedsYou.keys.test.tsx`, locales `en/uk`.

## Implementation Details

The impact count uses the epic DTO the Plans page already fetches (`api.epics`), cached per page load; no new endpoint.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>. First `git fetch origin main && git merge origin/main` (a merge, never a rebase).
Read first: CLAUDE.md, this plan's README.md and spec.md (SC-2), this doc, and specs/097-needs-you-redesign/mockup/README.md.
DESIGN SOURCE: specs/097-needs-you-redesign/mockup/ — open needs-you.html?waitOpen=true (file://, no network) and read mockup/decision.png and mockup/can-wait-open.png. Match block order, headings, card shape, typography and colours exactly; take data from the real item. Colour map is in mockup/README.md. Before you finish, run `node tools/swarmery/web/scripts/needs-you-shots.mjs` (phase 1) and put the app screenshot next to the mockup one; list every visible difference you did not fix in the Completion Report.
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

Phase 1.

## Acceptance Criteria

- [ ] First commit holds only test files, and `npm test -- src/pages/needsYouListModel.test.ts` fails on it
- [ ] `npm test -- src/pages/needsYouListModel.test.ts` passes: phase 4 with 5, 6, 7 depending on it gives «блокує 3 фази»; six recurring-error findings merge into one entry totalling 214
- [ ] `npm test -- src/pages/NeedsYou.test.tsx` passes: one «Блокують роботу» heading, «Можуть зачекати» and «Закрито агентом» closed by default, the merge row carries its inline button
- [ ] `npm test -- src/pages/NeedsYou.keys.test.tsx` passes unchanged in behaviour (j/k move over blocking rows, then into opened lower sections)
- [ ] Screenshots `needs-you-decision.png` and `needs-you-can-wait-open.png` match the mockup's list column; remaining differences listed in the Completion Report
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: the list half of `NeedsYou.tsx` (1600 lines): move the list into `NeedsYouList.tsx` first, in its own commit after the tests.
- `?section=later|handled` and old Inbox URLs must still open their row: the section opens itself when the URL names a row in it.

## Notes

Mockup: `mockup/needs-you.html?waitOpen=true`.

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
