# Phase 1 — Outcome schema: migration 0041, run snapshots, dependency-gate fix

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` (cut from `dev`) |
| **Depends on** | — |
| **Estimate** | ~1.5 h |

## Precondition

Verify in the working tree before writing code:

```bash
cd /Volumes/Work/swarmery/tools/swarmery
ls internal/store/migrations/0040_plan_runs.sql   # 0040 is the current head — ours is 0041
grep -n 'run_state' internal/phaserun/service.go # the phase-run service exists
```

If `internal/store/migrations/0040_plan_runs.sql` is absent, stop and report — the branch
is not based on current `dev`.

## Objective

Make "did work actually land during this run?" a measurable question, and stop the
dependency gate from treating a finished process as finished work.

Three changes, all server-side, no API or UI surface yet:

1. Migration `0041` adds `epic_phases.run_checkboxes_before` and `run_ended_at`.
2. `phaserun.Start` snapshots the pre-run checkbox count; `stamp` and `HealStale` record
   the end timestamp.
3. `phaserun.depSatisfied` stops accepting `run_state='done'` as a satisfied dependency.

## Design

### 1. Migration

**Create:** `tools/swarmery/internal/store/migrations/0041_phase_run_outcome.sql`

```sql
-- 0041: phase-run outcome measurement. run_state answers "how did the process end";
-- it cannot answer "did work land". run_checkboxes_before snapshots the phase's
-- ticked-criteria count at spawn time so the delta across a run is measurable
-- (0 delta on a 'done' run ⇒ the executor produced nothing — the case that shipped
-- a green "Run done" chip on a 0/7 phase). run_ended_at gives the UI a duration;
-- only run_started_at was persisted before. Both nullable: historical rows read as
-- a 0 baseline, which is correct for them.
ALTER TABLE epic_phases ADD COLUMN run_checkboxes_before INTEGER;
ALTER TABLE epic_phases ADD COLUMN run_ended_at TEXT;
```

Migrations are embedded via `//go:embed migrations/*.sql`
(`internal/store/migrate.go:13`) and applied in sorted filename order — no registration
step is needed beyond creating the file.

### 2. Snapshot on start, stamp on exit

**Modify:** `tools/swarmery/internal/phaserun/service.go`

`Start` — the `UPDATE` at `service.go:193-196` becomes:

```go
	if _, err := s.DB.Exec(`
		UPDATE epic_phases
		   SET run_state='running', run_session_uuid=?, run_started_at=?,
		       run_error=NULL, run_ended_at=NULL,
		       run_checkboxes_before=checkboxes_done
		 WHERE id=?`, uuid, s.ts(), phaseID); err != nil {
```

`run_checkboxes_before=checkboxes_done` reads the column in the same statement — no
extra round trip and no race with a concurrent wsingest rescan.

`stamp` (`service.go:250-260`) becomes:

```go
// stamp writes the terminal run state; runError "" ⇒ NULL. run_ended_at is set on
// every terminal transition so the UI can show a duration.
func (s *Service) stamp(phaseID int64, state, runError string) {
	var re any
	if runError != "" {
		re = runError
	}
	if _, err := s.DB.Exec(
		`UPDATE epic_phases SET run_state=?, run_error=?, run_ended_at=? WHERE id=?`,
		state, re, s.ts(), phaseID); err != nil {
		log.Printf("error: phaserun: stamp phase=%d state=%s: %v", phaseID, state, err)
	}
}
```

`HealStale` (`service.go:289-300`) — a crash-orphaned row also gets an end stamp:

```go
	res, err := s.DB.Exec(`
		UPDATE epic_phases
		   SET run_state='failed', run_error='daemon restart', run_ended_at=?
		 WHERE run_state='running'`, s.ts())
```

### 3. Dependency-gate fix

**Modify:** `tools/swarmery/internal/phaserun/service.go:349-376`

`run_state` is dropped from the query entirely — not merely ignored — so no future reader
can resurrect the conflation:

```go
// depSatisfied reports whether the sibling phase at seq is complete. Completion is
// proven by TICKED ACCEPTANCE CRITERIA, never by run_state: a headless run that
// exits 0 without ticking anything (failed precondition, refused work) is not a
// completed phase, and treating it as one let phases start on top of empty
// dependencies. Legacy activated board tasks still count via their column.
func (s *Service) depSatisfied(taskID int64, seq int) (bool, error) {
	rows, err := s.DB.Query(`
		SELECT e.checkboxes_done, e.checkboxes_total,
		       COALESCE(bt.board_column,''), bt.archived_at IS NOT NULL
		  FROM epic_phases e
		  LEFT JOIN tasks bt ON bt.id = e.activated_board_task_id
		 WHERE e.workspace_task_id = ? AND e.seq = ?`, taskID, seq)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			boardCol    string
			done, total int
			archived    bool
		)
		if err := rows.Scan(&done, &total, &boardCol, &archived); err != nil {
			return false, err
		}
		if (total > 0 && done == total) || boardCol == "done" || archived {
			return true, nil
		}
	}
	return false, rows.Err()
}
```

The doc comment on `unmetDeps` (`service.go:331-334`) still describes three completion
paths including `run_state='done'` — update it to name only the two that remain.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics (create it from dev if it does not exist:
        git checkout dev && git pull && git checkout -b feat/phase-run-diagnostics)
Working dir for all commands: /Volumes/Work/swarmery/tools/swarmery

Read first, in this order:
  1. ../../../swarmery-workspace/swarmery/workspace/working/2026/07/28/phase-run-outcome-diagnostics/plan/design.md  (sections 3 and 5)
  2. internal/phaserun/service.go            (whole file, ~377 lines)
  3. internal/phaserun/service_test.go       (existing test idioms + fakes)
  4. internal/store/migrations/0039_handoffs.sql  (migration file style)
     NOTE: 0040 is TAKEN by plan_runs — your file is 0041.
  5. internal/store/migrate.go               (how migrations are embedded/applied)

Context: `run_state` describes how the headless process ended, not whether work landed.
Phases 714-717 in the live DB have run_state='done' with 0 of 7-8 acceptance criteria
ticked, because their executors correctly refused to work against a failed precondition
and exited 0. This phase makes the distinction measurable and stops the dependency gate
from trusting run_state.

Tasks, in order, TDD (write the failing test first, run it, implement, run it again):

1. Create internal/store/migrations/0041_phase_run_outcome.sql adding two nullable
   columns to epic_phases: run_checkboxes_before INTEGER, run_ended_at TEXT. Write a
   header comment explaining WHY (see the plan doc). Do not backfill.

2. In internal/phaserun/service.go, Start(): the UPDATE that stamps run_state='running'
   must also set run_checkboxes_before=checkboxes_done (self-referencing column read in
   the same statement) and run_ended_at=NULL.

3. In stamp(): also write run_ended_at=<now via s.ts()> on every terminal transition.
   In HealStale(): also write run_ended_at=<now> when failing crash-orphaned rows.

4. In depSatisfied(): remove run_state from the SELECT and from the predicate entirely.
   A dependency is satisfied only by (checkboxes_total > 0 AND checkboxes_done ==
   checkboxes_total), or board_column='done', or archived_at IS NOT NULL. Update the
   doc comments on depSatisfied and unmetDeps so they no longer claim three paths.

5. Tests in internal/phaserun/service_test.go:
   - Start() writes run_checkboxes_before equal to the row's checkboxes_done at spawn
     time (seed a row with checkboxes_done=3, assert 3 is snapshotted).
   - stamp() via a completed run writes a non-empty run_ended_at.
   - HealStale() writes run_ended_at on the rows it fails.
   - depSatisfied: a dependency with run_state='done' and checkboxes_done=0,
     checkboxes_total=7 is NOT satisfied (Start returns *DepsUnmetError naming that seq).
   - depSatisfied: the same dependency with checkboxes_done=7, checkboxes_total=7 IS
     satisfied.
   - Any existing test that relied on run_state='done' satisfying a dependency must be
     updated to the new contract, not deleted.

Verification (all must pass, paste the output in your report):
  go vet ./...
  go test ./internal/phaserun/... ./internal/store/... -v
  make test

Report back: the migration filename, the exact diff hunks in service.go, the list of
tests added or changed, and the full output of `make test`. If any existing test had to
change its expectation, quote the old and new assertion and explain why.
```

---

# Part 2 — Durability: stop the rescan destroying what Part 1 measures

**Added after Part 1's code-quality review (2026-07-28). Part 1 is not shippable without
this: it measures a value that is wiped for exactly the runs that do work.**

## The defect

`internal/wsingest/epics.go:425-500` (`applyEpics`) does
`DELETE FROM epic_phases WHERE workspace_task_id = ?` and re-INSERTs every phase row,
carrying over **only** `activated_at` and `activated_board_task_id`. The entire `run_*`
family resets to its default, and because `epic_phases.id` is
`INTEGER PRIMARY KEY AUTOINCREMENT` (`0028_epic_phases.sql:17`) the row gets a **new id**.

That path fires on any plan-content change — and `internal/phaserun/prompt.go:22`
instructs the phase executor to *edit the phase document and tick its checkbox*. So:

- a run that ticks anything wipes its own `run_state`, `run_session_uuid`,
  `run_started_at`, `run_checkboxes_before`;
- `stamp()`'s `UPDATE … WHERE id=?` then hits **zero rows** — the run never records
  `done` or `run_ended_at`;
- `run_checkboxes_before` survives only for runs that produced nothing.

**The measurement is inverted.** Live confirmation in the production DB:

| Plan phase | row id | `run_state` | criteria | run branch |
|---|---|---|---|---|
| 1 | 712 | `idle` | 6/6 | `swarm/phase-690`, `-691`, `-697` |
| 2 | 713 | `idle` | 8/8 | `swarm/phase-697` |
| 3–6 | 714–717 | `done` | 0/7, 0/8 | `swarm/phase-714…717` |

Phases 1 and 2 were run, yet read `idle` — their run state was wiped when the executor
ticked their boxes. Their branches are named after row ids (690/691/697) that no longer
exist in `epic_phases`, because the rows were re-created with new ids. Phases 3–6 kept
`run_state='done'` precisely because those runs ticked nothing.

## Design

### 1. Upsert instead of delete-and-reinsert

**Modify:** `tools/swarmery/internal/wsingest/epics.go`, `applyEpics`

The plan doc is authoritative for **structure** (seq, name, depends_on, checkbox counts,
doc status, completion report) — never for **run state**. `epic_phases` already has
`UNIQUE(workspace_task_id, doc_path)` (`0028_epic_phases.sql:22`), which is the natural
key to upsert on. Preserving the row preserves its id and every column the doc does not
own, which makes the `prior` activation snapshot (`epics.go:427-449`) unnecessary — delete
it rather than extending it with more columns.

```go
	if _, err := tx.Exec(`
		INSERT INTO epic_phases
			(workspace_task_id, seq, name, doc_path, depends_on,
			 checkboxes_total, checkboxes_done, doc_status, doc_updated_at,
			 completion_report)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(workspace_task_id, doc_path) DO UPDATE SET
			seq               = excluded.seq,
			name              = excluded.name,
			depends_on        = excluded.depends_on,
			checkboxes_total  = excluded.checkboxes_total,
			checkboxes_done   = excluded.checkboxes_done,
			doc_status        = excluded.doc_status,
			doc_updated_at    = excluded.doc_updated_at,
			completion_report = excluded.completion_report`,
		taskID, p.seq, p.name, p.docPath, string(depJSON),
		p.checkboxesTotal, p.checkboxesDone, docStatus, docUpdatedAt,
		completionReport); err != nil {
		return err
	}
```

`activated_at` / `activated_board_task_id` and the whole `run_*` family are absent from
the `DO UPDATE SET` list, so they survive untouched — that is the entire point.

Phases whose doc left the plan must still disappear. After the upsert loop, delete by
exclusion:

```go
	// A phase doc removed from the plan README must not linger. Delete by
	// exclusion AFTER the upserts — never before, or the surviving rows lose
	// their identity (and their run state) on every rescan.
	keep := make([]any, 0, len(phases)+1)
	keep = append(keep, taskID)
	ph := make([]string, 0, len(phases))
	for _, p := range phases {
		ph = append(ph, "?")
		keep = append(keep, p.docPath)
	}
	q := `DELETE FROM epic_phases WHERE workspace_task_id = ?`
	if len(ph) > 0 {
		q += ` AND doc_path NOT IN (` + strings.Join(ph, ",") + `)`
	}
	if _, err := tx.Exec(q, keep...); err != nil {
		return err
	}
```

With `len(phases) == 0` the guard collapses to the original unconditional delete, which is
correct: a plan with no phase docs has no phases.

### 2. Close the delta's right edge

`run_checkboxes_before` is a closed left edge against a **live** right edge:
`checkboxes_done` keeps moving after the run ends. It has at least two other writers — the
wsingest rescan itself, and `wsingest.TickPhaseChecklist` (`internal/wsingest/tick.go:24-47`),
which ticks every box on a doc when a legacy board task completes. Stamp the right edge at
exit so the interval is closed for good.

**Create:** `tools/swarmery/internal/store/migrations/0042_phase_run_after.sql`

```sql
-- 0042: close the phase-run checkbox interval. run_checkboxes_before (0041) is a
-- closed left edge against a LIVE right edge — checkboxes_done keeps moving after
-- the run ends (the wsingest rescan and TickPhaseChecklist both write it), so a
-- delta computed later can attribute another writer's ticks to this run. Stamping
-- the count at exit closes the interval at the same instant run_ended_at is written.
ALTER TABLE epic_phases ADD COLUMN run_checkboxes_after INTEGER;
```

**Modify:** `internal/phaserun/service.go`, `stamp()` — same self-referencing trick, plus a
`RowsAffected` guard. The missing guard is why the defect above was silent: the UPDATE
succeeded and affected nothing. `HealStale` already checks `RowsAffected` (`service.go:303`).

```go
func (s *Service) stamp(phaseID int64, state, runError string) {
	var re any
	if runError != "" {
		re = runError
	}
	res, err := s.DB.Exec(`
		UPDATE epic_phases
		   SET run_state=?, run_error=?, run_ended_at=?,
		       run_checkboxes_after=checkboxes_done
		 WHERE id=?`, state, re, s.ts(), phaseID)
	if err != nil {
		log.Printf("error: phaserun: stamp phase=%d state=%s: %v", phaseID, state, err)
		return
	}
	// Zero rows means the phase row vanished mid-run — historically a rescan
	// deleting and re-inserting it. Silent data loss; log it loudly.
	if n, _ := res.RowsAffected(); n == 0 {
		log.Printf("error: phaserun: stamp phase=%d state=%s: row vanished mid-run", phaseID, state)
	}
}
```

### 3. Correct the 0041 comment, and teach `phasediag` what NULL means

`0041_phase_run_outcome.sql:6-7` claims historical rows "read as a 0 baseline, which is
correct for them". That is wrong: a pre-0041 row with `checkboxes_done=7` and
`run_state='done'` would derive a delta of 7 and report a run that landed 7 criteria —
a fabricated claim about ticks that may predate the run entirely. **NULL means
unmeasured, not zero.** Rewrite the comment to say so (the migration runner tracks
version numbers, not content hashes, so editing the prose is safe).

**Modify:** `internal/phasediag/phasediag.go` accordingly:

- `CriteriaAfter` = `run_checkboxes_after` when non-NULL, else the live `checkboxes_done`.
- When `run_checkboxes_before` is NULL, pass `before = after` into `Outcome`, so an
  unmeasured run can never be reported as `partial`. It reads `completed` when every box
  is ticked and `noop` otherwise. Understating progress is the safe direction for a
  diagnostic surface: it prompts the user to look, rather than claiming a success that
  was never measured.
- `Outcome`'s signature does not change — it stays pure; the caller decides what
  "unmeasured" means.

### 4. Reorder the run-goroutine teardown

`internal/phaserun/service.go:219-226` — the deferred cleanup deletes the single-flight
slot and *then* calls `removeWorktree` (a git shell-out, tens of milliseconds). `stamp` has
already moved the row off `'running'`, so the DB gate at `service.go:152` is open too. A
re-`Start` landing in that window re-acquires the same deterministic worktree path
(`internal/worktree/worktree.go:88`, invariant-4 reuse) and the previous run's defer then
removes the new run's worktree out from under it. Reorder: remove the worktree first,
release the slot last. Phase 2's branch-reclaim change lands directly on this window.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics (already checked out — do not create or switch)
Working dir for all commands: /Volumes/Work/swarmery/tools/swarmery

Read first, in this order:
  1. internal/wsingest/epics.go:425-500  (applyEpics — the delete+reinsert defect)
  2. internal/wsingest/epics_test.go     (the scan/apply test idioms)
  3. internal/store/migrations/0028_epic_phases.sql  (the UNIQUE key you upsert on)
  4. internal/phaserun/service.go        (stamp, the run goroutine's defer)
  5. internal/phasediag/phasediag.go     (CriteriaBefore/After — you adjust its NULL rule)

Context: applyEpics deletes and re-inserts every epic_phases row on any plan-content
change, keeping only the two activation columns. The phase-run executor edits its own
phase doc to tick checkboxes, which triggers exactly that path — so a run that does work
wipes its own run state and gets a NEW row id, and stamp()'s UPDATE ... WHERE id=? then
affects zero rows. Live proof: plan phases 712 and 713 read run_state='idle' despite
having been run (their branches are named after row ids 690/691/697 that no longer
exist), while 714-717 kept run_state='done' precisely because those runs ticked nothing.

Tasks, in order, TDD:

1. applyEpics: replace DELETE-then-INSERT with an upsert on the existing
   UNIQUE(workspace_task_id, doc_path), listing ONLY doc-owned columns in the
   DO UPDATE SET clause (seq, name, depends_on, checkboxes_total, checkboxes_done,
   doc_status, doc_updated_at, completion_report). Delete the now-pointless `prior`
   activation snapshot. After the upsert loop, delete phases whose doc_path is not in
   the new set (with len(phases)==0 collapsing to an unconditional delete).

2. Migration 0042_phase_run_after.sql: ALTER TABLE epic_phases ADD COLUMN
   run_checkboxes_after INTEGER, with a why-comment.

3. phaserun.stamp(): also set run_checkboxes_after=checkboxes_done, and log an error
   when RowsAffected()==0 ("row vanished mid-run").

4. Rewrite the header comment of 0041_phase_run_outcome.sql: NULL means UNMEASURED,
   not a zero baseline. Do not change its DDL.

5. phasediag: CriteriaAfter prefers run_checkboxes_after when non-NULL, else
   checkboxes_done; when run_checkboxes_before is NULL, pass before=after into Outcome
   so an unmeasured run never reads as 'partial'. Outcome's signature must not change.

6. phaserun run-goroutine defer (service.go:219-226): remove the worktree BEFORE
   releasing the single-flight slot.

Tests:
 - wsingest: a rescan that only flips a checkbox PRESERVES the row id and every run_*
   column (seed run_state='done', run_session_uuid, run_started_at,
   run_checkboxes_before; rescan; assert all survive and id is unchanged). THIS IS THE
   REGRESSION TEST FOR THE WHOLE PHASE — write it first and watch it fail.
 - wsingest: activation columns still survive a rescan (existing behaviour, now via a
   different mechanism — keep or adapt the existing test).
 - wsingest: a phase doc removed from the plan is deleted; the survivors keep their ids.
 - wsingest: a plan whose phase list becomes empty deletes all its phases.
 - phaserun: stamp writes run_checkboxes_after; a stamp against a deleted row logs and
   does not panic.
 - phasediag: run_checkboxes_after non-NULL wins over a later-moved checkboxes_done;
   NULL run_checkboxes_before + done + 3/7 reads 'noop', not 'partial'.

Verification (paste output):
  go vet ./...
  go test ./internal/wsingest/... ./internal/phaserun/... ./internal/phasediag/... ./internal/store/... -v
  go test ./internal/phasediag/... -cover
  make test

Report back: the applyEpics diff, the regression test and its red-before-green output,
the coverage number, full make test output, your commit SHA, and status
(DONE / DONE_WITH_CONCERNS / NEEDS_CONTEXT / BLOCKED).
```

## Acceptance criteria

### Part 1

- [x] `internal/store/migrations/0041_phase_run_outcome.sql` exists, adds exactly `run_checkboxes_before INTEGER` and `run_ended_at TEXT` to `epic_phases`, and carries a why-comment.
- [x] `go test ./internal/store/...` passes, and opening a pre-existing DB applies `0041` without error.
- [x] `phaserun.Start` writes `run_checkboxes_before` = the row's `checkboxes_done` at spawn time (test asserts a seeded value of 3 is snapshotted).
- [x] `phaserun.stamp` writes a non-empty `run_ended_at` on `done`, `failed` and cancelled transitions.
- [x] `HealStale` writes `run_ended_at` on the rows it fails.
- [x] `depSatisfied` no longer selects or reads `run_state`; a dependency with `run_state='done'` and `0/7` criteria is reported unmet (test asserts `*DepsUnmetError` naming that seq).
- [x] A dependency with `7/7` criteria is reported satisfied (test).
- [x] Doc comments on `depSatisfied` and `unmetDeps` name only the surviving completion paths.
- [x] `cd tools/swarmery && make test` is green.

### Part 2 — durability

- [x] `applyEpics` upserts on `UNIQUE(workspace_task_id, doc_path)`; the `DO UPDATE SET` list contains only doc-owned columns, and the `prior` activation snapshot is deleted rather than extended.
- [x] **Regression test:** a rescan that only flips a checkbox preserves the row `id` and every `run_*` column (seeded `run_state`, `run_session_uuid`, `run_started_at`, `run_checkboxes_before` all survive). Red-before-green output quoted in the report.
- [x] Activation columns (`activated_at`, `activated_board_task_id`) still survive a rescan.
- [x] A phase doc removed from the plan is deleted, and the surviving rows keep their ids (test).
- [x] A plan whose phase list becomes empty deletes all its phases (test).
- [x] `internal/store/migrations/0042_phase_run_after.sql` adds `run_checkboxes_after INTEGER` with a why-comment.
- [x] `phaserun.stamp` writes `run_checkboxes_after=checkboxes_done` and logs an error when `RowsAffected() == 0` (test asserts it does not panic against a deleted row).
- [x] `0041`'s header comment states that NULL means **unmeasured**, not a zero baseline; its DDL is unchanged.
- [x] `phasediag.Diagnose` prefers `run_checkboxes_after` over the live `checkboxes_done`, and treats a NULL `run_checkboxes_before` as `before = after` so an unmeasured run never reads `partial` (tests). `Outcome`'s signature is unchanged.
- [x] The run goroutine's defer removes the worktree **before** releasing the single-flight slot.
- [x] `go test ./internal/phasediag/... -cover` still ≥ 70%.
- [x] `cd tools/swarmery && make test` is green.
