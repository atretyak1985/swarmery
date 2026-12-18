# Phase 3 — `internal/phasediag`: outcome derivation + deterministic blockers

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` |
| **Branch** | `feat/phase-run-diagnostics` |
| **Depends on** | Phase 1 |
| **Estimate** | ~3 h |

## Precondition

```bash
cd /Volumes/Work/swarmery/tools/swarmery
ls internal/store/migrations/0041_phase_run_outcome.sql       # phase 1 landed
grep -n 'run_checkboxes_before' internal/phaserun/service.go  # phase 1 landed
```

Phase 2 is **not** required — this phase touches no file phase 2 touches, and the two run
in parallel.

## Objective

A new read-only package that answers, from facts the daemon can prove: *what did this run
achieve, why did nothing land, and what must the user do next.*

No writes, no caching (git state changes outside the daemon — a cached blocker would be
stale exactly when it matters), no prompt changes.

## Design

**Create:** `tools/swarmery/internal/phasediag/outcome.go`

```go
// Package phasediag turns a phase's DB row plus the repo's git state into a
// human-actionable diagnosis of what a headless phase run achieved. It is read-only
// and computed on demand: git state changes outside the daemon (a user merging a
// branch in a terminal), so a cached blocker would be stale exactly when it matters.
package phasediag

// Derived run outcomes. run_state describes how the PROCESS ended; the outcome
// describes whether WORK LANDED. The two diverge whenever an executor exits 0
// without ticking anything — a failed precondition, or refused work.
const (
	OutcomeIdle      = "idle"
	OutcomeRunning   = "running"
	OutcomeCompleted = "completed"
	OutcomePartial   = "partial"
	OutcomeNoop      = "noop"
	OutcomeFailed    = "failed"
)

// Outcome derives what a run achieved. before is the pre-run checkbox snapshot
// (0 for historical rows whose run_checkboxes_before is NULL — correct for them,
// since those runs ticked nothing).
func Outcome(runState string, total, before, after int) string {
	switch runState {
	case "running":
		return OutcomeRunning
	case "failed":
		return OutcomeFailed
	case "done":
		switch {
		case total > 0 && after >= total:
			return OutcomeCompleted
		case after > before:
			return OutcomePartial
		default:
			return OutcomeNoop
		}
	default:
		return OutcomeIdle
	}
}
```

This is the single implementation of the derivation. Phase 4 calls it from
`internal/api/epics.go` for the phase DTO, so the list chip and the modal can never
disagree.

**Create:** `tools/swarmery/internal/phasediag/phasediag.go`

```go
// Blocker kinds, in the order Diagnose emits them (most actionable first).
const (
	KindDepIncomplete     = "dep-incomplete"
	KindDepUnmerged       = "dep-unmerged"
	KindBranchBlocksRetry = "branch-blocks-retry"
	KindBranchDirty       = "branch-dirty"
	KindNoCriteria        = "no-criteria"
)

// Blocker is one reason the phase did not progress, or one thing standing between
// the user and a successful retry. Summary is rendered verbatim by the UI.
type Blocker struct {
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	Detail  string `json:"detail"`
}

// AgentMessage is the executor's own last word, for the cases the daemon cannot
// prove. Text is the newest assistant turn of the run's session, truncated on a
// rune boundary.
type AgentMessage struct {
	SessionUUID string `json:"sessionUuid"`
	Text        string `json:"text"`
	Truncated   bool   `json:"truncated"`
}

// Diagnosis is the full answer for one phase.
type Diagnosis struct {
	PhaseID        int64         `json:"phaseId"`
	Seq            int           `json:"seq"`
	Name           string        `json:"name"`
	RunOutcome     string        `json:"runOutcome"`
	CriteriaTotal  int           `json:"criteriaTotal"`
	CriteriaBefore int           `json:"criteriaBefore"`
	CriteriaAfter  int           `json:"criteriaAfter"`
	RunStartedAt   *string       `json:"runStartedAt"`
	RunEndedAt     *string       `json:"runEndedAt"`
	RunError       *string       `json:"runError"`
	Blockers       []Blocker     `json:"blockers"`
	AgentMessage   *AgentMessage `json:"agentMessage"`
}

// ErrPhaseNotFound: no epic_phases row for the id (mapped to 404 by the api layer).
var ErrPhaseNotFound = errors.New("phasediag: phase not found")

// maxAgentText caps the executor excerpt shown in the modal.
const maxAgentText = 1200

// Diagnose builds the diagnosis for one phase. git may be nil, and the project may
// have no filesystem path — branch-derived blockers are then omitted rather than
// guessed; criteria and dependency blockers still render.
func Diagnose(db *sql.DB, git worktree.Git, phaseID int64) (Diagnosis, error)
```

### Blocker rules

Emitted in this exact order (deterministic, so tests can assert on the slice):

| # | Kind | Condition | `Summary` | `Detail` |
|---|---|---|---|---|
| 1 | `dep-incomplete` | a `depends_on` sibling has `checkboxes_done < checkboxes_total` (or `total == 0`) | `Phase 2 is only 3/8 complete` | `phase 2 — <doc filename>` |
| 2 | `dep-unmerged` | a fully-ticked `depends_on` sibling's branch `swarm/phase-<depID>` is ahead of base | `Phase 1 is ticked, but its code is on swarm/phase-697 — 2 commits not merged into dev` | `swarm/phase-697 → 2 commits ahead of dev` |
| 3 | `branch-blocks-retry` | own branch `swarm/phase-<id>` exists, 0 commits ahead | `Leftover branch swarm/phase-714 will be cleaned up automatically on retry` | `swarm/phase-714 → 0 commits ahead of dev` |
| 4 | `branch-dirty` | own branch exists with commits ahead | `Branch swarm/phase-714 holds 3 commits — merge or delete it before retrying` | the commit subjects, newest first, one per line (max 20) |
| 5 | `no-criteria` | `checkboxes_total == 0` | `This phase doc has no acceptance-criteria checkboxes, so progress cannot be measured` | the phase doc path |

Dependency blockers iterate `depends_on` in ascending seq order. Kinds 3 and 4 are
mutually exclusive.

### Git helpers (unexported, same file or `git.go` in the package)

```go
// baseBranch returns the repo's current branch name — the same signal
// worktree.Manager.resolveStartPoint pins acquisitions to, so a diagnosis can
// never disagree with an acquisition about what "base" means. Detached HEAD or a
// git failure returns "", and every branch-derived blocker is then skipped.
func baseBranch(git worktree.Git, repoRoot string) string

// branchAhead reports whether refs/heads/<branch> exists and how many commits it
// holds beyond base, plus their subjects (newest first, capped at 20) for the
// branch-dirty detail.
func branchAhead(git worktree.Git, repoRoot, base, branch string) (exists bool, ahead int, subjects []string)
```

`branchAhead` runs `show-ref --verify --quiet refs/heads/<branch>`, then
`rev-list --count <base>..refs/heads/<branch>`, then (only when ahead > 0)
`log --format=%s --max-count=20 <base>..refs/heads/<branch>`. Any git error degrades to
`exists=false` — a diagnosis never fails because git was unhappy.

### Agent message

Reuse the established query shape (`internal/planning/state.go:172`,
`internal/dispatch/service.go:827`):

```go
	err := db.QueryRow(`
		SELECT tr.text
		  FROM turns tr JOIN sessions se ON se.id = tr.session_id
		 WHERE se.session_uuid=? AND tr.role='assistant' AND tr.text IS NOT NULL
		 ORDER BY tr.seq DESC LIMIT 1`, uuid).Scan(&text)
```

`turns.text` holds text blocks only — ingest drops thinking blocks (migration 0005) — so
this is the executor's prose, never extended thinking. Truncate to `maxAgentText` on a
rune boundary and set `Truncated`. A run with no `run_session_uuid`, or a session with no
ingested assistant turn, yields `AgentMessage == nil`.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery
Branch: feat/phase-run-diagnostics
Working dir for all commands: /Volumes/Work/swarmery/tools/swarmery

Read first, in this order:
  1. ../../../swarmery-workspace/swarmery/workspace/working/2026/07/28/phase-run-outcome-diagnostics/plan/design.md  (sections 3 and 4)
  2. internal/worktree/git.go             (the Git seam you will depend on)
  3. internal/worktree/worktree.go:166-184 (resolveStartPoint — the base-branch rule
                                            you must mirror)
  4. internal/planning/state.go:160-180   (the last-assistant-turn query shape to reuse)
  5. internal/handoff/handoff.go          (a recent focused read-only package — follow
                                           its file layout and test style)

Context: the Plans page shows a green "Run done" chip on phases where the executor
produced nothing. This package computes the truth: a derived outcome from the checkbox
delta across the run, plus typed blockers explaining why nothing landed. It is read-only
and must never fail because git was unhappy — degrade instead.

Create package internal/phasediag with two files:

A. outcome.go — the Outcome(runState string, total, before, after int) string pure
   function and the six Outcome* constants, exactly as specified in the plan doc
   (running -> running; failed -> failed; done + after>=total>0 -> completed;
   done + after>before -> partial; done otherwise -> noop; anything else -> idle).

B. phasediag.go — Blocker/AgentMessage/Diagnosis types, the five Kind* constants,
   ErrPhaseNotFound, and Diagnose(db *sql.DB, git worktree.Git, phaseID int64)
   (Diagnosis, error). Plus unexported baseBranch() and branchAhead() helpers.

Behaviour, precisely:
 - Load the phase joined to its epic task and project (mirror phaserun.loadPhase's
   query shape); sql.ErrNoRows -> ErrPhaseNotFound.
 - CriteriaBefore comes from run_checkboxes_before; NULL reads as 0.
 - Blockers are emitted in this fixed order: dep-incomplete and dep-unmerged (per
   depends_on seq ascending), then branch-blocks-retry XOR branch-dirty for the
   phase's own swarm/phase-<id>, then no-criteria. Exact Summary/Detail wording is in
   the plan doc's blocker table — follow it.
 - Base branch = `git symbolic-ref --short HEAD` on the project path. If that fails,
   or git is nil, or the project has no path: skip ALL branch-derived blockers
   (dep-unmerged, branch-blocks-retry, branch-dirty) and still return the rest.
 - branchAhead: show-ref --verify --quiet, then rev-list --count <base>..refs/heads/<b>,
   then (only if ahead>0) log --format=%s --max-count=20 <base>..refs/heads/<b>.
   Any git error degrades to exists=false.
 - AgentMessage: newest assistant turn text for run_session_uuid, truncated to 1200
   chars on a RUNE boundary with Truncated=true; nil when there is no uuid or no turn.

Tests — internal/phasediag/outcome_test.go and phasediag_test.go. Use an in-memory
SQLite DB seeded through the real migrations (follow the helper used in
internal/phaserun/service_test.go) and a scripted worktree.Git stub that records
commands and returns canned output (follow internal/worktree/worktree_test.go).
Cover at minimum:
 - Outcome: one case per row of the table above, plus done/total=0/before=0/after=0
   -> noop, and done/total=7/before=3/after=5 -> partial.
 - Diagnose on a phase with run_state='done', 0/7 criteria, NULL run_checkboxes_before
   -> RunOutcome=noop, CriteriaBefore=0.
 - dep-incomplete: dependency at 3/8 -> exactly one blocker of that kind naming 3/8.
 - dep-unmerged: dependency at 8/8 whose branch is 2 commits ahead -> exactly one
   blocker of that kind naming the branch, the count and the base branch name.
 - dep fully ticked AND merged (0 ahead) -> no dependency blocker at all.
 - branch-blocks-retry vs branch-dirty are mutually exclusive; the dirty Detail
   contains the commit subjects returned by the stubbed `log`.
 - no-criteria fires when checkboxes_total = 0.
 - Detached HEAD (symbolic-ref errors): no branch-derived blockers, no error returned.
 - Agent message truncation happens on a rune boundary (seed multi-byte text) and sets
   Truncated; missing session -> nil.
 - Unknown phase id -> ErrPhaseNotFound.

Verification (paste output in your report):
  go vet ./...
  go test ./internal/phasediag/... -v
  go test ./internal/phasediag/... -cover     # must be >= 70%
  make test

Report back: the package's exported API, the blocker ordering you implemented, the
coverage number, and the full `make test` output.
```

## Acceptance criteria

- [x] `internal/phasediag/outcome.go` defines the six `Outcome*` constants and the pure `Outcome` function; every row of the outcome table has a test case.
- [x] `internal/phasediag/phasediag.go` defines `Blocker`, `AgentMessage`, `Diagnosis`, the five `Kind*` constants, `ErrPhaseNotFound`, and `Diagnose(db, git, phaseID)`.
- [x] `Diagnose` returns `ErrPhaseNotFound` for an unknown phase id (test).
- [x] `CriteriaBefore` reads a `NULL` `run_checkboxes_before` as 0, and such a `done` run with 0 ticks derives `noop` (test).
- [x] `dep-incomplete` fires for a 3/8 dependency and names `3/8` in its `Summary` (test).
- [x] `dep-unmerged` fires for an 8/8 dependency whose branch is 2 commits ahead, naming the branch, the count and the base branch (test).
- [x] A dependency that is both ticked and merged produces **no** dependency blocker (test).
- [x] `branch-blocks-retry` and `branch-dirty` are mutually exclusive, and the dirty `Detail` carries the stubbed commit subjects (test).
- [x] `no-criteria` fires when `checkboxes_total == 0` (test).
- [x] With `symbolic-ref` failing (detached HEAD), `Diagnose` returns no branch-derived blockers and no error (test).
- [x] The agent excerpt truncates on a rune boundary and sets `Truncated`; a phase with no run session yields `AgentMessage == nil` (tests).
- [x] Blockers are emitted in the documented fixed order (test asserts the slice for a phase that triggers several kinds).
- [x] `go test ./internal/phasediag/... -cover` reports ≥ 70%.
- [x] `cd tools/swarmery && make test` is green.
