# Phase 2 — API coverage DTO + plan-run gate

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning`) |
| **Branch** | `feat/spec-driven-planning` |
| **Depends on** | 1 |
| **Covers** | SC-3, SC-5 |
| **Estimate** | ~2.5h |

## Objective

Expose `hasSpec` + a per-epic spec-coverage object on `GET /api/epics`, and refuse a whole-plan run with 409 `spec_uncovered` while `spec.md` declares criteria that no phase covers.

## Design

### DTO (`tools/swarmery/internal/api/epics.go`)

New types next to `epicDTO` (~:94-113):

```go
type specCriterionDTO struct {
    Cid       string `json:"cid"`
    Text      string `json:"text"`
    Done      bool   `json:"done"`
    CoveredBy []int  `json:"coveredBy"` // phase seqs declaring this cid; empty = uncovered
}
type specUnknownRefDTO struct {
    Seq int    `json:"seq"`
    Cid string `json:"cid"` // phase covers an id the spec never declared (speculation signal)
}
type epicSpecDTO struct {
    Criteria    []specCriterionDTO  `json:"criteria"`
    Covered     int                 `json:"covered"`
    Total       int                 `json:"total"`
    UnknownRefs []specUnknownRefDTO `json:"unknownRefs"`
}
```

`epicDTO` gains `HasSpec bool` (json `hasSpec`) and `Spec *epicSpecDTO` (json `spec`, null when no spec) — additive only, no renames.

- `HasSpec`: `os.Stat(filepath.Join(planDir, "spec.md"))` exactly like `HasSummary` (`epics.go:233-237`).
- `Spec`: built in `listEpics` (`epics.go:170`) with the same **two-pass** discipline (single-connection SQLite pool, see `:191-193`): pass 1 collects `spec_criteria` rows per `workspace_task_id` (`SELECT workspace_task_id, pos, cid, text, done FROM spec_criteria ORDER BY workspace_task_id, pos`), pass 2 already loads phases — unmarshal the new `covers` JSON column alongside `depends_on` and cross-join in Go: `CoveredBy` = seqs of phases whose covers contains the cid; `UnknownRefs` = (seq, cid) pairs where a phase covers a cid absent from the criteria set. `Spec` stays nil when the task has zero criteria rows.

### Gate (`tools/swarmery/internal/planrun/service.go`)

Sentinels block (~:36-62): add

```go
// ErrSpecUncovered is returned by Start when plan/spec.md declares acceptance
// criteria that no phase doc covers — the plan is not ready to run whole.
var ErrSpecUncovered = errors.New("spec has uncovered criteria")

// SpecUncoveredError carries the uncovered ids (mirrors PlanSpansReposError).
type SpecUncoveredError struct{ Uncovered []string }

func (e *SpecUncoveredError) Error() string {
    return "spec.md criteria not covered by any phase: " + strings.Join(e.Uncovered, ", ")
}
func (e *SpecUncoveredError) Unwrap() error { return ErrSpecUncovered }
```

`Start` (~:265-315): insert in the admission block **after** the `os.ReadFile(planDir/README.md)` check (~:295) and **before** `runRoot` (~:305), so a refusal leaves no state:

```go
if specBytes, err := os.ReadFile(filepath.Join(info.PlanDir, "spec.md")); err == nil {
    criteria := wsingest.ParseSpecCriteria(string(specBytes))
    if len(criteria) > 0 {
        covered := map[string]bool{}
        for _, ph := range info.Phases {
            body, rerr := os.ReadFile(ph.DocPath) // adapt field name to loadPhases' struct
            if rerr != nil {
                continue // missing doc is ErrNoDoc territory elsewhere; not this gate's job
            }
            for _, cid := range wsingest.ParseCovers(string(body)) {
                covered[cid] = true
            }
        }
        var uncovered []string
        for _, c := range criteria {
            if !covered[c.Cid] {
                uncovered = append(uncovered, c.Cid)
            }
        }
        if len(uncovered) > 0 {
            return "", &SpecUncoveredError{Uncovered: uncovered}
        }
    }
}
```

Files, not DB, on purpose: the gate stays truthful even when the 60s rescan hasn't converged. Import `internal/wsingest` (precedent: `phaserun/service.go:440`).

### API mapping

- `tools/swarmery/internal/api/runconflict.go` (~:29-88): new code `spec_uncovered` with a human message template `"spec.md declares criteria no phase covers: <ids>. Add **Covers:** lines to the phase docs or trim the spec."`.
- `tools/swarmery/internal/api/planrun.go` (~:88-130): map `*planrun.SpecUncoveredError` → 409 + that code, embedding the uncovered ids in the detail (follow the `PlanSpansReposError` mapping shape).

### Tests

- `internal/planrun/service_test.go`: three cases — (a) spec with `SC-1..3`, phases cover 1&2 ⇒ `Start` returns `*SpecUncoveredError{Uncovered:["SC-3"]}` and no run row is created; (b) all covered ⇒ proceeds past the gate (fails later on an unrelated existing fixture condition or succeeds, per surrounding test harness); (c) no spec.md ⇒ identical behavior to the pre-change fixture. Use the package's existing fixture builder; add `-skip 'TestHealStale'` to any local full-package run (pre-existing hang, not this branch).
- `internal/api/epics_test.go` (or the file where `listEpics` is covered): epic with spec ⇒ `hasSpec:true`, `spec.covered==1`, `spec.total==2`, `coveredBy` seqs correct, `unknownRefs` reports a phase covering `SC-9`; epic without spec ⇒ `hasSpec:false`, `spec:null`.
- `internal/api/planrun_test.go`: 409 body carries `spec_uncovered` and the ids.

## Agent prompt (copy-paste)

> You are working in the git worktree `/Volumes/Work/swarmery-worktrees/spec-driven-planning` (branch `feat/spec-driven-planning`). Phase 1 is already committed on this branch — `wsingest.ParseSpecCriteria`, `wsingest.ParseCovers`, the `spec_criteria` table, and `epic_phases.covers` (JSON array) exist. Do NOT touch the main checkout. Work only under `tools/swarmery/`.
>
> **Read first:** `tools/swarmery/internal/api/epics.go` (esp. `epicDTO` ~:94, `HasSummary` ~:233, `listEpics` two-pass ~:170-193), `tools/swarmery/internal/planrun/service.go` (sentinels ~:36-62, `Start` admission block ~:265-315, `loadPhases` ~:650, `PlanSpansReposError`), `tools/swarmery/internal/api/planrun.go` (~:88-130), `tools/swarmery/internal/api/runconflict.go`, `tools/swarmery/internal/wsingest/epics.go` (the exported parsers), plus the existing tests for each file you change.
>
> **Tasks (implement exactly the Design section above):**
> 1. `internal/api/epics.go`: `specCriterionDTO`/`specUnknownRefDTO`/`epicSpecDTO`; `epicDTO` += `HasSpec`, `Spec`; populate both in `listEpics` (two-pass, unmarshal `covers` next to `depends_on`).
> 2. `internal/planrun/service.go`: `ErrSpecUncovered` + `SpecUncoveredError` + the admission-block gate (code given above; adapt struct field names to the real `loadPhases` output).
> 3. `internal/api/runconflict.go` + `internal/api/planrun.go`: the `spec_uncovered` 409 mapping.
> 4. Tests as listed under Tests.
>
> **Verify (must be green, paste output):**
> `cd /Volumes/Work/swarmery-worktrees/spec-driven-planning/tools/swarmery && go vet ./internal/api ./internal/planrun && go test ./internal/api ./internal/planrun -skip 'TestHealStale'`
>
> **Commit** as `feat(swarmery): epic spec coverage DTO + spec_uncovered plan-run gate` staging only touched files, then **report back**: files changed, test output tail, deviations.

## Acceptance criteria

- [x] `GET /api/epics` returns `hasSpec` and `spec` (criteria + coveredBy + covered/total + unknownRefs); `spec` is null for spec-less plans; no existing DTO field renamed.
- [x] `planrun.Start` refuses with `*SpecUncoveredError` before taking the single-flight slot when ≥1 criterion is uncovered; spec-less plans are admission-identical to before.
- [x] 409 conflict code `spec_uncovered` reaches the HTTP client with the uncovered ids in the message.
- [x] All new tests green; `go vet ./internal/api ./internal/planrun` + `go test ./internal/api ./internal/planrun -skip 'TestHealStale'` green in the worktree; work committed on `feat/spec-driven-planning`.

## Completion Report

**Shipped** (commit `dbd9c71` on `feat/spec-driven-planning`):

- `internal/api/epics.go` — `specCriterionDTO`/`specUnknownRefDTO`/`epicSpecDTO`; `epicDTO` += `hasSpec` (via `os.Stat(planDir/spec.md)` beside the `HasSummary` probe) and `spec` (null for spec-less plans). Two-pass discipline kept: `specCriteriaByTask()` materializes criteria before the per-epic loop; `epicPhases` JSON-decodes the new `covers` column (`decodeStrList` mirrors `decodeIntList`); `buildEpicSpec` cross-joins in Go (coveredBy seqs, unknownRefs, covered/total, deduped pairs).
- `internal/planrun/service.go` — `ErrSpecUncovered` + `SpecUncoveredError{Uncovered}` with `Unwrap()`; gate in `Start`'s admission block after the README read, before `runRoot` and the single-flight slot — refusal leaves no state. Reads spec + phase docs from disk via `wsingest.ParseSpecCriteria`/`ParseCovers` (truthful mid-rescan).
- `internal/api/runconflict.go` + `internal/api/planrun.go` — conflict code `spec_uncovered` (underscore frozen by SC-5, commented), `errors.As` arm mapping to 409 with the uncovered ids array + the "add **Covers:** lines or trim the spec" remedy message.
- Tests: planrun (uncovered ⇒ error + no spawn/row/slot, retry admitted after covering; all-covered ⇒ proceeds; no-spec and criterion-less spec ⇒ admission unchanged; line + table-row Covers forms), api epics DTO (covered 1/2, coveredBy, unknownRefs `{1, SC-9}`, spec-less ⇒ `hasSpec:false, spec:null` on raw JSON), api planrun (409 body: code, ids, remedy, no `plan_runs` row).

**Verification:** `go vet ./internal/api ./internal/planrun` clean; `go test ./internal/api ./internal/planrun -skip 'TestHealStale'` → both `ok` (api 35.1s, planrun 4.3s).

**Deviations (accepted):** phase covers travel as an internal `[]phaseCovers` third return instead of a new `epicPhaseDTO` wire field (design specified only `epicDTO` additions); gate uses `serr` to avoid shadowing `Start`'s named `err` return; `buildEpicSpec` dedupes (seq, cid) pairs.
