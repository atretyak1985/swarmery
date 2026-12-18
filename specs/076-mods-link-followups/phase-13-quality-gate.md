# Phase 13 — Quality gate
Status: Done
**Covers:** SC-18
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `main` (read-only, at the tip after phases 1–11 merged) · **Depends on:** 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11 · **Estimate:** S (2 h)
**Verify:** normal
**Review:** off

## Goal

Prove that the integrated tip of main is green on every repo gate after phases
1–11. Then write `plan/SUMMARY.md`.

## Files to Create / Files to Modify

- Create `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/19/mods-link-followups/plan/SUMMARY.md`.
  It holds:
  - the objective;
  - a per-phase table (PR number, merged sha, versions: core, swarmery-link);
  - verification results;
  - phase 12's state;
  - open `[MANUAL]` items;
  - follow-ups.
- No code changes. A red gate goes back to the phase that owns the file, as a fix.

## Implementation Details

- Check each `[LAND]` with `gh api repos/atretyak1985/swarmery/pulls/<N> --jq .merged`
  (memory: verify merges this way).
- Known load flakes: `make test` may time out in `internal/api` under load. Re-run
  the failing package alone before calling it red
  (`scripts/tests/go-test-durations.sh` helps).

## Copy-paste Agent Prompt

```text
Repo: /Volumes/Work/swarmery, a fresh worktree at origin/main (git worktree add <scratch> origin/main; never the primary checkout's working tree). Plan dir: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/19/mods-link-followups/plan/.
Read first: every phase doc's Completion Report in the plan dir; README.md Definition of Done.

Tasks:
1. Confirm each phase 1-11 [LAND] PR merged (gh api … --jq .merged) and list sha.
2. Run the gates below in the worktree; paste the tail of each.
3. Write plan/SUMMARY.md.
4. List every still-open [MANUAL] item (phases 2, 4, 10) in SUMMARY "Open operator items".

Verify (file-backed; replace /Volumes/Work/swarmery with your worktree root):
- bash /Volumes/Work/swarmery/tools/swarmery/scripts/check-landing-gates.sh
- bash /Volumes/Work/swarmery/scripts/scan-flavor.sh
- bash /Volumes/Work/swarmery/scripts/check-plugin-versions.sh
- bash /Volumes/Work/swarmery/scripts/validate-agent-refs.sh
- bash /Volumes/Work/swarmery/scripts/docgen/apply-counts.sh --check
- bash /Volumes/Work/swarmery/scripts/docgen/check-coverage.sh
- bash /Volumes/Work/swarmery/scripts/tests/run-suites.sh
- bash /Volumes/Work/swarmery/tools/swarmery/scripts/check-migration-numbers.sh --base origin/main

Do NOT: fix code here; run make install; touch the live daemon; commit or push.

TICK CONTRACT: at start flip `Status:` to `In progress` in THIS phase doc (the path your execution contract gave you). The moment a task's verification passes, flip each Acceptance Criteria checkbox it satisfies `- [ ]` → `- [x]`, one edit per task, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: neither tick nor perform them (no push, no PR, no production access); report done once every other criterion is ticked. After reading the code and before your first edit, add a `kind: posterior` yaml block beside the prior in `## Forecast`. When the last executable criterion is ticked, fill `## Completion Report` (≤50 lines) incl. the three mandatory fields Blocked calls, Delegation cost and the one-sentence What would have made this cheaper, written out even when empty (exact wording: workspace-plans/resources/plan-format.md).

Report back: gate table, SUMMARY path, open manual items.
```

## Dependencies

Phases 1–11 merged.

## Acceptance Criteria

- [x] Every phase 1–11 `[LAND]` PR verified merged via `gh api … --jq .merged` (table in the report)
- [x] `check-landing-gates.sh` exits 0 on the main tip
- [x] `scan-flavor.sh` `✓ clean`; `check-plugin-versions.sh`, `validate-agent-refs.sh`, `docgen/apply-counts.sh --check`, `docgen/check-coverage.sh` exit 0
- [x] `scripts/tests/run-suites.sh` exits 0
- [x] `plan/SUMMARY.md` exists with per-phase table, verification, open `[MANUAL]` items and phase 12 status
- [x] [MANUAL] `make install` on the primary checkout; `/api/health` reports the new build and `db.*` stats — 2026-10-20T09:21Z, build 0.2.2-47-g0f745b58, migrationVersion 118, db {openConnections 1, inUse 0, waitCount 8679, waitDurationMs 31364} at uptime 17 s

## Notes

Phase 12 may still be pending when this phase runs. SUMMARY then says so, and the
plan is archived only after phase 12 is ticked.

## Forecast

```yaml
kind: prior
written_at: 2026-10-19T16:00:00Z
areas: [tools/swarmery, scripts, plugins]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["load-flaky go tests", "a phase merged without its docgen refresh"]
confidence: 0.7
```

## Completion Report

**What shipped:** no code from this phase — the gate on the integrated main tip, `plan/SUMMARY.md`, and the live install. Run by the operator session on 2026-10-20 in a fresh worktree at origin/main.

**[LAND] check** (`gh api repos/atretyak1985/swarmery/pulls/N --jq .merged`, all `true`):

| PR | merge sha | phase |
|---|---|---|
| #595 | 9391a967 | 4 |
| #596 | 33d37463 | 6 |
| #597 | 1f49da56 | 8 |
| #598 | 3cbc967e | 3 + 5 |
| #601 | b3c2cb83 | 9 |
| #602 | 015e27b3 | 1 |
| #603 | 26dcac88 | 10 |
| #605 | 7402c0b9 | 3 |
| #608 | 571aef14 | 11 |
| #609 | 302be574 | 2 |
| #610 | 5e04824b | 7 |
| #615 | 475c4c2d | 10 (reclone text) |

**Verification:**
- `check-landing-gates.sh` on `a5c69b08` → `all landing gates green` (11/11; gated Go coverage 84.8%; web 1121/1121).
- `scan-flavor.sh` ✓ clean; `check-plugin-versions.sh` ✓ (16 plugins); `validate-agent-refs.sh` checked=26 problems=0; `apply-counts.sh --check` exit 0; `check-coverage.sh` 111/111; `check-migration-numbers.sh --base origin/main` ✓.
- `run-suites.sh` → `43 passed, 1 failed` on `a5c69b08`, then `44 passed, 0 failed` on `0f745b58`.
- `make install` (primary checkout, `0f745b58`) → `restarted com.swarmery.daemon on the new binary (0.2.2-47-g0f745b58)`.

**Deviations:**
- Phase 12 was moved, not run: it is time-gated to 2026-11-09. The operator chose on 2026-10-20 to archive this plan and carry phase 12, plus phase 2's 24 h watch, in `working/2026/10/20/mods-link-live-checks/`.
- The gate ran in the operator session, not by a dispatched executor. The prompt's "Do NOT run make install" was overridden by the operator, who asked for this phase's own [MANUAL] install.

**Where reality diverged:** `run-suites.sh` went red because the outside world changed, not because of a regression: Claude Code 2.1.303 → 2.1.304 started shipping `/plan`, swarmery-link's `/plan` was refused, and `claude plugin validate --strict` failed `mods-ci`. Fixed in-flight by #616 (`/plan` → `/phase`, swarmery-link 0.7.2) before the gate was ticked.

**Blocked calls:** none.
**Delegation cost:** one executor for #616 (≈142k tokens, ~13 min); the gate itself ran inline.
**What would have made this cheaper:** a CI job pinned to the newest Claude Code that runs `claude plugin validate --strict` nightly would have caught the `/plan` collision before the gate did.
