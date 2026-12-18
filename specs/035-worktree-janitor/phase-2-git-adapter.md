# Phase 2 — Real git adapter over `internal/worktree`

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery`) |
| **Branch** | `feat/wtjanitor-git` off `feat/wtjanitor-classifier` |
| **Depends on** | Phase 1 |
| **Estimate** | ~4h |

## Objective

Implement the phase-1 seams against a real repository: enumerate worktrees, observe each one's facts, and prove blob identity. Reuse `internal/worktree`'s git plumbing rather than re-implementing it, and reuse `internal/procwatch` for process liveness.

## Design

**Files**

- Modify `tools/swarmery/internal/worktree/worktree.go` — export the three symbols the janitor needs
- Create `tools/swarmery/internal/wtjanitor/git.go`
- Create `tools/swarmery/internal/wtjanitor/liveness.go`
- Create `tools/swarmery/internal/wtjanitor/git_integration_test.go`

### 1. Export from `internal/worktree`

Three symbols, currently unexported (`worktree.go:723`, `:68`, `:723` region). Add thin exported wrappers at the end of `worktree.go` — do not rename the originals, so no call site in `dispatch`/`verify`/`phaserun` changes:

```go
// StaleLockAge is the age at which a worktree's index.lock is considered
// abandoned. Exported for internal/wtjanitor, which uses the INVERSE: a lock
// YOUNGER than this means a git operation is in flight and the worktree must
// not be touched.
func StaleLockAge() time.Duration { return staleLockAge }

// ParseWorktreeList parses `git worktree list --porcelain` output. Exported so
// internal/wtjanitor enumerates worktrees through the same parser this package
// acts on — two parsers for one format is how they drift apart.
func ParseWorktreeList(out string) []Entry {
	entries := parseWorktreeList(out)
	res := make([]Entry, 0, len(entries))
	for _, e := range entries {
		res = append(res, Entry{Path: e.path, Branch: e.branch, Bare: e.bare, Detached: e.detached})
	}
	return res
}

// Entry is one parsed `git worktree list --porcelain` record.
type Entry struct {
	Path     string
	Branch   string // "" when detached
	Bare     bool
	Detached bool
}
```

Check the real field names of the unexported `worktreeEntry` struct before writing this (`worktree.go:723-760`) and map them exactly; if a field does not exist, drop it from `Entry` rather than inventing one.

### 2. `git.go` — the `Git` implementation plus the inspector

```go
package wtjanitor

import (
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"io/fs"
	"os"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/worktree"
)

// RepoGit implements Git over a real repository using git plumbing only —
// no porcelain output is parsed for decisions, only for enumeration.
type RepoGit struct{}

// run executes git in dir and returns trimmed stdout.
func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// BlobInGit reports whether repoRelPath's current content in worktreePath already
// exists in git at that same path, in any commit reachable from any ref.
//
// Byte identity, never a heuristic: hash the working-tree file (hash-object
// WITHOUT -w writes nothing), then walk only the commits that ever touched that
// path and compare the blob sha recorded there. Bounded by that path's history,
// which is short in practice.
func (RepoGit) BlobInGit(repoRoot, worktreePath, repoRelPath string) (bool, error) {
	want, err := run(worktreePath, "hash-object", "--", repoRelPath)
	if err != nil {
		return false, err
	}
	commits, err := run(repoRoot, "log", "--all", "--format=%H", "--", repoRelPath)
	if err != nil {
		return false, err
	}
	if commits == "" {
		return false, nil
	}
	for _, c := range strings.Split(commits, "\n") {
		got, err := run(repoRoot, "rev-parse", "--verify", "--quiet", c+":"+repoRelPath)
		if err != nil {
			continue // path absent in that commit (rev-parse --quiet exits 1)
		}
		if got == want {
			return true, nil
		}
	}
	return false, nil
}
```

Inspector — builds `[]Worktree` for one repository:

```go
// Inspect enumerates the repository's worktrees and observes the facts Classify
// needs. It never decides anything and never writes.
func (g RepoGit) Inspect(repoRoot string, live Liveness) ([]Worktree, error) {
	out, err := run(repoRoot, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	entries := worktree.ParseWorktreeList(out)
	res := make([]Worktree, 0, len(entries))
	for i, e := range entries {
		// `git worktree list` always prints the MAIN checkout first.
		wt := Worktree{Path: e.Path, Branch: e.Branch, IsMain: i == 0}
		if !dirExists(e.Path) {
			// Registered but gone: nothing to inspect, prune handles it.
			continue
		}
		if wt.Dirty, err = g.dirty(e.Path); err != nil {
			return nil, err
		}
		if e.Branch != "" {
			if wt.HasOwnCommits, err = g.hasOwnCommits(repoRoot, e.Branch); err != nil {
				return nil, err
			}
		}
		wt.NewestMTime = newestMTime(e.Path)
		wt.LockFresh = lockFresh(repoRoot, e.Path)
		if wt.Live, err = live.Busy(e.Path); err != nil {
			return nil, err
		}
		res = append(res, wt)
	}
	return res, nil
}

// dirty lists modified + untracked paths, NUL-separated so a path with spaces
// or a newline cannot be mis-split (git quotes such names in the default
// output; -z makes them literal).
func (RepoGit) dirty(worktreePath string) ([]string, error) {
	out, err := run(worktreePath, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, rec := range strings.Split(out, "\x00") {
		if len(rec) < 4 { // "XY " + at least one char of path
			continue
		}
		paths = append(paths, rec[3:])
	}
	return paths, nil
}

// hasOwnCommits reports commits on branch reachable from NO other ref — the
// exact question "would deleting this branch lose anything".
func (RepoGit) hasOwnCommits(repoRoot, branch string) (bool, error) {
	n, err := run(repoRoot, "rev-list", "--count", branch, "--not",
		"--exclude=refs/heads/"+branch, "--branches", "--tags", "--remotes")
	if err != nil {
		return false, err
	}
	return n != "0", nil
}
```

Helpers, same file:

```go
func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// newestMTime is the newest mtime among the worktree's files, skipping the .git
// link (git's own metadata churns and would keep every worktree looking fresh).
// A walk error yields the zero time, which Classify treats as a veto.
func newestMTime(root string) time.Time {
	var newest time.Time
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		if info, ierr := d.Info(); ierr == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	if err != nil {
		return time.Time{}
	}
	return newest
}

// lockFresh reports an index.lock in this worktree's git dir younger than
// worktree.StaleLockAge() — a git operation is in flight.
func lockFresh(repoRoot, worktreePath string) bool {
	lock := filepath.Join(repoRoot, ".git", "worktrees", filepath.Base(worktreePath), "index.lock")
	fi, err := os.Stat(lock)
	if err != nil {
		return false
	}
	return time.Since(fi.ModTime()) < worktree.StaleLockAge()
}
```

### 3. `liveness.go`

```go
package wtjanitor

import (
	"database/sql"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procwatch"
)

// ProcLiveness answers Busy from two independent sources: a live `claude`
// process cwd'd inside the path (procwatch.Provider.MatchByDir — the same
// primitive procwatch's own heuristic pid-binding uses), and a non-terminal
// session row whose cwd is that path. Either one is enough to veto.
type ProcLiveness struct {
	Proc procwatch.Provider
	DB   *sql.DB
}

func (l ProcLiveness) Busy(path string) (bool, error) {
	if l.Proc != nil {
		pids, err := l.Proc.MatchByDir(path)
		if err == nil && len(pids) > 0 {
			return true, nil
		}
	}
	if l.DB == nil {
		return false, nil
	}
	var n int
	err := l.DB.QueryRow(
		`SELECT COUNT(*) FROM sessions WHERE cwd = ? AND status IN ('active','idle')`,
		path).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
```

The column and the status values above are verified against the live DB on 2026-08-04: `sessions.cwd` exists, and the observed statuses are `active`, `idle`, `completed`, `killed` — so the non-terminal set is `('active','idle')`. Re-confirm with `sqlite3 ~/.swarmery/swarmery.db "SELECT DISTINCT status FROM sessions"` before you rely on it; if a new status has appeared since, widen the set rather than narrowing it (a wrongly-terminal status turns the veto off, which is the dangerous direction).

## Agent prompt (copy-paste)

> Work in `/Volumes/Work/swarmery`, module dir `tools/swarmery`. Branch `feat/wtjanitor-git` off `feat/wtjanitor-classifier`.
>
> **Read first:** `tools/swarmery/internal/worktree/worktree.go` (especially `staleLockAge` ~line 68, `parseWorktreeList` ~line 723 and the `worktreeEntry` struct it fills), `tools/swarmery/internal/worktree/integration_test.go` (how this repo builds a temp git repo in tests — copy that helper style), `tools/swarmery/internal/procwatch/procwatch.go` (the `Provider` interface, `MatchByDir`), and phase 1's `internal/wtjanitor/types.go`.
>
> **Tasks:**
> 1. Export `StaleLockAge`, `ParseWorktreeList` and `Entry` from `internal/worktree` as the phase doc shows, mapping `Entry`'s fields to whatever `worktreeEntry` actually has. Do not rename or change any existing symbol. Run `go build ./...` to prove no call site broke.
> 2. Write `internal/wtjanitor/git_integration_test.go` FIRST, using a temp git repo helper (`git init`, `git -c user.email=t@t -c user.name=t commit`), covering the cases listed below. Run it and watch it fail.
> 3. Implement `git.go` and `liveness.go` as the phase doc gives them. Re-confirm the `sessions` status values with `sqlite3 ~/.swarmery/swarmery.db "SELECT DISTINCT status FROM sessions"`; if a status appeared that the doc's `('active','idle')` set does not cover, widen the set.
> 4. `cd tools/swarmery && go vet ./... && go test ./internal/wtjanitor/ ./internal/worktree/ -v`.
> 5. Commit explicit paths only: `git add tools/swarmery/internal/wtjanitor tools/swarmery/internal/worktree && git commit -m "feat(swarmery): real git and liveness adapters for the worktree janitor"`
>
> **Integration test cases (real temp repo, real git):**
> - `BlobInGit` returns true for a file whose exact content is committed at that path on a non-checked-out branch.
> - `BlobInGit` returns false when the file was modified after that commit (this is the case that sent the four real worktrees to salvage rather than deletion).
> - `BlobInGit` returns false for a path with no history at all.
> - `BlobInGit` returns false when the SAME content exists in git but at a DIFFERENT path.
> - `hasOwnCommits` is true for a branch with one commit not on `main`, false after that branch is merged into `main`, false for a branch pointing at `main`.
> - `dirty` lists an untracked file, a modified tracked file, and a path containing a space, and does NOT list a clean tracked file.
> - `Inspect` on a repo with the main checkout plus one added worktree returns two entries, exactly one with `IsMain: true`.
> - `Inspect` skips an entry whose directory was deleted from disk without `git worktree prune`.
> - `lockFresh` is true for an `index.lock` just created, false when its mtime is backdated past `worktree.StaleLockAge()`, false when absent.
> - `newestMTime` ignores `.git`: touching a file inside `.git` must not move the returned time.
>
> **Report back:** `go test -v` output, the commit sha, the actual `sessions` column/status values you used, and any deviation from the phase doc's code.

## Acceptance criteria

- [x] `internal/worktree` exports `StaleLockAge`, `ParseWorktreeList`, `Entry`; `go build ./...` clean and no existing call site changed.
- [x] `RepoGit.BlobInGit` passes all four blob cases, including same-content-different-path returning false.
- [x] `RepoGit.Inspect` returns exactly one `IsMain` entry and skips vanished directories.
- [x] `dirty` handles a path containing a space (proving `-z` parsing).
- [x] `lockFresh` and `newestMTime` pass their three/one cases respectively.
- [x] `ProcLiveness.Busy` compiles against the REAL `sessions` schema, verified by running the schema query — not assumed.
- [x] `go vet ./... && go test ./internal/wtjanitor/ ./internal/worktree/` green.
- [x] Committed on `feat/wtjanitor-git` with explicit paths.

## Completion Report

**Shipped** (commit `c90921b`, branch `feat/worktree-janitor`):

- `internal/worktree/export.go` — `Entry{Path, Branch}`, `ParseWorktreeList`, `StaleLockAge()`. Put in its OWN file rather than appended to the 760-line `worktree.go`: the acquire/release logic stays one readable unit, and a separate file is far less likely to conflict with the other sessions committing in this checkout.
- `internal/wtjanitor/git.go` — `RepoGit` with `BlobInGit`, `Inspect`, `dirty`, `hasOwnCommits`, plus `newestMTime` / `lockFresh` / `dirExists`.
- `internal/wtjanitor/liveness.go` — `ProcLiveness` over `procwatch.Provider` + the `sessions` table.
- `internal/wtjanitor/git_integration_test.go` — 10 tests on real temp repos.

**Two real bugs, both caught by the tests before any code could delete anything**

1. `rev-list --exclude` matches its pattern **relative to the ref space the following `--branches` walks**, so `--exclude=refs/heads/<branch>` excluded nothing. The branch then excluded itself via `--branches`, the count was always `0`, and `hasOwnCommits` always returned **false** — meaning a branch with unmerged work, `swarm/plan-147` included, would have been classified removable. Fixed to `--exclude=<branch>` and pinned by `TestHasOwnCommits`, which fails loudly on the old spelling. Verified by hand:
   `--exclude=refs/heads/feature → 0` vs `--exclude=feature → 1`.
2. `run()` trimmed every git output, including `status -z`. The first record starts with the status code's leading space (`" M path"`), so trimming shifted the field offset and truncated the first dirty path by one character (`tracked-dirty.md` → `racked-dirty.md`). Split into `run` / `runRaw`; `dirty` uses `runRaw`.

Neither is visible by reading the code — both needed a real repository.

**Verification**

```
go build ./...                                     # no call site broken by the export
go vet ./...                                       # clean
go test ./internal/wtjanitor/ ./internal/worktree/ # 21 + existing, all PASS
```

**Deviations**

- Exported symbols live in `internal/worktree/export.go`, not at the end of `worktree.go` (rationale above).
- `Entry` carries `Path` and `Branch` only: the underlying `worktreeEntry` has no `bare`/`detached` fields, exactly the case the phase doc told the executor to drop rather than invent.
- `newestMTime` needed one fix the doc did not anticipate: a linked worktree's `.git` is a **file**, not a directory, so the skip has to handle both or the walk would stat it as content.
- `sessions` re-verified 2026-08-05: `cwd` exists, statuses are `active | idle | completed | killed` — the doc's `('active','idle')` set stands, and the reasoning for widening rather than narrowing is now a comment on `nonTerminalStatuses`.

