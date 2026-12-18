# Phase 4 — API: diagnosis endpoint, DTO fields, 409 `branchDirty`, branch deletion

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` |
| **Depends on** | Phase 2, Phase 3 |
| **Estimate** | ~2.5 h |

## Precondition

```bash
cd /Volumes/Work/swarmery/tools/swarmery
ls internal/phasediag/phasediag.go                       # phase 3 landed
grep -n 'ErrBranchDirty' internal/phaserun/service.go    # phase 2 landed
grep -n 'DeleteRunBranch' internal/phaserun/service.go   # phase 2 landed
```

All three must hit. If any is missing, the phase it belongs to is not merged into this
branch — stop and report which branch holds it. (This is exactly the failure that made
runs 714–717 no-ops.)

## Objective

Expose the derived outcome on the phase DTO, serve the diagnosis, and turn the two new
`phaserun` error paths into honest HTTP responses.

## Design

### 1. Phase DTO gains the derived outcome

**Modify:** `tools/swarmery/internal/api/epics.go`

Add to `epicPhaseDTO` (after `RunError`, `epics.go:71`):

```go
	// Derived: what the run ACHIEVED, as opposed to how the process ended.
	// completed | partial | noop | failed | running | idle — see
	// internal/phasediag.OutcomeFromRow, the single row-aware implementation, so the
	// list chip and the diagnosis modal can never disagree.
	RunOutcome string `json:"runOutcome"`
	// End of the last run (null while running / never run) and the ticked-criteria
	// count snapshotted at its start (null for rows predating migration 0041).
	RunEndedAt          *string `json:"runEndedAt"`
	RunCheckboxesBefore *int    `json:"runCheckboxesBefore"`
```

The phase query (around `epics.go:246`) selects the two new columns into
`sql.NullString` / `sql.NullInt64` locals, and after the existing null-unwrapping block
(`epics.go:270-280`):

```go
		if runCheckboxesBefore.Valid {
			v := int(runCheckboxesBefore.Int64)
			p.RunCheckboxesBefore = &v
		}
		if runEndedAt.Valid {
			p.RunEndedAt = &runEndedAt.String
		}
		p.RunOutcome = phasediag.OutcomeFromRow(
			p.RunState, p.CheckboxesTotal, p.CheckboxesDone,
			runCheckboxesBefore, runCheckboxesAfter)
```

**Call `OutcomeFromRow`, never `Outcome` directly.** The two policies that make the
derivation honest — `run_checkboxes_after` (stamped at exit) wins over the live count,
and a NULL `run_checkboxes_before` means *unmeasured* so it collapses to `after` rather
than fabricating progress — live in `OutcomeFromRow`. A DTO that called the pure
`Outcome` with a zero baseline would report `partial` for runs that were never measured,
producing exactly the chip-vs-modal disagreement this design exists to prevent. That
means the query must select `run_checkboxes_after` too, into a third `sql.NullInt64`.

### 2. Diagnosis endpoint

**Modify:** `tools/swarmery/internal/api/phaserun.go`

```go
// phasediagGit is the git boundary for on-demand phase diagnosis, attached once at
// daemon startup (nil ⇒ the endpoint still answers, with branch-derived blockers
// omitted — phasediag.Diagnose degrades by contract). Same package-var idiom as
// phaserunSvc, so httptest handlers built with &Handler{DB: db} stay hermetic.
var phasediagGit worktree.Git

// AttachPhaseDiag wires the git boundary used by the diagnosis endpoint.
func AttachPhaseDiag(g worktree.Git) { phasediagGit = g }

// phaseDiagnosis — GET /api/epics/{taskId}/phases/{phaseId}/diagnosis.
// 200 phasediag.Diagnosis; 404 unknown phase or a phase that does not belong to
// that epic.
func (h *Handler) phaseDiagnosis(w http.ResponseWriter, r *http.Request) {
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	d, err := phasediag.Diagnose(h.DB, phasediagGit, phaseID)
	switch {
	case errors.Is(err, phasediag.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case err != nil:
		writeErr(w, err)
	default:
		writeJSON(w, d)
	}
}
```

Use whatever the package's existing 200-JSON helper is named (`writeJSON` in
`internal/api/*.go` — confirm and match; do not introduce a second helper).

### 3. `runPhase` reports the dirty branch

**Modify:** `tools/swarmery/internal/api/phaserun.go`, inside `runPhase`'s switch, before
the generic `case err != nil`:

```go
	var dirtyErr *phaserun.BranchDirtyError
	// …
	case errors.As(err, &dirtyErr):
		writeJSONStatus(w, http.StatusConflict, map[string]any{
			"error":        dirtyErr.Error(),
			"branch":       dirtyErr.Branch,
			"commitsAhead": dirtyErr.CommitsAhead,
		})
```

The commit **subjects** are deliberately not in this body — the modal already fetches
`/diagnosis`, whose `branch-dirty` blocker carries them, and git ownership stays in
`phasediag`.

### 4. Branch deletion endpoint

**Modify:** `tools/swarmery/internal/api/phaserun.go`

```go
// deletePhaseRunBranch — DELETE /api/epics/{taskId}/phases/{phaseId}/branch.
// requireLocalOrigin. The explicit user decision behind a 409 branchDirty: force-
// deletes swarm/phase-<id> INCLUDING its commits. 200 {deleted, branch}; 409 while a
// run is in flight or the branch is checked out; 503 not attached.
func (h *Handler) deletePhaseRunBranch(w http.ResponseWriter, r *http.Request) {
	if phaserunSvc == nil {
		writeClientErr(w, http.StatusServiceUnavailable, "phase runs not attached")
		return
	}
	phaseID, ok := h.parsePhaseRunParams(w, r)
	if !ok {
		return
	}
	branch, err := phaserunSvc.DeleteRunBranch(phaseID)
	switch {
	case errors.Is(err, phaserun.ErrPhaseNotFound):
		writeClientErr(w, http.StatusNotFound, "phase not found")
	case errors.Is(err, phaserun.ErrRunning):
		writeClientErr(w, http.StatusConflict, "a run is active for this phase")
	case errors.Is(err, worktree.ErrBranchCheckedOut):
		writeClientErr(w, http.StatusConflict, "branch is checked out in a worktree")
	case errors.Is(err, phaserun.ErrNoPath):
		writeClientErr(w, http.StatusConflict, "project has no known path")
	case err != nil:
		writeErr(w, err)
	default:
		writeJSON(w, map[string]any{"deleted": true, "branch": branch})
	}
}
```

### 5. Routes

**Modify:** `tools/swarmery/internal/api/routes.go:267-268`

```go
	mux.HandleFunc("GET /api/epics/{taskId}/phases/{phaseId}/diagnosis", h.phaseDiagnosis)
	mux.HandleFunc("DELETE /api/epics/{taskId}/phases/{phaseId}/branch", requireLocalOrigin(h.deletePhaseRunBranch))
```

The GET is not wrapped in `requireLocalOrigin` — match the surrounding read endpoints;
only mutations are wrapped.

### 6. Daemon wiring

**Modify:** `tools/swarmery/cmd/swarmery/main.go:1113-1117`

```go
	api.AttachPhaseRun(phaserunSvc)
	// The diagnosis endpoint reads git directly (branch ancestry) through the same
	// boundary the worktree manager uses.
	api.AttachPhaseDiag(wtMgr.Git)
```

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics
Working dir for all commands: /Volumes/Work/swarmery/tools/swarmery

Read first, in this order:
  1. ../../../swarmery-workspace/swarmery/workspace/working/2026/07/28/phase-run-outcome-diagnostics/plan/design.md  (section 7)
  2. internal/api/phaserun.go        (whole file — the attach idiom, parsePhaseRunParams,
                                      the runPhase error switch)
  3. internal/api/epics.go:38-290    (the phase DTO and its scan loop)
  4. internal/api/routes.go:255-275  (route registration + requireLocalOrigin usage)
  5. internal/api/phaserun_test.go   (httptest handler construction idiom)
  6. internal/phasediag/phasediag.go (the API you are exposing)

Context: the phase DTO currently exposes only run_state, so the UI cannot tell a
successful run from one that produced nothing. This phase exposes the derived outcome,
serves the on-demand diagnosis, and turns phase 2's BranchDirtyError into a 409 the UI
can act on.

Tasks, in order, TDD:

1. epics.go: add RunOutcome (string), RunEndedAt (*string), RunCheckboxesBefore (*int)
   to epicPhaseDTO with doc comments. Select run_ended_at and run_checkboxes_before in
   the phase query, unwrap them like the neighbouring nullable columns, and set
   RunOutcome = phasediag.OutcomeFromRow(runState, checkboxesTotal, checkboxesDone, before, after)
   where before is 0 when the column is NULL. Do NOT re-implement the derivation.

2. phaserun.go: add the phasediagGit package var + AttachPhaseDiag(worktree.Git), and
   the phaseDiagnosis handler (404 on phasediag.ErrPhaseNotFound, else 200 JSON).
   Reuse parsePhaseRunParams so the phase is addressed THROUGH its epic.

3. phaserun.go: in runPhase's switch, add an `errors.As(err, &dirtyErr)` case for
   *phaserun.BranchDirtyError returning 409 {error, branch, commitsAhead}. Place it
   BEFORE the generic `case err != nil`.

4. phaserun.go: add deletePhaseRunBranch (DELETE), mapping ErrPhaseNotFound->404,
   ErrRunning->409, worktree.ErrBranchCheckedOut->409, ErrNoPath->409, else 200
   {deleted:true, branch}.

5. routes.go: register
     GET    /api/epics/{taskId}/phases/{phaseId}/diagnosis   (no requireLocalOrigin)
     DELETE /api/epics/{taskId}/phases/{phaseId}/branch      (requireLocalOrigin)

6. cmd/swarmery/main.go: call api.AttachPhaseDiag(wtMgr.Git) right after
   api.AttachPhaseRun(phaserunSvc).

7. Tests in internal/api (httptest, hermetic — phaserunSvc stays nil unless the test
   attaches a fake):
   - GET diagnosis returns 200 with runOutcome and blockers for a seeded phase.
   - GET diagnosis returns 404 when the phase belongs to a DIFFERENT epic than the
     {taskId} in the path.
   - The epics list DTO carries runOutcome='noop' for a seeded phase with
     run_state='done', checkboxes 0/7, run_checkboxes_before NULL.
   - The epics list DTO carries runOutcome='completed' for run_state='done' with 7/7.
   - POST run with a fake service returning *BranchDirtyError yields 409 with a body
     containing branch and commitsAhead.
   - DELETE branch: 200 body {deleted:true,branch}; 409 when the fake returns
     ErrRunning; 409 when it returns worktree.ErrBranchCheckedOut; 503 when
     phaserunSvc is nil.
   Use the SAME JSON-writing helpers the file already uses; do not add new ones.

Verification (paste output in your report):
  go vet ./...
  go test ./internal/api/... -v
  make test
  go build ./... && ls -la swarmery 2>/dev/null || true

Report back: the exact JSON shape of a diagnosis response for a seeded noop phase
(paste it), the route lines you added, and the full `make test` output.
```

## Acceptance criteria

- [x] `epicPhaseDTO` exposes `runOutcome`, `runEndedAt`, `runCheckboxesBefore` with doc comments, and the derivation calls `phasediag.OutcomeFromRow` (never the pure `Outcome`) rather than re-implementing it.
- [x] The epics DTO reports `runOutcome:"noop"` for a seeded `run_state='done'` phase at 0/7 with `run_checkboxes_before` NULL (test).
- [x] The epics DTO reports `runOutcome:"completed"` for `run_state='done'` at 7/7 (test).
- [x] `GET /api/epics/{taskId}/phases/{phaseId}/diagnosis` returns 200 with `runOutcome` and `blockers` (test).
- [x] That endpoint returns 404 when the phase belongs to a different epic than `{taskId}` (test).
- [x] `POST …/run` returns 409 `{error, branch, commitsAhead}` on `*BranchDirtyError` (test).
- [x] `DELETE …/phases/{phaseId}/branch` returns 200 `{deleted:true, branch}`, 409 on `ErrRunning`, 409 on `worktree.ErrBranchCheckedOut`, and 503 when `phaserunSvc` is nil (tests).
- [x] Both routes are registered, the DELETE wrapped in `requireLocalOrigin` and the GET not.
- [x] `cmd/swarmery/main.go` calls `api.AttachPhaseDiag(wtMgr.Git)`.
- [x] `cd tools/swarmery && make test` is green and `make build` produces a binary.
