# Phase 2 — Remove Improve proposals, trial runs and retro analysis
Status: Not started
**Covers:** SC-1, SC-2, SC-3, SC-5, SC-6
**Repo:** `swarmery` · **Depends on:** 1
**Verify:** normal
**Review:** off
**TDD:** off
**Effort:** medium

## In plain words

Improve мав переписувати інструкції агентів за результатами ретро. За весь час схвалено три пропозиції, з 7 жовтня нових немає, пробних прогонів не було жодного. Фаза прибирає сторінкові кнопки, маршрути й пакети. Уроки, поради та сама сторінка Retro лишаються.

## Goal

`internal/improve`, `internal/probe` and `internal/retroanalysis` are gone with their routes and buttons; the Retro page, lessons and recommendations stay.

## Out of scope

- The project configuration probe stays.
- `agent_change_proposals` and `retro_analyses` keep their rows.

## Files

- Delete `tools/swarmery/internal/{improve,probe,retroanalysis}/`.
- Delete `tools/swarmery/internal/api/{improve,improve_probe,retro_analysis}.go`; modify `handlers.go`, `server.go`, `routes.go`.
- Modify `tools/swarmery/web/src/pages/Retro.tsx`; delete `web/src/components/{ImproveModal,RetroImproveCard}.tsx`; modify the places that open them.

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

- [ ] The daemon registers no `improve`, proposal or retro-analysis route.
- [ ] No page shows an Improve button, and a recommendation can still be tracked, turned into a card or dismissed.
- [ ] Go and web tests pass.

## Completion Report
