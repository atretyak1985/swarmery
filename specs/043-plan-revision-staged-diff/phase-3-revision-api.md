# Phase 3 — API: diff, apply, reject

| | |
|---|---|
| **Repo** | swarmery — `/Volumes/Work/swarmery/tools/swarmery` |
| **Branch** | `feat/plan-revision-api` (from `main`, after Phase 2 merges) |
| **Depends on** | Phase 1, Phase 2 |
| **Estimate** | ~1.5 days |

## Objective

Expose revisions over HTTP and implement the only irreversible step in the feature: **Apply** — atomic, conflict-guarded, run-aware, and history-preserving. After this phase the whole loop works from `curl`; Phase 4 only puts a face on it.

## Design

### 1. Routes

Registered in `internal/api/routes.go` next to the existing epic routes (line ~288-314); every write carries `requireLocalOrigin`, matching the file's convention.

```go
mux.HandleFunc("POST /api/epics/{taskId}/revisions", requireLocalOrigin(h.startRevision))
mux.HandleFunc("GET /api/epics/{taskId}/revisions", h.listRevisions)
mux.HandleFunc("GET /api/revisions/{revisionId}", h.getRevision)
mux.HandleFunc("POST /api/revisions/{revisionId}/apply", requireLocalOrigin(h.applyRevision))
mux.HandleFunc("POST /api/revisions/{revisionId}/reject", requireLocalOrigin(h.rejectRevision))
```

New file `internal/api/revisions.go` (+ `revisions_test.go`). `planningSvc == nil` ⇒ 503, matching `internal/api/planning.go`'s attach discipline.

| Route | Body | Response / codes |
|---|---|---|
| `POST /api/epics/{taskId}/revisions` | `{"reason": "...", "phaseId": 12}` (`phaseId` optional) | `202 {"sessionUuid": "…"}`. `409` on `ErrPlanBusy` / `ErrRevisionOpen` / a planning session already active for the project; `404` unknown task; `400` empty reason. `origin` = `phase_diagnosis` when `phaseId` is set, else `operator_revise`. |
| `GET /api/epics/{taskId}/revisions` | — | `200 {"revisions":[…]}` newest first; each item carries status, origin, reason, timestamps, `decidedBy`, and a `files` array of `{docPath, action, renameFrom}` (no content). |
| `GET /api/revisions/{revisionId}` | — | `200 {"revision": {...}, "files":[{docPath, action, renameFrom, stale, diff}]}`. `diff` = `textdiff.UnifiedDiff("a/"+path, "b/"+path, live, proposed)` computed **at request time**; `stale` = live hash ≠ `base_hash`. A `delete` diffs live→"" ; a `create` diffs ""→proposed. |
| `POST /api/revisions/{revisionId}/apply` | — | `200 {"status":"applied","files":N}`. `409` conflict body `{"error":"…","conflicts":[{"docPath":…,"baseHash":…,"diskHash":…,"diff":…}]}` (shape mirrors `internal/sysedit`'s 409, `sysedit.go:63-67`); `409` when a target phase is running; `409` when the revision is not `staged`; `404` unknown. |
| `POST /api/revisions/{revisionId}/reject` | `{"note":"…"}` optional | `200 {"status":"rejected"}`; `409` when not `staged`. Appends the note to `reason` as `Rejected: …` and stamps `decided_by='operator'`. |

### 2. Apply — `internal/planrev/apply.go`

`Apply(db *sql.DB, id int64, now func() time.Time, rescan func(planDir string)) (int, error)`. Ordered, and the order is the design:

1. Load the revision + files; `ErrNotStaged` unless `status='staged'`.
2. **Run guard.** For every target doc, look up its `epic_phases` row by `(workspace_task_id, doc_path)`; if any has `run_state='running'`, abort with `ErrPhaseRunning` (no writes).
3. **Conflict check.** For each file with a `base_hash`, hash the live bytes; collect mismatches. Any mismatch ⇒ `ConflictError{Conflicts: []Conflict{{DocPath, BaseHash, DiskHash, Diff}}}` where `Diff = textdiff.UnifiedDiff("base/"+p, "disk/"+p, "", live)` when the base content is unavailable — the base content is not stored, so the honest diff is `proposed` vs `disk`; label it that way in the JSON (`"diff"` header lines carry the names). No writes.
4. **Write phase.** For each file, in a deterministic order (deletes and renames before creates/updates so a rename into a freed name works):
   - capture `pre_image` (live bytes, `""` for a create);
   - `rename`: `os.Rename(planDir/renameFrom, planDir/docPath)` then write the proposed content;
   - `create`/`update`: write to `planDir/.tmp-rev-<id>-<base>` then `os.Rename` over the target (atomic within the dir);
   - `delete`: `os.Remove`.
   Track every completed step. On ANY error, **roll back** every completed step from the recorded `pre_image`s / reverse renames, then return the error with the revision stamped `failed` via `planrev.SetError`.
5. **History carry.** For every `rename`, `UPDATE epic_phases SET doc_path=? WHERE workspace_task_id=? AND doc_path=?` **before** the rescan. This is deliberate: `carryAcrossRenames` (`internal/wsingest/epics.go:776`) only carries state when the vanished/new match is 1:1 *on seq*, so a revision that renumbers phases would otherwise drop `run_state`, `run_branch`, `run_checkboxes_*` and `activated_board_task_id` on the next scan.
6. **Stamp.** Inside one transaction: `StampApplied` per file (pre-image + `applied_hash`) and `Decide(id, StatusApplied, "operator", now)`. If `Decide` returns `false` (a concurrent reject won) the files are already on disk — log `error:` loudly and still return success for the write, because the disk is the truth; the test asserts this documented behaviour.
7. **Rescan once**, after everything: call the injected `rescan(planDir)` so the Plans page never renders a half-applied plan. Wire it in `cmd/swarmery/main.go` to the wsingest scan entry point already used after `PUT /api/epics/{taskId}/docs` (see `internal/api/epics.go:504` for how that handler pokes the scanner — reuse the same call, do not invent a second path).

`Apply` lives in `internal/planrev` (not `internal/api`) so it stays testable without HTTP and cannot grow handler concerns.

### 3. Supersede

When `StartRevise` succeeds while an older revision is `staged`, Phase 2 already refuses. Keep it that way here — but `POST /api/epics/{taskId}/revisions` must map `ErrRevisionOpen` to a 409 whose body names the open revision id, so the UI can offer "review the open revision" instead of a dead end.

## Verification

```bash
cd /Volumes/Work/swarmery/tools/swarmery
gofmt -l internal/api internal/planrev
go vet ./...
go test ./internal/api/... ./internal/planrev/...
go test -cover ./internal/planrev/...
```

Manual smoke (daemon running on :7777, an epic with a staged revision from Phase 2's tests or a real revise session):

```bash
curl -s localhost:7777/api/epics/42/revisions | jq
curl -s localhost:7777/api/revisions/1 | jq '.files[] | {docPath, stale, diff: (.diff | split("\n") | .[0:6])}'
curl -s -XPOST localhost:7777/api/revisions/1/apply | jq
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery   Branch: feat/plan-revision-api (branch from main after Phase 2 is merged)

Work in an isolated git worktree (NOT under /Volumes/Work/swarmery-worktrees). Stage explicit paths only.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/11/plan-revision-staged-diff/plan/README.md
- phase-1-revision-store.md and phase-2-revise-session.md in the same dir (the tables, planrev API, and StartRevise you build on)
- internal/api/routes.go lines 280-320 (route conventions, requireLocalOrigin)
- internal/api/epics.go lines 490-600 (putPlanDoc/patchPlanDoc: how a plan-doc write resolves the plan dir and pokes the scanner — reuse that exact rescan call)
- internal/sysedit/sysedit.go lines 40-80 and 175-200 and 295-320 (ConflictError shape and conflict construction you are mirroring)
- internal/textdiff/textdiff.go (UnifiedDiff signature)
- internal/wsingest/epics.go lines 740-835 (snapshotPhases / carryAcrossRenames — why Apply moves doc_path explicitly)

Tasks:
1. Add internal/planrev/apply.go implementing Apply(db, id, now, rescan) exactly as specified in "2. Apply", steps 1-7, including ConflictError/Conflict types, ErrPhaseRunning, the rollback-from-pre-images path, the explicit epic_phases doc_path move on rename, and the single post-write rescan.
2. Add internal/api/revisions.go with the five handlers and register the five routes in internal/api/routes.go per "1. Routes". Map sentinels to codes exactly as tabulated. planningSvc == nil ⇒ 503.
3. GET /api/revisions/{revisionId} computes each file's unified diff at request time via textdiff.UnifiedDiff and reports stale = (live hash != base_hash). Never return the raw proposed content as a separate field — the diff is the contract.
4. Wire the rescan callback in cmd/swarmery/main.go to the same scanner entry point putPlanDoc already uses.
5. Tests in internal/planrev/apply_test.go: happy path over a temp plan dir (update + create + rename + delete in one revision) leaving exactly the expected files; conflict detection when a file changed on disk after staging, with NO writes performed; refusal when a target phase row has run_state='running'; rollback restoring every file when the 3rd of 4 writes fails (inject a failure, e.g. an unwritable target); epic_phases.doc_path moved on rename and run_state preserved; Decide losing to a concurrent reject leaving the disk applied and logging.
6. Tests in internal/api/revisions_test.go using the httptest handler idiom already in the package: 202 on start, 409 on ErrPlanBusy / ErrRevisionOpen (body names the open revision id), 404 unknown ids, 409 conflict body shape, 200 apply/reject, 503 when planningSvc is nil.

Verify (paste real output into the Completion Report):
  gofmt -l internal/api internal/planrev
  go vet ./...
  go test ./internal/api/... ./internal/planrev/...
  go test -cover ./internal/planrev/...

Commit with a conventional commit (scope: swarmery), open a PR into main, and report: the route table as implemented, how rollback is tested, verification output, deviations.
```

## Acceptance criteria

- [x] All five routes exist with the specified methods, paths, and status-code mapping; writes are wrapped in `requireLocalOrigin`; a nil planning service yields 503.
- [x] `GET /api/revisions/{id}` returns one unified diff per file computed at request time, plus a `stale` flag derived from `base_hash` vs the live file.
- [x] Apply performs no writes when any `base_hash` is stale, and returns a 409 body listing every conflicting `docPath` with `baseHash`, `diskHash`, and a diff.
- [x] Apply refuses (409, no writes) when any target phase has `run_state='running'`, and when the revision is not `staged`.
- [x] Apply is atomic: an injected mid-sequence failure leaves every file byte-identical to its pre-revision content, and the revision is stamped `failed` with the error.
- [x] A `rename` in an applied revision moves `epic_phases.doc_path` explicitly, and the phase's `run_state` / `run_branch` / `run_checkboxes_*` survive the subsequent rescan (test asserts this, including a renumbered phase where `carryAcrossRenames` would not have carried).
- [x] The scanner is poked exactly once per Apply, after all writes and renames, through the same entry point `putPlanDoc` uses.
- [x] `pre_image` and `applied_hash` are stamped for every applied file.
- [x] `internal/planrev` still imports neither `internal/api` nor `net/http`.
- [x] `gofmt -l` clean; `go vet ./...` clean; `go test ./internal/api/... ./internal/planrev/...` green; `go test -cover ./internal/planrev/...` ≥ 70%.

## Completion Report

**Status: DONE** — all 10 acceptance criteria ticked. Commit `6cf7918` on branch `swarm/phase-6900` (worktree branch; based on `swarm/phase-6899` = Phase 1+2, fast-forwarded since Phase 2 had not merged to main yet). Not pushed per headless-run contract.

### What shipped

**Routes as implemented** (`internal/api/routes.go`, plan-revision block after the plan-run routes):

| Route | Handler | Codes |
|---|---|---|
| `POST /api/epics/{taskId}/revisions` (localOrigin) | `startRevision` | 202 `{sessionUuid}`; 400 empty reason / bad JSON; 404 unknown task; 409 plan busy / revision open (body carries `revisionId` of the open one) / no plan dir / no project path / planner active; 413 reason > 8000; 503 no planning svc |
| `GET /api/epics/{taskId}/revisions` | `listRevisions` | 200 `{revisions:[…]}` newest first, files as `{docPath, action, renameFrom}` only (test asserts proposed content never leaks); 404 unknown task; 503 |
| `GET /api/revisions/{revisionId}` | `getRevision` | 200 `{revision, files:[{docPath, action, renameFrom, stale, diff}]}` — diff computed at request time via `textdiff.UnifiedDiff("a/"+p,"b/"+p, live, proposed)` (rename reads live at `renameFrom`, delete diffs live→"", create ""→proposed); `stale = base_hash set && sha256(live) != base_hash`; 404; 503 |
| `POST /api/revisions/{revisionId}/apply` (localOrigin) | `applyRevision` | 200 `{status:"applied",files:N}`; 409 conflict body `{error, conflicts:[{docPath,baseHash,diskHash,diff}]}` / phase running / not staged; 404; 503 |
| `POST /api/revisions/{revisionId}/reject` (localOrigin) | `rejectRevision` | 200 `{status:"rejected"}` (note appended to reason as `Rejected: …`, `decided_by='operator'`); 409 not staged; 404; 503 |

**`internal/planrev/apply.go`** — `Apply(db, id, now, rescan)` implements steps 1–7 exactly: load+staged gate → run guard (checks both `docPath` and `renameFrom` abs paths against `epic_phases.run_state='running'`, `ErrPhaseRunning`, no writes) → conflict sweep (collects EVERY stale file into `ConflictError{[]Conflict}`, no writes) → ordered writes (deletes → renames → creates/updates; tmp file `.tmp-rev-<id>-<base>` + `os.Rename`; per-step undo journal; any failure rolls all completed steps back from pre-images and stamps `failed` via `SetError`) → one tx carrying `epic_phases.doc_path` for renames + `StampApplied(pre_image, applied_hash)` per file + the decision CAS → single `rescan(planDir)` after everything. A CAS lost to a concurrent reject logs `error:` loudly and still returns success (disk is the truth) — tested. Small refactor in `store.go`: `Decide` now delegates to an `execer`-generic `decide` so the CAS can run inside Apply's tx.

**Rescan wiring** (`cmd/swarmery/main.go`): `api.AttachRevisionRescan` is wired inside the ingest block to `scanner.Scan()` — the same wsingest scanner instance whose fsnotify/tick pass converges `putPlanDoc` writes (that handler has no explicit poke; the scanner IS the entry point, and Apply calls the identical full pass, once). `revisionRescan` stays nil in tests / `--no-ingest` ⇒ no-op.

### Files / commit

- `tools/swarmery/internal/planrev/apply.go` (new), `store.go` (Decide → execer refactor), `apply_test.go` (new, 7 tests)
- `tools/swarmery/internal/api/revisions.go` (new), `revisions_test.go` (new, 9 tests), `routes.go` (5 routes)
- `tools/swarmery/cmd/swarmery/main.go` (rescan attach)
- Commit: `6cf7918 feat(swarmery): ✨ revision API — diff, conflict-guarded atomic apply, reject`

### How rollback is tested

`TestApplyRollsBackOnMidSequenceFailure`: one revision with delete `a.md` + rename `b.md→c.md` + create `d.md` + update `e.md`, where the create target `d.md` is unexpectedly occupied on disk — the 3rd of 4 writes fails (Apply guards create/rename targets against silent overwrite). Asserts: `a.md`/`b.md` byte-identical to pre-revision, `c.md` absent, the stray `d.md` untouched, never-reached `e.md` untouched, no `.tmp-rev-*` leftovers, revision `failed` with the error recorded, rescan never fired. The rename-carry criterion is covered by `TestApplyRenameCarriesPhaseStateAcrossRescan`, which runs a REAL `wsingest.Scanner.Scan()` as the rescan over a renumbering revision (seq 2→3 rename + a new seq-2 doc — exactly the shape `carryAcrossRenames` refuses) and asserts `run_state/run_branch/run_checkboxes_after/activated_board_task_id` survive on the renamed row at its new seq.

### Verification output

```
$ gofmt -l internal/planrev internal/api/revisions.go internal/api/revisions_test.go internal/api/routes.go cmd/swarmery/main.go
(clean)
$ go vet ./...
(clean)
$ go test ./internal/api/... ./internal/planrev/...
ok  github.com/atretyak1985/swarmery/tools/swarmery/internal/api      56.927s
ok  github.com/atretyak1985/swarmery/tools/swarmery/internal/planrev  1.365s
$ go test -cover ./internal/planrev/...
ok  …/internal/planrev  coverage: 80.3% of statements   (floor: 70%)
$ go list -f '{{join .Imports "\n"}}' ./internal/planrev | grep -E 'net/http|internal/api'
(no matches — import hygiene holds)
```

### Deviations / notes

1. **Pre-existing gofmt drift, not touched**: bare `gofmt -l internal/api` flags 8 files (`agent_hub.go`, `analytics.go`, 6 `*_test.go`) that are equally unformatted on `origin/main` (verified against `git show origin/main:…`) — comment-reflow differences from a different gofmt vintage. Out of this phase's scope; every file this phase touched is gofmt-clean.
2. **Conflict diff labels `proposed/` vs `disk/`**: the doc's prose ("the honest diff is proposed vs disk; label it that way") wins over its literal code snippet (`"base/"+p …, "", live`), matching `internal/sysedit`'s fallback naming.
3. **503-when-nil applies to all five routes** (literal reading of "planningSvc == nil ⇒ 503, matching planning.go's attach discipline"), even though only `startRevision` uses the service — consistent with `getPlanning` 503ing on reads in `--no-ingest`.
4. **"Same entry point putPlanDoc uses"**: `putPlanDoc` pokes no scanner explicitly — wsingest's fsnotify/tick loop converges its writes. Apply wires the injected rescan to that same scanner instance's `Scan()` (one deterministic pass, no second path invented).
5. **Manual curl smoke not run**: no daemon with a staged revision was available in the headless worktree; the identical surface is exercised end-to-end by the 9 httptest cases (202/400/404/409-busy/409-open-names-id/conflict-body/apply/reject/503).
6. **Branch naming**: work landed on the runner-assigned worktree branch `swarm/phase-6900` rather than a hand-made `feat/plan-revision-api`; PR/merge deferred to the operator per the headless contract.
