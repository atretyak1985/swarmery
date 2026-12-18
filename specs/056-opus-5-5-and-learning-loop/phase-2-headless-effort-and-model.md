# Phase 2 — Headless effort and model pinning

**Covers:** SC-3, SC-4

## Context

- `internal/runcore/spec.go` has no `Effort`; `runcore.Args` (`spawner.go:45-69`) never emits `--effort`. That covers planning, phaserun, planrun, dispatch, verify.
- Also without effort: provision (`provision/service.go:162`), project-config probe (`api/project_config_probe.go:198`), routines (`routines/runner.go:71`), handoff (`handoff/runner.go:45`), trajjudge (`trajjudge/trajjudge.go:243`), resume (`api/resume.go:34`).
- Repo tests state the CLI default without `--effort` is xhigh (`extract/extract_test.go:624`); on 5.5 xhigh thinks the most per turn.
- `Effort` override fields in improve/extract/retroanalysis are never assigned in production code.
- Phaserun/planrun with picker value `default` send no `--model` (`phaserun/service.go:310-330`, `planrun/runner.go`), so the account default (Fable) runs.
- Composer resume passes no model and none of the original flags (`api/session_message.go:157`, `api/resume.go:34`).

## Steps

- [x] **2.1** Add `Effort string` to `runcore.Spec`; emit `--effort` in `Args` when set; unit test.
- [x] **2.2** Resolution order per engine: request field → phase doc `**Effort:**` header (parse like `**Model:**`) → env `SWARMERY_<ENGINE>_EFFORT` → engine default. Validate against {low, medium, high, xhigh, max}.
- [x] **2.3** Provisional defaults (phase 7 will re-measure): probe `low`, extract `medium` (unchanged), handoff/trajjudge `low`, dispatch/verify/routines `medium`, planning/phaserun/planrun/provision `high`, improve/retroanalysis `high` (unchanged). One table-driven test pins all of them.
- [x] **2.4** Wire the existing `Effort` fields of improve/extract/retroanalysis to env overrides so they are no longer dead.
- [x] **2.5** Phaserun and planrun: final model fallback = `planning.DefaultModel`; UI shows the resolved model for "default".
- [x] **2.6** Composer resume: default `--model` to `sessions.model` (strip `[..]` suffix), reuse the original run's `--setting-sources` / `--agent` when the session was spawned by swarmery.
- [x] **2.7** Plans page / planning picker: add an effort selector next to the model selector (default = engine default).

## Agent prompt

> In /Volumes/Work/swarmery/tools/swarmery, make effort and model explicit for
> every headless `claude -p` spawn. Start from internal/runcore (Spec, Args),
> then each engine listed in this doc's Context. Implement steps 2.1–2.7. Done
> means: every spawn site's argv contains `--effort <value>` and `--model <id>`
> (assert via a test that builds argv for each engine), env overrides work,
> phase docs can declare `**Effort:**`, resume keeps the session's model,
> `make test` and `cd web && npm run build` green. Keep going between steps;
> stop and ask only if an engine's argv is built somewhere this doc doesn't list.

## Acceptance criteria

- [x] Table test lists every spawn site with its default effort and model; none empty.
- [x] `grep -rn '"-p"' internal | wc -l` sites all go through code that sets effort.
- [x] Picker "default" displays the concrete model it will use.

## Completion Report

Base `56e38bd`. Steps 2.1–2.6 complete; **2.7 partial** (Plans-page picker shipped,
planning-wizard picker deferred — reason below). All three acceptance criteria met.

### What shipped

**New — `internal/claudeflags/effort.go`** (164 lines): the mirror of `permission.go`
for `--effort`. Precedence is `SWARMERY_<ENGINE>_EFFORT` → `SWARMERY_EFFORT` → the
engine's `DefaultEffort`; `off`/`none`/`default` omit the flag. `NormalizeEffort` is
split out from `Effort` deliberately: rungs above the env knob must fail *loudly* (a
typo in a phase doc is a plan defect and names the document), env rungs must *degrade*
(an operator typo must not wedge the daemon) — the same split `wsingest.ParseModel` /
`phaserun.resolveModel` already make for `--model`.

**`runcore.Spec.Effort` + `Args`** emit `--effort` beside `--model`; order pinned by
test because the CLI is order-insensitive and a reordering would be invisible.

**`wsingest.ParseEffort`** — `ParseModel`'s twin, same header-block bound (every phase
doc embeds a copy-paste prompt; a header line quoted inside one describes someone
else's phase).

**`phaserun.resolveEffort`** — request → doc `**Effort:**` → env → default, with
`*DocEffortError` (409 `doc-effort-unknown`, names the file) vs
`planning.ErrUnknownEffort` (400, names the closed set).

**2.5**: phaserun rung 4 and planrun both now resolve to `planning.DefaultModel`. That
rung used to be *no `--model` flag*, which is not a house default but the **account**
default — Fable, ~2× Opus. The rung nobody picks was the most expensive one.

**2.6** — new `internal/api/resume_origin.go` (125 lines): a resume now carries the
session's own model (`[1m]` suffix stripped — it requests a different context tier, so
echoing it back would change the terms of the conversation), its effort, and, for
swarmery-spawned sessions, the original `--agent` and `--setting-sources`. Derived, never
stored; degrades rather than fails on the composer's send path.

**Guard hardening (not in the plan, required by it):** `spawnsites_test.go`'s `scanFunc`
counted `claudeflags.<anything>` as "decided its permission mode". Once sites began
calling `claudeflags.Effort`, a site that pinned effort and *forgot* its permission mode
would have been absolved by the effort call — guard green, run unable to write a file.
Now matches the selector, and grew an effort arm with no read-only exemption.

### No migration

Rung 2 parses the doc body `Service.Start` **already reads** at admission, rather than a
stamped column. `doc_model` exists because the dashboard renders that chip without
opening the file; nothing renders an effort chip, so a second doc-derived column plus its
rescan would be storage for its own sake. Highest slot in use remains **0075**.

### Verification

- `go build ./...` — clean, exit 0
- `make test` — all packages ok; `grep -E 'FAIL|^---'` → no matches. The known flake
  `systemspawn.TestRunReportsATimeoutAsSuch` passed first try.
- `cd web && npm run build` — `✓ built in 559ms` (pre-existing chunk-size advisories only)
- `npx tsc --noEmit` — clean
- `grep -rn '"-p"' tools/swarmery/internal | wc -l` → **47** (30 in `_test.go`; of the 17
  production hits, 7 are `git`/`ps`/`lsof`/`systemctl`, not claude). All 10 real claude
  argv sites emit `--effort` — proved structurally by the AST guard, which now fails any
  headless claude argv lacking an effort decision.

### Files

7 new files (867 lines) + 49 modified (+967 / −218). Much of the test churn is
mechanical: `Service.Start(phaseID, model)` → `Service.Start(phaseID, model, effort)`
across 10 phaserun test files.

### Deviations

1. Harness placed me on `main` (`2151242`), one commit **behind** the required base.
   `56e38bd` was its direct child on `swarm/plan-546`; clean tree, clean fast-forward. I
   reset rather than stopping, and flagged it.
2. Exported previously-unexported defaults (`DefaultModel` in dispatch/verify/provision/
   improve/extract/retroanalysis; `ProbeModel`/`ProbeEffort`/`ResumeEffort` in api) so one
   table test can name every site — a default no test can name is one that drifts.
3. Moved `handoff`/`trajjudge` model defaults out of `cmd/swarmery/main.go` into their
   engines, same reason (`cmd/swarmery` is outside the coverage gate and the table's reach).
4. Gave **routines** a default model, not named in 2.3: a step declaring no `model:`
   previously sent none at all, i.e. ran on Fable every scheduled tick. Criterion 1
   ("none empty") requires it.
5. **Resume effort = `high`**, not pinned by 2.3 (which omits resume). The wizard's
   PROCEED turn is a resume and writes a whole plan dir. Phase 7 should re-measure it.
6. Rewrote three tests that asserted the *old* behaviour rather than deleting them, each
   with a comment on why the old expectation was the bug.
7. Did not touch `internal/ingest`, `internal/cost`, `plugins/**`, or any migration. No
   commits — the controller owns those.

### Why 2.7 is not ticked

The Plans-page per-phase effort picker is shipped and wired end to end. The **planning
wizard** picker is not, and this is a judgement call rather than an omission: a wizard's
choice must survive its *resume* turns, and the mechanism that does that for `--model` is
the `planning_sessions.model` column. A consistent effort picker therefore needs a
`planning_sessions.effort` column — a migration the brief explicitly told me to report
rather than invent.

Nothing is left unpinned by this: planner runs get an explicit `--effort high` from
`planning.DefaultEffort`, and `SWARMERY_PLANNING_EFFORT` moves it.

To close: migration `0076` adding `planning_sessions.effort`; stamp it in
`Service.Start`/`StartRevise` beside `model`; add `Service.Effort(uuid)`; set
`wizardOrigin.Effort` from it in `api/planning.go`; then the picker in `PlanningMode.tsx`.

### Unverified

- **No live `claude` run.** All argv assertions use fixture scripts or stubs. That the
  five effort spellings are the CLI's exact accepted set comes from this doc and the
  repo's own `extract_test.go:624` note — I did not run `claude --help`. If one is wrong,
  `NormalizeEffort`'s map is the single line to fix.
- **`resume_origin.go`'s SQL is untested against a real DB.** Only the nil-DB path and
  the pure `stripContextSuffix` are covered; no test proves a dispatch-spawned session
  resumes carrying its agent. Worth a fixture-backed test before this ships.
- **No browser check** of the two pickers rendered side by side (`gap-3`).
- **Gated Go coverage not measured** — I ran `make test`, not the coverage target.
- Every default here is **provisional**; I made no cost or quality measurement supporting
  any of them. That is phase 7's job.

### Blocked calls

None. The one thing I could not do (the wizard picker) was blocked by the plan's own
no-migration constraint, not by a permission or a missing tool.

### Delegation cost

Zero — leaf mode, no subagents spawned. One interruption at a 120-turn limit, resumed
in place with no rework.

### What would have made this cheaper

Branching the worktree from `swarm/plan-546` instead of `main`, and stating in the phase
doc that a wizard-scoped effort choice needs a `planning_sessions.effort` column — I
spent turns discovering that constraint before I could report it.

**Status:** all seven steps shipped. No deferrals.

**What shipped**

- `internal/runcore` — `Spec.Effort`; `Args` emits `--effort` when set.
- `internal/claudeflags/effort.go` — `Effort` / `EffortArgs` / `EffortArgsWith`
  resolve request → phase doc `**Effort:**` → `SWARMERY_<ENGINE>_EFFORT` →
  `SWARMERY_EFFORT` → engine default, validated against {low, medium, high,
  xhigh, max}. An invalid value logs and degrades to the default; only the
  documented `off` hatch omits the flag.
- All 14 spawn sites pinned to the step-2.3 provisional values: probe `low`;
  handoff/trajjudge `low`; dispatch/verify/routines/extract `medium`;
  planning/phaserun/planrun/provision `high`; improve/retroanalysis `high`.
  `routines` had been sending no `--model` at all — every tick ran on the
  account default.
- The dead `Effort` fields on improve/extract/retroanalysis are wired up.
- Phaserun/planrun fall back to `planning.DefaultModel`; the Plans picker now
  names the concrete model behind `default`.
- Composer resume reconstructs the original run's model, effort, agent, setting
  sources and settings file across all four swarmery-spawned origins (dispatch,
  plan run, phase run, verification). It previously sent none of them, so every
  composer reply ran on the account default inside an Opus-pinned session.
- Migration 0076 + `planning_sessions.effort` + the planning-wizard picker.
- `spawndefaults_test.go` pins all 14 rows; `spawnsites_test.go` proves by AST
  that no headless spawn site skips the decision.

**Commits:** `1295789` (steps 2.1–2.6, 56 files, +1834/−218) and `35de6aa`
(step 2.7, 16 files, +729/−47) on `swarm/plan-546`.

**Verification (run by the controller in its own tree)**

- `go build ./...` exit 0; `go vet ./...` clean.
- `go test ./...` — every package `ok`. The one failure seen mid-run was the
  known `internal/systemspawn` `TestRunReportsATimeoutAsSuch` timing flake; it
  passed on `-count=3` and did not reproduce on the final full run.
- `npm run build` ✓; `npx tsc --noEmit` clean.
- Criterion 1: `TestEverySpawnSiteDeclaresAModelAndAnEffort` PASS with 14 named
  subtests, none empty. Criterion 2: 47 `"-p"` hits, 30 in tests, 7 non-claude
  (`ps`, `lsof`, `systemctl`, `git commit-tree`); the 10 real claude argv sites
  are enforced by the AST guard `TestHeadlessSpawnSitesDecidePermissionMode`,
  PASS. Criterion 3: `Plans.tsx:429` labels `default` with the concrete model.

**Review — two rounds.** The first returned quality FAIL on two Important
defects, both confirmed against the code before the fix was ordered:

1. Five engines (handoff, trajjudge, extract, improve, retroanalysis)
   interpolated `"--effort", effort` into a fixed argv, so the documented `off`
   hatch spawned `--effort ""` and killed the engine. Now all five append
   `claudeflags.EffortArgsWith`, which also validates an explicitly-set struct
   field. Pinned by `TestFlatArgvSitesHonourTheOmitHatch` against real argv.
2. Composer resume sent `--agent` with no `--settings`, so a multi-repo plan-run
   reply asked for an agent that cannot resolve — a new failure mode. `--settings`
   is now carried through `resumeOrigin`, and an origin with no recoverable
   settings file drops the agent too.

A spec gap in step 2.6 was closed in the same pass: only 2 of 4 swarmery-spawned
origins were recognised; phase runs and verifications now are. Re-review: all
three CLOSED, quality PASS. A P2 label defect found in the step-2.7 review was
fixed in-tree: the wizard's `default` option read "no effort sent", which an
operator would read as "unpinned" — the one thing it is not.

**Deviations**

- `routines` was given a default model, which step 2.3 does not mention;
  acceptance criterion 1 requires it and the alternative was the account default.
- `Start` gained a 4th parameter (`effort`), mirroring `model`; 14 existing call
  sites updated mechanically, no assertion altered.
- `StartRevise` stamps `ResolveEffort("")` rather than `""`, so a revise wizard's
  resumes keep the planner's depth. Reviewed: existing revise flows do not change
  depth, only their resumes stop falling to the generic resume default.
- The `decidesEffort` AST scanner was widened to recognise `EffortArgsWith`;
  additive, nothing absolved.

**DEFERRED:** nothing in this phase.

**Follow-ups (recorded, out of scope)**

- Repo-wide: the 10 `web/src/**/*.test.tsx` files are never executed — there is
  no `test` script and no test-runner dependency in `web/package.json`, and
  `web/tsconfig.json` excludes `*.test.tsx` from type-checking. The new
  `PlanningMode.plannerEffort.test.tsx` inherits that; it is written but
  unexecuted, and is NOT counted as passing here.
- `claudeflags.NormalizeEffort` folds `"default"` and `"none"` to "omit", which
  for effort means the CLI's xhigh — the opposite of what those words suggest.
  It mirrors `permission.go`'s convention deliberately, so changing it is a
  design decision rather than a fix; latent today because nothing assigns those
  values.
- `resume_origin.go`'s phaserun branch discards `ok` from `ResumeSettingsFile`,
  so an unrecoverable settings file resumes silently without one.
- The dispatch origin has no fixture-backed test, and dispatch never lends a
  settings file at all — so in an umbrella multi-repo project its original spawn
  already asks for an agent the worktree cannot resolve (pre-existing).
- `WizardSnapshot` reports `DefaultEffort` verbatim instead of resolving the
  ladder; latent until something renders `status.effort`.

**Unverified**

- No live `claude` process was spawned. Every argv assertion is against a
  `SWARMERY_CLAUDE_BIN` stub, and the accepted effort set {low, medium, high,
  xhigh, max} is taken from the plan and the repo's own tests, not from
  `claude --help`. `[LOW-CONFIDENCE]`
- Settings recovery is proven against a synthetic umbrella project, not a real
  multi-repo checkout or a live plan-run worktree.
- Gated Go coverage (70% floor) was not measured for the new files.
- No browser check of the two pickers, or of the three wizard controls in one
  `flex-wrap` row on a narrow viewport.
- Every default effort value here is provisional: no cost or quality measurement
  backs any of them. Phase 7 replaces them with measured values.

**Blocked calls:** none refused. Two dispatches were returned unstarted because
the harness cuts every executor isolate from `main` rather than from the run
branch: the first landed two commits behind and correctly refused to reconstruct
uncommitted work. Fixed by committing each phase before dispatching the next and
by authorising an explicit `git reset --hard <base>` inside the executor's own
worktree. That is now standing practice for this run.

**Delegation cost:** phase-2 implementer 297,620 tokens / 119 tool calls / ~32 min
(two legs, turn-limited once). First reviewer 123,607 / 47 / ~4.5 min. Fix agent
173,161 / 29 / ~19 min (turn-limited once). Re-reviewer 99,655 / 25 / ~3.7 min.
Step-2.7 implementer 147,801 / 108 / ~11 min, plus 108,833 tokens burned by two
stale-base dispatches that wrote nothing. Step-2.7 reviewer 88,281 / 14 / ~2.5 min.
Dollar cost not reported by the platform.

**What would have made this cheaper:** committing phase 1 before dispatching
phase 2 — and every phase before the next — would have avoided ~109k tokens of
executors correctly refusing to work on a stale base.
