# Design gate — app next to the mockup (plan 001, phase 15)

Each PNG here puts the app on the left and the mockup's own `tab-<tab>.png` on
the right, on one 2900 px wide canvas. Made on 2026-12-20:

1. `VITE_MOCK=1 npx vite --port 5173` in `tools/swarmery/web`;
2. `CHROME_PATH=/opt/pw-browsers/chromium node scripts/phase-page-shots.mjs`
   (dark theme, Ukrainian, side panels folded, full panel height; the fixture
   is mock plan 7012 phase 13, the mockup's own example phase);
3. each pair joined by a throwaway Playwright page holding the two images.

The fixture's numbers are not the mockup's (its runs started hours ago, it has
5 of 9 criteria ticked, its plain-words text is a stub), so a different number
is not a difference. What is compared is block order, headings, card shape,
type sizes and colours.

## Every tab

Differences that show on all five pairs, left on purpose:

- **Header.** The app titles the page with the phase name alone (the
  breadcrumb already says «фаза 3 із 4»), puts «зупинити фазу» before
  «редагувати», and keeps its up/down/fold controls; the state sentence reads
  the daemon's own status words (`Виконується · виконується · 25m 1s`) instead
  of the mockup's hand-written «34 хв · крок «Реалізація»». Phase 9 settled
  these.
- **Pipeline step metas.** Only the steps the daemon has a fact for carry a
  second line (here «тести написано · перевірка після запуску»); the mockup
  draws a meta under every step from example data.
- **The slim state line** «Агент працює · відкрити запуск наживо →» sits
  between the tabs and the body (D-11: the full state card shows only when the
  operator must act; while a run is live this one line stays as the way to the
  run).
- **Durations** use the app-wide compact format (`6m`, `2h 10m`), not
  «6 хв»: `lib/sessionsView.compactSpan` is shared by every page and is not
  localised. Not changed here.
- **Fonts.** The mockup loads IBM Plex Sans / JetBrains Mono from Google
  Fonts; the app uses its bundled fonts. Font-only difference, noted, not fixed.

## Overview — matches

Same blocks in the same order: «Що робить ця фаза» with the plain/technical
toggle, the amber «Варто перевірити · 1», «Критерії приймання» with one
segment per criterion and three group tiles; aside «Прогноз і факт»,
«Запуски», «Залежності». Left:

- The worth-checking card shows the agent's sentence with its context lines;
  the mockup condenses it to a plain explanation plus the quote. The hit model
  carries no plain explanation, so none is invented.
- No SC chips under the goal: the mock plan has no `spec.md`, so there is
  nothing to chip. A plan with a spec shows them.

Fixed in this gate: run bars were all amber (now blue / grey / green by run
tone); «зони · змінено 0 з 6» ignored the live run's changed files and
disagreed with the Forecast tab (both now read `forecastFilesModel.areasTouched`).

## Criteria — matches

One card with the status note, 9-segment bar, legend, counted filter chips,
three groups with count and hint, per-row tag at the right. Left:

- Commands render as a `bg-surface2` chip on their own line (as phase 11's doc
  asks) rather than the mockup's inline amber text.
- A legend line under the list («автоматичні критерії перевіряє верифікатор ·
  [MANUAL] … · [LAND] …») and the «Відкрити в Рев'ю →» link on the land row are
  kept: they say who ticks what, which the mockup leaves to the group hints.

## Runs — matches, with one block added

Timeline card with role labels, totals note and five ticks; bordered table
with colour squares, roles and coloured results; «Запуск #3 зараз» with the
activity histogram, the last message and the changed files. Left:

- **The phase state card above the timeline.** On the Runs tab
  `PhaseStateBlock` renders in `detail` mode («Зараз», «Що зробив агент»,
  «Перевірки» — verify, review, test-first). The mockup has no such block, but
  it is where the operator acts on a verdict (accept, re-run a check), so it
  stays.
- **The «Стан» ledger under the owning run** (landing, PR, CI, review,
  criteria, guard) — D-4 moved the review content here; the mockup omits it.
- The owning run's result cell shows the actionable outcome chip
  («виконано · 5/9») instead of a plain «● іде · хід 37»: the chip opens what
  needs doing. The turn number is not on the session row.

## Forecast — matches

Deviation table «Що / Прогноз (DD.MM) / Факт зараз / Відхилення», «Файли:
план проти змін» with the three markers, aside «Ризики з прогнозу» and «Схожі
фази раніше» with the dot strip. Left:

- A risk's status is «○ ще не перевірено» or «● зачеплено змінами». The
  mockup's «перевіряється тестом SC-15 (червоний)» would need a link from a
  risk to a criterion that the forecast format does not carry.
- The closed «сирий прогноз і попередження» details at the bottom (the raw
  prior and its lints) is extra, kept so nothing the old tab showed is lost.

## Document — matches

Contents card with per-section notes, file name and age; article card with the
Covers / Depends on row and «редагувати»; criteria as one counted button;
prompt as «показати промпт · 64 рядки»; an empty Completion Report as the
dashed box. Left:

- Section headings come from the doc as written (English in this fixture,
  Ukrainian in the mockup's example doc).

Fixed in this gate: a doc whose heading reads «Acceptance criteria» (lower
case) rendered the raw `[x]` list instead of the button; headings now match
case-blind.
