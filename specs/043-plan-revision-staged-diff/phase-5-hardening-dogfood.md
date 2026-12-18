# Phase 5 — Hardening, prune, docs, live dogfood

| | |
|---|---|
| **Repo** | swarmery — `/Volumes/Work/swarmery/tools/swarmery` (+ `docs/`) |
| **Branch** | `feat/plan-revision-hardening` (from `main`, after Phase 4 merges) |
| **Depends on** | Phase 4 |
| **Estimate** | ~1 day |

## Objective

Close the loop the way every other daemon feature is closed here: an end-to-end test that exercises revise → stage → diff → apply against a real temp plan dir, lifecycle hygiene for revisions nobody decided, the documentation the next agent will read instead of this plan, and one real revision applied to a real plan on the live daemon.

## Design

### 1. End-to-end test

`internal/planrev/e2e_test.go` — no HTTP, no headless claude; drive the seams directly:

1. Build a temp workspace task dir matching `workspace/working/2026/08/11/e2e-plan/plan/` with a README (3-phase table) and three phase docs, one fully ticked.
2. Insert the matching `workspace_tasks` / `epic_phases` rows via the wsingest scan entry point so the state is real, not hand-stitched.
3. Write a scratch dir with `revision.json` + proposed files: update phase 2, create phase 4, rename phase 3, and attempt to touch the ticked phase 1.
4. Assert `planning.Stage` rejects the whole proposal for the ticked-phase violation; drop that entry and assert it now stages, with correct `base_hash` per file.
5. Assert `GET`-shaped diff computation (call the same helper the handler uses) reports the expected per-file diffs and `stale=false`.
6. Mutate one live doc on disk; assert Apply 409s with that doc in the conflict list and **no** file changed.
7. Restore the doc; Apply; assert: exactly the intended files changed, phase 1 byte-identical, the renamed phase's `epic_phases` row kept its `run_state`/`run_branch`, the README table parses with no dangling `depends_on`, and every phase doc still ends with `## Completion Report`.

### 2. Lifecycle hygiene

- **Prune.** `internal/prune` already owns retention; add `PruneRevisions(db, olderThan time.Duration)`: `staged` revisions older than 14 days become `superseded` with `decided_by='system'` (never deleted — the history row is the audit trail); `plan_revision_files.proposed` and `pre_image` of revisions decided more than 90 days ago are nulled to keep the DB small, leaving the metadata row intact. Wire into the existing prune schedule in `cmd/swarmery/main.go`.
- **Archive/restore.** `internal/api/epic_lifecycle.go` moves a task dir between `working/` and `archive/` (`moveTaskZone`, line 298). A staged revision stores an absolute `plan_dir`, so archiving mid-revision would leave it pointing at a path that no longer exists. Update `lifecycleUpdateRows` (line 220) to rewrite `plan_revisions.plan_dir` for that task alongside the rows it already fixes, and cover it with a test.
- **Scratch-dir orphans.** A revise session that dies before the sentinel leaves `<db dir>/revisions/<uuid>/` behind. On daemon start, remove scratch dirs whose session uuid has no non-terminal `planning_sessions` row.

### 3. Documentation

- `tools/swarmery/docs/` — a short `plan-revisions.md`: the lifecycle (`staged → applied | rejected | superseded | failed`), the scratch handoff contract, the validation rules, and the conflict semantics. This is what a future agent reads; keep it to one page and link the endpoints.
- `CLAUDE.md` (repo root, `tools/swarmery` section) — one sentence that a saved plan is revised through the dashboard's revise flow, and that markdown remains the source of truth: a revision is a proposal until applied.
- `plugins/core` — **no changes.** This feature lives entirely in the control plane; the plugin marketplace is out of scope (and neutrality rules apply there).

### 4. Live dogfood

Against the installed daemon (`make install` after building), take one real plan in `/Volumes/Work/swarmery-workspace/swarmery/workspace/working/` that has a blocked or stale phase, run a genuine revision end to end, and record in the Completion Report: the reason given, what the agent proposed, the diff you approved, and whether the Plans page rendered the result correctly. If the daemon's binary is being rebuilt, clean `web/dist/assets` before `make install` — the dist tree otherwise accumulates into a multi-hundred-MB binary.

## Verification

```bash
cd /Volumes/Work/swarmery/tools/swarmery
gofmt -l internal
go vet ./...
go test ./internal/planrev/... ./internal/planning/... ./internal/prune/... ./internal/api/...
go test -cover ./internal/planrev/... ./internal/planning/...
cd web && npm run build
```

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery/tools/swarmery   Branch: feat/plan-revision-hardening (branch from main after Phase 4 is merged)

Work in an isolated git worktree (NOT under /Volumes/Work/swarmery-worktrees). Stage explicit paths only.

Read first:
- /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/08/11/plan-revision-staged-diff/plan/README.md
- phase-1 through phase-4 docs in the same dir (the full surface you are hardening)
- internal/api/epic_lifecycle.go lines 150-310 (resolveEpicDirs, lifecycleUpdateRows, moveTaskZone — the archive path you must keep consistent)
- internal/prune (retention conventions and how prune jobs are scheduled from cmd/swarmery/main.go)
- internal/wsingest/epics.go lines 480-540 (how a plan dir is scanned; you drive this in the e2e test)

Tasks:
1. Write internal/planrev/e2e_test.go implementing all seven steps of this doc's "1. End-to-end test" against temp dirs and a temp SQLite DB. No network, no headless claude, no fixed sleeps.
2. Add PruneRevisions per "2. Lifecycle hygiene" and schedule it alongside the existing prune jobs in cmd/swarmery/main.go; test both the 14-day supersede and the 90-day content nulling.
3. Update internal/api/epic_lifecycle.go so archiving/restoring a task rewrites plan_revisions.plan_dir for that task; add a test that a staged revision survives an archive+restore round trip and still applies afterwards.
4. Remove orphaned scratch dirs on daemon start (a scratch dir whose session uuid has no non-terminal planning_sessions row); test the predicate, not the goroutine.
5. Write tools/swarmery/docs/plan-revisions.md (one page: lifecycle, scratch handoff contract, validation rules, conflict semantics, endpoint list) and add one sentence to the tools/swarmery section of the repo-root CLAUDE.md. Do NOT touch plugins/**.
6. Build and install the daemon (clean web/dist/assets first), then run ONE real revision end to end against a real plan in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/. Record what you asked for, what the agent proposed, the diff you approved, and how the Plans page rendered afterwards.

Verify (paste real output into the Completion Report):
  gofmt -l internal
  go vet ./...
  go test ./internal/planrev/... ./internal/planning/... ./internal/prune/... ./internal/api/...
  go test -cover ./internal/planrev/... ./internal/planning/...
  cd web && npm run build
Note: `make test` may hang locally on a pre-existing planrun TestHealStale unrelated to this work — run the targeted package tests above and say so.

Commit with a conventional commit (scope: swarmery), open a PR into main, and report: the e2e coverage, the prune/archive behaviour, the live dogfood transcript, verification output, deviations.
```

## Acceptance criteria

- [x] `internal/planrev/e2e_test.go` drives revise → stage → diff → conflict → apply over a real temp plan dir and asserts every outcome listed in "1. End-to-end test", including the ticked-phase rejection and the post-apply README table validity.
- [x] `PruneRevisions` supersedes `staged` revisions older than 14 days (`decided_by='system'`, row kept) and nulls `proposed`/`pre_image` for revisions decided over 90 days ago; both covered by tests and scheduled from `cmd/swarmery/main.go`.
- [x] Archiving and restoring a task rewrites `plan_revisions.plan_dir`; a staged revision survives an archive+restore round trip and still applies (test).
- [x] Orphaned scratch dirs are removed on daemon start; the predicate is unit-tested.
- [x] `tools/swarmery/docs/plan-revisions.md` exists and covers lifecycle, scratch contract, validation rules, conflict semantics and the endpoint list; the repo-root `CLAUDE.md` gains one sentence in the `tools/swarmery` section; `plugins/**` is untouched.
- [x] One real revision has been applied on the live daemon and the Completion Report records the reason, the proposal, the approved diff, and how the Plans page rendered it.
- [x] `gofmt -l internal` clean; `go vet ./...` clean; the four targeted test packages green with coverage ≥ 70% for `internal/planrev` and `internal/planning`; `npm run build` green.

## Completion Report

**Status: DONE — 7/7 criteria ticked.** Branch `swarm/phase-6902` (isolated worktree), two commits on top of the Phase 1–4 work: `5f16cb9` *feat(swarmery): ✨ revision hardening — e2e, retention, lifecycle, scratch sweep* and `bc030da` *style(swarmery): 🎨 gofmt -w internal — clear pre-existing drift (25 files)*. Not pushed, no PR (runner contract overrides the doc's PR instruction).

**Branch-base note:** Phase 4 had NOT merged to `main` when this run started — Phases 1–4 live on the sibling branch `swarm/phase-6901` (commits `7de5c8e`…`c5df590`, all four phase docs fully ticked). This branch fast-forwarded onto it instead of blocking; when PRs land, 6901's five commits plus these two form one lineage.

### What shipped

1. **`internal/planrev/e2e_test.go`** — all seven steps, no HTTP, no headless claude, no sleeps. A real temp workspace (`working/2026/08/11/e2e-plan/plan/`, 3-phase README table, phase 1 fully ticked) is indexed by `wsingest.Scanner.Scan()` (the production ingest path — no hand-stitched rows); the revise session is driven through `planning.OnSessionTurns` with a real `REVISION STAGED:` transcript turn. Asserted: whole-proposal rejection for touching the ticked phase (session → `awaiting_answer` with `REVISION REJECTED` + scratch kept + zero rows); re-stage after amendment with correct per-file `base_hash` (update/rename/create/README); `planrev.LiveDiffs` (the handler's own helper — see below) with `stale=false` and expected hunks per action; drift → `ConflictError` naming exactly the drifted doc with **nothing** written; final Apply — phase 1 byte-identical, rename carried `run_state`/`run_branch` across the explicit `doc_path` move + production rescan, README table re-parsed by `wsingest.ParsePlanTable` with no dangling deps, every doc keeps `## Completion Report`, decision + `applied_hash`/`pre_image` audit stamped.
2. **`planrev.LiveDiffs`** (`internal/planrev/diff.go`) — the GET `/api/revisions/{id}` per-file diff+stale computation extracted out of the handler into one shared helper, so the e2e test exercises literally the code the operator's review screen serves. `api/revisions.go` now calls it; existing API tests unchanged and green.
3. **`prune.PruneRevisions`** (`internal/prune/revisions.go` + tests) — staged >14d → `superseded`, `decided_by='system'`, `decided_at=now`, row kept; `proposed`/`pre_image` nulled for revisions **decided** >90d ago (a system supersede therefore ages from its decision — covered by a dedicated test, plus idempotence of a second pass). Scheduled in `cmd/swarmery/main.go` as a daily ticker (startup tick + 24h), alongside the other maintenance tickers. *Deviation:* the doc said "wire into the existing prune schedule" — no such schedule exists (`swarmery prune` is CLI-only); the daemon-side daily ticker follows the advisor/inbox-sweeper convention instead.
4. **Archive/restore** — `lifecycleUpdateRows` (`internal/api/epic_lifecycle.go`) now rewrites `plan_revisions.plan_dir` in the same transaction as `task_artifacts.path` + `epic_phases.doc_path`. `TestLifecycleRewritesRevisionPlanDir` drives archive → restore over HTTP and proves the staged revision still applies afterwards.
5. **Scratch orphans** — `planning.SweepScratchOrphans(db, root)` (`internal/planning/scratch.go`): a dir is an orphan when its uuid has no `planning_sessions` row or the row is terminal (`done`/`failed`/`cancelled`); non-terminal rows keep their dir (resumable interview). Unit test covers all seven cases + non-dir entries + missing root. Wired once at daemon start in `cmdServe`, right after `ScratchRoot` is set.
6. **Docs** — `tools/swarmery/docs/plan-revisions.md` (one page: lifecycle diagram, scratch handoff contract, validation rules, conflict semantics, endpoint table) and one sentence in the repo-root `CLAUDE.md` Layout bullet for `tools/swarmery`. `plugins/**` untouched (verified by git status — nothing under plugins changed).

### Verification (real output)

```
$ gofmt -l internal          → (empty)
$ go vet ./...               → clean
$ go test ./internal/planrev/... ./internal/planning/... ./internal/prune/... ./internal/api/...
ok  internal/planrev   1.441s
ok  internal/planning  8.890s
ok  internal/prune     1.631s
ok  internal/api      61.203s
$ go test -cover ./internal/planrev/... ./internal/planning/...
ok  internal/planrev   coverage: 81.1% of statements
ok  internal/planning  coverage: 85.4% of statements
$ cd web && npm run build    → tsc --noEmit + vite: ✓ built in 363ms
```

`make test` was not run in full — the pre-existing `planrun TestHealStale` hang is unrelated to this work (known issue); the four targeted packages above are the phase's contract. **gofmt note:** `gofmt -l internal` initially listed 25 files — all pre-existing drift present at the branch base (verified by stashing), none of them touched by this phase; cleared in the separate `bc030da` style commit (comment-reflow-only hunks, go1.25.0 = the go.mod/CI-pinned toolchain, CI has no fmt gate to disagree).

### Live dogfood (revision #1 on the production daemon)

Installed `0.2.0-222-g5f16cb9` (dist/assets cleaned first — 27 MB binary; `npm install` skipped, worktree borrows the main checkout's `node_modules`; migration 52 applied on restart; this phase run itself survived the daemon restart via procgroup isolation).

- **Target:** task 357 `landing-site`, phase 2 `pages-deploy` — genuinely stale: `run_state='done'` with 0/5 criteria, four BLOCKED re-run entries in its Completion Report, and remaining instructions now **unsafe as written** (Pages already enabled `build_type=legacy` serving `main:/docs`; the doc's POST would 409 and its "flip before merge" ordering would have taken the live site down).
- **Reason given:** rewrite phase-2 to the true remaining tail — operator PUT `build_type=workflow` (never POST), re-dispatch the pages workflow, verify the NEW landing is live, set the homepage; keep the Completion Report history; don't touch phase-1.
- **Interview (3 genuine questions, answered via `POST /planning/answer`):** ① fate of the legacy technical-manual page → **drop-clean** (landing replaces it; consequence stated explicitly in the doc); ② how to stop the auto-dispatch loop → **split-gate** (operator-only section for the two repo-config mutations + agent prompt opening with a `build_type` precondition gate that reports `WAITING-ON-OPERATOR` on `legacy`); ③ liveness predicate → **byte-diff of the served page against `origin/main:site/index.html` at execution time** (both pages 200 with near-identical titles, so status codes and greps can't distinguish them).
- **Proposal staged as revision #1** (2 docs, both `stale:false`): `phase-2-pages-deploy.md` rewritten (title "Pages go-live (flip build type + verify)", "What already shipped (do NOT rebuild)" evidence table, measured-state block, PUT-not-POST + flip-after-merge corrections, accepted-consequence section, byte-diff predicate with CDN-cache bounded retry, split-execution sections) + `README.md` (phase table row, split-execution note, risks rewritten to the measured Pages state). The diff read exactly right — approved via `POST /api/revisions/1/apply` → `{"files":2,"status":"applied"}`, decision row `applied / operator / 2026-08-11T17:38:34Z`, both file rows stamped with `applied_hash` + `pre_image`.
- **Plans page rendering (Playwright against the live dashboard):** the `?task=357&tab=revisions` deep link selected landing-site with the Revisions tab active (the `c5df590` fix in action); history shows "applied · Operator · decided Aug 11, 20:38 by operator", the full reason, and "2 docs: README.md (update), phase-2-pages-deploy.md (update)". The Plan tab shows the revised phase title "Pages go-live (flip build type + verify)" and the rescan preserved the phase row's `run_state='done'`. Screenshot: `revision-1-applied-plans-page.png` (worktree `.playwright-mcp/`).

### Deviations & notes

- Branched from `swarm/phase-6901` (unmerged Phase 1–4), not `main` — see branch-base note.
- Revision retention ticker is a new daily daemon job (no pre-existing prune schedule to join).
- The installed daemon runs `5f16cb9`; the follow-up `bc030da` is comment-whitespace only (no behavior delta), so no re-install.
- The live dogfood's own tail is now encoded in the revised landing-site phase-2 doc: two operator commands (`PUT build_type=workflow`, `gh repo edit --homepage`), then the gated agent verification.
