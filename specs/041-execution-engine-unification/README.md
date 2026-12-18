# Execution Engine Unification — runcore

**Started:** 2026-08-11 · **Status:** archived

**Objective.** Collapse five copies of the same execution machinery (`dispatch`, `phaserun`, `planrun`, `planning`, `verify` — each with its own spawn/adopt/heal/single-flight) into one `internal/runcore`, put every run under one concurrency budget, link every run's session to the plan it served (including the third, unaccounted path — interactive-session subagents), and let a dispatched board card carry the plans-flow honesty contract via a materialized single-phase micro-plan.

**Provenance.** Spec: `../spec.md` (2026-08-11). Seam map produced at `main@4018a4f` (post board-redesign #215–#219) — every file:line below comes from it.

**Operator decisions (locked 2026-08-11):**
- **D1** = extract a new `internal/runcore`; no engine absorbs another.
- **D2** = micro-plan materializes at dispatch time only.
- **D3** = interactive runs get read-only inferred linking first; full registration is out of scope.
- **D4** = one global run-slot pool shared by all engines (per-project pools = future extension).
- **D5** = verify stays a separate engine; its verdict becomes one more input to `phasediag` outcomes, never a parallel truth.
- **DoR override:** the spec's adoption-signal gate (two weeks of review-loop usage) is waived by explicit operator instruction ("роби наступний план", 2026-08-11).

## Evidence: this is not just cleanup

Live defects the seam map proved, each fixed by a specific phase below:

1. **Self-capture:** `ingest.hasExplicitDispatchLink` (`internal/ingest/capture.go:413-429`) exempts only dispatched sessions; phase-run and plan-run sessions match neither branch, so **they mint captured board cards from their own work** (→ Phase 3).
2. **Unbounded engines:** `phaserun`/`planrun` have no global run cap and no worktree cap; `dispatch.liveWorktreeCount` (`internal/dispatch/service.go:591`) counts only `tasks` rows, so `MaxWorktrees=4` is enforced against a false total (→ Phase 2).
3. **One-directional exclusion:** `planrun.Start` refuses while a phase run is live (`phaseRunActive`, `internal/planrun/service.go:602`), but `phaserun.Start` never queries `plan_runs` — a phase run started during a live plan run puts two orchestrators on the same docs (→ Phase 2).
4. **Invisible sessions:** `phaserun`/`planrun` write nothing to `task_sessions`; interactive-subagent runs write nothing anywhere — the plan's sessions panel shows "no sessions ran this plan" while phases are being built (observed live during the board-redesign run) (→ Phase 3).

Duplication inventory (20 numbered near-duplicates: five `tail()`, four `newUUID()`, three whole `adopt.go` files, identical `runAndHandle`, `BranchDirtyError`, `HealStale` NOT-IN builders, …) lives in the seam map and is cited per-phase.

## Key architecture decisions

1. **`runcore.Spec`/`Result`/`Spawner`** — the superset spec (Prompt, SessionUUID, Cwd, Model, Agent, PermissionMode, SettingsFile, Account, ExtraArgs, CaptureStdout, Timeout, Bin) with ONE canonical argv builder. Argv order is normalized to a fixed canonical sequence and **pinned by a per-engine table test** asserting today's flag set is emitted for each engine's inputs (the `claude` CLI is order-insensitive; the tests make the normalization explicit, not accidental).
2. **What stays per-engine (hard invariants):** timestamp formats (`dispatch` uses ms-Z, `phaserun`/`planrun` use RFC3339 — unifying rewrites on-disk column values); `phaserun.stamp` reading the doc from disk not the DB (`internal/phaserun/service.go:449-495` — checkbox counts lag wsingest's debounce); dispatch's sentinel classification, playbook chain, no-progress heal; verify's stdout capture.
3. **`runcore.WorktreeManager`** — `dispatch.WorktreeManager` (`internal/dispatch/service.go:32-57`) promoted verbatim; `phaserun.Service.Wt`/`planrun.Service.Wt` are already literally typed as it. `dispatch.Verifier` re-homes with it (cycle risk, `cmd/swarmery/main.go:1422`). `internal/api`'s reach-throughs (`tasks_review.go:157`, `AttachPhaseDiag` wiring) keep their field paths.
4. **Branch minting centralizes** in runcore (`swarm/<T-id>` / `swarm/phase-<id>` / `swarm/plan-<id>`): today the literals are duplicated in `phaserun/service.go:301`, `planrun/service.go:~343`, `phasediag/phasediag.go:129`, and the 0043 backfill — drift means "delete succeeded, deleted nothing".
5. **Session linking** = the already-written `dispatch.linkSession` (`internal/dispatch/service.go:1072`) generalized to `runcore.LinkSession`, called by all engines against the workspace task row; interactive sessions get inferred links from file edits under a task's `plan/` dir.
6. **`epic_phases` two-writers rule:** every new runcore-owned column on `epic_phases` MUST be added to `wsingest.snapshotPhases` (`internal/wsingest/epics.go:743`) and `carryAcrossRenames` (:776-832) or it silently drops on the next plan rescan. This is a standing acceptance criterion in Phases 2 and 5.

## Phase sequencing

| # | Phase | Doc | Depends on | Repo | Parallelizable |
|---|-------|-----|------------|------|----------------|
| 1 | runcore spawn core | `phase-1-runcore-spawn.md` | — | swarmery (tools/swarmery) | no |
| 2 | Slots, adoption, caps | `phase-2-slots-and-caps.md` | 1 | swarmery (tools/swarmery) | no |
| 3 | Session linking + capture fix | `phase-3-session-linking.md` | 1, 2 | swarmery (tools/swarmery) | no |
| 4 | Micro-plans for board cards | `phase-4-micro-plans.md` | 2, 3 | swarmery (tools/swarmery) | yes, with 5 |
| 5 | Verify for phases + honest metrics | `phase-5-verify-for-phases.md` | 2 | swarmery (tools/swarmery) | yes, with 4 |

**Critical path:** 1 → 2 → 3 → 4. Phase 5 can start any time after 2.

## Cross-cutting risks

- **Behavior-neutrality of 1–2 is the whole game.** Phases 1 and 2 must produce byte-identical argv (table tests), identical adoption outcomes, identical timestamps. Any "while I'm here" cleanup inside an engine is a review-rejection offense.
- **Five engines, one budget:** Phase 2 changes real behavior for `phaserun`/`planrun` (they become bounded). The cap must fail closed as *queued*, never as *failed* — a plan run that can't get a slot waits.
- **`worktree.Acquire` warm-reuses rather than refusing** (`internal/worktree/worktree.go:85-96`): sharing acquisition without sharing rejection is how two agents end up in one directory. Phase 2's Slots owns the rejection path.
- **Shared checkout, parallel sessions** — same as always: isolated worktrees, explicit staging, worktrees NOT under `/Volumes/Work/swarmery-worktrees` (the daemon's janitor sweeps foreign dirs there — proven during the board-redesign run).
- ~~**`make test` hangs locally** (pre-existing `planrun` `TestHealStale`)~~ — **STRUCK 2026-08-17 (phase 2):** measured false. `TestHealStale` passes in <0.1s, and `make test` completes green in ~49s once `internal/toolproc`'s two 3s stub-spawn waits are raised (they were the only real local failure — load-sensitive budgets under `go test ./...`, green in isolation and in CI). Phase 3+ executors can and should run `make test`.
- **Migrations:** next free number assumed 0052; executor checks `ls internal/store/migrations | tail` before committing (another branch may take it).
- **Micro-plans (Phase 4) is the only greenfield phase** — nothing in Go writes workspace task dirs today (`taskcap` is storage-only, `wsingest` read-only except the checkbox tick). It ships behind `SWARMERY_MICRO_PLANS` (default on, env escape hatch).

## Definition of Done

- One `Spawner`, one adoption watcher, one single-flight registry; the five `tail()`s, four `newUUID()`s and three `adopt.go`s are gone; per-engine argv table tests green.
- Every run (board, phase, plan) draws from one global slot pool (`SWARMERY_MAX_RUNS`); worktree accounting counts all three surfaces; plan↔phase exclusion is bidirectional.
- The plan sessions panel lists phase-run, plan-run, AND inferred interactive sessions with source badges; phase/plan runs can no longer mint captured cards from their own work.
- A board card dispatched with micro-plans on yields a workspace task dir whose checkboxes/Completion Report drive the same Plans-page rendering as any plan; the card links to it.
- Phase runs can opt into verification; the verdict surfaces through `phasediag` outcomes/blockers, not a parallel status; the economics "retried" metric reads `retry_count + verify_retry_count`.
- Each phase merged to `main` via its own PR; conventional commits; `go vet` + targeted package tests green; `npm run build` green for UI-touching phases; coverage floor 70% respected.
