# SUMMARY — phase-reverify («Verify again» for an unverified plan phase)

Task id: 2026-10-18-phase-reverify · Headless run-plan, route S · 2026-10-18 16:21Z → ~18:15Z
Worktree: `/Users/dev/.swarmery/worktrees/-Volumes-Work-swarmery/plan-657`, branch `swarm/plan-657`, base `e0a4708f`.

## Outcome

| Phase | Criteria | Commits |
|---|---|---|
| 1 Reverify service + endpoint | 7/7 | `bbcc0a2e` feat · `a34979d9` fix (dirty leftover worktree) · `a469733c` fix (manager-placed paths) |
| 2 Plans UI + guide | 6/6 | `097feb38` feat(web) |
| 3 Quality gate + live dogfood | 5/7 (+ [LAND], [MANUAL] deferred) | `9847e23d` chore(site): route count |

SC-1..SC-8 are delivered, verified by tests and by the final whole-branch review (PASS). SC-9 (live re-verification of projectc 40367/40368) waits for the merge and `make install`.

## Gates (branch tip)

- Go `make test`: green, apart from one load-flaky test that passed when re-run alone.
- Web: 1018/1018 tests; lint and tsc clean.
- Coverage of the new code: phaserun 87.4%, api 81.3%, worktree 84.8%.
- scan-flavor clean; agent-refs, docgen coverage and counts all exit 0; script tests 34/34.
- PR body: `plan/pr-body.md`.

## Delegation

| agent | claim | evidence | accepted? |
|---|---|---|---|
| @implementation-agent (P1) | backend + tests | files reconciled; targeted tests PASS; make test EXIT=0 | yes, after 2 fix rounds |
| @code-reviewer (P1 r1) | I1: dirty leftover worktree graded then force-removed | `worktree.go:303-324`, `service.go:856` | yes → fixed |
| @implementation-agent (P1 fix + follow-up) | worktree-dirty refusal, runcore.Go, ManagerPlacedPaths | new real-git tests PASS | yes |
| @code-reviewer (P1 r2) | clean | SPEC/QUALITY PASS | yes |
| @implementation-agent (P2) | UI, uk, guides, tests green | 1018 tests, build and lint re-run by the controller | yes, with 2 inline fixes |
| @code-reviewer (P2 r1–r3) | busy-state flicker; stale `reload` capture | code paths cited | yes → fixed inline |
| @verification-agent (P3) | apply-counts drift, everything else green | gate table | yes → drift fixed |
| @code-reviewer (final) | branch PASS | contract alignment checked | yes |

## Blocked on the operator

- **Land the branch.** Push it under the planned name `feat/phase-reverify` (it is behind `main`, based on #550), open the PR with `plan/pr-body.md`, and merge.
- **SC-9 live check.** After the merge, run `make install`, then press **Verify again** on projectc phases 40367 and 40368.
- **Worktree cleanup.** Remove the 4 harness agent worktrees under `/Volumes/Work/swarmery/.claude/worktrees/agent-*` (they are listed in the ledger).

## Found

- **A third leaking env var.** `SWARMERY_ROUTE_PHASERUN` leaks from the daemon environment along with the two route variables the plan names. Unless it is stripped, 6 model/effort tests fail.
- **`make build` can wipe the main checkout's packages.** It runs `npm ci`, so in any worktree with a lent (symlinked) `web/node_modules` it would wipe the main checkout's tree. A build target that skips the install would make gates safe in run worktrees.
- **Executors start from the wrong base.** `@implementation-agent` is force-isolated into a harness worktree cut from the main checkout's HEAD, not from the controller's worktree; one executor started on `b9db5190`. Executors therefore have to be seeded with `git am` of a patch series.
- **Follow-ups not done.**
  - The diagnosis modal is rarely reachable for a `completed` + `unverified` phase.
  - The `verify-failed` blocker has no modal button.
  - `/run/cancel` does not stop a re-verification.

## Unverified

- Live behaviour of the busy → verdict transition over the WS stream, and the real verifier run on the incident phases (SC-9).
- The uk strings («перевіряється…», the tooltip) have not been proofread by a native speaker.
- The web suite is flaky under load, with 1–3 rotating failures per full run. None of those files failed when run alone.
