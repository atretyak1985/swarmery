# Phase 17 — Release checkpoint 2 + evaluate: keep, reduce or cut

**Covers:** SC-30, SC-31

## Context

Runs after at least 30 phases with valid (non-post-hoc) forecasts and ≥ 4 weeks of lessons. The loop earns its place only if surprise predicts problems and lessons reduce surprise; otherwise it is reduced to a dashboard or removed.

## Steps

Release first (right after phase 16), evaluate once the data exists.

- [x] **17.0** Release checkpoint 2: bump core and touched packs (forecast contracts, lesson surfaces), tag the control plane, CHANGELOG entry "Predictive learning loop + local decision classifier (shadow)". Do not merge or tag without the operator's go-ahead. Record the release date: the evaluation window starts here.

- ➜ **17.1** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-4 (4.1))* Surprise vs defects: for each forecast phase, downstream defect = verify FAIL, revert, or a fix commit touching the same files within 7 days. Report precision/recall of "surprise ≥ threshold" as a defect predictor, and compare with trajjudge scores and plain diff size as baselines.
- ➜ **17.2** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-4 (4.2))* Lessons: hit rate (relied on / injected), effectiveness distribution, retired share and reasons.
- ➜ **17.3** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-4 (4.3))* Cost: forecast token overhead per phase, lesson injection tokens, candidate-generation runs.
- ➜ **17.4** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-4 (4.4))* Side effects: did high-divergence-but-correct runs get worse (forecast as fence)? Sample 10 and read them.
- ➜ **17.5** *(moved 2026-09-24 to learning-loop-evaluation (working/2026/09/24), phase-4 (4.5))* Decision per component (forecast, surprise attention, lessons, injection, calibration, and the phase-9 classifier questions D1/D2): keep / reduce / cut, with numbers. Record material for the planned blog post (what surprised the agents most, one or two concrete stories).

## Agent prompt

> In /Volumes/Work/swarmery, evaluate the predictive learning loop per steps
> 8.1–8.5 using the daemon's SQLite data and git history. Split analyses across
> subagents; check each subagent's numbers against the raw queries before
> accepting them; finish with one table: component · evidence · decision.
> Mark anything you could not confirm.

## Completion Report

**Status:** the release commit landed, but no step is ticked. The tag for 17.0 is the operator's call, and the evaluation in 17.1–17.5 is deferred by design: it needs data that does not exist yet.

**17.0: release checkpoint 2 (automated part done, commit `2e91cad`).**
- Core is bumped 3.7.1 → **3.8.0** (forecast contracts plus the new `area-lessons` skill), and the marketplace `metadata.version` tracks it.
- No pack changed between release 1 and release 2, so no pack was bumped.
- `CHANGELOG.md [Unreleased]` has the entry "Predictive learning loop + local decision classifier (shadow)". The "Current" plugin line now reads core 3.8.0.
- Validators passed:
  - JSON manifests parse
  - `validate-agent-refs` 26/0
  - `docgen/check-coverage` 108/108
  - `apply-counts --check` clean
  - shellcheck exit 0
  - hook tests 29/0
  - agent frontmatter clean
- Branch head: `go test ./...` all green with no flakes, gated coverage **82.8%**; web build and lint clean.

**Not done, and waiting on the operator (why 17.0 stays unticked):**
- Merge `swarm/plan-546`.
- Push a `swarmery-v*` tag for the control plane.
- Record the release date. The evaluation window starts on that date.
- Re-run `scripts/scan-flavor.sh` in the main checkout before tagging. In this worktree it is **vacuous**, because the gitignored token files are absent.

**Live side effect:** the post-commit `sync-cache.sh` has already rsynced core 3.8.0 into the installed plugin caches on this machine.

**17.1–17.5: DEFERRED.**
- These need at least 30 phases with valid (non-post-hoc) forecasts and at least 4 weeks of lesson history after release 2. Today there are zero runs under the new daemon, since it has not been installed from this branch.
- The agent prompt's "steps 8.1–8.5" is a typo for 17.1–17.5, noted in the ledger's pre-flight.
- When the data exists, the evaluation needs:
  - `phase_surprise` joined with verify FAIL, reverts and fix commits within 7 days (17.1);
  - `lesson_uses.relied_on` / `lesson_effectiveness` / `lesson_retirements` (17.2);
  - forecast and injection token overhead, estimated from `lesson_uses.est_tokens` plus the forecast block size, and the generation runs from `lesson_generations` (17.3);
  - a sample of 10 high-surprise runs that verified PASS (17.4);
  - `decisions` agreement per question for D1/D2 (17.5).

**Blocked calls:** none.

**Delegation cost:** none for 17.0; the controller did it inline.

**What would have made this cheaper:** splitting phase 17 into a release phase and a separate evaluation phase scheduled weeks later, so this phase is not left permanently partial by construction.

**Update 2026-09-24: 17.0 done.** The release commit was `2e91cad` (core 3.8.0,
CHANGELOG "Predictive learning loop + local decision classifier (shadow)"), tagged
as `swarmery-v0.2.1`; see phase 8. 17.1–17.5 wait for data, as the README's
deferred table records.
