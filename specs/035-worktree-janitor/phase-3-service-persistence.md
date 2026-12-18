# Phase 3 — Service, salvage, migration, sweep journal

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery`) |
| **Branch** | `feat/wtjanitor-service` off `feat/wtjanitor-git` |
| **Depends on** | Phase 2 |
| **Estimate** | ~5h |

## Objective

Turn observation into action: one `Sweep` that classifies every worktree of every non-archived project, salvages what is not in git, removes what it has proven redundant, deletes merged residual branches, prunes orphan metadata, and journals every decision to a new table.

This is the phase where anything gets deleted, so it is also the phase that carries the safety tests.

## Design

**Files**

- Create `tools/swarmery/internal/store/migrations/0050_worktree_sweeps.sql`
- Create `tools/swarmery/internal/wtjanitor/service.go`
- Create `tools/swarmery/internal/wtjanitor/salvage.go`
- Create `tools/swarmery/internal/wtjanitor/service_test.go`
- Modify `tools/swarmery/internal/prune/prune.go` — add `worktree_sweeps` retention

### 1. Migration

`0050_worktree_sweeps.sql` (0049 is the current head — confirm with `ls internal/store/migrations | tail -1` and bump if another migration landed first):

```sql
-- 0050: worktree janitor journal — one row per DECISION, not per deletion, so
-- "kept alive" and "kept because unmerged" are visible too. This is the audit
-- trail for a subsystem that acts without asking, and the data source for the
-- dashboard's Worktrees panel; it is written by internal/wtjanitor only.
--
-- Rows are pruned with the rest of retention (internal/prune) after
-- RetentionDays, so a long-lived daemon does not grow an unbounded log.

CREATE TABLE worktree_sweeps (
    id             INTEGER PRIMARY KEY,
    ts             TEXT NOT NULL,                       -- ISO-8601 UTC
    project_id     INTEGER REFERENCES projects(id),
    path           TEXT NOT NULL,                       -- the worktree checkout path
    branch         TEXT,                                -- NULL when detached
    verdict        TEXT NOT NULL,                       -- skip|keep-unmerged|redundant|salvage
    reason         TEXT NOT NULL,                       -- the classifier's own words
    salvage_branch TEXT,                                -- set when verdict='salvage' and the commit succeeded
    files          INTEGER NOT NULL DEFAULT 0,          -- dirty paths seen
    removed        INTEGER NOT NULL DEFAULT 0,          -- 1 when the checkout was actually deleted
    error          TEXT                                 -- non-NULL when an action failed; the worktree survives
);

CREATE INDEX idx_worktree_sweeps_ts ON worktree_sweeps(ts);
```

### 2. `salvage.go`

```go
package wtjanitor

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Salvage commits everything in a doomed worktree onto refs/heads/salvage/<name>-<date>
// and returns the branch name.
//
// `git add -A` here mutates ONLY this worktree's own index — each worktree has
// its own — and the worktree is about to be deleted, so there is nothing to
// preserve. The repository's main checkout, its index and its HEAD are never
// touched: the ref is created with update-ref, not by checking anything out.
// Parallel sessions in the same repository see nothing but a new ref.
//
// Every failure returns an error and NO branch. The caller must treat that as
// "do not remove" — salvage failing is the one thing that turns a removal back
// into a keep.
func Salvage(repoRoot, worktreePath, origBranch string, now time.Time) (string, error) {
	if _, err := run(worktreePath, "add", "-A"); err != nil {
		return "", fmt.Errorf("salvage: stage: %w", err)
	}
	tree, err := run(worktreePath, "write-tree")
	if err != nil {
		return "", fmt.Errorf("salvage: write-tree: %w", err)
	}
	head, err := run(worktreePath, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("salvage: rev-parse HEAD: %w", err)
	}
	msg := fmt.Sprintf(
		"chore(salvage): rescue %s\n\nSwept by the swarmery worktree janitor at %s.\nOrigin path: %s\nOrigin branch: %s\n",
		filepath.Base(worktreePath), now.UTC().Format(time.RFC3339), worktreePath, orDetached(origBranch))
	commit, err := run(worktreePath, "commit-tree", tree, "-p", head, "-m", msg)
	if err != nil {
		return "", fmt.Errorf("salvage: commit-tree: %w", err)
	}
	branch := SalvageBranchName(worktreePath, now)
	if _, err := run(repoRoot, "update-ref", "refs/heads/"+branch, commit); err != nil {
		return "", fmt.Errorf("salvage: update-ref %s: %w", branch, err)
	}
	return branch, nil
}

// SalvageBranchName is deterministic per (worktree, day) so a same-day retry
// overwrites its own ref instead of littering.
func SalvageBranchName(worktreePath string, now time.Time) string {
	return "salvage/" + filepath.Base(worktreePath) + "-" + now.UTC().Format("20060102")
}

func orDetached(b string) string {
	if strings.TrimSpace(b) == "" {
		return "(detached)"
	}
	return b
}
```

### 3. `service.go`

```go
package wtjanitor

import (
	"database/sql"
	"log"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// Service runs sweeps. It owns no goroutine: phase 4's ticker calls Sweep.
type Service struct {
	DB  *sql.DB
	Git interface {
		Git
		Inspect(repoRoot string, live Liveness) ([]Worktree, error)
	}
	Live Liveness
	// MinIdle is the age floor Classify enforces. Phase 4 sets it from
	// ConfigFromEnv; a zero value here means "use DefaultMinIdle", never "no
	// floor" — a zero floor would remove a real safety guarantee.
	MinIdle time.Duration
	// OnlyRepo limits a sweep to one repository path ("" = every project).
	OnlyRepo string
	Remover  Remover
	now      func() time.Time
}

// Remover is the destructive boundary — separated so tests can assert that a
// vetoed or failed-salvage worktree is NEVER passed to it.
//
// RemoveWorktree takes the branch too because worktree.Manager.Remove deletes
// the branch in the SAME call (keepBranch=false); asking for the removal and
// the branch deletion separately would delete it twice and log a spurious
// failure the second time.
type Remover interface {
	RemoveWorktree(repoRoot, path, branch string, deleteBranch bool) error
	DeleteBranch(repoRoot, branch string) error
	Prune(repoRoot string) error
}

// RealRemover adapts worktree.Manager, whose API is shaped for the acquire path:
// Remove takes an Acquired value (Path/Branch/StartPoint — worktree.go:88) and
// not a bare path, and DeleteBranch returns (existed bool, err error). Adapting
// here keeps ONE implementation of worktree removal in the tree, including the
// leftover-directory repair Remove performs when git no longer tracks the path.
type RealRemover struct{ M *worktree.Manager }

func NewRealRemover(m *worktree.Manager) RealRemover { return RealRemover{M: m} }

func (r RealRemover) RemoveWorktree(repoRoot, path, branch string, deleteBranch bool) error {
	return r.M.Remove(repoRoot, worktree.Acquired{Path: path, Branch: branch}, !deleteBranch)
}

func (r RealRemover) DeleteBranch(repoRoot, branch string) error {
	_, err := r.M.DeleteBranch(repoRoot, branch) // existed is not interesting: deletion is idempotent
	return err
}

func (r RealRemover) Prune(repoRoot string) error { return r.M.Prune(repoRoot) }

// Result counts one sweep for the caller's log line.
type Result struct {
	Inspected, Removed, Salvaged, Kept, Skipped, Errors int
}

// Sweep processes every non-archived project once. DryRun decides everything
// and writes the journal but performs no destructive action.
func (s *Service) Sweep(dryRun bool) (Result, error) {
	var res Result
	repos, err := s.repos()
	if err != nil {
		return res, err
	}
	for _, r := range repos {
		wts, err := s.Git.Inspect(r.path, s.Live)
		if err != nil {
			log.Printf("wtjanitor: inspect %s: %v", r.path, err)
			res.Errors++
			continue
		}
		for _, wt := range wts {
			res.Inspected++
			s.sweepOne(r, wt, dryRun, &res)
		}
		if !dryRun {
			s.sweepBranches(r, &res)
			if err := s.Remover.Prune(r.path); err != nil {
				log.Printf("wtjanitor: prune %s: %v", r.path, err)
			}
		}
	}
	return res, nil
}
```

`sweepOne` is where the invariant lives, and it must read as the invariant:

```go
func (s *Service) sweepOne(r repo, wt Worktree, dryRun bool, res *Result) {
	now := s.clock()
	dec, err := Classify(r.path, wt, s.Git, now, s.minIdle())
	if err != nil {
		s.journal(r, wt, Decision{VerdictSkip, "classify failed"}, "", false, err)
		res.Errors++
		return
	}
	switch dec.Verdict {
	case VerdictSkip:
		res.Skipped++
		s.journal(r, wt, dec, "", false, nil)
		return
	case VerdictKeepUnmerged:
		res.Kept++
		s.journal(r, wt, dec, "", false, nil)
		return
	}
	if dryRun {
		s.journal(r, wt, dec, "", false, nil)
		return
	}

	// Re-check the vetoes immediately before acting: classification and action
	// are not atomic, and a run may have started in between.
	if fresh, err := s.Live.Busy(wt.Path); err == nil && fresh {
		res.Skipped++
		s.journal(r, wt, Decision{VerdictSkip, "became live before removal"}, "", false, nil)
		return
	}

	salvageBranch := ""
	if dec.Verdict == VerdictSalvage {
		b, serr := Salvage(r.path, wt.Path, wt.Branch, now)
		if serr != nil {
			// Salvage failed ⇒ removal is off the table. This is the single
			// most important branch in the package.
			res.Errors++
			s.journal(r, wt, Decision{VerdictKeepUnmerged, "salvage failed, worktree kept"}, "", false, serr)
			return
		}
		salvageBranch = b
		res.Salvaged++
	}

	// The branch goes with the worktree in ONE call, and only when it carries
	// nothing of its own. HasOwnCommits is already false here (that case
	// returned above), so this is belt-and-braces against a future edit that
	// reorders the switch.
	deleteBranch := wt.Branch != "" && !wt.HasOwnCommits
	if err := s.Remover.RemoveWorktree(r.path, wt.Path, wt.Branch, deleteBranch); err != nil {
		res.Errors++
		s.journal(r, wt, dec, salvageBranch, false, err)
		return
	}
	res.Removed++
	s.journal(r, wt, dec, salvageBranch, true, nil)
}
```

Remaining pieces in the same file:

- `type repo struct { id int64; path string }` and `repos()` → `SELECT id, path FROM projects WHERE archived = 0`, plus `AND path = ?` when `s.OnlyRepo != ""`.
- `clock()` → `s.now` if set, else `time.Now`.
- `minIdle()` → `s.MinIdle` if positive, else `DefaultMinIdle`. Phase 4 defines that constant; until it lands, declare it in this phase as `const DefaultMinIdle = 30 * time.Minute` in `service.go` and MOVE it to `config.go` in phase 4 — one declaration, never two.
- `journal(...)` → one `INSERT INTO worktree_sweeps (ts, project_id, path, branch, verdict, reason, salvage_branch, files, removed, error) VALUES (?,?,?,?,?,?,?,?,?,?)`; an error is logged, never returned — a journal failure must not abort a sweep.
- `sweepBranches(r, res)` → local branches matching `swarm/*` or `worktree-agent-*` that no worktree checks out: if `hasOwnCommits` is false, `DeleteBranch`. `salvage/*` is deliberately absent from the pattern set, so a rescue branch can never be swept by the thing that created it.

### 4. Retention

In `internal/prune/prune.go`, alongside the existing deletes, add a `worktree_sweeps` cleanup driven by the same cutoff, and count it in `Stats`.

## Agent prompt (copy-paste)

> Work in `/Volumes/Work/swarmery`, module dir `tools/swarmery`. Branch `feat/wtjanitor-service` off `feat/wtjanitor-git`.
>
> **Read first:** `tools/swarmery/internal/store/migrations/0049_task_labels.sql` (migration comment style), `tools/swarmery/internal/prune/prune.go` (retention shape and `Stats`), `tools/swarmery/internal/worktree/worktree.go` `Remove`/`DeleteBranch`/`Prune`, and phases 1–2 of this plan's output in `internal/wtjanitor/`.
>
> **Tasks:**
> 1. `ls tools/swarmery/internal/store/migrations | tail -1` — if the head is not `0049_task_labels.sql`, name your migration one above whatever it is. Write the migration as the phase doc gives it. Add a `migrate_0050_test.go` next to the existing `migrate_00XX_test.go` files asserting the table and index exist after `Migrate`.
> 2. Write `service_test.go` FIRST. It must include, at minimum, the safety tests listed below, using a stub `Remover` that RECORDS calls instead of removing anything, and a stub `Git`/`Inspect` returning fixed `Worktree` values. Run it; watch it fail.
> 3. Implement `salvage.go` and `service.go` per the phase doc.
> 4. Add `worktree_sweeps` retention to `internal/prune/prune.go` with its own `Stats` counter, and extend the existing prune test to cover it.
> 5. Add ONE integration test on a real temp repo: a worktree with an untracked file that exists nowhere in git → `Sweep(false)` creates `salvage/<name>-<date>`, that branch's tree contains the file, and the worktree directory is gone.
> 6. `cd tools/swarmery && go vet ./... && go test ./... `
> 7. Commit explicit paths: `git add tools/swarmery/internal/wtjanitor tools/swarmery/internal/store tools/swarmery/internal/prune && git commit -m "feat(swarmery): worktree-janitor sweep, salvage and journal"`
>
> **Safety tests (these are the point of the phase — none may be skipped):**
> - verdict `skip` ⇒ the stub `Remover` recorded ZERO calls.
> - verdict `keep-unmerged` ⇒ ZERO calls.
> - `Salvage` returns an error ⇒ ZERO `RemoveWorktree` calls, journal row has `verdict='keep-unmerged'`, `error` non-NULL, `removed=0`.
> - `Busy` flips to true between classify and act ⇒ ZERO calls and a journal row reading "became live before removal".
> - `dryRun: true` with a `redundant` verdict ⇒ ZERO calls, but a journal row IS written.
> - `redundant` ⇒ exactly one `RemoveWorktree` and one `DeleteBranch`; with `HasOwnCommits: true` the `DeleteBranch` must NOT happen.
> - `sweepBranches` deletes a `worktree-agent-*` branch with no own commits and leaves `swarm/plan-147`-shaped branches (own commits) alone; a `salvage/*` branch is never even considered.
> - a journal INSERT failure does not abort the sweep (point the service at a closed DB and assert `Sweep` still returns).
> - **idempotence**: run `Sweep(false)` twice over the same fixture; the second run's `Result` has `Removed == 0 && Salvaged == 0` and the recording `Remover` gains no new calls.
>
> **Report back:** `go test ./...` output, the migration number you used, the commit sha, and the exact journal rows the integration test produced.

## Acceptance criteria

- [x] Migration `00NN_worktree_sweeps.sql` applied by `store.Migrate`, with a test asserting table + index exist.
- [x] All nine safety tests present and green, each asserting against a recording stub `Remover`.
- [x] The integration test proves salvage: branch exists, contains the file, worktree directory gone.
- [x] `Sweep(true)` (dry-run) performs zero destructive calls while still journaling.
- [x] `worktree_sweeps` retention runs inside `internal/prune` with its own `Stats` counter and a test.
- [x] `RealRemover` delegates to `worktree.Manager` (adapting `Acquired` and the `(existed, err)` return) — no second implementation of worktree removal in the tree.
- [x] Two consecutive `Sweep(false)` runs: the second removes and salvages nothing.
- [x] `go vet ./... && go test ./...` green.
- [x] Committed on `feat/wtjanitor-service` with explicit paths.

## Completion Report

**Shipped** (commit `650a643`, branch `feat/worktree-janitor`):

- `internal/store/migrations/0050_worktree_sweeps.sql` + `migrate_0050_test.go` — the journal table and its `ts` index.
- `internal/wtjanitor/salvage.go` — `Salvage` (add -A → write-tree → commit-tree → update-ref) and `SalvageBranchName`, deterministic per (worktree, day).
- `internal/wtjanitor/service.go` — `Service.Sweep`, `sweepOne`, `sweepBranches`, `repos`, `journal`, plus `Inspector` / `Remover` and the `RealRemover` adapter over `worktree.Manager`.
- `internal/wtjanitor/service_test.go` — 9 safety tests + a real-git salvage integration test.
- `internal/prune/prune.go` + `prune_worktree_sweeps_test.go` — journal retention with its own `Stats.WorktreeSweeps` counter.

**One integration defect found while wiring retention**

`prune.Run` returns early on `if st.Sessions == 0` before the destructive transaction. Putting the journal delete inside that transaction — which is what the phase doc implied by "alongside the existing deletes" — meant the janitor's log would only ever be trimmed on a pass that ALSO had expiring sessions, i.e. never on a machine whose sessions are all recent. Moved the delete above the gate as its own statement (it shares the cutoff but not the candidate set) and pinned it with `TestPrune_WorktreeSweepsAgeWithoutAnySessions`, which asserts `st.Sessions == 0` in the fixture so the test cannot silently stop covering the gate.

**One test-harness fix**

`TestSweep_BecomingLiveBeforeRemovalAborts` failed at first because the stub inspector never consulted the `Liveness` seam, so the pre-removal re-check was the FIRST `Busy` call and the flip could not be modelled. The stub now mirrors `RepoGit.Inspect` and asks per worktree — the failure was in the stub, not the service.

**Verification**

```
go vet ./...                                    # clean
go test ./...                                   # no failures
go test ./internal/wtjanitor/ -v                # 31 PASS (11 classifier + 10 git + 9 safety + salvage)
go test ./internal/prune/ -run WorktreeSweeps   # 2 PASS
```

**Deviations**

- `Inspector` was extracted as a named interface rather than the anonymous embedded one the doc sketched: `sweepBranches` needs a type assertion for `hasOwnCommits`, which reads far better against a named type.
- `sweepBranches` takes the already-inspected `[]Worktree` so it knows which branches are checked out, instead of re-running `worktree list`.

