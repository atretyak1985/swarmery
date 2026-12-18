# Phase 5 — Forecast and actual tab
Status: Pending
**Covers:** SC-6
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 2 · **Estimate:** L
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high
**Quality:** standard — new read endpoint plus UI

## In plain words

Зараз прогноз фази показано як сирий список полів із датою у форматі ISO, і з нього не видно, чи збувся прогноз. Після цієї фази вкладка «Прогноз і факт» покаже таблицю «прогноз — факт — відхилення» для розміру, тривалості, результату, зон і файлів. Нижче буде список файлів із позначками: змінено за планом, ще не чіпали або змінено поза планом. Для цього демон навчиться віддавати перелік файлів, які фаза реально змінила.

## Goal

Add `GET /api/epics/{taskId}/phases/{phaseId}/files` (D-5) and rebuild `PhaseForecastTab.tsx` per mockup artboard "Прогноз і факт".

## Out of scope

- No change to how forecasts are written, scored or stored.
- No change to `internal/actuals` recording; the endpoint only reads it (or calls `Compute` for a live run).

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/api/epics_phase_files.go` + `epics_phase_files_test.go` — handler returning `{ files: [{ path, added, removed }] | null, measuredAt, live: bool, reason: string }`.
- Modify the API route table where `GET /api/epics/{taskId}/phases/{phaseId}/reviews` is registered (`rg -n 'phases/{phaseId}/reviews' tools/swarmery/internal/api`).
- Modify `tools/swarmery/web/src/api/types.ts` + the epics API module — `PhaseFiles`, `fetchPhaseFiles`.
- Create `tools/swarmery/web/src/pages/plans/forecastFilesModel.ts` + `forecastFilesModel.test.ts` — match forecast `files` globs against changed paths → `planned-changed | planned-untouched | unplanned`.
- Modify `tools/swarmery/web/src/pages/plans/PhaseForecastTab.tsx` + create `PhaseForecastTab.test.tsx`.
- Modify `tools/swarmery/web/src/locales/{en,uk}/plans.po`.

## Implementation Details

Table rows: size, duration, outcome, zones (forecast areas vs actual areas), files (count planned / changed / unplanned), confidence. Deviation column: green "у межах", amber when actual exceeds the forecast band or files outside plan > 0, grey "після завершення" while running. Glob matching: `*` within a segment, `**` across segments; a forecast path without wildcards matches exactly. Keep `ForecastStory` above the table and `ForecastVsActual` behind a "детально" disclosure so nothing shown today is lost. Dates render with `fmtAgo` / locale date, never raw ISO.

## Copy-paste Agent Prompt

```
Repo: the swarmery checkout you were started in, branch swarm/phase-<id>.
Read first: this plan's README.md (D-5) and spec.md (SC-6), then internal/actuals/actuals.go, internal/api/epics.go (phaseForecastDTO), web pages/plans/{PhaseForecastTab,ForecastStory,ForecastVsActual}.tsx.
Tasks:
  1. Tests first, committed alone and failing: epics_phase_files_test.go (ended run → stored files; unknown phase → 404; live run with no worktree → files null + reason), forecastFilesModel.test.ts, PhaseForecastTab.test.tsx.
  2. Implement the handler and route, the web types/fetch, the model and the tab.
Verify:
  cd tools/swarmery && go test -count=1 ./internal/api/... -run PhaseFiles
  cd tools/swarmery && go vet ./... && gofmt -l internal cmd
  cd tools/swarmery/web && npm test
  cd tools/swarmery/web && npm run build
  cd tools/swarmery/web && npm run i18n:check
  cd tools/swarmery/web && npx biome lint src
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new/changed test files and they fail (TDD on). Tick each box in THIS doc the moment its check passes, one edit per box. Never tick [LAND] or [MANUAL]. When the last executable box is ticked, fill ## Completion Report: what shipped, commits, verification output, deviations, Blocked calls, Delegation cost, What would have made this cheaper, Decisions not in the doc (- <what> — <file>:<line>).
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 2.

## Acceptance Criteria

- [ ] First commit holds only test files, and `go test -count=1 ./internal/api/... -run PhaseFiles` fails on it
- [ ] `go test -count=1 ./internal/api/... -run PhaseFiles` passes: stored files, 404 for an unknown phase, `files: null` with a non-empty `reason` for an undiffable live run
- [ ] `go vet ./...` is clean and `gofmt -l internal cmd` prints nothing in `tools/swarmery`
- [ ] `npm test -- src/pages/plans/forecastFilesModel.test.ts` passes: `internal/planmigrate/*.go` matches `internal/planmigrate/apply.go` and not `internal/planmigrate/sub/x.go`; `**` matches across segments
- [ ] `npm test -- src/pages/plans/PhaseForecastTab.test.tsx` passes: a `<table>` with rows size, duration, outcome, zones, files, confidence; no raw ISO timestamp in the rendered text
- [ ] `npm test`, `npm run build`, `npm run i18n:check` and `npx biome lint src` exit 0 in `tools/swarmery/web`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: new handler file and one route line; `actuals.Recorder` is called read-only (sources: rg `Recorder\)` in internal/api).
- `Compute` on a live run runs git per request: the handler caches the result per phase for 30 s.

## Notes

Mockup: artboard "Прогноз і факт". The "similar phases" strip in the mockup is optional: include it only if same-size phases with a measured duration are already in the epic DTO; otherwise list it under Completion Report deviations.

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
  - a schema change looks necessary
```

## Completion Report
