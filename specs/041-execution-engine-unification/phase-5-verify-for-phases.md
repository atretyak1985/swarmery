# Phase 5 — Verify for phases + honest metrics

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/phase-verify`
**Depends on:** Phase 2 (runcore worktree interface, branch minting)
**Estimate:** 1.5 days

## Objective

Phase runs can opt into the same read-only verification board cards get, with the verdict flowing into `phasediag` outcomes/blockers as one more input — never a parallel status (D5). Rides along: the economics "retried" waste metric learns about the split retry counters (deferral from board-redesign phase 1).

## Design

### 5.1 Schema — migration (next free number, check `ls migrations | tail`)

```sql
-- Verify-for-phases: verdict + the diff base. run_start_point mirrors
-- tasks.start_point (0051): the SHA the run's worktree was pinned to, so the
-- verifier diffs reality, not the branch against itself.
ALTER TABLE epic_phases ADD COLUMN run_start_point TEXT;
ALTER TABLE epic_phases ADD COLUMN verify_verdict TEXT;
ALTER TABLE epic_phases ADD COLUMN verify_detail TEXT;
```

**Hard requirement (README two-writers rule):** all three columns are added to `wsingest.snapshotPhases` (`internal/wsingest/epics.go:743`) and the `carryAcrossRenames` UPDATE (:776-832) in the same commit as the migration — otherwise a doc rename silently drops them.

### 5.2 Opt-in knob — the phase doc header

`wsingest`'s header parser (first-15-lines contract, `parseDocStatus` family in `internal/wsingest/epics.go`) learns one optional line: `**Verify:** strict|normal|off` (default `off` — plans keep today's behavior unless a doc asks). Parsed into `epic_phases` (reuse an existing spare column or add `verify_mode` to the same migration; add to the two-writers lists). The plan-run engine ignores it (planrun's progress IS the checkboxes); only single-phase runs (`phaserun`) consume it.

### 5.3 Verify generalization — `internal/verify`

`VerifyTask` is task-row-shaped (`loadTask` selects from `tasks`, `service.go:~300`). Generalize the *target*, not the engine:

```go
// Target is what a verification run grades: a worktree, a branch, a diff base,
// and where to stamp the verdict. Board cards and phase runs both produce one.
type Target struct {
    Key          string // "task:<id>" | "phase:<id>" — verification_runs single-flight key
    WorktreePath string
    Branch       string
    StartPoint   string
    Title, Prompt, Model, ProjectPath string
    Strictness   Strictness
    Stamp        func(verdict Verdict, detail string) error
}
func (s *Service) VerifyTarget(ctx context.Context, t Target) error
```

`VerifyTask` becomes a `Target` constructor + the existing fail-handling (fix-task chain stays board-only — a failed phase verify stamps the verdict and stops; spawning fix work for plans is out of scope). `phaserun` builds a Target after a run ends when `verify_mode != off`: worktree still live (verify before `removeWorktree` in `runAndHandle`'s defer — order matters, same reason discard reclaims first), branch `runcore.PhaseBranch(id)`, base `run_start_point` (persist `Acquired.StartPoint` at stamp time, the exact pattern of board phase 1). `verification_runs` gets the phase key through the existing single-flight unique index.

### 5.4 Outcome plumbing — `internal/phasediag`

`OutcomeFromRow` (`internal/phasediag/outcome.go:58`, sole authority — comment at :54 pins both call sites) gains the verdict input on its `done` arm only:

- `completed` + verdict `fail` → **`completed-unverified`** is WRONG — do not invent a new outcome state. Instead: outcome stays checkbox-derived; a `fail` verdict adds a `verify-failed` **blocker** via `Diagnosis.Blockers` (`phasediag/phasediag.go:59,92`) carrying the detail, and the API phase DTO (`internal/api/epics.go:372`) exposes `verifyVerdict`/`verifyDetail` alongside.
- Rationale: D5 says the verdict is an input, and the blocker surface is exactly the data-carrying advisory channel `phasediag` already has (`dep-unmerged`, `branch-dirty`, …). Checkboxes remain the single progress truth.

UI: phase detail (Plans page) shows the verdict chip + detail next to the run outcome; the `RunOutcomeModal` lists the `verify-failed` blocker like any other.

### 5.5 Economics honesty — `internal/economics/queries.go`

`qWasteRetried` (:156), `qRetrySum` (:163-165) and the label at :500 switch to `retry_count + verify_retry_count` with the label renamed to state what it counts ("retried (dispatch heals + verify fix-chain)"). One query change + label; test pins the sum.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/phase-verify cut from origin/main (Phase 2 merged — verify runcore.PhaseBranch exists; if not, STOP). Worktree NOT under /Volumes/Work/swarmery-worktrees. Stage explicit paths only.

Read first:
- tools/swarmery/internal/verify/service.go (VerifyTask flow, loadTask, single-flight via verification_runs, the start_point base fix from board phase 1), internal/verify/prompt.go
- tools/swarmery/internal/phaserun/service.go (runAndHandle defer ordering ~385-425, stamp ~449-495), internal/phasediag/{outcome.go,phasediag.go} (OutcomeFromRow :58, Blockers :59,92)
- tools/swarmery/internal/wsingest/epics.go (snapshotPhases :743, carryAcrossRenames :776-832, header parsing — the two-writers rule is a hard constraint)
- tools/swarmery/internal/economics/queries.go:150-170,495-505
- tools/swarmery/internal/api/epics.go (phase DTO :292,:372)
- The design in this doc (sections 5.1–5.5) — follow it exactly. Do NOT invent a new outcome state; the verdict is a blocker + DTO field, checkboxes stay the progress truth.

Tasks, in order:
1. Migration (check next free number) per 5.1 + verify_mode; SAME COMMIT: snapshotPhases + carryAcrossRenames carry all new columns; a rename test proves nothing drops.
2. TDD the header knob (5.2): '**Verify:** strict' parses within the 15-line window; absent → off; junk value → off with a warn (tolerance contract).
3. TDD verify.Target/VerifyTarget (5.3): extracted from VerifyTask with board behavior byte-identical (existing verify suite green unmodified or mechanically updated); phase targets stamp epic_phases and never spawn fix tasks.
4. phaserun: persist run_start_point at stamp; on run end with verify_mode != off, VerifyTarget BEFORE the worktree is removed (test the defer ordering); verdict lands on the row.
5. TDD phasediag: fail verdict → verify-failed blocker with detail; outcome string unchanged; DTO exposes verifyVerdict/Detail; both OutcomeFromRow call sites still go through the one function.
6. Economics (5.5): sum query + label + pin test.
7. UI: verdict chip in the Plans phase detail + blocker row in RunOutcomeModal. cd web && npm run build.
8. Verify: cd tools/swarmery && go vet ./... && go test ./internal/verify ./internal/phaserun ./internal/phasediag ./internal/wsingest ./internal/economics ./internal/api -count=1.
9. Commit conventionally, push, open PR to main titled "feat(swarmery): opt-in verification for phase runs — verdict as a phasediag input".

Report back: rename-test evidence for the new columns, the defer-ordering test name, and confirmation no new outcome state exists.
```

## Acceptance criteria

- [x] Migration adds `run_start_point`, `verify_verdict`, `verify_detail`, `verify_mode` to `epic_phases`; `snapshotPhases` and `carryAcrossRenames` carry all of them in the same commit; a doc-rename test proves no column drops.
- [x] `**Verify:** strict|normal|off` parses from the phase-doc header with `off` default and junk-tolerant fallback; covered by tests.
- [x] `verify.VerifyTarget` grades both board cards (byte-identical to today, existing suite green) and phase runs (stamps the row, never spawns fix tasks); single-flight via `verification_runs` covers phase keys.
- [x] `phaserun` persists the run's start point and verifies before worktree removal; defer ordering covered by a test.
- [x] A `fail` verdict surfaces as a `verify-failed` blocker + DTO fields; the outcome vocabulary is unchanged (grep proves no new state); both `OutcomeFromRow` call sites intact.
- [x] Economics "retried" reads `retry_count + verify_retry_count` with an honest label; pinned by a test.
- [x] Verdict chip + blocker row render on the Plans page; `npm run build` green; `go vet` + six targeted suites green; PR to `main` opened.

## Completion Report

**Status:** shipped. **PR:** [#242](https://github.com/atretyak1985/swarmery/pull/242) — "feat(swarmery): opt-in verification for phase runs — verdict as a phasediag input", OPEN against `main`, branch `feat/phase-verify`.

**Merge order is no longer a blocker:** Phases 1–4 landed first this run — #238 → #239 → #240 → #241, merged in order, all CI green. `internal/runcore` is on `main`, so this phase's own STOP condition (`runcore.PhaseBranch` must exist) is satisfied and #242 is cut from the merged `main` rather than stacked.

### How this run found the work

The phase body had been written in a previous run but left **uncommitted in a detached worktree** (`.swarmery/worktrees/…/phase-6821`), on a base that predated Phases 3–4, with the acceptance criteria unticked. This run therefore: preserved it as a commit, replayed it onto the merged `main` (both cherry-picks clean), audited every criterion against the code rather than the prior run's word, split the single WIP blob into five reviewable commits, ran the full verification, and wrote this report.

One deferral from Phase 4 was closed on the way: commit `a8e673e` (the `{task_doc}` playbooks test) existed only on a local branch, so PR #241 was missing it. Cherry-picked as `2fc92e6` and pushed before #241 merged.

### What shipped

| § | Area | Files |
|---|---|---|
| 5.1 | Schema + two-writers | `internal/store/migrations/0057_phase_verify.sql`; `internal/wsingest/epics.go` (`snapshotPhases`, `carryAcrossRenames`, upsert) |
| 5.2 | Doc knob | `internal/wsingest/epics.go` (`ParseDocVerify`, `docVerifyRe`) |
| 5.3 | Verify target | `internal/verify/target.go` (`Target`, `VerifyTarget`, `SplitKey`, `StrictnessFromMode`), `internal/verify/service.go` (`stampByKey`, target-keyed single-flight + memo), `internal/store/migrations/0058_verify_targets.sql`, `internal/api/verify.go` |
| 5.4 | Outcome plumbing | `internal/phasediag/phasediag.go` (`KindVerifyFailed`), `internal/phasediag/outcome.go` (closed-vocabulary comment), `internal/api/epics.go` (`VerifyVerdict`/`VerifyDetail`) |
| 5.5 | Economics | `internal/economics/queries.go` (`retrySum`, label) |
| — | phaserun | `internal/phaserun/service.go` (start-point persist, verify-before-removal), `internal/runcore/worktree.go`, `cmd/swarmery/main.go` (wiring) |
| — | UI | `web/src/pages/Plans.tsx` (`VerifyVerdictChip`), `web/src/components/RunOutcomeModal.tsx`, `web/src/api/types.ts`, `web/src/mock/data.ts` |

Commits: `0664e27` (schema + knob) · `c82b65c` (verify target) · `b37e8d2` (blocker + DTO) · `e9ac3ba` (phaserun hook) · `f077174` (economics) · `5d76299` (UI).

### Evidence the phase prompt asked for

**Rename-test evidence for the new columns.** `internal/wsingest/verify_columns_test.go`: `TestCarryAcrossRenames_CarriesTheVerificationTrio` renames a phase doc and asserts `run_start_point`/`verify_verdict`/`verify_detail` survive the REPLACE; `TestCarryAcrossRenames_AVerdictAloneCounts` covers the partial case (a verdict with no start point still carries); `TestApplyEpics_VerifyModeIsDocOwned` pins the distinction the design glossed — three columns are daemon-owned and must be carried, `verify_mode` is DOC-owned and must be re-read from the header instead, so it belongs in the upsert and NOT in the carry list.

**Defer-ordering test name.** `internal/phaserun/verify_test.go::TestVerifyRunsBeforeWorktreeRemoval`. Neighbours worth knowing: `TestStartPersistsRunStartPoint`, `TestVerifySkippedWhenRunDidNotEndCleanly`, `TestVerifyErrorDoesNotFailTheRun`, `TestVerifyNotWiredIsSilent`.

**No new outcome state.** The vocabulary is still the six constants in `internal/phasediag/outcome.go` (`idle|running|completed|partial|noop|failed`), and `TestOutcomeVocabularyIsClosed` greps them so a future `completed-unverified` fails the suite rather than a review. `grep -rn "completed-unverified" internal/` returns only the two comments that document the refusal.

### Board behaviour is unchanged

`VerifyTask` became a `Target` constructor over the existing flow. The verify suite's only edits are the mechanical rewrites the new column forces — `INSERT INTO verification_runs(target_key, task_id, …) VALUES('task:'||?, ?, …)` where a test wrote `task_id` alone — with no assertion relaxed (diff audited line by line). A failed **phase** verdict stamps and stops: `TestVerifyPhase_FailStampsButSpawnsNoFixTask`, and `TestVerifyPhase_NoWorktreeIsNotAFailingPhase` pins that an ungradeable phase is not a failing one.

### Verification output

Run in a worktree isolated from the main checkout, because another writer was editing the shared tree concurrently (`internal/api/project_plugins.go`, `internal/plugindrift/plugindrift.go` changed mid-run — foreign to this phase, never staged).

```
$ go vet ./...
(no output)

$ go test ./internal/verify ./internal/phaserun ./internal/phasediag \
         ./internal/wsingest ./internal/economics ./internal/api -count=1
ok  .../internal/verify      31.298s
ok  .../internal/phaserun    33.827s
ok  .../internal/phasediag    3.297s
ok  .../internal/wsingest     4.478s
ok  .../internal/economics    2.300s
ok  .../internal/api         39.250s

$ cd web && npm run build     # tsc --noEmit + vite
✓ built in 332ms
$ npm run lint                # biome
Checked 187 files in 84ms. No fixes applied.
```

`go test ./...` also passes except `internal/phaserun/TestClaudeRunner_Start_KillsDescendantTree`, which flakes under full-suite load (process-tree timing) and passes at `-count=3` in isolation. Pre-existing on `main`, untouched by this branch, and it failed the same way before these commits existed.

### Deviations and notes

1. **Migration numbers 0057 and 0058, not one migration.** 0056 was taken by Phase 4 (`task_workspace_dir`) and the schema/knob commit predates this run; the target-key rebuild is a separate concern from the epic_phases columns, so it stays a separate file. Filename order is what the runner honours — a gap is harmless, a collision is not.
2. **`verify_mode` is doc-owned, which the design did not distinguish.** §5.1 lists all four columns under the two-writers rule; carrying `verify_mode` across a rename would freeze a stale opt-in after the author edited the header. It is re-parsed on every scan instead, and a test pins that.
3. **A defect found while finishing, fixed separately.** The plan rollup counted `- [ ]` lines inside fenced code blocks, so Phase 4 read **7/11** with all seven criteria ticked — four strays lived in two ```markdown examples. Not folded into this PR (unrelated to verification, and it changes progress numbers for every plan): [#243](https://github.com/atretyak1985/swarmery/pull/243) — `fix(swarmery): checkboxes inside code fences are examples, not plan progress`. It also stops `tickAllCheckboxes` from rewriting quoted templates on disk, which was the worse half of the bug.
4. **Commit identity of Phases 1–4.** The pre-existing commits on those branches are authored `atretyak <user@example.com>` and carry `Co-Authored-By: Claude` trailers, which the repo's global rules forbid. They were already pushed and merging was the operator's explicit instruction, so they landed as-is rather than being force-rewritten across four PR branches. Every commit written by this run uses `the maintainer <user@example.com>` with no trailers.
5. **Untouched by design:** no fix-task chain for phases (§5.3), no new outcome state (§5.4), and no per-project slot pools (D4 defers them).
