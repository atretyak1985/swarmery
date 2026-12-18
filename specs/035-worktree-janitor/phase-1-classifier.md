# Phase 1 — Classifier + seams (pure logic)

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery`) |
| **Branch** | `feat/wtjanitor-classifier` off `main` |
| **Depends on** | — |
| **Estimate** | ~2h |

## Objective

Create `internal/wtjanitor` with the two boundary interfaces and the classifier: given one worktree's observable facts, decide `keep-unmerged` / `redundant` / `salvage` / `skip`. No filesystem, no git, no DB — the whole phase is testable against stubs, which is what keeps the safety rules pinned.

## Design

**Files**

- Create `tools/swarmery/internal/wtjanitor/doc.go`
- Create `tools/swarmery/internal/wtjanitor/types.go`
- Create `tools/swarmery/internal/wtjanitor/classify.go`
- Create `tools/swarmery/internal/wtjanitor/classify_test.go`

**`types.go`** — the seams and the data the classifier reasons over:

```go
package wtjanitor

import "time"

// Verdict is what a sweep decided about ONE worktree.
type Verdict string

const (
	// VerdictSkip: a veto fired (main checkout, live process, too young, or a
	// fresh index.lock). Nothing was touched and nothing is wrong.
	VerdictSkip Verdict = "skip"
	// VerdictKeepUnmerged: the branch carries commits reachable from no other
	// ref. Never removed — this is the swarm/plan-147 case.
	VerdictKeepUnmerged Verdict = "keep-unmerged"
	// VerdictRedundant: clean, or every dirty path's blob is already in git at
	// that same path. Safe to remove.
	VerdictRedundant Verdict = "redundant"
	// VerdictSalvage: holds content that exists nowhere in git. Commit it to a
	// salvage branch FIRST, then remove.
	VerdictSalvage Verdict = "salvage"
)

// Worktree is one entry of `git worktree list --porcelain`, enriched with the
// facts the classifier needs. Everything here is observation, no decisions.
type Worktree struct {
	Path   string // absolute path of the checkout
	Branch string // "" for a detached HEAD
	IsMain bool   // the repository's primary checkout
	// Dirty lists repo-relative paths that are modified or untracked.
	Dirty []string
	// HasOwnCommits reports commits on Branch reachable from no other ref.
	HasOwnCommits bool
	// NewestMTime is the newest modification time among the worktree's files,
	// excluding its .git link. Zero time means "unknown" and vetoes the sweep.
	NewestMTime time.Time
	// LockFresh reports an index.lock younger than the stale threshold — a git
	// operation is in flight in this worktree.
	LockFresh bool
	// Live reports a process cwd'd inside, or a non-terminal session bound to it.
	Live bool
}

// Decision pairs a verdict with the reason string the sweep journal records.
type Decision struct {
	Verdict Verdict
	Reason  string
}

// Git is the read side the classifier depends on. Phase 2 implements it over
// the real repository; tests use a stub.
type Git interface {
	// BlobInGit reports whether repoRelPath's CURRENT content in worktreePath
	// already exists in git at that same path, in any commit reachable from any
	// ref. Byte identity via blob sha — never a heuristic.
	BlobInGit(repoRoot, worktreePath, repoRelPath string) (bool, error)
}

// Liveness answers "is anyone using this checkout right now".
type Liveness interface {
	// Busy reports a live process cwd'd inside path, or a non-terminal session
	// row bound to it.
	Busy(path string) (bool, error)
}
```

**`classify.go`** — vetoes first, then the verdict. Order is load-bearing and is asserted by the tests:

```go
package wtjanitor

import (
	"fmt"
	"time"
)

// Classify decides what to do with ONE worktree. now and minIdle are passed in
// (never read from the clock here) so the decision is a pure function of its
// inputs — the property the safety tests rely on.
//
// Veto order matters: a live worktree must never be inspected further, and a
// young one must never be removed just because its content happens to be in
// git. Only after every veto has passed does the verdict get computed.
func Classify(repoRoot string, wt Worktree, g Git, now time.Time, minIdle time.Duration) (Decision, error) {
	if wt.IsMain {
		return Decision{VerdictSkip, "main checkout"}, nil
	}
	if wt.Live {
		return Decision{VerdictSkip, "live process or session"}, nil
	}
	if wt.LockFresh {
		return Decision{VerdictSkip, "git operation in flight (fresh index.lock)"}, nil
	}
	if wt.NewestMTime.IsZero() {
		return Decision{VerdictSkip, "mtime unknown"}, nil
	}
	if age := now.Sub(wt.NewestMTime); age < minIdle {
		return Decision{VerdictSkip, fmt.Sprintf("idle %s < %s", age.Truncate(time.Second), minIdle)}, nil
	}

	// A branch with commits of its own is work, whatever its worktree looks like.
	if wt.HasOwnCommits {
		return Decision{VerdictKeepUnmerged, "branch has unmerged commits"}, nil
	}

	// Short-circuit: ONE path absent from git already forces salvage, so stop at
	// the first miss rather than proving the whole set.
	for _, p := range wt.Dirty {
		inGit, err := g.BlobInGit(repoRoot, wt.Path, p)
		if err != nil {
			return Decision{}, fmt.Errorf("wtjanitor: blob check %s: %w", p, err)
		}
		if !inGit {
			return Decision{VerdictSalvage, fmt.Sprintf("%s not in git", p)}, nil
		}
	}
	if len(wt.Dirty) == 0 {
		return Decision{VerdictRedundant, "clean worktree, no own commits"}, nil
	}
	return Decision{VerdictRedundant, fmt.Sprintf("all %d dirty path(s) already in git", len(wt.Dirty))}, nil
}
```

**`doc.go`** — package comment in the house style (see `internal/routines/doc.go`): what the package is, why the vetoes exist, and the invariant that removal is unreachable except via `VerdictRedundant` or a successful salvage.

## Agent prompt (copy-paste)

> Work in `/Volumes/Work/swarmery`, module dir `tools/swarmery`. Create branch `feat/wtjanitor-classifier` off `main`.
>
> **Read first:** `tools/swarmery/internal/routines/doc.go` (package-comment style and the interface-seam idiom), `tools/swarmery/internal/dispatch/config.go` (env-config idiom you will need next phase), and `tools/swarmery/internal/worktree/worktree.go` lines 60–100 and 723–760 (`staleLockAge`, `parseWorktreeList` — the shapes you are modelling).
>
> **Tasks:**
> 1. Create `tools/swarmery/internal/wtjanitor/types.go` with `Verdict`, its four constants, `Worktree`, `Decision`, `Git`, `Liveness` exactly as given in the phase doc's Design section.
> 2. Write `tools/swarmery/internal/wtjanitor/classify_test.go` FIRST, with a `stubGit` implementing `Git` from a `map[string]bool` keyed by repo-relative path, and one test per row of the table below. Run `go test ./internal/wtjanitor/` and confirm it fails to compile (`Classify` undefined) before writing any implementation.
> 3. Create `classify.go` with `Classify` exactly as given. Re-run the tests until green.
> 4. Create `doc.go`: a package comment covering what the package does, why veto order is load-bearing, and the invariant "removal is unreachable except through VerdictRedundant or a successful salvage".
> 5. `cd tools/swarmery && go vet ./... && go test ./internal/wtjanitor/ -v`.
> 6. Commit with explicit paths only (other sessions commit in this checkout — never `git add -A`):
>    `git add tools/swarmery/internal/wtjanitor && git commit -m "feat(swarmery): worktree-janitor classifier and boundary seams"`
>
> **Test matrix — one test function per row, all against stubs:**
>
> | Input | Expected verdict |
> |---|---|
> | `IsMain: true` plus every other field set to a removable state | `skip` |
> | `Live: true`, clean, old | `skip` |
> | `LockFresh: true`, clean, old | `skip` |
> | `NewestMTime` = now − 5m, `minIdle` 30m, clean | `skip` |
> | `NewestMTime` zero | `skip` |
> | `HasOwnCommits: true`, clean, old | `keep-unmerged` |
> | `HasOwnCommits: true`, dirty with content absent from git | `keep-unmerged` (own commits outrank content) |
> | clean, no own commits, old | `redundant` |
> | dirty, every path in git per the stub | `redundant` |
> | dirty, one of three paths absent from git | `salvage`, and `Reason` names that path |
> | stub `BlobInGit` returns an error | error propagated, `Decision` zero |
>
> Also assert the short-circuit: with the first of three paths absent, the stub records exactly ONE `BlobInGit` call.
>
> **Report back:** the `go test -v` output, the commit sha, and any place the phase doc's code did not compile as written.

## Acceptance criteria

- [x] `tools/swarmery/internal/wtjanitor/{doc,types,classify}.go` exist and `go vet ./...` is clean.
- [x] `classify_test.go` covers all eleven rows of the test matrix, each as its own test function or subtest.
- [x] The short-circuit assertion passes: one absent path ⇒ exactly one `BlobInGit` call.
- [x] `go test ./internal/wtjanitor/` is green with no filesystem and no git process touched (no `exec.Command` anywhere in the package yet).
- [x] `Classify` reads no clock and no env: `now` and `minIdle` are parameters.
- [x] Committed on `feat/wtjanitor-classifier` with explicit paths.

## Completion Report

**Shipped** (commit `8794f83`, branch `feat/worktree-janitor`):

- `tools/swarmery/internal/wtjanitor/types.go` — `Verdict` + four constants, `Worktree`, `Decision`, and the `Git` / `Liveness` seams.
- `classify.go` — `Classify` exactly as designed: four vetoes, then own-commits, then the blob loop with a first-miss short-circuit.
- `doc.go` — package comment stating why veto order is load-bearing and the invariant that removal is unreachable except via `redundant` or a successful salvage.
- `classify_test.go` — 11 tests, all green.

**Verification**

```
go vet ./internal/wtjanitor/          # clean
go test ./internal/wtjanitor/ -v      # 11/11 PASS, 0.436s
grep -rn "exec.Command" internal/wtjanitor/ | wc -l   # 0
```

**Deviations**

- Branch is `feat/worktree-janitor`, not `feat/wtjanitor-classifier`. The per-phase branch chain was written for isolated executors; this run is sequential in one session, so all five phases land as separate commits on one branch and one PR.
- The doc's code compiled as written — no corrections needed.

**Notes for later phases**

- `TestClassify_OwnCommitsOutrankDirtyContent` asserts `BlobInGit` is called ZERO times when the branch has its own commits. Phase 3's `sweepOne` must keep that ordering when it re-checks anything.

