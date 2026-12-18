# Phase 1 — Preserve run state across a plan re-index

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery`) |
| **Branch** | `fix/epic-phase-run-state-survives-rename` |
| **Depends on** | — |
| **Estimate** | 4–6 h |

## Objective

A plan rescan must never destroy the run state of a phase, and must never orphan the
git branch a run committed to — including when the plan's phase docs are renamed or
regenerated wholesale while a run is in flight.

## Background (verified 2026-07-29)

`internal/wsingest/epics.go:469 applyEpics` upserts phases on
`UNIQUE(workspace_task_id, doc_path)` and then deletes by exclusion:

```go
// internal/wsingest/epics.go:543
q := `DELETE FROM epic_phases WHERE workspace_task_id = ?`
if len(ph) > 0 {
    q += ` AND doc_path NOT IN (` + strings.Join(ph, ",") + `)`
}
```

`doc_path` is the identity, so a renamed doc is a delete + insert. The file's comment
(`epics.go:456-466`) anticipates this and accepts it as *"a rare, human, out-of-band
edit"*. Observed reality contradicts that: for `workspace_task_id=72` the whole six-doc
set changed identity at once, machine-side. Rows `1279`/`1280` — stamped by two runs
that the daemon log shows starting and completing — are gone, replaced by `1290..1295`
with every `run_*` column NULL.

Second half of the same defect — the branch name is derived from the row id:

```go
// internal/phaserun/service.go:225
taskName := "phase-" + strconv.FormatInt(phaseID, 10)
branch := "swarm/" + taskName
```

so a new row id orphans `swarm/phase-<oldid>` together with whatever the run committed.

## Design

### 1.1 New column + migration `0043`

Latest applied schema version is `42` (`SELECT max(version) FROM schema_migrations`).
Add `internal/store/migrate_0043*.go` following the shape of the existing
`migrate_00NN` files in `internal/store/`:

```sql
ALTER TABLE epic_phases ADD COLUMN run_branch TEXT;
UPDATE epic_phases SET run_branch = 'swarm/phase-' || id WHERE run_state <> 'idle';
```

The backfill makes old rows agree with the new explicit value, so nothing reads a NULL
branch for a run that already happened.

### 1.2 `phaserun` stamps and reads `run_branch`

In `internal/phaserun/service.go`:

- at `Start` (around the existing `stampStart`, near lines 225-260) write `branch` into
  `run_branch` in the same UPDATE that opens the run interval;
- everywhere the branch is currently re-derived from `phaseID` for teardown, cancel or
  the branch-delete endpoint, read `run_branch` from the row instead. Delete the derived
  form — do not leave it as a fallback (a fallback re-introduces exactly the bug when the
  id has moved). A row with `run_state <> 'idle'` and NULL `run_branch` is a programming
  error: return it as such rather than guessing.

### 1.3 Carry state across a rename in `applyEpics`

Rewrite `applyEpics` (`internal/wsingest/epics.go:469`) so the order inside the existing
transaction is: **snapshot → upsert → carry-over → prune**.

```go
// BEFORE the upsert loop: snapshot the rows that carry daemon-owned state.
type carried struct {
    seq        int
    docPath    string
    runState   string
    runSession sql.NullString
    runStarted, runEnded, runError, runBranch sql.NullString
    runBefore, runAfter sql.NullInt64
    activatedAt sql.NullString
    activatedBoardTaskID sql.NullInt64
}
```

Select those columns for `workspace_task_id = ?` where the row carries anything worth
keeping — `run_state <> 'idle' OR run_session_uuid IS NOT NULL OR activated_board_task_id
IS NOT NULL`.

After the upsert loop, for each snapshot row whose `doc_path` is **not** in the new
`phases` set:

1. find the freshly-written row with the same `seq`;
2. proceed only when that match is unambiguous — exactly one snapshot row and exactly one
   new row for that `seq` — and the new row carries no state of its own
   (`run_state = 'idle' AND run_session_uuid IS NULL AND activated_board_task_id IS NULL`);
3. `UPDATE` the new row with every carried column;
4. `log.Printf("wsingest: epic phase seq=%d carried run state across rename %s → %s", …)`.

Then run the existing prune, with one guard added: **never delete a row whose
`run_state = 'running'` that found no carry-over target.** Keep it and log a warning
(`wsingest: epic phase %d is running but its doc %s vanished — row kept`). An orphan row
is recoverable; a deleted one is not.

Ambiguity policy: when the `seq` match is not 1:1, carry nothing and log a warning naming
the phase. Silently merging two genuinely different phases is worse than losing a chip.

### 1.4 The `readmePresent` guard stays

`epics.go:520-530` already refuses to prune when the plan README is transiently missing.
Leave it exactly as is — it defends a different failure (a plan caught mid-move) and the
carry-over does not subsume it.

## Agent prompt (copy-paste)

> You are implementing Phase 1 of the plan at
> `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/29/plan-run-recovery-and-phase-status/plan/`.
>
> Repo: `/Volumes/Work/swarmery`. Work on branch `fix/epic-phase-run-state-survives-rename`
> off `dev`. The Go module lives in `tools/swarmery`.
>
> **Read first**, in this order:
> - `plan/README.md` and `plan/phase-1-preserve-run-state.md` (this doc)
> - `tools/swarmery/internal/wsingest/epics.go` — especially `applyEpics` (line ~447-551)
>   and the comment block at 447-468, which explains why identity is `doc_path`
> - `tools/swarmery/internal/phaserun/service.go` lines 179-280 and 370-470
> - `tools/swarmery/internal/store/migrate_0033*.go` (or the highest-numbered
>   `migrate_00NN` file present) for the migration file shape
> - `tools/swarmery/internal/wsingest/tick_test.go` for how epic_phases rows are seeded
>   in tests
>
> **Tasks**
> 1. Add migration `0043`: `ALTER TABLE epic_phases ADD COLUMN run_branch TEXT` plus the
>    backfill `UPDATE epic_phases SET run_branch = 'swarm/phase-' || id WHERE run_state <> 'idle'`.
>    Register it wherever the other migrations are registered. Confirm
>    `SELECT max(version) FROM schema_migrations` moves from 42 to 43 on a fresh open.
> 2. In `internal/phaserun/service.go`, stamp `run_branch` when a run starts, and replace
>    every re-derivation of `"swarm/phase-" + phaseID` outside `Start` with a read of the
>    stored `run_branch`. A non-idle row with a NULL `run_branch` must return an error,
>    not fall back to the derived name.
> 3. Rewrite `applyEpics` to snapshot → upsert → carry-over → prune, exactly as specified
>    in the Design section above, including the `run_state='running'` prune guard and the
>    1:1-`seq`-match ambiguity policy.
> 4. Tests in `internal/wsingest/` (table-driven, alongside the existing tests):
>    - every phase doc renamed while phase 2 is `run_state='running'` → run columns and
>      `run_branch` land on the new row, nothing is NULL, no row deleted;
>    - one phase removed from the README → its row IS pruned (existing behaviour intact);
>    - one phase added → no carry-over attempted, no warning;
>    - two phases collapsed onto one `seq` → nothing carried, warning logged;
>    - a `running` phase whose doc vanished entirely → row kept, warning logged.
> 5. Tests in `internal/phaserun/` proving teardown uses the stored branch after the row
>    id has changed.
>
> **Verification**
> ```bash
> cd /Volumes/Work/swarmery/tools/swarmery
> go vet ./... && go test ./...
> go test ./internal/wsingest -run TestApplyEpics -v
> go test ./internal/phaserun -v
> ```
> Coverage floor is 70% gated in `.github/workflows/swarmery-ci.yml`.
>
> **Report back**: the migration number you used, the final signature of `applyEpics`,
> the list of test names you added, and the exact `go test ./...` summary line. If the
> carry-over cannot be made unambiguous for some case, say so explicitly instead of
> guessing — do not widen the match beyond `seq`.

## Acceptance criteria

- [x] Migration `0043` exists, adds `epic_phases.run_branch`, backfills non-idle rows, and
      `max(version)` in `schema_migrations` reaches 43 on a fresh open.
- [x] `phaserun` stamps `run_branch` at `Start`; no code path outside `Start` re-derives
      `"swarm/phase-" + id`.
- [x] A non-idle phase row with NULL `run_branch` produces an error, never a derived-name fallback.
- [x] `applyEpics` snapshots daemon-owned columns before the upsert and carries them onto
      the replacement row on an unambiguous 1:1 `seq` match.
- [x] A row with `run_state='running'` is never deleted by the prune; when no carry-over
      target exists it is kept and a warning naming the phase id and doc path is logged.
- [x] An ambiguous `seq` match carries nothing and logs a warning.
- [x] The `readmePresent` guard at `epics.go:520-530` is unchanged.
- [x] The five wsingest test cases listed in the prompt exist and pass.
- [x] A phaserun test proves teardown uses the stored branch after the row id changed.
- [x] `go vet ./... && go test ./...` passes in `tools/swarmery`.
