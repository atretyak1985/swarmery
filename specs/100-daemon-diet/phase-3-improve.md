# Phase 3 — Remove Improve proposals, trial runs and retro analysis
Status: Done
**Covers:** SC-1, SC-2, SC-3, SC-5, SC-6
**Repo:** `swarmery` · **Depends on:** 2
**Verify:** normal
**Review:** on
**TDD:** off
**Effort:** medium

## In plain words

Improve мав переписувати інструкції агентів за результатами ретро. За весь час схвалено три пропозиції, з 7 жовтня нових немає, пробних прогонів не було жодного. Фаза прибирає сторінкові кнопки, маршрути й пакети. Уроки, поради та сама сторінка Retro лишаються.

## Goal

`internal/improve`, `internal/probe` and `internal/retroanalysis` are gone with their routes and buttons, and so are the digest they read (`/api/retro/report`, `internal/retrodigest`) and the `system-improver` skill that only they fed; the Retro page, lessons and recommendations stay.

## Out of scope

- The project configuration probe stays.
- `agent_change_proposals` and `retro_analyses` keep their rows.

## Files

- Delete `tools/swarmery/internal/{improve,probe,retroanalysis,retrodigest}/`.
- Delete `tools/swarmery/internal/api/{improve,improve_probe,retro_analysis,retro_report,retro_surprises}.go`; modify `handlers.go`, `server.go`, `routes.go`.
- Modify `tools/swarmery/web/src/pages/Retro.tsx`; delete `web/src/components/{ImproveModal,RetroImproveCard}.tsx`; modify the places that open them.
- Delete `plugins/core/skills/system-improver/`; bump `core`.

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

- [x] The daemon registers no `improve`, proposal or retro-analysis route.
- [x] No page shows an Improve button, and a recommendation can still be tracked, turned into a card or dismissed.
- [x] Go and web tests pass.

## Completion Report

Improve, the trial runs and the whole-system analysis are gone from the daemon, the dashboard and the docs.

- **Removed:** `internal/{improve,probe,retroanalysis,retrodigest}`, five files of `internal/api` with their routes, nine settings, the two Improve dialogs, agent-change proposals in Needs you and on Health → Advisor, and the `system-improver` skill (`core` 4.4.0). 7,577 lines of non-test Go removed, 72 added.
- **Kept:** the scorecards, friction, lessons and Advisor recommendations; the tables `agent_change_proposals` and `retro_analyses` with their rows. The lesson effect check still reads applied proposals, so a past rewrite is still named as a confounder.
- **Also removed:** `advisor.ScorecardFor` and `ErrGroupEvents`, which only the rewriter called. Found with `deadcode` against the commit before phase 1.
- **Old links:** `/inbox?tab=proposals` opens Needs you at what can wait. The leftover environment variables are named once in the log and ignored.
- **Checks:** `go vet` clean; Go tests pass apart from the three that need a non-root user and pass in CI; web type check, build, translations and 2,759 tests pass; the four repository gates are clean.
