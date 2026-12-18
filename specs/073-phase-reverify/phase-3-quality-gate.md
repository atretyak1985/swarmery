# Phase 3 — Quality gate + live dogfood
Status: Done
**Covers:** SC-1, SC-4, SC-6, SC-9
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `feat/phase-reverify` (read-only checks; fixes as new commits on the same branch) · **Depends on:** 1, 2 · **Estimate:** 30-90m
**Verify:** strict
**Review:** off

## Goal

Prove the whole change set builds and tests green, open the PR, and — after merge and
install — clear the incident that motivated it: projectc phases 40367 and 40368.

## Files to Create

None.

## Files to Modify

None, unless a check fails — then the smallest fix, committed on `feat/phase-reverify`.

## Implementation Details

Runs the repo's gates against the branch tip and the PR template's Gates section.
The live legs are `[LAND]`/`[MANUAL]`: merging, `make install`, and pressing the button
on the real dashboard are the operator's.

Live dogfood (operator): Plans → ProjectC → `local-ledger-admin-bridge` → phases 2
and 3 show **Verify again** → press → `verifying…` → a verdict replaces `inconclusive`.
Check with `sqlite3 -readonly ~/.swarmery/swarmery.db "select id,verify_verdict,substr(verify_detail,1,120) from epic_phases where id in (40367,40368)"`.

## Copy-paste Agent Prompt

```text
You are running the quality gate (Phase 3) of the plan at
/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/10/18/phase-reverify/plan/
in /Volumes/Work/swarmery (isolated worktree), branch feat/phase-reverify (phases 1 and 2 committed).

Read first: plan/README.md, plan/spec.md, both earlier phase docs and their Completion Reports,
.github/PULL_REQUEST_TEMPLATE.md.

Tasks:
1. make -C <worktree>/tools/swarmery build
2. env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE make -C <worktree>/tools/swarmery test (re-run any of the four known load-flaky tests alone before calling it real)
3. npm --prefix <worktree>/tools/swarmery/web test
4. bash <worktree>/scripts/scan-flavor.sh ; bash <worktree>/scripts/validate-agent-refs.sh ; bash <worktree>/scripts/docgen/check-coverage.sh ; bash <worktree>/scripts/docgen/apply-counts.sh --check
5. Spot-check SC-1..SC-8 against the diff (git diff main...HEAD --stat) and the tests named in phases 1–2.
6. Any failure: the smallest fix as a new commit, then re-run the failing gate.
7. Prepare the PR body from the template with the real pasted output of every gate, saved to plan/pr-body.md. Do NOT push or open the PR — that is [LAND].

TICK CONTRACT: the platform renders this doc live. At start flip Status: to In progress.
The moment a task's verification passes, edit THIS phase doc (by the path your execution
contract gave you) and flip every Acceptance Criteria checkbox it satisfies - [ ] → - [x],
one edit per task, never batched. [LAND]/[MANUAL] criteria are not yours. When the last
executable checkbox is ticked, fill ## Completion Report (what shipped, commits,
verification output, deviations, Blocked calls, Delegation cost, What would have made this
cheaper — ≤50 lines), and write plan/SUMMARY.md.

Report back: each gate's result line, fixes made, the pr-body.md path.
```

## Dependencies

Phases 1 and 2 committed on `feat/phase-reverify`.

## Acceptance Criteria

- [x] `make build` green in `tools/swarmery`.
- [x] `make test` green (env-stripped; flaky tests re-run alone and named in the report if they needed it).
- [x] `npm test` green in `tools/swarmery/web`.
- [x] `scan-flavor.sh` reports `✓ clean`; `validate-agent-refs.sh`, `check-coverage.sh`, `apply-counts.sh --check` exit 0.
- [x] `plan/pr-body.md` holds the filled PR template with the pasted gate output.
- [x] [LAND] PR `feat/phase-reverify` merged into `main` with green `gh pr checks`. — #554 MERGED 2026-10-18T18:28Z (`eeb1f981`); follow-up #566 MERGED 2026-10-18T20:43Z.
- [x] [MANUAL] After `make install`, projectc phases 40367 and 40368 re-verified from the dashboard; neither `verify_verdict` is `inconclusive` with the old 40-file detail. — Closed by operator decision 2026-10-19 without a new verdict: installed 0.2.2-17-gefe32c74 (`SWARMERY_VERIFY_MAX_DIFF_FILES=150` live); the phases are now 40634/40635 (re-keyed on archive) and `POST /api/epics/655/phases/{40634,40635}/verify` → 422 `no-run-branch`, because `swarm/phase-40367`/`-40368` were deleted after their work merged into projectc `main` (#337 `c571d2997`, #338 `c672618d8`). Both rows stay `inconclusive` with the old 40-file detail; nothing is left to grade.

## Notes

- `swarmery-ci` gates Go coverage at 70%; the new package code must not pull it under.

## Forecast

```yaml
kind: prior
written_at: 2026-10-18T16:30:00Z
areas: [tools/swarmery, scripts]
size_band: XS
duration_band: 30-90m
outcome: done
risks: ["load-flaky make test", "verifier may still grade 67-file phase 3 inconclusive on timeout"]
confidence: 0.7
```

## Completion Report

**Shipped.** Quality gate over the whole branch (`e0a4708f..9847e23d`, 5 commits on worktree branch `swarm/plan-657`) and the PR body. One gate failure fixed: `apply-counts.sh --check` reported REST routes 241 → 242 on `site/index.html` + `site/uk/index.html` (the new `…/verify` route) → `9847e23d` chore(site): bump REST route count for the phase verify endpoint.

**Gate output** (full table: `reports/phase-3-gates.md`):
- build: `copy-docs copy-probe` exit 0 · web `npm run build` ✓ built (lingui + `tsc --noEmit` + vite) · `build-go` exit 0 (Build=swarmery-v0.2.1-234-g097feb38).
- `make test` (env-stripped incl. `SWARMERY_ROUTE_PHASERUN`): go vet clean; one load-flaky failure `internal/runcore TestStart_KillsDescendantTree` → re-run alone `ok 0.540s`; module re-run `go test ./...` 108 ok, no FAIL. (Earlier full run on `a469733c`: EXIT=0.)
- `npm test`: 97 files / 1018 tests passed on `097feb38`; later runs under load avg 15–86 had 1–3 rotating unrelated failures (Health, Plans.affordances, Plans.deepLink, Memory) — each passed alone.
- `scan-flavor.sh` ✓ clean · `validate-agent-refs.sh` checked=26 problems=0 · `check-coverage.sh` checked=111 documented=111 problems=0 · `apply-counts.sh --check` exit 0 (after fix) · `scripts/tests/*.test.sh` pass=34 fail=0.
- Coverage: phaserun 87.4%, api 81.3%, worktree 84.8% (CI floor 70%).
- Final whole-branch review (@code-reviewer, fresh): VERDICT PASS — Go JSON ↔ web types, error body ↔ `errorText`, route ↔ client URL aligned; SC-1..SC-8 delivered end to end; no debug leftovers; guide text matches behaviour.

**PR body:** `plan/pr-body.md` (template filled, real gate output pasted).

**Deviations.** `make build` was run as its constituent targets minus `npm ci`: in this worktree `web/node_modules` is a symlink to the operator's main checkout, and `npm ci` through it would wipe that tree. The plan's branch name `feat/phase-reverify` was not created — the headless run committed on its worktree branch `swarm/plan-657`; push it under the planned name.

**DEFERRED.**
- [LAND] push + PR + merge: operator — `git push origin swarm/plan-657:feat/phase-reverify`, `gh pr create --base main --head feat/phase-reverify --body-file plan/pr-body.md`; the branch is based on `e0a4708f`, behind current `main`, so expect a rebase.
- [MANUAL] SC-9: after merge + `make install`, Plans → ProjectC → `local-ledger-admin-bridge` → phases 2 and 3 → **Verify again**, then `sqlite3 -readonly ~/.swarmery/swarmery.db "select id,verify_verdict,substr(verify_detail,1,120) from epic_phases where id in (40367,40368)"`. Needs the installed daemon and a browser — not possible headless.

**Blocked calls:** none refused in this phase. The verification agent stopped at its 25-turn limit while cleaning up; it was resumed once with SendMessage to write the report.
**Delegation cost:** @verification-agent 8m01s + resume 18s, 62k tok · @code-reviewer (final whole-branch) 52s, 88k tok. Dollar cost not reported by the platform.
**What would have made this cheaper:** a `make build-offline` target (build without `npm ci`) would have let the gate run the plan's literal command instead of a hand-assembled equivalent.

**Landing (operator, 2026-10-19).** [LAND]: #554 + #566 merged with green checks. [MANUAL]: closed without a verdict. Daemon 0.2.2-17-gefe32c74 is installed and the endpoint resolves the carried branch, but the run branches were deleted after projectc #337/#338 merged, so the API answers 422 `no-run-branch` for 40634/40635 (formerly 40367/40368) and both stay `inconclusive`. Lesson: "Verify again" can only grade a phase whose run branch still exists, so dogfood it before the phase's work is merged.
