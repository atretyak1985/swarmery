# Phase 2: API test: DTO slices encode as [] never null

**Repo:** `/Volumes/Work/swarmery` · **Branch:** `swarm/phase-<id>` (the run's own) · **Depends on:** — · **Effort:** high · **Estimate:** 30-90m

## Objective

A single nullable slice (`runEvents`) crashed the whole Plans page after an install. Pin the contract for every slice field the Plans and Sessions pages map over.

## Design

- Add `tools/swarmery/internal/api/dto_no_null_test.go`. Build a fixture DB with one plan (two phases, one never run) and one session with no events (reuse `epicFixture` in `epics_test.go` and `testServerWithDB` in `server_test.go`).
- GET `/api/epics`, `/api/sessions` and `/api/sessions/:id`, decode into `any`, and walk the JSON recursively. Fail on any key whose value is `null` where the Go field is a slice. Find the slice keys by reflecting over the DTO structs (`epicDTO`, `epicPhaseDTO`, `sessionDTO` and the nested DTO types in `internal/api/epics.go` and `handlers.go`), so a new slice field is covered automatically.
- Fix every nil slice the test finds at its source, the same way `runEventsOrEmpty` does.

## Agent prompt

> Implement phase 2 of the plan `2026-09-24-retro-follow-ups` in `/Volumes/Work/swarmery`.
> Read this doc first, then the files it names.
> Implement the Design exactly, then run the commands in the acceptance criteria and
> paste their output into the Completion Report.

> Work only in your worktree (a checkout of `/Volumes/Work/swarmery`). Commit with a
> conventional commit. Do NOT push, open PRs, merge, or run a package install.
> Before your first edit, add a `kind: posterior` block beside the prior in this
> doc's `## Forecast` section. Report back by filling `## Completion Report`,
> including a short "Where reality diverged" paragraph.

## Acceptance criteria

- [x] **2.1** `go test ./internal/api -run TestDTOSlicesNeverNull` passes and walks at least `/api/epics` and `/api/sessions/:id`.
- [x] **2.2** Reverting `runEventsOrEmpty` (a local experiment, not committed) makes the new test fail; say so in the report.
- [x] **2.3** `go test ./internal/api` is green.

## Forecast

```yaml
kind: prior
written_at: 2026-09-24T13:30:00Z
areas: [tools/swarmery/internal/api]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["reflection over nested DTOs misses a type", "null slices elsewhere need fixes"]
confidence: 0.6
```

```yaml
kind: posterior
written_at: 2026-09-24T12:50:00Z
areas: [tools/swarmery/internal/api]
size_band: S
duration_band: 30-90m
outcome: done
risks: ["type-directed walk trips over custom MarshalJSON / json.RawMessage fields", "nested package types (runcore, surprise, wsingest) carry nil slices that need fixing at source", "bare session with no turns may 404 or hit a different code path"]
confidence: 0.7
```

## Completion Report

**Shipped:** `tools/swarmery/internal/api/dto_no_null_test.go` — `TestDTOSlicesNeverNull` plus a type-directed walker (`assertNoNullSlices`). It decodes each response into `any` and walks it alongside the Go DTO type that encoded it (reflection: pointers dereferenced, untagged embedded structs flattened like `encoding/json` does, slices/maps/nested structs followed — including the types from other packages such as `runcore.RunEvent`, `wsingest.ForecastLint` and `surprise.Stored`). Any slice-typed field (except `[]byte`/`json.RawMessage`) whose JSON value is `null` fails the test. Fields with a custom `MarshalJSON` are treated as opaque. Each sub-test also fails if it walked zero slice fields, so a fixture that stops matching the payload can't pass silently.

**Fixture** (`epicFixture` + inserts): a plan with two phases (phase 1 has run in session `uuid-empty`, phase 2 never has), a `plan_runs` row (so `planRun.runEvents` is walked), one uncovered spec criterion plus a Covers ref to an unknown id (`spec.criteria[].coveredBy`, `spec.unknownRefs`), a posterior forecast with no prior and `null`/`[]`/`''` list columns (`forecasts[].areas/files/risks`, `forecastLints`), and one session with no turns, events or file changes.

**Endpoints walked:** `/api/epics`, `/api/epics?projectId=1` (21 slice fields each), `/api/sessions` (1), `/api/sessions/7` and `/api/sessions/uuid-empty` (3 each: `turns`, `events`, `fileChanges`).

**Commit:** `6973e33d test(swarmery): pin DTO slices to encode as [] never null`

**Verification**

2.1 — `go test ./internal/api -run TestDTOSlicesNeverNull -v`:
```
dto_no_null_test.go:74: GET /api/epics: 21 slice fields walked
dto_no_null_test.go:74: GET /api/epics?projectId=1: 21 slice fields walked
dto_no_null_test.go:74: GET /api/sessions: 1 slice fields walked
dto_no_null_test.go:74: GET /api/sessions/7: 3 slice fields walked
dto_no_null_test.go:74: GET /api/sessions/uuid-empty: 3 slice fields walked
--- PASS: TestDTOSlicesNeverNull (0.30s)
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	0.808s
```

2.2 — I reverted `runEventsOrEmpty` locally (removed its `if evs == nil` guard; not committed and restored with `git checkout`). The new test then **fails**:
```
--- FAIL: TestDTOSlicesNeverNull//api/epics (0.00s)
    $[0].phases[0].runEvents is null; a []runcore.RunEvent must encode as []
    $[0].phases[1].runEvents is null; a []runcore.RunEvent must encode as []
    $[0].planRun.runEvents is null; a []runcore.RunEvent must encode as []
--- FAIL: TestDTOSlicesNeverNull//api/epics?projectId=1 (0.00s)
    (same three lines)
FAIL	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	0.642s
```

2.3 — `go test ./internal/api`:
```
ok  	github.com/atretyak1985/swarmery/tools/swarmery/internal/api	76.551s
```
`go vet ./internal/api` is clean. The new file is gofmt-clean.

**Where reality diverged:** The prior expected that "null slices elsewhere need fixes". None did: after `runEventsOrEmpty`, every slice on these three endpoints already encodes as `[]` (`decodeStrList`, `CoveredBy = []int{}`, `UnknownRefs` init, etc.), so the phase shipped only a test and no production change. To make sure that result wasn't just a thin fixture, I added spec, Covers and forecast rows beyond what the Design specified, raising epic coverage from 15 to 21 walked slice fields. I also chose a type-directed walk (JSON walked alongside its Go type) over a flat "set of slice key names", because a flat key set gives false positives when two DTOs use the same key with different types.

**Deferrals / notes:** `sessionDTO` itself has no slice fields today, so `/api/sessions` covers only the envelope's `sessions` list; a future slice field on it will be picked up automatically. `gofmt -l internal/api` reports `handlers.go`: that was already there (alignment near `ModelFellBack`), is outside this phase, and I left it untouched.
