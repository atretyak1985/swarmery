# Spec — Phase page redesign

## Why

The phase page is the operator's main view of a phase, and today it reads poorly: a boxed "Why it is stuck" block on every tab even while an agent simply works, raw key-value forecast data, runs hidden behind a fold, criteria as an undifferentiated list, and story / plain words split over two tabs.

## What

A pipeline strip, five tabs and visual forms for criteria, runs and forecast-vs-actual, as in the approved mockup.

## Acceptance criteria

- [ ] **SC-1** — The phase page shows a six-step pipeline strip (dependencies, tests first, implementation, verification, review, landing) under the header, each step marked done / active / blocked / waiting / skipped / off, for every phase state `PhaseState.blocker` can report.
- [ ] **SC-2** — The page has five tabs (`overview`, `criteria`, `runs`, `forecast`, `doc`); every old slug (`story`, `plain`, `review`, `report`, `edit`) opens its new tab.
- [ ] **SC-3** — The Overview tab shows the goal with a plain-words / technical toggle, a compact criteria summary, the deviations ("варто перевірити") card, and a side column with forecast-vs-actual, runs and dependency summaries.
- [ ] **SC-4** — The Criteria tab groups criteria by class (auto, manual, land), shows a segmented progress bar, filters by class, renders the criterion's command as code on its own line and shows one evidence line per criterion.
- [ ] **SC-5** — The Runs tab shows a timeline of the phase's runs, a table (model, duration, cost, tokens, criteria before → after, outcome) and the review findings and decisions under the run they belong to.
- [ ] **SC-6** — The Forecast tab shows forecast vs actual as a table and lists the forecast's files marked planned-and-changed / planned-untouched / changed-outside-plan, from `GET /api/epics/{taskId}/phases/{phaseId}/files`.
- [ ] **SC-7** — The Document tab shows a table of contents, the rendered doc with the agent prompt collapsed, and a visible stub when `## Completion Report` is empty; editing opens the existing editor.
- [ ] **SC-8** — `make build`, `make test` and the web suite are green, and every new string has a `uk` translation.
