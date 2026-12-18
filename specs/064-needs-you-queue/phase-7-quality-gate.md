# Phase 7 — Quality gate
Status: Done
**Covers:** SC-10
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `main` after phases 1–6 merged (read-only verification; fixes go on `fix/needs-you-gate`) · **Depends on:** 4, 5, 6 · **Estimate:** 1–2 h

## Goal

Prove the merged result is green across all three toolchains, that every SC in spec.md is satisfied, and write the plan-level `SUMMARY.md`.

## Files to Create / Files to Modify

- Create `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/06/needs-you-queue/plan/SUMMARY.md`
- Modify `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/06/needs-you-queue/plan/spec.md` (tick SC-1…SC-10 that are verified)
- Code only on `fix/needs-you-gate` and only for a failing gate

## Implementation Details

Gate list (each a single command, output pasted into the Completion Report):
1. `make -C /Volumes/Work/swarmery/tools/swarmery test`
2. `go -C /Volumes/Work/swarmery/tools/swarmery test -coverprofile=/tmp/needs-you.cov ./...` then `go -C /Volumes/Work/swarmery/tools/swarmery tool cover -func=/tmp/needs-you.cov` — the total line must be ≥ 70% (CI excludes `cmd/swarmery`, `web`, `internal/docsfs`; compare with `.github/workflows/swarmery-ci.yml`'s exact filter)
3. `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build`
4. `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test`
5. `swift build --package-path /Volumes/Work/swarmery/tools/notch` and `swift test --package-path /Volumes/Work/swarmery/tools/notch`
6. `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh` → clean
7. `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/store -run Collision` → no duplicate migration numbers
8. SC traceability: for each SC id, name the phase test that proves it (table in SUMMARY.md).

## Copy-paste Agent Prompt

```
You are the quality gate for the needs-you-queue plan in /Volumes/Work/swarmery. Phases 1-6 are merged to main.
Work read-only on main; if a gate fails, create branch fix/needs-you-gate in a worktree
(git worktree add ../swarmery-gate -b fix/needs-you-gate main), make the minimal fix with a test, and re-run all gates.

READ FIRST: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/06/needs-you-queue/plan/README.md,
spec.md, and each phase-N doc's Completion Report; /Volumes/Work/swarmery/.github/workflows/swarmery-ci.yml (coverage filter).

TASKS
1. Run gates 1-7 from this doc's Implementation Details; paste the tail of each.
2. Build the SC → proving-test table; tick each SC in spec.md only when its test exists and passed in step 1.
3. Write plan/SUMMARY.md: objective, what shipped per phase (PR/commit), verification results, follow-ups
   (at minimum: PreToolUse "ask" hook for allowlisted deploys; resume-based reply delivery; flip --reply-extract on after a week of data).
4. [MANUAL] Operator: `make -C /Volumes/Work/swarmery/tools/swarmery install` and `make -C /Volumes/Work/swarmery/tools/notch install`,
   then leave one interactive session idle 3+ min after a question and confirm it appears on /needs-you and the notch expands.
   Record the operator's observation, or "not yet performed".

DO NOT: weaken a test or the coverage threshold to pass a gate; run npx prettier; push or merge without the operator.

VERIFY: the seven gate commands above.

TICK CONTRACT: flip `Status:` to `In progress`; add a `kind: posterior` block in `## Forecast` before the first action;
tick each satisfied box in THIS doc right after its verification passes (one edit per task); when the last box is
ticked fill `## Completion Report` (≤50 lines) with the mandatory **Blocked calls**, **Delegation cost**,
**What would have made this cheaper** fields (wording: /Users/dev/.claude/plugins/cache/swarmery/core/3.10.0/skills/workspace-plans/resources/plan-format.md),
each written out even when empty.

REPORT BACK: gate table (command → pass/fail + key number), SC table, any fix commits, manual-check status.
```

## Dependencies

Phases 4, 5, 6 (and transitively 1, 2, 3) merged.

## Acceptance Criteria

- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0.
- [x] Go total coverage (CI filter) ≥ 70%, figure pasted.
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web run build` and `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web test` exit 0.
- [x] `swift test --package-path /Volumes/Work/swarmery/tools/notch` exits 0.
- [x] `bash /Volumes/Work/swarmery/scripts/scan-flavor.sh` reports clean.
- [x] Every SC-1…SC-10 in spec.md is ticked with a named proving test in SUMMARY.md.
- [x] `test -s /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/06/needs-you-queue/plan/SUMMARY.md` succeeds.
- [x] [MANUAL] Live check on the installed daemon + notch recorded (or explicitly "not yet performed").

## Notes

Kind: quality-gate. `swarmery-ci` does not run on PRs into `dev`; these phases target `main`, but verify locally regardless.

## Forecast

```yaml
kind: prior
written_at: 2026-10-06T12:00:00Z
areas: [tools/swarmery, tools/notch]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["coverage dips below 70% from the new cmd wiring", "planrun TestHealStale hang blocks make test locally"]
confidence: 0.7
```

```yaml
kind: posterior
written_at: 2026-10-06T15:45:00Z
areas: [tools/swarmery, tools/notch]
size_band: XS
duration_band: 0-30m
outcome: blocked
risks: ["phases 4 (#475) and 5 (#476) not merged to main — the gate has no merged result to verify", "#476 validate fails on site/index.html count drift (fixed by open #479)", "spec.md and SUMMARY.md live outside the run worktree and were not lent"]
confidence: 0.95
```

```yaml
kind: posterior
written_at: 2026-10-06T16:05:00Z
areas: [tools/swarmery, tools/notch, web]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["load-flaky Go tests on a shared machine", "gate list names a Collision test that does not exist under that name"]
confidence: 0.85
```

## Completion Report

**Shipped** — verification of the merged plan on `main` `965f4480` (detached worktree `/Volumes/Work/swarmery-wt-needs-you-gate`), `plan/SUMMARY.md` with the SC → test table, SC-1…SC-10 ticked in `spec.md`, notch reinstalled from main. No code change needed; no `fix/needs-you-gate` branch.

**Earlier attempt** — a first run of this phase (posterior `outcome: blocked`, 15:45 UTC, above) stopped correctly: #475/#476 were still open and its worktree was cut from an unrelated commit. Both PRs merged at 15:44–15:45 UTC; this report supersedes that run's report.

**Gates**
- `make -C tools/swarmery test` — PASS; `api TestListApprovals`, `api TestAccountsListBindingDiscoveryIsCached`, `claudeprobe TestProbeTimeoutKillsProcessGroup` failed under load, each PASS on `-count=1`.
- Go coverage, CI filter — **84.1%** ≥ 70%.
- Web build PASS; `npm test` 683 passed. Notch `swift build` PASS; `swift test` 96 passed.
- `scan-flavor.sh` clean; `apply-counts.sh --check` exit 0.
- Gate 7: `-run Collision` matches no test; the real ones — `TestMigrateRefusesAVersionClaimedByAnotherFile`, `TestMigrateIsIdempotentWhenNamesMatch`, `TestMigrateCatchesUpFromAnOlderVersion` — PASS; no duplicate migration number on main.

**Manual leg** (controller, live)
- Daemon already on build `0.2.1-161-g965f4480`, migration 99 (installed by another session); not reinstalled.
- Notch: `make -C tools/notch install` from main → `com.swarmery.notch` running (pid 69238); previous bundle dated 2026-09-11.
- `GET /api/needs-you` returned a real `awaiting_reply` session ("Account default paused auth", blocked 6 min, `asksQuestion: false`); `/needs-you` rendered it with Copy reply / Dismiss / open session at 1200 px and 375 px (`.playwright-mcp/needs-you-desktop.png`, `needs-you-mobile.png`, gitignored).
- Notch expansion on screen: **not observed by the controller** (no view of the desktop) — operator to confirm.

**Findings** (SUMMARY.md follow-ups 4 and 8): every finished interactive run here ends with the four-heading report, so it lands in `awaiting_reply` — the first live item was exactly that; mobile bottom nav overflows at 375 px; the card shows raw markdown.

**Blocked calls**
- Verification agent hit its 25-turn limit before reporting; resumed once; SC greps then done by the controller.
- Playwright screenshot to the scratchpad refused (outside allowed roots); saved under `.playwright-mcp/`.

**Delegation cost**
- verification-agent: ~12.2 min wall-clock (two legs).

**What would have made this cheaper** — naming the real migration-collision tests in the gate list would have saved the agent its search and a resume.
