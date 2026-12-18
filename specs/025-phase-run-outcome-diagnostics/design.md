# Design — Phase-run outcome & diagnostics

**Date:** 2026-07-28
**Repo:** `/Volumes/Work/swarmery` (`tools/swarmery`)
**Status:** approved (design gate)

## 1. Problem

The Plans page conflates *"the headless process exited 0"* with *"the phase is done"*.

Concrete incident (plan `plugin-drift-visibility`, epic phases 712–717):

| Phase | id | `run_state` | criteria | commits produced |
|---|---|---|---|---|
| 1 | 712 | idle | 6/6 | on unmerged `swarm/phase-697` |
| 2 | 713 | idle | 8/8 | on unmerged `swarm/phase-697` |
| 3 | 714 | **done** | **0/7** | 0 |
| 4 | 715 | **done** | **0/8** | 0 |
| 5 | 716 | **done** | **0/8** | 0 |
| 6 | 717 | **done** | **0/8** | 0 |

All four executors correctly refused to write code — the phase docs carry a precondition
gate ("phases 1 and 2 must already be merged into this branch") and neither
`internal/findings` nor `internal/plugindrift` exists on `dev`; both live only on the
unmerged branch `swarm/phase-697`. Each exited cleanly, so `phaserun` stamped
`run_state='done'`, and `Plans.tsx:803-809` rendered a green `Run done` chip on a phase
with zero progress.

Three defects, one root cause:

1. **Misleading UI** — a green success chip on a phase where nothing landed, with no
   `Retry run` affordance and no explanation.
2. **Fooled dependency gate** — `phaserun.depSatisfied` (`internal/phaserun/service.go:369`)
   accepts `run_state == "done"` as proof a dependency is complete. That is why phases
   4, 5 and 6 were allowed to start on top of a 0/7 phase 3, burning four runs.
3. **Retry is impossible** — `Remove(..., keepBranch=true)` keeps `swarm/phase-<id>` after
   the worktree is torn down. A re-run hits
   `worktree acquire: worktree: task branch is busy in another worktree: branch swarm/phase-714 already exists`,
   even though those branches hold zero commits relative to `dev`.

## 2. Goals / non-goals

**Goals**

- A phase that ran but produced no progress reads as such, and offers `Retry run`.
- The user can see *why* nothing landed and *what to do next*, from deterministic facts
  the daemon can prove, plus the executor's own final words.
- A dependency counts as satisfied only when its acceptance criteria are actually ticked.
- Retry works without manual `git branch -D`.

**Non-goals**

- No change to `BuildPrompt` / no `## BLOCKED` output contract for executors (rejected in
  brainstorming: it cannot explain runs that already happened, and it depends on agent
  discipline). The diagnosis is derived, not reported.
- No auto-merge, no auto-rebase. The daemon names the merge that is needed; the human
  performs it.
- No new WS frame — `plan_updated` already refetches the Plans page on run edges.

## 3. Concept: `runOutcome` is derived, `run_state` is unchanged

`run_state` keeps its current meaning (how the *process* ended:
`idle | running | done | failed`). The API additionally computes a **derived
`runOutcome`** answering "did work actually land?":

| `run_state` | criteria | `runOutcome` | Plans UI |
|---|---|---|---|
| `running` | — | `running` | `Running · elapsed` + Cancel + session link (unchanged) |
| `done` | all ticked (`total > 0`) | `completed` | green `Run done` + `✓ summary` (unchanged) |
| `done` | δ > 0, not all | `partial` | amber `ran · 3/7` → modal, + `Retry run` |
| `done` | δ == 0 | `noop` | amber `ran · no progress` → modal, + `Retry run` |
| `failed` | — | `failed` | red `Failed` → modal, + `Retry run` |
| `idle` | — | `idle` | `Run phase` (unchanged) |

where **δ = `checkboxes_done` − `run_checkboxes_before`**.

δ requires a new column: without the pre-run snapshot there is no way to distinguish
"the executor ticked nothing" from "the phase was already partially ticked before the
run". `run_ended_at` is added at the same time — the modal shows run duration, and today
only `run_started_at` is persisted.

### Migration `0041_phase_run_outcome.sql`

```sql
ALTER TABLE epic_phases ADD COLUMN run_checkboxes_before INTEGER;
ALTER TABLE epic_phases ADD COLUMN run_ended_at TEXT;
```

Both nullable; historical rows (714–717) get `NULL`, which the derivation reads as `0` —
correct for them, since those runs ticked nothing.

`phaserun.Start` snapshots `checkboxes_done` into `run_checkboxes_before` in the same
`UPDATE` that stamps `run_state='running'`. `phaserun.stamp` writes `run_ended_at`.

## 4. `internal/phasediag` — deterministic diagnosis

A new focused package. One public entry point, read-only, computed on demand (git state
changes outside the daemon, so nothing is cached or persisted):

```go
package phasediag

type Blocker struct {
    Kind    string `json:"kind"`    // dep-incomplete | dep-unmerged | branch-blocks-retry | branch-dirty | no-criteria
    Summary string `json:"summary"` // one sentence, rendered verbatim by the UI
    Detail  string `json:"detail"`  // branch name, commit count, dependency seq
}

type AgentMessage struct {
    SessionUUID string `json:"sessionUuid"`
    Text        string `json:"text"`      // last assistant turn, truncated to 1200 chars
    Truncated   bool   `json:"truncated"` // drives the "…" affordance in the modal
}

type Diagnosis struct {
    PhaseID        int64         `json:"phaseId"`
    Seq            int           `json:"seq"`
    Name           string        `json:"name"`
    CriteriaTotal  int           `json:"criteriaTotal"`
    CriteriaBefore int           `json:"criteriaBefore"`
    CriteriaAfter  int           `json:"criteriaAfter"`
    RunOutcome     string        `json:"runOutcome"`
    RunStartedAt   *string       `json:"runStartedAt"`
    RunEndedAt     *string       `json:"runEndedAt"`
    RunError       *string       `json:"runError"`
    Blockers       []Blocker     `json:"blockers"`
    AgentMessage   *AgentMessage `json:"agentMessage"`
}

func Diagnose(db *sql.DB, git worktree.Git, phaseID int64) (Diagnosis, error)
```

Git access goes through the existing `worktree.Git` interface (`internal/worktree/git.go:28`),
so unit tests run against a scripted stub with no process spawned — the same idiom
`worktree` and `improve` already use.

### Blocker rules

| Kind | Condition | Summary example |
|---|---|---|
| `dep-incomplete` | a `depends_on` phase has `checkboxes_done < checkboxes_total` | `Phase 2 is only 3/8 complete` |
| `dep-unmerged` | a `depends_on` phase is fully ticked, but `git rev-list --count <base>..swarm/phase-<depID>` > 0 | `Phase 1 is ticked, but its code is on swarm/phase-697 — 2 commits not merged into dev` |
| `branch-blocks-retry` | `swarm/phase-<id>` exists with 0 commits vs base | `Leftover branch swarm/phase-714 will be cleaned up automatically on retry` |
| `branch-dirty` | `swarm/phase-<id>` exists with > 0 commits vs base | `Branch swarm/phase-714 has 3 commits — merge or delete it before retrying` |
| `no-criteria` | `checkboxes_total == 0` | `This phase doc has no acceptance-criteria checkboxes — progress cannot be measured` |

The base branch is resolved exactly as `worktree.Manager.resolveStartPoint`
(`internal/worktree/worktree.go:166`) does — `symbolic-ref --short HEAD` on the repo root —
so diagnosis and acquisition never disagree about what "base" means. When the repo is
detached or git errors, branch blockers are omitted rather than guessed; the dependency
and criteria blockers still render.

`AgentMessage` reuses the existing last-assistant-turn query shape
(`internal/planning/state.go:172`, `internal/dispatch/service.go:827`), keyed by
`run_session_uuid`, truncated to 1200 characters on a rune boundary.

## 5. Dependency gate fix

`phaserun.depSatisfied` (`internal/phaserun/service.go:369`) drops the
`runState == "done"` disjunct. A dependency is satisfied by:

- `checkboxes_total > 0 && checkboxes_done == checkboxes_total`, or
- legacy board completion: `board_column == "done"` or `archived_at IS NOT NULL`.

An unmerged dependency branch does **not** block `Run`. Ancestry checks produce false
negatives under squash-merge, and a hard block would be unfixable from the UI in that
case. It surfaces as a `dep-unmerged` blocker in the diagnosis instead — visible before
the run (rail) and after it (modal).

The existing `DepsUnmetError` / 409 path is unchanged; only the satisfaction predicate
tightens.

## 6. Retry and leftover branches

`dispatch.WorktreeManager` (`internal/dispatch/service.go:29`) gains one method, satisfied
by `*worktree.Manager`:

```go
// ReclaimEmptyBranch deletes branch when it exists and holds no commits ahead of
// the repo's base branch (resolved internally, identically to resolveStartPoint,
// so callers never pass a base that could disagree with acquisition). Returns the
// commit count when the branch is non-empty (caller must not destroy work), and 0
// when it deleted the branch or there was nothing to delete.
ReclaimEmptyBranch(repoRoot, branch string) (commitsAhead int, err error)
```

`phaserun.Start`, before `Wt.Acquire`:

- 0 commits ahead → branch deleted, acquisition proceeds. This is the 714–717 case.
- \> 0 commits ahead → new sentinel `ErrBranchDirty`, carried by a
  `*BranchDirtyError{Branch, CommitsAhead}` → HTTP 409 `{error, branch, commitsAhead}`.
  The commit *subjects* are not in that body: the modal already fetches the diagnosis,
  whose `branch-dirty` blocker carries them, and git ownership stays in `phasediag`.
  The modal offers an explicit `Delete branch` action. **No silent destruction of work.**

A second seam method backs that action:

```go
// DeleteBranch force-deletes branch INCLUDING its commits — the explicit user
// decision behind a BranchDirtyError. Same guards as ReclaimEmptyBranch (missing
// branch, HEAD branch, checked out in a worktree), no emptiness check.
DeleteBranch(repoRoot, branch string) error
```

Explicit deletion endpoint: `DELETE /api/epics/{taskId}/phases/{phaseId}/branch`
(`requireLocalOrigin`, like every other mutation). It force-deletes `swarm/phase-<id>`
and returns 409 if a worktree still has it checked out or a run is in flight.

## 7. API surface

| Method | Route | Behaviour |
|---|---|---|
| GET | `/api/epics/{taskId}/phases/{phaseId}/diagnosis` | 200 `Diagnosis`; 404 unknown/mismatched phase; 503 when the git seam was never attached (same package-var posture as `phaserunSvc == nil`, keeping httptest handlers hermetic) |
| POST | `/api/epics/{taskId}/phases/{phaseId}/run` | existing; new 409 `{error, branch, commitsAhead}` on `*BranchDirtyError` |
| DELETE | `/api/epics/{taskId}/phases/{phaseId}/branch` | 200 `{deleted:true, branch}`; 409 when checked out; 404 unknown phase |

`epicPhaseDTO` (`internal/api/epics.go:40`) gains `runOutcome string`,
`runEndedAt *string`, `runCheckboxesBefore *int`. `web/src/api/types.ts` mirrors them.

The phase-id/task-id ownership check reuses `parsePhaseRunParams`
(`internal/api/phaserun.go`) so all three routes address a phase *through* its epic.

## 8. Web surface

`Plans.tsx` is already ~1000 lines; the modal lands as its own component.

- **`Plans.tsx`** — the green `Run done` chip renders only for `runOutcome === 'completed'`.
  `noop` / `partial` render an amber chip-button (`ran · no progress` / `ran · 3/7`) that
  opens the modal; `failed` keeps the red chip, also clickable. All three render
  `Retry run` beside the chip. The phase-detail rail gets the same treatment, replacing
  the `Run Phase` button that currently fails on branch conflict.
- **`web/src/components/RunOutcomeModal.tsx`** (new — the directory and `*Modal` naming
  follow the existing `ImproveModal` / `AttachModal` / `DetachModal` convention) — header
  (phase name, duration from
  `runStartedAt`→`runEndedAt`, exit state), criteria line (`0 of 7 criteria ticked`),
  blockers list, `Agent said` excerpt with a link to `/sessions/{uuid}`, actions:
  `Delete branch` (only when a `branch-dirty` blocker is present), `Retry run`,
  `Open session`. Fetches `/diagnosis` on open.
- Amber uses the existing warn token, not a new colour.

## 9. Testing

Go — `swarmery-ci.yml` enforces a gated 70% coverage floor:

- `internal/phasediag` — table-driven against a scripted `worktree.Git` stub and an
  in-memory store: `dep-incomplete`, `dep-unmerged`, `branch-blocks-retry`,
  `branch-dirty`, `no-criteria`, detached-HEAD degradation, agent-message truncation,
  and each `runOutcome` derivation row from §3 (including `run_checkboxes_before IS NULL`).
- `internal/phaserun` — `depSatisfied` no longer accepts `run_state='done'`; `Start`
  reclaims an empty branch and returns `ErrBranchDirty` on a non-empty one; the
  `run_checkboxes_before` snapshot and `run_ended_at` stamp are written.
- `internal/worktree` — `ReclaimEmptyBranch` deletes on 0 ahead, refuses and reports on
  > 0 ahead, is a no-op on a missing branch.
- `internal/api` — diagnosis handler happy path + 404 on epic/phase mismatch; the run
  409 `branchDirty` body shape; the branch-delete endpoint.

Web — the repo has no component-test harness; `npm run build` runs `tsc --noEmit`, which
is the type-contract gate for the new DTO fields and component.

## 10. Definition of Done

On the live database, with no manual git surgery:

- Phase 3 of `plugin-drift-visibility` renders `ran · no progress`, not green `Run done`.
- Its modal names `swarm/phase-697` as a ticked-but-unmerged dependency and states that
  `swarm/phase-714` will be cleaned up on retry.
- `Retry run` on phase 3 deletes the empty `swarm/phase-714` and starts a run.
- Attempting to run phase 4 while phase 3 is 0/7 is refused with `unmetDeps: [3]`.
- `make test` green; `cd web && npm run build` green.
