# Design — worktree janitor (swarmery)

**Task**: `2026-08-04-worktree-janitor` · **Repo**: `/Volumes/Work/swarmery` (`tools/swarmery`) · **Status**: design approved 2026-08-04

## Problem

Agent worktrees accumulate in a repository and nothing ever removes them. Observed in `/Volumes/Work/swarmery` on 2026-08-04:

```
.claude/worktrees/agent-a09a93e5f887c6503   branch worktree-agent-a09a93e5f887c6503   ahead=0 behind=12   1 dirty path
.claude/worktrees/agent-a13f3ca1a59e31a4f   branch worktree-agent-a13f3ca1a59e31a4f   ahead=0 behind=12   5 dirty paths
.claude/worktrees/agent-aa6c3149acff910ee   branch worktree-agent-aa6c3149acff910ee   ahead=0 behind=12   1 dirty path
.claude/worktrees/agent-ab557d83ddf378e59   branch worktree-agent-ab557d83ddf378e59   ahead=0 behind=12   1 dirty path
```

All four hold slices of the same `plugins/design-pack/` work, no commits of their own, no live process. Thirteen of their seventeen files are byte-identical to the version already committed on `swarm/plan-147`; the other four are *older* revisions that branch later superseded. So they are pure residue — but nothing in the system can tell that, and nothing is responsible for looking.

Two distinct producers create these, and only one is ours:

- **The Claude Code harness** creates `<repo>/.claude/worktrees/agent-<hex>` for `Agent(isolation: "worktree")`. It auto-removes a worktree that is *unchanged*; these had uncommitted files, so it deliberately kept them. It cannot know the work was already committed onto a different branch.
- **swarmery** creates `~/.swarmery/worktrees/<project>/<task>` (`internal/worktree`, `DefaultRoot = ".swarmery/worktrees"`, branches `swarm/<task-id>`). `Manager` already has `Remove`, `ReclaimEmptyBranch`, `DeleteBranch`, `Prune` and a stale-lock sweep, but they only run inside an `Acquire`/dispatch flow. A run that dies leaves its worktree behind until some *other* task happens to reclaim it.

Neither producer sweeps on a schedule, and no surface in the dashboard shows that residue exists.

## Decisions (locked with the user, 2026-08-04)

| # | Decision | Rationale |
|---|---|---|
| D1 | "No longer needed" = **the content is already in git**, proven by blob identity | The only signal that cannot silently destroy work. Time-based or status-based triggers can. |
| D2 | The **daemon does it silently**, no click required | The user's ask was "clean up automatically"; a dashboard button is not that. Visibility is served by a read-only panel + journal instead. |
| D3 | Scope covers **all four** kinds of residue: harness worktrees, swarmery's own worktrees, merged `swarm/*` branches, orphaned git metadata | One janitor, one discovery mechanism; splitting them would leave whichever half is unowned. |
| D4 | Content with **no copy in git is salvaged to a branch**, then the worktree is removed | Keeps the disk clean without the janitor ever being the reason something was lost. |

## Non-goals

- Touching the main checkout, any branch with unmerged commits, or anything on a remote. The janitor is local-only and additive-only except for worktrees it has proven redundant.
- Deciding whether work is *good*. `swarm/plan-147` has six unmerged commits; the janitor's only correct action is to leave it alone forever.
- Replacing `Manager.Acquire`'s own reclaim path. That stays as-is; the janitor is the out-of-band sweeper for what `Acquire` never gets asked about.
- Cleaning worktrees in repositories swarmery does not know (not in `projects`, or archived).

## Classification

Per worktree, evaluated in this order. The first rule that matches wins.

**Step 1 — vetoes (never act).**

1. It is the repository's main checkout.
2. A live process has its `cwd` inside it, or a non-terminal session row in the DB resolves to it.
3. The newest mtime among its files (tracked and untracked, excluding the `.git` link) is younger than `minIdle` (default 30 min) — an agent that merely paused must not be swept.
4. Its `.git/worktrees/<name>/index.lock` exists and is younger than `worktree.staleLockAge` (10 min): a git operation is in flight there. The janitor never deletes a lock itself; that stays `sweepStaleLocks`' job, with its existing age rule.

There is deliberately no repository-wide mutex between the janitor and `Manager.Acquire` — none exists today and inventing one would put a new lock on the dispatch hot path. Instead the janitor is best-effort and re-checks vetoes 2–4 immediately before it acts: if `Acquire` wins the race, `git worktree remove` fails, the failure is recorded, and the next pass 15 minutes later sees a live worktree and skips it.

**Step 2 — verdict.**

| Condition | Verdict | Action |
|---|---|---|
| the branch has commits reachable from no other ref | `keep-unmerged` | nothing; recorded so it shows in the panel |
| working tree clean, **or** every dirty/untracked path's blob already exists in git at that same path | `redundant` | `git worktree remove --force`, then delete the branch if it has no unmerged commits |
| any dirty/untracked path whose content is not in git | `salvaged` | commit everything to `salvage/<worktree-name>-<YYYYMMDD>`, then remove as above |

**Blob-identity check.** For a dirty path `p`: `git rev-list --all -- p` gives the commits that ever touched it; for each, compare `git rev-parse <commit>:p` against `git hash-object p` (no `-w`, nothing is written). First match ⇒ that path is already in git. Bounded by the number of commits touching that one path, which is small in practice; the whole check short-circuits on the first miss because a single unmatched path already forces the `salvaged` verdict.

This is exactly the manual check that classified the four worktrees above. Note the useful asymmetry it produces: the four files that were *older* than `swarm/plan-147`'s version do **not** match, so those worktrees land in `salvaged`, not `redundant`. Anything uncertain gains a branch instead of losing bytes.

**Salvage mechanics.** Build a tree from the worktree's index+working tree and commit it with `git commit-tree` on top of that worktree's own `HEAD`, then point `refs/heads/salvage/<name>-<date>` at the result. No checkout switch, no index mutation in the primary worktree — parallel sessions in the same repository see nothing. Commit message records the origin path, the original branch, and the sweep timestamp. If the salvage commit fails for any reason, the verdict degrades to `keep-unmerged` and the worktree is left untouched: removal is only ever reached through a *successful* salvage.

**Branches without a worktree.** After the worktree pass, local `swarm/*` and `worktree-agent-*` branches whose commits are all reachable from another ref (`ahead == 0`) and which no worktree checks out are deleted. `swarm/plan-147` fails this test on its first commit.

**Orphan metadata.** Finish with `git worktree prune` and the existing `sweepStaleLocks` (`.git/worktrees/*/index.lock` older than the stale threshold).

## Architecture

New package `internal/wtjanitor`, following the `dispatch`/`provision`/`routines` idioms already in the tree: every side-effecting boundary is an interface, plus a `now func() time.Time` clock seam and a `Go func(func())` async seam, so tests are deterministic and spawn nothing.

```
Service
  ├── Git       interface — worktree list / status / rev-list / hash-object / commit-tree / remove / branch -d / prune
  ├── Liveness  interface — "is any process cwd'd here", "is a live session bound to this path"
  ├── Store     — projects to scan; worktree_sweeps rows
  └── now, Go   — seams
```

Git plumbing is **not** re-implemented: `internal/worktree` already owns `parseWorktreeList`, `Remove`, `DeleteBranch`, `Prune`, `sweepStaleLocks`, `guardRepoRoot`, `isSubpath`. Those get exported (or lifted into a small shared `internal/worktree/git` surface) and reused. Two copies of git plumbing is how they drift apart.

**Discovery is one mechanism for both roots.** Do not walk directories. For each non-archived project path, run `git worktree list --porcelain`. Harness worktrees under `<repo>/.claude/worktrees/` and swarmery's own under `~/.swarmery/worktrees/` are both registered in the same `.git`, so one query finds both — and also finds entries whose directory is already gone.

**Schedule.** A 15-minute ticker beside the retention pass, plus one sweep at startup after `HealStale`. Single-flight within the janitor itself (one sweep at a time, never two passes over one repository). `SWARMERY_WTJANITOR=0` is the kill-switch, mirroring `SWARMERY_ROUTINES=0`.

**Persistence.** New table `worktree_sweeps(id, ts, project_id, path, branch, verdict, salvage_branch, files, bytes)`, retained 30 days by the existing prune pass. It is the audit trail *and* the data source for the UI.

**Surface.** `GET /api/worktrees` returns the current inventory (from a live `worktree list`) joined with recent sweep rows; read-only, no write endpoints. The dashboard renders a "Worktrees" panel showing removed / salvaged / kept-live, so "silent" never means "invisible". No new WS message type — the panel fetches on open, like the Routines runs list.

**CLI.** `swarmery worktrees clean [--dry-run] [--repo <path>]` calls the same `Service.Sweep`. `--dry-run` prints verdicts and touches nothing, which is also how a human audits the rules.

## Configuration

There is no YAML config in `tools/swarmery` — every subsystem is configured by `SWARMERY_*` env vars over package constants (`internal/dispatch/config.go` → `ConfigFromEnv`, `internal/routines/config.go` → `Enabled`). The janitor follows that exactly:

| Constant | Default | Env override |
|---|---|---|
| `TickInterval` | 15m | `SWARMERY_WTJANITOR_INTERVAL_MIN` |
| `MinIdle` | 30m | `SWARMERY_WTJANITOR_MIN_IDLE_MIN` |
| `RetentionDays` | 30 | `SWARMERY_WTJANITOR_RETENTION_DAYS` |
| `Enabled` | true | `SWARMERY_WTJANITOR=0\|false\|off` |

`ConfigFromEnv` mirrors `dispatch.ConfigFromEnv`: an unset or non-positive value keeps the constant.

## Testing

Against a real temporary git repository (the pattern `internal/worktree/integration_test.go` already establishes), one test per rule:

- branch with unmerged commits → untouched, verdict `keep-unmerged` (the `swarm/plan-147` case)
- clean worktree → removed, branch deleted
- dirty but every blob already in git → removed (the four-worktrees case)
- dirty with content absent from git → `salvage/*` branch exists and contains the files, directory gone
- salvage commit fails → worktree still present, verdict degraded, nothing removed
- live process cwd'd inside → skipped
- mtime younger than `minIdle` → skipped
- main checkout → never touched, under every combination of the above
- branch pass: `ahead == 0` branch deleted, branch with own commits kept
- second sweep over an already-swept repository is a no-op (idempotence)

Unit tests for the classifier itself run against the `Git` stub with no filesystem at all.

## Risks

| Risk | Mitigation |
|---|---|
| Deleting work that exists nowhere else | Blob-identity proof + salvage-before-remove + the four vetoes. Removal is unreachable except via `redundant` or a *successful* salvage. |
| Racing a live agent | Liveness veto, `minIdle` floor, the fresh-`index.lock` veto, and a re-check of all four immediately before acting; a lost race fails the `git worktree remove` harmlessly. |
| `salvage/*` branches themselves accumulating | They are ordinary branches with commits reachable from nothing else, so the branch pass will never delete them — by design. Retention is a follow-up decision, deliberately out of scope; the panel makes them visible. |
| Git plumbing drift between janitor and `worktree.Manager` | Reuse, don't re-implement; that is a design constraint, not a preference. |

## Definition of Done

- The four worktrees in `/Volumes/Work/swarmery` are gone, their unique content preserved on `salvage/*` branches, and `swarm/plan-147` is untouched.
- `go vet ./... && go test ./...` green, coverage floor (70%, gated in `swarmery-ci.yml`) held.
- `swarmery worktrees clean --dry-run` prints a verdict per worktree and changes nothing.
- The dashboard Worktrees panel lists the sweep history.
- A second sweep immediately after the first reports zero actions.
