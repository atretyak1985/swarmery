# Plan revisions

A saved plan's markdown is the source of truth; a **revision** is a staged,
reviewable proposal to change it. Nothing under the plan dir moves until the
operator applies the revision — the `plan_revisions` / `plan_revision_files`
rows (migration 0052) ARE the proposal.

## Lifecycle

```
staged ──► applied      operator approved; files landed atomically on disk
       ──► rejected     operator declined (optional note appended to reason)
       ──► superseded   system: staged >14 days with no decision (daily prune)
       ──► failed       apply hit an I/O error mid-write; every completed step
                        was rolled back from its pre_image
```

One open (`staged`) revision per plan. Rows are never deleted — they are the
audit trail (`origin` records operator_revise vs phase_diagnosis, `decided_by`
records operator vs system). Document bodies (`proposed`, `pre_image`) are
nulled 90 days after the decision; the metadata and hashes stay.

## Scratch handoff contract

A revise wizard (`planning_sessions.mode='revise'`) runs a headless claude
session seeded with the full current plan. The agent writes its proposal into
`<db dir>/revisions/<session uuid>/`:

- `revision.json` — `{reason, summary, files:[{path, action, renameFrom?}]}`
- one full proposed file per non-delete entry, under the TARGET name

and ends its reply with `REVISION STAGED: <scratch dir>`. The daemon
(`planning.Stage`) validates the proposal against the LIVE plan and inserts the
rows. Validation failure is an interview turn, not a terminal state: the
session falls back to `awaiting_answer` with `REVISION REJECTED: <why>` and the
scratch dir is kept for amendment. Success removes the scratch dir. Orphaned
scratch dirs (session terminal or gone) are swept on daemon start.

## Validation rules (staging)

- Only `README.md` and `phase-*.md` at the plan root; `step-*.md` is refused.
- Actions: create / update / delete / rename; README may only be created/updated.
- DONE phase docs (all criteria ticked) are immutable; a RUNNING phase's doc
  (target or rename source) is refused — revise after the run ends.
- create needs a new name; update/delete need their target; rename needs its source.
- Every proposed phase doc must keep a `## Completion Report` section.
- The post-revision README phase table must resolve: every Doc cell names a
  file that will exist, every dependency names a table row (THE scanner's parser).
- Each file records `base_hash` — the sha256 of the live bytes it was staged
  against (rename: the source; create: none).

## Conflict semantics

The review diff (`GET /api/revisions/{id}`, `planrev.LiveDiffs`) is computed
against the live bytes at request time; `stale: true` flags drift from
`base_hash`. Apply re-checks every hash first and aborts with **409 + the full
conflict list** before writing anything; a running target phase is also a 409.
The write phase is atomic: deletes → renames → creates/updates, each step
recording an undo, any failure rolling all of them back and stamping `failed`.
Renames move `epic_phases.doc_path` explicitly so daemon-owned run state
survives; one rescan runs after all writes.

After a successful apply the daemon **re-lends** every doc the revision
created, updated or renamed (`phaserun.Service.RelendDocs` →
`worktree.RelendPlanDoc`): a phase worktree that still holds a lent copy at
`.swarmery/plan/<doc>.md` gets the revised text, so nothing graded or guarded
later reads the pre-revision doc. A worktree without a copy is left alone —
nothing is planted. Apply already refuses a running phase, so the re-lend never
races an executor; the next run lends the doc afresh anyway.

## Where an applied revision lands

Plans live in the project's `specs/NNN-<slug>/`, and where an apply writes
follows the plan's state (`planstate.WriteTarget`, `WriterRevision`; with
`SWARMERY_PLAN_BRANCH_MODE` off every plan behaves as `local`):

| Plan state | Apply writes to |
|---|---|
| `local` — only in the operator's checkout, or ignored by git | the plan dir in the working tree, as above |
| `pr-open` — under review on `plan/NNN-<slug>` | the working copy of that plan branch; each file is committed (`docs(specs): apply revision <id> to plan <id>`) and pushed, so the plan's open PR shows it |
| `merged` — in the default branch | the plan's overlay under the project's `.swarmery/workspace/plan-record/<id>/`, never the default branch itself |

A merged plan's revision may create and update files but not delete or rename
them — such an apply is refused. Its files land in the overlay (the dashboard
reads them from there at once), and the apply stamps the record's last write.
`SWARMERY_PLAN_RECORD_FLUSH_SECONDS` (default 300) after the last write, or at
once from the plan header's button (`POST /api/epics/{taskId}/plan-record/flush`),
the daemon commits the overlay onto the plan's record branch
`plan/NNN-<slug>-record`, cut from the default branch, and opens one PR for it;
later flushes add commits to the same branch and PR. A record branch whose PR
was closed unmerged is not reused — the next flush takes
`plan/NNN-<slug>-record-2`. A dashboard edit or a `[LAND]` tick starts from the
document the phase's run left, not from the mirror; one made before the phase's PR
merged is held back and sent after it. Until that PR merges, a phase whose document has a
pending edit does not start (`409 plan-record-unmerged`), so no run works from
a document the default branch has not caught up with.

## Endpoints

| Method/path | Purpose |
|---|---|
| `GET /api/epics/{taskId}/plan-record` | a merged plan's record: pending files, branch, PR |
| `POST /api/epics/{taskId}/plan-record/flush` | send the overlay to the record branch now |
| `POST /api/epics/{taskId}/revisions` | start a revise wizard (`{reason, phaseId?}`) |
| `GET /api/epics/{taskId}/revisions` | history, newest first (actions, no content) |
| `GET /api/revisions/{revisionId}` | detail: live per-file diffs + stale flags |
| `POST /api/revisions/{revisionId}/apply` | conflict-guarded atomic apply |
| `POST /api/revisions/{revisionId}/reject` | reject (`{note?}`) |
