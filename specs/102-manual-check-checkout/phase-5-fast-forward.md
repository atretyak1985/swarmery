# Phase 5 — Optional: update the local default branch safely
Status: Pending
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

- [ ] First commit holds only test files, and `go -C tools/swarmery test ./internal/checkoutsync` fails on it
- [ ] `go test ./internal/checkoutsync -run TestFastForward/clean` passes: a checkout 3 commits behind ends on the remote's commit with no merge commit
- [ ] `go test ./internal/checkoutsync -run TestFastForward/refuses` passes for the 6 reasons; HEAD and `git status --porcelain` are identical before and after each
- [ ] `go test ./internal/api -run TestProjectCheckout` passes: 200 for both routes, 409 with `reason`, 409 `live-sessions` without the flag, and 403 for a link-signed call
- [ ] `npm --prefix tools/swarmery/web test -- src/components/CheckoutBehind.test.tsx` passes: hidden at 0 behind, the button when it is safe, the file list when it is not
- [ ] `go -C tools/swarmery vet ./...`, `npm --prefix tools/swarmery/web run build` and `npm --prefix tools/swarmery/web test` exit 0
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

## Completion Report
