# Spec — remove daemon functions that change nothing

## Why

The daemon has 134 internal packages and about 240,000 lines of Go without tests. Data for 60 days (24 October to 23 December 2026, one operator's machine) shows functions whose result nobody and nothing acted on. They still have to be tested, migrated, reviewed and, for two of them, paid for. The operator approved removing them on 2026-12-23.

## What

The daemon loses the shadow classifier, the nightly triage, the Improve proposals with their trial runs and retro analyses, and two packages whose tables are empty. Everything an operator uses today stays. The dashboard starts counting which pages are opened, so that the next removal rests on data.

## Out of scope

- Lessons, recommendations, the watchdog, review, verification, the phase router and accounts: the data shows they act, or their effect is not measured yet.
- Pages without traces in the database (economics, memory, GitHub inbox, Serena, Graphify, playbooks): decided after a month of page counts.
- Splitting `internal/api`: it makes changes easier but removes no code.
- Dropping tables that hold rows.

## Acceptance criteria

- [x] **SC-1** — Phases, plan runs, the board, routines, the Inbox, lessons and recommendations behave as before: the whole Go and web suites pass, and a phase that stops, asks, continues or finishes takes the same path as before the removal.
- [x] **SC-2** — The non-test Go code of `tools/swarmery` is at least 14,000 lines smaller than at `debb5b9`.
- [x] **SC-3** — The daemon starts no model call for triage, classification, Improve proposals, trial runs or retro analysis.
- [x] **SC-4** — A daemon whose service still sets a variable of a removed function, or passes a removed flag, starts normally and logs one line that names it.
- [x] **SC-5** — No removed page, button or command is reachable from the dashboard, and no page calls a removed route.
- [x] **SC-6** — Tables that hold rows of removed functions stay in the database unchanged, so a revert restores the function with its history.
- [x] **SC-7** — The daemon counts dashboard page openings by route pattern and day, in the local database only, with no identifiers, query strings or content.
