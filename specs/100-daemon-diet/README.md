# Remove daemon functions that change nothing
**Started:** 2026-12-23 · **Status:** active

## In plain words

Демон великий, і частина його коду за два місяці ні на що не вплинула. Класифікатор відповідав понад 18 тисяч разів лише для спостереження. Нічний тріаж платно оцінював ці відповіді. Improve не дав нічого нового з жовтня. План прибирає ці функції та два порожні пакети, близько 16 тисяч рядків. Уроки, поради, рев'ю, перевірки й запобіжники лишаються. Дані в базі теж лишаються, тому кожне видалення можна скасувати. Окремо з'являється лічильник відкриттів сторінок, щоб наступне рішення спиралося на факти. Головний ризик у четвертій частині: класифікатор вбудований у завершення фаз, тому поведінку спершу закріплюють тести.

## Objective

Remove the daemon functions that acted on nothing in 60 days, without changing anything the operator uses, and start measuring page use for the next decision.

## Architecture decisions

- **D-1 — Remove, not switch off.** A switched-off function still has to compile, pass tests and follow every refactoring. Git is the way back.
- **D-2 — Tables with rows stay.** Migrations are append-only and the history is small. Dropping them would make the removal irreversible (SC-6).
- **D-3 — Friction mutes go with triage.** Only a triage run ever created one (there is no operator action for it), each lasted 30 days and the last was made on 14 October, so none is active. `internal/api/friction_triage.go` keeps the states that come from recommendations. The rows stay (D-2).
- **D-4 — The end of a run is pinned before the classifier goes.** `internal/phaserun/service.go` and `internal/planrun/service.go` get tests for every end state first; the removal must keep them green.
- **D-5 — Old settings never stop the daemon.** One list of retired variables and flags in `cmd/swarmery` is checked at start and logged once (SC-4).
- **D-6 — Page counts hold a known pattern, a day and a number.** Nothing else, and nothing leaves the machine (SC-7).

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Remove the two packages whose tables are empty | `phase-1-empty-packages.md` | — |
| 2 | Remove the nightly triage and what it graded | `phase-2-triage.md` | 1 |
| 3 | Remove Improve proposals, trial runs and retro analysis | `phase-3-improve.md` | 2 |
| 4 | Remove the shadow classifier | `phase-4-classifier.md` | 3 |
| 5 | Count which pages are opened | `phase-5-page-counter.md` | — |

Critical path: 1 → 2 → 3 → 4. Triage goes before Improve because accepting a triage verdict starts an Improve run. Phase 5 is independent.

## Risks

- **Phase 4 touches how runs end.** D-4 pins the behaviour first, and the phase has review on.
- **A routine may call a removed command.** The command answers with a clear message instead of an unknown-command error.
- **The classifier was configured on purpose.** The operator decided to remove it on 2026-12-23, knowing that.
- **The daemon stays large.** This is about 7% of its Go code. The rest works, or needs the measurements of phase 5 and of lessons.

## Definition of Done

- All five phases done; `make build && make test` in `tools/swarmery` and `npm test` in `web/` are green.
- [MANUAL] After the update on the operator's machine, one real phase runs to the end and the log names the retired variables once.

## Next waves

- After a month: decide on pages nobody opened.
- Lessons: a way to measure their effect for more than 13 of 130.

## Constitution check

- C-1 Vendor neutrality — complies: nothing under `plugins/**` gains a name.
- C-2 Graduation rule — complies: no plugin component is added or moved.
- C-3 Template resolution — complies: no templates involved.
- C-4 Plugin semver — complies: a plugin is touched only if it names a removed command, with its bump.
- C-5 Operator gates — complies: each phase lands through a PR the operator merges.
- C-6 Plans in specs/ — complies: this plan lives in `specs/100-daemon-diet/`.

## Artifacts

- `spec.md` (SC-1 to SC-7), `research.md`, `checklists/requirements.md`, `manifest.json`.
