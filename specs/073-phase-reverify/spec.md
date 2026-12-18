# Spec — «Verify again» for an unverified plan phase

## Problem

A phase doc that opts into grading (`**Verify:** normal|strict`) is graded only at the
end of its own run (`phaserun.Service.verifyRun`, `internal/phaserun/service.go`). When
that grade comes back `inconclusive` — or never lands — the completion gate
(`internal/phasegate/phasegate.go`) holds the phase at `unverified`, and every phase that
depends on it stays blocked.

There is no way out short of a re-run, and a re-run is refused as soon as the run branch
carries commits (`BranchDirtyError`, `internal/phaserun/service.go:811`) — which it always
does for a phase that did its work. The only escape left is editing the doc to
`**Verify:** off`, which throws the grade away.

Observed live on 2026-10-18 (projectc, plan `2026-10-18-local-ledger-admin-bridge`):
phases 2 and 3 ticked 10/10 each, were refused by the verifier's diff bound
(42 and 67 files against `SWARMERY_VERIFY_MAX_DIFF_FILES=40`), the operator then raised
the bound to 150 and restarted the daemon — and nothing could apply the new bound to the
existing branches. Phase 4 stayed blocked.

## User stories

- As the operator, when a phase reads `unverified`, I press **Verify again** and the
  read-only verifier grades the run branch as it stands, without spawning an executor.
- As the operator, I can re-grade a phase whose verdict was `fail` after I fixed the
  branch by hand.
- As the operator, I am told clearly why the button is not offered (verification off,
  criteria open, a run in flight, no run branch, already passed).

## Acceptance criteria

- [ ] **SC-1** — `POST /api/epics/{taskId}/phases/{phaseId}/verify` answers `202` and grades the phase's existing run branch with the read-only verifier; no executor or reviewer session is spawned and `run_state`, the checkboxes and the branch's commits are unchanged.
- [ ] **SC-2** — The diff base of a re-verification is the phase's recorded `run_start_point`, not the branch tip, so the scope bound and the prompt measure the run's real interval.
- [ ] **SC-3** — The endpoint refuses synchronously, with a stable `code`, when: verification is off (`422 verify-off`), criteria are open (`422 criteria-open`), there is no run branch (`422 no-run-branch`), the verdict is already `pass` (`409 already-passed`), the phase or its plan is running (`409 already-running` / `409 plan-running`), or the branch is checked out elsewhere (`409 branch-busy`).
- [ ] **SC-4** — A re-verification holds the phase's run slot for its whole duration, so a phase run and a re-verification of the same phase can never overlap; the worktree is removed afterwards and the branch kept.
- [ ] **SC-5** — The phase JSON carries `canReverify` (a pure eligibility predicate shared with the endpoint) and `verifyRunning`, so the UI never re-derives the rule.
- [ ] **SC-6** — The Plans page offers **Verify again** («Перевірити ще раз») on the phase row and in the phase panel whenever `canReverify` is true, shows a busy state while `verifyRunning`, and renders the endpoint's refusal message on error.
- [ ] **SC-7** — The `unverified` blocker in the run-outcome modal offers the same action.
- [ ] **SC-8** — `docs/guides/guide-plans.md` and its `uk` twin describe the action, and the verifier-bound paragraph says that raising the bound needs a re-verification to apply to existing phases.
- [ ] **SC-9** — On the live daemon, re-verifying the two projectc phases from the 2026-10-18 incident replaces their `inconclusive` verdict with a real grade.
