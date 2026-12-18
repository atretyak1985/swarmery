# Phase 2 — Revise-mode planning session + staging ingest

| | |
|---|---|
| **Repo** | swarmery — `/Volumes/Work/swarmery/tools/swarmery` |
| **Branch** | `feat/plan-revision-session` (from `main`, after Phase 1 merges) |
| **Depends on** | Phase 1 |
| **Estimate** | ~1.5 days |

## Objective

Teach `internal/planning` a second mode. `StartRevise(taskID, reason, triggerPhaseID)` opens a wizard session seeded with an existing plan and the evidence of what went wrong; the interview loop (questions, `Answer`, `Refine`, `Proceed`) is reused untouched; PHASE B ends with `REVISION STAGED: <scratch dir>` instead of `PLAN SAVED:`. On that sentinel the daemon validates the proposal and turns it into `plan_revisions` + `plan_revision_files` rows. **Nothing under the plan dir is written in this phase** — Apply arrives in Phase 3.

## Design

### 1. Prompt split

`internal/planning/prompt.go` today holds one `promptTemplate` whose PHASE A block (the interview protocol) is generic and whose PHASE B block is plan-creation-specific. Factor it:

- `phaseAProtocol` — a `const` holding everything from "You are NOT in an interactive terminal" through the JSON-block format rules and the "Match the operator's language" line. Used verbatim by both templates.
- `promptTemplate` — `phaseAProtocol` + the existing PHASE B (unchanged behaviour; `BuildPrompt` keeps its signature).
- `revisePromptTemplate` — `phaseAProtocol` + a revise-specific PHASE B, rendered by a new `BuildRevisePrompt(in ReviseInput) string`.

```go
// ReviseInput is everything the revise prompt interpolates.
type ReviseInput struct {
	Reason      string // operator's note on why the plan needs revising
	PlanDir     string // absolute plan/ dir being revised
	ScratchDir  string // where proposed files must be written
	PlanTitle   string
	Evidence    string // rendered phase table: seq, doc, checkboxes, run_state, phasediag outcome, run_error
	DoneDocs    []string // phase docs that are fully ticked — immutable
}
```

Revise PHASE B text (the load-bearing rules — keep them this explicit):

```
PHASE B — STAGE THE REVISION (only after the operator sends the PROCEED instruction):
- You are revising an EXISTING plan at {{.PlanDir}}. Do NOT create a new task dir, do NOT write
  anywhere under {{.PlanDir}}, and never emit a "PLAN SAVED:" line — this is a revision, not a new plan.
- Write the FULL proposed content of every doc you are changing or creating into the scratch dir
  {{.ScratchDir}}, using the doc's plan-dir-relative name (e.g. {{.ScratchDir}}/phase-3-api.md,
  {{.ScratchDir}}/README.md). Partial fragments are not accepted — each file is written whole.
- These phase docs are already complete and MUST NOT be changed, renamed, or deleted: {{range .DoneDocs}}…{{end}}
- Every phase doc you write must keep its `## Completion Report` section as the LAST section (empty for a
  phase not yet executed, preserved verbatim for one that has run).
- If you change the phase set, update the README phase-sequencing table in the same revision: every Doc cell
  must name a file that will exist after the revision, and every "Depends on" entry must name a phase number
  present in the table.
- Also write {{.ScratchDir}}/revision.json:
  {"reason":"…","summary":{…the final runningPlan…},"files":[{"path":"phase-3-api.md","action":"update"},
   {"path":"phase-6-rollback.md","action":"create"},{"path":"phase-4-new.md","action":"rename","renameFrom":"phase-4-old.md"},
   {"path":"phase-7-dropped.md","action":"delete"}]}
  Actions: create | update | rename | delete. A file with action delete has no content file in the scratch dir.
- Do NOT implement anything, do NOT create git branches, do NOT edit the code repo.
- Finish your FINAL message with this exact line on its own:
  REVISION STAGED: {{.ScratchDir}}
```

The seed section that follows interpolates `Reason`, `PlanTitle`, the full current `README.md`, every phase doc, and `Evidence`.

### 2. Evidence bundle

New `internal/planning/revise_seed.go`: `BuildEvidence(db *sql.DB, taskID int64) (string, []string, error)` returns the rendered evidence markdown and the list of done docs. Per phase row (`epic_phases`) emit: seq, doc basename, `checkboxes_done/checkboxes_total`, `run_state`, `run_error`, `run_branch`, and the derived outcome from `phasediag.OutcomeFromRow(...)` (`internal/phasediag/outcome.go`). "Done" = `checkboxes_total > 0 && checkboxes_done >= checkboxes_total`, the same derivation the Plans API uses (`internal/api/epics.go:151-160`) — extract it into one exported helper rather than a third copy.

### 3. Session start

`internal/planning/service.go` gains `StartRevise(taskID int64, reason string, triggerPhaseID *int64) (sessionUUID string, err error)`, mirroring `Start` but:

- resolves the project + plan dir from the workspace task row (reuse `Handler.resolveEpicDirs`'s query shape, `internal/api/epic_lifecycle.go:150` — move the query into a small helper both can call, or duplicate the SELECT with a comment; do not import `internal/api`);
- refuses with a new `ErrPlanBusy` when any phase of the task has `run_state='running'` or a `plan_runs` row is live for it;
- refuses with `ErrRevisionOpen` when `planrev.LatestStaged` already returns a revision (one open revision per plan);
- creates the scratch dir `filepath.Join(s.ScratchRoot, sessionUUID)` (`ScratchRoot` is a new `Service` field, defaulted by `cmd/swarmery` to `filepath.Join(filepath.Dir(<db path>), "revisions")`);
- inserts the `planning_sessions` row with `mode='revise'`, `revise_task_id=taskID`, and `idea` = the operator's reason (so the existing history UI has something to show);
- spawns the runner with `BuildRevisePrompt(...)` and cwd = the project path, exactly like `Start`.

`Start` sets `mode='plan'` explicitly (do not rely on the column default when inserting).

### 4. Sentinel handling

`internal/planning/state.go`:

- `revisionStagedMarker = "REVISION STAGED:"`; `extractStagedDir` mirrors `extractPlanDir` (`state.go:203`).
- In `OnSessionTurns`, branch on `row.mode` **before** the `PLAN SAVED:` check:
  - `mode='revise'` + `PLAN SAVED:` present → log a warning and fall through to the raw fallback (protocol violation; the operator can correct by resuming). Never mark done.
  - `mode='revise'` + `REVISION STAGED:` present and the path is inside `ScratchRoot` → call `s.Stage(row, dir)`.
  - `mode='plan'` keeps today's behaviour byte-for-byte.
- `wizardRow` / `wizardCols` / `scanWizard` grow `mode` and `revise_task_id`; `WizardStatus` gains `Mode string` and `ReviseTaskId *int64` (frozen field names for Phase 4).

### 5. Staging ingest + validation

New `internal/planning/stage.go` — `Stage(row *wizardRow, scratchDir string)`:

1. Read `revision.json`; reject an unreadable/absent manifest.
2. For every entry: reject an unknown action; reject a `path` that is absolute, contains `..`, or is not `README.md` / `phase-*.md` (creating a new `step-*.md` is refused — legacy read-compat only); reject a `create` whose target already exists on disk and an `update`/`rename`/`delete` whose source does not.
3. Reject any entry targeting a done doc (from `BuildEvidence`'s done list) or a doc whose phase row has `run_state='running'`.
4. Read the proposed content for every non-delete entry from the scratch dir; hash the live file into `base_hash` with `planrev.Sha256Hex`.
5. Every proposed `phase-*.md` must contain a `## Completion Report` heading — reject otherwise (the dashboard renders exactly that section, and a doc without it shows "no summary of the work written").
6. Build the post-revision doc set (live docs − deletes − rename sources + creates + rename targets) and parse the proposed `README.md` phase table with the wsingest parser: **export** `wsingest.ParsePlanTable(readme string) ([]PlanPhase, error)` (today `parsePlanTable`, `internal/wsingest/epics.go:237`) plus the `Depends on` extraction, and assert every `Doc` cell resolves into the post-revision set and every dependency number names a table row. Reject with a precise message otherwise.
7. On success: `planrev.Insert(...)` with `origin` (`OriginDiagnosis` when the session carried a trigger phase, else `OriginOperator`), `reason`, the summary JSON from `running_plan`, then `os.RemoveAll(scratchDir)` and CAS the session to `StatusDone`.
8. On any validation failure: leave the session in `awaiting_answer` via the raw-fallback path with the validation error appended to `raw_reply`, so the operator can resume the session and tell the agent what to fix. Do not insert a revision row. Log at `warn:`.

Wiring: `cmd/swarmery/main.go` sets `planningSvc.ScratchRoot`; `internal/api` gets `POST /api/epics/{taskId}/revisions` in Phase 3 (this phase leaves `StartRevise` callable but unrouted, exercised by tests).

## Verification

```bash
cd /Volumes/Work/swarmery/tools/swarmery
gofmt -l internal/planning internal/wsingest
go vet ./...
go test ./internal/planning/... ./internal/wsingest/... ./internal/planrev/...
go test -cover ./internal/planning/...
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery   Branch: feat/plan-revision-session (branch from main after Phase 1 is merged)

Work in an isolated git worktree (NOT under /Volumes/Work/swarmery-worktrees). Stage explicit paths only — other agents commit in this repo concurrently.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/11/plan-revision-staged-diff/plan/README.md
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/11/plan-revision-staged-diff/plan/phase-1-revision-store.md (the tables and planrev API you build on)
- internal/planning/prompt.go (the template you are splitting)
- internal/planning/state.go lines 189-300 (PLAN SAVED sentinel handling and the CAS discipline you must copy)
- internal/planning/service.go lines 120-230 (Start: admission, spawn, notify)
- internal/wsingest/epics.go lines 187-330 and 405-450 (phase-table parsing and depends_on validation you are exporting)
- internal/phasediag/outcome.go (OutcomeFromRow — the evidence you feed the agent)

Tasks:
1. Split internal/planning/prompt.go: extract the shared PHASE A protocol into one const, keep BuildPrompt's behaviour and signature identical, and add BuildRevisePrompt(ReviseInput) rendering the revise PHASE B exactly as specified in this doc's "1. Prompt split".
2. Add internal/planning/revise_seed.go with BuildEvidence(db, taskID) returning the rendered phase evidence markdown and the list of DONE phase docs. Extract the "phase is done" derivation currently inline in internal/api/epics.go:151-160 into ONE exported helper and use it from both places — do not write a third copy.
3. Add Service.StartRevise(taskID, reason, triggerPhaseID) per "3. Session start", including the new ErrPlanBusy / ErrRevisionOpen sentinels, the ScratchRoot field, and mode='revise' / revise_task_id on the inserted row. Make Start insert mode='plan' explicitly.
4. Extend wizardRow/wizardCols/scanWizard and WizardStatus with mode + reviseTaskId (JSON names: "mode", "reviseTaskId" — Phase 4 mirrors them verbatim).
5. Add the REVISION STAGED sentinel handling in OnSessionTurns per "4. Sentinel handling". A revise session emitting PLAN SAVED must NOT be marked done. mode='plan' behaviour must stay byte-for-byte identical.
6. Add internal/planning/stage.go implementing Stage() with EVERY validation rule listed in "5. Staging ingest + validation", steps 1-8. Export the wsingest table parser + depends-on extraction you need instead of duplicating them.
7. Wire ScratchRoot in cmd/swarmery/main.go to filepath.Join(filepath.Dir(<db path>), "revisions").
8. Tests: prompt-split regression (BuildPrompt output unchanged for a fixed idea); BuildRevisePrompt contains the scratch dir, the done-doc list and the REVISION STAGED sentinel; StartRevise refusing on a running phase and on an already-open revision; OnSessionTurns staging a valid scratch dir end to end (temp dirs + a fake plan dir) and rejecting each validation failure (bad action, escaping path, done-doc target, missing Completion Report stub, dangling depends_on, Doc cell naming a file that will not exist); a revise session emitting PLAN SAVED staying non-done.

Do NOT add HTTP routes and do NOT write anything into a real plan dir in this phase.

Verify (paste real output into the Completion Report):
  gofmt -l internal/planning internal/wsingest
  go vet ./...
  go test ./internal/planning/... ./internal/wsingest/... ./internal/planrev/...
  go test -cover ./internal/planning/...

Commit with a conventional commit (scope: swarmery), open a PR into main, and report: the exported wsingest symbols you added, the validation rules implemented, verification output, deviations.
```

## Acceptance criteria

- [x] `BuildPrompt` output for a fixed idea is unchanged from `main` (regression test), and the PHASE A protocol exists as exactly one shared constant used by both templates.
- [x] `BuildRevisePrompt` renders: the plan dir, the scratch dir, the done-doc immutability list, the `## Completion Report` requirement, the `revision.json` manifest contract, and the `REVISION STAGED:` sentinel — and never the `PLAN SAVED:` instruction.
- [x] `StartRevise` inserts a `planning_sessions` row with `mode='revise'` and `revise_task_id`, creates the scratch dir, and spawns the runner in the project dir.
- [x] `StartRevise` returns `ErrPlanBusy` when a phase of that plan is running or a plan run is live, and `ErrRevisionOpen` when a staged revision already exists — both covered by tests.
- [x] A revise session that emits `PLAN SAVED:` is NOT marked done and falls through to the raw fallback (test).
- [x] `REVISION STAGED:` with a path inside `ScratchRoot` produces `plan_revisions` + `plan_revision_files` rows with correct `action`, `base_hash` of the live file, and full proposed content; the scratch dir is removed; the session is `done` (test).
- [x] Each of these is rejected with no revision row inserted and the session left resumable: unknown action; absolute or `..` path; new `step-*.md`; target that is a done phase doc; target of a running phase; phase doc missing `## Completion Report`; README table with a dangling `depends_on`; README `Doc` cell naming a file absent after the revision.
- [x] The phase-done derivation exists in exactly one exported helper, used by both `internal/api/epics.go` and the evidence builder.
- [x] `mode='plan'` planning behaviour is unchanged; no HTTP route added in this phase.
- [x] `gofmt -l` clean; `go vet ./...` clean; `go test ./internal/planning/... ./internal/wsingest/... ./internal/planrev/...` green; `go test -cover ./internal/planning/...` ≥ 70%.

## Completion Report

**Status: DONE** — all 10 acceptance criteria ticked. Executed 2026-08-11 in an isolated worktree; commit `6713c6a feat(swarmery): ✨ revise-mode planning session + staging ingest` on branch `swarm/phase-6899`, fast-forwarded onto Phase 1's `7de5c8e` (see deviations).

### What shipped

- **Prompt split** (`internal/planning/prompt.go`): the PHASE A interview protocol now lives in exactly one `phaseAProtocol` const shared verbatim by `promptTemplate` and the new `revisePromptTemplate`. `BuildPrompt` output is byte-identical to main (sha256-pinned regression test, hash captured pre-refactor: `85930618…a848`, 3725 bytes). `BuildRevisePrompt(ReviseInput)` renders the revise PHASE B exactly as specified: plan-dir prohibition, scratch-dir whole-file contract, done-doc immutability list, Completion Report rule, README-table rule, `revision.json` manifest contract, `REVISION STAGED:` sentinel — and never the PLAN SAVED completion instruction.
- **Evidence bundle** (`internal/planning/revise_seed.go`): `BuildEvidence(db, taskID)` renders a per-phase markdown table (seq, doc, ticked/total, run_state, `phasediag.OutcomeFromRow` outcome, run_branch, run_error) and returns the DONE-doc list.
- **One phase-done derivation**: extracted as **`phasediag.CriteriaMet(done, total)`**, now used by `internal/api/epics.go` (`planStatus`), `phasediag.Outcome`'s completed branch, and the evidence builder — no third copy exists.
- **`Service.StartRevise(taskID, reason, triggerPhaseID)`** (`internal/planning/service.go`): resolves project + plan dir from the workspace task row (the `resolveEpicDirs` SELECT duplicated with a do-not-drift comment; no `internal/api` import), refuses with new sentinels `ErrPlanBusy` (running phase OR live `plan_runs` row) and `ErrRevisionOpen` (`planrev.LatestStaged` non-nil), plus `ErrTaskNotFound`/`ErrNoPlan`, creates `ScratchRoot/<uuid>`, inserts the wizard row with `mode='revise'`, `revise_task_id`, `idea`=reason, and spawns the runner with cwd = project path. `Start` now inserts `mode='plan'` explicitly. Trigger phase is held in an in-memory `triggers` map (uuid→phase id) — a restart mid-interview degrades origin to `operator_revise` (documented in code).
- **Sentinel handling** (`internal/planning/state.go` + `stage.go:onReviseTurn`): `OnSessionTurns` branches on `row.mode` BEFORE the PLAN SAVED check; `mode='plan'` is byte-for-byte untouched. A revise session emitting `PLAN SAVED:` logs a warning and falls to the raw fallback — never done. `REVISION STAGED:` with a path inside `ScratchRoot` calls `Stage`; an outside path falls to the raw fallback. `wizardRow`/`wizardCols`/`scanWizard` and `WizardStatus` gained `mode` + `reviseTaskId` (frozen JSON names `"mode"`/`"reviseTaskId"`).
- **Staging ingest** (`internal/planning/stage.go`): `Stage` implements all 8 spec steps — manifest read/parse, closed action set, path contract (relative, no `..`, `README.md`/`phase-*.md` only, `step-*.md` refused with a legacy-specific message), on-disk existence rules per action, done-doc + running-phase protection (target AND rename source), Completion Report heading required in every proposed phase doc, post-revision doc set + README table validation via the exported parser, then `planrev.Insert` (origin from the trigger map, reason = the session's idea, summary = `running_plan`), `os.RemoveAll(scratch)` and CAS→`done`. Every validation failure leaves the session in `awaiting_answer` with `REVISION REJECTED: <precise error>` appended to `raw_reply`, scratch dir kept, nothing inserted, idempotent on re-ingest (no notify loop).
- **wsingest export** (`internal/wsingest/plan_table.go`): **`ParsePlanTable(readme) ([]PlanPhase, error)`** + **`PlanPhase`** struct + **`ErrNoPlanTable`** — wraps the scanner's own `parsePlanTable` (unchanged), returning RAW unpruned `DependsOn` so the validator sees dangling numbers.
- **Wiring** (`cmd/swarmery/main.go`): `planningSvc.ScratchRoot = filepath.Join(filepath.Dir(*dbPath), "revisions")`. No HTTP route added.

### Tests added

`revise_prompt_test.go` (prompt regression by sha256 + shared-const assertion + revise-prompt contract), `stage_test.go` (BuildEvidence; StartRevise happy/ErrTaskNotFound/ErrNoPlan/ErrPlanBusy×2/ErrRevisionOpen; PLAN SAVED-never-done; staging happy path incl. base_hash + scratch removal + live-plan-untouched; rename+delete; diagnosis origin/trigger; 12 rejection cases each asserting zero rows + resumable session; rejection idempotency; outside-scratch-root path; plan-mode isolation; revise interview question turn), `wsingest/plan_table_test.go` (exported parser + raw deps + ErrNoPlanTable). One pre-existing api test updated: `TestWizardGET_DTOFieldNames` now expects the two additive frozen fields `mode`/`reviseTaskId`.

### Verification output (real)

```
$ gofmt -l internal/planning internal/wsingest
(clean)
$ go vet ./...
(clean)
$ go test ./internal/planning/... ./internal/wsingest/... ./internal/planrev/...
ok  …/internal/planning   5.426s
ok  …/internal/wsingest   3.586s
ok  …/internal/planrev    (cached)
$ go test -cover ./internal/planning/...
ok  …/internal/planning   4.476s  coverage: 85.5% of statements
$ go test ./internal/phasediag/... ./internal/api/ ./internal/store/
ok  (all three)
```

### Deviations & notes

1. **Branch base**: the doc says branch `feat/plan-revision-session` from `main` "after Phase 1 merges" — Phase 1 (`7de5c8e`) was not yet merged to main, so this run's branch `swarm/phase-6899` was fast-forwarded onto Phase 1's commit (`swarm/phase-6898`) to satisfy the dependency. Merge order: Phase 1's PR first, then this one.
2. **`ReviseInput` extended**: the spec's struct listed only Reason/PlanDir/ScratchDir/PlanTitle/Evidence/DoneDocs, yet its seed section requires the full README + every phase doc; two fields were added (`Readme string`, `Docs []SeedDoc`) to keep `BuildRevisePrompt` pure and testable. Internal-only type; nothing downstream freezes it.
3. **Extra guards beyond the listed rejections**: missing/empty `revision.json`, README `delete`/`rename` refused (a plan needs its README), `create` over an existing file, `update`/`delete`/`rename` of a missing file — all tested.
4. **Table validation scope**: the post-revision README (proposed when the revision carries one, live otherwise) is validated strictly — raw `DependsOn`, no `pruneDanglingDeps`. A README with *no recognizable table* is tolerated, mirroring the scanner's one-phase-per-doc fallback. Committed to via the test suite; if a live plan with stray numbers in "Depends on" cells ever blocks a doc-only revision, the agent fixes the README in the same revision (the error message says exactly which number dangles).
5. `StartRevise` is callable but unrouted, as specified — Phase 3 adds `POST /api/epics/{taskId}/revisions`.
