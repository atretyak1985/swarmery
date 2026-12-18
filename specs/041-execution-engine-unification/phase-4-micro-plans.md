# Phase 4 — Micro-plans for board cards

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/board-micro-plans`
**Depends on:** Phases 2, 3
**Estimate:** 2 days

## Objective

A dispatched board card materializes a single-phase micro-plan in the workspace (D2: at dispatch, not at creation), giving board work the plans-flow honesty contract: acceptance checkboxes and a `## Completion Report` written by the executor into a doc, observed by wsingest, rendered by the Plans page. The card and the micro-plan are two views of one unit of work, joined by the card's external id. Behind `SWARMERY_MICRO_PLANS` (default on; `0` disables and restores today's behavior exactly).

**This is the only greenfield phase** — nothing in Go writes workspace task dirs today (`taskcap` is storage-only per its header `taskcap.go:1-18`; `wsingest`'s single write is the checkbox tick `tick.go:43`). Treat the writer as new API with the two existing filesystem writers as style guides: `api/epics.go:612-629` (`writePlanDocFile` backup discipline) and `api/epic_lifecycle.go:272-323` (card README status contract + archive move).

## Design

### 4.1 `internal/taskdir` (new) — the workspace writer

```go
// MintMicroPlan creates the task dir for a dispatched board card:
//   <ws>/<project>/workspace/working/YYYY/MM/DD/<slug>/
//     README.md                 — card README with the status line
//                                 upsertCardStatus expects (epic_lifecycle.go:284)
//     plan/README.md            — objective + the standard sequencing table with ONE row
//     plan/phase-1-task.md      — the micro-phase doc (see 4.2)
// slug = "card-" + externalID (lowercase); date = dispatch day. Idempotent:
// an existing dir (re-dispatch, verify fix chain sharing the external id) is
// returned as-is, never rewritten — the doc may already carry ticks.
func MintMicroPlan(wsRoot, project string, card Card, now time.Time) (taskDir string, err error)
```

Resolution of `wsRoot`/`project` mirrors how `wsingest` is configured in `cmd/swarmery/main.go` (workspace root + project slug mapping) — the writer takes them as arguments; wiring happens where wsingest's scanner is wired so both always agree on paths.

### 4.2 The micro-phase doc — generated, executor-completed

`plan/phase-1-task.md` template (embedded in `internal/taskdir`):

```markdown
# Phase 1 — <card title>

**Repo:** <project repo path>
**Branch:** swarm/<T-id>
**Board card:** <T-id>

## Objective
<card prompt, verbatim>

## Acceptance criteria
- [ ] The task described above is implemented and committed on `swarm/<T-id>` with the `Swarm-Task-Id: <T-id>` trailer.
- [ ] Verification verdict is `pass`, or the reviewer explicitly accepted the card from the Review lane.

## Completion Report
```

Deliberately two generic checkboxes, not an LLM decomposition of the prompt — deterministic, cheap, and the Completion Report is the part that carries meaning. The dispatch EXECUTION CONTRACT (`internal/dispatch/prompt.go`) gains one paragraph when micro-plans are on: the doc's absolute path, "tick the first checkbox and write `## Completion Report` in that doc before ending" — the same contract `internal/phaserun/prompt.go` already states, reuse its wording.

### 4.3 Dispatch integration — `internal/dispatch/service.go`

In `admit()` after the worktree CAS succeeds and before `runPlaybook`: `MintMicroPlan(...)`, store the dir on the card — migration `tasks.workspace_dir TEXT` (next free number; check `ls migrations | tail`) — and pass the doc path into the playbook vars as `{task_doc}` (new template var, added to the closed set in `internal/playbooks` with a parse-time default so existing playbooks don't error). Mint failure is logged and **non-fatal**: the run proceeds docless, exactly as today (the flag `SWARMERY_MICRO_PLANS=0` takes the same code path).

`runcore.LinkSession` (Phase 3) already links the run's session — but to the CARD's task row. Add the second link to the micro-plan's `workspace_task_id` once wsingest has ingested the dir (reconcile on run end, same parked shape).

### 4.4 Discovery + rendering

- wsingest discovers the dir via its existing fsnotify watch + 60s tick — **no direct row upsert** (one writer for rows stays the rule); the only concession: `taskdir` touches the watched `working/YYYY/MM/DD/` parent so fsnotify fires promptly.
- Plans page: micro-plans render like any plan (they are one). Add a `card` chip on the plan list row when the task dir came from a card (`tasks.workspace_dir` join), linking back to the board card; and on the board card (`TaskModal`), a `plan` chip linking to the Plans page entry.
- `discard` (`internal/api/tasks_review.go`) on a card with `workspace_dir`: archive the micro-plan dir via the existing lifecycle move (`epic_lifecycle.go` archive path), so a discarded card doesn't leave a zombie active plan.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/board-micro-plans cut from origin/main (Phases 2 and 3 merged — verify runcore.Slots and runcore.LinkSession exist; if not, STOP). Worktree NOT under /Volumes/Work/swarmery-worktrees. Stage explicit paths only.

Read first:
- tools/swarmery/internal/api/epic_lifecycle.go (upsertCardStatus :284, the archive move :298-323 — your README must satisfy the status-line contract, your discard hook reuses the move)
- tools/swarmery/internal/api/epics.go:600-640 (writePlanDocFile backup discipline)
- tools/swarmery/internal/wsingest/epics.go (parsePlan/phase table contract — your generated plan/README.md table must parse; CountCheckboxes; the two-writers rule in the plan README)
- tools/swarmery/internal/dispatch/{service.go (admit ~600-700, runPlaybook ~800),prompt.go}, internal/phaserun/prompt.go (the tick+report contract wording to reuse)
- tools/swarmery/internal/playbooks (closed template-var set — you are adding {task_doc})
- cmd/swarmery/main.go (wsingest wiring — where wsRoot/project mapping lives)
- The design in this doc (sections 4.1–4.4) — follow it exactly.

Tasks, in order:
1. TDD internal/taskdir.MintMicroPlan (section 4.1–4.2): creates the exact tree; README satisfies upsertCardStatus's status-line regex; plan/README.md's one-row table parses with wsingest's parsePlanTable (import it in the test or replicate its fixture harness); idempotent on an existing dir; slug/date shape pinned.
2. Migration tasks.workspace_dir (check next free number). Wire admit(): mint after the CAS, store the dir, non-fatal on error; SWARMERY_MICRO_PLANS=0 short-circuits to today's path (test both).
3. Add {task_doc} to the playbooks template-var closed set with an omit-if-empty default (existing playbooks parse unchanged — test); append the tick+report paragraph to the dispatch EXECUTION CONTRACT only when a doc exists.
4. Run-end reconcile: second LinkSession to the micro-plan's workspace_task_id once wsingest ingested it (test with a fake ingested row).
5. discard hook: a card with workspace_dir archives its micro-plan dir via the lifecycle move (test with a temp workspace).
6. UI chips both ways (Plans list 'card' chip ↔ TaskModal 'plan' chip). cd web && npm run build.
7. Verify: cd tools/swarmery && go vet ./... && go test ./internal/taskdir ./internal/dispatch ./internal/playbooks ./internal/wsingest ./internal/api -count=1.
8. Commit conventionally, push, open PR to main titled "feat(swarmery): dispatched cards materialize micro-plans — one honesty contract for all work".

Report back: the generated doc fixtures (paste one), how the wsingest parse-compat test is anchored, any place the two-writers rule forced a design change.
```

## Acceptance criteria

- [x] `taskdir.MintMicroPlan` produces a dir that wsingest parses into an epic with one phase and two checkboxes; the card README satisfies the lifecycle status-line contract; idempotent on re-dispatch; covered by tests using wsingest's own parser.
- [x] `admit()` mints at dispatch, stores `tasks.workspace_dir`, passes `{task_doc}` to playbooks; mint failure and `SWARMERY_MICRO_PLANS=0` both degrade to today's docless behavior; covered by tests.
- [x] The dispatched executor's contract instructs tick + `## Completion Report` in the doc (same wording family as phaserun's prompt); existing playbooks parse unchanged.
- [x] The run's session links to both the card row and the micro-plan's workspace task after ingest; covered by a reconcile test.
- [x] `discard` archives the micro-plan dir; no zombie active plans; covered by a temp-workspace test.
- [x] Plans list shows a `card` chip linking to the board; TaskModal shows a `plan` chip linking to the Plans page; `npm run build` green.
- [x] `go vet` + five targeted suites green; PR to `main` opened.

## Completion Report

**Status:** shipped. **PR:** [#241](https://github.com/atretyak1985/swarmery/pull/241) — "feat(swarmery): dispatched cards materialize micro-plans — one honesty contract for all work", OPEN against `main`, branch `feat/board-micro-plans`.

### Important framing — this run verified and completed already-landed work

The phase body had been implemented on `feat/board-micro-plans` before this run (commits `f627e5b`, `c392b7a`, `ce631e3`), but the acceptance criteria were unticked and this Completion Report was empty — the exact "work shipped, no evidence" gap the phase exists to close. This run therefore: re-verified every criterion against the code, found and closed one real coverage gap, ran the full verification, and wrote the evidence down.

The premise "Phases 2 and 3 merged" is **false for `main`**: `internal/runcore` does not exist on `main` (PRs #238/#239/#240 are all still OPEN). It is true for this phase's own branch, which is stacked on top of them — verified `runcore.Slots` and `runcore.LinkSession` both exist there before proceeding. **Phase 4 cannot merge until #238→#239→#240 land first.**

### What shipped

| Area | Files |
|---|---|
| Workspace writer | `tools/swarmery/internal/taskdir/taskdir.go` (`MintMicroPlan`, `Slug`, `Dir`, `PhaseDocPath`, `PhaseDocName`) |
| Migration | `tools/swarmery/internal/store/migrations/0056_task_workspace_dir.sql` |
| Dispatch | `internal/dispatch/service.go` (mint after CAS at `:709-732`, `microPlansEnabled()` `:695-698`, second `LinkSession` `:687`, `TaskDoc` into playbook vars `:890`), `internal/dispatch/prompt.go:25` (conditional contract paragraph) |
| Playbooks | `internal/playbooks/parse.go` (`task_doc` in `knownVars`), `internal/playbooks/render.go` (`Vars.TaskDoc`, `varMap`) |
| Discard | `internal/api/tasks_review.go:200,212-249` (`archiveMicroPlanDir`, reusing `moveTaskZone` working→archive, then repointing `workspace_dir`) |
| Chips | `internal/api/epics.go` (`cardExternalId`), `internal/api/tasks_board.go` (`planExternalId`), web Plans list + `TaskModal` |
| Tests | `internal/taskdir/taskdir_test.go` (8), `internal/wsingest/microplan_compat_test.go`, `internal/dispatch/microplan_test.go` (6), `internal/api/microplan_readme_test.go` (3), `internal/api/tasks_review_test.go` (+3 discard cases) |

**This run's commit:** `a8e673e` — `test(swarmery): pin {task_doc} in the playbooks closed set and leave the built-ins alone`.

### The gap this run closed

`{task_doc}` was added to the playbooks closed var set with **no test at the playbooks layer**. Task 3 of the phase prompt explicitly requires one ("existing playbooks parse unchanged — test"). Dispatch-level tests covered the wiring end-to-end, but nothing pinned the var itself. Added:

- `TestParse_TaskDocIsAKnownVar` — `unknownVar` does not flag it; a project playbook referencing `{task_doc}` parses.
- `TestRender_EmptyTaskDocCollapses` — a docless card renders `""`, not a literal `{task_doc}` in a live dispatched prompt.
- `TestBuiltins_ParseUnchangedByTaskDoc` — the three built-ins still parse and none references the var (the contract paragraph is appended conditionally instead).
- `TestRender_AllVars` extended to cover `task_doc`, so the test's name stays honest.

Mutation-checked: deleting `"task_doc": true` from `knownVars` fails `TestParse_TaskDocIsAKnownVar` with `task_doc flagged as unknown: "task_doc"`, so the test is anchored to the behavior and not to the type.

### Generated doc fixture (real output, `T-42`)

`plan/phase-1-task.md`:

```markdown
# Phase 1 — Fix the janitor sweep

**Repo:** /Volumes/Work/swarmery
**Branch:** swarm/T-42
**Board card:** T-42

## Objective

The janitor sweeps foreign dirs.
Make it skip dirs it does not own.

## Acceptance criteria

- [ ] The task described above is implemented and committed on `swarm/T-42` with the `Swarm-Task-Id: T-42` trailer.
- [ ] Verification verdict is `pass`, or a reviewer explicitly accepted the card from the Review lane.

## Completion Report
```

`plan/README.md` carries the one-row sequencing table in the exact header shape (`| # | Phase | Doc | Depends on |` → `| 1 | Fix the janitor sweep | \`phase-1-task.md\` | — |`); the card `README.md` carries `- **Status**: active`, which satisfies both wsingest's `statusRe` and the lifecycle's `upsertCardStatus` rewrite.

### How the wsingest parse-compat test is anchored

`internal/wsingest/microplan_compat_test.go` mints a real tree with `taskdir.MintMicroPlan` into a `t.TempDir()` and then runs **wsingest's own scanner** over it — not a replicated fixture harness. It asserts one epic, one phase, two checkboxes, and that the discovered phase doc path equals `filepath.Join(minted, "plan", taskdir.PhaseDocName)`. The dependency direction is `wsingest_test → taskdir` (never the reverse), so the writer stays free of the scanner and a drift in either one fails in the package that owns the contract.

### The two-writers rule held without a design change

`taskdir` writes **files only** — no task rows. Discovery is left entirely to wsingest's existing fsnotify watch plus the 60s rescan; the one concession is a best-effort `os.Chtimes` on the watched `working/YYYY/MM/DD/` parent to make fsnotify fire promptly (documented as latency-only, the rescan is what guarantees discovery). Two consequences worth noting for later phases:

- Chips resolve through `tasks.workspace_dir` → the `'plan'` artifact path rather than a foreign key, because the DIR is the durable identity — wsingest re-derives the row from the tree, so an id cached at mint time goes stale on the first rename. Both chips are null until the scanner has indexed the dir, so a chip only ever appears when there is somewhere for it to link.
- `MintMicroPlan` is idempotent by directory existence and **never rewrites**. This is not only about re-dispatch: verify's fix task deliberately carries the root card's external id, so two cards legitimately share one micro-plan whose doc may already carry ticks and a Completion Report.

### Verification output

```
$ cd tools/swarmery/web && npm run build
✓ built in 428ms            # tsc --noEmit + vite, green

$ cd tools/swarmery && go vet ./...
(no output)

$ go test ./internal/taskdir ./internal/dispatch ./internal/playbooks ./internal/wsingest ./internal/api -count=1
ok  .../internal/taskdir      0.204s
ok  .../internal/dispatch      7.435s
ok  .../internal/playbooks     0.798s
ok  .../internal/wsingest      3.845s
ok  .../internal/api          46.395s
```

### Deviations and deferrals

1. **No push, no new PR.** This run was headless with an explicit no-push/no-PR constraint, and PR #241 already exists for this phase under the specified title. Consequence: **commit `a8e673e` is local-only** (branch `swarm/phase-6820`, worktree `.swarmery/worktrees/-Volumes-Work-swarmery/phase-6820`, stacked on `ce631e3`). It must be cherry-picked onto `feat/board-micro-plans` and pushed to land in #241 — until then #241 ships the feature without its playbooks-layer test.
2. **Branch name.** The phase specifies `feat/board-micro-plans`; the harness gave this worktree `swarm/phase-6820`, which was pointed at `origin/feat/board-micro-plans` (it held no unique commits — it equalled `main`) so the new commit sits on the real stack instead of on a `main` where the code does not compile.
3. **Merge order is a hard blocker, not a nit.** #241 depends on #238 → #239 → #240, all OPEN. Merging #241 first would break `main`.
4. **`web/node_modules` was not lent to this worktree.** Symlinked to the main checkout's copy read-only rather than running an install (which would have mutated the shared tree). `web/dist` was built locally; both are gitignored and neither was staged.
5. **Pre-existing commits violate the repo's commit-identity rules** — `f627e5b`/`c392b7a`/`ce631e3` are authored `atretyak <user@example.com>` and carry `Co-Authored-By: Claude … <noreply@anthropic.com>` trailers, both of which the global instructions forbid (author must be a `workco.com` identity, no Claude attribution). Not corrected here: they are already pushed, and fixing them needs a force-push this run was not authorized to make. **Flagged for the operator to rewrite before merge.** This run's own commit uses `the maintainer <user@example.com>` with no trailers.
6. Untouched by design: no LLM decomposition of the card prompt (two deterministic criteria, per §4.2), and no direct row upsert from `taskdir` (per §4.4).
