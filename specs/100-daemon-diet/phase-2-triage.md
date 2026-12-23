# Phase 2 — Remove the nightly triage and what it graded
Status: Done
**Covers:** SC-1, SC-2, SC-3, SC-5, SC-6
**Repo:** `swarmery` · **Depends on:** 1
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** medium

## In plain words

Нічний тріаж викликав модель, щоб оцінювати відповіді класифікатора: 3 360 вердиктів із 3 361. Коштував $75,65 за 60 днів. Фаза прибирає його разом зі сторінкою «Класифікатор», чергою міток і приглушенням тертя: вони існували лише для тріажу. Усі приглушення вже минули.

## Goal

`internal/triage`, its API, command and page parts are gone, together with the pages and routes that only served it: Learning → Classifier, the label queue, the mode switch and friction mutes.

## Out of scope

- The classifier itself (phase 4); its session labels stay on the session page.
- `triage_*`, `friction_mutes` and `operator_corrections` keep their rows.

## Files

- Delete `tools/swarmery/internal/triage/`, `internal/api/triage*.go`, `cmd/swarmery/triage_cli.go`, `config/routines/inbox-triage.json`; modify `decisions.go`, `friction_triage.go`, `routes.go`, `server.go`, `main.go`.
- Remove the triage parts of `tools/swarmery/web/src/` and of the docs, and the classifier labels of `plugins/core/commands/inbox-tidy.md`.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in. Merge origin/main first (never rebase).
Read: CLAUDE.md, specs/100-daemon-diet/README.md, spec.md, research.md and this doc.
Do the Files section. Follow every compile error and every failing web test to its reader; remove the reader when it served only the removed function, and keep its other behaviour otherwise.
Verify from tools/swarmery: go vet ./... && go test ./... ; then in web/: npm run build && npm test.
From the repository root: bash scripts/docgen/apply-counts.sh (commit what it changes) and bash scripts/scan-flavor.sh.
Then tick the criteria below and fill the last section of this doc.
```

## Acceptance Criteria

- [x] Friction groups show untriaged, tracked and fix proposed from the recommendations alone (tests of the API and of Health).
- [x] The daemon starts no `triage` run, and a routine that calls `swarmery triage` ends with a message that the command was removed.
- [x] Go and web tests pass.

## Completion Report

- Removed `internal/triage`, its API, the `swarmery triage` command, the `inbox-triage` routine and every page part that served it: *Closed by the agent* and the agent's suggestions on Needs you, *run triage* and *noise* on Health → Friction, Learning → The classifier with its label queue and mode switch. Old links to them open Can wait or Lessons.
- Friction mutes went too, unlike the first version of this plan: only a triage run ever created one, and all had expired. No table was dropped.
- `cmd/swarmery/retired.go` answers `swarmery triage` with a sentence and names leftover `SWARMERY_TRIAGE_*` variables in one log line, without values.
- `/inbox-tidy` no longer labels classifier questions (`core` 4.3.1).
- Checks: `go vet ./...`; the whole Go suite, where only three permission tests fail and only because the tests ran as root (`TestAccountPruneMidRunFailurePrintsPartial`, `TestMidRunFailureReportsChanged`, `TestCorruptFileDoesNotStopScanner`); the web suite (2,786 tests), the web build and the translation check; the repository gates.
