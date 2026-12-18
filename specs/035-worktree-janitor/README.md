# Worktree janitor — implementation plan

**Started:** 2026-08-04 · **Status:** archived

> **For agentic workers:** each phase doc is self-contained. Execute phases in the order the sequencing table gives, tick a phase's acceptance criteria as you satisfy them, and fill that doc's `## Completion Report` when the last box is ticked — the swarmery dashboard renders that section as the phase Summary.

**Task-id**: `2026-08-04-worktree-janitor` · **Spec**: [`design.md`](design.md) · **Repo**: `/Volumes/Work/swarmery` (module `tools/swarmery`)

## Objective

Agent worktrees accumulate in a repository and nothing removes them. Build a daemon-side janitor that proves a worktree is redundant by **blob identity**, salvages anything absent from git onto a `salvage/*` branch, and only then removes it — covering harness worktrees (`<repo>/.claude/worktrees/agent-*`), swarmery's own (`~/.swarmery/worktrees/**`), merged local `swarm/*` branches, and orphaned git metadata.

The concrete residue this must clear, measured 2026-08-04 in `/Volumes/Work/swarmery`: four `.claude/worktrees/agent-*` with zero commits of their own, holding slices of `plugins/design-pack/` already committed on `swarm/plan-147` — while `swarm/plan-147` itself (six unmerged commits) must remain untouched forever.

## Architecture decisions

1. **One discovery mechanism, not two.** `git -C <repo> worktree list --porcelain` finds harness worktrees and swarmery's own alike, because both are registered in the same `.git`. No directory walking, and entries whose directory already vanished are found for free. Project paths come from the `projects` table (`archived = 0`).

2. **Git plumbing is reused, never re-implemented.** `tools/swarmery/internal/worktree/worktree.go` already owns `parseWorktreeList` (`worktree.go:723`), `Remove` (`:363`), `DeleteBranch` (`:600`), `Prune` (`:616`), `sweepStaleLocks` (`:626`), `guardRepoRoot` (`:650`), `isSubpath` (`:691`). Phase 2 exports the subset the janitor needs rather than copying it; two copies of git plumbing is how they drift apart.

3. **Interfaces at every side-effecting boundary**, matching `internal/dispatch` and `internal/routines`: a `Git` seam and a `Liveness` seam, plus `now func() time.Time` and `Go func(func())`. The classifier is then a pure function testable with no filesystem at all.

4. **Env config over constants**, no YAML — `tools/swarmery` has none. `wtjanitor.ConfigFromEnv` mirrors `internal/dispatch/config.go:59`; the kill-switch `SWARMERY_WTJANITOR=0` mirrors `routines.Enabled()` (`internal/routines/config.go:32`).

5. **Removal is unreachable except through proof.** Either every dirty path's blob is already in git at that same path, or a `salvage/*` commit succeeded. A failed salvage degrades the verdict and leaves the worktree alone.

6. **No new WS message type.** The dashboard panel fetches `GET /api/worktrees` on open, like the Routines runs list. The WS bus stays frozen.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|---|---|---|
| 1 | Classifier + seams (pure logic) | `phase-1-classifier.md` | — |
| 2 | Real git adapter over `internal/worktree` | `phase-2-git-adapter.md` | 1 |
| 3 | Service, salvage, migration, sweep journal | `phase-3-service-persistence.md` | 2 |
| 4 | Daemon ticker, env config, `swarmery worktrees` CLI | `phase-4-daemon-cli.md` | 3 |
| 5 | `GET /api/worktrees` + dashboard panel | `phase-5-api-ui.md` | 3 |

**Critical path**: 1 → 2 → 3 → 4. Phase 5 needs only phase 3's table and DTOs, so it can run in parallel with phase 4.

## Cross-cutting risks

| Risk | Mitigation |
|---|---|
| Deleting work that exists nowhere else | Blob-identity proof, salvage-before-remove, four vetoes (main checkout · live process · `MinIdle` · fresh `index.lock`). Phase 1 tests each veto independently; phase 3 tests that a failed salvage aborts removal. |
| Racing a live `Acquire` from dispatch/verify | No new lock on the dispatch hot path. Vetoes are re-checked immediately before acting; a lost race makes `git worktree remove` fail harmlessly and the next tick sees a live worktree. |
| Coverage gate | `swarmery-ci.yml` enforces 70% Go coverage excluding `cmd/swarmery`, `web`, `internal/docsfs`. `internal/wtjanitor` is inside the gate, so phases 1–3 carry the test weight; phase 4's daemon wiring lives in `cmd/` (excluded) with the logic it calls already covered. |
| `salvage/*` branches accumulating | They hold commits reachable from nothing else, so the branch pass will never delete them — by design. Retention for them is explicitly out of scope; the phase-5 panel makes them visible. |
| Other sessions committing in this checkout mid-task | Stage explicit paths on every commit; never `git add -A`. |

## Definition of Done

- [x] The four `.claude/worktrees/agent-*` in `/Volumes/Work/swarmery` are gone, their unique content preserved on `salvage/*` branches, and `swarm/plan-147` is untouched (verified by `git log --oneline main..swarm/plan-147` still showing six commits).
- [x] `go vet ./... && go test ./...` green; coverage floor held.
- [x] `swarmery worktrees clean --dry-run` prints one verdict per worktree and changes nothing.
- [x] The dashboard Worktrees panel lists the sweep history.
- [x] A second sweep immediately after the first reports zero actions.

## Outcome (2026-08-05)

All five phases shipped on `feat/worktree-janitor` (`8794f83`, `c90921b`, `650a643`, `fa8c53b`, `f4b768c`, `04f5f40`). Every DoD item verified against the running daemon, not a fixture:

| Check | Result |
|---|---|
| four `.claude/worktrees/agent-*` gone | ✅ `git worktree list` shows the main checkout only |
| unique content preserved | ✅ `salvage/agent-a13f3ca1a59e31a4f-20260804` holds 7 files / +339 lines, incl. the `overlays/_schema/project.schema.json` that forced the salvage |
| `swarm/plan-147` untouched | ✅ still 6 unmerged commits |
| residual branches | ✅ all four `worktree-agent-*` deleted, `salvage/*` kept |
| `go vet ./... && go test ./...` | ✅ 57 packages, 0 failures; `internal/wtjanitor` 77.8% statements (gate 70%) |
| dry-run changes nothing | ✅ identical `git worktree list` before/after, no `salvage/*` created |
| dashboard panel | ✅ Settings → worktrees lists live checkouts + decision history |
| second sweep is a no-op | ✅ `inspected 1, removed 0, salvaged 0` |

**Five defects the tests and the live run caught** — none of which were visible by reading the code:

1. `rev-list --exclude` matches relative to the ref space `--branches` walks, so `--exclude=refs/heads/<b>` excluded nothing and `hasOwnCommits` was **always false** — every branch, `swarm/plan-147` included, would have looked safe to delete. (phase 2)
2. Trimming `status -z` output ate the leading space of the first record and truncated the first dirty path's name. (phase 2)
3. `prune.Run` returns early when no sessions expire, so the journal would only ever be trimmed on days that also had expiring sessions. (phase 3)
4. `RealRemover` routed branch deletion through `worktree.Manager`, whose guard owns `swarm/` only: the directory was removed, the guard then failed, and the branch survived with the journal claiming nothing happened. (phase 5)
5. The inventory endpoint called `Inspect` per project — a full file walk of a 2.4G checkout on every page load — hanging past 120s. Split `List` from `Inspect`: **120s+ → 0.22s**. (phase 5)

**Deviation from the plan's shape**: executed sequentially in one session, so all five phases are commits on ONE branch (`feat/worktree-janitor`) rather than the five chained branches the docs specify for isolated executors. Same content, one PR.
