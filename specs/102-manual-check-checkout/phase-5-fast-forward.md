# Phase 5 — Optional: update the local default branch safely
Status: In progress
**Covers:** SC-7
**Repo:** `swarmery` · **Branch:** `swarm/phase-<id>` · **Depends on:** 4 · **Estimate:** M
**Verify:** normal
**Review:** on
**TDD:** on
**Effort:** high

## In plain words

Ця фаза необов'язкова: ручні перевірки працюють і без неї. Вона показує на сторінці проєкту, на скільки комітів відстала локальна основна гілка, і дає кнопку, щоб її підтягнути. Кнопка працює лише тоді, коли це безпечно: немає незбережених змін і локальних комітів. Якщо щось заважає, дашборд називає файли і нічого не змінює. Якщо в цій копії працюють інші сесії, він спершу попереджає.

## Goal

The operator sees how far the project's local default branch lags and can fast-forward it when nothing is in the way.

## Out of scope

- No merge commit, rebase, stash, reset or branch switch.
- No update without a click, and none by an orchestrator.
- Only the project's own root, not the other repositories of a multi-repo project.
- No change to the check checkout.

## Files to Create / Files to Modify

- Create `tools/swarmery/internal/checkoutsync/checkoutsync.go` and `checkoutsync_test.go` — `Status`, `FastForward`.
- Create `tools/swarmery/internal/api/project_checkout.go` and `tools/swarmery/internal/api/project_checkout_test.go`; modify `tools/swarmery/internal/api/routes.go`.
- Create `tools/swarmery/web/src/components/CheckoutBehind.tsx` and `CheckoutBehind.test.tsx`; modify `tools/swarmery/web/src/pages/ProjectOverview.tsx`, `tools/swarmery/web/src/api.ts`, `tools/swarmery/web/src/api/types.ts`, `tools/swarmery/web/src/mock/data.ts` and the locale catalogs.
- Modify `tools/swarmery/docs/guides/guide-plans.md` and `tools/swarmery/docs/guides/uk/guide-plans.md` — one paragraph.

## Implementation Details

`GET /api/projects/{id}/checkout` answers `{"branch","defaultBranch","behind","ahead","dirtyFiles","blockingFiles","liveSessions","canFastForward","reason"}`. It does not fetch: it reads the last known remote ref. `dirtyFiles` are modified tracked files; `blockingFiles` are local files, untracked included, that the incoming commits also change.

`canFastForward` needs all of: the default branch is checked out, `ahead` is 0, `behind` is above 0, `dirtyFiles` and `blockingFiles` are empty, and no merge or rebase is in progress. `reason` names the first that fails: `other-branch`, `ahead`, `up-to-date`, `dirty`, `blocked-by-untracked`, `operation-in-progress`.

`POST /api/projects/{id}/checkout/fast-forward`, body `{"confirmLiveSessions": bool}`, behind `requireDashboardSession`: fetch, compute the status again, refuse with 409 and `reason`, or with `live-sessions` when sessions use the checkout and the flag is not set, then `git merge --ff-only <remote ref>`. Answers the old and the new commit.

The component shows nothing when `behind` is 0. In a refused state it leads with what to do, then lists the files.

## Copy-paste Agent Prompt

```
Repo: swarmery, work on your run branch.
Spec (read first): specs/102-manual-check-checkout/spec.md — SC-7; specs/102-manual-check-checkout/README.md (Architecture decisions); this doc.
Read first for conventions: CLAUDE.md, tools/swarmery/internal/phaserun/base.go (remoteDefaultRef, upstreamAhead), tools/swarmery/internal/wtjanitor/liveness.go, tools/swarmery/web/src/components/VcsAuthBanner.tsx, tools/swarmery/internal/api/phase_worktree_resolve.go.
Tasks:
1. Failing tests, tagged SC-7.
2. The package and the routes.
3. The component, the strings and the guide.
Do NOT: use git pull, stash, reset or --force, or run this against the live checkout.
Verify:
  go -C tools/swarmery vet ./...
  go -C tools/swarmery test -count=1 ./internal/checkoutsync
  go -C tools/swarmery test -count=1 -timeout 30m ./internal/api
  npm --prefix tools/swarmery/web run build
  npm --prefix tools/swarmery/web test -- --maxWorkers=${SWARMERY_TEST_WORKERS:-2}
TICK CONTRACT: at start flip Status to In progress. The first commit holds only the new or changed test files, and they fail (TDD on). Tick each box in THIS doc (specs/102-manual-check-checkout/phase-5-fast-forward.md, or the lent copy inside your root) the moment its check passes, one edit per box, never batched. Criteria prefixed [LAND] or [MANUAL] are not yours: do not tick or perform them (no push, no PR, no merge). When the last executable box is ticked, fill ## Completion Report (at most 50 lines): what shipped, commits, verification output, deviations, then **Blocked calls**, **Delegation cost** and the one-sentence **What would have made this cheaper**, each written out even when empty.
Cite the IDs you satisfy (AD-n, SC-n) in the report.
Report back: the verify output and the Completion Report.
```

## Dependencies

Phase 4: the main part is finished first. No code dependency.

## Acceptance Criteria

- [x] First commit holds only test files, and `go -C tools/swarmery test ./internal/checkoutsync` fails on it
- [x] `go test ./internal/checkoutsync -run TestFastForward/clean` passes: a checkout 3 commits behind ends on the remote's commit with no merge commit
- [x] `go test ./internal/checkoutsync -run TestFastForward/refuses` passes for the 6 reasons; HEAD and `git status --porcelain` are identical before and after each
- [x] `go test ./internal/api -run TestProjectCheckout` passes: 200 for both routes, 409 with `reason`, 409 `live-sessions` without the flag, and 403 for a link-signed call
- [x] `npm --prefix tools/swarmery/web test -- src/components/CheckoutBehind.test.tsx` passes: hidden at 0 behind, the button when it is safe, the file list when it is not
- [x] `go -C tools/swarmery vet ./...`, `npm --prefix tools/swarmery/web run build` and `npm --prefix tools/swarmery/web test` exit 0
- [ ] [MANUAL] on a clean project checkout that is behind, one click brings it to `origin/main`
- [ ] [LAND] phase PR merged into main

## Risks

- Blast radius: 0 existing callers — the package, routes and component are new; `ProjectOverview.tsx` gains 1 element (sources: rg)
- Files change under other sessions in the same checkout. That is why live sessions need an explicit confirmation.
- The count can be out of date until something fetches; the action fetches first and checks again.

## Notes

Test globs are not in the guard: this phase writes tests or documentation beside them.

## Guard

```yaml
kind: guard
protected_paths:
  - ".github/workflows/*.yml"
  - "plugins/**/*"
  - "tools/swarmery/internal/store/migrations/*.sql"
stop_if:
  - out-of-scope change
  - protected path
  - access or login error
  - criterion impossible
```

## Forecast

```yaml
kind: prior
written_at: 2026-12-26T17:38:21Z
areas: [tools/swarmery/internal/checkoutsync, tools/swarmery/internal/api, tools/swarmery/web/src/components, tools/swarmery/web/src/pages]
files: [tools/swarmery/internal/checkoutsync/checkoutsync.go, tools/swarmery/internal/api/project_checkout.go, tools/swarmery/internal/api/routes.go, tools/swarmery/web/src/components/CheckoutBehind.tsx, tools/swarmery/web/src/pages/ProjectOverview.tsx]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["git post-merge hooks in a consumer repository may run on the fast-forward"]
confidence: 0.65
```

```yaml
kind: posterior
written_at: 2026-12-27T00:00:00Z
areas: [tools/swarmery/internal/checkoutsync, tools/swarmery/internal/api, tools/swarmery/web/src/components, tools/swarmery/web/src/pages, tools/swarmery/web/src/locales, tools/swarmery/docs/guides]
files: [tools/swarmery/internal/checkoutsync/checkoutsync.go, tools/swarmery/internal/api/project_checkout.go, tools/swarmery/internal/api/routes.go, tools/swarmery/web/src/components/CheckoutBehind.tsx, tools/swarmery/web/src/pages/ProjectOverview.tsx, tools/swarmery/web/src/api.ts, tools/swarmery/web/src/api/types.ts, tools/swarmery/web/src/mock/data.ts]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["git post-merge hooks in a consumer repository run on the fast-forward, as they would on the operator's own pull", "a project path that is a subdirectory of a repository must not move the whole repository", "a project without an origin or a known default branch must answer 200 with behind 0, not an error on every overview load"]
confidence: 0.7
```

## Completion Report

**Shipped (SC-7, AD-6, AD-8).** New package `tools/swarmery/internal/checkoutsync` (`Checkout.Status`, which never fetches, and `Checkout.FastForward`, which fetches, checks again, then runs `git merge --ff-only`, with a per-root lock so a second click waits). Routes `GET /api/projects/{id}/checkout` and `POST /api/projects/{id}/checkout/fast-forward`, both behind `requireDashboardSession` (`internal/api/project_checkout.go`, `routes.go`). A 409 carries `code` = `reason` plus the status fields. Live sessions are counted from `sessions` rows in the live states (wtjanitor's list) whose cwd is at or under the project root. Component `CheckoutBehind.tsx` sits under the path line in `ProjectOverview.tsx`. It renders nothing at 0 behind. The button shows only when the update is safe, live sessions get a confirmation first, and a refused state leads with what to do, then lists the files. The client lives in `api.ts`/`api/types.ts`, with a mock in `mock/data.ts`. The en and uk `shared.po` catalogs are fully translated, and each guide (en and uk) gained one paragraph.

**Commits:** e791563d test (tests only, failing) · fc78a6bf checkoutsync · 99ff4d24 routes · 6b55f252 web · 765512d8 guides · f1ef742d relative-root guard.

**Verification**
- `go -C tools/swarmery vet ./...` → exit 0
- `go test -count=1 ./internal/checkoutsync` → ok. TestStatus 5/5, TestFastForward: clean, refuses ×6 (other-branch, ahead, up-to-date, dirty, blocked-by-untracked, operation-in-progress) plus live-sessions and fetch-failure. Every refusal leaves HEAD and `git status --porcelain` identical.
- `go test -run TestProjectCheckout ./internal/api` → ok, 7/7: 200 on both routes, 409 blocked-by-untracked, 409 dirty, 409 live-sessions (then 200 with the flag), 404, 400, 403 link-signed.
- Full `go test -p 1 -timeout 30m ./internal/api` → FAIL on 15 tests (TestTerm*, TestListTermSessions*, TestDeleteTermSession*, TestToolsDashArchitecture*): `start pty: operation not permitted` and `mkdir /tmp/telemetry-only-nonexistent/…: operation not permitted`. That is the run sandbox. The same 15 fail the same way at the start point f5564a92 (run from a `git archive` copy). Everything else passes.
- `npm --prefix tools/swarmery/web run build` → exit 0. `npm … test` → 291 files and 2871 tests passed. CheckoutBehind 7/7.

**Deviations**
- Two reasons beyond the spec's six: `no-repository` (the root is no repository's top level, so a subdirectory never moves the whole repository) and `no-remote` (no `origin`, or no default branch known on it). The GET answers both with 200 and behind 0, so the component stays silent. A failed fetch on the POST is 409 `fetch-failed`.
- The status also returns `remoteRef` (`origin/main`). The default branch falls back to `origin/main`, then `origin/master`, when `origin/HEAD` is unset.
- The guides gained two cheat-sheet rows for the new routes beside the one paragraph.
- The phase doc is missing from the first commit: phase-guard refuses `git add` on it, so the daemon commits it.

**Deferred / not mine:** [MANUAL] one click on a real checkout that is behind. [LAND] the PR.

**Risks left:** a consumer's `post-merge` hook runs on the fast-forward, as it would on the operator's own pull. Sessions in nested worktrees under the root count as live, so the confirmation can over-warn.

**Blocked calls:** the phase-guard hook refused a python edit and a `git add` of the phase doc. The Edit tool was used instead, and the doc was left out of the commits. The swarmery watchdog stopped one `internal/api` run that overlapped the web suite (budget of 1 worker). It was rerun alone with `-p 1`.

**Delegation cost:** none; no subagents.

**What would have made this cheaper:** a note in the doc that the full `internal/api` suite has 15 known sandbox failures, and that suites must run one at a time under the worker budget.

### Where reality diverged
The size and duration held. Extra work: the two additional reasons above, the absolute-path guard, and the plural forms (the uk catalog test requires one/few/many/other and named placeholders).
