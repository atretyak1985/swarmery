# Phase 3 — Review loop

**Repo:** /Volumes/Work/swarmery (module `tools/swarmery`)
**Branch:** `feat/board-review-loop`
**Depends on:** Phase 1 (`tasks.start_point`)
**Estimate:** 2 days

## Objective

Close the loop that makes dispatching worth it. A card in `in_review` gets: a diff view of what the agent actually committed, a manual re-verify button, and three exits — **Land** (push + PR), **Re-run with feedback** (prompt amendment + re-dispatch), **Discard** (delete branch + archive). `done` becomes the consequence of an exit, not a drag.

## Design

### 3.1 Diff endpoint — `internal/api/tasks_diff.go` (new file)

```
GET /api/board/tasks/{id}/diff
→ 200 {
  "base": "abc1234…",              // tasks.start_point
  "branch": "swarm/T-3mg7xy",
  "commits": [{ "sha": "…", "subject": "…" }],
  "files":   [{ "path": "…", "additions": 3, "deletions": 1 }],
  "patch":   "diff --git …",       // unified diff, truncated at 200 KB
  "patchTruncated": false
}
```

- 409 with a structured reason when `start_point` is NULL (legacy card) or `branch` is empty (never dispatched).
- Git runs **in the project repo root** (`projects.path` join), not the worktree — the branch outlives worktree reclaim. Commands: `git log --format=%H%x00%s <base>..<branch>`, `git diff --numstat <base>...<branch>`, `git diff <base>...<branch>`. Use the repo's existing git-exec helper (see how `internal/worktree/trailer.go` shells out — reuse `worktree.Manager`'s runner if exported, otherwise a small local runner with a 10s timeout).
- A branch deleted out-of-band → 404 with the git stderr in the body.

### 3.2 Review actions — `internal/api/tasks_review.go` (new file) + routes

All `requireLocalOrigin`, registered next to the board routes in `internal/api/routes.go` (~line 131):

**`POST /api/board/tasks/{id}/verify`** — first check `routes.go` for an existing verify trigger route; if one exists, keep it and skip this handler (the UI just needs to call it). Otherwise: guard `worktree_path IS NOT NULL` (verify needs the worktree, `verify.VerifyTask` returns `ErrNoWorktree`), call `verifySvc.Poke(id)`, return 202.

**`POST /api/board/tasks/{id}/rerun`** `{ "feedback": "…" }` — guards: card in `in_review|done` and not currently active in dispatch. Appends to the prompt and re-queues in one UPDATE:

```sql
UPDATE tasks
   SET prompt = prompt || char(10) || char(10) ||
                '## Reviewer feedback (' || ? || ')' || char(10) || ?,
       board_column='todo', status='queued',
       verify_verdict=NULL, verify_detail=NULL,
       dispatch_error=NULL, column_moved_at=?
 WHERE id=? AND source='queue' AND board_column IN ('in_review','done')
```

then `dispatchSvc.Poke()`. 0 rows affected → 409. (This also finally gives `done` cards a legal re-dispatch path — today `done→in_progress` is rejected and `done→todo` is an unobvious drag.)

**`POST /api/board/tasks/{id}/discard`** — reclaim worktree via the existing `dispatchSvc.RemoveWorktreeFor(id)`, then `worktree.Manager.DeleteBranch(projectPath, branch)` (namespace guard already restricts to `swarm/*` — see its use in `internal/api/phaserun.go:364`), then archive the card (`board_column='archived'`, `status='cancelled'`). Branch already gone = still success (idempotent, mirror `phaserun`'s `existed` semantics). Refuse 409 while the card is `in_progress`.

**`POST /api/board/tasks/{id}/land`** `{ "draft": false }` — in the project repo root:
1. `git push -u origin <branch>` (missing `origin` remote → 422 `{error:"no origin remote", hint:"push manually: git push …"}`).
2. `gh pr create --head <branch> --title <task title> --body <generated>` — body: prompt summary (first 500 chars), `Swarm-Task-Id: <externalId>`, verify verdict + detail if present. `gh` missing from PATH → 422 with the exact commands as `hint`. Success → 200 `{prUrl}`; persist nothing new — the PR URL goes in the response and a `result_note` UPDATE (column already exists on `tasks`, currently board-unused).
3. Card moves to `done` via the existing PATCH path semantics (reclaims worktree, keeps branch): perform the same side effects the `→done` PATCH does — call the shared helper if `patchBoardTask` has one, otherwise extract one; do not duplicate the logic inline.

### 3.3 UI — `web/src/workspace/TaskModal.tsx` + new `web/src/workspace/TaskDiff.tsx`

- `TaskDiff.tsx`: fetches the diff endpoint lazily when the panel opens; renders commit list, file table (+/− counts), and per-file expandable `<pre>` patch sections (split the unified patch client-side on `diff --git` boundaries). `patchTruncated` shows a "diff truncated at 200 KB — open terminal" note next to the existing "Open terminal in worktree" action.
- `TaskModal.tsx` for `in_review` cards grows a "Review" section: verdict + detail (existing), **Re-verify** button (the verify POST; disabled with tooltip when `worktreePath` is null), the `TaskDiff` panel, and the three exit buttons — Land (confirm dialog showing branch + remote), Re-run (textarea for feedback, required non-empty), Discard (confirm dialog naming the branch it deletes, destructive styling).
- `web/src/api.ts`: `getBoardTaskDiff`, `verifyBoardTask`, `rerunBoardTask`, `discardBoardTask`, `landBoardTask` next to `patchBoardTask` (~line 956), with types in `web/src/api/types.ts`.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery. Work in an isolated git worktree on branch feat/board-review-loop cut from origin/main (Phase 1 must already be merged — verify tasks.start_point exists in the schema before starting; if it does not, STOP and report). Stage explicit paths only.

Read first:
- tools/swarmery/internal/api/tasks_board.go (patchBoardTask →done side effects, boardTaskDTO), internal/api/routes.go (~131), internal/api/phaserun.go (DeleteBranch usage ~364, `existed` idempotency)
- tools/swarmery/internal/dispatch/service.go (RemoveWorktreeFor, Poke), internal/verify/service.go (Poke, ErrNoWorktree), internal/worktree/worktree.go + trailer.go (git exec pattern, DeleteBranch namespace guard)
- tools/swarmery/web/src/workspace/TaskModal.tsx, web/src/api.ts (~956), web/src/api/types.ts
- The design in this doc (sections 3.1–3.3) — follow it exactly. Where the doc says "check routes.go for an existing verify route", do that before writing a new handler.

Tasks, in order:
1. TDD the diff endpoint (section 3.1) in internal/api/tasks_diff.go: handler tests with a temp git repo fixture (init, base commit, branch with 2 commits touching 2 files) covering the happy path, NULL start_point → 409, empty branch → 409, deleted branch → 404, and 200 KB truncation. go test ./internal/api -run TaskDiff -v.
2. TDD the review actions (section 3.2) in internal/api/tasks_review.go: rerun (prompt amendment + requeue + 409 on wrong column), discard (branch deleted + archived + idempotent on missing branch + 409 while in_progress), land (mock the exec layer: no-origin → 422, no-gh → 422 with hint, success → prUrl + result_note + done side effects), verify trigger (202 + guard). Inject the command runner so gh/git are fakeable in tests.
3. Register routes (requireLocalOrigin) and extend boardTaskDTO only if a new field is needed (resultNote for the PR URL — expose it).
4. UI per section 3.3: TaskDiff.tsx, TaskModal Review section with the three exits + Re-verify, api.ts clients + types.
5. Verify: cd tools/swarmery && go vet ./... && go test ./internal/api ./internal/dispatch ./internal/verify. Do NOT run make test (pre-existing planrun TestHealStale hang). cd web && npm run build.
6. Commit conventionally (feat(swarmery): …), push, open PR to main titled "feat(swarmery): board review loop — diff view, land/re-run/discard".

Report back: test names, whether a verify route already existed, any deviation with reason.
```

## Acceptance criteria

- [x] `GET /api/board/tasks/{id}/diff` returns base/commits/files/patch for a dispatched card; 409 on NULL `start_point`; 404 on a deleted branch; truncates at 200 KB with a flag; covered by tests against a real temp git repo.
- [x] Re-verify is callable from the UI; disabled state explains a reclaimed worktree.
- [x] `rerun` appends a timestamped `## Reviewer feedback` section, requeues to `todo`, clears the verdict, and pokes dispatch; 409 outside `in_review|done`; covered by tests.
- [x] `discard` deletes the `swarm/<T-id>` branch (idempotent), reclaims the worktree, archives the card; refuses while running; covered by tests.
- [x] `land` pushes, creates a PR via `gh`, writes the PR URL to `result_note`, applies the `→done` side effects; structured 422s for missing origin/gh with actionable hints; exec layer mocked in tests.
- [x] TaskModal shows the diff (commits, file stats, expandable patches) and the three exits with confirm dialogs; Discard names the branch it deletes.
- [x] `go vet` + targeted tests green; `npm run build` green; PR to `main` opened.

## Completion Report

**Status: DONE** — implemented 2026-08-11, independent review SPEC APPROVED / QUALITY APPROVED, PR [#218](https://github.com/atretyak1985/swarmery/pull/218) (`feat/board-review-loop`, commits `1c26c51` backend + `ddd8a87` web; **stacked on #215**, base retargets to `main` after it merges).

**What shipped**
- `GET /api/board/tasks/{id}/diff` (`internal/api/tasks_diff.go`, 354 LOC): base/commits/files/patch computed in the project repo root (survives worktree reclaim), 200 KB truncation flag, structured 409s — NULL `start_point`, empty branch, and a 4th code `base-unreachable` (force-push/gc) the design missed. Tests run against real temp git repos.
- `internal/api/tasks_review.go` (363 LOC): **rerun** (timestamped `## Reviewer feedback` append + requeue in one guarded UPDATE, 409 outside `in_review|done` — `done` cards finally have a legal re-dispatch path); **discard** (worktree reclaim → idempotent `swarm/` branch delete → archive **re-guarded at the write**: review found a TOCTOU where `admit()` could claim a todo card mid-discard; the archive UPDATE now refuses `in_progress` rows and 409s on 0 rows — fixed in-phase by the controller); **land** (`git push` + `gh pr create`, 422 + actionable hint when origin/gh missing, PR URL → `result_note`, →done side effects via `applyTerminalColumnEffects` extracted unchanged from the PATCH path — equivalence traced by review).
- Re-verify: the pre-existing `POST /api/tasks/{id}/verify` (`internal/api/verify.go:49`) is reused per design — the UI now actually calls it.
- `TaskDiff.tsx` (196 LOC) + TaskModal Review section: commit list, per-file ± stats, expandable patches, three exits with confirm dialogs (Discard names the branch), Re-verify disabled-with-reason when the worktree is reclaimed.

**Verification:** 29 new tests; `go vet` clean; api/dispatch/verify green (reviewer re-ran independently); `npm run build` green. Exec boundary explicitly audited for injection: all git/gh calls are argv-separated `exec.CommandContext`, branch names come from the DB (deterministic `swarm/<T-id>`), a hostile title cannot escape its argv slot — SAFE.

**Deviations (accepted by review):** local `reviewExec` instead of `worktree.Git` (that helper merges stdout+stderr, which would corrupt the parsed patch/PR URL); 90s network vs 10s local timeouts; `base-unreachable` 409; truncation note at panel foot; verdict de-duplicated in the modal.

**Deferred / follow-ups:**
1. `splitPatch` (web) untested — the web app has no unit-test runner for components in this area; type-checked + built only.
2. Minor: log a line when `dispatchSvc.Wt` is nil in discard (silent skip today, response still honest).
3. No browser click-through — UI verified by tsc + build; dogfood after deploy.
