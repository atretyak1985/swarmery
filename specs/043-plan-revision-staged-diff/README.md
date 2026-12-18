# Plan Revision — re-open Planning Mode over a saved plan, apply as a reviewed diff

**Started:** 2026-08-11 · **Status:** archived

**Objective.** Let an operator revise a plan that is already saved in the workspace — because a phase got blocked, an executor could not do what the doc said, or review feedback changed the approach — by re-opening Planning Mode over that plan, and land the result only through an explicit, per-file diff review. Every change to a plan then carries provenance: who/what proposed it, why, when it was approved, and exactly which docs it touched.

**Provenance.** Idea: a swarmery user (gunnsteinn, 2026-08-11) reviewing a PR — "we automatically set the request flag server side… no way to see if it was a manual requested recheck or automated… is it possible to revise a plan? like maybe something got blocked or didn't work when executing and plan needs update?". Two distinct asks in one message: **plan revision** (the feature) and **transparency of automated vs. manual action** (the constraint the feature must satisfy). Code references below were read at `main@848c6e9`.

**Operator decisions (locked 2026-08-11):**
- **D1** = revision is a **re-opened Planning Mode session** over the saved plan (not a one-shot agent, not UI-only bookkeeping).
- **D2** = the session's output is **staged and shown as a per-file diff**; nothing on disk changes until the operator presses Apply.
- **D3 (assumption — NOT answered by the operator)** = the staged proposal lives **in the DB**, with the agent handing files over through a scratch directory outside the workspace tree. Rationale: writing into `plan/` on every agent turn would thrash the wsingest watcher (it watches the whole plan dir, `internal/wsingest/epics.go:489`), and only a DB row gives a per-file `base_hash` conflict guard. **Change point:** this assumption is contained in Phases 1–2; Phases 3–5 depend on the table shape, not on where the agent wrote its files.

## What exists today (and why revision does not)

- **Planning Mode is one-shot.** `internal/planning` runs a durable wizard (`planning_sessions` / `planning_turns`, migration `0034_planning_wizard.sql`). `Refine` (`internal/planning/state.go:513`) exists — but only *inside a live interview*. Once PHASE B fires, the session goes terminal (`StatusDone` + `plan_dir`, `state.go:235-280`) and there is no way back in.
- **The prompt hard-codes a NEW task dir.** `internal/planning/prompt.go` PHASE B orders the agent to write `workspace/working/<YYYY>/<MM>/<DD>/<slug>/plan/README.md` at **today's** date, and `validPlanDir` (`state.go:224`) enforces that shape. A revision must write back into the *existing* task dir — so revise needs its own prompt and its own completion sentinel, not a tweak of these.
- **Editing a saved plan is raw markdown, with no trace.** `PUT /api/epics/{taskId}/docs` (`internal/api/epics.go:504`) overwrites a doc; the Plans page exposes it as the Edit tab (`web/src/pages/Plans.tsx:1752` `DocEditor`). Nothing records who changed what or why — exactly the "manual or automated?" blind spot from the idea.
- **The daemon already knows a phase is stuck.** `internal/phasediag` derives `failed | partial | noop | completed` from run state + checkbox deltas (`internal/phasediag/outcome.go`), surfaced by `GET /api/epics/{taskId}/phases/{phaseId}/diagnosis`. That signal currently dead-ends in a modal; revision is the missing action on it.
- **Building blocks already in the tree:** `internal/textdiff.UnifiedDiff(aName, bName, aText, bText)` — the daemon's one canonical unified diff; `internal/sysedit` — the base-hash → `ErrConflict` → HTTP 409 `{disk_hash, base_hash, diff}` pattern (`internal/sysedit/sysedit.go:63-67,182-189`) to copy verbatim; `DiffBlock` — an exported unified-diff renderer (`web/src/pages/system/ItemDetail.tsx:76`).
- **Rename carry-over exists but is heuristic.** `carryAcrossRenames` (`internal/wsingest/epics.go:776-832`) moves run state onto a renamed doc only when the match is 1:1 *on seq*; a renumbered plan carries nothing and logs a warning. A revision that renumbers phases would therefore silently drop run history — so Apply must move `epic_phases.doc_path` explicitly, not lean on this heuristic.

## Key architecture decisions

1. **New package `internal/planrev`** owns revisions end to end: the store layer, the staging-ingest validation, and the atomic Apply. It does not import `internal/api`; `internal/planning` gains a thin hook into it (mirrors how `phaserun` is wired from `api`). Keeping it out of `internal/planning` matters because a revision outlives its session — the operator may Apply hours later.
2. **Revise sessions are ordinary planning sessions with a mode.** `planning_sessions` gains `mode TEXT NOT NULL DEFAULT 'plan'` (`plan|revise`) and `revise_task_id INTEGER`. The whole wizard machine — statuses, CAS guards, ingest-bus advance (`internal/api/planning.go:watchPlanningTurns`), history, `Answer`/`Refine`/`Proceed` — is reused as-is. Only the initial prompt and the PHASE B completion sentinel differ.
3. **Completion sentinel: `REVISION STAGED: <scratch dir>`**, parsed exactly like `PLAN SAVED:` (`state.go:203`) but validated against the scratch root instead of `planDirShapeRe`. A revise session that emits `PLAN SAVED:` is a protocol violation and must NOT be marked done.
4. **Scratch handoff, DB truth.** The revise prompt tells the agent to write full proposed file contents into `<scratch>/<relative-doc-path>` plus a `revision.json` manifest, and never to touch the real plan dir. On the sentinel the daemon reads the scratch dir, hashes the *live* docs into `base_hash`, inserts `plan_revisions` + `plan_revision_files`, and deletes the scratch dir. Scratch root: `filepath.Join(filepath.Dir(<db path>), "revisions", <session-uuid>)` — `store.DefaultDBPath()` (`cmd/swarmery/main.go:337`) is the anchor, so it is outside every workspace scanner path.
5. **Immutability of shipped work is enforced at staging, not at Apply.** A phase whose checkboxes are all ticked (the same derivation the Plans API uses, `internal/api/epics.go:151-160`) is rejected as a revision target the moment the proposal is ingested, so the operator never sees a diff they are not allowed to apply.
6. **Apply is all-or-nothing with pre-images.** Each file's previous bytes are stored in `plan_revision_files.pre_image` at Apply time; a failure mid-way restores every file already written. This also gives an operator-visible undo path later without new storage.
7. **Provenance is a first-class column set, not prose.** `origin` (`operator_revise` | `phase_diagnosis`), `session_uuid`, `reason`, `decided_by`, `decided_at`, plus the per-file action list. This is what answers the original complaint: for any plan change you can say whether an agent proposed it and a human approved it, and when.
8. **A revision never races a run.** Apply refuses while any target phase has `run_state='running'`, and starting a revise session refuses while a plan run is live for that epic (same spirit as `planrun.Start`'s `phaseRunActive` guard, `internal/planrun/service.go:602`).

## Phase sequencing

| # | Phase | Doc | Depends on | Repo | Parallelizable |
|---|-------|-----|------------|------|----------------|
| 1 | Revision storage + store layer | `phase-1-revision-store.md` | — | swarmery (tools/swarmery) | no |
| 2 | Revise-mode planning session + staging ingest | `phase-2-revise-session.md` | 1 | swarmery (tools/swarmery) | no |
| 3 | API: diff, apply, reject | `phase-3-revision-api.md` | 1, 2 | swarmery (tools/swarmery) | no |
| 4 | Dashboard: entry points, diff review, history | `phase-4-revision-ui.md` | 3 | swarmery (tools/swarmery/web) | no |
| 5 | Hardening, prune, docs, live dogfood | `phase-5-hardening-dogfood.md` | 4 | swarmery (tools/swarmery) | no |

**Critical path:** 1 → 2 → 3 → 4 → 5 (strictly linear — each phase's surface is the next one's input).

## Cross-cutting risks

- **Migration number collision.** `internal/store/migrations` ends at `0051_task_dispatch_truth.sql`, and the parallel runcore plan (`../execution-engine-unification/plan/`) also assumes `0052`. Phase 1 must run `ls internal/store/migrations | tail -3` first and take the next genuinely free number, updating every reference in its own doc and code consistently.
- **Two writers on `epic_phases`.** Anything Apply writes to `epic_phases` must survive the next wsingest rescan: `snapshotPhases` (`internal/wsingest/epics.go:743`) and `carryAcrossRenames` (:776) are the gate. Phase 3 changes `doc_path` explicitly *before* triggering a rescan for exactly this reason.
- **The watcher fires on plan-dir mtime** (`epics.go:489`). Apply writes several files; the rescan must be triggered once, after all renames and writes land, or the Plans page will render a half-applied plan for a beat.
- **Prompt drift.** The revise prompt duplicates protocol rules from `internal/planning/prompt.go`. Phase 2 must factor the shared PHASE A block into one constant used by both prompts — two divergent copies of the question protocol is a guaranteed future bug.
- **Coverage floor.** `swarmery-ci.yml` gates Go coverage at 70% excluding `cmd/swarmery`, `web`, `internal/docsfs`. `internal/planrev` is new Go code on the hot path of that gate — tests ship in the same phase as the code, never after.
- **`make test` hangs locally** (pre-existing `planrun` `TestHealStale`, unrelated to this work). Executors run targeted package tests (`go test ./internal/planrev/...`) plus `go vet ./...`, and say so in their Completion Report rather than claiming a green full suite.
- **swarmery-ci does not gate PRs into `dev`** — if a phase PR targets `dev`, the Go build/test/coverage job never runs; verify locally and state the verification output in the Completion Report.
- **Shared checkout, parallel sessions.** Other agents commit in this repo concurrently: stage explicit paths, work in an isolated worktree, and keep worktrees out of `/Volumes/Work/swarmery-worktrees` (the daemon's janitor sweeps foreign dirs there).

## Definition of Done

- From the Plans page, an operator can start a revision of a saved plan — from the plan header or from a blocked phase's diagnosis — answer the wizard's questions, and see a per-file unified diff of what the agent proposes.
- No file inside the plan dir changes until Apply; Reject leaves the plan byte-identical and records the rejection.
- Apply is atomic (all files or none), refuses on a stale `base_hash` with a 409 carrying the base→disk diff, refuses while a target phase is running, and never rewrites a phase whose checkboxes are all ticked.
- After Apply, the phase sequencing table has no dangling `depends_on`, every `Doc` cell resolves to a file that exists, every phase doc still ends with a `## Completion Report` stub, and run history survives phase renames/renumbering.
- The Plans page shows a revision history per plan: when, why, initiated by what (operator vs. phase diagnosis), approved by whom, and the exact list of docs changed.
- Each phase merged to `main` via its own PR with conventional commits; `go vet` + targeted package tests green; `npm run build` (incl. `tsc --noEmit`) green for the UI phase; the 70% Go coverage floor respected.
