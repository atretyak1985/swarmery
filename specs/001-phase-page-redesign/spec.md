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
- [ ] **SC-9** — The mockup is in the plan (`mockup/`), the app has one card component matching its cards, and mock mode serves a phase whose screenshots are comparable to the mockup's per tab.
- [ ] **SC-10** — Header, pipeline card and tab bar match `mockup/tab-overview.png` above the tab body: 28px title, state line with the live-run link, actions beside the title, the pipeline as a titled card with spent / runs / forecast between header and tabs, 14px tabs; no model picker or numbers strip in the page body.
- [ ] **SC-11** — The Overview tab has the mockup's blocks in its order: «Що робить ця фаза», «Варто перевірити», «Критерії приймання» (one segment per criterion, three group tiles) and, aside, «Прогноз і факт» (duration bar, confidence meter, zones, risks), «Запуски» (mini timeline), «Залежності» (chips and the next-phase sentence).
- [ ] **SC-12** — The Criteria tab matches `mockup/tab-crit.png`: one card with status note, legend, counted filter chips, group headers with count and hint, rows with command chip, evidence and class tag.
- [ ] **SC-13** — The Runs tab matches `mockup/tab-runs.png`: a timeline card with one row per run on a time axis and totals, the table with colour squares and role names, and a live-run card with activity histogram, last agent message and changed files.
- [ ] **SC-14** — The Forecast tab matches `mockup/tab-forecast.png`: two columns, Ukrainian deviation table, files plan-vs-change card, risks with status and similar phases in the aside; the raw prior is folded.
- [ ] **SC-15** — The Document tab matches `mockup/tab-doc.png`: contents card with file name and age, article card with meta line and edit button, criteria as one link to the Criteria tab, prompt folded with its line count.
- [ ] **SC-16** — For each of the five tabs a side-by-side image app vs mockup is in `mockup/compare/`, every remaining difference is written down, and the operator confirms on real phases.
