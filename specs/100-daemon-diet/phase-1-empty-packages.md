# Phase 1 — Remove the two packages whose tables are empty
Status: Done
**Covers:** SC-1, SC-2, SC-4
**Repo:** `swarmery` · **Depends on:** —
**Verify:** normal
**Review:** off
**TDD:** off
**Effort:** medium

## In plain words

Два пакети демона ніколи не дали жодного рядка: імпорт результатів тестів агентів і картка-підказка відповіді. Ця фаза прибирає їх разом із командою, прапорцем і місцями, які їх читають. Вона найменша, тому йде першою й перевіряє спосіб: як прибирати функцію так, щоб старі налаштування не ламали запуск.

## Goal

`internal/evals` and `internal/replyextract` are gone, together with the eval import command, the `--reply-extract` flags' effect, and the readers of their empty tables.

## Out of scope

- No table is dropped.
- No change to `evals/` at the repository root (promptfoo suites).

## Files

- Delete `tools/swarmery/internal/evals/`, `tools/swarmery/internal/replyextract/`.
- Modify `tools/swarmery/cmd/swarmery/main.go`: the eval import command, the extractor wiring; `--reply-extract` and `--reply-extract-daily-cap` stay parseable, do nothing and log one line.
- Modify the readers in `tools/swarmery/internal/api/` and `tools/swarmery/web/src/` of `eval_*` and of the `suggestion` card.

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

- [x] No import of either package remains and `go vet ./...` passes.
- [x] `swarmery serve --reply-extract` starts and logs one line that names the flag.
- [x] The Needs you page and the Retro scorecards render without the removed fields; web tests pass.

## Completion Report

- Removed `internal/evals`, `internal/replyextract`, the `evals-import` command, the `evals` chip of the Retro scorecards and the suggested options of a waiting reply on the Needs you and session pages. No table was dropped.
- `cmd/swarmery/retired.go` now holds what was removed: `evals-import` answers with a sentence instead of "unknown command", and `--reply-extract` and `--reply-extract-daily-cap` parse, do nothing and log one line each. The next phases add to it.
- Checks: `go vet ./...`; tests of `ingest`, `runcore`, `claudeflags`, `trajeval`, `store`, and the Needs you and Retro tests of `api`; the whole web suite (2,883 tests). `TestCorruptFileDoesNotStopScanner` fails only when the tests run as root.
