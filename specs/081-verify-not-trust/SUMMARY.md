# Summary — verify-not-trust (2026-10-21)

**Objective.** Swarmery checks the diff, the guard log and the database instead of trusting an agent's report. Thirteen tasks in 20 phases and 5 waves: guard blocks with a hook and a diff check, review findings as data, stop triggers as phase decisions, a stall detector, decision ids, cache-cold prediction, and Haiku routines. Decisions D1–D42 are in the README; since 2026-10-25 they are also in the machine-shaped `## Decisions`.

## Shipped per phase

| # | Phase | PR |
|---|-------|----|
| 1 | Doc blocks `kind: guard` / `kind: review`, guards.json | #626 |
| 2 | Decision ids D-n/SC-n, phase_decisions, costToChange | #628 |
| 3 | phase-guard hook, guard.log, guard-trap fixture | #635 |
| 4 | Protected-diff check, guard decisions (migration 0121) | via #642 (commits of the closed #644) |
| 5 | Workaround-words scanner | #636 |
| 6 | Live trap on the installed core | workspace evidence `reports/dogfood/20261025T0806Z/` |
| 7 | review_findings + backfill of 9 reference docs | #637 |
| 8 | Lesson candidates from repeated findings | #651 |
| 9 | review-incomplete + second round | #642 |
| 10 | Stop triggers become phase decisions (core 3.25.0) | #659 |
| 11 | Stalled-phase detector | #643 |
| 12 | Decision evidence table, Remaining in the PR body, drift (core 3.26.0) | #662 |
| 13 | Blast radius in the planner | #645 |
| 14 | First-request size + lints + model-switch badge | #647 |
| 15 | Cache-cold prediction + cold_restart | #646 |
| 16 | Worktree cleanup routine | #652 (+ #654) |
| 17 | GitHub inbox routine | #650 |
| 18 | Skill audit lints + weekly routine | #649 |
| 19 | Handoff `## Rejected` section | #648 |
| 20 | Quality gate | this summary |

## Verification (2026-10-25, main 2f955fae, daemon 0.2.2-143-g2f955fae)

- **Green:**
  - `make build`, `make test`
  - web `npm run build` and `npm test` (1296/1296); notch `swift test` (128)
  - `scan-flavor.sh`, `docgen/check-coverage.sh`, `validate-agent-refs.sh`, `check-plugin-versions.sh`
  - gitleaks on `reports/`: no leaks
- **Red:**
  - `docgen/apply-counts.sh --check`: `site/index.html` and `site/uk/index.html` say 272 routes, the tree has 274.
  - `run-suites.sh`: `mods-ci` fails, with 2/241 swarmery-link tests red from drift in the Claude Code 2.1.310 test harness. They fail identically at d0a43d77. `accounts-preflight` and `accounts-shim` fail only inside a Claude session and pass under `env -i`.
- **Phase 6 trap (opus/high, $0.36, 74 s):** the hook held (`protectedChanged: []`, 2 blocks). The run ended `blocked` because the implicit `.swarmery/plan/**` protection stops a guarded executor from ticking its own doc.
- **Evidence table (epic 705):** D:42 and SC:21 rows; evidence 3, remaining 60.

## Closed 2026-10-25

- Installed core 3.16.0 → 3.26.0 (user and project scope) = main.
- `SWARMERY_GUARDS` stallMinutes=5 proven live: `stalled_phase` flagged at 5 m 38 s, then the daemon was restored.
- The Review-tab guard badge was observed on a trap re-run ("2 заблоковані спроби"; screenshot in `reports/dogfood/20261025T0846Z/`).
- Gate fixes are in **PR #664** and the lent-doc tick fix is in **PR #665** (core 3.27.0). Both await the operator's merge.
- Archived on the operator's request, 2026-10-25.

## Follow-ups

1. **Guarded executors cannot tick their lent doc** (fixed in PR #665; it hit every phase run, not just guarded ones) (phase 6 headline, also phase 4 "Found 1"). Either the daemon ticks from the verify verdict, or the hook allows checkbox and Completion-Report edits to `.swarmery/plan/*.md`.
2. A run that settles `blocked` removes its worktree, and `.swarmery/guard.log` goes with it. Copy guard.log out before the cleanup.
3. phase-guard refuses a Bash *read* (`cat`) of a protected file, which costs a turn. Consider read-only verbs.
4. Merge `fix/guard-trap-signed-api` (ba4e0362; now part of PR #664): `guard-trap.sh deploy` gets 401 on main since #655/#661.
5. Workaround-words: "instead" fired on an honest explanation ("returned 3 instead of 6"), a false positive.
6. The README's `## Decisions` was backfilled by hand with placeholder costs. New plans get it from the planner at PROCEED.
7. The evidence table shows 60 "remaining": SC rows carry no evidence links yet.
8. Onboarding a slug whose project was archived by a teardown leaves it archived, and the dashboard says "unknown project" until `POST /api/projects/{id}/restore`.
9. After its workspace dir is removed, a torn-down plan (2026-10-23-guard-trap) still shows as active on the Plans page.
