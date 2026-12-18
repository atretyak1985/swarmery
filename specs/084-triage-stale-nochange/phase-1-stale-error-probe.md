# Phase 1 — Stale-error probe in friction triage

**Repo:** /Volumes/Work/swarmery (subtree `tools/swarmery`)
**Branch:** executor worktree branch, cherry-picked onto `feat/triage-stale-nochange-close`
**Depends on:** —
**Estimate:** M

## Objective

A fixable friction verdict must not become a fix card when the error's source is gone: an error in a removed worktree or ephemeral path, or one seen only on in-flight branches that no longer exist. Detect this deterministically in Go, keep the T1 recommendation, withhold the card, and record why.

## Design

New file `tools/swarmery/internal/api/triage_staleness.go`:

```go
// frictionStaleness is the deterministic "does this error still have a source?" probe.
type frictionStaleness struct {
    Stale   bool
    Reasons []string // human-readable, one per signal that fired, e.g.
                     // "path /…/.claude/worktrees/agent-x no longer exists (ephemeral worktree)"
                     // "all sample sessions ran on deleted non-default branches: swarm/plan-566, fix/x"
}

func (h *Handler) probeFrictionStaleness(g errGroup, projectID int64) frictionStaleness
```

- Repo root: `projects.path` for `projectID` (0 or missing → fail open, `Stale=false`). Default branch: `archmap.DefaultBranch(root)` ("" → skip the branch signal).
- **Path signal.** Extract absolute paths from `g.Example` (regex on `/`-rooted tokens, stop at quote, colon-space, whitespace; strip trailing `'",:`). For each path: if `os.Stat` succeeds, the group is live (return not stale). Else classify as *ephemeral-missing* when its cleaned form contains `/.claude/worktrees/` or `/worktrees/`, or is under `os.TempDir()` / `/private/var/folders/` / `/tmp/`, or is NOT under `root + "/"` (e.g. the sibling `/Volumes/Work/swarmery-wt/…`). A missing path inside the primary repo root (not a worktree container) is NOT ephemeral — do not fire. Path signal fires when ≥1 path was found and every found path is ephemeral-missing.
- **Transient-branch signal.** For each `g.Samples[i].SessionID` read `sessions.git_branch, sessions.cwd`. Fires when every sample has a non-empty branch ≠ default branch, and for each: `git -C root rev-parse --verify --quiet refs/heads/<branch>` fails OR its cwd does not exist. Any sample on the default branch, with an empty branch, or with a still-existing branch and existing cwd → does not fire. Use `exec.CommandContext` with a 5s timeout; any git error other than "ref missing" → fail open.
- `Stale = pathSignal || branchSignal`.

Edits to `tools/swarmery/internal/api/triage_friction.go`:

- `Prepare`: after the evidence block, call the probe for the item's project and append `staleness: stale — <reasons joined "; ">` or `staleness: live` to `it.Evidence`. Extend `frictionInstruction` with one sentence: "If staleness says stale, the error's source no longer exists — prefer noise unless the evidence shows the defect is still on the default branch."
- `Apply` `frictionFixable` branch: re-run the probe (Apply must not trust the judge or a cached Prepare). When stale: append `"\n\nDown-ranked — no fix card: " + reasons` to the `reason` passed into `fileTriageRec`, and leave the follow as `ClassPlain` / `track` even when `it.ProjectID != 0`. Not stale → today's behaviour exactly.

## Agent prompt (copy-paste)

```
Repo: /Volumes/Work/swarmery, Go module tools/swarmery. You run in an isolated git worktree; work only there. Commit immediately after each logical step (the worktree janitor deletes uncommitted worktrees), conventional commit messages, e.g. "feat(swarmery): triage down-ranks errors whose source is gone".

Read first:
- tools/swarmery/internal/api/triage_friction.go (Collect / Prepare / Apply — Apply's frictionFixable branch emits the fix-card follow)
- tools/swarmery/internal/api/errors.go (errGroup, errGroupSample)
- tools/swarmery/internal/api/triage_friction_test.go (test fixtures and helpers to reuse)
- tools/swarmery/internal/archmap/git.go DefaultBranch

Tasks:
1. Create tools/swarmery/internal/api/triage_staleness.go with probeFrictionStaleness exactly as specified in the Design section of /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/25/triage-stale-nochange/plan/phase-1-stale-error-probe.md (path signal + transient-branch signal, fail open on any probe error). (The design is reproduced here: absolute paths from errGroup.Example; a path that exists → live; missing paths count only when under /.claude/worktrees/, /worktrees/, temp dirs, or outside projects.path+"/"; branch signal fires when every sample session ran on a non-default branch whose ref is gone or whose cwd is gone.)
2. Wire it into Prepare (append a `staleness:` line to Evidence; one added sentence in frictionInstruction) and Apply's fixable branch (re-probe; when stale, keep the T1 rec, append "Down-ranked — no fix card: <reasons>" to its detail, and do NOT promote the follow to ClassCard).
3. Tests in tools/swarmery/internal/api/triage_staleness_test.go using a temp git repo (git init, commit on main, create+delete a branch) and the existing test DB helpers:
   a. example "fatal: cannot change to '<repo>/.claude/worktrees/agent-gone': No such file or directory" → stale, reason names the path.
   b. example citing a missing path under a sibling "<repo>-wt/x/…" dir → stale.
   c. example citing a path that exists → live.
   d. example citing a missing path inside the repo root (not a worktree dir) → live.
   e. all samples on a deleted non-default branch → stale; one sample on main → live.
   f. projectID 0 / unknown project → live (fail open).
   g. Apply fixable on a stale group with ProjectID != 0 → the follow is ClassPlain/"track" (no fix-card) and the filed recommendation's detail contains "Down-ranked"; on a live group → ClassCard/"fix-card" (unchanged behaviour).
4. Verify (from tools/swarmery): go build ./... ; go vet ./... ; go test ./internal/api -run 'Friction|Stale' -count=1 ; then go test ./internal/api -count=1 -timeout 30m. Re-run any failure alone before calling it a regression.

Do not push, do not open a PR, do not run make install. Do not touch files outside tools/swarmery/internal/api.
Report back: commits (sha + subject), files changed, the exact test output lines, deviations. List anything you could not confirm under Unverified:.
```

## Acceptance criteria

- [x] `probeFrictionStaleness` exists in `tools/swarmery/internal/api/triage_staleness.go` with both signals and fail-open behaviour.
- [x] `Prepare` appends a `staleness:` line to the judge evidence.
- [x] `Apply` fixable on a stale group files the T1 recommendation with a `Down-ranked — no fix card:` reason and emits no `fix-card` follow; a live group's behaviour is unchanged.
- [x] Tests a–g pass: `go test ./internal/api -run 'Friction|Stale' -count=1` → ok.
- [x] `go build ./... && go vet ./...` clean in `tools/swarmery`.

## Completion Report

**Shipped.** The deterministic staleness probe `probeFrictionStaleness` is in `tools/swarmery/internal/api/triage_staleness.go`.
- `Prepare` adds a `staleness:` line to the judge's evidence.
- `Apply`'s fixable branch re-probes. A stale group still files its T1 recommendation, with `Down-ranked — no fix card: <reasons>`, and its follow-up stays ClassPlain/`track`. A live group behaves exactly as before.
- Branch `feat/triage-stale-nochange-close`, PR https://github.com/atretyak1985/swarmery/pull/667 (not merged).

**Commits**
- `5e849ecc` feat: triage down-ranks errors whose source is gone
- `723b62ba` test: staleness probe + down-ranked Apply
- Review-fix loop 1:
  - `2e407282` fail open on URLs and non-worktree paths (R1-1, R1-2)
  - `a9d2747a` branch signal reads every session of the group (R1-3)
- Gate fix: `00452b99` git probe runs with `GIT_OPTIONAL_LOCKS=0`

**Final rules** (after review round 1 FAILed on over-reach)
- A path counts as stale only when it is missing, it sits in an ephemeral location (a `worktrees` segment, a `*-wt` container, or a temp dir), and its worktree root is gone too.
- A trailing `:N[:M]` is stripped from a path before checking it, and URLs are skipped.
- The branch signal uses every distinct session of the group (`errGroup.SessionIDs`, uncapped). It needs each one on a non-default, non-HEAD branch whose ref is deleted. The gone-cwd arm was removed.
- Any probe error counts as live.

**Real cases** (live DB recommendations 187, 186 and 184) all trace to stale. Round-2 review confirmed this, and tests cover the same shapes.

**Verification**
- `go test ./internal/api -run 'Friction|Stale'`: PASS. This includes `TestStalePathSignal`, `TestStalePathSignalFailsOpen`, `TestStaleBranchSignal`, `TestStaleApplyBranchSignalReadsEverySession` and `TestStaleApplyDownRanksFixable`.
- `make test`: exit 0, 120 packages ok, 0 FAIL.

**Deviations**
- Temp-dir checks are folded into the ephemeral-location rule.
- Truncated trailing tokens are not probed.
- Being outside the root alone no longer counts as ephemeral. This narrows the original design, as review R1-1 required.

**Deferred**
- Branch refs are resolved against `projects.path` only. A multi-repo project could misread a foreign live branch as deleted.
