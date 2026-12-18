# Phase 1 — Revision storage + store layer

| | |
|---|---|
| **Repo** | swarmery — `/Volumes/Work/swarmery/tools/swarmery` |
| **Branch** | `feat/plan-revision-store` (from `main`) |
| **Depends on** | — |
| **Estimate** | ~0.5 day |

## Objective

Create the durable home for a staged plan revision: one migration adding `plan_revisions` + `plan_revision_files` and the `mode` / `revise_task_id` columns on `planning_sessions`, plus a new `internal/planrev` package with the CRUD and query helpers the later phases call. No behaviour changes anywhere else — after this phase the daemon builds, tests pass, and nothing in the UI is different.

## Design

### 1. Migration

`internal/store/migrations` currently ends at `0051_task_dispatch_truth.sql`. **Run `ls internal/store/migrations | tail -3` first** — a parallel plan (runcore) also assumes `0052`. Take the next genuinely free number; the file below is written as `0052_plan_revisions.sql`, rename consistently if `0052` is taken.

```sql
-- Plan revisions: a staged, reviewable proposal to change an already-saved plan.
-- Files live in the DB until the operator applies them; the plan dir on disk is
-- untouched while a revision is 'staged'.

CREATE TABLE plan_revisions (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    workspace_task_id INTEGER NOT NULL,
    plan_dir          TEXT    NOT NULL,          -- absolute plan/ dir resolved at staging time
    session_uuid      TEXT,                      -- the revise planning session that produced it
    status            TEXT    NOT NULL DEFAULT 'staged',
        -- staged|applied|rejected|superseded|failed
    origin            TEXT    NOT NULL DEFAULT 'operator_revise',
        -- operator_revise|phase_diagnosis
    trigger_phase_id  INTEGER,                   -- epic_phases.id when started from a diagnosis
    reason            TEXT    NOT NULL DEFAULT '',
    summary           TEXT,                      -- JSON PlanningSummary snapshot
    error             TEXT,                      -- validation/apply failure detail
    created_at        TEXT    NOT NULL,
    decided_at        TEXT,
    decided_by        TEXT                       -- 'operator' on apply/reject; 'system' on supersede
);
CREATE INDEX idx_plan_revisions_task ON plan_revisions(workspace_task_id, id DESC);
CREATE INDEX idx_plan_revisions_status ON plan_revisions(status);

CREATE TABLE plan_revision_files (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    revision_id  INTEGER NOT NULL REFERENCES plan_revisions(id) ON DELETE CASCADE,
    doc_path     TEXT    NOT NULL,   -- plan-dir-RELATIVE target path (e.g. "phase-3-api.md")
    action       TEXT    NOT NULL,   -- create|update|delete|rename
    rename_from  TEXT,               -- plan-dir-relative source, set iff action='rename'
    base_hash    TEXT,               -- sha256 hex of the live file when staged; NULL for create
    proposed     TEXT,               -- full proposed content; NULL for delete
    pre_image    TEXT,               -- bytes replaced at apply time (rollback + audit)
    applied_hash TEXT,               -- sha256 hex actually written
    UNIQUE(revision_id, doc_path)
);

-- Revise mode: a planning session may target an existing plan instead of minting one.
ALTER TABLE planning_sessions ADD COLUMN mode TEXT NOT NULL DEFAULT 'plan';   -- plan|revise
ALTER TABLE planning_sessions ADD COLUMN revise_task_id INTEGER;
```

`action='rename'` carries both `rename_from` and `proposed` (content may change in the same step); a pure rename repeats the old content verbatim.

### 2. `internal/planrev` package

New package, `sql.DB`-only (no HTTP, no `internal/api` import). Files:

- `planrev.go` — types + package doc.
- `store.go` — the queries below.
- `store_test.go` — table-driven tests against a real temp SQLite via `store.Open`.

```go
// Package planrev owns plan revisions: a staged, reviewable proposal to change
// an already-saved plan. A revision outlives the planning session that produced
// it (an operator may apply it hours later), so it is its own package rather
// than state hanging off internal/planning.
package planrev

// Revision statuses — the closed set persisted in plan_revisions.status.
const (
	StatusStaged     = "staged"
	StatusApplied    = "applied"
	StatusRejected   = "rejected"
	StatusSuperseded = "superseded"
	StatusFailed     = "failed"
)

// Origins — provenance of WHAT started the revision. The original ask behind
// this feature was "no way to see if it was manual or automated", so origin is
// a column, never inferred prose.
const (
	OriginOperator  = "operator_revise"
	OriginDiagnosis = "phase_diagnosis"
)

// File actions.
const (
	ActionCreate = "create"
	ActionUpdate = "update"
	ActionDelete = "delete"
	ActionRename = "rename"
)

type File struct {
	ID          int64  `json:"id"`
	DocPath     string `json:"docPath"`
	Action      string `json:"action"`
	RenameFrom  string `json:"renameFrom,omitempty"`
	BaseHash    string `json:"baseHash,omitempty"`
	Proposed    string `json:"-"`             // never in a list DTO; detail endpoint renders a diff
	AppliedHash string `json:"appliedHash,omitempty"`
}

type Revision struct {
	ID             int64   `json:"id"`
	WorkspaceTaskID int64  `json:"workspaceTaskId"`
	PlanDir        string  `json:"planDir"`
	SessionUUID    string  `json:"sessionUuid,omitempty"`
	Status         string  `json:"status"`
	Origin         string  `json:"origin"`
	TriggerPhaseID *int64  `json:"triggerPhaseId,omitempty"`
	Reason         string  `json:"reason"`
	Summary        string  `json:"-"`         // raw JSON; the api layer re-marshals
	Error          string  `json:"error,omitempty"`
	CreatedAt      string  `json:"createdAt"`
	DecidedAt      string  `json:"decidedAt,omitempty"`
	DecidedBy      string  `json:"decidedBy,omitempty"`
	Files          []File  `json:"files,omitempty"`
}
```

Store functions (all take `*sql.DB`, all return wrapped errors):

| Function | Behaviour |
|---|---|
| `Insert(db, rev Revision, files []File) (int64, error)` | One transaction: insert the revision row + every file row. Rejects an empty file list with `ErrEmptyRevision`. |
| `Get(db, id int64) (*Revision, error)` | Revision + files (files ordered by `doc_path`). `nil, nil` when absent. |
| `ListByTask(db, taskID int64) ([]Revision, error)` | Newest first, files included (needed for the history list's "3 docs changed" line). |
| `LatestStaged(db, taskID int64) (*Revision, error)` | The one revision a task may have open at a time. |
| `Decide(db, id int64, status, decidedBy, ts string) (bool, error)` | CAS: `UPDATE … SET status=?, decided_by=?, decided_at=? WHERE id=? AND status='staged'`. Returns `false` when 0 rows — a concurrent Apply/Reject already won. Accepts only `applied`/`rejected`/`superseded`/`failed`. |
| `StampApplied(tx *sql.Tx, fileID int64, preImage, appliedHash string) error` | Per-file audit stamp, called inside Apply's transaction (Phase 3). |
| `SetError(db, id int64, msg, ts string) error` | Moves a revision to `failed` with detail. |

Two sentinel errors: `ErrEmptyRevision`, `ErrNotStaged`. Add `Sha256Hex(b []byte) string` in `planrev` (same encoding as `sysedit.sha256Hex`, `internal/sysedit/sysedit.go:392`) so hashing lives in one place for Phases 2 and 3.

**Guard rails to encode in the code, not the doc:**
- `Insert` validates every `action` against the closed set and requires `rename_from` iff `action='rename'`, `proposed != ""` unless `action='delete'`.
- `doc_path` must be plan-dir-relative, contain no `..` segment, and no leading `/` — reject with an error, because Phase 3 joins it onto `plan_dir`.

## Tasks

1. `ls internal/store/migrations | tail -3`; pick the next free number; write the migration file above under that number.
2. Add a `internal/store/migrate_00NN_test.go` following the shape of `migrate_0051_test.go`: open a fresh DB, assert both new tables and both new `planning_sessions` columns exist, and assert the migration is idempotent on re-open.
3. Create `internal/planrev/{planrev.go,store.go}` with the types, constants, sentinel errors, `Sha256Hex`, and the seven store functions.
4. Create `internal/planrev/store_test.go`: happy-path insert+get round trip; file-ordering; `Decide` CAS losing on a second call; `ListByTask` ordering; `Insert` rejecting a bad action, a missing `rename_from`, a `..` doc path, and an empty file list.
5. `gofmt -l .` clean, `go vet ./...`, `go test ./internal/planrev/... ./internal/store/...`.

## Verification

```bash
cd /Volumes/Work/swarmery/tools/swarmery
gofmt -l internal/planrev internal/store
go vet ./...
go test ./internal/planrev/... ./internal/store/...
go test -cover ./internal/planrev/...   # must be >= 70%
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery   Branch: feat/plan-revision-store (branch from main)

Work in an isolated git worktree (NOT under /Volumes/Work/swarmery-worktrees — the daemon's janitor sweeps foreign dirs there). Other agents commit in this repo concurrently: stage explicit paths only.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/11/plan-revision-staged-diff/plan/README.md (architecture + locked decisions)
- internal/store/migrations/0034_planning_wizard.sql (the planning_sessions/planning_turns shape you are extending)
- internal/store/migrations/0051_task_dispatch_truth.sql and internal/store/migrate_0051_test.go (migration + migration-test conventions)
- internal/sysedit/sysedit.go lines 40-80 and 380-395 (ConflictError shape and sha256Hex encoding you are mirroring)

Tasks:
1. Run `ls internal/store/migrations | tail -3`. Take the next FREE migration number (0052 may already be taken by a parallel branch). Write the migration exactly as specified in this phase doc's "1. Migration" section: tables plan_revisions and plan_revision_files, plus ALTER TABLE planning_sessions ADD COLUMN mode / revise_task_id.
2. Add internal/store/migrate_00NN_test.go (same number) modelled on migrate_0051_test.go: fresh DB has both tables and both new columns; re-opening the DB is idempotent.
3. Create package internal/planrev with planrev.go (package doc, status/origin/action constants, File and Revision structs, ErrEmptyRevision, ErrNotStaged, Sha256Hex) and store.go (Insert, Get, ListByTask, LatestStaged, Decide, StampApplied, SetError) exactly as specified in "2. internal/planrev package". Insert must validate the closed action set, require rename_from iff action='rename', require proposed unless action='delete', and reject doc_path values that are absolute or contain a ".." segment.
4. Write internal/planrev/store_test.go covering: insert+get round trip with files ordered by doc_path; ListByTask newest-first; Decide CAS returning false on the second call; each Insert validation rejection; empty file list rejected.
5. Do NOT wire anything into internal/api, internal/planning, or cmd/swarmery in this phase. No UI changes.

Verify (paste real output into the Completion Report):
  gofmt -l internal/planrev internal/store
  go vet ./...
  go test ./internal/planrev/... ./internal/store/...
  go test -cover ./internal/planrev/...

Commit with a conventional commit (scope: swarmery), open a PR into main, and report back: the migration number you took, the files added, the verification output, and anything you deviated from.
```

## Acceptance criteria

- [x] A new migration (next free number, verified against `ls internal/store/migrations | tail -3`) creates `plan_revisions` and `plan_revision_files` and adds `mode` + `revise_task_id` to `planning_sessions`.
- [x] `internal/store/migrate_00NN_test.go` asserts both tables and both new columns exist on a fresh DB and that re-opening is idempotent.
- [x] `internal/planrev` exposes `Insert`, `Get`, `ListByTask`, `LatestStaged`, `Decide`, `StampApplied`, `SetError`, `Sha256Hex`, plus `ErrEmptyRevision` and `ErrNotStaged`.
- [x] `Insert` rejects: an unknown action, `rename` without `rename_from`, a non-`delete` file with empty content, an absolute or `..`-containing `doc_path`, and an empty file list — each covered by a test.
- [x] `Decide` is a CAS on `status='staged'` and returns `false` (no error) when it loses.
- [x] `internal/planrev` imports neither `internal/api` nor `net/http`.
- [x] `gofmt -l` clean; `go vet ./...` clean; `go test ./internal/planrev/... ./internal/store/...` green; `go test -cover ./internal/planrev/...` ≥ 70%.
- [x] No behaviour change: the daemon builds and the existing planning/plans endpoints are untouched.

## Completion Report

**Status: DONE** — executed 2026-08-11 in isolated worktree, branch `swarm/phase-6898` (headless run; the plan's suggested branch name `feat/plan-revision-store` was superseded by the runner's worktree branch).

### What shipped

- **Migration `0052_plan_revisions.sql`** — `0052` was free (verified: migrations end at `0051_task_dispatch_truth.sql`; the runcore plan had not taken it). Creates `plan_revisions` + `plan_revision_files` (with `ON DELETE CASCADE` and `UNIQUE(revision_id, doc_path)`), both indexes, and adds `mode` (`DEFAULT 'plan'`) + `revise_task_id` to `planning_sessions` — exactly the SQL from this doc's Design section.
- **`internal/store/migrate_0052_test.go`** — fresh-DB test (both tables via `sqlite_master`, all columns via `mustHaveColumns`, migration recorded as version 52) and populated-DB test (`migrateUpTo(51)`, pre-0052 planning session reads `mode='plan'` / `revise_task_id=NULL`, second `Migrate` run is a no-op).
- **`internal/planrev/planrev.go`** — package doc, status/origin/action constants, `File`/`Revision` structs (spec shapes verbatim, incl. `json:"-"` on `Proposed`/`Summary`), sentinels `ErrEmptyRevision`/`ErrNotStaged`, and `Sha256Hex` (same encoding as `sysedit.sha256Hex`; `ErrNotStaged` is declared for Phase 3's apply path, nothing in this phase can consume it yet).
- **`internal/planrev/store.go`** — all seven store functions per the spec table: transactional `Insert` (validates the closed action set, `rename_from` iff rename, `proposed` required unless delete, doc paths must be relative with no `..` segment — `rename_from` gets the same path validation since Phase 3 joins it onto `plan_dir` too), `Get` (nil,nil on absent; files ordered by `doc_path`), `ListByTask` (newest first, files included), `LatestStaged`, `Decide` (CAS on `status='staged'`, returns `false` without error on loss, rejects non-decision statuses), `StampApplied` (tx-scoped, errors on a missing file row), `SetError` (→ `failed`, `decided_by='system'`). Empty optional strings persist as SQL NULL to match the schema comments.
- **`internal/planrev/store_test.go`** — insert+get round trip with out-of-order files asserted back in `doc_path` order; `Get` absent → nil,nil; 11-case `Insert` validation table (incl. `..` mid-path, `..` in `rename_from`, rename_from on a non-rename, delete carrying content, one bad file poisoning the batch, zero rows surviving rejected batches); `ListByTask` newest-first + cross-task isolation; `LatestStaged` lifecycle; `Decide` CAS (second call loses without error, losing call doesn't mutate the row, `staged`/unknown statuses rejected); `StampApplied` + `SetError`; `Sha256Hex` locked to the known empty-string digest.

### Commits (worktree, not pushed per headless contract)

- `7de5c8e` `feat(swarmery): ✨ plan revision storage — 0052 migration + internal/planrev store` (5 files, +793)
- `ebd149e` `chore(swarmery): 🧹 gofmt pre-existing comment quote in migrate_0047_test.go` (see deviations)

### Verification output (real)

```
$ gofmt -l internal/planrev internal/store
(clean)
$ go vet ./...
(clean)
$ go test ./internal/planrev/... ./internal/store/...
ok  github.com/atretyak1985/swarmery/tools/swarmery/internal/planrev  1.040s
ok  github.com/atretyak1985/swarmery/tools/swarmery/internal/store    1.835s
$ go test -cover ./internal/planrev/...
ok  github.com/atretyak1985/swarmery/tools/swarmery/internal/planrev  0.640s  coverage: 82.3% of statements
$ go build ./...
(clean — daemon builds, no api/planning/cmd wiring touched)
$ grep -rn "net/http\|internal/api" internal/planrev/
(no matches)
```

### Deviations

1. **Pre-existing gofmt failure fixed in passing**: `gofmt -l internal/store` flagged `migrate_0047_test.go` (a smart-quote in a comment, from commit `4fbc889` — not this phase's work). Fixed as a separate one-line `chore` commit so the phase's verification command is genuinely clean.
2. **Extra guard beyond the spec**: `Insert` also rejects `rename_from` set on a non-rename action and `proposed` set on a delete — the "iff"/NULL contracts from the schema comments, enforced rather than assumed.
3. **No PR opened**: the copy-paste prompt says "open a PR into main", but the headless-runner contract for this execution forbids push/PR; commits stay on the worktree branch for the operator to ship.
