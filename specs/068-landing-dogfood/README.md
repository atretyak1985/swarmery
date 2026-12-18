# Landing dogfood — prove Push + PR from the Review tab on this repo

**Started:** 2026-10-09 · **Status:** archived

Task-id: `2026-10-09-landing-dogfood` · Repo: `/Volumes/Work/swarmery` · Size: S

## Objective

Phase 9 of `2026-10-09-phase-landing-repo-provider` needs one real phase, run by the daemon itself, landed through the new Review tab (criterion 4). The landing plan's own phases ran in agent worktrees and have no `swarm/phase-<id>` run branch, so this two-phase plan supplies one. Phase 1 makes a doc-only change; the operator lands it from the Review tab (Push + open PR, Draft), merges the PR on GitHub, refreshes, and then runs Phase 2, which depends on Phase 1 and must start without a `deps-unmerged` refusal.

## Architecture (real paths)

- `tools/swarmery/docs/landing.md` — the operator guide shipped by PR #512. Phase 1 appends a `## Dogfood log` section with one dated line; Phase 2 appends a second line. Nothing else is touched.
- The landing lifecycle under test lives in `tools/swarmery/internal/api/phase_landing.go` (Review/land API), `internal/repoprovider/landpoll` (10-min poller + Refresh), and `internal/phaserun/base.go` (the `deps-unmerged` check that must pass after the merge).

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Dogfood log entry (doc-only) | `phase-1-dogfood-log.md` | — |
| 2 | Dependent entry after the merge | `phase-2-dependent-entry.md` | 1 |

**Critical path:** 1 → operator lands + merges → 2.

## Cross-cutting risks

- The daemon must be running the merged PR #512 binary (`make -C tools/swarmery install` after the merge), otherwise the Review tab has no landing buttons.
- The PR Phase 1 opens targets `main` and is a one-line doc change; merging it is safe. Do not merge it before `landing_state=pr_open` and a `pr_status` JSON were captured for the landing plan's Phase 9 Completion Report.

## Definition of Done

- Phase 1's run branch was pushed and a Draft PR opened from the Review tab; its URL shows on the phase card; Refresh fills `pr_status`.
- The PR was merged on GitHub; after Refresh (or the poller) the phase shows `merged`.
- Phase 2's Run started without `deps-unmerged` and its doc line is on its run branch.
- Both facts, with the PR URL and `pr_status` JSON, are pasted into Phase 9 of the landing plan.
