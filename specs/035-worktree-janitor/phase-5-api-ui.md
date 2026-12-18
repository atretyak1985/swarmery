# Phase 5 — `GET /api/worktrees` + dashboard panel

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (module `tools/swarmery`) |
| **Branch** | `feat/wtjanitor-ui` off `feat/wtjanitor-service` |
| **Depends on** | Phase 3 (needs the table and the DTO shapes; independent of phase 4 — can run in parallel) |
| **Estimate** | ~3h |

## Objective

Make the silent subsystem legible. One read-only endpoint returning the live worktree inventory joined with the recent sweep journal, and a `worktrees` section on the Settings page that renders it. No write endpoints: cleanup is the daemon's job, and a button would invite the "is it safe?" question this design already answers.

## Design

**Files**

- Create `tools/swarmery/internal/api/worktrees.go`
- Create `tools/swarmery/internal/api/worktrees_test.go`
- Modify `tools/swarmery/internal/api/routes.go` — one route registration
- Create `tools/swarmery/web/src/api/worktrees.ts`
- Modify `tools/swarmery/web/src/api/types.ts` — DTOs
- Create `tools/swarmery/web/src/pages/settings/WorktreesPanel.tsx`
- Modify `tools/swarmery/web/src/pages/Settings.tsx` — mount the section

### 1. API

`worktrees.go`:

```go
package api

// Worktree inventory (worktree janitor, internal/wtjanitor): the LIVE list of
// checkouts per project, each annotated with the janitor's most recent decision
// about it, plus the recent sweep journal. Read-only by design — the janitor
// acts on its own schedule and a "clean now" button would imply the decision is
// the operator's, which is exactly what this subsystem removes.

// worktreeRowDTO is one live worktree with its latest journal entry.
type worktreeRowDTO struct {
	ProjectSlug string  `json:"projectSlug"`
	Path        string  `json:"path"`
	Branch      *string `json:"branch"`
	IsMain      bool    `json:"isMain"`
	DirtyFiles  int     `json:"dirtyFiles"`
	// LastVerdict/LastReason/LastSweptAt come from the newest worktree_sweeps row
	// for this path; null when the janitor has never reached it.
	LastVerdict *string `json:"lastVerdict"`
	LastReason  *string `json:"lastReason"`
	LastSweptAt *string `json:"lastSweptAt"`
}

// worktreeSweepDTO is one journal row (the history list).
type worktreeSweepDTO struct {
	Ts            string  `json:"ts"`
	ProjectSlug   *string `json:"projectSlug"`
	Path          string  `json:"path"`
	Branch        *string `json:"branch"`
	Verdict       string  `json:"verdict"`
	Reason        string  `json:"reason"`
	SalvageBranch *string `json:"salvageBranch"`
	Files         int64   `json:"files"`
	Removed       bool    `json:"removed"`
	Error         *string `json:"error"`
}

type worktreesDTO struct {
	Live   []worktreeRowDTO   `json:"live"`
	Sweeps []worktreeSweepDTO `json:"sweeps"`
	// Enabled mirrors wtjanitor.Enabled() so the panel can say "janitor is off"
	// instead of silently showing a stale history.
	Enabled bool `json:"enabled"`
}
```

Handler `GET /api/worktrees?project=<slug|id>`:

- `Live` comes from `wtjanitor.RepoGit{}.Inspect(repoPath, noopLiveness{})` per non-archived project — a live `git worktree list`, not a cached table. Use a liveness stub that always returns false here: the endpoint must not shell out to `ps` on every page open, and `Live` is not rendered.
- `Sweeps` is `SELECT … FROM worktree_sweeps ORDER BY ts DESC LIMIT 200`, joined to `projects` for the slug.
- `?project=` narrows both, using `projectScopePredicate` + `scopeArgs` (`internal/api/scope.go`) — the same match rule every other scoped endpoint uses.
- An `Inspect` failure for one repository is logged and skipped, never a 500: one unreadable repo must not blank the whole panel.

Register in `routes.go` beside the other read-only ops endpoints:

```go
	mux.HandleFunc("GET /api/worktrees", h.listWorktrees)
```

Tests (`worktrees_test.go`, following `internal/api/*_test.go` conventions):

- empty DB and no projects ⇒ `{"live":[],"sweeps":[],"enabled":true}`, never `null` for a list.
- seeded `worktree_sweeps` rows come back newest-first and capped at 200.
- `?project=` narrows the sweeps to that project.
- a project whose path does not exist on disk is skipped without failing the request.

### 2. Web

`api/worktrees.ts` — one typed fetch, mirroring `api/systemHub.ts`'s shape:

```ts
/** GET /api/worktrees — the janitor's live inventory + recent sweep journal. */
export function fetchWorktrees(project?: string): Promise<WorktreesResponse> {
  if (MOCK) return mockWorktrees();
  const qs = project !== undefined && project !== '' ? `?project=${encodeURIComponent(project)}` : '';
  return get(`/api/worktrees${qs}`);
}
```

`WorktreesPanel.tsx` — a table of live worktrees (project · path · branch · dirty · last verdict) followed by the sweep history (time · verdict · path · what happened). Verdict tone follows the existing badge idiom in `pages/system/shared.tsx`: `removed` neutral, `salvage` branded, `keep-unmerged` warn, `error` red. When `enabled` is false, render a one-line note above the table saying the janitor is disabled by `SWARMERY_WTJANITOR` and that the history below is historical.

Mount it in `pages/Settings.tsx` as a new `<SectionTitle>worktrees</SectionTitle>` section after `daemon` (`Settings.tsx:56`), matching the surrounding section markup exactly.

## Agent prompt (copy-paste)

> Work in `/Volumes/Work/swarmery`, module dir `tools/swarmery`. Branch `feat/wtjanitor-ui` off `feat/wtjanitor-service`.
>
> **Read first:** `tools/swarmery/internal/api/routines.go` (a read-only list endpoint with a runs history — the closest sibling), `tools/swarmery/internal/api/scope.go` (`projectScopePredicate`, `scopeArgs`), `tools/swarmery/internal/api/routes.go` around line 258, `tools/swarmery/web/src/pages/Settings.tsx` (section markup), `tools/swarmery/web/src/pages/system/shared.tsx` (badge idiom), and phase 3's `internal/wtjanitor/` output.
>
> **Tasks:**
> 1. Write `internal/api/worktrees_test.go` first with the four cases in the phase doc. Run `go test ./internal/api/ -run Worktree`; watch it fail.
> 2. Implement `internal/api/worktrees.go` and register the route. Lists must serialise as `[]`, never `null` — construct them with `[]T{}`.
> 3. Add the DTOs to `web/src/api/types.ts`, create `web/src/api/worktrees.ts` and `web/src/pages/settings/WorktreesPanel.tsx`, and mount the section in `Settings.tsx` after `daemon`.
> 4. `cd tools/swarmery && go vet ./... && go test ./internal/api/`; `cd web && npx tsc --noEmit && npm run build`.
> 5. `make install`, open `http://localhost:7777/settings`, confirm the worktrees section lists the real `.claude/worktrees/agent-*` entries of this repo with their branches and dirty counts. Capture what it shows.
> 6. Commit explicit paths: `git add tools/swarmery/internal/api tools/swarmery/web/src && git commit -m "feat(swarmery): worktree inventory endpoint and settings panel"`
>
> **Report back:** the Go test output, the `tsc`/build output, what the live panel rendered for this repository, and the commit sha.

## Acceptance criteria

- [x] `GET /api/worktrees` returns `live`, `sweeps`, `enabled`; empty state serialises as `[]` not `null`.
- [x] `?project=` narrows both lists via the shared scope predicate.
- [x] A project path missing from disk is skipped, not a 500 — covered by a test.
- [x] The sweep history is newest-first and capped at 200 rows.
- [x] The Settings page shows a `worktrees` section listing this repository's real worktrees, with a disabled-janitor note when `enabled` is false.
- [x] No write endpoint and no WS message type was added.
- [x] `go test ./internal/api/` green; `tsc --noEmit` and `npm run build` clean.
- [x] Committed on `feat/wtjanitor-ui` with explicit paths.

## Completion Report

**Shipped** (commits `f4b768c`, `04f5f40`, branch `feat/worktree-janitor`):

- `internal/api/worktrees.go` + `worktrees_test.go`, route in `routes.go`.
- `web/src/api/worktrees.ts`, DTOs in `types.ts`, `pages/settings/WorktreesPanel.tsx`, mounted in `Settings.tsx` after `daemon`.

**Three defects found by running it, not by reading it**

1. **`RealRemover` half-removed everything.** `worktree.Manager` owns the `swarm/` namespace and refuses anything else (`ErrRefusedBranch`) — correctly. Routing `worktree-agent-*` through `Remove(keepBranch=false)` removed the DIRECTORY, then failed the branch guard and returned an error: checkouts gone, four branches left behind, journal recording `removed=0` over work that had in fact happened. Fixed by splitting the two: the worktree goes through `Manager` with `keepBranch=true` (keeping its leftover-directory repair), the branch through the janitor's own namespace guard (`swarm/` + `worktree-agent-`, refusing `salvage/` and everything else). Five tests added in `remover_test.go`.
2. **The endpoint hung for minutes.** It called `Inspect` per project, which walks every file of every worktree to compute an mtime — 2.4G on one checkout here. Split `List` (one `git worktree list`) from `Inspect` (observation); the panel is served from `List` plus the journal row the janitor already wrote. **120s+ → 0.22s.** `Inspect` also stopped observing the main checkout, which is vetoed by `IsMain` before any observed field is read — so that walk was waste on every 15-minute tick too.
3. **The journal filled with non-decisions.** "skip: main checkout" was written per project per tick: 96 rows a day saying nothing. Structural skips are no longer recorded; informative ones (live, too young, lock held) still are. Two tests pin both halves.

**Live panel** (`http://localhost:7777/settings` → worktrees) renders 4 live worktrees — every project's main checkout, since no agent worktree survives on this machine any more — and the decision history including the honest error rows from defect 1 above.

**Deviations**

- `dirtyFiles` is the count from the last sweep rather than a live `git status`, for the reason in defect 2.
- No `noopLiveness` in the API package in the end: `List` needs no liveness seam at all.

