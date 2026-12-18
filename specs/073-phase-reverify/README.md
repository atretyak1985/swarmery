# Plan — «Verify again» for an unverified plan phase

**Started:** 2026-10-18 · **Status:** active

## Objective

Give the operator a way to grade a finished phase's run branch again — read-only, no
executor — so a phase stuck at `unverified` (verdict `inconclusive` or absent) or graded
`fail` and fixed by hand can reach `complete` without throwing its grade away or being
refused as a dirty-branch re-run. WHAT/WHY and SC ids: `spec.md`.

## Key architecture decisions

- **D1 — The action lives in `phaserun`, not in `verify`.** A new
  `internal/phaserun/reverify.go` adds `Service.Reverify(phaseID int64) error`. It reuses
  everything a run already owns: `loadPhase` (`phaseInfo`: `RunBranch`, `RunStartPoint`,
  `VerifyMode`, `RepoRoot`, `ProjectSlug`, `DocPath`, `WorkspaceTaskID`), the
  plan-run gate `planRunActive`, the daemon-wide run slot `s.Slots.TryAcquire(s.slotKey(id), …)`
  and `removeWorktree` (keeps the branch). `verify.Service.VerifyPhase`
  (`internal/verify/service.go:400`) is called unchanged through the existing
  `runcore.PhaseVerifier` seam (`internal/runcore/worktree.go:103`).
- **D2 — Worktree on the branch as it stands.** The verifier needs a worktree;
  `worktree.Manager.AcquireExisting` (`internal/worktree/worktree.go:237`, reached
  through phaserun's `ExistingBranchWorktrees` interface, `internal/phaserun/base.go:779`)
  checks out `swarm/phase-<id>` without deleting or re-cutting any ref.
  `ErrBranchBusy` → `409 branch-busy`.
- **D3 — Diff base is `run_start_point`.** `AcquireExisting` reports the branch TIP as
  `StartPoint`; passing that to the verifier would diff the branch against itself
  (the exact bug the comment at `internal/verify/service.go:274` records). The request
  carries `info.RunStartPoint`; empty ⇒ `""`, which makes the verifier skip the scope
  gate as it already does for pre-0051 rows.
- **D4 — Same slot as a run.** Holding `slotKey(phaseID)` for the whole re-verification
  means `StartWith` answers `ErrRunning` meanwhile, and a re-verification refuses while
  a run holds it. `verification_runs`' own single-flight (`beginRun`,
  `ErrAlreadyRunning`) stays as the second guard. A full pool (`runcore.ErrNoSlot`)
  travels as itself, the way `runPhase` already renders it.
- **D5 — Eligibility is one pure predicate.** `phaserun.ReverifyEligible(Eligibility) error`
  returns a typed `*ReverifyRefusal{Code, Msg}` (or nil) from row fields only
  (verify mode, criteria done/total, verdict, run state, run branch). The endpoint
  calls it before taking the slot; `internal/api/epics.go` calls it to emit
  `canReverify` on each phase. Live conditions (slot, plan run, branch busy) are
  checked only in `Reverify`.
- **D6 — Async like task verification.** `POST /api/epics/{taskId}/phases/{phaseId}/verify`
  (new `internal/api/phase_reverify.go`, wired in `internal/api/routes.go` next to
  `…/run`, behind `requireLocalOrigin`) runs the admission gates synchronously
  (`Reverify` splits into `admitReverify` + a goroutine body), answers `202
  {"status":"verifying"}`, mirroring `verifyTask` in `internal/api/verify.go:54`.
  The verdict lands through `VerifyPhase`'s existing `Stamp` + `Notify`, so the Plans
  page refreshes over the WS stream with no new event type.
- **D7 — `pass` is not re-gradable.** A passed phase gains nothing (the tree-hash cache
  would answer the same) and a button there invites spend. `fail` IS allowed: the
  operator may have fixed the branch by hand; an unchanged tree returns the cached
  `fail` for free.
- **D8 — UI uses the server's answer.** `web/src/api/phasereport.ts` gains
  `reverifyPhase`; `web/src/pages/Plans.tsx` renders the button where `Retry run`
  renders today (row ≈ line 2408, panel primary action ≈ line 3172) when
  `phase.canReverify`; `web/src/components/RunOutcomeModal.tsx` offers it on the
  `unverified` blocker. Strings go through Lingui with `uk` translations in
  `web/src/locales/uk/plans.po`.

## Phase sequencing

| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | Reverify service + endpoint | `phase-1-reverify-backend.md` | — |
| 2 | Plans UI + guide | `phase-2-reverify-ui.md` | 1 |
| 3 | Quality gate + live dogfood | `phase-3-quality-gate.md` | 1, 2 |

Critical path: 1 → 2 → 3 (strictly sequential; phase 2 consumes phase 1's JSON fields).
One branch for the whole plan: `feat/phase-reverify` from `main`, one PR.

## Cross-cutting risks

- **Shared checkout.** Other sessions commit in `/Volumes/Work/swarmery`; executors work in
  an isolated worktree and stage explicit paths.
- **Verifier cost.** Each press can spend a full verifier run (opus, up to
  `SWARMERY_VERIFY_TIMEOUT_MIN`). D7 and the single-flight guards bound it; there is no
  automatic retry.
- **Load-flaky `make test`.** Four known tests fail only under load — re-run them alone
  before calling a failure real. Executors must run `make test` with
  `env -u SWARMERY_ROUTE_POLICY -u SWARMERY_ROUTE_MODE` (the daemon leaks them).
- **Glossary drift test.** Never run `npx prettier` in `web/`; the formatter is biome.

## Definition of Done

- All three phase docs ticked except `[LAND]`/`[MANUAL]`, each with a Completion Report.
- `make build && make test` green in `tools/swarmery`; `npm test` green in `web/`.
- PR `feat/phase-reverify` open against `main` with the template filled.
- After merge + `make install`: the two projectc phases (ids 40367, 40368) re-verified
  from the dashboard and no longer `inconclusive` (SC-9).
