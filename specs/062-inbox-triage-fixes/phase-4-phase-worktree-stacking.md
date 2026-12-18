# Phase 4 — Phase worktree stacking and the blocked re-run guard

Status: Done
**Repo:** /Volumes/Work/swarmery · **Branch:** the run branch the daemon mints off `main` after phase 3 is merged (manual run: `feat/inbox-triage-4-worktree-stacking`) · **Depends on:** 3 · **Estimate:** 1.5–2 days
**Covers:** SC-11, SC-12, SC-13

## Goal

A phase starts on a tree that contains its dependencies' work, or is told
exactly which branches to merge first; and a blocked phase is not re-run while
nothing about its situation changed.

## Files to Create / Files to Modify

- Modify `tools/swarmery/internal/worktree/worktree.go` + tests — `AcquireAt`, `ReclaimEmptyBranchAt`.
- Create `tools/swarmery/internal/phaserun/base.go` + `base_test.go` — base resolution; `blocked.go` + test — the fingerprint.
- Modify `tools/swarmery/internal/phaserun/service.go` (`Start`, lines 477–670; `stamp`, line 1197), `prompt.go`.
- Create `tools/swarmery/internal/store/migrations/NNNN_phase_blocked_fingerprint.sql` (next free number).
- Modify `tools/swarmery/internal/wsingest/epics.go` — carry the new column where `run_effort` is carried (lines 1463 and 1538).
- Modify `tools/swarmery/internal/api/phaserun.go` (`runPhase`, line 120) — two new refusals, `force`.
- Modify the web caller that renders `deps-unmet` refusals so the two new ones read as clearly.

## Implementation Details

**Why.** `worktree.Acquire` pins every worktree to `resolveStartPoint`
(worktree.go:196, :380) — the repo's current branch tip — while `depSatisfied`
(phaserun/service.go:1443) accepts ticked criteria. Blocked reasons on
2026-09-27: "contracts exist only on the unmerged `swarm/phase-26498`", "this
worktree is based on a commit from before PR #108".

**Worktree API.** `AcquireAt(repoRoot, projectSlug, taskID, startRef string)`;
`Acquire` becomes `AcquireAt(…, "")` so dispatch and planrun behave as before.
A non-empty `startRef` is resolved to a SHA in `repoRoot` and passed to
`git worktree add -b`. On warm reuse (branch-matched worktree) `StartPoint` is
`git merge-base <branch> <startRef>`, not the freshly resolved tip.
`ReclaimEmptyBranchAt(repoRoot, branch, baseRef)` counts `baseRef..branch`;
without it a stacked branch with no commits of its own reads as "N commits
ahead of main" and `Start` refuses with `BranchDirtyError`. `Start` passes the
phase's recorded `run_start_point` when one exists.

**Base resolution** (`phaserun/base.go`), run after `unmetDeps` and before the
slot:

1. `baseTip` = the repo's current branch tip (today's start point).
2. For each direct dependency with a non-empty `run_branch` that still exists:
   it is **merged** when it is an ancestor of `baseTip`
   (`git merge-base --is-ancestor`), or when merging it into `baseTip` would
   change nothing (`git merge-tree --write-tree baseTip dep` yields
   `baseTip`'s tree — this catches a squash merge; needs git ≥ 2.38, fall back
   to the ancestor test alone on older git). A missing branch counts as merged.
3. Unmerged set empty → `startRef = ""`.
4. Exactly one tip `T` in the set of which every other member is an ancestor →
   `startRef = T`.
5. Otherwise → `*DepsUnmergedError{Branches, Base}`; API 409
   `{"error":"deps-unmerged","branches":[…],"base":"<branch>"}`.

`run_start_point` already records `acq.StartPoint` (migration 0057), so the
verifier's `base...HEAD` diff shows only this phase's commits. When stacked, the
run prompt (`prompt.go`) states: "This worktree is stacked on `<branch>`; its
commits are not yours. Open your PR against that branch, or rebase onto the
default branch once it merges."

**Blocked re-run guard.** New column `epic_phases.run_blocked_fingerprint TEXT`.
`stamp` writes it when `state == "blocked"`, clears it otherwise. Fingerprint =
sha256 of: the `startRef`/`baseTip` SHA the next run would use; `checkboxes_done`;
the doc body with its `## Forecast` and `## Completion Report` sections removed
(a blocked run rewrites both, so hashing them would defeat the guard); the
sorted tips of the dependency run branches. `Start`, when `run_state ==
'blocked'` and the stored fingerprint equals the current one and the block is
younger than `SWARMERY_BLOCKED_RERUN_COOLDOWN` (default `24h`, `0` disables) and
the request did not set `force` → `*BlockedUnchangedError{Reason, Since}`; API
409 `{"error":"blocked-unchanged","reason","since","retryAfter"}`. `runPhase`
accepts `{"force": true}` in the body. The rescan that re-mints `epic_phases`
rows must carry the column.

## Copy-paste Agent Prompt

```
You are executing phase 4 of the plan "inbox-triage-fixes" in the swarmery repo
(control plane: tools/swarmery, Go + React). Phase 3 must be on your base:
`grep -n "func CheckAccount" tools/swarmery/internal/runcore/breaker.go` must
hit; if not, stop and report a stale base.

Read first: internal/worktree/worktree.go (Acquire, resolveStartPoint,
ReclaimEmptyBranch, reclaimBase, the invariants at the top) and its tests;
internal/phaserun/service.go:477-700, :1197-1250, :1413-1500; prompt.go;
internal/runcore/worktrees.go; internal/phasediag (baseBranch);
internal/wsingest/epics.go around 1463 and 1538; internal/api/phaserun.go.

Safety: tests use temp git repos only. Never run git write commands in
/Volumes/Work/swarmery or any real checkout; never delete a branch outside a
temp repo. ~/.swarmery/swarmery.db is READ-ONLY.

Tasks
1. worktree: AcquireAt + ReclaimEmptyBranchAt, Acquire/ReclaimEmptyBranch kept
   as thin wrappers. Tests in temp repos: explicit start ref, warm reuse
   start point, a stacked empty branch is reclaimable.
2. phaserun/base.go: the five-step resolution. Tests in temp repos: no deps;
   one unmerged dep; a linear chain of two (the later tip wins); two divergent
   deps (DepsUnmergedError names both); a merged dep (ancestor); a
   squash-merged dep (merge-tree no-op); a dep whose branch was deleted.
3. Start: call the resolution, pass startRef to AcquireAt, use
   ReclaimEmptyBranchAt with the recorded run_start_point, keep stamping
   run_start_point from acq.StartPoint. Prompt sentence when stacked.
4. Migration (next free number) + fingerprint in stamp + the guard in Start +
   `force` through the API + the carry in wsingest/epics.go.
5. API refusals for deps-unmerged and blocked-unchanged; make the web caller
   show both messages (find how `deps-unmet` is rendered and mirror it).
6. Tests: TestStartStacksOnDependency (the worktree contains the dep's commit;
   run_start_point == dep tip), TestStartRefusesDivergentDeps,
   TestVerifyDiffExcludesDependencyCommits, TestBlockedUnchangedRefused,
   TestBlockedChangedAdmitted (one case each: a tick, a doc edit outside the
   report, a moved base), TestBlockedForceAdmitted, TestBlockedCooldownLapses,
   TestFingerprintIgnoresReportAndForecast, TestRescanCarriesFingerprint.

Verify (from <root>/tools/swarmery)
  go vet ./...
  go test ./internal/worktree/... ./internal/phaserun/... ./internal/wsingest/... ./internal/api/... ./internal/store/...
  make build
  (cd web && npm run build)   only if web/src changed

TICK CONTRACT — the platform renders this doc live. At phase start flip
`Status:` to `In progress`. Before your first code edit add a `kind: posterior`
yaml block beside the prior in `## Forecast`. The moment a task's verification
passes, edit THIS phase doc by the path your execution contract gave you (never
an absolute path outside your root) and flip each criterion it satisfies
`- [ ]` → `- [x]`, one edit per task, never batched, never for an unmet
criterion. When the last box is ticked fill `## Completion Report` (≤ 50 lines):
what shipped, commits, verification output, deviations, then **Blocked calls**,
**Delegation cost**, **What would have made this cheaper** (one sentence) — each
written out even when "none".

Report back: commits, the migration number you took, the git version you
tested merge-tree against, test output. Do not push, open a PR or merge unless
your run contract says so.
```

## Dependencies

Phase 3 merged into the base: both phases edit `phaserun.Start` admission and
both add a migration, so they are sequenced rather than parallel.

## Acceptance Criteria

- [x] **4.1** `go test ./internal/worktree -run 'TestAcquireAt|TestReclaimEmptyBranchAt'` passes, and the existing `Acquire` tests pass unchanged.
- [x] **4.2** `go test ./internal/phaserun -run 'TestResolveBase'` passes for all seven cases listed in task 2.
- [x] **4.3** `go test ./internal/phaserun -run 'TestStartStacksOnDependency|TestVerifyDiffExcludesDependencyCommits'` passes.
- [x] **4.4** `go test ./internal/phaserun -run TestStartRefusesDivergentDeps` passes and `go test ./internal/api -run TestRunPhaseDepsUnmerged` returns 409 with both branch names.
- [x] **4.5** `go test ./internal/phaserun -run 'TestBlockedUnchangedRefused|TestBlockedChangedAdmitted|TestBlockedForceAdmitted|TestBlockedCooldownLapses|TestFingerprintIgnoresReportAndForecast'` passes.
- [x] **4.6** `go test ./internal/wsingest -run TestRescanCarriesFingerprint` passes.
- [x] **4.7** `go vet ./...` and `make build` succeed; the gated coverage stays ≥ 70%.

## Notes

- `planrun` (whole-plan runs on `swarm/plan-<id>`) runs every phase in one
  worktree and is not changed here.
- A date-gated phase (for example one with an `Earliest:` line) stays refused
  inside the cooldown; the 24 h lapse is what lets a daily routine retry it.
- Cross-plan dependencies ("ADD-P4 is not merged") are not modelled in
  `depends_on` and stay the operator's call.

## Forecast

```yaml
kind: prior
written_at: 2026-09-30T12:45:00Z
areas: [tools/swarmery/internal/worktree, tools/swarmery/internal/phaserun, tools/swarmery/internal/wsingest, tools/swarmery/internal/api, tools/swarmery/internal/store]
files: [tools/swarmery/internal/worktree/worktree.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/base.go, tools/swarmery/internal/phaserun/blocked.go, tools/swarmery/internal/wsingest/epics.go, tools/swarmery/internal/api/phaserun.go]
size_band: L
duration_band: ">4h"
outcome: done
risks: ["worktree invariants 1-6 are easy to break with a new start point", "squash-merge detection depends on the git version", "the rescan carry list is a known place where run columns get dropped", "warm reuse of a stacked worktree"]
confidence: 0.5
```

```yaml
kind: posterior
written_at: 2026-09-30T14:20:00Z
areas: [tools/swarmery/internal/worktree, tools/swarmery/internal/phaserun, tools/swarmery/internal/wsingest, tools/swarmery/internal/api, tools/swarmery/internal/store, tools/swarmery/web/src]
files: [tools/swarmery/internal/worktree/worktree.go, tools/swarmery/internal/worktree/stacking_test.go, tools/swarmery/internal/phaserun/service.go, tools/swarmery/internal/phaserun/base.go, tools/swarmery/internal/phaserun/base_test.go, tools/swarmery/internal/phaserun/blocked.go, tools/swarmery/internal/phaserun/blocked_test.go, tools/swarmery/internal/phaserun/stacking_test.go, tools/swarmery/internal/phaserun/prompt.go, tools/swarmery/internal/phaserun/service_test.go, tools/swarmery/internal/wsingest/epics.go, tools/swarmery/internal/wsingest/epics_carry_test.go, tools/swarmery/internal/api/phaserun.go, tools/swarmery/internal/api/runconflict.go, tools/swarmery/internal/api/phaserun_stack_test.go, tools/swarmery/internal/store/migrations/0091_phase_blocked_fingerprint.sql, tools/swarmery/internal/store/migrate_account_quota_test.go, tools/swarmery/web/src/api/types.ts]
size_band: L
duration_band: "1-4h"
outcome: done
risks: ["counting baseRef..branch literally would refuse a retry whose previous commits already merged into the base, so the reclaim count has to exclude BOTH the base tip and the recorded start point", "the runcore.WorktreeManager interface is shared with dispatch and planrun stubs, so the two new methods must reach phaserun without widening it", "existing phaserun tests that re-start a blocked phase will hit the new guard", "the doc's stacked-prompt sentence says 'Open your PR' while the contract above it forbids opening PRs", "the fingerprint's tick count must come from the doc, not the lagging checkboxes_done column, or the rescan debounce makes an unchanged phase look changed"]
confidence: 0.7
```

## Completion Report

**Shipped** (headless plan run, 2026-09-30; commits `08e2a2f3` + review fixes `7a9de9bb`, `c544fbec` on `swarm/plan-566`, not pushed). 19 files (8 created, 11 modified), then 9 + 3 files in two fix rounds.
- **Worktree API:** `AcquireAt(…, startRef)` and `ReclaimEmptyBranchAt(…, baseRef)`; `Acquire` / `ReclaimEmptyBranch` are thin wrappers with unchanged git calls. A start ref is resolved to a SHA; warm reuse reports the merge-base as `StartPoint`.
- **Base resolution** (`phaserun/base.go`, before the slot and any stamp): a dependency run branch is merged when it is an ancestor of the base tip or merging it changes nothing (`merge-tree --write-tree`; support decided once from `git version` ≥ 2.38, ancestor-only fallback below). No unmerged dependency → start on the base; one tip containing all unmerged ones → stack on its SHA; otherwise 409 `deps-unmerged` with the branches and the base. The prompt carries the stacking note only when stacked.
- **Blocked re-run guard:** `epic_phases.run_blocked_fingerprint` — migration **`0091_phase_blocked_fingerprint.sql`** — sha256 of the next start SHA, the doc's tick count, the doc body without `## Forecast` / `## Completion Report` (fence-aware), and the sorted dependency tips. An unchanged blocked phase is refused with 409 `blocked-unchanged` inside `SWARMERY_BLOCKED_RERUN_COOLDOWN` (24h, `0` off) unless the request body sets `force`. The rescan in `wsingest/epics.go` carries the column.

**Verification** (controller, on the plan tree):
```
worktree  TestAcquireAt*|TestReclaimEmptyBranchAt*  → PASS; whole package ok (existing Acquire tests unchanged)
phaserun  TestResolveBase_* (16, then +7 in the fix rounds), TestStartStacksOnDependency, TestVerifyDiffExcludesDependencyCommits,
          TestStartRefusesDivergentDeps, TestBlocked*, TestFingerprintIgnoresReportAndForecast → PASS
api       TestRunPhaseDepsUnmerged (409 with both branch names), TestRunPhaseBlockedUnchanged, TestRunPhaseStackRefusals → PASS
wsingest  TestRescanCarriesFingerprint → PASS
go vet ./... → clean; copy-docs + build-go → ok; web: tsc --noEmit + vite build → ✓
go test -skip TestHealStale -coverprofile ./... (on 08e2a2f3) → 93 packages ok, 0 FAIL; gated coverage 83.8%
```
git tested against: 2.50.1; the pre-2.38 path only through a fake git. `make build` ran as `copy-docs` + web build + `build-go`.

**Review** — three rounds. Round 1 QUALITY FAIL: the stacked tip was checked only against unmerged dependencies, and a conflicting squash probe stacked on a stale branch. Round 2: one hole left (a deleted dependency branch was never checked). Round 3: SPEC PASS / QUALITY PASS. What the fixes changed, beyond the doc's five steps and anchored on the Goal ("starts on a tree that contains its dependencies' work, or is told exactly which branches to merge first"):
- a stacked tip must also contain every **merged** dependency, and — when a dependency branch is gone — the base tip itself; otherwise `deps-unmerged` names the branch to bring up to date;
- a **conflicting** merge probe refuses with a hint (merge it, or delete the branch if it was already squash-merged) instead of stacking;
- a timed-out or failed git probe refuses the start; only "ref not found" reads as an absent branch;
- warm reuse of a worktree that does not start at the resolved tip is refused (`cannot-stack`); `cannot-stack` / `start-ref-unresolved` are 409s.

**Deviations** (all accepted in review): `ReclaimEmptyBranchAt` counts commits reachable from neither the base tip nor the recorded start point; the fingerprint's tick count is read from the doc; the two new worktree methods reach phaserun through an optional interface; `StartWith(phaseID, StartOptions{…, Force})` added; `RetryAfter` on the refusal; a third prompt sentence (the run still does not push or open a PR).

**Open follow-ups.** A direct dependency with no recorded `run_branch` (done by hand or by a whole-plan run) is not checked against a stack tip — within step 2 as written, same shape as the fixed hole. After a dependency branch is deleted, a stack is refused once the base moves (fail-closed; persisting each dependency's final tip SHA would lift it). A reverted squash still reads as unmerged. `force` has no control in the web UI; `guide-plans.md` does not document the knob or the refusals. `parseGitVersion` reads only the first output line.

**DEFERRED:** the two refusal messages in a browser; an end-to-end run through a live daemon; migration 0091 against the live DB (operator's `make install`).

**Where reality diverged.** The prior's top risk ("worktree invariants are easy to break") did not bite; the unforecast cost was in base resolution, where the doc's step 4 looked only at unmerged dependencies — two fix rounds.

**Blocked calls:** executor — two python/heredoc edit scripts refused by the isolation guard (done with Edit instead). Controller — a 3-way `git apply` of a fix round conflicted on identical hunks; reconciled by file copy where the plan blob equalled the executor's previous state, and `git merge-file` for `types.ts`.

**Delegation cost:** @implementation-agent 46 min 12 s (446k tokens, 176 tool calls) + fix rounds 16 min 50 s and 7 min 40 s; @code-reviewer 4 min 8 s (164k), 2 min 21 s (118k), 1 min 29 s (92k). Dollar cost not reported by the platform.

**What would have made this cheaper:** A phase doc whose base-resolution steps said what happens when the chosen tip lacks a merged or deleted dependency would have saved both fix rounds.
